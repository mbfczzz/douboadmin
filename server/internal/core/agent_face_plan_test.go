package core

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPrepareFacePlan(t *testing.T) {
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
	got := PrepareFacePlan(valid, "只换了衣服，脸没换", have)
	if !strings.Contains(got, "【人脸参考】女主在每次出镜时的脸型、五官和面部轮廓均以@图片2为准") || !strings.Contains(got, "@图片1的猫") || !strings.Contains(got, "@音频1") {
		t.Fatal(got)
	}
	for _, tc := range []struct{ mode, picture, prompt, scene, shotAsset, question, want string }{
		{"storyboard", "图片2", "录像参考@视频1", "女主大笑", "", "脸没换", "仍把原片列为生成素材"},
		{"storyboard", "图片2", "女主在餐桌旁", "镜头按视频1", "", "脸没换", "仍把原片列为生成素材"},
		{"storyboard", "图片2", "女主在餐桌旁", "抬头笑", "视频1", "脸没换", "仍把原片列为生成素材"},
		{"storyboard", "图片3", "女主在餐桌旁", "抬头笑", "", "脸没换", "缺少明确的人脸参考"},
		{"motion", "图片2", "动作参考@视频1", "抬头笑", "", "脸没换", "仍带着原片"},
		{"motion", "图片2", "女主在餐桌旁", "抬头笑", "", "保留动作参考", "需要指定"},
	} {
		got := PrepareFacePlan(makeReply(tc.mode, tc.picture, tc.prompt, tc.scene, tc.shotAsset), tc.question, have)
		if strings.Contains(got, "```plan") || !strings.Contains(got, tc.want) {
			t.Fatalf("want a clarification containing %q, got %q", tc.want, got)
		}
	}
	motion := PrepareFacePlan(makeReply("motion", "图片2", "显式参考@视频1的动作", "女主转头", ""), "一定保留原片作动作素材", have)
	if !strings.Contains(motion, "可能仍带有原人物") || !strings.Contains(motion, "以@图片2为准") || !strings.Contains(motion, "显式参考@视频1的动作") {
		t.Fatal(motion)
	}
}

func TestPrepareFacePlanPreservesOrdinaryPlansAndAnswers(t *testing.T) {
	ordinary := "```\n{\"kind\":\"video\",\"prompt\":\"按@视频1的运镜生成\"}\n```"
	question := "为什么只换了衣服，脸没变？"
	answer := "原片提供的人脸特征可能影响成片。"
	if got := PrepareFacePlan(ordinary, "只换衣服", nil); got != ordinary {
		t.Fatal(got)
	}
	if got := PrepareFacePlan(answer, question, nil); got != answer {
		t.Fatal(got)
	}
	if got := PrepareFacePlan(ordinary, question, nil); strings.Contains(got, "```") || !strings.Contains(got, "还没明确绑定") {
		t.Fatal(got)
	}
	if got := PrepareFacePlan(ordinary, "帮我换脸", nil); strings.Contains(got, "```") || !strings.Contains(got, "还没明确绑定") {
		t.Fatal(got)
	}
	if got := PrepareFacePlan(ordinary, "复刻这个视频，把里面的人换成我", map[string]bool{"视频1": true}); strings.Contains(got, "```") || !strings.Contains(got, "还没明确绑定") {
		t.Fatal(got)
	}
	image := "```json\n{\"kind\":\"image\",\"prompt\":\"重做海报\"}\n```"
	if got := PrepareFacePlan(image, question, nil); got != image {
		t.Fatal(got)
	}
}
