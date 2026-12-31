package core

import (
	"math"
	"regexp"
	"slices"
	"strings"
)

// Every shot of a film is told from which second to which. Two things may
// have a plan's seconds not fit: the prompt numbers more or fewer shots than
// the card has, and the film is made at another length than was planned.

// shotStarts is where each 镜头N that begins a shot stands in a prompt (its
// start and end), counted from 1 with none missing; nil otherwise.
func shotStarts(prompt string) (heads [][2]int) {
	for _, h := range shotName.FindAllStringSubmatchIndex(prompt, -1) {
		if !beginsShot(prompt, h[0], h[1]) {
			continue
		}
		switch n := materialNumber(sub(prompt, h, 1), sub(prompt, h, 2)); {
		case n == len(heads)+1:
			heads = append(heads, [2]int{h[0], h[1]})
		case n > len(heads)+1:
			return nil
		}
	}
	return heads
}

// extent is from when to when the card's shots run together, where each says
// so and none begins before the one it follows: they may overlap, or one may
// take no time at all ("15-15秒"), which no shot can be told by.
func (p timedPlan) extent() (from, to float64) {
	last := 0.0
	for i, shot := range p.Shots {
		at := memoryRange.FindStringSubmatchIndex(shot.Time)
		if at == nil || strings.TrimSpace(shot.Scene) == "" || p.Folded || len(p.Shots) > shownShots {
			return 0, 0
		}
		a, b := rangeAt(shot.Time, at)
		if a < last || b < a {
			return 0, 0
		}
		if last = a; i == 0 {
			from = a
		}
		to = max(to, b)
	}
	return from, to
}

// aligned is the plan with a card of as many shots as its prompt numbers,
// where the two differ or its times cannot be told: the prompt is what the film is made from. The whole
// is as long as before, and each shot has its share of it by how much
// happens in it, cut where the card had a cut if it had enough of them.
func (p timedPlan) aligned(prompt string) (timedPlan, bool) {
	spans, heads := p.spans(), shotStarts(prompt)
	from, to := p.extent()
	if to == 0 || len(heads) < 2 || len(heads) == len(spans) || len(heads) > shownShots || sceneTiming.MatchString(prompt) {
		return p, false
	}
	texts, all := make([]string, len(heads)), 0
	for i, h := range heads {
		end := len(prompt)
		if i+1 < len(heads) {
			end = heads[i+1][0]
		}
		text := strings.TrimLeft(prompt[h[1]:end], " \t：:｜|，,")
		if row := strings.Index(text, "\n【"); row >= 0 {
			text = text[:row]
		}
		if texts[i] = strings.TrimSpace(text); texts[i] == "" {
			return p, false
		}
		all += len([]rune(texts[i]))
	}
	if to-from < float64(len(heads)) {
		return p, false
	}
	cuts, part := []float64{from}, 0
	for i, text := range texts[:len(texts)-1] {
		part += len([]rune(text))
		at, left := from+(to-from)*float64(part)/float64(all), len(heads)-1-i
		if len(heads) < len(spans) { // one of the card's own cuts, with enough left for the shots after it
			best := -1.0
			for _, span := range spans[:len(spans)-left] {
				if cut := span[1]; cut > cuts[i] && (best < 0 || math.Abs(cut-at) < math.Abs(best-at)) {
					best = cut
				}
			}
			at = best
		} else {
			at = min(max(math.Round(at), cuts[i]+1), to-float64(left))
		}
		cuts = append(cuts, at)
	}
	cuts = append(cuts, to)
	was := p.Shots
	p.Shots = slices.Clone(was[:0:0])
	for i, text := range texts {
		shot := was[0]
		shot.Time, shot.Scene, shot.Line, shot.Asset = trimNumber(cuts[i])+"-"+trimNumber(cuts[i+1])+"秒", glimpse(text, 120), "", ""
		if said := saidQuotes(text); len(said) > 0 { // not what a sign says
			shot.Line = fromQuotes(text, said)
		} else if one := spokenLine.FindString(text); one != "" {
			shot.Line = strings.Trim(dialogueQuote.FindString(one), quoteMarks)
		}
		if refs := pictureRefs(text); len(refs) > 0 {
			shot.Asset = refs[0]
		}
		p.Shots = append(p.Shots, shot)
	}
	return p, true
}

