package core

import (
	"strings"
	"testing"
)

func TestOrdinaryCastGuardLeavesExistingWorkAndObjectsAlone(t *testing.T) {
	q := "拍一条15秒的短片，图2给女主，图1给男主"
	const body = "【约束】女主为@图片1，男主为@图片2。\n【主体】女主（@图片1）穿@图片3的衣服，男主（@图片2）拿起@图片4的杯子。\n镜头1：男主说：“女主用图1，男主用图2。”"
	raw := timedReply(map[string]any{"kind": "video", "prompt": body, "duration": 15, "shots": []map[string]string{
		{"scene": "男主（@图片2）举起杯子。", "asset": "@图片2", "line": "女主用图1，男主用图2。"},
	}})
	have := map[string]bool{"图片1": true, "图片2": true, "图片3": true, "图片4": true}
	m := AgentMemory{}
	if !m.NewScene(q) {
		t.Fatal(q)
	}
	corrected, issue := m.AlignSceneCast(raw, JobInput{Prompt: q}, have)
	p, _, _ := lastFilmPlan(corrected)
	if issue != "" || !strings.Contains(p.Prompt, "女主（@图片2）穿@图片3的衣服，男主（@图片1）拿起@图片4的杯子") ||
		len(p.Shots) != 1 || p.Shots[0].Asset != "@图片1" || !strings.Contains(p.Shots[0].Scene, "男主（@图片1）") || p.Shots[0].Line != "女主用图1，男主用图2。" {
		t.Fatal(issue, corrected)
	}
	for _, other := range []string{"拍一条短片，构图按女主和男主的身高来", "拍一个视频，图2给女主的服装，图1给男主的动作",
		"用原视频拍一条短片，图2给女主，图1给男主", "复刻@视频1，" + q, "拍一个短视频，男主说：“图2给女主，图1给男主。”",
	} {
		next, issue := m.AlignSceneCast(raw, JobInput{Prompt: other}, have)
		if m.NewScene(other) || next != raw || issue != "" {
			t.Error(other, next, issue)
		}
	}
	for _, raw := range []string{strings.Replace(raw, "video", "image", 1), strings.Replace(raw, "【约束】", "参考@视频1。【约束】", 1),
		timedReply(map[string]any{"kind": "video", "prompt": body, "editVideo": "@视频1", "editMode": true}),
		timedReply(map[string]any{"kind": "video", "prompt": body, "faceReplacement": map[string]any{"videoMode": "motion"}}),
	} {
		if got, issue := m.AlignSceneCast(raw, JobInput{Prompt: q}, have); got != raw || issue != "" {
			t.Error(got, issue)
		}
	}
}

func TestTurningDownEpisodesDoesNotStartASeries(t *testing.T) {
	for _, q := range []string{"不要分集，整条15秒", "我要2个15秒视频，不是连续剧", "拍一条完整短片，不用分集", "不是要长视频，要一条短片"} {
		if WantsFilm(q, 30) {
			t.Error(q)
		}
	}
	for _, q := range []string{"不是连续剧，还是分三段拍，每段15秒", "我想拍连续剧", "做成三集，每集10秒", "别分成两集了，改成三集，每集15秒"} {
		if !WantsFilm(q, 30) {
			t.Error(q)
		}
	}
}
