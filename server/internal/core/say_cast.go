package core

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
)

// Who takes whose photo is told beside the card where several people are
// replaced: a reply said "图片1、图片2分别作男女主角", its plan had them the other way
// round, and nobody could see that before it was paid for.

const castTold = "人物对应："

var castRow = regexp.MustCompile(`(?m)^` + castTold + `[^\n]*\n*`)

// SayCast adds that to a reply with such a plan, unless the last one had the same cast,
// of whom the user has read.
func (m AgentMemory) SayCast(reply string) string {
	at := planFence.FindAllStringSubmatchIndex(reply, -1)
	if len(at) == 0 {
		return reply
	}
	b := at[len(at)-1]
	var plan struct{ FaceReplacement faceReplacement }
	if json.Unmarshal([]byte(reply[b[4]:b[5]]), &plan) != nil || len(plan.FaceReplacement.Faces) < 2 {
		return reply
	}
	var told, last []string
	for _, p := range plan.FaceReplacement.Faces {
		picture := strings.TrimPrefix(strings.TrimSpace(p.Image), "@")
		if p.Role == "" || picture == "" {
			return reply
		}
		if !numberedPicture.MatchString(p.Role) { // "图1女子" says it already
			told = append(told, p.Role+"换成"+picture)
		}
	}
	for _, p := range m.lastCast() {
		last = append(last, p.Role+"换成"+strings.TrimPrefix(strings.TrimSpace(p.Image), "@"))
	}
	head := strings.TrimRight(castRow.ReplaceAllString(reply[:b[0]], ""), "\n ")
	if len(told) == 0 || !slices.ContainsFunc(told, func(one string) bool { return !slices.Contains(last, one) }) {
		return strings.TrimLeft(head+"\n\n", "\n") + reply[b[0]:]
	}
	return strings.TrimLeft(head+"\n\n"+castTold+strings.Join(told, "，")+"。不对就告诉我谁换哪张。\n\n", "\n") + reply[b[0]:]
}
