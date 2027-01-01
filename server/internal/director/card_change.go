package director

import (
	"fmt"
	"maps"
	"math"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"doubo/server/internal/core"
)

// changed fills in a plan that puts something else into a video of the
// project. Its wording is the product's own, the same as 一键复刻 writes
// (core.EditInstructions); only who and what goes into it comes from the plan.
func (f Facts) changed(p Plan, fields map[string]any) error {
	others := core.BansCaptions(strings.Join(p.Original.Changes, "；")) // the original's own are to go
	p = p.timeless(0).lettered()                                       // its length is the original's: no stretch is one of this film's
	o := p.Original
	e := core.EditInstructions{Source: "@" + o.Video, NoCaptions: p.Captions == "none" || p.Captions == "" && slices.ContainsFunc(p.Rules, core.BansCaptions)}
	for _, c := range o.Changes {
		c = strings.TrimRight(strings.TrimSpace(tagged(c)), "。；，,")
		if kept, _, seen := (core.EditInstructions{Notes: []string{c}}).SortedNotes(); len(kept)+len(seen) > 0 {
			e.Notes = append(e.Notes, c)
		} else if c != "" { // core takes it for a sound; it is something to see, or the model had put it elsewhere
			e.Changes = append(e.Changes, c)
		}
	}
	if o.Sound != "" {
		e.Notes = append(e.Notes, o.Sound)
	}
	switch {
	case p.Captions == "speech": // over those that it may have, two would lie on each other
		e.Changes = append(e.Changes, "原来的字幕换成新的："+p.captioned())
	case p.Captions == "only" && others: // worded so that it is not taken for a ban on all
		e.Changes = append(e.Changes, "画面上只出现写明要打出的那几个字，字形清楚、一字不差，原片的其他字幕都不保留")
	}
	if p.Captions == "" && p.Letters != "" && slices.ContainsFunc(o.Changes, onCaptions) { // those that it has are to look so
		e.Changes = append(e.Changes, "字幕的样子："+strings.Trim(p.Letters, "。；，, "))
	}
	if p.Captions == "only" && p.Letters != "" {
		e.Changes = append(e.Changes, "打出的字："+strings.Trim(p.Letters, "。；，, "))
	}
	if o.silent() { // these words first in their row: the source is then sent without its sound (core.DropsSourceSound)
		e.Notes = append([]string{"去掉原声"}, e.Notes...)
	}
	lines := []string{}
	for _, l := range p.Lines() {
		// Of several, the one in a suit may have another thing on now.
		if at := slices.IndexFunc(o.Swaps, func(s Swap) bool { return s.Who == strings.TrimSpace(l.Who) }); at >= 0 && len(o.Swaps) > 1 {
			l.Who = o.Swaps[at].Who + "（换成@" + o.Swaps[at].To + "的人）"
		}
		lines = append(lines, ended(p.tells(l)))
	}
	e.Dialogue = strings.Join(lines, "")
	if len(o.Swaps) == 0 { // what is seen in a row of its own, what is heard in another
		kept, sound, seen := e.SortedNotes()
		e.Notes, e.Changes = append(kept, sound...), append(e.Changes, seen...)
	}
	e.Stay(append(o.kept(), p.ruled()...))
	keeps := func(what string) bool {
		return !slices.ContainsFunc(o.Swaps, func(s Swap) bool { return !slices.Contains(s.Keep, what) })
	}
	faces := []map[string]string{}
	for _, s := range o.Swaps {
		if e.AddPerson(s.Who, s.To); s.Wears == "" { // else what they have on there is not what they wear
			e.SetLook(s.To, f.Files[s.To].Note)
		}
		faces = append(faces, map[string]string{"role": s.Who, "image": "@" + s.To})
	}
	if len(faces) > 0 {
		e.KeepHair, e.KeepOutfit, e.KeepBody = keeps("hair"), keeps("outfit"), keeps("body")
		e.StyleEach(o.looks())
		after, err := e.PersonPrompt(true, core.MaxPlanPromptChars)
		if err != nil {
			return err
		}
		if s := f.Files[o.Video].Seconds; s > 0 && float64(p.Duration) > s+1.5 {
			after = core.RunsLonger(after)
		}
		fields["prompt"] = after
		fields["faceReplacement"] = map[string]any{"videoMode": "motion", "faces": faces}
	}
	otherLength := len(faces) == 0 && !f.follows(Plan{Original: o, Duration: p.Duration})
	otherFrame := len(faces) == 0 && !f.follows(Plan{Original: o, Ratio: p.Ratio})
	if otherLength {
		e.Changes = append(e.Changes, fmt.Sprintf("全片改成 %d 秒，动作完整、先后不变", p.Duration))
	}
	edit, err := e.Prompt(core.MaxPlanPromptChars)
	if err != nil {
		return err
	}
	if otherLength { // the product's own words have these stay
		edit = strings.Replace(edit, "光线和时长不变", "光线不变", 1)
	}
	if otherFrame {
		edit = strings.Replace(edit, core.ShotOrder+"、", "镜头顺序、运镜与节奏、", 1)
	}
	if fields["shots"] = []any{}; len(faces) == 0 {
		fields["prompt"] = edit
	} else {
		fields["editPrompt"] = edit
	}
	if fields["editVideo"] = "@" + o.Video; p.Duration > 0 {
		fields["duration"] = p.Duration
	} else if s := f.Files[o.Video].Seconds; s > 0 {
		fields["duration"] = int(math.Ceil(s - 0.05))
	}
	if frame := f.Files[o.Video].Frame; frame > 0 && p.Ratio == "" {
		fields["ratio"] = Shape(frame)
	}
	way := f.best(p)
	if way == core.RecastWay && len([]rune(edit)) > core.RecastPromptChars && slices.Contains(f.Ways[o.Video], "ref") {
		way = "ref"
	}
	if ways := f.Ways[o.Video]; slices.Contains(ways, "edit") || slices.Contains(ways, "recast") {
		fields["editMode"] = true
	}
	if fields["prefer"] = way; way == core.RecastWay {
		fields["recast"] = core.RecastSwap
	}
	return nil
}

