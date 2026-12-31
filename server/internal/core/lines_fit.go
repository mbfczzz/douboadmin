package core

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Whether the people of a plan have the time to say their lines, and any lines
// to say at all.

var (
	// shotTime is from when to when a shot runs, in what opens it ("镜头3（7-14秒）").
	shotTime = regexp.MustCompile(`([0-9]+(?:\.[0-9]+)?)\s*(?:秒|s)?\s*[-–—~～至到]+\s*([0-9]+(?:\.[0-9]+)?)\s*(?:秒|s)`)
	// setAside is a note of the writer's to itself behind a role ("男主（图片1之外，
	// 自设）"), which a video model reads as another picture of him.
	setAside = regexp.MustCompile(`(?P<who>` + fullName + `)[（(][^（）()\n]{0,14}(?:自设|自拟|无参考图|没有(?:参考)?图|之外)[^（）()\n]{0,14}[）)]`)
)

// hurried: more is said than even a quick speaker has the time for.
func hurried(plan facePlan, visual string) bool {
	seconds := memoryTimeline(plan)
	if seconds == 0 {
		seconds = planSeconds(plan)
	}
	return seconds > 0 && hanIn(visual)*2 > seconds*9
}

// shotTimingNote tells of the shot whose lines have the least time, if nobody
// could say them in it, though the whole film is long enough.
// The times are those of its opening, else of its row on the card.
func shotTimingNote(plan facePlan, visual string) string {
	heads, bodies := shotHeads(visual), shotBodies(visual)
	if len(heads) < 2 || len(heads) != len(bodies) || len(plan.Shots) > shownShots { // its card counts them otherwise
		return ""
	}
	said, below := make([]int, len(bodies)), belowShots(visual)
	for _, m := range mouths(visual) {
		if m.shot >= 0 && m.shot < len(said) && m.from < below {
			said[m.shot] += m.han()
		}
	}
	worst, most, long := nobody, 0.0, 0.0
	for i, b := range bodies {
		opening := visual[heads[i][0]:min(b[0]+30, b[1])]
		var from, to float64
		if g := shotTime.FindStringSubmatch(strings.ToValidUTF8(opening, "")); g != nil {
			from, _ = strconv.ParseFloat(g[1], 64)
			to, _ = strconv.ParseFloat(g[2], 64)
		} else if len(plan.Shots) == len(bodies) {
			if at := memoryRange.FindStringSubmatchIndex(plan.Shots[i].Time); at != nil {
				from, to = rangeAt(plan.Shots[i].Time, at)
			}
		}
		if rate := float64(said[i]) / max(to-from, 0.1); to > from && said[i] >= 12 && rate > 7 && rate > most {
			worst, most, long = i, rate, to-from
		}
	}
	if worst == nobody {
		return ""
	}
	return "第 " + strconv.Itoa(worst+1) + " 个镜头只有 " + trimNumber(long) + " 秒，却要说 " + strconv.Itoa(said[worst]) + " 个字，会念得很赶或说不完。可以把这个镜头加长，或把台词分到别的镜头。"
}

// tightNote is either of the two notes on lines that take longer than their time.
var tightNote = regexp.MustCompile(`这段现场对白约(?P<all>[0-9]+)字，[^\n]*?当前(?P<of>[0-9]+)秒|第 [0-9]+ 个镜头只有 (?P<shot>[0-9.]+) 秒，却要说 (?P<there>[0-9]+) 个字`)

// tightTold is such a note as a model copies it from an earlier reply: what is true
// of this plan is counted anew.
var tightTold = regexp.MustCompile(`(?:这段现场对白约[0-9]+字，正常语速约需[0-9]+秒，[^\n]{0,20}当前[0-9]+秒可能说不完，建议加长或分段生成。|第 [0-9]+ 个镜头只有 [0-9.]+ 秒，却要说 [0-9]+ 个字，会念得很赶或说不完。可以把这个镜头加长，或把台词分到别的镜头。)\n*`)

// toldTight: the user has read as much of the last plan, and goes on with it.
func (m AgentMemory) toldTight(note string) bool {
	was, now := named(tightNote, m.Active().Hurried), named(tightNote, note)
	if was == nil || now == nil || was["of"] != now["of"] || was["shot"] != now["shot"] {
		return false
	}
	before, _ := strconv.Atoi(was["all"] + was["there"])
	letters, _ := strconv.Atoi(now["all"] + now["there"])
	return letters*10 <= before*11
}

// wordless: people of a plan talk, and nowhere does it tell what.
func wordless(plan facePlan) bool {
	at := mouths(plan.Prompt)
	return len(at) > 0 && !slices.ContainsFunc(at, func(m mouth) bool { return !m.blank }) &&
		!slices.ContainsFunc(plan.Shots, func(shot planShot) bool { return lettersIn(shot.Line) > 0 })
}
