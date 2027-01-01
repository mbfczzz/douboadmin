package provider

import (
	"doubo/server/internal/core"
	"strings"
	"testing"
)

func TestMissingDialogueSurvivesRetimeAndProjectReload(t *testing.T) {
	d := filmProjectOf(t)
	const important = "我刚量过身高，等你量好袖长，我们明天再去看吧。"
	const q = "男：想买什么？\n女：给我看看冬装。\n男：多大尺码？\n女：" + important + "\n男：那明天见。\n以上是台词，给我做成一个多镜头的15秒完整视频。"
	lines := []string{"想买什么？", "给我看看冬装。", "多大尺码？", "", "那明天见。"}
	rows := []map[string]string{}
	for i, span := range []string{"0-2秒", "2-5秒", "5-8秒", "8-12秒", "12-15秒"} {
		rows = append(rows, map[string]string{"line": lines[i], "scene": "店内挑选", "time": span})
	}
	bad := filmPlan(map[string]any{"duration": 15, "shots": rows, "prompt": "镜头1：男主问：“想买什么？”\n镜头2：女主说：“给我看看冬装。”\n镜头3：男主问：“多大尺码？”\n镜头4：女主抬头，准备回答。\n镜头5：男主说：“那明天见。”"})
	for _, ask := range []string{q, "改成10秒", "袖长那句漏掉了", "台词不完整，再检查一下"} {
		j := d.turn(ask)
		got := markedPlan(t.Context(), d, j, bad)
		pr := core.PlanPrompt(got)
		if strings.Count(pr, important) != 1 || strings.Index(pr, "多大尺码") > strings.Index(pr, important) || strings.Index(pr, important) > strings.Index(pr, "那明天见") {
			t.Fatal(ask, got)
		}
		d.save(j, got)
	}
}

func TestNewSpokenCardCannotExceedAvailableTime(t *testing.T) {
	d := filmProjectOf(t)
	const words = "今天我们沿着小路一直向前，经过花圃，再穿过小桥，最后回到广场。"
	raw := filmPlan(map[string]any{"duration": 70, "prompt": "镜头1：男生说：“出发了！”\n镜头2：女生说：“" + words + "”",
		"shots": []map[string]string{{"time": "0-14秒", "scene": "门口"}, {"time": "14-70秒", "scene": "广场"}}})
	got := markedPlan(t.Context(), d, d.turn("讲一段旅行故事"), raw)
	if !strings.Contains(got, `"duration":30`) || !strings.Contains(got, "6-30秒") || !strings.Contains(got, words) || strings.Contains(got, "70秒") {
		t.Fatal(got)
	}
}
