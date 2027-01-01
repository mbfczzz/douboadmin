package core

import (
	"encoding/json"
	"regexp"
	"strings"
	"unicode/utf8"
)

// A video plan's prompt, as the model writes it, tells its shots in order
// (镜头1、镜头2 …) without the seconds, which only the card has (agentContract,
// after the Seedance prompt guide). Users are used to reading "几秒到几秒" with
// what happens then, and the light, the colours and the camera work each in
// a row of its own. So the reply that is saved has these added to what the model wrote, and nothing of that is changed: each 镜头N
// is followed by when it runs, taken from the card's shots (the two always
// agree, and an older mini-program adds no shot a second time), and the three
// rows stand at the end, from the plan's light, color and camera. A
// plan that edits an original or replaces somebody in it is written by other
// rules and stays as it is, and so does one made after a video. What is
// added is taken off again wherever a prompt is read, and the seconds where a
// film does not go by them (plan_timed_off.go): every other rule sees the
// prompt as the model wrote it.

// TimedGuide has the model give them apart, in a turn that may plan a video
// of its own (not a part of a drama: that has rules, and a join, of its own;
// nor 一键复刻, whose plans are made after a video). What each is to say
// follows the prompt skills it is taken from (docs/agent-prompt-methods.md):
// a light by its source, side, warmth and shadow, colours by what they lie
// on, a camera move from its first framing to where it stops. It is
// short: what a turn is held for leaves little room (billing.ChatSystemChars).
const TimedGuide = "\n【时间与三行】新拍视频的 JSON 同时填三项，取自正文，不另加剧情、秒数或编号素材。系统把三项和起止秒数写进 prompt。换人、编辑原片和图片方案不填。" +
	"light：现场主光来源、方向和软硬，光擦过哪处、阴影留在哪里、明暗变化由什么触发。同场不跳光。" +
	"color：主辅色各落在哪，点色把视线引向何处，保护肤色和商品本色。" +
	"camera：逐镜从何景别和角度开始，因哪个动作以什么速度跟到哪里、何时停稳。每镜一种，固定就只写构图与焦点，不能同时推拉。三项与正文逐镜对齐。"

// timedRows are the rows added, and the plan's field each comes from.
var timedRows = []struct{ tag, field string }{{"【光线】", "light"}, {"【色彩】", "color"}, {"【运镜】", "camera"}}

// everRows are those that plans were ever told with: one made before still
// has its 【衔接】, which comes off with the others and is not added again.
var everRows = append(timedRows[:len(timedRows):len(timedRows)], struct{ tag, field string }{"【衔接】", "join"})

const (
	shotsRow  = "【时间轴】" // heads the shots of a prompt that numbers none
	shotBar   = "｜"
	timedRune = 600 // as long as a row may be: a few words on each of as many shots as a card shows
)

var (
	// shotMarked is a 镜头N with its seconds behind it, in the form they are
	// added here (seconds that a model writes in a form of its own are the
	// prompt's, as they always were); shotName a 镜头N wherever it stands;
	// shotTimed a row of the shots listed under shotsRow.
	shotMarked = regexp.MustCompile(`(镜头\s*(?:[0-9]+|[一二三四五六七八九十]+))（[0-9]{2,}(?:\.[0-9]+)?—[0-9]{2,}(?:\.[0-9]+)?秒）`)
	shotName   = regexp.MustCompile(`镜头\s*(?:([0-9]+)|([一二三四五六七八九十]+))`)
	shotOpens  = regexp.MustCompile(`^(?:[（(][^（()）\n]{1,40}[）)]\s*)?[：:｜|]`)
	shotTimed  = regexp.MustCompile(`^[0-9][0-9.]*—[0-9][0-9.]*秒` + shotBar)
	timedLabel = regexp.MustCompile(`^(?:【(?:光线|色彩|运镜|衔接)】|(?:光线|色彩|运镜|衔接)[：:])\s*`)
)

// timedPlan is what of a plan decides whether and how it is told so.
type timedPlan struct {
	Kind, Prompt, EditVideo, EditPrompt string
	EditMode                            bool
	FaceReplacement                     json.RawMessage
	Folded                              bool // FoldShots joined some of its rows: they are no longer the prompt's shots
	Shots                               []struct{ Time, Scene, Line, Asset string }
}

// plain: the plan is a video made anew: not an edit of an original, not a
// person replaced in one, and not made after a video at all (the app may
// send such a plan as an edit of it, and its shots are the video's).
// A cast reference alone supplies no timing for the new scene.
func (p timedPlan) plain() bool {
	return (p.Kind == "video" || p.Kind == "视频" || p.Kind == "") && strings.TrimSpace(p.Prompt) != "" && p.EditVideo == "" && p.EditPrompt == "" && !p.EditMode &&
		len(p.FaceReplacement) == 0 && !containsAny(p.Prompt, "编辑@", "编辑 @", "\n"+subjectPriority+"将") &&
		(len(videoMentions(p.Prompt)) == 0 || strings.Contains(p.Prompt, pairIdentity))
}

