package provider

import (
	"strings"
	"testing"
)

// A plan that did not pass: put right by what the user said, else answered
// with what to say next.

func swapPlanned(t *testing.T) *drama {
	d := filmProjectOf(t)
	ask := d.swapAsk("将@视频2 中的女主替换为@图片2 这张图", "source", "actor")
	d.save(ask, markedPlan(t.Context(), d, projectTurn(t.Context(), d, ask, true), swapAnswer))
	return d
}

func (d *drama) swapped(q, reply string, assets ...string) string {
	return markedPlan(d.t.Context(), d, projectTurn(d.t.Context(), d, d.swapAsk(q, assets...), true), reply)
}

func planned(prompt string) string {
	return "好的，这就换。\n```plan\n" + `{"kind":"video","title":"换人","prompt":"` + prompt + `","duration":10,"ratio":"9:16","resolution":"720p"}` + "\n```"
}

// The model wrote the swap in words only: the user need not say it again.
func TestASwapToldInWordsIsBound(t *testing.T) {
	loose := planned("编辑@视频2，把视频中的人物替换为@图片2中的人物，其他保持不变。")
	for q, assets := range map[string][]string{
		"我需要将@视频2 中的人物替换为@图片2": nil, "把视频里的人物换成她": {"source", "actor"}, "换成她": {"source", "actor"}, "替换@视频2中的人物": {"actor"}, "用这张照片换掉视频里的人": {"source", "actor"},
	} {
		if got := filmProjectOf(t).swapped(q, loose, assets...); !strings.Contains(got, "【主体】将@视频2中的人物主体替换为@图片2中的人物。人脸必须优先替换，不能只换衣服。") || !strings.Contains(got, `"editMode":true`) {
			t.Errorf("%q: %s", q, got)
		}
	}
	if got := filmProjectOf(t).swapped("把视频里的女主换成@图片2", loose, "source"); !strings.Contains(got, "将@视频2中的女主主体替换为@图片2中的人物") {
		t.Error("not by the name the user gave", got)
	}
}

func TestAReasonComesWithAWayOn(t *testing.T) {
	loose, none := planned("编辑@视频2，把视频中的人物替换为@图片2中的人物。"), planned("镜头1：她走进咖啡店；镜头2：坐下。")
	for _, x := range []struct{ q, reply, next string }{
		{"把视频里的女主换掉", none, "女主换成@图片2｜女主换成@图片1"},
		{"我想复刻这个视频", none, "就用@视频2｜就用@视频1"},
		{"用@图片1做一条奶茶广告", none, "把@图片1用上，重新出方案"},
		{"只用文字分镜重拍，不要原片", loose, "去掉它，重新出方案｜还是用@视频2"},
	} {
		got := filmProjectOf(t).swapped(x.q, x.reply)
		if planBlock.MatchString(got) || !strings.HasSuffix(got, "\n\n接下来："+x.next) {
			t.Errorf("%q: %s", x.q, got)
		}
		// An older client shows the line as text.
		d := filmProjectOf(t)
		ask := d.swapAsk(x.q)
		ask.Input.AgentTurn.Plain = true
		if got := markedPlan(t.Context(), d, ask, x.reply); strings.Contains(got, "接下来") || planBlock.MatchString(got) {
			t.Errorf("%q: %s", x.q, got)
		}
	}
	// Words asked for are no plan that did not pass.
	if got := filmProjectOf(t).swapped("帮我写一段提示词，只要提示词", loose); strings.Contains(got, "接下来") {
		t.Error(got)
	}
}

// A message that only sets something is put on the plan at hand, whatever the
// model made of it.
func TestASettingIsPutOnThePlanAtHand(t *testing.T) {
	for _, wrong := range []string{strings.ReplaceAll(swapAnswer, "图片2", "图片1"), planned("镜头1：她走进咖啡店；镜头2：坐下。")} {
		for q, want := range map[string]string{"换成480p": `"resolution":"480p"`, "时长改成8秒": `"duration":8`, "就这样出方案": `"duration":10`, "竖屏": `"ratio":"9:16"`} {
			got := swapPlanned(t).swapped(q, wrong)
			if !strings.Contains(got, want) || !strings.Contains(got, "将@视频2中的女主主体替换为@图片2中的人物") || !strings.Contains(got, `"editMode":true`) || strings.Contains(got, "接下来") {
				t.Errorf("%q: %s", q, got)
			}
		}
	}
	// What changes the plan itself is asked about.
	if got := swapPlanned(t).swapped("台词短一点", strings.ReplaceAll(swapAnswer, "图片2", "图片1")); !strings.HasSuffix(got, "接下来：女主用@图片2｜女主改用@图片1") {
		t.Error(got)
	}
}

// "背景换到海边" is of the swap at hand: the card still offers to edit.
func TestAChangeToASwapIsStillAnEdit(t *testing.T) {
	answer := strings.Replace(swapAnswer, `"editVideo"`, `"editNotes":"背景换到海边","editVideo"`, 1)
	for _, q := range []string{"背景换到海边", "把背景换到海边", "继续，背景换到海边"} {
		if got := swapPlanned(t).swapped(q, answer); !strings.Contains(got, `"editMode":true`) || !strings.Contains(got, "背景换到海边。") {
			t.Errorf("%q: %s", q, got)
		}
	}
}

func TestAVideoThatIsNotThere(t *testing.T) {
	loose := planned("编辑@视频2，把视频中的人物替换为@图片2中的人物。")
	d := swapPlanned(t)
	if got := d.swapped("帮我替换视频17中的人物", loose, "actor"); !strings.HasPrefix(got, "项目里没有视频17，这次按视频2来；要用别的，说一下编号就行。") || !strings.Contains(got, `"editVideo":"@视频2"`) {
		t.Error("not the one talked of", got)
	}
	if got := filmProjectOf(t).swapped("帮我替换视频17中的人物", strings.ReplaceAll(loose, "视频2", "视频1"), "old", "actor"); !strings.Contains(got, "这次按视频1来") {
		t.Error("not the one sent", got)
	}
	for _, q := range []string{"把@视频2 里的女主换成@图片2", "做一条视频10秒的", "视频16:9就行", "台词改成“视频17里见”"} {
		j := projectTurn(t.Context(), d, d.swapAsk(q), true)
		if j.Input.AgentTurn.Instead != "" || j.Input.Prompt != q {
			t.Error(q, j.Input.Prompt)
		}
	}
}

// Named, 编辑模式 is what the plan is made for, however the rest is put.
func TestEditingByNameWins(t *testing.T) {
	for q, edit := range map[string]bool{"用编辑模式重试": true, "用编辑模式重新做": true, "换编辑模式重做一版": true, "不用编辑模式，重新做": false, "用参考模式重试": false} {
		if got := swapPlanned(t).swapped(q, swapAnswer); strings.Contains(got, `"editMode":true`) != edit || !planBlock.MatchString(got) {
			t.Errorf("%q: %s", q, got)
		}
	}
}