// kept is what the user wants to stay, each in words that say so. What is heard
// goes with the rest of the sound where that is taken out, as they are told.
func (o Original) kept() (out []string) {
	for _, s := range o.Stays {
		s = strings.TrimRight(strings.TrimSpace(tagged(s)), "。；，,")
		if s == "" || o.silent() && core.NamesSound(s) {
			continue
		}
		if !says.MatchString(s) {
			s += "保持不变"
		}
		out = append(out, strings.NewReplacer("，", "、", ",", "、", "。", "、").Replace(s))
	}
	return out
}

// ruled is what is to hold all through a changed video, each in one clause, but
// for what other rows say: that it has no captions, and what becomes of its sound,
// where that is not what the rule wants.
func (p Plan) ruled() (out []string) {
	for _, r := range p.Rules {
		held := slices.DeleteFunc(parted(tagged(r)), func(one string) bool {
			return strings.TrimSpace(one) == "" || core.BansCaptions(one) || (core.NamesSound(one) || core.NamesSound(r) && strings.ContainsAny(one, "声音歌")) && !onLips.MatchString(one) && p.Original.silent() == asItWas.MatchString(one)
		})
		if len(held) > 0 {
			out = append(out, strings.Join(held, "、"))
		}
	}
	return out
}

// says: a text on what stays is more than its name.
var says = regexp.MustCompile(`不变|不动|[不别]|保留|保持|照旧|原样|一致|一样`)

// parted is a text by its clauses.
func parted(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune("，,。；;", r) })
}

// best is the way a card opens on: 复刻 for a swap and nothing else, 参考 for
// one with more to change, 编辑 where nobody is replaced; what is open of
// these, and what the user named before all.
func (f Facts) best(p Plan) string {
	o, follows := p.Original, f.follows(p)
	order := []string{"edit", "ref"}
	if o.silent() || !follows { // an edit keeps the sound, and the length and the frame of the original
		order = []string{"ref", "edit"}
	}
	if len(o.Swaps) > 0 {
		if order = []string{"ref", "edit"}; !f.more(p) && !o.silent() {
			order = []string{core.RecastWay, "ref", "edit"}
		}
	}
	for _, way := range append([]string{o.Way}, order...) {
		if way != "" && slices.Contains(f.Ways[o.Video], way) {
			return way
		}
	}
	return "edit"
}

// follows: it is as long and as wide as the original.
func (f Facts) follows(p Plan) bool {
	v := f.Files[p.Original.Video]
	return (p.Duration == 0 || p.Duration == int(math.Ceil(v.Seconds-0.05))) && (p.Ratio == "" || v.Frame <= 0 || p.Ratio == Shape(v.Frame))
}

