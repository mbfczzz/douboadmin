package core

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
)

// A model sometimes puts an empty 0–0 row in front of a complete
// storyboard. The app filters it out, but it blocks all shot timing on
// the server. Drop it only when every real shot already has its time.
func clearEmptyStart(p *facePlan, fields map[string]json.RawMessage) bool {
	if len(p.Shots) < 3 || len(p.Shots) > shownShots+1 || !emptyTime.MatchString(p.Shots[0].Time) {
		return false
	}
	next := *p
	next.Shots = p.Shots[1:]
	if len(shotStarts(p.Prompt)) != len(next.Shots) || shotWidths(next, planSeconds(*p)) == nil ||
		slices.ContainsFunc(next.Shots, func(s planShot) bool { return strings.TrimSpace(s.Scene) == "" }) {
		return false
	}
	var rows []map[string]json.RawMessage
	if json.Unmarshal(fields["shots"], &rows) != nil || len(rows) != len(p.Shots) {
		return false
	}
	for k, v := range rows[0] {
		switch k {
		case "time":
		case "line", "asset", "scene":
			if string(v) != `""` {
				return false
			}
		default:
			return false
		}
	}
	p.Shots = next.Shots
	fields["shots"] = Data(rows[1:])
	return true
}

var emptyTime = regexp.MustCompile(`^\s*0+\s*(?:秒|s)?\s*[-–—~～至到]\s*0+\s*(?:秒|s)\s*$`)

// Recover a missing preview only from the finished, already checked
// screenplay. The prompt remains the source of the actions and dialogue.
// Don't split an unnumbered take or invent a time for a user-timed shot.
func missingPreview(p facePlan, request string) json.RawMessage {
	seconds := planSeconds(p)
	if len(p.Shots) != 0 || seconds <= 0 || seconds > MaxVideoSeconds || fixedAudio(p.Prompt) ||
		singleTake(request) || singleTake(p.Prompt) || sceneTiming.MatchString(p.Prompt) ||
		timeLabel.MatchString(request) || containsAny(request, "不分镜", "不要分镜", "不用分镜", "不要时间轴") {
		return nil
	}
	heads := shotStarts(p.Prompt)
	if len(heads) < 2 || len(heads) > min(shownShots, seconds) || len(heads) != len(shotName.FindAllString(p.Prompt, -1)) {
		return nil
	}
	quotes := dialogueQuote.FindAllStringIndex(p.Prompt, -1)
	rows := make([]map[string]string, len(heads))
	weights := make([]int, len(heads))
	for i, h := range heads {
		if slices.ContainsFunc(quotes, func(q []int) bool { return q[0] <= h[0] && h[0] < q[1] }) {
			return nil
		}
		end := len(p.Prompt)
		if i+1 < len(heads) {
			end = heads[i+1][0]
		}
		body := shotBody(p.Prompt[h[1]:end])
		if lettersIn(body) < 3 {
			return nil
		}
		row := map[string]string{"scene": glimpse(body, 100)}
		weights[i] = 4
		if decisiveAction.MatchString(unspoken(body)) {
			weights[i] += 3
		}
		if speech := saidQuotes(body); len(speech) > 0 {
			row["line"] = fromQuotes(body, speech)
			for _, at := range speech {
				weights[i] += lettersIn(body[at[0]:at[1]])
			}
		}
		if pics := pictureRefs(unspoken(body)); len(pics) == 1 {
			row["asset"] = pics[0]
		}
		rows[i] = row
	}
	widths := beatLengths(weights, seconds)
	for i, start := 0, 0; i < len(rows); i++ {
		end := start + widths[i]
		rows[i]["time"] = trimNumber(float64(start)) + "-" + trimNumber(float64(end)) + "秒"
		start = end
	}
	return Data(rows)
}

func shotBody(s string) string {
	body := strings.TrimLeft(s, " \t：:，,、｜|】]")
	if tail := shotsEnd.FindStringIndex(body); tail != nil {
		body = body[:tail[0]]
	}
	body, _, _ = strings.Cut(body, "\n【")
	return strings.TrimSpace(body)
}

var decisiveAction = regexp.MustCompile(`打开|揭开|掰开|翻开|切开|撕开|露出|停住|递给|接过|回头|对视|愣住|合上|按下|弹开|咬下|落下|倒入|拿起|抬眼|转身`)

// Give every shot one second, then allocate the remaining beats to the
// most crowded shots. The sum always equals the card's duration.
func beatLengths(weights []int, seconds int) []int {
	widths := make([]int, len(weights))
	for i := range widths {
		widths[i] = 1
	}
	for left := seconds - len(widths); left > 0; left-- {
		next := 0
		for i, w := range weights {
			if w*widths[next] > weights[next]*widths[i] {
				next = i
			}
		}
		widths[next]++
	}
	return widths
}