// rows is the card's shots as a plan has them.
func (p timedPlan) rows() (rows []map[string]string) {
	for _, shot := range p.Shots {
		row := map[string]string{"time": shot.Time, "scene": shot.Scene}
		if shot.Line != "" {
			row["line"] = shot.Line
		}
		if shot.Asset != "" {
			row["asset"] = shot.Asset
		}
		rows = append(rows, row)
	}
	return rows
}

// clipPhrase is the beginning of a text, cut where a phrase ends.
func clipPhrase(text string, most int) string {
	r := []rune(text)
	if len(r) <= most {
		return text
	}
	cut := string(r[:most])
	if at := strings.LastIndexAny(cut, "。；，,;"); at > 0 {
		cut = cut[:at]
	}
	return strings.TrimRight(cut, "。；，,; ")
}

var (
	toldSpan   = regexp.MustCompile(`([0-9]{2,}(?:\.[0-9]+)?)—([0-9]{2,}(?:\.[0-9]+)?)秒`)
	spokenLine = regexp.MustCompile(`(?:[说道讲问喊答]|台词|口播|旁白)[^“”「」『』"。！？\n]{0,6}(?:“[^”\n]+”|「[^」\n]+」|『[^』\n]+』|"[^"\n]+")`)
)

// stretched is a prompt whose shots were told to end at one second, told to
// end where the film does: each has the same share of it as before.
func stretched(prompt string, seconds int) string {
	lines := strings.Split(prompt, "\n")
	from, to := shotList(lines)
	end, cuts := 0.0, []float64{}
	read := func(span string) string {
		if at := memoryRange.FindStringSubmatchIndex(span); at != nil {
			a, b := rangeAt(span, at)
			cuts, end = append(cuts, a, b), max(end, b)
		}
		return span
	}
	along := slices.Index(lines, "分镜：") // what the mini-program sent along, called by the card's seconds
	each := func(do func(string) string) string {
		out := slices.Clone(lines)
		for i, line := range out {
			if i > from && i < to {
				head, rest, _ := strings.Cut(line, shotBar)
				out[i] = toldSpan.ReplaceAllStringFunc(head, do) + shotBar + rest
			} else {
				out[i] = shotMarked.ReplaceAllStringFunc(line, func(mark string) string { return toldSpan.ReplaceAllStringFunc(mark, do) })
			}
		}
		return strings.Join(out, "\n")
	}
	each(read)
	if end == 0 || seconds <= 0 || int(math.Ceil(end)) == seconds {
		return prompt
	}
	slices.Sort(cuts)
	cuts = slices.Compact(cuts)
	step, n := 1.0, len(cuts)-1
	for step > 0.1 && float64(n)*step > float64(seconds) {
		step /= 2
	}
	now, last := map[float64]float64{}, -step
	for i, cut := range cuts { // in whole seconds, or finer where there are more shots than seconds
		at := math.Round(cut*float64(seconds)/end/step) * step
		at = min(max(at, last+step), float64(seconds)-float64(n-i)*step)
		now[cut], last = at, at
	}
	moved := func(span string, name func(float64) string, dash string) string {
		a, b := rangeAt(span, memoryRange.FindStringSubmatchIndex(span))
		x, from := now[a]
		y, to := now[b]
		if !from || !to {
			return span
		}
		return name(x) + dash + name(y) + "秒"
	}
	if along > 0 {
		for i := along + 1; i < len(lines); i++ {
			if head, rest, ok := strings.Cut(lines[i], "："); ok && memoryRange.FindString(head) == head {
				lines[i] = moved(head, trimNumber, "-") + "：" + rest
			}
		}
	}
	return each(func(span string) string { return moved(span, clock, "—") })
}
