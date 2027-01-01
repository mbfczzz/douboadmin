package director

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// words: a line that is nearly what the user wrote is what the user wrote.
func (f Facts) words(p, before Plan, e *Edit) (out []Problem) {
	said := []string{}
	for _, l := range before.Lines() {
		said = append(said, bare(l.Text)) // passed before
	}
	for _, m := range f.Said {
		said = append(said, bare(m), bare(cue.ReplaceAllString(m, "")))
	}
	for _, l := range p.Lines() {
		words := bare(l.Text)
		if words == "" || slices.ContainsFunc(said, func(m string) bool { return strings.Contains(m, words) }) {
			continue
		}
		// In an edit a line of before that is another now is seen by lost.
		if theirs, now := f.nearest(l.Text); theirs != "" && (e == nil || now) {
			out = append(out, Problem{Kind: "wording of " + theirs, // told once, however it is written anew
				Text: fmt.Sprintf("台词「%s」和用户写的「%s」不一样。用户给的话要逐字照用；是用户让你改写的才保持不变。", l.Text, theirs)})
		}
	}
	return out
}

// theirs: the user wrote this line.
func (f Facts) theirs(words string) bool {
	return words != "" && slices.ContainsFunc(f.Said, func(m string) bool { return strings.Contains(bare(m), words) })
}

// twice: a line of the user's that somebody says more often than they wrote it.
func (f Facts) twice(p, before Plan) (out []Problem) {
	times, was := map[string]int{}, map[string]int{}
	for _, l := range before.Lines() {
		was[l.Who+"："+bare(l.Text)]++
	}
	for _, l := range p.Lines() {
		words := bare(l.Text)
		who := l.Who + "：" + words
		if times[who]++; times[who] != 2 || was[who] > 1 || len([]rune(words)) < 4 || !f.theirs(words) ||
			slices.ContainsFunc(f.Said, func(m string) bool { return strings.Count(bare(m), words) > 1 }) {
			continue
		}
		out = append(out, soft("台词「"+l.Text+"」在方案里说了两遍，用户只写了一遍。多出来的那句去掉，原来那一镜的台词要恢复。"))
	}
	return out
}

// lost: lines that the user wrote are in the plan no longer, or other words
// stand in their place. They may have asked for that; or the model meant to
// change something else, or took out the wrong one. What this message has of
// the new words settles it.
func (f Facts) lost(p, before Plan, e *Edit) (out []Problem) {
	now, was, meant, mixed := "", "", "", false
	for _, l := range p.Lines() {
		now += bare(l.Text) + "|"
	}
	for _, l := range before.Lines() {
		was += bare(l.Text) + "|"
	}
	for _, s := range e.Shots {
		if s.No > 0 && s.No <= len(before.Shots) && (s.Do == "remove" || s.Lines != nil && len(*s.Lines) == 0) {
			for _, l := range before.Shots[s.No-1].Lines {
				meant += bare(l.Text) + "|"
				mixed = mixed || slices.Index(before.Lines(), l) != s.No-1 // 第三句 is not in the third shot
			}
		}
	}
	whole := strings.ReplaceAll(now, "|", "") // a line may be said in two shots
	fresh := slices.DeleteFunc(p.Lines(), func(l Line) bool { return strings.Contains("|"+was, "|"+bare(l.Text)+"|") })
	other, gone := []string{}, []string{}
	for _, l := range before.Lines() {
		words := bare(l.Text)
		if !f.theirs(words) || strings.Contains(whole, words) {
			continue
		}
		best, most := -1, 0.0
		for i, n := range fresh {
			new := bare(n.Text)
			if strings.Contains(was, new) && !strings.Contains(words, new) { // a part of another line, which is said in two shots now
				continue
			}
			if like := alike([]rune(words), []rune(new)); n.Who == l.Who && (best < 0 || like > most) {
				best, most = i, like
			}
		}
		switch {
		case best >= 0:
			if n := fresh[best]; !f.theirs(bare(n.Text)) && !f.spokenOf(n.Text, words) {
				other = append(other, "「"+l.Text+"」变成了「"+n.Text+"」")
			}
			fresh = slices.Delete(fresh, best, best+1)
		case strings.Contains(meant, words):
			gone = append(gone, "「"+l.Text+"」")
		default:
			out = append(out, soft("这次改动把用户给的台词「"+l.Text+"」去掉了。用户要求去掉才这样，否则加回原来的位置。"))
		}
	}
	if len(other) > 0 && !rewrote.MatchString(f.Told) {
		out = append(out, Problem{Kind: "other words", Text: "用户写的台词换了词：" + strings.Join(other, "；") + "。是他让你改词的就保持这样；他没让改字（比如只是嫌镜头长、嫌念得快），就恢复原话。"})
	}
	if len(gone) > 0 && (mixed && len(p.Lines()) > 0 || !tookOut.MatchString(f.Told)) {
		out = append(out, Problem{Kind: "gone", Text: "核对一下：这次去掉的是用户给的台词" + strings.Join(gone, "") + "。用户要去掉的就是它吗？是就保持这样，不是就改对（第几句看 nth，不是第几镜）。"})
	}
	return out
}

