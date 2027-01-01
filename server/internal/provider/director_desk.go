package provider

import (
	"context"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"doubo/server/internal/core"
	"doubo/server/internal/director"
	"doubo/server/internal/llm"
)

// numbered is an earlier plan: the number on its card, and what it says.
type numbered struct {
	card  int
	title string
	plan  director.Plan
	known bool   // it has its fields; else only the words of its card
	words string // the card's own JSON
}

// desk is what lies before the model for one turn.
type desk struct {
	facts    director.Facts
	plans    []numbered // oldest first; the last is the one at hand
	offer    director.Offer
	messages []any
	sent     handed
	lost     bool         // a new plan of this turn that was not kept, and has not come again
	shown    map[int]bool // the plans whose fields the model has before it, by number
	// A plan that passed and is read over: further changes go from there, and
	// from is the plan before this turn.
	passed *director.Plan
	from   director.Plan
	// cut takes a picture out of a video of the project, at a second of its so
	// many; nil where that cannot be done.
	cut    func(video string, at, seconds float64) (picture string, second float64)
	unread map[string]string // why there is no note on a video of this message
}

// taken is what came of a plan: its card, and what is open about it. A card
// with something open has only doubts against it; without one it cannot be made.
type taken struct {
	card string
	rest string // of the card, all but the model's own words
	open []string
	user []string // of what is open, in words for the user
	lost bool     // what was handed over could not be read, and is not kept
	plan *director.Plan
}

func refused(why string) taken { return taken{open: []string{why}, lost: true} }

// take reads what the model handed over, and words, what it wrote beside that.
// Several edits in one answer are one edit; of several plans there can be only
// one card. said: the doubts it was told of before, which are not raised again.
// last: none are.
func (d *desk) take(calls []llm.ToolCall, words string, said map[string]bool, last bool) taken {
	before, edit, problems, wrong := d.read(calls, words)
	if wrong != "" {
		return refused(wrong)
	} else if d.sent.same != "" {
		return taken{card: both(d.sent.text(), "```plan\n"+strings.TrimSpace(d.sent.same)+"\n```")}
	}
	plan := before
	if edit != nil {
		more := []director.Problem{}
		plan, more = edit.Apply(before)
		problems = append(problems, more...)
		if edit.Base+len(edit.Set)+len(edit.Shots) == 0 && d.sent.made == nil && claims(d.sent.text(), true) {
			problems = append(problems, director.Problem{Kind: "unchanged", Text: "这次的 set 和 shots 都是空的，方案一个字没有改，reply 却说改好了。要改，就把改动写进 set 或 shots；本来就不用改，reply 照实说。"})
		}
		if at := stillLasts.FindStringSubmatch(d.sent.text()); at != nil && plan.Kind == "video" && plan.Series == nil && plan.Duration > 0 && at[1] != strconv.Itoa(plan.Duration) {
			problems = append(problems, director.Problem{Kind: "still lasts", Text: fmt.Sprintf("reply 说总长还是 %s 秒，改完却是 %d 秒：总长跟着镜头变了。要保持 %s 秒，就在 set 里写 duration %s，别的镜头会匀出时间来；要变长变短，reply 照实说。", at[1], plan.Duration, at[1], at[1])})
		}
	}
	if d.sent.made != nil { // a new plan, however often it was put right
		before, edit = director.Plan{}, nil
	}
	if d.passed == nil {
		d.from = before
	}
	plan = plan.Tidy().Timed(before)
	d.facts.Told += "\n" + d.sent.text() // once is enough
	cut, none := d.faces(&plan)
	problems = append(append(problems, none...), d.facts.Check(plan, before, d.sent.not, edit)...)
	var got taken
	stuck := false
	for _, one := range problems {
		if one.Hard || !last && !said[one.Key()] {
			got.open = append(got.open, one.Text)
		}
		if one.User != "" {
			got.user = append(got.user, one.User)
		}
		said[one.Key()], stuck = true, stuck || one.Hard
	}
	if stuck {
		return got
	}
	card, notes, err := d.facts.Card(plan)
	if err != nil {
		got.open = append(got.open, err.Error())
		return got
	}
	if s := plan.Series; s != nil && !reflect.DeepEqual(s, d.from.Series) {
		notes = append(notes, s.Outline())
	}
	notes = append(notes, cut...)
	text := ownWords(d.sent.text())
	if text == "" {
		text = map[bool]string{true: "写好了，你看看这一版。", false: "改好了，你看看这一版。"}[d.sent.made != nil]
	}
	got.plan, got.rest = &plan, strings.Join(append(notes, "```plan\n"+card+"\n```"), "\n\n")
	got.card = core.FoldShots(text + "\n\n" + got.rest)
	return got
}

