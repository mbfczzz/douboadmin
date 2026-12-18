package core

import "testing"

func TestFaceRetryAdvice(t *testing.T) {
	var m AgentMemory
	editors, videos := []string{"editor"}, []string{"视频1"}
	for _, q := range []string{"脸没换成功", "人脸没有替换成功", "换脸没成功", "参考模式生成的女主脸没有被替换", "怎么人脸替换又失败了？", "只换了衣服，五官没变", "后几秒又变回原来的脸", "脸还是原视频里的"} {
		if !m.FaceRetryAdvice(q, editors, videos, 1) || !AgentTextOnly(m.EditTurn(q, q, editors, videos, 1)) {
			t.Error(q)
		}
	}
	for _, q := range []string{"如果换脸失败怎么办", "编辑模式也换脸失败了", "脸没换，不要编辑", "脸没换，只用参考模式", "换脸成功了", "衣服没换", "换脸没成功，只要原因", "@视频2 换脸没成功", "台词：“换脸失败了”", "后面又变回去了"} {
		if m.FaceRetryAdvice(q, editors, videos, 1) {
			t.Error(q)
		}
	}
	if m.FaceRetryAdvice("脸没换", nil, videos, 1) || m.FaceRetryAdvice("脸没换", editors, videos, 2) {
		t.Error("unavailable or ambiguous")
	}
	m.Confirmed = MemoryWork{Kind: "video", Prompt: "参考@视频2。禁止串脸。"}
	if !m.FaceRetryAdvice("后面又变回去了", editors, []string{"视频2"}, 2) || m.FaceRetryAdvice("没换成功", editors, videos, 2) {
		t.Error("wrong original")
	}
}

func TestRetryUsesSubmittedModeNotDraft(t *testing.T) {
	var m AgentMemory
	tip := func(q string) string { return m.FaceRetryTip(q, []string{"editor"}, []string{"视频1"}, 1) }
	m.Draft = MemoryWork{Kind: "video", JobID: "p", EditMode: true, Edit: "视频1"}
	if tip("脸没换") != RetryEdit {
		t.Fatal("draft is not a submission")
	}
	for _, mode := range []string{VideoEdit, "omni_ref"} {
		m.Observe(Job{ID: "j", Input: JobInput{Kind: "video", Mode: mode, Prompt: "参考@视频1。禁止串脸。", Assets: []string{"v"}}}, map[string]string{"v": "视频1"})
		if (tip("脸没换") == RetryReference) != (mode == VideoEdit) {
			t.Fatal(mode, tip("脸没换"))
		}
	}
	if tip("编辑模式也换脸失败了") != RetryReference || tip("换脸失败了，只要原因") != "" || tip("参考模式脸没换，改用编辑模式") != "" {
		t.Fatal("explicit feedback")
	}
}

func TestAdviceOriginalUsesContextOnlyWhenNeeded(t *testing.T) {
	m := AgentMemory{Confirmed: MemoryWork{JobID: "old", Kind: "video", Prompt: "编辑@视频2。禁止串脸。", SubmittedMode: VideoEdit}}
	if m.AdviceOriginal("刚才那条脸没换", "", 2) != "视频2" || m.AdviceOriginal("换成视频1", "", 2) != "视频1" {
		t.Fatal("wrong original")
	}
	reply := "```plan\n" + `{"prompt":"参考@视频1","editVideo":"@视频1"}` + "\n```"
	if m.AdviceOriginal("给个方案", reply, 2) != "视频1" || m.AdviceOriginal("用@视频2", reply, 2) != "" {
		t.Fatal("conflicting source")
	}
}
