package core

import (
	"regexp"
	"slices"
	"strings"
)

// A narration may stand in a prompt as one row below the shots ("旁白：我是…") and
// in none of the shots on the card, whose user asks where it has gone. Each shot
// then shows what is said in its time.

var (
	toldBelow = regexp.MustCompile(`(?m)^\s*【?(?:全片|整条|整段|完整)?(?:旁白|画外音|解说词?|口播|内心独白|独白|台词)(?:文案|稿|全文|内容|原文)?(?:[（(][^（）()\n]{0,20}[)）])?(?:】\s*[：:]?|[：:])\s*([^\n]{16,})$`)
	// howTold is said of a voice, not by it ("旁白：温柔女声，语速舒缓").
	howTold  = regexp.MustCompile(`音色|声线|语速|语气|口音|普通话|对口型|音量|配乐|背景音|嗓音|[男女童]声|字幕|旁白|画外音|口播|停顿`)
	sentence = regexp.MustCompile(`[^。！？!?；;]+[。！？!?；;”」』]*`)
	halfLine = regexp.MustCompile(`[^，,。！？!?；;]+[，,。！？!?；;”」』]*`)
)

// tellsBelow is what is said in each shot of such a plan, nil for another.
func (plan facePlan) tellsBelow() []string {
	rows := toldBelow.FindAllStringSubmatch(plan.Prompt, -1)
	if len(rows) != 1 || howTold.MatchString(rows[0][1]) || len(mouths(plan.Prompt)) > 0 {
		return nil
	}
	ends, end := make([]float64, len(plan.Shots)), 0.0
	for i, shot := range plan.Shots {
		if lettersIn(shot.Line) > 0 {
			return nil
		}
		at := memoryRange.FindStringSubmatchIndex(shot.Time)
		if at == nil {
			return nil
		}
		if _, ends[i] = rangeAt(shot.Time, at); ends[i] <= end {
			return nil
		}
		end = ends[i]
	}
	text := strings.TrimSpace(rows[0][1])
	parts := sentence.FindAllString(text, -1)
	if len(parts) < 2*len(ends) {
		parts = halfLine.FindAllString(text, -1)
	}
	lines, before, all, shot := make([]string, len(ends)), 0, lettersIn(text), 0
	for _, part := range parts {
		n := lettersIn(part)
		for middle := float64(2*before+n) / float64(2*all) * end; shot < len(ends)-1 && middle > ends[shot]; {
			shot++
		}
		lines[shot], before = lines[shot]+part, before+n
	}
	return lines
}

// ofAllShots opens a row on what is said in all of the film ("旁白全程为温柔女声：“…”").
var ofAllShots = regexp.MustCompile(`(?m)^[ \t]*【?(?:(?:全程|全片|整条|人物|所有|(?:温柔|亲切|磁性|年轻|成熟|沉稳|甜美)*的?[男女童]声|[男女]主(?:角|播)?)?的?(?:旁白|画外音|解说|口播|对白|台词|语音|配音|人声|声音)[^\n：:“「]{0,14}(?:】|[：:])|(?:旁白|画外音|解说|口播|对白|语音|配音)[^\n：:“「]{0,6}(?:全程|全片|依次|贯穿))`)

// belowShots is where a prompt begins to tell so behind its last shot, its end if it does
// not. A row that other shots have as well is the last one's own.
func belowShots(prompt string) int {
	bodies := shotBodies(prompt)
	last := bodies[len(bodies)-1]
	at := ofAllShots.FindStringIndex(prompt[last[0]:last[1]])
	if len(bodies) < 2 || at == nil || slices.ContainsFunc(bodies[:len(bodies)-1], func(b []int) bool { return ofAllShots.MatchString(prompt[b[0]:b[1]]) }) {
		return len(prompt)
	}
	return last[0] + at[0]
}
