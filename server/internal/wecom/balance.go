package wecom

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// The relay's 算力余额, read every ten minutes. A notice goes when it
// crosses a line (down: 提醒 or 严重; back up: 恢复) and again every
// RemindHours while it stays low; a balance that cannot be read twice in a
// row is said once, then reminded the same way.

type balanceState struct {
	Level    string    `json:"level"`   // ok | warn | critical (the last balance read)
	Failing  bool      `json:"failing"` // a failed query was reported
	Notified time.Time `json:"notified"`
	Failures int       `json:"failures"`
	Samples  []sample  `json:"samples"` // the last 26 hours
}
type sample struct {
	At    time.Time `json:"at"`
	Value float64   `json:"value"`
}

var levelRank = map[string]int{"ok": 0, "": 0, "warn": 1, "critical": 2}

func (n *Notifier) CheckBalance(ctx context.Context, cfg Config) {
	if n.Balance == nil {
		return
	}
	var s balanceState
	version, err := n.state(ctx, "wecom_state", "balance", &s)
	if err != nil {
		return
	}
	now := n.now()
	remind := now.Sub(s.Notified) >= time.Duration(cfg.RemindHours)*time.Hour
	value, err := n.Balance(ctx)
	if err != nil {
		s.Failures++
		if s.Failures >= 2 && (!s.Failing || remind) {
			x := Notice{Kind: "balance", Level: "提醒", Title: "算力余额查询失败", Body: "> 原因：" + safe(clipRunes(err.Error(), 200)) + "\n> 时间：" + clock(now) + "\n> 请检查「视频站点配置」的地址和 API Key"}
			if n.enqueueOnce(ctx, balanceKey(x, now), x) == nil {
				s.Failing, s.Notified = true, now
			}
		}
		_ = n.save(ctx, "wecom_state", "balance", s, version)
		return
	}
	failing := s.Failing
	s.Failures, s.Failing = 0, false
	kept := s.Samples[:0]
	for _, v := range s.Samples {
		if now.Sub(v.At) < 26*time.Hour {
			kept = append(kept, v)
		}
	}
	s.Samples = append(kept, sample{At: now, Value: value})
	level := "ok"
	if cfg.BalanceCritical > 0 && value < cfg.BalanceCritical {
		level = "critical"
	} else if cfg.BalanceWarn > 0 && value < cfg.BalanceWarn {
		level = "warn"
	}
	var x *Notice
	switch {
	case level == "ok" && levelRank[s.Level] > 0: // back above the lines
		x = &Notice{Kind: "balance", Level: "恢复", Title: "算力余额已恢复", Body: n.balanceLines(cfg, s, value)}
	case level != "ok" && (levelRank[level] > levelRank[s.Level] || remind || failing):
		words := map[string]string{"warn": "提醒", "critical": "严重"}[level]
		x = &Notice{Kind: "balance", Level: words, Title: "算力余额偏低", Body: n.balanceLines(cfg, s, value)}
	case failing: // the query works again, the balance is fine
		x = &Notice{Kind: "balance", Level: "恢复", Title: "算力余额查询已恢复", Body: n.balanceLines(cfg, s, value)}
	}
	if x != nil {
		if n.enqueueOnce(ctx, balanceKey(*x, now), *x) != nil {
			s.Failing = failing // tried again next time
			_ = n.save(ctx, "wecom_state", "balance", s, version)
			return
		}
		s.Notified = now
	}
	s.Level = level
	_ = n.save(ctx, "wecom_state", "balance", s, version)
}

// balanceKey: one notice of a kind per check period, even from two leaders.
func balanceKey(x Notice, now time.Time) string {
	return "balance:" + x.Title + ":" + x.Level + ":" + now.UTC().Truncate(balanceEvery).Format(time.RFC3339)
}

// balanceLines: the balance, the lines, the last day's use and how long it
// lasts at that pace.
func (n *Notifier) balanceLines(cfg Config, s balanceState, value float64) string {
	lines := []string{"> 当前余额：" + number(value) + " 积分"}
	limits := []string{}
	if cfg.BalanceWarn > 0 {
		limits = append(limits, "提醒线 "+number(cfg.BalanceWarn))
	}
	if cfg.BalanceCritical > 0 {
		limits = append(limits, "严重线 "+number(cfg.BalanceCritical))
	}
	if len(limits) > 0 {
		lines = append(lines, "> "+strings.Join(limits, " · "))
	}
	// The oldest sample at least 20 hours old tells the pace (a recharge in
	// between makes it unknown, not negative).
	for _, v := range s.Samples {
		hours := s.Samples[len(s.Samples)-1].At.Sub(v.At).Hours()
		if hours < 20 {
			break
		}
		if used := v.Value - value; used > 0 {
			perHour := used / hours
			lines = append(lines, fmt.Sprintf("> 近 %.0f 小时消耗：%s 积分，按此速度约可用 %s", hours, number(used), lasting(value/perHour)))
		}
		break
	}
	lines = append(lines, "> 查询时间："+clock(n.now()))
	return strings.Join(lines, "\n")
}

func lasting(hours float64) string {
	if hours >= 48 {
		return fmt.Sprintf("%.0f 天", hours/24)
	}
	return fmt.Sprintf("%.0f 小时", hours)
}

// number: 12345.6 → 12,345.6 (as the admin shows points).
func number(v float64) string {
	s := strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", v), "0"), ".")
	whole, frac, _ := strings.Cut(s, ".")
	neg := strings.HasPrefix(whole, "-")
	whole = strings.TrimPrefix(whole, "-")
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "," + whole[i:]
	}
	if neg {
		whole = "-" + whole
	}
	if frac != "" {
		return whole + "." + frac
	}
	return whole
}
