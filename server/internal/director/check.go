package director

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"doubo/server/internal/core"
)

// File is one file of the project.
type File struct {
	Kind    string  // image, video or audio
	Shows   string  // of a picture: 人物照, 商品图, 场景图 or 其他, as it was seen; "" if nobody looked
	Note    string  // what it was seen to show
	Seconds float64 // of a video or a sound
	Frame   float64 // of a video: its width by its height
	Key     string  // of a picture: the same for two that are one file
}

// Facts are what a plan is checked against. They come from the project and the
// model catalog, never from a reading of what the user meant.
type Facts struct {
	Files    map[string]File     // by label: 图片1, 视频1, 音频1
	Attached []string            // those of this message
	Brought  []string            // of these, what the server added: a work that the user spoke of
	Said     []string            // what the user has written, this message last
	Rows     []string            // the numbered rows of this message, see Numbered
	Ways     map[string][]string // the ways open to change each video: recast, ref, edit
	Picked   map[string]string   // who is replaced by which picture, where the user picked that in the app's own list
	Makers   []Maker             // the models that make videos
	Pictures []Maker             // and those that make pictures
	Loud     bool                // no video can be sent without its sound
	Title    string              // that of the plan at hand
	Stood    []Line              // what is said in it
	Swapped  []Swap              // who is replaced in it
	Last     *Plan               // all of it, nil where only its card is known
	Tried    string              // the mode that the newest video of an original was made in
	Made     string              // what became of it
	Told     string              // what the model has told the user of the plan
}

// Problem is something for the model to put right. Hard ones keep the plan
// from being made; of others the model is told once, and may stand by what it
// wrote.
type Problem struct {
	Hard bool
	Text string
	Kind string // of one that is told in other words as the plan gets better; told once all the same
	User string // the same for the user, if the model does not get round it
}

func hard(text string) Problem { return Problem{Hard: true, Text: text} }
func soft(text string) Problem { return Problem{Text: text} }

// Key tells doubts apart.
func (p Problem) Key() string {
	if p.Kind != "" {
		return p.Kind
	}
	return p.Text
}

// Check is what does not add up in a plan. spokenNot: rows of this message that
// the model says are not to be spoken. e: the edit that made it of the plan
// before, nil for a new one.
func (f Facts) Check(p, before Plan, spokenNot []int, e *Edit) []Problem {
	out := f.check(p, before, spokenNot, e)
	if e == nil {
		return out
	}
	// What stood in the plan before was settled when that was made: another
	// length than the original's is not asked about with every change after it.
	f.Rows, f.Attached, f.Said = nil, nil, f.Said[:max(0, len(f.Said)-1)]
	was := f.check(before, before, nil, &Edit{})
	return slices.DeleteFunc(out, func(one Problem) bool {
		return !one.Hard && one.Kind != "again" && slices.ContainsFunc(was, func(w Problem) bool { return w.Text == one.Text })
	})
}

