package provider

import (
	"doubo/server/internal/core"
	"strings"
	"testing"
)

// Whole talks about one swap, a line each: what a message is answered with
// (复刻: recommended; 点名: made for 复刻模式 as it was asked for; 其他: 参考 or 编辑;
// 文字: no plan), [what the plan was made in], a direction of the model's {…},
// and "?" before a message that is answered in words.
func TestTalksOfASwap(t *testing.T) {
	const ask = "把@视频2 里的女主换成@图片2 → 复刻 / "
	for _, talk := range strings.Split(strings.TrimSpace(`
[参考] / 再来一版 → 复刻 / 换成480p → 复刻
[编辑] / 重新出方案 → 复刻 / 背景换成海边{背景换成海边} → 其他 / 换成480p{背景换成海边} → 其他
[复刻] / 按这个生成 → 复刻 / 不满意，再来一版 → 复刻
[参考] / 重新生成 → 复刻 / 不像，重新做一版 → 复刻 / [复刻] / 重做 → 复刻
重新生成 → 复刻 / 用@图片2再做一版 → 复刻
编辑模式 → 其他 / 换成480p → 其他 / 用复刻模式 → 点名 / 换成720p → 点名
用编辑模式吧 → 其他 / ?复刻模式要等多久 / 重新出方案 → 其他
复刻模式太慢了 → 其他 / 换成480p → 其他
?复刻模式太慢了 / 重新出方案 → 其他
[复刻] / 复刻模式太慢了，有没有快一点的 → 其他
换个模式 → 其他 / 重新出方案 → 其他
有没有快点的方式 → 其他 / 重新生成 → 其他 / 还是复刻吧 → 复刻
?不用复刻模式，先帮我写个发布文案 / 重新出方案 → 其他
做成横屏 → 其他 / 换成480p → 其他 / 还是竖屏吧 → 复刻 / 换成720p → 复刻
时长5秒 → 其他 / 重新出方案 → 其他 / 时长还是跟原片一样 → 复刻
剪短一点 → 其他 / 好的，就这样出方案 → 其他
其他人物自己生成 → 其他 / 换成480p → 其他
声音还是原视频的声音 → 复刻 / 要原声 → 复刻
换得自然一点 → 复刻 / 人物表情自然一点 → 复刻
[复刻 出错] / 换脸失败了，重新出方案 → 其他
[编辑 出错] / 换脸失败了，重新出方案 → 复刻
[复刻 出错] / [参考] / 脸没换成功，重新出方案 → 复刻
[参考] / 脸没换成功，重新出方案 → 复刻 / [复刻] / 脸没换成功，再试一次 → 其他
[参考] / 五官没变，重新出方案 → 复刻 / 脸没换成功，重新生成一次 → 复刻
原片2个路人去掉{原片2个路人去掉} → 其他 / 换成480p{原片2个路人去掉} → 其他
背景换成海边{背景换成海边} → 其他 / 背景跟原片一样就行{背景与原片一致} → 复刻
背景换成海边{背景换成海边} → 其他 / 背景和原视频一致{背景与原片一致} → 复刻
把女主换成@图片2，复刻模式就不用了 → 其他 / 换成480p → 其他
用复刻模式重新出方案 → 点名 / 复刻模式太慢了 → 其他`), "\n") {
		d := swapProject(t)
		d.standsUp("source")
		last, prompts := "", map[string]string{}
		for i, step := range strings.Split(ask+talk, " / ") {
			if made, ok := strings.CutPrefix(step, "["); ok {
				made, broke := strings.CutSuffix(strings.TrimSuffix(made, "]"), " 出错")
				way := map[string][3]string{"参考": {"omni_ref", "", "prompt"}, "编辑": {core.VideoEdit, "", "editPrompt"}, "复刻": {core.VideoEdit, core.RecastSwap, "editPrompt"}}[made]
				d.submits(way[0], way[1], prompts[way[2]], broke)
				continue
			}
			var files []string
			if i == 0 {
				files = []string{"source", "actor"}
			}
			if q, words := strings.CutPrefix(step, "?"); words {
				d.answers(d.opensOn(q), "好的，我看一下。")
				continue
			}
			q, want, _ := strings.Cut(step, " → ")
			q, note, _ := strings.Cut(strings.TrimSuffix(q, "}"), "{")
			last = d.answers(d.opensOn(q, files...), strings.Replace(swapAnswer, `"editVideo"`, `"editNotes":"`+note+`","editVideo"`, 1))
			got := "其他"
			switch {
			case isBest(last):
				got = "复刻"
			case strings.Contains(last, chosen):
				got = "点名"
			case !planBlock.MatchString(last):
				got = "文字"
			}
			if got != want {
				t.Errorf("%s\n  %q opens on %s: %s", talk, q, got, last)
				break
			}
			prompts = planFields(t, last)
		}
	}
}

