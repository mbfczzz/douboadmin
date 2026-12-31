package core

import (
	"cmp"
	"encoding/json"
	"regexp"
	"strings"
	"unicode"
)

// trailingComma: a comma before a closing bracket (planFence: agent_marks.go).
var trailingComma = regexp.MustCompile(`,\s*([}\]])`)

// twiceFenced is a plan's block within another fence, which leaves neither the
// app nor us a plan to read.
var twiceFenced = regexp.MustCompile("```[ \t]*(?:plan|json|text)?[ \t]*\n\\s*```(plan|json)[ \t]*\n([^`]*?)\n?[ \t]*```(?:\\s*\n[ \t]*```(?:[ \t]*(?:\n|$)))?")

// RepairPlan makes a reply's plan block valid JSON when the model broke it
// in the usual ways: straight double quotes inside a value (「说"欢迎光临"」),
// raw line breaks in a value, trailing commas. Every client then shows the
// plan card instead of 「方案没有完整输出」. Inner quotes become “ ”; brackets
// are put right by plan_mend.go. A block that still does not parse, or has no
// prompt (后期 needs none), is left as it was.
func RepairPlan(reply string) string {
	if at := twiceFenced.FindStringSubmatchIndex(reply); at != nil && strings.Count(reply[:at[0]], "```")%2 == 0 { // else that closes the block before
		reply = reply[:at[0]] + "```" + reply[at[2]:at[3]] + "\n" + reply[at[4]:at[5]] + "\n```\n" + reply[at[1]:]
	}
	return joinHalves(closedPlan(planFence.ReplaceAllStringFunc(reply, func(block string) string {
		m := planFence.FindStringSubmatch(block)
		body := strings.TrimSpace(m[2])
		if m[1] != "plan" && !strings.Contains(body, `"prompt"`) || json.Valid([]byte(body)) {
			return block
		}
		fixed := trailingComma.ReplaceAllString(repairStrings(body), "$1")
		var plan struct{ Prompt, Kind string }
		if json.Unmarshal([]byte(fixed), &plan) != nil {
			return cmp.Or(mendedBlock(fixed, true), block)
		}
		if strings.TrimSpace(plan.Prompt) == "" && !PostPlan(plan.Kind) {
			return block
		}
		return "```" + m[1] + "\n" + fixed + "\n```"
	})))
}

// repairStrings escapes what may not appear raw in a JSON string. A straight
// quote ends the string only where the JSON goes on after it (a colon, a
// closing bracket, the end, or a comma before the next key or value).
func repairStrings(s string) string {
	rs := []rune(s)
	var b strings.Builder
	in, opening := false, true
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		if !in {
			in = r == '"'
			b.WriteRune(r)
			continue
		}
		switch r {
		case '\\':
			b.WriteRune(r)
			if i+1 < len(rs) {
				i++
				b.WriteRune(rs[i])
			}
		case '\n':
			b.WriteString(`\n`)
		case '\r':
		case '\t':
			b.WriteString(`\t`)
		case '"':
			if closes(rs, i+1) {
				in = false
				b.WriteRune(r)
			} else if rest := string(rs[i+1 : min(i+40, len(rs))]); looseKey.MatchString(rest) || i > 0 && (strings.ContainsRune("。！？；”」』）】", rs[i-1]) || unicode.IsSpace(rs[min(i+1, len(rs)-1)])) && strayKey.MatchString(rest) { // the next key lost its comma and quote
				b.WriteString(`","`)
				for unicode.IsSpace(rs[i+1]) {
					i++
				}
			} else {
				b.WriteString(map[bool]string{true: "“", false: "”"}[opening])
				opening = !opening
			}
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func closes(rs []rune, i int) bool {
	next := func(i int) (rune, int) {
		for ; i < len(rs); i++ {
			if !unicode.IsSpace(rs[i]) {
				return rs[i], i
			}
		}
		return 0, i
	}
	r, at := next(i)
	switch r {
	case 0, ':', '}', ']':
		return true
	case ',':
		after, _ := next(at + 1)
		return after == '"' || after == '{' || after == '[' || after == '}' || after == ']' || after == '-' || unicode.IsDigit(after) || after == 't' || after == 'f' || after == 'n'
	}
	return false
}
