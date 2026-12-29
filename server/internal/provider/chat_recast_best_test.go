package provider

import (
	"doubo/server/internal/core"
	"slices"
	"strings"
	"testing"
)

// opensOn is a turn of a client whose card has 复刻模式 on it, while a model of
// that takes 视频2 of the project.
func (d *drama) opensOn(q string, assets ...string) core.Job {
	j := d.swapAsk(q, assets...)
	t := j.Input.AgentTurn
	t.Card, t.RecastOwn, t.Editors = true, true, append(t.Editors, "原片复刻")
	t.Recasts = []core.RecastModel{{Name: "原片复刻", Ways: []string{core.RecastSwap, core.RecastMotion}, From: 4, To: 30, Fits: true, Videos: []string{"视频2"}}}
	return projectTurn(d.t.Context(), d, j, true)
}

func (d *drama) answers(j core.Job, reply string) string {
	d.t.Helper()
	got := markedPlan(d.t.Context(), d, j, reply)
	d.save(j, got)
	return got
}

// submits has the plan at hand made as the card sends it: its files are
// numbered as that job has them. broke: the job ends in an error.
func (d *drama) submits(mode, way, prompt string, broke bool) {
	d.t.Helper()
	j := d.turn(strings.NewReplacer("视频2", "视频1", "图片2", "图片1").Replace(prompt), "source", "actor")
	j.Input.Kind, j.Input.Purpose, j.Input.Mode, j.Input.RecastMode, j.Input.Duration = "video", "", mode, way, 10
	if !broke {
		d.finish(j, 10)
		return
	}
	_, err := d.CreateJob(d.t.Context(), j)
	if c, e := d.Claim(d.t.Context()); err != nil || e != nil || d.Finish(d.t.Context(), c, "", "生成失败") != nil {
		d.t.Fatal(err, e)
	}
}

func swapProject(t *testing.T) *drama {
	d := filmProjectOf(t)
	addReferenceModel(t, d)
	return d
}

const opens, chosen = `"prefer":"recast"`, `"recast":"object_swap"`

func isBest(reply string) bool {
	return strings.Contains(reply, opens) && strings.Contains(reply, chosen) && strings.Contains(reply, `"editMode":true`)
}

// Whatever words ask for it, a plan that only puts somebody else into the
// original opens on 复刻模式, in every turn of the project; one with more to
// change does not, and is recommended as it was.
func TestAPlainSwapOpensOnRecast(t *testing.T) {
	for _, q := range []string{"把@视频2 里的女主换成@图片2", "将@视频2 中的女主替换为@图片2 这张图", "人物换成我发的照片，真人出镜，画面内容背景都按视频内，不要穿帮", "女主整个人换成@图片2", "@视频2 换脸，用@图片2，衣服也换"} {
		d := swapProject(t)
		if got := d.answers(d.opensOn(q, "source", "actor"), swapAnswer); !isBest(got) {
			t.Errorf("%q: %s", q, got)
		}
	}
	d := swapProject(t)
	first := d.answers(d.opensOn("把@视频2 里的女主换成@图片2", "source", "actor"), "这次采用编辑模式。\n"+swapAnswer)
	if !isBest(first) || strings.Contains(first, "建议") || strings.Contains(first, "编辑模式") || strings.Contains(first, core.RecastWait) || strings.Contains(first, "已按复刻模式出方案") {
		t.Fatal(first)
	}
	for _, q := range []string{"重新出方案", "换成480p", "要有精细化动作和运镜"} {
		if got := d.answers(d.opensOn(q), swapAnswer); !isBest(got) || strings.Contains(got, core.RecastWait) { // recommended, not asked for
			t.Errorf("%q: %s", q, got)
		}
	}
	noted := func(note string) string {
		return strings.Replace(swapAnswer, `"editVideo"`, `"editNotes":"`+note+`","editVideo"`, 1)
	}
	if got := d.answers(d.opensOn("背景换到海边"), noted("背景换到海边")); isBest(got) || strings.Contains(got, `"recast"`) || !strings.Contains(got, `"prefer":"ref"`) && !strings.Contains(got, `"prefer":"edit"`) {
		t.Error("with another background:", got)
	}
	if got := d.answers(d.opensOn("背景还是用原来的"), noted("背景保持原样")); !isBest(got) {
		t.Error("the background is back:", got)
	}
	if got := d.answers(d.opensOn("用编辑模式重新出方案"), swapAnswer); isBest(got) || !strings.Contains(got, `"prefer":"edit"`) {
		t.Error("编辑模式 named:", got)
	}
	if got := d.answers(d.opensOn("换成720p"), swapAnswer); isBest(got) {
		t.Error("编辑模式 forgotten:", got)
	}
	if got := d.answers(d.opensOn("还是用复刻模式"), swapAnswer); !strings.Contains(got, chosen) || !strings.HasPrefix(got, core.RecastWait) {
		t.Error("asked for by name:", got)
	}
}

// A wish for a frame or a length is held against those of the original.
func TestAWishForWhatTheOriginalHas(t *testing.T) {
	for wish, best := range map[string]bool{"竖屏": true, "9:16": true, "时长12秒": true, "横屏": false, "3:4": false, "时长8秒": false} {
		d := swapProject(t)
		row, err := d.Get(t.Context(), "assets", "source")
		if err != nil {
			t.Fatal(err)
		}
		row.Data = core.Data(map[string]any{"type": "video/mp4", "duration": 12, "width": 720, "height": 1280})
		if _, err = d.Put(t.Context(), "assets", row, row.Version); err != nil {
			t.Fatal(err)
		}
		if got := d.answers(d.opensOn("把@视频2 里的女主换成@图片2，"+wish, "source", "actor"), swapAnswer); isBest(got) != best || !planBlock.MatchString(got) {
			t.Errorf("%q: %s", wish, got)
		}
	}
}

