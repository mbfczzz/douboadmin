package core

import (
	"strings"
	"testing"
)

var recastCards = []RecastModel{{Name: "原片复刻", Ways: []string{RecastSwap, RecastMotion}, From: 4, To: 30, Fits: true}, {Name: "原片复刻 创意改写", Ways: []string{RecastCreative}, From: 4, To: 30, Fits: true}}

// With a 原片复刻 model able to edit the video, naming 复刻模式 asks for an
// edit that is never led to 参考模式; asking about it, or turning it down,
// does not. Without such a model the words mean what they did before.
func TestNamingRecastAsksForAnEdit(t *testing.T) {
	editors, one := []string{"原片复刻"}, []string{"视频1"}
	on := AgentMemory{}.OnRecasts(recastCards)
	for q, c := range map[string]struct {
		edit  bool
		way   string
		named bool
	}{
		"用复刻模式把视频里的女主换成@图片1":         {true, RecastSwap, true},
		"用复刻模式做这个视频":                 {true, RecastSwap, true},
		"原片复刻，把杯子换成@图片1":             {true, RecastSwap, true},
		"动作迁移，让@图片1的角色照着视频跳":         {true, RecastMotion, true},
		"创意改写这条视频，主角用@图片1":           {true, RecastCreative, true},
		"用复刻模式，不要参考模式，把女主换成@图片1":     {true, RecastSwap, true},
		"用复刻模式把女主换成@图片1，要多久？":        {false, RecastSwap, true}, // a question of a swap is answered first, as before
		"复刻模式是什么":                    {false, RecastSwap, true},
		"复刻模式和参考模式有什么区别":             {false, RecastSwap, true},
		"复刻模式多少积分":                   {false, RecastSwap, true},
		"介绍一下复刻模式":                   {false, RecastSwap, true},
		"复刻模式怎么用？":                   {false, RecastSwap, true},
		"不清楚复刻模式是什么":                 {false, RecastSwap, true}, // asked about, not turned down
		"不会用复刻模式，教我一下":               {false, RecastSwap, true},
		"可以用复刻模式吗":                   {false, RecastSwap, true},
		"用复刻模式创意改写这条视频，字幕不要，主角用@图片1": {true, RecastCreative, true},
		"这个特别适合原片复刻，把女主换成@图片1":       {true, RecastSwap, true},
		"别再用复刻模式了，把女主换成@图片1":         {true, "", false},
		"取消动作迁移，只把女主换成@图片1":          {true, "", false},
		"不用复刻模式，把女主换成@图片1":           {true, "", false}, // that model turned down: an ordinary edit
		"不用复刻模式了，编辑原片把女主换成@图片1":      {true, "", false},
		"不要复刻，把女主换成@图片1重新拍":          {false, "", false}, // 不要复刻 declines a remake, as before
		"别用原片复刻了，按参考模式重新生成":          {false, "", false},
		"把视频里的物体替换成@图片2":             {true, "", false}, // an ordinary edit
		"把女主换成@图片1":                  {true, "", false},
		"复刻这个视频":                     {false, "", false}, // a reference remake, as before
		"创意改写这段文案":                   {false, "", false},
		"写一段口播文案":                    {false, "", false},
	} {
		got := on.EditTurn(q, q, editors, one, 1)
		if AgentEditing(got) != c.edit || on.Recast(q) != c.way || on.RecastNamed(q) != c.named {
			t.Errorf("%q: edit %v, way %q, named %v (%q)", q, AgentEditing(got), on.Recast(q), on.RecastNamed(q), got)
		}
		if c.way != "" && on.PreferReference(q) {
			t.Errorf("%q is led to 参考模式", q)
		}
		// No such model: nothing of this is heard.
		off := AgentMemory{}
		if off.Recast(q) != "" || off.RecastNamed(q) {
			t.Errorf("%q without a model: %q", q, off.Recast(q))
		}
	}
	off := AgentMemory{}
	for q, edit := range map[string]bool{"用复刻模式做这个视频": false, "动作迁移，让@图片1的角色照着视频跳": false, "用复刻模式": false, "复刻模式是什么": false,
		"不用复刻模式，把女主换成@图片1":   false,  // 不用复刻 declines a remake, as before
		"用复刻模式把视频里的女主换成@图片1": true} { // a swap is an edit by itself, and a whole person is still led to 参考模式
		if got := off.EditTurn(q, q, editors, one, 1); AgentEditing(got) != edit {
			t.Errorf("without a model %q: %q", q, got)
		}
	}
	if !off.PreferReference("用复刻模式把视频里的女主换成@图片1") {
		t.Error("without a model a whole person replaced is led to 参考模式, as before")
	}
	// 不要参考模式 asks for the other way: it is no reason against editing.
	if q := "不要参考模式，把女主换成@图片1"; !AgentEditing(off.EditTurn(q, q, editors, one, 1)) || off.PreferReference(q) {
		t.Error("不要参考模式 is edited")
	}
	if q := "参考模式，把女主换成@图片1"; AgentEditing(off.EditTurn(q, q, editors, one, 1)) {
		t.Error("参考模式 asked for is not edited")
	}
}

