package wecom

import (
	"context"
	"doubo/server/internal/core"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"
)

// Notice is one message (wecom_notices): queued by whoever has something to
// say, sent by the leader within the robot's limit, retried when it surely
// did not arrive. Never sent twice: an event queues one notice (its key), a
// notice is taken before it is sent, and one whose fate is unknown is not
// sent again.
type Notice struct {
	Kind     string     `json:"kind"`  // failure | summary | balance | registration | payment | alert | test
	Level    string     `json:"level"` // 严重 | 提醒 | 恢复 | 信息
	Title    string     `json:"title"`
	Body     string     `json:"body"`   // markdown lines under the title
	Status   string     `json:"status"` // pending | sending | sent | failed
	QueuedAt time.Time  `json:"queuedAt"`
	Seq      int64      `json:"seq"` // queue order (milliseconds), read oldest first
	Attempts int        `json:"attempts"`
	NextAt   time.Time  `json:"nextAt"` // sending: when it was taken
	SentAt   *time.Time `json:"sentAt,omitempty"`
	Error    string     `json:"error,omitempty"`
	Card     *Card      `json:"card,omitempty"` // sent as a 模板卡片 (card.go); Body is its markdown
}

// The robot takes 20 messages a minute (an @ is a message of its own).
const perMinute = 18

// A notice not sent within a day is given up (the robot was off), and sent
// or failed notices are kept for 90 days.
const (
	staleAfter = 24 * time.Hour
	keepFor    = 90 * 24 * time.Hour
)

// Retries after a failed send, then the notice is given up (status failed).
var retryAfter = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour}

func (n *Notifier) enqueue(ctx context.Context, x Notice) error {
	return n.put(ctx, core.NewID(), x)
}

// enqueueOnce queues the notice of one event (key names it: a job, a
// payment, a registration, a window): queued already (a scan repeated after
// its state failed to save, or two leaders for a moment), it is not again.
func (n *Notifier) enqueueOnce(ctx context.Context, key string, x Notice) error {
	if err := n.put(ctx, core.Digest("wecom:" + key)[:32], x); !errors.Is(err, core.ErrConflict) {
		return err
	}
	return nil
}

func (n *Notifier) put(ctx context.Context, id string, x Notice) error {
	x.Status, x.NextAt, x.QueuedAt, x.Seq = "pending", n.now(), n.now(), n.nextSeq()
	_, err := n.Store.Put(ctx, "wecom_notices", core.Record{ID: id, Data: core.Data(x)}, 0)
	return err
}

// nextSeq keeps notices queued in the same millisecond (one scan's) in the
// order they were queued: they go oldest first.
func (n *Notifier) nextSeq() int64 {
	for {
		last := n.seq.Load()
		next := max(n.now().UnixMilli(), last+1)
		if n.seq.CompareAndSwap(last, next) {
			return next
		}
	}
}

var alertWords = map[string]string{"database": "数据库异常", "generation_failures": "失败数超限", "queue_wait": "排队超时"}

// Alert queues a 运行告警 (the monitor's database, failure-rate and queue
// alerts, raised every ten minutes while they last) when the robot is set
// up: one per kind an hour, not the same one every ten minutes. When the
// queue cannot be written (the database is down: the alert that matters
// most), it goes to the robot at once, as often from this process.
func (n *Notifier) Alert(ctx context.Context, kind, message string) {
	cfg := n.cfg.Load()
	if cfg == nil || !cfg.Ready() {
		return
	}
	x := notice("alert", "严重", "运行告警", Card{
		Desc: "发现于 " + clock(n.now()), Rows: []Row{{"类别", first(alertWords[kind], kind)}}, Text: message,
		Page: "monitor", Go: "查看运行监控",
	})
	hour := n.now().UTC().Truncate(time.Hour)
	if n.enqueueOnce(ctx, "alert:"+kind+":"+hour.Format(time.RFC3339), x) != nil && n.direct.Swap(hour.Unix()) != hour.Unix() {
		users, mobiles := cfg.mentions(x.Level)
		if Deliver(ctx, n.HTTP, *cfg, x) == nil {
			_ = Mention(ctx, n.HTTP, cfg.Webhook, users, mobiles)
		}
	}
}

// Markdown is how a notice reads in the group.
func (x Notice) Markdown() string {
	color := map[string]string{"严重": "warning", "提醒": "warning", "恢复": "info"}[x.Level]
	head := "## " + x.Title
	if color != "" {
		head = `## <font color="` + color + `">` + x.Level + `</font> · ` + x.Title
	}
	return head + "\n" + x.Body
}

