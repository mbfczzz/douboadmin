package director

import (
	"cmp"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
)

// seconds: the shots have the time that they need, and the film a length that
// is made.
func (f Facts) seconds(p, before Plan) (out []Problem) {
	if p.Duration < 1 {
		return []Problem{hard("没有写 duration。")}
	}
	if sum := lasts(p.Shots); p.FixedTimes && math.Abs(sum-float64(p.Duration)) > 0.1 {
		out = append(out, hard(fmt.Sprintf("各镜加起来是 %g 秒，duration 是 %d 秒，对不上。按用户定的时间改成一致。", sum, p.Duration)))
	}
	for i, s := range p.Shots {
		if p.FixedTimes && s.Seconds <= 0 {
			out = append(out, hard(p.shot(i)+"没有时长。"))
			break
		}
		need := s.needs()
		// Where all of it has to be said in a hurry, one shot is no matter of its own.
		if !p.FixedTimes && (!s.holds() || !p.unhurried()) || s.Seconds <= 0 || s.Seconds >= need-1.5 || slices.ContainsFunc(before.Shots, func(b Shot) bool { return b.Seconds == s.Seconds && b.said() == s.said() }) {
			continue
		}
		asked := "用户真的说了这一镜几秒才写 seconds；没说就写成 0，系统会按台词分配时间。"
		if p.FixedTimes {
			asked = "用户真的说了从几秒到几秒才填 fixed_times；没说就填 false，系统会按台词分配时间。"
		}
		out = append(out, Problem{Kind: "tight", Text: p.shot(i) + fmt.Sprintf("有 %d 个字，只给了 %g 秒，正常要 %.0f 秒左右。", s.said(), s.Seconds, math.Ceil(need)) + asked})
		break
	}
	return append(append(out, f.total(p, before)...), f.length(p)...)
}

// part is some stretch of a recording: 用它的第2秒到第5秒.
var part = regexp.MustCompile(`[0-9]+\s*秒?\s*[-–—~～至到]\s*第?\s*[0-9]+\s*秒`)

// lingers: a shot that the user wants to see for longer is longer than it was.
func lingers(before Plan, e Edit) []Problem {
	for _, s := range e.Shots {
		if !s.Hold || !s.changes() || s.No < 1 || s.No > len(before.Shots) {
			continue
		}
		if was := before.Shots[s.No-1].Seconds; s.Seconds == nil || *s.Seconds <= was {
			return []Problem{{Kind: "hold", Text: fmt.Sprintf("第 %d 镜要多停一会儿（hold），秒数却没有比上一版的 %g 秒长。seconds 写大一些，时间从别的镜头匀。", s.No, was)}}
		}
	}
	return nil
}

// total: how long the film is, is the user's to say, and not to be changed on
// the way; where they did not, it is as long as what is said in it takes.
func (f Facts) total(p, before Plan) []Problem {
	if before.FixedTotal && p.Duration != before.Duration && !f.told(p.Duration) {
		return []Problem{soft(fmt.Sprintf("用户定过总长 %d 秒，这次的话里没有 %d 秒，方案却改成了 %d 秒。是他让加长或缩短的就保持这样；他没提时长，就把 duration 改回 %d（台词念不完时系统会提醒他）。", before.Duration, p.Duration, p.Duration, before.Duration))}
	}
	needs, longest, fits := p.ease(), 0, 0
	for _, m := range f.Makers {
		for _, s := range m.Seconds {
			if longest = max(longest, s); s >= needs && (fits == 0 || s < fits) {
				fits = s
			}
		}
	}
	if fits == 0 {
		fits = cmp.Or(longest, needs)
	}
	if p.FixedTotal || p.FixedTimes || p.unhurried() || fits <= p.Duration || before.Duration == p.Duration && before.ease() == needs {
		return nil
	}
	return []Problem{{Kind: "pace", Text: fmt.Sprintf("台词从容说完要 %d 秒左右，duration 只有 %d 秒。总时长是用户定的，就把 fixed_total 填 true、不改时长（系统会提醒他）；是你定的，就改成 %d 秒。", needs, p.Duration, fits)}}
}

