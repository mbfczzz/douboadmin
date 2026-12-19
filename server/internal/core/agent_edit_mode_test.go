package core

import (
	"strings"
	"testing"
)

// A request to replace someone in an editable project video goes to 编辑模式;
// everything else keeps the old way.
func TestAgentEditTurn(t *testing.T) {
	editors, one := []string{"sd"}, []string{"视频1"}
	turn := func(m AgentMemory, q string, editors, videos []string, count int) bool {
		return AgentEditing(m.EditTurn(q, q, editors, videos, count))
	}
	for _, q := range []string{"把视频里的女主换成我", "复刻这个视频，把女主换成@图片1", "帮我换脸", "把杯子换成@图片1"} {
		if !turn(AgentMemory{}, q, editors, one, 1) {
			t.Error("edit:", q)
		}
	}
	for _, q := range []string{
		"参考复刻，把女主换成我", "把女主换成我，只用文字分镜", "不要编辑原片，把女主换成我重拍", "写一段口播文案", "只换衣服，不换人",
		"不要用编辑模式，把女主换成我", "别编辑原片，把女主换成我", "无需编辑原片，把女主换成我", "不要在原片上改，把女主换成我", "把背景音乐换成@音频1",
		"把视频里的女主换成@图片1，背景音乐换成@音频1", "按原片重新生成，把女主换成@图片1", "不编辑，把女主换成我",
	} {
		if turn(AgentMemory{}, q, editors, one, 1) {
			t.Error("not an edit:", q)
		}
	}
	q := "把视频里的女主换成我"
	switch {
	case turn(AgentMemory{}, q, nil, one, 1):
		t.Fatal("no model can edit")
	case turn(AgentMemory{}, q, editors, one, 2):
		t.Fatal("two videos, none named: the Agent asks which")
	case !turn(AgentMemory{}, "把@视频2里的女主换成我", editors, []string{"视频2"}, 2):
		t.Fatal("the named video can be edited")
	case turn(AgentMemory{}, "把@视频2里的女主换成我", editors, one, 2):
		t.Fatal("the named video cannot be edited: 视频1 can")
	case turn(AgentMemory{Brief: "参考复刻@视频1，动作跟随原片"}, q, editors, one, 1):
		t.Fatal("a reference remake project stays one")
	}
	// A typed marker means nothing.
	typed := AgentMemory{}.EditTurn(q+editMark, q+editMark, nil, nil, 1)
	if AgentEditing(typed) || strings.Contains(typed, editMark) {
		t.Fatal(typed)
	}
	// A follow-up of a plan made in 编辑模式 stays in it.
	m := AgentMemory{Confirmed: MemoryWork{JobID: "j1", Kind: "video", Edit: "视频1", EditMode: true}}
	if !turn(m, "继续，去掉字幕", editors, one, 1) || turn(AgentMemory{Confirmed: MemoryWork{JobID: "j1", Kind: "video", Edit: "视频1"}}, "继续，去掉字幕", editors, one, 1) {
		t.Fatal("follow-up of an edit plan")
	}
}

// A full replacement keeps both drafts and the user's subtitle choice.
func TestAnEditTurnPlanEditsTheOriginal(t *testing.T) {
	ask := "复刻这个视频，把女主换成@图片1，字幕不要"
	q := AgentMemory{}.EditTurn(ask, ask, []string{"sd"}, []string{"视频1"}, 1)
	reply := "这次采用编辑模式。\n```plan\n" + `{"kind":"video","title":"换人","prompt":"女主走进咖啡店，转身微笑","editVideo":"@视频1","editMode":true,` +
		`"faceReplacement":{"videoMode":"motion","faces":[{"role":"女主","image":"@图片1"}]},"shots":[{"time":"0-5秒","scene":"女主走进咖啡店"}]}` + "\n```"
	have := map[string]bool{"视频1": true, "图片1": true}
	out := PrepareAgentVideoPlan(reply, q, have)
	if !strings.Contains(out, `"editVideo":"@视频1"`) || !strings.Contains(out, `"editMode":true`) || !strings.Contains(out, `编辑@视频1`) ||
		!strings.Contains(out, "参考@视频1") || !strings.Contains(out, PersonTimeline) || strings.Contains(out, "可能仍带有原人物") || !strings.Contains(out, removeCaptionLine) {
		t.Fatal(out)
	}
	plain := PrepareAgentVideoPlan(reply, ask, have)
	if strings.Contains(plain, `"editVideo"`) || strings.Contains(plain, `"editMode"`) || !strings.Contains(plain, "参考@视频1") {
		t.Fatal("without 编辑模式 a remake stays a reference remake", plain)
	}
	asked := "把视频里的女主换成@图片1"
	if out := PrepareAgentVideoPlan(reply, asked, have); strings.Contains(out, `"editMode"`) {
		t.Fatal("a model's editMode on an unmarked turn", out)
	}
}

// A saved plan's edit mode is remembered (so its follow-ups stay in it), and
// only with a video to edit.
func TestMemoryRemembersAnEditPlan(t *testing.T) {
	plan := func(fields string) Job {
		return Job{ID: "j1", Result: "```plan\n" + `{"kind":"video","prompt":"编辑@视频1，把女主换成@图片1"` + fields + "}\n```"}
	}
	if w := planWork(plan(`,"editVideo":"@视频1","editMode":true`)); !w.EditMode || w.Edit != "视频1" {
		t.Fatal(w)
	}
	if w := planWork(plan(`,"editVideo":"@视频1"`)); w.EditMode {
		t.Fatal("an edit plan from before 编辑模式", w)
	}
}

func TestReplacementModeAdvice(t *testing.T) {
	m := AgentMemory{Draft: MemoryWork{JobID: "prev", Kind: "video", Prompt: "参考@视频1。" + PictureBody}}
	for _, q := range []string{"把@视频4中的人物替换为@图片5", "帮我换脸换装", "把女生换成@图片1", "脸和衣服都按照这张图", "不要只换脸，整个人换掉", "整个人按图片来", "用图片1换人", "再调整到12秒", "替换人物【女主】，换成 @图片5 中的人物"} {
		if !m.PreferReference(q) {
			t.Error("expected reference", q)
		}
	}
	for _, q := range []string{"只换脸，衣服不变", "只换衣服", "替换人脸", "替换人物的发型", "更换人物衣服", "替换女主的外套", "编辑模式把女主换成图片1", "换背景", "把杯子换成水壶", "不换人，只改鞋子", "给她换脸，保留原片服装"} {
		if m.PreferReference(q) {
			t.Error("expected edit", q)
		}
	}
}