// Only a card that has 复刻模式, and a video that it takes: any other turn is
// answered as it was before.
func TestWhoIsNotLedToRecast(t *testing.T) {
	const q = "把@视频2 里的女主换成@图片2"
	for name, change := range map[string]func(*core.AgentTurn){
		"复刻模式 under 编辑模式":      func(t *core.AgentTurn) { t.RecastOwn = false },
		"a card told in words": func(t *core.AgentTurn) { t.Card = false },
		"no such model":        func(t *core.AgentTurn) { t.Recasts = nil },
		"another video":        func(t *core.AgentTurn) { t.Recasts[0].Videos = []string{"视频1"} },
		"no swap in it":        func(t *core.AgentTurn) { t.Recasts[0].Ways = []string{core.RecastCreative} },
		"told by its Fits":     func(t *core.AgentTurn) { t.Recasts[0].Videos = nil }, // a turn sent before this
	} {
		d := swapProject(t)
		j := d.opensOn(q, "source", "actor")
		change(j.Input.AgentTurn)
		if got := d.answers(j, swapAnswer); strings.Contains(got, `"recast"`) || strings.Contains(got, "复刻模式") || !strings.Contains(got, `"editMode":true`) {
			t.Errorf("%s: %s", name, got)
		}
	}
	d := swapProject(t)
	if got := d.answers(d.opensOn(q+"，不要推荐模式", "source", "actor"), swapAnswer); strings.Contains(got, `"prefer"`) || strings.Contains(got, `"recast"`) {
		t.Error("not to be advised:", got)
	}
}

// A swap that did not take is tried in 复刻模式, unless that made it; a
// question of a swap is told of it.
func TestTheRetryIsMadeInRecast(t *testing.T) {
	const miss, answer = "脸没换成功", "可以先检查人物与参考图的对应关系。"
	for _, x := range []struct {
		mode, way, tip, said string
		best                 bool
	}{
		{"omni_ref", "", core.RetryRecast, "复刻模式", true},
		{core.VideoEdit, "", core.RetryRecast, "复刻模式", true},
		{core.VideoEdit, core.RecastSwap, core.RetryReference, "参考模式", false},
	} {
		d := swapProject(t)
		plan := d.answers(d.opensOn("把@视频2 里的女主换成@图片2", "source", "actor"), swapAnswer)
		prompts := planFields(t, plan)
		prompt := prompts["prompt"]
		if x.mode == core.VideoEdit {
			prompt = prompts["editPrompt"]
		}
		d.submits(x.mode, x.way, prompt, false)
		j := d.opensOn(miss)
		if system := d.system(j); !strings.Contains(system, x.tip) {
			t.Errorf("%s %s: the model is told of another way", x.mode, x.way)
		}
		if got := d.answers(j, answer); !strings.Contains(got, x.tip) || !strings.HasSuffix(got, "接下来：用"+x.said+"重试") || strings.Contains(got, core.RetryEdit) {
			t.Errorf("%s %s: %s", x.mode, x.way, got)
		}
		if got := d.answers(d.opensOn("换脸没成功，重新出方案"), swapAnswer); !strings.HasPrefix(got, "这次换成"+x.said+"再试一次，方案卡已经选好。") || isBest(got) != x.best {
			t.Errorf("%s %s: %s", x.mode, x.way, got)
		}
	}
	d := swapProject(t) // the place was changed too: 复刻模式 is no better at that
	changed := strings.Replace(swapAnswer, `"editVideo"`, `"editNotes":"背景换到海边","editVideo"`, 1)
	d.submits("omni_ref", "", planFields(t, d.answers(d.opensOn("把@视频2 里的女主换成@图片2，背景换到海边", "source", "actor"), changed))["prompt"], false)
	if got := d.answers(d.opensOn(miss), answer); !strings.Contains(got, core.RetryEdit) || strings.Contains(got, "复刻模式") {
		t.Error("more than a person was changed:", got)
	}
	d = swapProject(t)
	if got := d.answers(d.opensOn("分析一下@视频2，能不能把女主换成@图片2？", "source", "actor"), "可以换。"); !strings.HasPrefix(got, core.RecastAdvice) || strings.Contains(got, "参考模式") {
		t.Error("a question:", got)
	}
	if got := d.answers(d.opensOn("分析一下@视频2，能不能把桌上的杯子换成@图片2？", "source", "actor"), "可以换。"); !strings.HasPrefix(got, core.EditTip) || strings.Contains(got, "复刻模式") {
		t.Error("a question of a thing:", got)
	}
}

func planFields(t *testing.T, reply string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, name := range []string{"prompt", "editPrompt"} {
		_, rest, ok := strings.Cut(reply, `"`+name+`":"`)
		if !ok {
			t.Fatal(name, reply)
		}
		text, _, _ := strings.Cut(rest, `","`)
		out[name] = strings.ReplaceAll(text, `\n`, "\n")
	}
	if !slices.Contains(strings.Split(out["editPrompt"], "\n"), "编辑@视频2，主体替换。") {
		t.Fatal(out)
	}
	return out
}
