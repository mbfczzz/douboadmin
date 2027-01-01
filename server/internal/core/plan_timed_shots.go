package core

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The seconds of a plan's shots, as they are told in its prompt
// (plan_timed.go). They leave what the mini-program reads as it was
// (plan_timed_app.go).

// spans are the seconds of the card's shots, where they may be told: the
// mini-program reads the same of the card alone. Two shots to as many as it
// takes (not rows that were folded: they are no longer the prompt's shots),
// each with what happens in it and a time that it reads whole, one after the
// other.
func (p timedPlan) spans() [][2]float64 {
	if len(p.Shots) < 2 || len(p.Shots) > shownShots || p.Folded {
		return nil
	}
	spans, last := make([][2]float64, len(p.Shots)), 0.0
	for i, shot := range p.Shots {
		at := memoryRange.FindStringSubmatchIndex(shot.Time)
		if at == nil || strings.TrimSpace(shot.Scene) == "" || utf8.RuneCountInString(strings.TrimSpace(shot.Time)) > shotTimeRunes {
			return nil
		}
		from, to := rangeAt(shot.Time, at)
		if from < last || to <= from {
			return nil
		}
		spans[i], last = [2]float64{from, to}, to
	}
	return spans
}

// shotTimeRunes is as much of a shot's time as the mini-program reads.
const shotTimeRunes = 12

// withShotTimes has the seconds of each shot behind its 镜头N, where the
// prompt numbers as many shots as the card has; where it numbers none and is
// no single take, the card's shots are listed under it with their seconds.
// A prompt that tells seconds of its own is left alone.
func withShotTimes(prompt string, plan timedPlan, spans [][2]float64) string {
	told := func(span [2]float64) string { return clock(span[0]) + "—" + clock(span[1]) + "秒" }
	if len(spans) == 0 || sceneTiming.MatchString(prompt) {
		return prompt
	}
	heads, next := []int{}, 1 // where each 镜头N that begins a shot ends
	for _, h := range shotName.FindAllStringSubmatchIndex(prompt, -1) {
		if !beginsShot(prompt, h[0], h[1]) {
			continue // "承接镜头1的视线" speaks of one
		}
		switch n := materialNumber(sub(prompt, h, 1), sub(prompt, h, 2)); {
		case n == next:
			heads, next = append(heads, h[1]), next+1
		case n > next:
			return prompt // a shot is missing: the two do not tell the same
		}
	}
	marked := prompt
	switch {
	case len(heads) == len(spans):
		for i := len(heads) - 1; i >= 0; i-- {
			marked = marked[:heads[i]] + "（" + told(spans[i]) + "）" + marked[heads[i]:]
		}
	case shotName.MatchString(prompt) || ownShots.MatchString(prompt) || containsAny(prompt, singleTakes...):
		return prompt // a single take, or shots that it numbers in a way of its own
	default:
		marked += "\n" + shotsRow
		for i, shot := range plan.Shots {
			scene := inOneLine(shot.Scene)
			if !plainScene(scene) {
				return prompt
			}
			marked += "\n" + told(spans[i]) + shotBar + scene
		}
	}
	if !slices.Equal(lengthsSaid(marked), lengthsSaid(prompt)) {
		return prompt // "（02—05.5秒）：广告牌亮起" says 5秒 to the create page
	}
	return marked
}

// beginsShot: the 镜头N at prompt[from:to] begins a shot. It stands where a
// shot may begin (at the start of a line, or right behind the end of a
// sentence or a quoted line: "…。”镜头2：同一车间"), and a colon or a bar
// follows it, at once or behind a word in brackets ("镜头1（茶室全景）：",
// "镜头3｜"), or at the start of a line a comma or a space ("镜头2，切到侧面
// 近景", "镜头2、他放下酒杯"), or it is a label of its own ("【镜头1】").
// "镜头1、镜头2都在室内" and "预留给镜头2：门把手" speak of shots.
func beginsShot(prompt string, from, to int) bool {
	before, rest := prompt[:from], strings.TrimLeft(prompt[to:], " \t")
	label := endsWithAny(before, "【", "[") && startsWithAny(rest, "】", "]")
	if label {
		_, size := utf8.DecodeLastRuneInString(before)
		before = before[:len(before)-size]
	}
	line := before[strings.LastIndexByte(before, '\n')+1:]
	first := strings.TrimLeft(line, " \t>*#-") == ""
	if !first && !endsWithAny(strings.TrimRight(line, " \t"), "。", "！", "？", "!", "?", "；", ";", "”", "’", "」", "』", "…") {
		return false
	}
	return label || shotOpens.MatchString(rest) || shotNamed.MatchString(rest) || first && (startsWithAny(rest, "，", ",") || rest != prompt[to:] && rest != "")
}

// shotNamed goes on with what the shot shows, and not with the next number.
var shotNamed = regexp.MustCompile(`^、\s*(?:[^0-9０-９一二三四五六七八九十镜\s]|镜头[^0-9０-９一二三四五六七八九十\s])`)

// sub is a group of a match, "" where it took no part.
func sub(text string, at []int, group int) string {
	if at[2*group] < 0 {
		return ""
	}
	return text[at[2*group]:at[2*group+1]]
}

// clock is a second as it is read in a row: 05, 12, 02.5.
func clock(second float64) string {
	text := strconv.FormatFloat(second, 'f', -1, 64)
	if whole, _, _ := strings.Cut(text, "."); len(whole) < 2 {
		return "0" + text
	}
	return text
}

// inOneLine is a text without its breaks, each of its spaces one.
func inOneLine(text string) string { return strings.Join(strings.Fields(text), " ") }