func (f Facts) check(p, before Plan, spokenNot []int, e *Edit) (out []Problem) {
	out = append(out, f.files(p, before, e)...)
	out = slices.Concat(out, turned(p), worded(p), himself(p), f.faceless(p), f.crossed(p, e), f.letters(p))
	if p.Kind == "image" {
		if strings.TrimSpace(p.Picture) == "" {
			out = append(out, hard("图片方案要在 picture 里写完整的画面描述。"))
		}
		if p.Original != nil {
			out = append(out, hard(notFromVideo(p.Original.Video)))
		}
		return append(out, f.sizes(p, f.Pictures)...)
	}
	out = append(out, f.sizes(p, f.Makers)...)
	if o := p.Original; o != nil {
		out = append(out, f.original(p, e)...)
		if o.Use == "change" {
			if out = append(append(out, f.words(p, before, e)...), f.given(p, spokenNot, e == nil)...); e != nil && len(o.Lines) > 0 {
				out = append(out, f.lost(p, before, e)...)
			}
			return append(append(out, f.dropped(p, before)...), f.strangers(p, before)...)
		}
	}
	if n := len(p.Shots); n == 0 {
		return append(out, hard("没有写 shots，也没有写在原片上改什么：新拍的视频要写 shots；在项目里的视频上换人、改东西，要填 original（use=change）。"))
	} else if n > 12 {
		out = append(out, hard(fmt.Sprintf("镜头最多 12 个，现在有 %d 个。把连着的合并，台词一句不少。", n)))
	}
	seen := map[string]int{}
	for i, s := range p.Shots {
		picture := bare(s.Picture)
		if picture == "" {
			out = append(out, hard(p.shot(i)+"没有写画面。"))
		} else if was := seen[picture]; was > 0 && (len([]rune(picture)) > 8 || len([]rune(picture)) > 3 && e != nil && e.draws(s.Picture)) {
			out = append(out, sameTwice(p, before, e, was-1, i))
		}
		seen[picture] = i + 1
	}
	if p.Original == nil {
		out = append(out, astray(p)...)
	}
	out = slices.Concat(out, p.unseen(), p.mouthed(), f.seconds(p, before), f.recordings(p))
	out = append(out, f.series(p)...)
	out = append(out, f.words(p, before, e)...)
	out = append(out, f.twice(p, before)...)
	out = append(out, f.given(p, spokenNot, e == nil)...)
	if e == nil {
		return append(out, f.unkept(p)...)
	}
	return slices.Concat(out, lingers(before, *e), f.lost(p, before, e), stale(p, before), outdated(p, before, e))
}

// draws: the edit writes this picture into some shot.
func (e Edit) draws(picture string) bool {
	return slices.ContainsFunc(e.Shots, func(s ShotEdit) bool { return s.Picture != nil && bare(*s.Picture) == bare(picture) })
}

// sameTwice: two shots show the very same, as when the picture of one was
// written into another by mistake. That one is told what it was.
func sameTwice(p, before Plan, e *Edit, a, b int) Problem {
	text := p.shot(a) + "和" + p.shot(b) + "的画面一模一样。"
	if e != nil {
		for _, s := range e.Shots {
			if s.changes() && s.Picture != nil && bare(*s.Picture) == bare(p.Shots[b].Picture) && s.No <= len(before.Shots) && s.No > 0 && bare(before.Shots[s.No-1].Picture) != bare(*s.Picture) {
				return hard(text + "第 " + itoa(s.No) + " 镜原来是「" + before.Shots[s.No-1].Picture + "」：没让改它的画面，就把 picture 写回这一句；是要改，就写成两个不同的画面。")
			}
		}
	}
	return hard(text + "写成两个不同的画面，或者合成一镜。")
}

// shot is what the shot at that place is called in an edit, which goes by the
// numbers before it.
func (p Plan) shot(i int) string {
	if c := p.Shots[i].called; c != "" {
		return c
	}
	return fmt.Sprintf("第 %d 镜", i+1)
}

// turned: the plan's words are for a picture the other way round than its ratio.
func turned(p Plan) []Problem {
	wide, words := p.Ratio == "16:9" || p.Ratio == "4:3", []string{"竖屏", "竖版", "竖构图", "9:16"}
	if !wide && p.Ratio != "9:16" && p.Ratio != "3:4" {
		return nil
	} else if !wide {
		words = []string{"横屏", "横版", "横构图", "16:9"}
	}
	for _, one := range []struct{ name, text string }{{"style", p.Style}, {"camera", p.Camera}, {"picture", p.Picture}, {"rules", strings.Join(p.Rules, "；")}} {
		for _, word := range words {
			if strings.Contains(one.text, word) {
				return []Problem{soft("ratio 是 " + p.Ratio + "，但 " + one.name + " 里写着「" + word + "」，改成一致。")}
			}
		}
	}
	return nil
}