// more: there is more to change than who is in it.
func (f Facts) more(p Plan) bool {
	o := p.Original
	return len(o.Changes)+len(o.Lines) > 0 || p.Captions != "" || !f.follows(p) || slices.ContainsFunc(o.Swaps, func(s Swap) bool { return s.Wears != "" })
}

// Ways are the modes that an original is changed in, as the app calls them.
var Ways = map[string]string{core.RecastWay: "复刻模式", "ref": "参考模式", "edit": "编辑模式"}

// again: this very swap has been made, and is planned once more with nothing
// else to be otherwise. Whether the user was not content with it, or wants
// another like it, is for the model to say: by the mode that it names.
func (f Facts) again(p Plan, e *Edit) []Problem {
	o := p.Original
	if f.Tried == "" || o.Way != "" || len(o.Swaps) == 0 || !slices.EqualFunc(o.Swaps, f.Swapped, func(a, b Swap) bool {
		return a.To == b.To && (f.Last == nil || reflect.DeepEqual(a, b))
	}) || f.Last != nil && p.asks() != f.Last.asks() || e != nil && e.Set["asks"] == nil && !strings.Contains(string(e.Set["original"]), `"swaps"`) || e != nil && slices.ContainsFunc(slices.Collect(maps.Keys(e.Set)), func(name string) bool { return name != "asks" && name != "original" }) { // "改成1080p", "标题换一个"
		return nil
	}
	others := []string{}
	for _, way := range []string{core.RecastWay, "ref", "edit"} {
		if way != f.Tried && slices.Contains(f.Ways[o.Video], way) && (way == "ref" || !o.silent()) { // only by reference does its sound go
			others = append(others, way+"（"+Ways[way]+"）")
		}
	}
	if len(others) == 0 {
		return nil
	}
	return []Problem{{Kind: "again", Text: "同样的换人上次用" + Ways[f.Tried] + "生成过（" + f.Made + "）。用户是对结果不满意才重新出的，way 就换成 " + strings.Join(others, " 或 ") + "，在 reply 里说这次换一种方式再试；只是再要一条，就保持这样。"}}
}

// asks is what a plan makes otherwise in an original, but for who is replaced
// and the mode.
func (p Plan) asks() string {
	o := Original{}
	if p.Original != nil {
		o = *p.Original
	}
	o.Way, o.Stays, o.Swaps = "", nil, nil
	return string(raw([]any{o, p.Ratio, p.Duration, p.Captions, p.Letters, p.Resolution}))
}

// looks are what each of those replaced keeps of the original's look and has on,
// nil where that is no more than the same kept by all.
func (o Original) looks() (out []string) {
	same := true
	for _, s := range o.Swaps {
		words, look := []string{}, []string{}
		for _, one := range [][2]string{{"hair", "发型"}, {"body", "身形"}, {"outfit", "服装"}} {
			if slices.Contains(s.Keep, one[0]) && (one[0] != "outfit" || s.Wears == "") {
				words = append(words, one[1])
			}
		}
		if len(words) > 0 {
			look = append(look, "保留原片"+strings.Join(words, "、"))
		}
		if s.Wears != "" {
			look = append(look, "穿"+strings.TrimRight(tagged(s.Wears), "。；，"))
		}
		out = append(out, strings.Join(look, "、"))
		same = same && s.Wears == "" && out[0] == out[len(out)-1]
	}
	if same {
		return nil
	}
	return out
}

// Shape is the ratio on sale that a picture of that width by height is nearest to.
func Shape(frame float64) string {
	best, off := "9:16", math.Inf(1)
	for name, is := range map[string]float64{"9:16": 9.0 / 16, "16:9": 16.0 / 9, "1:1": 1, "3:4": 3.0 / 4, "4:3": 4.0 / 3, "21:9": 21.0 / 9} {
		if d := math.Abs(math.Log(frame / is)); d < off {
			best, off = name, d
		}
	}
	return best
}

// WhoIsWho tells the user who was given which picture, where there are several
// to mix up.
func (p Plan) WhoIsWho() string {
	if p.Original == nil || len(p.Original.Swaps) < 2 {
		return ""
	}
	list := []string{}
	for _, s := range p.Original.Swaps {
		list = append(list, s.Who+"换成"+s.To)
	}
	return "人物对应：" + strings.Join(list, "，") + "。"
}