// After a swap was made a message may be of something new. The original is not
// edited for it, nor is the model told to replace anybody.
func TestWhatComesAfterASwap(t *testing.T) {
	const fresh = "好的。\n```plan\n{\"kind\":\"video\",\"title\":\"海边\",\"prompt\":\"@图片2中的女生在海边跳舞，镜头缓慢推近。\",\"duration\":10,\"ratio\":\"9:16\"}\n```"
	after := func(t *testing.T) *drama {
		d := swapProject(t)
		d.submits(core.VideoEdit, core.RecastSwap, planFields(t, d.answers(d.opensOn("把@视频2 里的女主换成@图片2", "source", "actor"), swapAnswer))["editPrompt"], false)
		return d
	}
	for _, q := range []string{"让@图片2里的女生在海边跳舞", "只用@图片2，做一条海边跳舞的视频", "不参考原片，做一条她在海边跳舞的视频", "图生视频：@图片2在海边跳舞"} {
		d := after(t)
		if got := d.answers(d.opensOn(q), fresh); strings.Contains(got, `"editMode"`) || strings.Contains(got, "视频2") || !strings.Contains(got, "镜头缓慢推近") {
			t.Errorf("%q: %s", q, got)
		}
	}
	d := after(t)
	for q, want := range map[string]bool{"怎么下载": false, "不错，就要这个": false, "我想做另一个视频": false, "调一下颜色": false, "重新生成": true, "再来一版，脸要更像": true} {
		if told := strings.Contains(d.system(d.opensOn(q)), "【本轮整人替换】"); told != want {
			t.Errorf("%q, told to replace somebody: %v", q, told)
		}
	}
}

// standsUp gives a video of the project twelve seconds of an upright picture.
func (d *drama) standsUp(id string) {
	d.t.Helper()
	row, err := d.Get(d.t.Context(), "assets", id)
	if err != nil {
		d.t.Fatal(err)
	}
	row.Data = core.Data(map[string]any{"type": "video/mp4", "duration": 12, "width": 720, "height": 1280})
	if _, err = d.Put(d.t.Context(), "assets", row, row.Version); err != nil {
		d.t.Fatal(err)
	}
}

// What the model says of the way its plan is for is left out where the card is
// on another; it is not told either that the plan is for 参考模式.
func TestTheWordsGoWithTheCard(t *testing.T) {
	const q = "把@视频2 里的女主换成@图片2"
	plan := planBlock.FindString(swapAnswer)
	for said, want := range map[string]string{
		"好的，已按参考模式写好方案，动作照原片保留。":               "好的，已写好方案，动作照原片保留。",
		"这版按编辑模式写好了：女主换成图中的人，其他不变。":            "这版写好了：女主换成图中的人，其他不变。",
		"按你的要求用「编辑模式」把女主换成图中的人，衣服保留原片的。":       "按你的要求把女主换成图中的人，衣服保留原片的。",
		"我用编辑原片的方式把女主换成了图中的人，男主不动。":            "我把女主换成了图中的人，男主不动。",
		"好的，方案按原片编辑：女主换成图中的人，其余保持。":            "好的，女主换成图中的人，其余保持。",
		"1. 女主换成图中的人\n2. 采用编辑模式\n3. 背景不变":      "1. 女主换成图中的人\n3. 背景不变",
		"建议先用参考模式试一版，不满意再说。女主换成图中的人。":          "女主换成图中的人。",
		"好的，这一版走编辑模式，女主换成图中的人，台词“我用编辑模式做的”不变。": "好的，女主换成图中的人，台词“我用编辑模式做的”不变。",
		"女主换成图中的人。如果还要换背景，建议用编辑模式。":            "女主换成图中的人。如果还要换背景，建议用编辑模式。",
		"如果想保留原来的衣服，用编辑模式；要整个人都换，用参考模式。":       "如果想保留原来的衣服，用编辑模式；要整个人都换，用参考模式。",
		"这次建议使用参考模式，背景保持原样。":                   "背景保持原样。",
		"女主换成图中的短发女士，其余照原片，建议走原片编辑，优先匹配人脸。":    "女主换成图中的短发女士，其余照原片，优先匹配人脸。",
		"已经换好了，用的是复刻模式。":                       "已经换好了，用的是复刻模式。",
		"女主换成了图中的人，其余照原片。":                     "女主换成了图中的人，其余照原片。",
		"女主已经换好。想连背景一起换，可以用参考模式重新生成。":          "女主已经换好。想连背景一起换，可以用参考模式重新生成。",
	} {
		d := swapProject(t)
		got := d.answers(d.opensOn(q, "source", "actor"), said+"\n"+plan)
		if text := strings.TrimSpace(planBlock.ReplaceAllString(got, "")); !isBest(got) || text != want {
			t.Errorf("%q: %q", said, text)
		}
	}
	d := swapProject(t)
	if got := d.answers(d.opensOn(q+"，背景换成海边", "source", "actor"), "好的，这次用复刻模式，背景换成海边。\n"+strings.Replace(plan, `"editVideo"`, `"editNotes":"背景换成海边","editVideo"`, 1)); isBest(got) || !strings.HasPrefix(got, "好的，背景换成海边。") {
		t.Error(got)
	}
	const lead = "优先按参考模式写方案"
	j := d.opensOn(q, "source", "actor")
	if system := d.system(j); strings.Contains(system, lead) || !strings.Contains(system, "【本轮整人替换】prompt 用“参考”") {
		t.Error("told to write for 参考模式")
	}
	if j.Input.AgentTurn.RecastOwn = false; !strings.Contains(d.system(j), lead) {
		t.Error("another client's turn is written for as before")
	}
}