// worded: a plan that has no words on its picture, and some that are to be
// there; or new captions laid over the original's, which are to stay.
func worded(p Plan) []Problem {
	if p.changes() && (p.Captions == "none" || p.Captions == "speech") && slices.ContainsFunc(p.Original.Stays, func(s string) bool { return strings.Contains(s, "字幕") && !besides.MatchString(s) }) {
		return []Problem{soft("stays 里写了保留原片的字幕，captions 又填了 " + p.Captions + "，两句打架。原片的字幕要留着，就把 captions 设成 null；要去掉或换成新的，就从 stays 里拿掉。")}
	}
	if p.Letters != "" && p.Captions == "" && p.Kind == "video" && !slices.ContainsFunc(p.given(), onCaptions) {
		return []Problem{soft("captions_look 写了字的样子（" + p.Letters + "），captions 却没有要字。要给说的话配字幕，captions 填 speech；只打出某几个字，填 only；都不要，就把 captions_look 设成 null。")}
	}
	if at := slices.IndexFunc(p.given(), anew.MatchString); at >= 0 && p.Captions == "speech" {
		return []Problem{soft("changes 里写了字幕的内容（" + p.Original.Changes[at] + "），captions 又填了 speech（说的每一句话都上字幕），两句打架。只要写明的那几句，captions 改成 only；要的是给说的话配字幕，就把那条 changes 去掉。")}
	}
	if p.Captions == "only" && !p.changes() && p.Kind == "video" && !slices.ContainsFunc(p.Shots, func(s Shot) bool {
		return inQuotes.MatchString(s.Picture) || written.MatchString(s.Picture) || unquoted.MatchString(s.Picture)
	}) {
		return []Problem{soft("captions 填了 only（画面上打出某几个字），镜头的 picture 里却没有写打出哪几个字。把那几个字用引号原样写进对应的镜头；不用打字就把 captions 设成 null。")}
	}
	if words := p.laid(); words != "" && p.Captions == "none" && p.Kind == "video" {
		return []Problem{soft("captions 填了 none（不出现字幕和后加的文字），画面里却写着要打上「" + words + "」，两句打架。要有这几个字，captions 改成 only；不要字，就把它从画面里删掉。")}
	}
	if at := slices.IndexFunc(p.Asks, core.BansCaptions); at >= 0 && p.Captions == "" && !slices.ContainsFunc(append(slices.Clone(p.Rules), p.given()...), core.BansCaptions) {
		return []Problem{soft("asks 里记着「" + p.Asks[at] + "」，captions 却没有填，这条要求就漏了。不要字幕就填 none，只打出某几个字就填 only；后来用户又要字幕了，就把这条从 asks 里拿掉。")}
	}
	return nil
}

// onCaptions: a change is of the captions, and has some.
func onCaptions(change string) bool {
	return strings.Contains(change, "字幕") && !besides.MatchString(change) && !core.BansCaptions(change)
}

// besides: "除字幕外的其他画面" is not the captions.
var besides = regexp.MustCompile(`除|以外|之外|不含|不包括`)

// anew: a change that says what the captions are to say.
var anew = regexp.MustCompile(`字幕[^，。；]{0,6}(?:改|换|写)[成为]?\s*[：:“「"]`)

// given is what is to be otherwise in an original.
func (p Plan) given() []string {
	if p.Original == nil {
		return nil
	}
	return p.Original.Changes
}

// sizes: the sharpness and the format asked for are such that some model makes.
func (f Facts) sizes(p Plan, makers []Maker) (out []Problem) {
	for _, one := range []struct {
		asked string
		of    func(Maker) []string
	}{{p.Resolution, func(m Maker) []string { return m.Sizes }}, {p.Ratio, func(m Maker) []string { return m.Ratios }}} {
		can := []string{}
		for _, m := range makers {
			for _, r := range one.of(m) {
				if !slices.Contains(can, r) {
					can = append(can, r)
				}
			}
		}
		if one.asked != "" && len(can) > 0 && !slices.ContainsFunc(can, func(r string) bool { return strings.EqualFold(r, one.asked) }) {
			out = append(out, Problem{Hard: true, Text: "现在没有模型能做 " + one.asked + "，能做的是 " + strings.Join(can, "、") + "。选最接近的，并在 reply 里如实告诉用户。",
				User: "现在做不了 " + one.asked + "，能做的是 " + strings.Join(can, "、") + "。"})
		}
	}
	return out
}
