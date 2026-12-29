package core

import (
	"strings"
	"testing"
)

// Whoever is replaced goes by what can be seen of them.
func TestAgentNamesPeopleByTheirLooks(t *testing.T) {
	if !strings.Contains(agentRemakeRules, roleNaming) || strings.Contains(agentFacePlanRules, `"role":"女主"`) {
		t.Error("the plan rules name nobody by their looks")
	}
	for _, ref := range []bool{true, false} {
		if !strings.Contains(AgentEditGuide(ref, false), "看得见的特征称呼") {
			t.Error("not said for this turn", ref)
		}
	}
}

// The user goes on saying 女主: it is the same person, with the same photo.
func TestLooksNameIsWhomTheUserMeans(t *testing.T) {
	castTurns(t, `
白裙女生1|把视频中的女生换成@图片1|白裙女生1
白裙女生1|把女主角换成@图片1|白裙女生1
白裙女生1|把美女换成@图片1|白裙女生1
白裙女生1|把左边的女生换成@图片1|左边的女生1
白裙女生1|把老板娘换成@图片1|老板娘1
长发女生1 黑西装男士2|女主换成@图片1，男主换成@图片2|长发女生1 黑西装男士2
白裙女生1 红裙女生2|两个女生换成@图片1和@图片2|白裙女生1 红裙女生2
白裙女生1|把女主换成@图片1|白裙女生1 / 女主1 男主2|男主也换成@图片2|白裙女生1 男主2`)
}

// Clothes or hair in a name only tell who it is: they are not kept, neither
// those of the one replaced nor those of someone who stays.
func TestLooksNameKeepsNoLooks(t *testing.T) {
	for _, name := range []string{"白裙女生", "长发女生", "黑西装男士", "戴眼镜的女生"} {
		for _, notes := range []string{"", "灰外套男士保持原样"} {
			m := seenPeople()
			prompt, edit := turnPlan(t, &m, "把视频里的人换成@图片1"+editMark, shortPlan, notes, faceReference{name, "@图片1"})
			for _, text := range []string{prompt, edit} {
				if !strings.Contains(text, "中的"+name+"主体替换为@图片1中的人物。"+FaceReplacementPriority) ||
					!strings.Contains(text, "发型、身形、整套穿着和配饰全部换成") || !strings.Contains(text, defaultPersonRule) || !strings.Contains(text, notes) {
					t.Errorf("%s, %q:\n%s", name, notes, text)
				}
			}
		}
	}
}
