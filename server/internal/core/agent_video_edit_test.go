package core

import (
	"strings"
	"testing"
)

func TestAgentRemakeUsesAReferencePrompt(t *testing.T) {
	have := map[string]bool{"视频1": true, "视频2": true, "图片1": true}
	plan := "```plan\n" + `{"kind":"video","prompt":"用@图片1替换餐桌上的杯子，保留原片的人物和台词。"}` + "\n```"
	for _, tc := range []struct {
		question string
		attached []string
		want     string
	}{
		{"复刻@视频2，把桌上的杯子换掉", []string{"视频1"}, "视频2"},
		{"照这个拍一条同款，把杯子换掉", []string{"视频1"}, "视频1"},
	} {
		got := PrepareAgentVideoPlan(plan, tc.question, have, tc.attached...)
		if !strings.Contains(got, `"prompt":"参考@`+tc.want+`，`) || strings.Contains(got, `"editVideo"`) ||
			!strings.Contains(got, "用@图片1替换餐桌上的杯子，保留原片的人物和台词") {
			t.Fatal(got)
		}
	}
	for _, tc := range []struct{ question, prompt string }{
		{"用参考视频复刻，把杯子换掉", plan},
		{"复刻@视频3，把杯子换掉", plan},
		{"复刻@视频2，把杯子换掉", strings.Replace(plan, "餐桌上的杯子", "@视频1里的杯子", 1)},
	} {
		got := PrepareAgentVideoPlan(tc.prompt, tc.question, have)
		if strings.Contains(got, "```plan") || !strings.Contains(got, "要参考的是哪一段视频") {
			t.Fatal(got)
		}
	}
	if got := PrepareAgentVideoPlan(plan, "复刻原片，只用文字分镜", have); got != plan {
		t.Fatal(got)
	}
}

func TestRemakeDecliningEditKeepsReferenceMode(t *testing.T) {
	for _, q := range []string{"参考@视频1复刻，不要编辑原片", "不用编辑原视频，照这个拍同款", "只做同款，不要二创"} {
		if !AgentReferenceRemake(q) {
			t.Errorf("expected reference for %q", q)
		}
	}
}

func TestAgentEditSourceSurvivesRevision(t *testing.T) {
	reply := "```plan\n" + `{"kind":"video","editVideo":"@视频2","prompt":"编辑@视频2。杯子改成白色的。"}` + "\n```"
	have := map[string]bool{"视频1": true, "视频2": true}
	got := PrepareAgentVideoPlan(reply, "把杯子改成白色的", have)
	if strings.Count(got, "编辑@视频2") != 1 || !strings.Contains(got, "杯子改成白色的") {
		t.Fatal(got)
	}
	remade := PrepareAgentVideoPlan(reply, "复刻@视频2", have)
	if strings.Contains(remade, "编辑@") || strings.Contains(remade, "editVideo") || !strings.Contains(remade, "参考@视频2。杯子改成白色的") {
		t.Fatal(remade)
	}
	if got := PrepareAgentVideoPlan(reply, "只用分镜，不带原片", have); strings.Contains(got, "```plan") || !strings.Contains(got, "只用文字分镜") {
		t.Fatal(got)
	}
}

// With a video in the project, replacing something in it with the user's own
// material is an edit too, no remake word needed; a length, ratio or style
// change names no material, and only a storyboard or no video is not one.
func TestAgentReplacementEditsTheVideo(t *testing.T) {
	for question, want := range map[string]bool{
		"把视频里的杯子换成图片2":         true,
		"背景音乐换成@音频1":           true,
		"把女主换成我":               true,
		"把里面的人换成我上传的照片":        true,
		"把商品替换为这张图里的口红":        true,
		"改成 30 秒":              false,
		"换成竖屏，1080p":           false,
		"风格换成赛博朋克":             false,
		"不要替换杯子，只改成白色":         false,
		"把杯子换成图片2，只用文字分镜，不带原片": false,
		"把图片1里的背景换成海边":         false,
		"把这张图换成竖版":             false,
		"换掉这张图的滤镜":             false,
		"把杯子换成图2":              true,
		"脸没换，把女主换成图片2":         false,
		"脸没换，还是用原片复刻，把女主换成图片2": true,
	} {
		if got := AgentRemakeEdit(question, true); got != want {
			t.Fatal(question, got)
		}
	}
	if AgentRemakeEdit("把视频里的杯子换成图片2", false) {
		t.Fatal("no video in the project: nothing to edit")
	}
	// The plan written as a fresh video still goes out as an edit of the one video.
	have := map[string]bool{"视频1": true, "图片2": true}
	plan := "```plan\n" + `{"kind":"video","prompt":"桌上的杯子用@图片2，人物动作不变。"}` + "\n```"
	got := PrepareAgentVideoPlan(plan, "把视频里的杯子换成图片2", have)
	if !strings.Contains(got, `"prompt":"编辑@视频1。保留原片中未指定修改的动作、机位、构图和节奏`) || !strings.Contains(got, `"editVideo":"@视频1"`) {
		t.Fatal(got)
	}
}

// After "脸没换", the storyboard the rules ask for goes through (the
// original is not forced back in by the replacement wording).
func TestAgentFaceMissKeepsTheStoryboard(t *testing.T) {
	have := map[string]bool{"视频1": true, "图片2": true}
	plan := "```plan\n" + `{"kind":"video","prompt":"0-3秒：女主在客厅转身。","faceReplacement":{"videoMode":"storyboard","faces":[{"role":"女主","image":"@图片2"}]}}` + "\n```"
	got := PrepareAgentVideoPlan(plan, "脸没换，把女主换成图片2", have)
	if !strings.Contains(got, "```plan") || !strings.Contains(got, "【主体】将女主主体替换为@图片2中的人物。") || !strings.Contains(got, storyFaceRule) || strings.Contains(got, "编辑@视频1") {
		t.Fatal(got)
	}
}

func TestAgentSkillQuestionSeparatesRemakeAndEdit(t *testing.T) {
	for _, question := range []string{"台词改成我的产品", "把杯子换成@图片1", "保留原片动作，把女主换成我"} {
		if !AgentReferenceRemake(AgentSkillQuestion([]string{"remake"}, question)) ||
			AgentReferenceRemake(AgentSkillQuestion([]string{"remix"}, question)) {
			t.Fatal(question)
		}
	}
	if AgentReferenceRemake(AgentSkillQuestion([]string{"remake"}, "编辑@视频1，把商品换成我的")) {
		t.Fatal("explicit edit")
	}
	if !AgentRemakeEdit(AgentSkillQuestion([]string{"remake"}, "台词改成我的产品"), true) || AgentRemakeEdit(AgentSkillQuestion([]string{"optimize"}, "台词改成我的产品"), true) {
		t.Fatal("remake skill")
	}
	if AgentRemakeEdit(AgentSkillQuestion([]string{"remake"}, "只用文字分镜"), true) || AgentSkillQuestion([]string{"remix"}, "脸没换") != "脸没换" {
		t.Fatal("storyboard and face-miss stay as they are")
	}
	both := []string{"remake", "teardown"}
	if AgentSkillQuestion(both, "反推这条视频的提示词") != "反推这条视频的提示词" || !AgentRemakeEdit(AgentSkillQuestion(both, "台词改成我的产品"), true) {
		t.Fatal("with 拆解反推, taking the video apart is not an edit")
	}
}
