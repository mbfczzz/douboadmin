package core

import (
	"encoding/json"
	"strings"
)

// LooseJSON is the JSON object in a model's answer, put right where it broke it
// in the usual ways: words around it, straight quotes or line breaks in a value,
// a comma or bracket wrong, an end that was cut off. nil if there is none.
func LooseJSON(answer string) []byte {
	from := strings.IndexByte(answer, '{')
	if from < 0 {
		return nil
	}
	if to := strings.LastIndexByte(answer, '}'); to > from && json.Valid([]byte(answer[from:to+1])) {
		return []byte(answer[from : to+1])
	}
	body, _, _ := strings.Cut(answer[from:], "```")
	body = strings.TrimSpace(body)
	for _, cut := range []string{"", `"`} { // …or cut off within a value
		if parts, _ := mendPlan(repairStrings(body+cut), true); len(parts) > 0 && len(parts[0]) > 0 {
			return Data(parts[0])
		}
	}
	return nil
}
