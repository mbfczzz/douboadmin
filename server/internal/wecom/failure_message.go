package wecom

import (
	"context"
	"doubo/server/internal/core"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// execution is what the provider kept about a job's upstream call.
type execution struct {
	Error        string `json:"error"`
	ErrorCause   string `json:"errorCause"`
	ErrorCode    int    `json:"errorCode"`
	ErrorType    string `json:"errorType"`
	UpstreamCode string `json:"upstreamCode"`
	ModelKey     string `json:"modelKey"`
}

var zone = time.FixedZone("Asia/Shanghai", 8*60*60)

func clock(t time.Time) string { return t.In(zone).Format("2006-01-02 15:04:05") }

var kindWords = map[string]string{"image": "图片", "video": "视频", "mix": "混剪", "chat": "Agent 对话", "audio": "配音"}

// The relay's own account ran dry or its upstream did: everyone is affected.
var urgentCodes = map[int]bool{5004: true, 5201: true}

// who: a user's name (else nickname), phone and id.
func (n *Notifier) who(ctx context.Context, cfg Config, id string) string {
	var u struct{ Name, Nickname, Phone string }
	_ = n.record(ctx, "users", id, &u)
	name := safe(clipRunes(first(u.Name, u.Nickname, "未命名用户"), 12)) // the phone stays whole
	phone := safe(strings.TrimSpace(u.Phone))
	if cfg.MaskPhone && len(phone) == 11 {
		phone = phone[:3] + "****" + phone[7:]
	}
	return strings.TrimSpace(name + " " + first(phone, "未绑定手机号"))
}

// detail is the full notice of a failure, and the model's name.
func (n *Notifier) detail(ctx context.Context, cfg Config, j core.Job, e execution, reason string) (Notice, string) {
	var m struct{ Name, Key string }
	_ = n.record(ctx, "models", j.Input.Model, &m)
	model := safe(first(m.Name, j.Input.Model))
	in := j.Input
	spec := []string{first(kindWords[in.Kind], in.Kind)}
	for _, v := range []string{in.Resolution, in.Ratio} {
		if v != "" {
			spec = append(spec, v)
		}
	}
	if in.Duration > 0 {
		spec = append(spec, strconv.Itoa(in.Duration)+" 秒")
	}
	rows := []Row{{"用户", n.who(ctx, cfg, j.UserID)}, {"模型标识", safe(first(m.Key, e.ModelKey, j.Input.Model))}}
	if e.ErrorCode != 0 {
		code := strings.TrimSpace(fmt.Sprintf("%d %s", e.ErrorCode, e.ErrorType))
		if e.UpstreamCode != "" {
			code += "（上游 " + safe(e.UpstreamCode) + "）"
		}
		rows = append(rows, Row{"错误码", code})
	}
	var bill struct {
		Units int64  `json:"units"`
		State string `json:"state"`
	}
	if n.record(ctx, "job_billing", j.ID, &bill) == nil && bill.Units > 0 {
		state := map[string]string{"released": "已退回", "reserved": "待退回", "charged": "已扣除"}[bill.State]
		rows = append(rows, Row{"积分", points(bill.Units) + " 积分 · " + first(state, bill.State)})
	}
	rows = append(rows,
		Row{"用时", took(j.UpdatedAt.Sub(j.CreatedAt)) + " · " + clock(j.UpdatedAt)[5:16] + " 失败"},
		Row{"任务号", j.ID},
		// Past the card's six: in the record and the markdown.
		Row{"用户 ID", j.UserID}, Row{"提交时间", clock(j.CreatedAt)})
	text := "用户看到：" + safe(clipRunes(first(j.Error, e.Error), 120))
	if reason != first(j.Error, e.Error) {
		text += "\n上游原文：" + safe(clipRunes(reason, 300))
	}
	c := Card{Desc: strings.Join(spec, " · "), Rows: rows, Text: text, Page: "jobs", Go: "查看生成任务"}
	if p := clipRunes(in.Prompt, 80); p != "" {
		c.Quote = &Quote{"提示词", safe(p)}
		if len(in.Assets) > 0 {
			c.Quote.Title += fmt.Sprintf("（参考素材 %d 个）", len(in.Assets))
		}
	}
	level := "提醒"
	if urgentCodes[e.ErrorCode] {
		level = "严重"
	}
	return notice("failure", level, "生成失败 · "+model, c), model
}

// summary: the failures of a group merged in one window.
func (n *Notifier) summary(cfg Config, g group) Notice {
	users := []string{}
	for _, u := range g.Users {
		users = append(users, u)
	}
	sort.Strings(users)
	people := len(g.People)
	named := strings.Join(users, "；")
	if people > len(users) {
		named += fmt.Sprintf("；等 %d 位", people)
	}
	return notice("summary", first(g.Level, "提醒"), "生成失败汇总 · "+g.Model, Card{
		Desc:  fmt.Sprintf("最近 %d 分钟", cfg.WindowMinutes),
		Big:   fmt.Sprintf("%d 次", g.Merged),
		BigOf: "同一原因又失败",
		Rows:  []Row{{"涉及用户", fmt.Sprintf("%d 位 · %s", people, named)}, {"最近一次", clock(g.LastAt)}, {"任务号", g.LastJob}},
		Text:  "原因：" + safe(clipRunes(g.Reason, 200)),
		Page:  "jobs", Go: "查看生成任务",
	})
}

func points(units int64) string { return number(float64(units) / 100) }

func took(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%d 秒", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%d 分 %d 秒", int(d.Minutes()), int(d.Seconds())%60)
	}
	return fmt.Sprintf("%.1f 小时", d.Hours())
}

// safe keeps text from users and upstream as plain text in the robot's
// markdown: no links, colour tags, @ or quotes of its own, one line.
var plainText = strings.NewReplacer("<", "＜", ">", "＞", "[", "［", "]", "］", "`", "｀", "*", "＊", "#", "＃", "\n", " ", "\r", " ")

func safe(s string) string { return plainText.Replace(s) }
