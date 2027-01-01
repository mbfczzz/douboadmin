package provider

import (
	"doubo/server/internal/core"
	"strings"
	"testing"
)

func TestDurationOnlyKeepsVoiceAndPictures(t *testing.T) {
	const voice1 = "穿过这条街，就到了老码头。"
	const voice2 = "天边的星光，落在水面上。"
	old := "```plan\n" + string(core.Data(map[string]any{
		"kind": "video", "duration": 24, "title": "夜色", "ratio": "16:9", "resolution": "720p", "videoMode": "storyboard",
		"prompt": "参考@视频1的色调，海边，@图片2的红色灯塔。\n镜头1：人们散步。\n镜头2：星星亮了。\n【声音】画外音说：“" + voice1 + "”接着说：“" + voice2 + "”",
		"shots":  []map[string]string{{"time": "0-6秒", "asset": "@图片2", "scene": "灯塔", "line": voice1}, {"time": "6-18秒", "scene": "海边", "line": voice2}},
	})) + "\n```"
	for _, q := range []string{"参考视频15秒", "改成15秒", "台词不变整体变成15秒视频", "只改时长，其他不变，15秒", "改成15秒，旁白不变", "就按15秒生成视频，文字不变", "只把总时长从24秒改成15秒，其他别动"} {
		s := story(t)
		s.save(s.turn("拍一条海边视频，配画外音，参考视频1", "old", "actor"), old)
		job := s.turn(q)
		job.Input.AgentTurn = &core.AgentTurn{Card: true, Skills: []string{}}
		got := markedPlan(t.Context(), s, job, memoryPlan("换成了一个白天的花园。"))
		for _, word := range []string{voice1, voice2, "@图片2", "@视频1", `"duration":15`, "5-15秒", "16:9"} {
			if !strings.Contains(got, word) || strings.Contains(got, "花园") {
				t.Errorf("%s wanted %s got %s", q, word, got)
				break
			}
		}
		s.save(job, got)
		next := s.turn("只把时长改成12秒，其他别动")
		next.Input.AgentTurn = job.Input.AgentTurn
		again := markedPlan(t.Context(), s, next, memoryPlan("换成了另一个花园。"))
		for _, word := range []string{voice1, voice2, "@图片2", "@视频1", `"duration":12`, "4-12秒", "16:9"} {
			if !strings.Contains(again, word) || strings.Contains(again, "花园") {
				t.Errorf("%s, subsequent turn lost %s: %s", q, word, again)
				break
			}
		}
	}
}
func TestOtherRequestsDoNotFreezeTheLastPlan(t *testing.T) {
	var m core.AgentMemory
	m.Draft = core.MemoryWork{Kind: "video", JobID: "draft", Prompt: "参考@视频1的夜景。"}
	for _, q := range []string{"镜头1改为15秒", "改成15秒，去掉旁白", "参考视频2，15秒", "换个故事，15秒", "台词改成15秒", "后15秒", "不要15秒", "15秒太长了", "怎么变成15秒了", "来一条15秒的带货广告", "加上人物，15秒", "裁前15秒", "15秒可以吗", "生成15秒，改成男声", "30秒改成15秒", "不超过15秒", "参考视频1的15秒", "给我15秒的空镜", "15秒，字幕去掉", "15秒，每个镜头说话", "保留最后15秒", "我想让男生说15秒"} {
		if m.OnlyDuration(core.JobInput{Prompt: q}) != 0 {
			t.Error(q)
		}
	}
	if m.OnlyDuration(core.JobInput{Prompt: "改成15秒", Assets: []string{"new"}}) != 0 {
		t.Error("attachment")
	}
}