// recordings: one of the user's own is heard from the shot that names it to its
// end, while the film still runs and nobody else talks; and whose voice it is has
// about as much to say there as it takes ("她做什么工作的？" is not eight seconds).
func (f Facts) recordings(p Plan) (out []Problem) {
	if len(f.length(p)) > 0 { // it has to be shorter anyway, or the film longer
		return nil
	}
	for _, n := range p.Files() {
		long := f.Files[n].Seconds
		if f.Files[n].Kind != "audio" || long <= 0 {
			continue
		}
		whose := ""
		if at := slices.IndexFunc(p.Cast, func(r Role) bool { return slices.Contains(r.Files, n) }); at >= 0 {
			whose = p.Cast[at].Name
		}
		if slices.ContainsFunc(p.Shots, func(s Shot) bool {
			_, behind, named := strings.Cut(tagged(s.Picture), "@"+n)
			clause := strings.FieldsFunc(behind, func(r rune) bool { return strings.ContainsRune("，,。；\n", r) })
			return named && len(clause) > 0 && strings.HasPrefix(behind, clause[0]) && part.MatchString(clause[0])
		}) {
			continue // only some seconds of it
		}
		from, first, over, now, words := 0.0, "", "", 0.0, 0
		for i, s := range p.Shots {
			if now += s.Seconds; first == "" && slices.Contains(sentAlong(tagged(s.Picture+"\n"+s.Camera)), n) {
				if first, from = p.shot(i), now-s.Seconds; !slices.ContainsFunc(p.Lines(), func(l Line) bool { return l.Who == whose }) && len(s.Lines) > 0 {
					whose = s.Lines[0].Who // the file has an entry of its own: 口播原声
				}
			} else if first != "" && over == "" && now-from-long < s.fast()-0.5 && slices.ContainsFunc(s.Lines, func(l Line) bool { return l.Who != whose }) {
				over = p.shot(i)
			}
			for _, l := range s.Lines {
				if first != "" && l.Who == whose && now-s.Seconds < from+long {
					words += spoken(l.Text)
				}
			}
		}
		text := ""
		if cut := from + long - now; cut > 0.5 {
			text = fmt.Sprintf("片子只剩 %g 秒，后面 %g 秒会被截掉。", now-from, cut)
		}
		if over != "" {
			text += over + "里别人开口时它还没放完，两个声音会叠在一起。"
		}
		if words > 0 && long > float64(words)/2+2 {
			text += fmt.Sprintf("这段时间「%s」要说的只有 %d 个字，用不了这么久，核对一下录的是不是这一句。", whose, words)
		}
		if text != "" {
			out = append(out, Problem{Kind: "recording " + n, Text: fmt.Sprintf("%s 长 %g 秒，从%s放起，", n, long, cmp.Or(first, "开头")) + text + "是说话或唱歌的录音，就给它留够：它那一镜的 seconds 加长，别人的话排到它后面，前面的镜头缩短，不够再把 duration 加长；只用其中一段，就在 picture 里写清用它的第几秒到第几秒；只是垫在底下的音乐，就保持这样。"})
		}
	}
	return out
}

// told: this message has that number of seconds, in figures or in words.
func (f Facts) told(seconds int) bool {
	if len(f.Said) == 0 {
		return false
	}
	now := f.Said[len(f.Said)-1]
	return slices.Contains(number.FindAllString(now, -1), itoa(seconds)) || strings.Contains(now, inWords(itoa(seconds))) ||
		seconds%60 == 0 && strings.Contains(now, "分") || seconds%60 == 30 && strings.Contains(now, "半")
}

// length: a model makes a video as long as that from those files.
func (f Facts) length(p Plan) (out []Problem) {
	kinds, any, all := map[string]bool{}, []int{}, []int{}
	for _, n := range p.Files() {
		kinds[f.Files[n].Kind] = true
	}
	for _, m := range f.Makers {
		all = append(all, m.Seconds...)
		if f.takes(m, p, kinds) {
			if len(m.Seconds) == 0 {
				return out
			}
			any = append(any, m.Seconds...)
		}
	}
	if slices.Contains(any, p.Duration) || len(all) == 0 {
		return out
	}
	why := ""
	if len(any) == 0 {
		why = "没有模型能同时用上这些素材。"
		if kinds["video"] {
			why += "参考视频太长时请用户剪短，或者去掉它。"
		}
		if kinds["audio"] {
			why += "音频太长时请用户剪短再发，或者去掉它。"
		}
		return append(out, Problem{Hard: true, Text: why, User: "这几样素材现在没有模型能一起用。视频或音频太长的话，先剪短再发给我。"})
	}
	slices.Sort(any)
	slices.Sort(all)
	if slices.Contains(all, p.Duration) {
		why = fmt.Sprintf("（不带这些参考素材时可以做 %d 秒。）", p.Duration)
	}
	return append(out, Problem{Hard: true, Text: fmt.Sprintf("带着这些素材，没有模型能做 %d 秒，能做的是 %s 秒。%s按用户的意思选一个能做的时长，或拆成几条，并在 reply 里说明。", p.Duration, runs(any), why),
		User: fmt.Sprintf("一条视频做不了 %d 秒，能做的是 %s 秒。要更长，可以分成几条拍。", p.Duration, runs(any))})
}
