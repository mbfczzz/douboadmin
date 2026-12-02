package wecom

import (
	"context"
	"errors"
	"strings"
)

// A notice as the group sees it: a 企业微信 模板卡片 (text_notice) when the
// admin's address (公网访问地址) is known, the card opening the page to act
// on; markdown otherwise. The same parts make the markdown and the record
// the admin shows.

// Card is what a notice says, in the parts a 模板卡片 has.
type Card struct {
	Desc  string `json:"desc,omitempty"`  // under the title
	Big   string `json:"big,omitempty"`   // the figure that matters (余额, 金额, 次数)
	BigOf string `json:"bigOf,omitempty"` // what the figure is
	Rows  []Row  `json:"rows,omitempty"`  // name: value; the card shows the first six
	Text  string `json:"text,omitempty"`  // a few short lines
	Quote *Quote `json:"quote,omitempty"`
	Page  string `json:"page,omitempty"` // the admin page it opens (#jobs)
	Go    string `json:"go,omitempty"`   // the words of that link
}

type Row struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type Quote struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

// notice is a notice made of its card; Body is the card as markdown lines,
// in full (the card shows the first six rows and cuts long text).
func notice(kind, level, title string, c Card) Notice {
	return Notice{Kind: kind, Level: level, Title: title, Body: c.lines(), Card: &c}
}

func (c Card) lines() string {
	out := []string{}
	if c.Desc != "" {
		out = append(out, `<font color="comment">`+c.Desc+`</font>`)
	}
	if c.Big != "" {
		out = append(out, "> "+c.BigOf+"："+c.Big)
	}
	for _, r := range c.Rows {
		out = append(out, "> "+r.Key+"："+r.Value)
	}
	for _, line := range strings.Split(c.Text, "\n") {
		if line != "" {
			out = append(out, "> "+line)
		}
	}
	if c.Quote != nil {
		out = append(out, "> "+c.Quote.Title+"："+c.Quote.Text)
	}
	return strings.Join(out, "\n")
}

// The source line: the level in its colour (red, green, black; 信息 grey).
var (
	levelColor  = map[string]int{"严重": 2, "恢复": 3, "提醒": 1}
	levelSource = map[string]string{"严重": "豆播AI · 严重", "提醒": "豆播AI · 提醒", "恢复": "豆播AI · 已恢复"}
)

// templateCard is the notice as a text_notice card, each part within the
// length 企业微信 suggests (cut with "…" counted). Identifiers in rows (task
// and order numbers, 32 characters) stay whole.
func (x Notice) templateCard(site string) map[string]any {
	c := x.Card
	link := strings.TrimRight(site, "/") + "/#" + first(c.Page, "monitor")
	title := map[string]string{"title": clipRunes(x.Title, 25)}
	if c.Desc != "" {
		title["desc"] = clipRunes(c.Desc, 29)
	}
	card := map[string]any{
		"card_type":   "text_notice",
		"source":      map[string]any{"desc": first(levelSource[x.Level], "豆播AI"), "desc_color": levelColor[x.Level]},
		"main_title":  title,
		"card_action": map[string]any{"type": 1, "url": link},
		"jump_list":   []map[string]any{{"type": 1, "title": clipRunes(first(c.Go, "打开后台"), 12), "url": link}},
	}
	if c.Big != "" {
		// A figure is never cut (1,234,567… would read as another number).
		card["emphasis_content"] = map[string]string{"title": c.Big, "desc": clipRunes(c.BigOf, 14)}
	}
	if c.Text != "" {
		card["sub_title_text"] = clipLines(c.Text, 111)
	}
	if len(c.Rows) > 0 {
		rows := []map[string]string{}
		for _, r := range c.Rows[:min(len(c.Rows), 6)] {
			rows = append(rows, map[string]string{"keyname": r.Key, "value": clipRunes(r.Value, 39)})
		}
		card["horizontal_content_list"] = rows
	}
	if c.Quote != nil {
		card["quote_area"] = map[string]any{"type": 0, "title": c.Quote.Title, "quote_text": clipRunes(c.Quote.Text, 111)}
	}
	return map[string]any{"msgtype": "template_card", "template_card": card}
}

// clipLines cuts each line to its share of n, so a long first line does not
// push the next one out.
func clipLines(text string, n int) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = clipRunes(line, n/len(lines)-1)
	}
	return strings.Join(lines, "\n")
}

// Deliver sends a notice: its card when there is one and the admin's
// address is known; markdown otherwise, or when 企业微信 refuses the card
// itself (it surely did not arrive, so the markdown is not a second copy).
func Deliver(ctx context.Context, client HTTPDoer, cfg Config, x Notice) error {
	_, err := deliver(ctx, client, cfg, x)
	return err
}

// deliver is Deliver, with the card's refusal when it went as markdown for
// that (one more request). A refusal that is not about the card (the robot's
// limit, busy, a bad Webhook) is returned as it is, to be tried again.
func deliver(ctx context.Context, client HTTPDoer, cfg Config, x Notice) (refused *refusal, err error) {
	if client == nil {
		client = defaultHTTP
	}
	if x.Card != nil && cfg.Site != "" {
		err = post(ctx, client, cfg.Webhook, x.templateCard(cfg.Site))
		if !errors.As(err, &refused) || !refused.aboutCard() {
			return nil, err
		}
	}
	return refused, Send(ctx, client, cfg.Webhook, x.Markdown())
}