// WithTimes is a reply whose video plan tells in its prompt when each shot
// runs, and its light, colours and camera work in rows of their own.
// room is how long a prompt of so many characters may become without a
// model that takes it now refusing it (nil: as long as any plan may be).
func WithTimes(reply string, room func(size int) int) string {
	if room == nil {
		room = func(int) int { return MaxPlanPromptChars }
	}
	return eachTimedPlan(reply, room)
}

// WithoutTimes is a reply whose plan has its prompt as the model wrote it.
func WithoutTimes(reply string) string { return eachTimedPlan(reply, nil) }

func eachTimedPlan(reply string, room func(size int) int) string {
	blocks := planFence.FindAllStringSubmatchIndex(reply, -1)
	for i := len(blocks) - 1; i >= 0; i-- {
		b := blocks[i]
		var fields map[string]json.RawMessage
		var plan timedPlan
		body := []byte(reply[b[4]:b[5]])
		if json.Unmarshal(body, &fields) != nil || json.Unmarshal(body, &plan) != nil || !plan.plain() {
			continue
		}
		prompt := untimedPrompt(plan, fields)
		if room == nil {
			prompt = plan.restoreClockLines(prompt)
		}
		same := true // the card is as it was
		if card, other := plan.aligned(prompt); room != nil && other {
			if told, _ := card.withSeconds(prompt); told != prompt {
				plan, fields["shots"], same = card, Data(card.rows()), false
			}
		}
		if room != nil {
			prompt = timedPrompt(prompt, plan, fields, min(MaxPlanPromptChars, room(utf8.RuneCountInString(prompt))))
		}
		if prompt == plan.Prompt && same {
			continue
		}
		fields["prompt"] = Data(prompt)
		reply = reply[:b[4]] + planText(fields) + reply[b[5]:]
	}
	return reply
}

// planText is a plan's fields as a model writes them: "&" and "<" as they
// are, since rules read titles and prompts in the text of a reply.
func planText(fields map[string]json.RawMessage) string {
	var out strings.Builder
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	if enc.Encode(fields) != nil {
		return string(Data(fields))
	}
	return strings.TrimSuffix(out.String(), "\n")
}

// withSeconds is a prompt that tells the seconds of the plan's shots, and
// these; the prompt as it is, and none, where they are not told. Nothing is
// added to one that the mini-program takes for a summary of the shots, or
// sends something along with (plan_timed_app.go).
func (p timedPlan) withSeconds(prompt string) (string, [][2]float64) {
	if spans := p.spans(); !p.summary(prompt) && !p.sentAlong(prompt) {
		if told := withShotTimes(prompt, p, spans); told != prompt {
			return told, spans
		}
	}
	return prompt, nil
}

// rowOf is the row that a field of the plan tells, "" for none.
func rowOf(raw json.RawMessage) string {
	text, _ := readRaw(raw).(string)          // a row is told in words
	if list, ok := readRaw(raw).([]any); ok { // or in a few of them
		for _, one := range list {
			if word, ok := one.(string); ok && strings.TrimSpace(word) != "" {
				text += strings.Trim(word, "；; 。") + "；"
			}
		}
		text = strings.TrimSuffix(text, "；")
	}
	if long := readText(text, timedRune); long != strings.TrimSpace(text) { // cut where a phrase ends
		text = strings.TrimRight(long[:max(strings.LastIndexAny(long, "。；，,;"), 0)], "。；，,; ")
	}
	text = timedLabel.ReplaceAllString(strings.Join(strings.Fields(text), " "), "")
	if text != "" && !endsWithAny(text, "。", "！", "？", "…", ".", "!", "?") {
		text += "。"
	}
	return text
}

// timedPrompt is a prompt with when each of its shots runs, and the rows, as
// far as they fit in limit characters: the seconds first, then each row.
// The mini-program goes on reading the plan as it did (plan_timed_app.go):
// nothing is added to a prompt that it takes for a summary of its shots or
// sends something along with, and a row only tells in words.
func timedPrompt(given string, plan timedPlan, fields map[string]json.RawMessage, limit int) string {
	prompt := strings.TrimRight(given, "\n ") // what is added stands right behind its last word
	if plan.summary(prompt) || plan.sentAlong(prompt) {
		return given
	}
	told, spans := plan.withSeconds(prompt)
	limit -= plan.linesAlong(prompt)
	if utf8.RuneCountInString(told) > limit {
		told, spans = prompt, nil // the seconds of the shots do not stand in it
	}
	out := told
	for _, row := range timedRows {
		text, name := rowOf(fields[row.field]), strings.Trim(row.tag, "【】")
		if text == "" || containsAny("\n"+prompt, "\n"+row.tag, "\n"+name+"：", "\n"+name+":") || !plan.plainRow(text, told, spans) {
			continue // nothing to tell, or the prompt has such a row of its own ("光线：…")
		}
		if more := out + "\n" + row.tag + text; utf8.RuneCountInString(more) <= limit {
			out = more
		}
	}
	if out == prompt {
		return given
	}
	return out
}
