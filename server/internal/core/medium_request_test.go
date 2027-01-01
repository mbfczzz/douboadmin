package core

import (
	"strings"
	"testing"
)

func TestShortCorrectionsChooseADeliverableOnlyForThisTurn(t *testing.T) {
	for _, tc := range []struct{ want, lines string }{
		{"image", "改成一张图，别要口播了|只要一张竖版海报，人物参考视频里的人|这次只做图片，不要动起来|我要的是照片，视频只提供动作参考|上次广告只借风格，这次只做头像|帮我做头像|不要视频，做成照片|请用视频里的女孩做一张封面|我想拍一张静态写真"},
		{"video", "把照片里的女生做成视频，穿搭图用图2|不要出图，直接让图片中的女生说话|别做图片了，直接让图上的人说话|不是图片，我要视频|要短视频，不是做封面|先拍15秒的视频，再给一张封面|让照片里的女孩开始跳舞"},
	} {
		old, pin := "video", "product"
		if tc.want == "video" {
			old, pin = "image", "image"
		}
		m := AgentMemory{Draft: MemoryWork{JobID: "last", Kind: old, Prompt: "女孩举起风筝。"}}
		for _, q := range strings.Split(tc.lines, "|") {
			pinned := []string{pin}
			use, _ := m.CreativeSkill(pinned, q)
			s, _ := AgentSkillByID(use[0])
			if pinned[0] != pin || m.shootingFormat(q) != tc.want || s.Kind != tc.want && !(s.ID == "general" && tc.want == "video") {
				t.Error(q, m.shootingFormat(q), pinned, use)
			}
		}
	}
	for _, q := range []string{"把海报放到场景里", "把人物参考图片换成第三张", "台词：“我要头像。”", "不要让图上的人说话", "只改视频里的照片", "不要图片", "让画面里的照片保持原样", "要视频，再做一张封面", "取消视频，先聊剧本"} {
		if d := chosenDelivery(visualFacts(AsGiven(q))); d != "" {
			t.Error(q, d)
		}
	}
}

func TestTextOnlyAndCancellingOneMediumAreDifferent(t *testing.T) {
	for _, q := range []string{"先不给方案，跟我聊聊", "先不出卡，看看脚本", "先别拍，先说你听懂了没有", "能看懂我的意思吗", "别给我生成卡，先写文字"} {
		if !AgentTextOnly(q) {
			t.Error(q)
		}
	}
	for _, q := range []string{"暂停生成，先把台词写出来", "先发纯文字脚本给我看，不要生成卡片", "我想先听听你对这个脚本的建议", "你能看懂我这段话吗？", "暂时不要出方案卡", "先不要生成，让图片里的女孩开口说话", "只要文案，不要给我视频", "只要提示词，不要给我方案"} {
		if !AgentTextOnly(q) {
			t.Error(q)
		}
	}
	for _, q := range []string{"不要出图，直接让图片中的女生说话", "不要生成视频，改成图片", "我不是不要视频，只是不要这段旁白", "做一条10秒短片，台词：“暂停生成，先把台词写出来。”", "不要字幕，出方案", "我想先听听你的建议，然后出一版方案", "不要出图，直接出一条视频"} {
		if AgentTextOnly(q) {
			t.Error(q)
		}
	}
}