// SendPending sends what is due, oldest first, within the robot's limit,
// renewing the lease before each send (another process may take over a
// slow round).
func (n *Notifier) SendPending(ctx context.Context, cfg Config) {
	page, err := n.Store.RecordPage(ctx, core.RecordQuery{Namespace: "wecom_notices", Status: "pending", SortField: "seq", Page: 1, Size: 100})
	if err != nil {
		return
	}
	rows := page.Items
	sort.SliceStable(rows, func(i, j int) bool { return seqOf(rows[i]) < seqOf(rows[j]) })
	for _, row := range rows {
		var x Notice
		now := n.now()
		if json.Unmarshal(row.Data, &x) != nil || x.NextAt.After(now) {
			continue
		}
		if !x.QueuedAt.IsZero() && now.Sub(x.QueuedAt) > staleAfter {
			x.Status, x.Error = "failed", "超过 24 小时未能发出，已放弃"
			row.Data = core.Data(x)
			_, _ = n.Store.Put(ctx, "wecom_notices", row, row.Version)
			continue
		}
		// Who is @-ed follows the settings as they are when it is sent.
		users, mobiles := cfg.mentions(x.Level)
		messages := 1
		if len(users)+len(mobiles) > 0 {
			messages = 2
		}
		if !n.lead(ctx) {
			return // another process leads now
		}
		if !n.room(n.now(), messages) {
			return // the rest go in the next minute
		}
		// Taken before it is sent: only the process that takes it sends it,
		// and a result that cannot be saved never sends it again.
		x.Status, x.NextAt, x.Attempts = "sending", n.now(), x.Attempts+1
		row.Data = core.Data(x)
		taken, err := n.Store.Put(ctx, "wecom_notices", row, row.Version)
		if err != nil {
			continue
		}
		if n.now().Before(n.cardsOff) {
			cfg.Site = "" // cards were refused lately: markdown, one request each
		}
		refused, err := deliver(ctx, n.HTTP, cfg, x)
		n.sent = append(n.sent, n.now())
		note := ""
		if refused != nil { // the refused card was a request too
			n.sent = append(n.sent, n.now())
			n.cardsOff = n.now().Add(time.Hour)
			note = cardNote(refused)
			slog.Warn("wecom card refused, sent as markdown", "error", refused.Error())
		}
		if err == nil {
			sent := n.now()
			x.Status, x.SentAt, x.Error = "sent", &sent, note
			// The notice is out: an @ that fails is noted, never a reason to
			// send the notice again.
			if messages == 2 {
				n.sent = append(n.sent, n.now())
				if err := Mention(ctx, n.HTTP, cfg.Webhook, users, mobiles); err != nil {
					x.Error = strings.TrimPrefix(note+"；@ 提醒未发出："+err.Error(), "；")
				}
			}
		} else if x.Error = err.Error(); errors.Is(err, errUnsure) || x.Attempts > len(retryAfter) {
			x.Status = "failed" // it may have arrived: never sent twice
		} else {
			x.Status, x.NextAt = "pending", n.now().Add(retryAfter[x.Attempts-1])
		}
		taken.Data = core.Data(x)
		_, _ = n.Store.Put(ctx, "wecom_notices", taken, taken.Version)
	}
}

// settleSending gives up notices taken for sending whose result was never
// saved (the process stopped mid-send): they may have arrived, so they are
// not sent again.
func (n *Notifier) settleSending(ctx context.Context) {
	page, err := n.Store.RecordPage(ctx, core.RecordQuery{Namespace: "wecom_notices", Status: "sending", Page: 1, Size: 100})
	if err != nil {
		return
	}
	for _, row := range page.Items {
		var x Notice
		if json.Unmarshal(row.Data, &x) != nil || n.now().Sub(x.NextAt) < 2*time.Minute {
			continue
		}
		x.Status, x.Error = "failed", "发送结果未知（发送中断），为免重复未再发送"
		row.Data = core.Data(x)
		_, _ = n.Store.Put(ctx, "wecom_notices", row, row.Version)
	}
}

// room: whether messages more fit the last minute's sends.
func (n *Notifier) room(now time.Time, messages int) bool {
	recent := n.sent[:0]
	for _, at := range n.sent {
		if now.Sub(at) < time.Minute {
			recent = append(recent, at)
		}
	}
	n.sent = recent
	return len(n.sent)+messages <= perMinute
}

// cardNote: a card refused, its notice sent as markdown instead.
func cardNote(r *refusal) string {
	return "卡片被企业微信拒收（" + r.Error() + "），已改发 Markdown"
}

func seqOf(row core.Record) int64 {
	var x struct {
		Seq int64 `json:"seq"`
	}
	_ = json.Unmarshal(row.Data, &x)
	return x.Seq
}

// Test sends a test message at once (服务接入配置 → 发送测试消息), @-ing the
// mentions so they can be checked too, and keeps it with the notices.
func Test(ctx context.Context, s interface {
	Put(context.Context, string, core.Record, int64) (core.Record, error)
}, client HTTPDoer, cfg Config, actor string) error {
	x := notice("test", "信息", "企业微信通知测试", Card{
		Desc: "这是一条测试消息，收到说明群机器人配置正确。",
		Rows: []Row{{"发送人", actor}, {"时间", clock(time.Now())}}, Page: "settings", Go: "打开系统设置",
	})
	refused, err := deliver(ctx, client, cfg, x)
	if err == nil { // the @ is checked too, and a refused card is said
		if err = Mention(ctx, client, cfg.Webhook, cfg.MentionUsers, cfg.MentionMobiles); err != nil {
			err = fmt.Errorf("消息已发出，但 @ 提醒失败：%w", err)
		} else if refused != nil {
			err = errors.New("消息已发出，但" + cardNote(refused))
		}
	}
	now := time.Now().UTC()
	x.Attempts, x.NextAt, x.QueuedAt = 1, now, now
	if x.Status, x.SentAt = "sent", &now; err != nil && !strings.HasPrefix(err.Error(), "消息已发出") {
		x.Status, x.SentAt, x.Error = "failed", nil, err.Error()
	} else if err != nil {
		x.Error = err.Error() // sent, with what went wrong beside it
	}
	_, _ = s.Put(ctx, "wecom_notices", core.Record{ID: core.NewID(), Data: core.Data(x)}, 0)
	return err
}
