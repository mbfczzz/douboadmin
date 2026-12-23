package provider

import (
	"doubo/server/internal/core"
	"strings"
	"testing"
)

// The photo of someone replaced may lend more than the person, when the user
// says so in this turn or said so in one before.
func TestPhotoLendsWhatTheUserSaid(t *testing.T) {
	have := map[string]bool{"视频1": true, "图片1": true}
	seen := map[string]pictureNote{"图片1": {Status: "done", Kind: "人物照", Note: "年轻女性，发型：黑色长直发，穿着：白色毛衣"}}
	plan := func(m core.AgentMemory, ask, notes string) (reply, prompt string) {
		body := map[string]any{"kind": "video", "editVideo": "@视频1", "prompt": "编辑@视频1，主体替换。", "editNotes": notes,
			"faceReplacement": map[string]any{"videoMode": "motion", "faces": []map[string]string{{"role": "女主", "image": "@图片1"}}}}
		reply = m.PrepareVideoPlan("```plan\n"+string(core.Data(body))+"\n```", ask+"（编辑原片）", have)
		_, prompt, _ = strings.Cut(reply, `"prompt":"`)
		prompt, _, _ = strings.Cut(prompt, `"`)
		return reply, strings.ReplaceAll(prompt, `\n`, "\n")
	}
	for _, wish := range []string{"背景也用图片1的", "手里的产品用图片1里的", "图片1的商品也拿着", "把图片1里的商品也放进去", "包装按图片1里的来", "姿势和图片1一样"} {
		ask := "女主换成@图片1，" + wish
		reply, draft := plan(core.AgentMemory{}, ask, wish)
		if issue := pictureMisuse(reply, ask, seen); issue != "" || !strings.Contains(draft, "@图片1") {
			t.Errorf("%s: %s\n%s", wish, issue, reply)
		}
		m := core.AgentMemory{Draft: core.MemoryWork{JobID: "draft", Kind: "video", Prompt: draft}}
		next, prompt := plan(m, "戴帽子", "")
		if issue := pictureMisuse(next, "戴帽子\n"+m.Heard(), seen); issue != "" || !strings.Contains(prompt, "戴帽子") {
			t.Errorf("after %s: %s\n%s", wish, issue, next)
		}
	}
	// Without a word on what is in the photo, it is no picture of a product.
	const product = "```plan\n" + `{"kind":"video","prompt":"商品外观以@图片1为准"}` + "\n```"
	for _, ask := range []string{"商品换成@图片1", "把产品换成@图片1", "背景用@图片1的", "做一条广告"} {
		if issue := pictureMisuse(product, ask, seen); !strings.Contains(issue, "@图片1 是一张人物照片") {
			t.Errorf("%s: not asked about: %q", ask, issue)
		}
	}
	for ask, asked := range map[string]bool{"背景也用@图片1的": false, "背景换成海边": true, "手里的包用@图片1里的": true} {
		c := &core.ReviewConflict{Kind: "picture", Asset: "图片1", Use: "背景"}
		if got := reviewQuestion(c, ask, seen); (got != "") != asked {
			t.Errorf("%s: %q", ask, got)
		}
	}
}
