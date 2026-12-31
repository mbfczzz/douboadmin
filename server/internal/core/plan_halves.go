package core

import (
	"encoding/json"
	"slices"
	"strings"
)

// besidePrompt is what a plan may have beside its prompt.
var besidePrompt = []string{"kind", "title", "duration", "ratio", "resolution", "shots", "onCamera", "light", "color", "camera", "editVideo", "editNotes", "faceReplacement"}

// joinHalves puts together a plan that a model wrote in two blocks: the prompt in
// one, its light and its shots in another, which stood in the reply as code.
func joinHalves(reply string) string {
	blocks := planFence.FindAllStringSubmatchIndex(reply, -1)
	if len(blocks) != 2 {
		return reply
	}
	whole, rest := map[string]json.RawMessage{}, map[string]json.RawMessage{}
	a, b := blocks[0], blocks[1]
	if json.Unmarshal([]byte(reply[a[4]:a[5]]), &whole) != nil || json.Unmarshal([]byte(reply[b[4]:b[5]]), &rest) != nil {
		return reply
	}
	if whole["prompt"] == nil && rest["prompt"] != nil {
		whole, rest, a, b = rest, whole, b, a
	}
	if whole["prompt"] == nil || whole["shots"] != nil || rest["prompt"] != nil || len(rest) == 0 {
		return reply
	}
	for name, value := range rest {
		if !slices.Contains(besidePrompt, name) {
			return reply
		}
		if whole[name] == nil {
			whole[name] = value
		}
	}
	joined := map[bool]string{true: "```plan\n" + string(Data(whole)) + "\n```"}
	return strings.TrimSpace(reply[:blocks[0][0]] + joined[a[0] == blocks[0][0]] + reply[blocks[0][1]:blocks[1][0]] + joined[a[0] == blocks[1][0]] + reply[blocks[1][1]:])
}
