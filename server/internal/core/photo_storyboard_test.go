package core

import (
	"strings"
	"testing"
)

const photoOnlyStory = "参考@图片1的店员，竖屏实拍。\n0-3秒 她开门，口播：“今天开业。”\n3-8秒 她招手说：“欢迎来玩。”\n负面提示词：水印，字幕，文字"

func TestNewPictureScriptDoesNotInheritAnUnrelatedVideo(t *testing.T) {
	names := map[string]string{"clip": "视频1", "photo": "图片1"}
	previous := AgentMemory{Confirmed: MemoryWork{JobID: "prior", Kind: "video", Prompt: "参考@视频1，女主换成@图片1。"},
		Subtitle: 1, Files: map[string]string{"视频1": "clip", "图片1": "photo"}}
	for _, q := range []string{photoOnlyStory, strings.Replace(photoOnlyStory, "负面提示词：水印，字幕，文字", "Negative prompt: watermark, subtitles", 1)} {
		for _, files := range [][]string{nil, {"photo"}} {
			in := JobInput{Kind: "chat", Prompt: q, Assets: files}
			if next := previous.ForTurn(in, names); next.Active().JobID != "" || next.Files["视频1"] != "" {
				t.Errorf("old clip was carried into a new script: %+v", next.Active())
			}
		}
	}
	for _, in := range []JobInput{
		{Prompt: photoOnlyStory, Assets: []string{"clip"}},
		{Prompt: photoOnlyStory, About: "clip"},
		{Prompt: photoOnlyStory, Revises: "prev"},
		{Prompt: "参考@视频1的动作。\n" + photoOnlyStory},
		{Prompt: "复刻原片。\n" + photoOnlyStory},
		{Prompt: "保留原声。\n" + photoOnlyStory},
		{Prompt: "其余不变。\n" + photoOnlyStory},
		{Prompt: "修改上一版。\n" + photoOnlyStory},
		{Prompt: "参考@图片1，3-8秒的口播去掉，字幕不要"},
		{Prompt: "字幕别挡住人，口播保留。"},
		{Prompt: strings.Replace(photoOnlyStory, "水印，字幕，文字", "水印，字幕乱码", 1)},
	} {
		if photoStoryboard(in, names) {
			t.Errorf("treated as an independent storyboard: %s", in.Prompt)
		}
	}
}

func TestExplicitMotionReferenceSurvivesNegativeList(t *testing.T) {
	const old = "参考@视频1的场景、镜头顺序、运镜、构图与节奏复刻成片。"
	in := JobInput{Prompt: "运镜参考@视频1。\n" + photoOnlyStory}
	card := filmReply(map[string]any{"kind": "video", "duration": 8, "prompt": "店员参考@图片1。\n" + old})
	if got := IndependentStoryboard(card, in, nil); got != card {
		t.Fatal(got)
	}
}

func TestNewScriptDropsOnlyStalePreviewVideo(t *testing.T) {
	in := JobInput{Prompt: photoOnlyStory}
	card := filmReply(map[string]any{"kind": "video", "prompt": "店员参考@图片1。镜头1：开门。镜头2：挥手。", "duration": 8,
		"editVideo": "@视频1", "editMode": true, "editPrompt": "编辑@视频1。", "prefer": "edit",
		"shots": []map[string]string{{"asset": "@视频1", "scene": "开门"}, {"asset": "@图片1", "scene": "挥手", "line": "欢迎来玩。"}}})
	got := IndependentStoryboard(card, in, nil)
	if containsAny(got, "@视频", "editVideo", "editMode", "editPrompt", "prefer") ||
		!strings.Contains(got, `"asset":"@图片1"`) || !strings.Contains(got, "欢迎来玩") {
		t.Fatal(got)
	}
	if IndependentStoryboard(got, in, nil) != got {
		t.Fatal("the next pass rewrote the storyboard")
	}
}