// ownWords is a reply without the sentences that the server puts beside a card:
// the model has read them in its answers of before, and says them again.
func ownWords(reply string) string {
	return strings.TrimSpace(serverNote.ReplaceAllString(reply, ""))
}

var serverNote = regexp.MustCompile(`人物对应：[^，。；\n]{1,20}换成(?:图片|视频)[0-9]+(?:，[^，。；\n]{1,20}换成(?:图片|视频)[0-9]+)+。\n*|` +
	`提醒：台词一共约 [0-9]+ 个字，正常语速要 [0-9]+ 秒左右，[^。\n]*。(?:想从容说完，[^。\n]*。)?\n*|` + regexp.QuoteMeta(core.RevoiceNote) + `\n*`)

// stillLasts is how long a film still is, as its maker tells the user.
var stillLasts = regexp.MustCompile(`(?:全片|总时?长|整[条片](?:视频|片子)?|[一总]共|全长)(?:的?时长|长度)?(?:都|也)?(?:仍然?|还|保持|不变)(?:是|为|在|保持)*[，,（(]?\s*(?:原来的?|之前的?)?\s*([0-9]{1,3})\s*秒`)

// retold is a plan that was read over and found right, with what the model says
// of it then, by the tool or in plain words: it has the plan before it as it came
// to be, and tells the seconds and what was changed as they are.
func (d *desk) retold(calls []llm.ToolCall, words string, good taken) string {
	said := ""
	if len(calls) == 0 && !markup.MatchString(words) {
		words, _, _ = strings.Cut(withoutPlan(words), "接下来：")
		if words = strings.TrimSpace(words); len([]rune(words)) > 40 { // "方案已更新，看卡片" says less than it had said
			said = words
		}
	}
	for _, c := range calls {
		var one director.Changed
		if _, err := director.Read(c.Name, c.Arguments, &one); err == nil {
			said = both(said, strings.TrimSpace(one.Reply))
		}
	}
	if short := strings.TrimSpace(withoutAside(said)); short != said { // what it says of its reading is not for the user
		if said = short; len([]rune(said)) < 15 {
			return good.card
		}
	}
	if d.sent.says(said, "", true, true); !chinese.MatchString(said) || !strings.Contains(said, "```") && foundRight.MatchString(said) || d.sent.text() == "" {
		return good.card
	}
	if text := ownWords(d.sent.text()); text != "" {
		return core.FoldShots(text + "\n\n" + good.rest)
	}
	return good.card
}

// markup is a call that came as text, half of it or wrongly written.
var markup = regexp.MustCompile(`</?\w+[^>]*>|` + namesTool.String())

// onReading is what it tells of its reading, to who asked for that.
var onReading = regexp.MustCompile(`对照用户|交给用户|通读|[都已经]核对过|用户的(?:话|要求|原话)[^，。！\n]{0,8}(?:看|核对|检查|对)过?|^(?:这版|这份)?(?:的)?方案没有?问题`)

// withoutAside is a reply without the clauses on that, and without the sentence
// where little is left of it.
func withoutAside(reply string) string {
	return unquoted(reply, func(s string) string {
		return sentenceOf.ReplaceAllStringFunc(s, func(one string) string {
			if !onReading.MatchString(strings.TrimSpace(one)) {
				return one
			}
			left := clauseOf.ReplaceAllStringFunc(one, func(c string) string {
				if onReading.MatchString(strings.TrimSpace(c)) {
					return ""
				}
				return c
			})
			if len([]rune(strings.TrimSpace(left))) < 11 && !strings.ContainsFunc(left, func(r rune) bool { return r >= 0xE000 && r < 0xF900 }) { // no block to copy either
				return ""
			}
			if cut := strings.TrimRight(left, "，,"); cut != left {
				return cut + "。"
			}
			return left
		})
	})
}

var (
	sentenceOf = regexp.MustCompile(`[^。！？!?\n]+[。！？!?]*\n*`)
	clauseOf   = regexp.MustCompile(`[^，,。！？!?\n]+[，,。！？!?]*\n*`)
)

