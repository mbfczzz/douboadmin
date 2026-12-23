package core

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPrepareAgentVideoPlanBindsFaces(t *testing.T) {
	have := map[string]bool{"图片1": true, "图片2": true, "视频1": true, "音频1": true}
	makeReply := func(mode, picture, prompt, scene, shotAsset string) string {
		body, _ := json.Marshal(map[string]any{
			"kind": "video", "prompt": prompt,
			"faceReplacement": faceReplacement{VideoMode: mode, Faces: []faceReference{{Role: "女主", Image: picture}}},
			"shots":           []map[string]string{{"scene": scene, "asset": shotAsset}},
		})
		return "给你一版方案。\n```plan\n" + string(body) + "\n```"
	}
	valid := makeReply("storyboard", "@图片2", "@图片1的猫陪着女主。背景音乐用@音频1。", "女主在餐桌旁笑", "图片1")
	got := PrepareAgentVideoPlan(valid, "只换了衣服，脸没换", have)
	if !strings.Contains(got, "【主体】将女主主体替换为@图片2中的人物。"+FaceReplacementPriority+storyFaceRule) || !strings.Contains(got, "@图片1的猫") || !strings.Contains(got, "@音频1") {
		t.Fatal(got)
	}
	for _, tc := range []struct{ mode, picture, prompt, scene, shotAsset, question, want string }{
		{"storyboard", "图片2", "录像参考@视频1", "女主大笑", "", "脸没换", "仍把原片列为生成素材"},
		{"storyboard", "图片2", "女主在餐桌旁", "镜头按视频1", "", "脸没换", "仍把原片列为生成素材"},
		{"storyboard", "图片2", "女主在餐桌旁", "抬头笑", "视频1", "脸没换", "仍把原片列为生成素材"},
		{"storyboard", "图片3", "女主在餐桌旁", "抬头笑", "", "脸没换", "缺少明确的人脸参考"},
		{"motion", "图片2", "动作参考@视频1", "抬头笑", "", "脸没换", "仍带着原片"},
		{"motion", "图片2", "女主在餐桌旁", "抬头笑", "视频2", "保留动作参考", "请指定"},
		{"storyboard", "图片2", "女主在餐桌旁", "抬头笑", "", "参考原片复刻，把女主换成图片2", "请让我按你指定的原视频重写"},
	} {
		got := PrepareAgentVideoPlan(makeReply(tc.mode, tc.picture, tc.prompt, tc.scene, tc.shotAsset), tc.question, have)
		if strings.Contains(got, "```plan") || !strings.Contains(got, tc.want) {
			t.Fatalf("want a clarification containing %q, got %q", tc.want, got)
		}
	}
	motion := PrepareAgentVideoPlan(makeReply("motion", "图片2", "用@图片2替换女主的脸，保留原片发型和衣服", "女主转头", ""), "脸没换，还是用原片复刻，把女主换成图片2", have)
	if !strings.Contains(motion, "可能仍带有原人物") || !strings.Contains(motion, `"prompt":"参考@视频1的场景、镜头顺序`) ||
		!strings.Contains(motion, "女主主体替换为@图片2") || strings.Contains(motion, "保留原片发型和衣服") || !strings.Contains(motion, "不能穿原片服装") {
		t.Fatal(motion)
	}
}

func TestPrepareAgentVideoPlanPreservesOrdinaryPlansAndAnswers(t *testing.T) {
	ordinary := "```\n{\"kind\":\"video\",\"prompt\":\"按@视频1的运镜生成\"}\n```"
	question := "为什么只换了衣服，脸没变？"
	answer := "原片提供的人脸特征可能影响成片。"
	if got := PrepareAgentVideoPlan(ordinary, "只换衣服", nil); got != ordinary {
		t.Fatal(got)
	}
	if got := PrepareAgentVideoPlan(answer, question, nil); got != answer {
		t.Fatal(got)
	}
	if got := PrepareAgentVideoPlan(ordinary, question, nil); strings.Contains(got, "```") || !strings.Contains(got, "还没明确绑定") {
		t.Fatal(got)
	}
	if got := PrepareAgentVideoPlan(ordinary, "帮我换脸", nil); strings.Contains(got, "```") || !strings.Contains(got, "还没明确绑定") {
		t.Fatal(got)
	}
	if got := PrepareAgentVideoPlan(ordinary, "复刻这个视频，把里面的人换成我", map[string]bool{"视频1": true}); strings.Contains(got, "```") || !strings.Contains(got, "还没明确绑定") {
		t.Fatal(got)
	}
	image := "```json\n{\"kind\":\"image\",\"prompt\":\"重做海报\"}\n```"
	if got := PrepareAgentVideoPlan(image, question, nil); got != image {
		t.Fatal(got)
	}
}
