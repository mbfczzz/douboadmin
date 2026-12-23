package core

import (
	"slices"
	"strings"
	"testing"
)

// A thing is to be as in the original again, in whatever words: the change to
// it goes, no other, and the sentence itself stays out of the prompt.
func TestAsInTheOriginalAgain(t *testing.T) {
	for note, list := range map[string]string{
		"背景换成海边": "背景跟原片一样|背景和原来一样|背景保持原片|背景用原来的|背景恢复原样|背景恢复|背景变回来|背景改回来|背景换回原片的|背景跟原视频一致|背景按原片来|背景跟原片一模一样|背景1:1还原|背景完全还原|" +
			"背景照着原片来|背景不用换|保留原背景|保留原来的背景|沿用原片背景|背景要和原片一样|还是原来的背景吧|还是原来的背景好看|场景跟原片一样|所有场景跟原片一样|背景和动作都跟原片一样|恢复原片的背景",
		"动作慢一点":     "动作跟原片一样|动作1:1还原|动作恢复原速|动作严格按照原片|保留原片动作|动作不要慢了",
		"镜头推近":      "镜头恢复原样|运镜跟原片一样|镜头按原片来|镜头还是用原片的",
		"把招牌改成“欢迎”": "招牌跟原片一样|招牌改回来|招牌恢复原样|保留原来的招牌|招牌还是用原来的吧|招牌别改了",
		"音乐换成轻快的":   "音乐跟原片一样|音乐换回来|音乐恢复|保留原来的音乐|声音跟原片一样",
		"衣服换成红色":    "衣服改回来|衣服恢复原来的颜色",
		"再加一只猫":     "不要加猫了|不加猫了|猫不要了",
	} {
		for _, line := range strings.Split(list, "|") {
			r := readingOf(note, "戴墨镜")
			r.read(line, line)
			if left, changed := r.left[note]; !changed || left != "" || len(r.left) > 1 || !slices.Equal(r.settled, []string{line}) || r.unclear {
				t.Errorf("%s, then %s: left %q, settled %q, unclear %v", note, line, r.left, r.settled, r.unclear)
			}
		}
	}
	// On the last version, on something else, or into something new.
	for _, line := range strings.Split("背景不变|背景保持原样|背景照旧|背景不要动|背景还是原来的|动作跟原片一样|其他跟原片一样|跟原片一样|1:1还原原片|换回黑色头发|画面跟原片一样", "|") {
		r := readingOf("背景换成海边", "戴墨镜")
		if r.read(line, line); len(r.left) > 0 || r.unclear {
			t.Errorf("%s: left %q, unclear %v", line, r.left, r.unclear)
		}
	}
	r := readingOf("背景换成海边", "戴墨镜")
	if r.read("画面恢复原样", "画面恢复原样"); r.left["背景换成海边"]+r.left["戴墨镜"] != "" || len(r.left) != 2 {
		t.Errorf("%q", r.left)
	}
}

// The same in whole conversations, with the lines to be said, and "改回" with
// something new.
func TestBackAgainOverTurns(t *testing.T) {
	for _, row := range strings.Split(strings.TrimSpace(`
背景换成海边，旁白：“大家好” / 背景改回来，女主戴墨镜 / 女主戴墨镜，旁白：“大家好”
背景换成海边，旁白：“大家好” / 背景改回来，旁白改回来，女主戴墨镜 / 女主戴墨镜
背景换成海边，戴墨镜 / 恢复原片的背景 / 戴墨镜
背景换成海边，戴墨镜 / 恢复原片 /
女主戴墨镜 / 背景恢复原样 / 女主戴墨镜
把招牌改成“欢迎” / 招牌改回“你好” / 招牌改成“你好”
背景换成海边 / 换成草原背景 / 换成草原背景
背景换成海边 / 背景换回室内 / 背景换回室内
头发染成红色 / 头发换回黑色 / 头发换回黑色
衣服换成红色 / 衣服还是照片里的吧 /
发型改成短发 / 头发还是按照片来 /
台词改成“大家好” / 台词改回来 /
女主说：“大家好” / 女主的台词改回“你好” / 女主说：“你好”
旁白：“大家好”，女主说：“你好” / 女主的台词改回来 / 旁白：“大家好”`), "\n") {
		part := append(strings.Split(row, " / "), "")
		first, second, want := part[0], strings.TrimSuffix(part[1], " /"), part[2]
		for _, noted := range []string{"", second} {
			m := seenPeople()
			turnPlan(t, &m, "女主换成@图片1，"+first+editMark, shortPlan, first, people("女主1")...)
			ref, edit := turnPlan(t, &m, second+editMark, shortPlan, noted, people("女主1")...)
			for _, text := range []string{ref, edit} {
				if got := strings.Join(asksFor(text), "，"); got != want {
					t.Errorf("%s, then %s (noted %q): %s, want %s", first, second, noted, got, want)
				}
			}
		}
	}
}
