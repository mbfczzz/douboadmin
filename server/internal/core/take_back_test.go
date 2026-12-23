package core

import (
	"slices"
	"strings"
	"testing"
)

// wishTurns runs rows of "the people | what is asked first | then | what is
// left to do", with the second request noted by the model or not. If that
// makes a difference, a last part is what is left when it is not.
func wishTurns(t *testing.T, rows string) {
	t.Helper()
	for _, row := range strings.Split(strings.TrimSpace(rows), "\n") {
		f := strings.Split(row, "|")
		for noted, want := range map[string]string{f[2]: f[3], "": f[len(f)-1]} {
			if ref, edit := twoTurns(t, f, noted); wishes(ref) != sorted(want) || wishes(edit) != sorted(want) {
				t.Errorf("%s, noted %q: %q", row, noted, wishes(edit))
			}
		}
	}
}

// twoTurns is the drafts after the second request of such a row.
func twoTurns(t *testing.T, row []string, noted string) (ref, edit string) {
	cast, swap, m := people(row[0]), "", seenPeople()
	for _, p := range cast {
		swap += p.Role + "换成" + p.Image + "，"
	}
	turnPlan(t, &m, swap+row[1]+editMark, shortPlan, row[1], cast...)
	return turnPlan(t, &m, row[2]+editMark, shortPlan, noted, cast...)
}

func wishes(prompt string) string { return strings.Join(asksFor(prompt), "，") }

func sorted(list string) string {
	parts := strings.Split(list, "，")
	slices.Sort(parts)
	return strings.Join(parts, "，")
}

// "不戴了" names nothing, and means whatever was to be worn.
func TestShortWaysToTakeBack(t *testing.T) {
	wishTurns(t, `
女主1|戴墨镜|不戴了|
女主1|戴墨镜，背景换成海边|算了不戴了|背景换成海边
女主1|墨镜换成黑色的，戴帽子|都不戴了|
女主1|头发换成红色，发型改成短发|不染了|发型改成短发
女主1|头发换成红色，发型改成短发|不剪了|头发换成红色
女主1|穿红色连衣裙，戴墨镜|不穿了|戴墨镜
女主1|再加一只猫，背景换成海边|不加了|背景换成海边
女主1|让她笑一下，镜头推近|不笑了|镜头推近
女主1|衣服换成红色，背景换成海边|颜色不换了|背景换成海边
女主1|背景换成海边|不改了|背景换成海边
女主1|背景换成海边，戴墨镜|上面说的都不要了|
女主1|背景换成海边，戴墨镜|全部恢复|
女主1|背景换成海边|还是上一版好|背景换成海边
女主1|音乐换成轻快的，背景换成海边|背景不要改了，音乐留着|音乐换成轻快的
女主1|背景换成海边，音乐换成轻快的|只要背景换，音乐不换|背景换成海边，音乐不换
女主1|戴墨镜|算了|戴墨镜
女主1|背景换成海边|还是原来的好|
女主1|背景换成海边|还是原来的背景比较合适|
女主1|背景换成海边|原来的背景更好看|
女主1|衣服换成红色|还是原来的颜色好看|
女主1|头发染成红色|还是原来的发色好看|
女主1|音乐换成轻快的|还是原来的音乐好听|
女主1|让她坐着说，背景换成海边|不要坐着说|背景换成海边
女主1|背景换成海边，再加一只猫|猫不要了，背景留着|背景换成海边`)
}

// What is not taken back of a wish goes on: the other thing, the others'.
func TestTheRestOfAWishGoesOn(t *testing.T) {
	wishTurns(t, `
女主1|戴墨镜和帽子|帽子不戴了|戴墨镜
女主1|戴墨镜和帽子|墨镜不要了|戴帽子
女主1|戴墨镜和帽子|帽子跟图片一样|戴墨镜，帽子跟图片一样
女主1|再加一只猫和一只狗|猫不要了|再加一只狗
女主1|再加一只猫和一只狗|狗不要了|再加一只猫
女主1|鞋子和裤子都换成白色|鞋子不换了|裤子换成白色
女主1|鞋子和裤子都换成白色|裤子换成黑色|鞋子换成白色，裤子换成黑色
女主1|背景换成海边和沙滩|沙滩不要了|背景换成海边
女主1 男主2|两个人都戴墨镜|男主不戴了|女主戴墨镜
女主1 男主2|女主和男主都戴墨镜|男主不戴墨镜了|女主戴墨镜
女主1 男主2|男女主都戴墨镜|他不戴了|女主戴墨镜
女主1 男主2|两个人都戴墨镜|男主不戴了，女主也不戴了|
女主1 男主2|两个人都戴墨镜|都不戴了|
女主1 男主2|女主戴墨镜，背景换成海边|墨镜男主戴，女主不戴|背景换成海边，墨镜男主戴|背景换成海边
女主1 男主2 店员3|都穿西装|店员不穿了|女主和男主穿西装`)
}

// One of them wants otherwise, or is to be the only one.
func TestOneOfThemWantsOtherwise(t *testing.T) {
	wishTurns(t, `
女主1 男主2|都穿西装|女主穿裙子|男主穿西装，女主穿裙子
女主1 男主2|衣服都换成红色|男主的衣服换成蓝色|女主的衣服换成红色，男主的衣服换成蓝色
女主1 男主2|两个人的头发都染成黑色|女主的头发染成棕色|男主的头发染成黑色，女主的头发染成棕色
女主1 男主2|动作慢一点|男主动作快一点|女主的动作慢一点，男主动作快一点
女主1 男主2|给两个人都换上汉服|男主穿西装|女主换上汉服，男主穿西装
女主1 男主2|都戴帽子|只有女主戴帽子|只有女主戴帽子
女主1 男主2|背景换成海边|男主换上西装|背景换成海边，男主换上西装
女主1 男主2|女主动作慢一点|男主动作快一点|女主动作慢一点，男主动作快一点`)
}
