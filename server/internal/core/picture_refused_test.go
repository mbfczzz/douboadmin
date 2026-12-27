package core

import (
	"strings"
	"testing"
)

func TestAPictureThatIsRefused(t *testing.T) {
	for q, refused := range map[string]bool{"跟@图片2没关系": true, "跟图2没有关系": true, "这个和图片2无关": true, "不要图2": true, "不要图2不要图2": true, "去掉@图片2": true, "@图片2不要了": true,
		"用图2": false, "不要图3": false, "图2和图3没关系吗": false, "重新来": false, "不要字幕": false, "女主说：“跟图2没关系”": false} {
		if got := (AgentMemory{}).RefusesPicture(q, "@图片2"); got != refused {
			t.Errorf("%s: %v", q, got)
		}
	}
	m := AgentMemory{Rules: []string{"不要图2"}}
	if !m.RefusesPicture("重新出方案", "图片2") || m.RefusesPicture("还是用@图片2", "图片2") || m.RefusesPicture("重新出方案", "") {
		t.Error("what was said before holds until it is taken back")
	}
}

// An empty form of a swap is none: the plan comes as the video it is.
func TestAnEmptyCastAsksForNoPortrait(t *testing.T) {
	have := map[string]bool{"图片1": true, "视频1": true}
	for _, cast := range []any{map[string]any{}, map[string]any{"videoMode": "", "faces": []any{}}, map[string]any{"faces": []any{map[string]string{"role": "", "image": ""}}}, "", nil} {
		reply := filmReply(map[string]any{"kind": "video", "title": "猫", "prompt": "橘猫在窗边伸懒腰。", "faceReplacement": cast})
		for _, q := range []string{"跟@图片1没关系", "根据这张图片生成视频", "重新来"} {
			got := AgentMemory{}.PrepareVideoPlan(reply, q, have)
			if !strings.Contains(got, "橘猫在窗边伸懒腰") || strings.Contains(got, "faceReplacement") {
				t.Errorf("%v, %s: %s", cast, q, got)
			}
		}
		if got := (AgentMemory{}).PrepareVideoPlan(reply, "把视频1里的女主换掉", have); planFence.MatchString(got) {
			t.Errorf("%v: somebody is to be replaced, and no photo is known: %s", cast, got)
		}
	}
}

// "用上一张" has the one picture in the place of the other, not beside it.
func TestAnotherPictureInThePlaceOfTheLast(t *testing.T) {
	m := AgentMemory{Draft: MemoryWork{JobID: "d", Kind: "video", Prompt: "@图片2 里的人走来。"}, Files: map[string]string{"图片2": "b"}}
	reply := filmReply(map[string]any{"kind": "video", "title": "走来", "prompt": "@图片1 里的人走来。"})
	for q, both := range map[string]bool{"算了，用上一张": false, "换成第一张图": false, "第一张呢": false, "还是用之前那张照片吧": false, "台词用图上的，再短一点": true} {
		if got := m.RestorePlan(reply, JobInput{Kind: "chat", Prompt: q}, q); !strings.Contains(got, "@图片1") || strings.Contains(got, "@图片2") != both {
			t.Errorf("%s: %s", q, got)
		}
	}
}

// A refused picture that the model writes in again is taken out, with no
// more to do for the user; what it was to show stays.
func TestARefusedPictureIsTakenOut(t *testing.T) {
	m := AgentMemory{Rules: []string{"不要@图片18"}}
	for prompt, want := range map[string]string{
		"以@图片18为首帧，女主坐在沙发上。\n镜头1：她起身。":           "女主坐在沙发上。\n镜头1：她起身。",
		"【约束】女主必须是@图片18中的中年女性，黑色长发；橘猫是@图片2中的橘猫。": "【约束】女主必须中年女性，黑色长发；橘猫是@图片2中的橘猫。",
		"女主（@图片18）坐在窗边，参考@图片2的光线。":               "女主坐在窗边，参考@图片2的光线。",
		"@图片18\n橘猫在窗边伸懒腰。":                       "橘猫在窗边伸懒腰。",
		"@图片2 里的人走来。":                            "@图片2 里的人走来。",
		"@图片1 和 @图片180 不是一回事。":                   "@图片1 和 @图片180 不是一回事。",
	} {
		reply := filmReply(map[string]any{"kind": "video", "prompt": prompt, "shots": []map[string]string{{"time": "0-5秒", "scene": "@图片18里的女主起身", "asset": "@图片18"}}})
		got := m.WithoutRefused(reply, "重新出方案")
		if p, _, _ := lastFilmPlan(got); p.Prompt != want || p.Shots[0].Asset != "" || p.Shots[0].Scene != "女主起身" {
			t.Errorf("%s\n%s\n%+v", prompt, p.Prompt, p.Shots)
		}
		if got = m.WithoutRefused(reply, "还是用@图片18"); got != reply {
			t.Errorf("asked for again: %s", got)
		}
		if got = (AgentMemory{}).WithoutRefused(reply, "重新出方案"); got != reply {
			t.Errorf("nothing refused: %s", got)
		}
	}
	for prompt, want := range map[string]string{"商品用@图片1，背景用@图片18。": "商品用@图片1。", "女主走来。桌上放着@图片18。": "女主走来。", "主角用@图片18，背景用@图片2。": "主角用@图片18，背景用@图片2。"} {
		got, _, _ := lastFilmPlan(m.WithoutRefused(filmReply(map[string]any{"kind": "video", "prompt": prompt}), "重新出方案"))
		if got.Prompt != want { // no half sentence is left, and no film without its lead
			t.Errorf("%s: %s", prompt, got.Prompt)
		}
	}
	swap := filmReply(map[string]any{"kind": "video", "prompt": "女主换成@图片18里的人。", "faceReplacement": map[string]any{"faces": []any{map[string]string{"role": "女主", "image": "@图片18"}}}})
	if m.WithoutRefused(swap, "重新出方案") != swap {
		t.Error("a swap needs another photo")
	}
}
