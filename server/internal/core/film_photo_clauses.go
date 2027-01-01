package core

import (
	"regexp"
	"slices"
	"strings"
)

func roleAssignment(line string) (string, string) {
	for _, r := range []*regexp.Regexp{picturesForRole, actorBeside} {
		if g := r.FindStringSubmatch(line); g != nil {
			return g[2], g[1]
		}
	}
	for _, r := range []*regexp.Regexp{roleUsesPictures, fileBeside} {
		if g := r.FindStringSubmatch(line); g != nil {
			return g[1], g[2]
		}
	}
	return "", ""
}

var actorRef = regexp.MustCompile(`@图片[0-9]+`)

func lacksAssignment(s string) bool {
	who, _ := roleAssignment(s)
	return who == ""
}

// Keep a list of angles together. Spaces and 、 can also separate whole
// assignments. Only split when every resulting instruction is complete.
func roleClauses(q string) []string {
	q, _ = numberedTurnPhotos(q, nil)
	q = eachCall(q, func(c pictureCall) string { return "@" + c.label() })
	q = MaterialDirections(eachPicture(q))
	var out []string
	for _, line := range memoryClause.Split(q, -1) {
		compact := Compact(line)
		if strings.Contains(line, "分别") || declinesAssignment(line) || !lacksAssignment(compact) {
			out = append(out, compact)
			continue
		}
		words := strings.Fields(strings.ReplaceAll(line, "、", " "))
		if len(words) > 1 && !slices.ContainsFunc(words, lacksAssignment) {
			out = append(out, words...)
			continue
		}
		// With no punctuation the break is either just before a second
		// picture, or just after the first.
		if hits := actorRef.FindAllStringIndex(compact, 3); len(hits) == 2 {
			for _, cut := range []int{hits[0][1], hits[1][0]} {
				a, b := compact[:cut], compact[cut:]
				if !lacksAssignment(a) && !lacksAssignment(b) {
					out = append(out, a, b)
					compact = ""
					break
				}
			}
		}
		if compact != "" {
			out = append(out, compact)
		}
	}
	return out
}
