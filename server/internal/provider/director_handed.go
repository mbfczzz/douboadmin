package provider

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"doubo/server/internal/director"
	"doubo/server/internal/llm"
)

// handed is what the model has handed over in this turn and was sent back: it
// puts that right without writing all of it again.
type handed struct {
	made  *director.Plan // a new plan
	edit  *director.Edit // the changes to that, or to one there was, in one
	not   []int          // rows that are not spoken
	reply string         // what the user is to read
	words string         // what it wrote beside a call: a title, the answer to a question
	same  string         // the card of the old way that is given once more as it stands
}

// text is what the user reads. What stands beside the call and not in the reply
// too, they have seen come, and it may be half of what they asked for.
func (h handed) text() string {
	if h.reply == "" {
		return h.words
	}
	return both(director.Unsaid(h.words, h.reply), h.reply)
}

// slight: it changes no more than can be counted, which needs no reading over.
func (h handed) slight() bool {
	if h.made != nil || h.edit == nil {
		return h.made == nil
	}
	for name := range h.edit.Set {
		if !slices.Contains([]string{"asks", "title", "duration", "fixed_total", "ratio", "resolution"}, name) {
			return false
		}
	}
	return len(h.edit.Shots) == 0
}

func both(parts ...string) string {
	return strings.Join(slices.DeleteFunc(parts, func(s string) bool { return s == "" }), "\n\n")
}

// toCopy is a text for the user to copy, in a block of its own, with its name.
var toCopy = regexp.MustCompile("(?s)(?:[^\\n`。！？!?]{1,24}[：:][ \\t]*\\n+)?```.*?```")

// takenBack is the end of a sentence on what it had told of that.
var takenBack = regexp.MustCompile(`[，,；;]\s*我(?:之前|刚才|前面|上面)(?:说|写|提)[^。！？!?\n]*?(?:不对|不准|有误|错)[^。！？!?，,\n]*`)

// aboutItself is a sentence on what was handed over before and not shown.
var aboutItself = regexp.MustCompile(`[^。！？!?\n]*(?:更正(?:一下|[：:，,])|上一条(?:说|里|回复)|刚才(?:交|那份|写错)|补正|重新交|系统(?:提示|核对|检查))[^。！？!?\n]*[。！？!?\n]*`)

// unquoted is a text with what it says in words of its own put through change: a
// line in quotes, a block to copy and what stands behind "最后一句改成：" are the user's.
func unquoted(text string, change func(string) string) string {
	held := []string{}
	text = change(theirs.ReplaceAllStringFunc(text, func(s string) string {
		held = append(held, s)
		return string(rune(0xE000 + len(held) - 1))
	}))
	for i, one := range held {
		text = strings.Replace(text, string(rune(0xE000+i)), one, 1)
	}
	return text
}

var theirs = regexp.MustCompile("(?s)```.*?```|“[^”]*”|「[^」]*」|『[^』]*』|(?:[改换]成|[说念问答喊]|台词|[这那]?句|词)(?:了|的?是|为)?[：:][^。！？!?\n`“「『]+")

var chinese = regexp.MustCompile(`\p{Han}{2}`)

// says takes in what the model tells the user with another answer of this
// turn. One that confirms what it had handed over adds to what it said then.
// After a change only that holds which comes with it, for the rest was said of
// a plan that nobody gets to see; but what was ordered to copy stays.
func (h *handed) says(reply, words string, again, changes bool) {
	if again { // they have read nothing that could be put right
		reply = strings.TrimSpace(unquoted(reply, func(s string) string { return aboutItself.ReplaceAllString(takenBack.ReplaceAllString(s, ""), "") }))
	}
	switch {
	case !again:
		h.reply, h.words = reply, words
	case !changes:
		if reply != "" {
			h.reply = both(director.Unsaid(h.reply, reply), reply)
		}
	default:
		parts := []string{reply}
		for _, block := range toCopy.FindAllString(h.words+"\n\n"+h.reply, -1) {
			if !strings.Contains(reply, "```") {
				parts = append(parts, block)
			}
		}
		h.reply, h.words = both(parts...), ""
	}
}

// read takes in the calls of an answer: the plan that they go from, and the
// edit that is made to it in this turn, nil for a plan that is new. wrong is why
// they cannot be read; then nothing of them is kept.
func (d *desk) read(calls []llm.ToolCall, words string) (before director.Plan, edit *director.Edit, doubts []director.Problem, wrong string) {
	name, again := calls[0].Name, d.sent.made != nil || d.sent.edit != nil || d.passed != nil
	words, _, _ = strings.Cut(withoutPlan(words), "接下来：")
	if words = strings.TrimSpace(words); !chinese.MatchString(words) { // "I need to call the tool": said to itself
		words = ""
	}
	switch {
	case slices.ContainsFunc(calls, func(c llm.ToolCall) bool { return c.Name != name }) || name == director.MakePlan && len(calls) > 1:
		return before, nil, nil, "一次只能交一份方案。用户要几条不同的作品，就先交第一条，在 reply 里说清还有哪几条，请他说「下一条」接着出。"
	case name == director.MakePlan:
		var made director.Made
		missed, err := director.Read(name, calls[0].Arguments, &made)
		if err != nil {
			return before, nil, nil, err.Error()
		}
		d.sent.made, d.sent.edit, d.sent.not, d.passed, d.lost = &made.Plan, nil, made.NotSpoken, nil, false
		d.sent.says(strings.TrimSpace(made.Reply), words, again, true)
		return made.Plan, nil, director.Missed(missed), ""
	case name != director.EditPlan:
		return before, nil, nil, "没有「" + name + "」这个工具。"
	}
	next, replies, not, missed := director.Edit{}, []string{}, []int(nil), []string{}
	for i, call := range calls {
		var one director.Changed
		lost, err := director.Read(name, call.Arguments, &one)
		if err != nil {
			return before, nil, nil, err.Error()
		}
		missed = append(missed, lost...)
		if i > 0 && d.number(one.Base) != d.number(next.Base) {
			return before, nil, nil, "一次只能改一份方案。先改一份，在 reply 里说清还有哪一份，请他说一声接着改。"
		}
		if reply := strings.TrimSpace(one.Reply); !slices.Contains(replies, reply) {
			replies = append(replies, reply)
		}
		if len(one.NotSpoken) > 0 {
			not = one.NotSpoken
		}
		next = next.And(one.Edit)
	}
	changes := len(next.Set)+len(next.Shots)+len(missed) > 0
	if d.lost && changes && next.Base == 0 { // it means the one that nobody has
		return before, nil, nil, "刚才那份新方案没有收到，补不了：用 make_plan 把它完整地重新交一遍。"
	}
	before, edit, doubts, wrong = d.edits(next, changes)
	if wrong != "" {
		return before, nil, nil, wrong
	}
	fits := edit.Fits(before)
	if d.sent.edit = &fits; not != nil {
		d.sent.not = not
	}
	if text := both(replies...); text != "" || d.passed == nil { // what was said of the plan that passed holds
		d.sent.says(text, words, again, changes)
	}
	return before, edit, append(doubts, director.Missed(missed)...), ""
}

