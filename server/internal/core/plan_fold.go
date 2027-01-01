package core

import (
	"encoding/json"
	"strings"
)

// shownShots is as many shots of a plan as the app takes. Those behind them are
// lost to it, and the film ends too soon ("怎么24秒了，不是30秒吗").
const shownShots = 12

// FoldShots is a reply whose video plans have no more rows than that: two
// neighbours in one, the shortest first. The prompt tells each shot as before.
func FoldShots(reply string) string {
	blocks := planFence.FindAllStringSubmatchIndex(reply, -1)
	for i := len(blocks) - 1; i >= 0; i-- {
		b := blocks[i]
		var fields map[string]json.RawMessage
		var plan facePlan
		var rows []map[string]any
		body := []byte(reply[b[4]:b[5]])
		if json.Unmarshal(body, &fields) != nil || json.Unmarshal(body, &plan) != nil || plan.Kind == "image" || plan.Kind == "图片" ||
			json.Unmarshal(fields["shots"], &rows) != nil || len(rows) <= shownShots {
			continue
		}
		rows = foldRows(rows, shownShots, plan.Prompt)
		fields["shots"], fields["folded"] = Data(rows), Data(true) // foldedMark
		reply = reply[:b[4]] + string(Data(fields)) + reply[b[5]:]
	}
	return reply
}

func foldRows(rows []map[string]any, limit int, prompt string) []map[string]any {
	for len(rows) > limit {
		at, least := 0, 0.0
		for k := range rows[1:] {
			if long := bothTake(rows[k], rows[k+1], prompt); k == 0 || long < least {
				at, least = k, long
			}
		}
		rows[at] = inOneShot(rows[at], rows[at+1], prompt)
		rows = append(rows[:at+1], rows[at+2:]...)
	}
	return rows
}

// foldedMark tells that the rows of a plan are no longer the shots that its
// prompt numbers (plan_timed_shots.go).
const foldedMark = `"folded":true,`

// WithoutFold is a reply without it, as a model is shown its earlier plan: it
// would copy the mark into the next, whose shots are its prompt's.
func WithoutFold(reply string) string { return strings.Replace(reply, foldedMark, "", 1) }

func rowText(row map[string]any, key string) string {
	text, _ := row[key].(string)
	return strings.TrimSpace(text)
}

// bothTake is how long two shots are, longer by far where one of them would
// lose what only its row tells.
func bothTake(a, b map[string]any, prompt string) float64 {
	long := 0.0
	if from, to := memoryRange.FindStringSubmatchIndex(rowText(a, "time")), memoryRange.FindStringSubmatchIndex(rowText(b, "time")); from != nil && to != nil {
		start, _ := rangeAt(rowText(a, "time"), from)
		_, end := rangeAt(rowText(b, "time"), to)
		long = end - start
	}
	if x, y := rowText(a, "asset"), rowText(b, "asset"); x != "" && y != "" && x != y && !strings.Contains(prompt, x) && !strings.Contains(prompt, y) {
		long += 1000
	}
	return long + float64(len([]rune(rowText(a, "scene")+rowText(b, "scene"))))/1000
}

// inOneShot is two shots in the row of the first.
func inOneShot(a, b map[string]any, prompt string) map[string]any {
	if a == nil { // a row that is null
		return b
	}
	first, second := rowText(a, "time"), rowText(b, "time")
	if from, to := memoryRange.FindStringSubmatchIndex(first), memoryRange.FindStringSubmatchIndex(second); from != nil && to != nil {
		start, _ := rangeAt(first, from)
		_, end := rangeAt(second, to)
		a["time"] = trimNumber(start) + "-" + trimNumber(end) + "秒"
	}
	scene := strings.Trim(strings.TrimRight(rowText(a, "scene"), "。；; ")+"；"+rowText(b, "scene"), "；")
	a["scene"] = string([]rune(scene)[:min(len([]rune(scene)), 400)])
	if x, y := rowText(a, "asset"), rowText(b, "asset"); x == "" || y != "" && strings.Contains(prompt, x) && !strings.Contains(prompt, y) {
		a["asset"] = b["asset"]
	}
	switch x, y := rowText(a, "line"), rowText(b, "line"); { // the app adds one that the prompt does not say
	case y == "" || x != "" && strings.Contains(prompt, y):
	case x == "" || strings.Contains(prompt, x):
		a["line"], a["onCamera"] = b["line"], b["onCamera"]
	default:
		a["line"] = x + y
	}
	return a
}