// foundRight is said to who asked for the reading, not to the user.
var foundRight = regexp.MustCompile(`^(?:方案|这版|这份|都|全部)?(?:已经?)?(?:没有?(?:发现)?(?:什么)?问题|都对|核对|检查|通读|无误|不用改|无需|没有要改)`)

// openDesk lays out a turn: what the work is, the talk so far, how things
// stand, and what the user says now.
func (p *DirectChat) openDesk(ctx context.Context, j core.Job, m core.Model) (*desk, error) {
	session, err := loadSession(ctx, p.Store, j)
	if err != nil {
		return nil, chatNotice("对话暂时中断，请重新发送")
	}
	files := projectMaterials(ctx, p.Store, j, session.AgentSession)
	if !files.complete(session.AgentSession, j.Input) {
		return nil, chatNotice("项目素材暂时无法核对，请刷新项目后重试")
	}
	turns, err := directorTurns(ctx, p.Store, j)
	if err != nil {
		return nil, chatNotice("对话暂时中断，请重新发送")
	}
	content, unread, err := p.directorContent(ctx, withAgain(picturesAgain(ctx, p.Store, j, slices.Contains(m.ReferenceTypes, "image"))), m, files)
	if err != nil {
		return nil, err
	}
	p.pictureNotes(ctx, j) // looks at those not seen yet; the notes are read below
	d := &desk{facts: p.directorFacts(ctx, j, files), plans: plansOf(turns), cut: cutsFrom(ctx, p.Store, j, session, files), unread: unread}
	if n := len(d.plans); n > 0 {
		last := d.plans[n-1]
		if d.facts.Stood, d.facts.Title = last.plan.Lines(), last.title; last.plan.Original != nil {
			d.facts.Swapped = last.plan.Original.Swaps
		}
		if last.known {
			d.facts.Last = &last.plan
		}
	}
	talk, said := talkOf(turns, d.plans, files.names)
	message := j.Input.Prompt
	d.facts.Said = append(said, message)
	message, d.facts.Rows = director.Numbered(message)
	d.offer = director.Offer{Series: j.Input.AgentTurn.Film}
	skill, _ := core.AgentSkillByID(strings.Join(core.AgentPinned(session.ForTurn(j.Input)), ""))
	d.messages = []any{map[string]string{"role": "system", "content": director.Guide + core.AgentDirectorGuide(skill, j.Input.AgentTurn.Post)}}
	now := d.state(ctx, p.Store, j, files)
	if talk != "" { // first, so that what was sent before stays as it was for the provider's cache
		now = "【之前的对话】\n" + talk + "\n\n" + now
	}
	if d.facts.Rows != nil {
		now += "\n\n【用户这次说】（方括号里是行号，由系统加上）\n" + message
	} else {
		now += "\n\n【用户这次说】\n" + message
	}
	if len(content) > 0 {
		d.messages = append(d.messages, map[string]any{"role": "user", "content": append([]any{map[string]string{"type": "text", "text": now}}, content...)})
	} else {
		d.messages = append(d.messages, map[string]any{"role": "user", "content": now})
	}
	return d, nil
}

// directorContent are the pictures of this message, and those sent before that
// it speaks of ("我刚发的图你没看"), each behind its name: they come in the order
// in which they were picked. Its videos are watched, so that there is a note on
// them; unread is why there is none, by name.
func (p *DirectChat) directorContent(ctx context.Context, j core.Job, m core.Model, files projectFiles) (pictures []any, unread map[string]string, err error) {
	if len(j.Input.Assets) == 0 {
		return nil, nil, nil
	}
	refs, err := p.Assets(ctx, j)
	if err != nil {
		return nil, nil, materialError(err)
	}
	unread = map[string]string{}
	for i, r := range refs {
		name := ""
		if i < len(j.Input.Assets) {
			name = files.names[j.Input.Assets[i]]
		}
		if r.Type == "video" && name != "" {
			if told := p.videoNote(ctx, j, j.Input.Assets[i], r.URL); keptVideoNote(ctx, p.Store, j.UserID, j.Input.Assets[i]) == "" {
				unread[name] = strings.TrimPrefix(told, "【"+name+"】")
			}
		} else if r.Type == "image" && slices.Contains(m.ReferenceTypes, "image") {
			if name != "" {
				pictures = append(pictures, map[string]string{"type": "text", "text": name + "："})
			}
			pictures = append(pictures, map[string]any{"type": "image_url", "image_url": map[string]string{"url": r.URL}})
		}
	}
	return pictures, unread, nil
}
