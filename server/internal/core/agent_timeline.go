package core

import (
	"encoding/json"
	"math"
	"regexp"
	"slices"
	"strconv"
)

// A plan's timeline is made to fit the length the user keeps. Asked for 8
// seconds, or to change something else in 15, a model may write 0-4秒, 4-10秒
// all the same: its steps are then pressed or stretched to that length.

var (
	memoryRange = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*(?:秒|s)?\s*[-–—~～至到]\s*(\d+(?:\.\d+)?)\s*(?:秒|s)`)
	// 停顿1-2秒 is how long something takes, not when it is.
	howLong = regexp.MustCompile(`(?:停留?|停顿|定格|持续|保持|维持|用时|耗时|大?约|每隔?|转场|过渡|淡[入出])[^，。；,、：:（(\n]{0,3}$`)
)

// timeline is when a plan's steps begin and end, and where each of these
// seconds is moved to.
type timeline struct {
	last  float64 // the end of them all
	steps int
	start bool // one of them starts at 0
	at    []float64
	to    map[float64]float64
}

func timelineOf(p facePlan) timeline {
	return readTimeline(unquoted(p.Prompt), p.Shots)
}

func readTimeline(text string, shots []planShot) (t timeline) {
	for _, shot := range shots {
		text += "\n" + shot.Time
	}
	for _, r := range memoryRange.FindAllStringSubmatchIndex(text, -1) {
		from, to := rangeAt(text, r)
		t.start, t.last, t.steps = t.start || from == 0, max(t.last, to), t.steps+1
		if to > from && !howLong.MatchString(text[:r[0]]) {
			t.at = append(t.at, from, to)
		}
	}
	slices.Sort(t.at)
	t.at = slices.Compact(t.at)
	return t
}

func rangeAt(text string, r []int) (float64, float64) {
	from, _ := strconv.ParseFloat(text[r[2]:r[3]], 64)
	to, _ := strconv.ParseFloat(text[r[4]:r[5]], 64)
	return from, to
}

// end is the length of a timeline that starts at zero, 0 for none. The
// mini-program derives a plan's duration from it.
func (t timeline) end() int {
	if !t.start || t.steps < 2 {
		return 0
	}
	return int(math.Ceil(t.last))
}

// memoryTimeline is the length a plan's timeline comes to.
func memoryTimeline(p facePlan) int { return timelineOf(p).end() }

// fit moves the steps so that they end at a length, each at a whole second
// where there is one for it. False: there is no timeline to move.
func (t *timeline) fit(seconds int) bool {
	n := len(t.at) - 1
	if t.end() == 0 || n < 1 || t.at[0] != 0 {
		return false
	}
	unit := 1.0
	if n > seconds {
		unit = 0.1
	}
	t.to = map[float64]float64{0: 0}
	last, scale := 0.0, float64(seconds)/t.at[n]
	for i, at := range t.at[1:] {
		most := float64(seconds) - float64(n-1-i)*unit // leaves room for the steps after it
		last = min(max(math.Round(at*scale/unit)*unit, last+unit), most)
		t.to[at] = math.Round(last*10) / 10
	}
	return true
}

// within is a text with its steps where they were moved to; what is said in
// it stays as it is.
func (t timeline) within(text string) string {
	quotes, out, done := dialogueQuote.FindAllStringIndex(text, -1), "", 0
	for _, r := range memoryRange.FindAllStringSubmatchIndex(text, -1) {
		from, to := rangeAt(text, r)
		start, known := t.to[from]
		end, too := t.to[to]
		if !known || !too || to <= from || howLong.MatchString(text[:r[0]]) || slices.ContainsFunc(quotes, func(q []int) bool { return q[0] < r[0] && r[0] < q[1] }) {
			continue
		}
		out += text[done:r[2]] + trimNumber(start) + text[r[3]:r[4]] + trimNumber(end)
		done = r[5]
	}
	return out + text[done:]
}

// shots are a plan's with their times moved, and all else in them kept.
func (t timeline) shots(raw json.RawMessage) any {
	var list []map[string]any
	if json.Unmarshal(raw, &list) != nil {
		return raw
	}
	for _, shot := range list {
		if time, ok := shot["time"].(string); ok {
			shot["time"] = t.within(time)
		}
	}
	return list
}