// The plan of such a turn says the way, and only the server says it; it goes
// with a picture; what follows the plan keeps the way until it is turned down.
func TestARecastPlanSaysItsWay(t *testing.T) {
	have := map[string]bool{"视频1": true, "图片1": true}
	on := AgentMemory{}.OnRecasts(recastCards)
	plan := func(prompt, more string) string {
		return "好的。\n```plan\n" + `{"kind":"video","title":"换人","prompt":"` + prompt + `","editVideo":"@视频1"` + more + "}\n```"
	}
	swap := `,"faceReplacement":{"videoMode":"motion","faces":[{"role":"女主","image":"@图片1"}]},"shots":[{"time":"0-5秒","scene":"女主走进咖啡店"}]`
	made := func(m AgentMemory, ask, reply string) string {
		return m.PrepareVideoPlan(reply, m.EditTurn(ask, ask, []string{"原片复刻"}, []string{"视频1"}, 1), have)
	}
	out := made(on, "用复刻模式把视频里的女主换成@图片1", plan("女主走进咖啡店，转身微笑", swap+`,"recast":"creative_recast"`))
	if !strings.Contains(out, `"editMode":true`) || !strings.Contains(out, `"recast":"object_swap"`) || strings.Contains(out, "creative_recast") {
		t.Fatal(out)
	}
	if out := made(on, "动作迁移，让@图片1的角色照着视频跳", plan("编辑@视频1。让@图片1中的角色做出原片的舞蹈动作", "")); !strings.Contains(out, `"recast":"motion_transfer"`) {
		t.Fatal(out)
	}
	// Not asked for, a model's own word is taken out; so is one without such a model.
	for _, m := range []AgentMemory{on, {}} {
		ask := "把视频里的女主换成@图片1"
		if len(m.recasts) > 0 {
			ask = "不用复刻模式了，编辑原片把女主换成@图片1"
		}
		if out := made(m, ask, plan("女主走进咖啡店", swap+`,"recast":"object_swap"`)); strings.Contains(out, `"recast"`) || !strings.Contains(out, `"editVideo"`) {
			t.Fatal(ask, out)
		}
	}
	// No picture goes with it: asked for one, in words.
	if out := made(on, "用复刻模式把视频里的杯子换成红色的", plan("编辑@视频1。把杯子换成红色", "")); out != recastNoPicture {
		t.Fatal(out)
	}
	// A way no model here takes: said so, with the ways there are, and no card.
	lite := AgentMemory{}.OnRecasts(recastCards[:1])
	if out := made(lite, "创意改写这条视频，主角用@图片1", plan("编辑@视频1。以@图片1的人物为主角重新创作", "")); strings.Contains(out, "```plan") ||
		!strings.Contains(out, "「创意改写」暂时没有可用的模型，现在能用的是物体替换、动作迁移") {
		t.Fatal(out)
	}
	// The project's video is not one such a model takes: said so, with how long it may be.
	long := AgentMemory{}.OnRecasts([]RecastModel{{Name: "原片复刻", Ways: []string{RecastSwap}, From: 4, To: 30}, {Name: "原片复刻 Lite", Ways: []string{RecastSwap}, From: 4, To: 15}})
	if out := made(long, "用复刻模式把视频里的女主换成@图片1", plan("女主走进咖啡店", swap)); strings.Contains(out, "```plan") ||
		!strings.Contains(out, "这段视频用不了复刻模式的「物体替换」：原片要 4–30 秒。可以先把它剪短") {
		t.Fatal(out)
	}
	// What follows the plan keeps its way; turned down or led elsewhere, it is dropped.
	after := func(w MemoryWork) AgentMemory { return AgentMemory{Draft: w}.OnRecasts(recastCards) }
	last := MemoryWork{JobID: "j1", Kind: "video", Edit: "视频1", EditMode: true, Recast: RecastMotion}
	if out := made(after(last), "再把背景换成@图片1", plan("编辑@视频1。把背景换成@图片1", "")); !strings.Contains(out, `"recast":"motion_transfer"`) {
		t.Fatal(out)
	}
	for _, ask := range []string{"不用复刻模式了，再把背景换成@图片1", "改成参考模式", "写一段口播文案"} {
		if way := after(last).Recast(ask); way != "" {
			t.Errorf("%q keeps %q", ask, way)
		}
	}
	if way := (AgentMemory{Draft: last}).Recast("再把背景换成@图片1"); way != "" {
		t.Error("the model is gone: an ordinary edit", way)
	}
	// Remembered from the plan (one of 编辑模式) and from the job that was sent.
	job := func(fields string) Job {
		return Job{ID: "j1", Result: "```plan\n" + `{"kind":"video","prompt":"编辑@视频1，把女主换成@图片1"` + fields + "}\n```"}
	}
	if w := planWork(job(`,"editVideo":"@视频1","editMode":true,"recast":"object_swap"`)); w.Recast != RecastSwap {
		t.Fatal(w)
	}
	if planWork(job(`,"editVideo":"@视频1","recast":"object_swap"`)).Recast != "" || planWork(job(`,"editVideo":"@视频1","editMode":true,"recast":"anything"`)).Recast != "" {
		t.Fatal("only a plan of 编辑模式, in a way there is")
	}
	sent := Job{ID: "g1", Input: JobInput{Kind: "video", Mode: VideoEdit, Prompt: "编辑@视频1，把女主换成@图片1", Assets: []string{"v", "p"}, RecastMode: RecastSwap}}
	if w, _ := confirmedWork(sent, map[string]string{"v": "视频1", "p": "图片1"}); w.Recast != RecastSwap {
		t.Fatal(w)
	}
}
