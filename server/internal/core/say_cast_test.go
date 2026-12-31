package core

import (
	"strings"
	"testing"
)

// Who takes whose photo stands beside the card of a swap of several, once.
func TestASwapOfSeveralSaysWhoIsWho(t *testing.T) {
	m := AgentMemory{}
	plan := func(faces ...any) string {
		return "```plan\n" + string(Data(map[string]any{"prompt": "参考@视频1。", "faceReplacement": map[string]any{"videoMode": "motion", "faces": faces}})) + "\n```"
	}
	him, her := map[string]any{"role": "蓝衣男士", "image": "@图片2"}, map[string]any{"role": "白衣女生", "image": "@图片1"}
	got := m.SayCast("这次用两张照片复刻。\n\n" + plan(him, her) + "\n\n接下来：再短一点")
	if !strings.Contains(got, "\n\n人物对应：蓝衣男士换成图片2，白衣女生换成图片1。不对就告诉我谁换哪张。\n\n```plan") || m.SayCast(got) != got || !strings.HasSuffix(got, "接下来：再短一点") {
		t.Error(got)
	}
	for _, reply := range []string{"好。\n" + plan(her), "好。\n```plan\n{\"prompt\":\"镜头1：海边。\"}\n```", "只是一句话"} {
		if got := m.SayCast(reply); got != reply {
			t.Errorf("%q became %q", reply, got)
		}
	}
	// not once more beside a version with the same people, nor where a role is a picture's number
	m.Draft = MemoryWork{JobID: "d", Kind: "video", Prompt: "参考@视频1。\n" + subjectPriority + "将@视频1中的蓝衣男士主体替换为@图片2中的人物；将白衣女生主体替换为@图片1中的人物。" + FaceReplacementPriority}
	if len(m.lastCast()) != 2 {
		t.Fatal(m.lastCast())
	}
	if got := m.SayCast("好。\n\n" + plan(him, her)); strings.Contains(got, castTold) {
		t.Error(got)
	}
	if got := m.SayCast("好。\n\n" + plan(him, map[string]any{"role": "白衣女生", "image": "@图片3"})); !strings.Contains(got, "白衣女生换成图片3") {
		t.Error(got)
	}
	if got := (AgentMemory{}).SayCast("好。\n\n" + plan(map[string]any{"role": "图1女子", "image": "@图片1"}, map[string]any{"role": "图2男子", "image": "@图片2"})); strings.Contains(got, castTold) {
		t.Error(got)
	}
}