// edits is the plan that an edit goes from, and that edit with what was handed
// over before in this turn. It adds to that, unless it starts anew from a plan
// by its number.
func (d *desk) edits(next director.Edit, changes bool) (before director.Plan, edit *director.Edit, doubts []director.Problem, wrong string) {
	was, again := d.sent.edit, next.Base == 0
	if d.passed != nil && (again || next.Base == d.number(0)) {
		if was != nil {
			next = was.Then(next)
		}
		return *d.passed, &next, nil, ""
	}
	d.passed = nil
	if d.sent.made == nil && was != nil && again { // it goes on with what it had begun
		next.Base = was.Base
	}
	base, known := d.base(next.Base)
	if d.sent.made != nil {
		if !known || again || next.Base == d.number(0) { // that has no number yet
			next.Base = 0
			if was != nil {
				next = was.Then(next)
			}
			return *d.sent.made, &next, nil, ""
		}
		d.sent = handed{not: d.sent.not} // of an older one, after all
	}
	switch {
	case !known && len(d.plans) == 0: // it takes this for the tool to write one with
		if next.Set["original"] == nil && len(next.Shots) == 0 && next.Set["picture"] == nil {
			return before, nil, nil, "还没有方案可以改，用 make_plan 写一份。"
		}
		d.sent.made = &director.Plan{Kind: "video"}
		next.Base = 0
		return *d.sent.made, &next, nil, ""
	case !known:
		old := d.foreign(next.Base)
		switch {
		case old == nil:
			return before, nil, nil, fmt.Sprintf("没有方案 #%d。有的是：%s。", next.Base, d.numbers())
		case !changes: // nothing is to be otherwise: the card as it stands
			d.sent.same = old.words
			return before, &next, nil, ""
		}
		return before, nil, nil, fmt.Sprintf("方案 #%d 是旧格式，edit_plan 改不了它。用 make_plan 完整重写一份：只改用户这次说的，其余的画面、台词、时长和画幅照抄。它的内容：\n%s", old.card, clipRunes(old.words, 12000))
	}
	if was != nil && d.number(was.Base) == d.number(next.Base) {
		// One that says most of it again leaves the rest out on purpose.
		if gone, all := was.Without(next); again || !changes || len(gone) == 0 || all-len(gone) < max(2, len(gone)) {
			next = was.Then(next)
		} else {
			doubts = []director.Problem{{Kind: "anew", Text: fmt.Sprintf("这次从方案 #%d 重新改，刚才交过的 %s 没有写，已经不算。漏了就补上（不填 base，只交漏的）；本来就不要了，就再调用一次 edit_plan，只写 reply。", d.number(next.Base), strings.Join(gone, "、"))}}
		}
	}
	if at := d.number(next.Base); d.shown != nil && !d.shown[at] && (len(next.Shots) > 0 || next.Set["cast"] != nil || next.Set["rules"] != nil || next.Set["original"] != nil) {
		d.shown[at] = true
		doubts = append(doubts, director.Problem{Kind: "unseen", Text: fmt.Sprintf("方案 #%d 的内容你还没看过，它是：\n%s\n对照它的镜头编号和原文，核对刚才交的改动：编号或原文不对的补正，都对就再调用一次 edit_plan，只写 reply。", at, base.Shown())})
	}
	return base, &next, doubts, ""
}

// number is that of the plan which a base stands for, 0 being the one at hand.
func (d *desk) number(base int) int {
	if n := len(d.plans); base == 0 && n > 0 {
		return d.plans[n-1].card
	}
	return base
}

// base is the plan of that number, 0 for the one at hand.
func (d *desk) base(card int) (director.Plan, bool) {
	at := d.number(card)
	for _, n := range slices.Backward(d.plans) {
		if n.card == at {
			return n.plan, n.known
		}
	}
	return director.Plan{}, false
}

// foreign is the plan of that number where only its card is known.
func (d *desk) foreign(card int) *numbered {
	at := d.number(card)
	for i, n := range slices.Backward(d.plans) {
		if n.card == at && !n.known {
			return &d.plans[i]
		}
	}
	return nil
}

func (d *desk) numbers() string {
	list := []string{}
	for _, n := range d.plans {
		list = append(list, fmt.Sprintf("#%d", n.card))
	}
	return strings.Join(list, "、")
}
