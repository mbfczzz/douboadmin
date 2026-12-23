package core

import (
	"strings"
	"testing"
)

// The plan may put in one more than the last draft. The next turn has to
// speak of someone for that: a wish on the scene, a setting or "再来一条"
// does not, above all not when the user has them stay as they are.
func TestNobodyJoinsUncalled(t *testing.T) {
	var rows []string
	for _, first := range []string{"女主换成@图片1，男主保持原样|女主1|男主保持原样", "女主换成@图片1，男主不换|女主1|男主不换", "只换女主，换成@图片1|女主1|"} {
		f := strings.Split(first, "|")
		for _, next := range strings.Split("女主戴墨镜；女主戴墨镜|背景换成海边；背景换成海边|再来一条|时长改成10秒|字幕去掉|用编辑模式|没换脸，重新来|旁白：“欢迎”；旁白：“欢迎”", "|") {
			q, asks, _ := strings.Cut(next, "；")
			want := strings.Trim(asks+"；"+f[2], "；")
			if asks > "男" || f[2] == "" { // as sorted
				want = strings.Trim(f[2]+"；"+asks, "；")
			}
			row := strings.TrimSuffix("女主1 男主2|"+f[0]+"|"+f[1]+"|"+f[2], "|") + " / " + strings.TrimSuffix("女主1 男主2|"+q+"|女主1|"+want, "|")
			rows = append(rows, row)
		}
		for _, next := range strings.Split("男主也换成@图片2|男主也换|把他也换了|两个人都换|都换|@图片2也用上|第二张给另一个人|再加一个人", "|") {
			m := seenPeople()
			turnPlan(t, &m, f[0]+editMark, shortPlan, "", people("女主1 男主2")...)
			ref, _ := turnPlan(t, &m, next+editMark, shortPlan, "", people("女主1 男主2")...)
			if cast := renderedPortraits(ref); !samePortraitCast(people("女主1 男主2"), cast) {
				t.Errorf("%s, then %s: %v", f[0], next, cast)
			}
		}
	}
	castTurns(t, strings.Join(rows, "\n"))
}