// What the model tells the user of it says whether it meant to: words that it
// took out or wrote anew by mistake it does not speak of.
var (
	tookOut = regexp.MustCompile(`删|拿掉|取消|去掉|精简|合并|(?:词|旁白|口播|句|话)[^，。；！]{0,8}(?:不说|不要|去了|缩|压|减|换成)|只[留剩保说]`)
	rewrote = regexp.MustCompile(`(?:词|旁白|口播|文案|句|话|说法)[^，。；！]{0,12}(?:改|换|精简|缩|压|减|调|翻|更)|(?:改|换|精简|缩|压|减|调|翻|更)[^，。；！]{0,12}(?:词|旁白|口播|文案|句|话|说法|口语|口吻|方言|英[文语])`)
)

// unkept: a new plan that has most of what the user wrote for the one at hand, or
// its title, was made of that, and leaves some of it out. One that has little of
// it is another work.
func (f Facts) unkept(p Plan) []Problem {
	now, kept, gone := "", 0, []string{}
	for _, l := range p.Lines() {
		now += bare(l.Text) + "|"
	}
	for _, l := range f.Stood {
		switch words := bare(l.Text); {
		case !f.theirs(words):
		case strings.Contains(now, words):
			kept++
		default:
			gone = append(gone, "「"+l.Text+"」")
		}
	}
	if len(gone) == 0 || kept < len(gone) && (p.Title == "" || p.Title != f.Title) || tookOut.MatchString(f.Told) {
		return nil
	}
	return []Problem{soft("上一版里用户写的台词" + strings.Join(gone, "") + "，这版没有了。是用户让去掉的就保持这样；只是重写时漏了，就加回原来的位置。")}
}

// spokenOf: this message has the line, or what is new in it.
func (f Facts) spokenOf(words, was string) bool {
	if len(f.Said) == 0 {
		return false
	}
	now := bare(f.Said[len(f.Said)-1]) + bare(cue.ReplaceAllString(f.Said[len(f.Said)-1], ""))
	fresh := strings.Map(func(r rune) rune {
		if strings.ContainsRune(was, r) || strings.ContainsRune("一的了是就也都还在这那", r) { // such stand in any message
			return -1
		}
		return r
	}, bare(words))
	given := sentence.FindAllString(words, -1)
	if words = bare(words); strings.Contains(now, words) || len(given) > 0 && !slices.ContainsFunc(given, func(one string) bool { return !strings.Contains(now, bare(one)) }) {
		return true // it may have several of their sentences in one
	}
	for _, r := range fresh {
		if !strings.ContainsRune(now, r) {
			return false
		}
	}
	return fresh != ""
}
