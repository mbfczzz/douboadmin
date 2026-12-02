// Package wecom sends operations notices to a 企业微信 group robot: the
// relay's 算力余额, failed generations (with who, which model, when and
// why, merged so one problem is not sent over and over), new 开通申请 and
// 充值到账.
package wecom

import (
	"fmt"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Config is the 企业微信通知 group of 服务接入配置 (settings group "alerts"),
// read again every minute: a change applies without a restart.
type Config struct {
	Webhook         string
	BalanceWarn     float64 // points; 0 turns the line off
	BalanceCritical float64
	RemindHours     int
	Failures        bool
	UserFailures    bool // also failures the user caused (content, stop, files)
	WindowMinutes   int  // same failures within this are merged
	Registrations   bool // 开通申请 waiting for approval
	Payments        bool // 充值到账
	MaskPhone       bool
	// Who is @-ed (members' mobiles, their 企业微信 accounts or "@all"),
	// and on which notices: critical (严重), warn (严重 and 提醒) or all.
	MentionMobiles []string
	MentionUsers   []string
	MentionOn      string
	// Site is the admin's address (公网访问地址): notices go as cards that
	// open its pages; without it, as markdown.
	Site string
}

// mentions: who a notice of this level @-s (none when nobody is set).
func (c Config) mentions(level string) (users, mobiles []string) {
	on := map[string]bool{"严重": true, "提醒": c.MentionOn != "critical", "恢复": c.MentionOn == "all", "信息": c.MentionOn == "all"}
	if !on[level] {
		return nil, nil
	}
	return c.MentionUsers, c.MentionMobiles
}

// Defaults of the settings fields (settings/schema.go).
const (
	DefaultBalanceWarn     = "50000"
	DefaultBalanceCritical = "10000"
	DefaultRemindHours     = "6"
	DefaultWindowMinutes   = "30"
)

func (c Config) Ready() bool { return c.Webhook != "" }

// Parse reads the settings values (checked on save by Validate).
func Parse(v map[string]string) Config {
	num := func(key, fallback string) float64 {
		n, err := strconv.ParseFloat(strings.TrimSpace(or(v[key], fallback)), 64)
		if err != nil || n < 0 || math.IsNaN(n) || math.IsInf(n, 0) {
			n, _ = strconv.ParseFloat(fallback, 64)
		}
		return n
	}
	c := Config{
		Webhook:         strings.TrimSpace(v["ALERT_WEBHOOK_URL"]),
		BalanceWarn:     num("ALERT_BALANCE_WARN", DefaultBalanceWarn),
		BalanceCritical: num("ALERT_BALANCE_CRITICAL", DefaultBalanceCritical),
		RemindHours:     int(num("ALERT_BALANCE_REMIND_HOURS", DefaultRemindHours)),
		Failures:        v["ALERT_FAILURES"] != "false",
		UserFailures:    v["ALERT_USER_FAILURES"] == "true",
		WindowMinutes:   int(num("ALERT_FAILURE_WINDOW_MINUTES", DefaultWindowMinutes)),
		Registrations:   v["ALERT_REGISTRATIONS"] != "false",
		Payments:        v["ALERT_PAYMENTS"] != "false",
		MaskPhone:       v["ALERT_MASK_PHONE"] == "true",
		MentionMobiles:  mobiles(v["ALERT_MENTION_MOBILES"]),
		MentionUsers:    accounts(v["ALERT_MENTION_USERS"]),
		MentionOn:       or(v["ALERT_MENTION_LEVEL"], "critical"),
		Site:            site(v["PUBLIC_BASE_URL"]),
	}
	if c.MentionOn != "warn" && c.MentionOn != "all" {
		c.MentionOn = "critical"
	}
	c.RemindHours = max(c.RemindHours, 1)
	c.WindowMinutes = max(c.WindowMinutes, 1)
	return c
}

// site is an http(s) address as written, without its trailing slash, else "".
func site(raw string) string {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return ""
	}
	return strings.TrimRight(raw, "/")
}

// Validate checks the group's values on save: the field and the problem.
func Validate(v map[string]string) (string, string) {
	for _, f := range []struct {
		key      string
		min, max float64
		name     string
	}{
		{"ALERT_BALANCE_WARN", 0, 1e12, "提醒线"},
		{"ALERT_BALANCE_CRITICAL", 0, 1e12, "严重线"},
		{"ALERT_BALANCE_REMIND_HOURS", 1, 168, "重复提醒间隔"},
		{"ALERT_FAILURE_WINDOW_MINUTES", 1, 1440, "合并时长"},
	} {
		raw := strings.TrimSpace(v[f.key])
		if raw == "" {
			continue
		}
		n, err := strconv.ParseFloat(raw, 64)
		if err != nil || math.IsNaN(n) || n < f.min || n > f.max {
			return f.key, fmt.Sprintf("%s须为 %g–%g 之间的数字", f.name, f.min, f.max)
		}
	}
	warn, _ := strconv.ParseFloat(or(strings.TrimSpace(v["ALERT_BALANCE_WARN"]), DefaultBalanceWarn), 64)
	critical, _ := strconv.ParseFloat(or(strings.TrimSpace(v["ALERT_BALANCE_CRITICAL"]), DefaultBalanceCritical), 64)
	if warn > 0 && critical > warn {
		return "ALERT_BALANCE_CRITICAL", "严重线不能高于提醒线"
	}
	for _, m := range strings.FieldsFunc(v["ALERT_MENTION_MOBILES"], separator) {
		if len(m) != 11 || strings.Trim(m, "0123456789") != "" {
			return "ALERT_MENTION_MOBILES", "请填写 11 位手机号，多个用逗号分隔"
		}
	}
	for _, u := range strings.FieldsFunc(v["ALERT_MENTION_USERS"], separator) {
		if !everyone[u] && !account.MatchString(u) {
			return "ALERT_MENTION_USERS", "请填写成员的企业微信账号或「所有人」，多个用逗号分隔"
		}
	}
	return "", ""
}

// A member's 企业微信 account (UserID), or everyone in the group.
var (
	account  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.@-]{0,63}$`)
	everyone = map[string]bool{"所有人": true, "全体成员": true, "@all": true, "all": true}
)

func accounts(s string) []string {
	out := []string{}
	for _, u := range strings.FieldsFunc(s, separator) {
		if everyone[u] {
			u = "@all"
		} else if !account.MatchString(u) {
			continue
		}
		if !slices.Contains(out, u) {
			out = append(out, u)
		}
	}
	return out
}

func mobiles(s string) []string {
	out := []string{}
	for _, m := range strings.FieldsFunc(s, separator) {
		if len(m) == 11 && strings.Trim(m, "0123456789") == "" {
			out = append(out, m)
		}
	}
	return out
}

func separator(r rune) bool {
	return r == ',' || r == '，' || r == '、' || r == ' ' || r == ';' || r == '；'
}

func or(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

// WebhookProblem: in production the address must be a 企业微信 group
// robot's (another service would answer in its own format, and messages
// would be retried there).
func WebhookProblem(raw string, production bool) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if raw == "" || !production || err == nil && u.Scheme == "https" && u.Host == "qyapi.weixin.qq.com" && u.Path == "/cgi-bin/webhook/send" && u.Query().Get("key") != "" {
		return ""
	}
	return "请填写企业微信群机器人的 Webhook 地址（https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=…）"
}
