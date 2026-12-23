package core

import (
	"strings"
	"testing"
)

// The model may list the wishes of earlier turns once more, also those that
// were changed since. Each row: 第一轮 / 第二轮 / 第三轮 / 模型这轮的备注 / 方案里的要求.
func TestEarlierWishesListedAgain(t *testing.T) {
	face := faceReference{"女主", "@图片1"}
	third := func(row []string, pending bool) (ref, edit string) {
		m := seenPeople()
		turnPlan(t, &m, "女主换成@图片1，"+row[0]+editMark, shortPlan, row[0], face)
		turnPlan(t, &m, row[1]+editMark, shortPlan, row[1], face)
		m.Pending = pending
		return turnPlan(t, &m, row[2]+editMark, shortPlan, row[3], face)
	}
	for _, row := range strings.Split(strings.TrimSpace(`
背景换成海边 / 背景换成雪山 / 再加一只猫 / 背景换成海边，背景换成雪山，再加一只猫 / 背景换成雪山，再加一只猫
背景换成海边 / 背景换成雪山 / 再加一只猫 / 背景换成海边，再加一只猫 / 背景换成雪山，再加一只猫
背景换成海边 / 背景换成雪山 / 再加一只猫吧 / 背景换成海边，画面里加一只猫 / 背景换成雪山，画面里加一只猫
背景换成海边 / 背景换成雪山 / 背景换成沙漠 / 背景换成海边，背景换成雪山，背景换成沙漠 / 背景换成沙漠
背景换成海边 / 背景换成雪山 / 还是海边好看 / 背景换成海边 / 背景换成海边
背景换成海边 / 背景换成雪山 / 再加一只猫，还是海边好看 / 再加一只猫，背景换成海边 / 再加一只猫，背景换成海边
衣服换成红色 / 衣服改成蓝色 / 再加一只猫 / 衣服换成红色，再加一只猫 / 衣服改成蓝色，再加一只猫
换套衣服，衣服要红色的 / 戴墨镜 / 再加一只猫 / 换套衣服，衣服要红色的，戴墨镜，再加一只猫 / 衣服要红色的，戴墨镜，再加一只猫
灯光暖一点 / 灯光冷一点 / 再加一只猫 / 灯光暖一点，再加一只猫 / 灯光冷一点，再加一只猫
女主说：“你好” / 台词改成“大家好” / 再加一只猫 / 女主说：“你好”，再加一只猫 / 女主说：“大家好”，再加一只猫
女主说：“你好” / 台词改成“大家好” / 女主再说一句“再见” / 女主说：“你好”，台词改成“大家好”，女主再说一句“再见” / 女主说：“大家好”，女主说：“再见”
背景换成海边 / 背景换成雪山 / 台词改成“大家好” / 背景换成海边，台词改成“大家好” / 背景换成雪山，台词：“大家好”
动作不变 / 动作快一点 / 再加一只猫 / 动作不变，再加一只猫 / 动作快一点，再加一只猫
背景不变 / 背景换成海边 / 再加一只猫 / 背景不变，再加一只猫 / 背景换成海边，再加一只猫`), "\n") {
		f := strings.Split(row, " / ")
		if ref, edit := third(f, false); wishes(ref) != sorted(f[4]) || wishes(edit) != sorted(f[4]) {
			t.Errorf("%s\n got %s", row, wishes(ref))
		}
	}
	// A turn without a draft may have asked for what is listed now.
	if ref, _ := third([]string{"背景换成海边", "背景换成雪山", "再加一只猫", "背景换成沙漠，再加一只猫"}, true); wishes(ref) != sorted("背景换成沙漠，再加一只猫") {
		t.Error(wishes(ref))
	}
	for _, row := range []string{"衣服不变 / 衣服也换吧 / 再加一只猫 / 衣服不变，再加一只猫", "头发不变 / 头发也换吧 / 再加一只猫 / 头发不变，再加一只猫", "只换脸 / 整个人都换 / 再加一只猫 / 只换脸，再加一只猫"} {
		for i, text := range []string{"保留原片", "发型、身形、整套穿着和配饰全部换成"} {
			if ref, edit := third(strings.Split(row, " / "), false); strings.Contains(ref, text) != (i == 1) || strings.Contains(edit, text) != (i == 1) {
				t.Errorf("%s\n%s", row, ref)
			}
		}
	}
	for _, still := range []string{"衣服不变", "只换脸"} {
		if ref, _ := third([]string{still, "戴墨镜", "再加一只猫", still + "，戴墨镜，再加一只猫"}, false); !strings.Contains(ref, "保留原片服装") {
			t.Errorf("%s\n%s", still, ref)
		}
	}
}

func TestPendingUntilTheNextDraft(t *testing.T) {
	var m AgentMemory
	names := map[string]string{"v": "视频1", "p": "图片1"}
	chat := func(prompt, result string) {
		m.Observe(Job{ID: prompt, Status: "succeeded", Input: JobInput{Kind: "chat", Prompt: prompt}, Result: result}, names)
	}
	chat("女主换成图片1", "```plan\n"+`{"kind":"video","prompt":"编辑@视频1"}`+"\n```")
	if m.Pending {
		t.Fatal("a draft leaves nothing pending")
	}
	if chat("背景换成海边，可以吗", "要保留人物吗？"); !m.Pending {
		t.Fatal("asked without a draft")
	}
	if chat("继续", "```plan\n"+`{"kind":"video","prompt":"编辑@视频1，背景换成海边"}`+"\n```"); m.Pending {
		t.Fatal("the new draft has it")
	}
}
