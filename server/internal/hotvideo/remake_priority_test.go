package hotvideo

import (
	"doubo/server/internal/core"
	"doubo/server/internal/vision"
	"encoding/json"
	"strings"
	"testing"
)

// Both entry points must agree on the target without repeating the photo
// reference. Keep the mode header and final caption toggle client-readable.
func TestPersonPriorityAcrossAgentAndRemake(t *testing.T) {
	const priority = "【主体】"
	for _, tc := range []struct{ role, request, instruction string }{
		{"主体", "", "将@视频1中的主体替换为@图片1中的人物。"},
		{"女主", "", "将@视频1中的女主主体替换为@图片1中的人物。"},
		{"女主主体", "", "将@视频1中的女主主体替换为@图片1中的人物。"},
		{"男主", "", "将@视频1中的男主主体替换为@图片1中的人物。"},
		{"女主", "保留原片服装", "将@视频1中的女主主体替换为@图片1中的人物。"},
		{"女主", "只换脸，衣服不换", "将@视频1中的女主主体替换为@图片1中的人物。"},
	} {
		b := &vision.Breakdown{Subjects: []vision.Subject{{Name: tc.role, Kind: "person"}}}
		swaps := []Swap{{Name: tc.role, Picture: 1}}
		q := "把@视频1中的" + tc.role + "替换为@图片1，" + tc.request + "，不要字幕"
		edit, err := EditPromptFor(b, 1, 2000, swaps, q)
		if err != nil {
			t.Fatal(err)
		}
		ref := RemakePrompt(b, Original{Request: q}, 4, 2000, 1, swaps)
		raw := "```plan\n" + string(core.Data(map[string]any{
			"kind": "video", "editVideo": "@视频1", "prompt": "编辑@视频1。" + tc.role + "换成@图片1。",
			"faceReplacement": map[string]any{"videoMode": "motion", "faces": []map[string]string{{"role": tc.role, "image": "@图片1"}}},
		})) + "\n```"
		question := (core.AgentMemory{}).EditTurn(q, q, []string{"编辑模型"}, []string{"视频1"}, 1)
		for range 2 {
			raw = core.PrepareAgentVideoPlan(raw, question, map[string]bool{"视频1": true, "图片1": true})
			var plan struct{ Prompt, EditPrompt string }
			_, jsonText, ok := strings.Cut(raw, "```plan")
			jsonText, _, _ = strings.Cut(jsonText, "```")
			if !ok || json.Unmarshal([]byte(jsonText), &plan) != nil || plan.Prompt != ref || plan.EditPrompt != edit {
				t.Fatal(q, raw, ref, edit)
			}
		}
		for mode, text := range map[string]string{"参考": ref, "编辑": edit} {
			rows := strings.Split(text, "\n")
			if len(rows) < 3 || !strings.HasPrefix(rows[0], mode+"@视频1") ||
				rows[1] != priority+tc.instruction+core.FaceReplacementPriority || strings.Count(text, "@图片1") != 1 ||
				strings.Count(text, priority) != 1 || rows[len(rows)-1] != core.RemoveCaptionLine {
				t.Fatal(q, text)
			}
			if tc.request != "" && !strings.Contains(text, "保留原片服装") {
				t.Fatal(text)
			}
			if strings.Contains(text, "只替换面部") || strings.Contains(tc.request, "只换脸") != strings.Contains(text, "保留原片身形") {
				t.Fatal(text)
			}
		}
	}
}

func TestPersonPriorityFallbackAndUnrelatedProduct(t *testing.T) {
	b := &vision.Breakdown{Subjects: []vision.Subject{{Name: "女主", Kind: "person"}, {Name: "水杯", Kind: "product"}}}
	for _, item := range []string{"女主", "水杯"} {
		swaps := []Swap{{Name: item, Picture: 1}}
		for _, limit := range []int{125, 230, 330, 2000} {
			edit, err := EditPrompt(b, 1, limit, swaps)
			if err != nil {
				t.Fatal(err)
			}
			for _, text := range []string{edit, RemakePrompt(b, Original{}, 4, limit, 1, swaps)} {
				if text == "" || runes(text) > limit {
					t.Fatal(limit, text)
				}
				if item == "水杯" {
					if strings.Contains(text, "主体替换") || strings.Contains(text, core.FaceReplacementPriority) {
						t.Fatal(text)
					}
					continue
				}
				if !strings.Contains(text, "【主体】将@视频1中的女主主体替换为@图片1中的人物。人脸必须优先替换，不能只换衣服。") {
					t.Fatal(text)
				}
			}
		}
	}
}

func TestPersonPriorityRejectsContradictorySwapSelection(t *testing.T) {
	b := &vision.Breakdown{Subjects: []vision.Subject{{Name: "女主", Kind: "person"}, {Name: "男主", Kind: "person"}, {Name: "手提包", Kind: "product"}}}
	person := []Swap{{Name: "女主", Picture: 1}}
	for _, q := range []string{"只换衣服，不换人", "不要替换女主的脸", "只换商品"} {
		if text, err := EditPromptFor(b, 1, 2000, person, q); err == nil || text != "" {
			t.Error("unexpected person edit", q)
		}
		if text := RemakePrompt(b, Original{Request: q}, 5, 2000, 1, person); text != "" {
			t.Error("unexpected person remake", q)
		}
	}
	if text, err := EditPromptFor(b, 1, 2000, person, "女主换成图片1，男主不换脸"); err != nil || !strings.Contains(text, "女主主体替换为@图片1") {
		t.Error(text, err)
	}
	if text, err := EditPromptFor(b, 1, 2000, []Swap{{Name: "手提包", Picture: 1}}, "只换商品，不换人"); err != nil || strings.Contains(text, "人脸必须优先替换") {
		t.Error(text, err)
	}
}
