package provider

import (
	"doubo/server/internal/core"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestWholePersonRelayPayloads(t *testing.T) {
	q := "将@视频1中的女生替换为@图片2，男生替换为@图片1"
	question := (core.AgentMemory{}).EditTurn(q, q, []string{"editor"}, []string{"视频1"}, 1)
	reply := "```plan\n" + `{"kind":"video","prompt":"编辑@视频1。两人走进咖啡馆。","faceReplacement":{"videoMode":"motion","faces":[{"role":"女生","image":"@图片2","look":"杏眼，棕色长发"},{"role":"男生","image":"@图片1","look":"方脸，浓眉"}]}}` + "\n```"
	got := core.PrepareAgentVideoPlan(reply, question, map[string]bool{"视频1": true, "图片1": true, "图片2": true})
	var pair struct{ Prompt, EditPrompt string }
	block := planBlock.FindStringSubmatch(got)
	if len(block) < 3 || json.Unmarshal([]byte(block[2]), &pair) != nil {
		t.Fatal(got)
	}
	assets := []core.Reference{{URL: "source", Type: "video"}, {URL: "boy", Type: "image"}, {URL: "girl", Type: "image"}}
	for _, tc := range []struct{ mode, wire, prompt, start, timeline string }{
		{"omni_ref", "multi_ref", pair.Prompt, "参考@视频1", core.GroupTimeline},
		{"video_edit", "video_edit", pair.EditPrompt, "编辑@视频1", core.GroupTimeline},
	} {
		in := core.JobInput{Kind: "video", Mode: tc.mode, SessionID: "session", Prompt: tc.prompt}
		core.PrepareVideoPrompt(&in)
		_, body, err := Request(in, "chosen", assets)
		if err != nil || body["mode"] != tc.wire || body["prompt"] != tc.prompt || !slices.Equal(body["image_urls"].([]string), []string{"boy", "girl"}) || !slices.Equal(body["video_urls"].([]string), []string{"source"}) {
			t.Fatal(err, body)
		}
		text := tc.prompt
		if !strings.HasPrefix(text, tc.start) || strings.Count(text, tc.timeline) != 1 || strings.Contains(text, "建议使用") || strings.Contains(text, "走进咖啡馆") || strings.Contains(text, "杏眼") {
			t.Fatal(text)
		}
		for _, want := range []string{"女生必须且只能使用@图片2", "男生必须且只能使用@图片1"} {
			if !strings.Contains(text, want) {
				t.Fatal(want, text)
			}
		}
	}
}
