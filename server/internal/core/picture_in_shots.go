package core

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
)

// putInFilm asks for pictures in the film itself ("把图16、图17放到视频里").
var putInFilm = regexp.MustCompile(`[放加用融植排拍][入进到在上]{0,2}(?:这|那)?(?:一?[条个段])?(?:视频|片子|短片|画面|镜头)|(?:都|全部|一定|必须)[要得能]?(?:出现|展示|用上|拍[到进]|放进)|(?:出现|展示)在`)

// besidesIt is all that a row on a picture says beside what it shows.
var besidesIt = regexp.MustCompile(`@?图片[0-9]+|外观|长相|造型|样子|严格|参[考照]|为准|一致|保持|使用|来自|真实|对应|画面|出现|展示|需要|以|按|的|是|为|和|与|、`)

// unplaced tells of those that a plan only introduces: with none of its shots on
// one, the film need not show it, and the user is told so before they pay.
func (m AgentMemory) unplaced(plan facePlan, question string) string {
	bodies, shots := shotBodies(plan.Prompt), shotText(plan)
	if len(bodies) < 2 {
		return ""
	}
	for _, b := range bodies {
		shots += "\n" + plan.Prompt[b[0]:b[1]]
	}
	var wanted []string
	for _, line := range clauses(m.labelled(question)) {
		if putInFilm.MatchString(line) && !refuses(line) {
			wanted = append(wanted, materialsIn(line)...)
		}
	}
	placed := materialsIn(shots)
	left := slices.DeleteFunc(slices.Clone(wanted), func(name string) bool {
		return !strings.HasPrefix(name, "图片") || slices.Contains(placed, name) || !slices.Contains(materialsIn(plan.Prompt), name) || m.Looks[name] != "" ||
			pairsIn(besidesIt.ReplaceAllString(cmp.Or(referenceClause(plan.Prompt, name), listedWith(plan.Prompt, name)), "；"), shots) >= 0.6 // "礼盒以@图片4为准", and a shot of the 礼盒
	})
	if len(left) == 0 || len(left)*2 > len(wanted) { // called by what they show, as it seems
		return ""
	}
	return strings.Join(slices.Compact(left), "、") + "只写在开头的说明里，没有排进哪个镜头，成片里可能看不到。要它出现的话，告诉我放在第几个镜头。"
}
