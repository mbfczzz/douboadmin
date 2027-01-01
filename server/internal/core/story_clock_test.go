package core

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestTitledTimelineAndReferenceAreSeparate(t *testing.T) {
	var script, body strings.Builder
	var shots []map[string]string
	body.WriteString("【规格】竖屏，19秒。\n参考@视频1的场景与布光，@图片1指定衣服。")
	for i := 1; i <= 13; i++ {
		title := "林间的小路"
		if i == 8 {
			title = "走过\"花房\""
		}
		fmt.Fprintf(&script, "🎥 镜头%d｜%s（%d～%d秒）\n风穿过树叶。\n", i, title, 3*(i-1), 3*i)
		fmt.Fprintf(&body, "\n镜头%d：树影移过窗台。", i)
		shots = append(shots, map[string]string{"time": fmt.Sprintf("%d-%d秒", i-1, i), "scene": "树影移动", "asset": "图片1"})
	}
	p := body.String() + "女孩说：“这盏灯要等19秒。”"
	shots[12]["time"] = "12-19秒"
	raw := timedReply(map[string]any{"kind": "video", "duration": 19, "prompt": p, "shots": shots})
	in := JobInput{Prompt: script.String()}
	m := AgentMemory{}
	if ends := scriptCuts(AsGiven(in.Prompt)); len(ends) != 14 || clockEnd(ends) != 39 {
		t.Fatal(ends)
	}
	for _, input := range []string{raw, FoldShots(raw)} {
		got := m.ClockPlan(input, in)
		rendered := FoldShots(got)
		plan, _, _ := lastFilmPlan(rendered)
		if planSeconds(plan) != 39 || len(plan.Shots) != shownShots || len(shotStarts(plan.Prompt)) != 13 || memoryTimeline(plan) != 39 || !strings.Contains(plan.Prompt, "竖屏，39秒") || !strings.Contains(plan.Prompt, "等19秒") ||
			!slices.Equal(AgentReferencedNames(p, ""), AgentReferencedNames(plan.Prompt, "")) {
			t.Fatal(got)
		}
		for _, s := range plan.Shots {
			ix := memoryRange.FindStringSubmatchIndex(s.Time)
			a, b := rangeAt(s.Time, ix)
			if int(a)%3 != 0 || int(b)%3 != 0 {
				t.Error(s.Time)
			}
		}
	}
	w := m.timedDraft(planWork(Job{ID: "old", Result: raw}), in.Prompt)
	m.Draft = w
	for _, q := range []string{"视频只参考场景和灯光，不是说要做19秒", "只换外套的颜色", "@图片2用作背景"} {
		got := m.ClockPlan(raw, JobInput{Prompt: q})
		if planWork(Job{Result: got}).Duration != 39 {
			t.Error(q, got)
		}
	}
	for _, q := range []string{"按19秒拍", "时间重新分配，改到19秒", "换个主题", "时长调整到8秒"} {
		if got := m.ClockPlan(raw, JobInput{Prompt: q}); got != raw {
			t.Error(q, got)
		}
	}
}

func TestOnlyExplicitShotHeadingsSetNewClock(t *testing.T) {
	for _, q := range []string{
		"镜头一｜天光（0～3秒）\n镜头二｜山谷（4～9秒）",
		"镜头一｜天光（0～3秒）\n镜头三｜山谷（3～9秒）",
		"镜头一｜天光（0～3秒）\n镜头二｜山谷（0～9秒）",
		"镜头一：老师说：“0～3秒”\n镜头二：孩子说：“3～9秒”",
		"镜头一：等0～3秒\n镜头二：搅拌3～9秒",
	} {
		if c := scriptCuts(q); len(c) != 0 {
			t.Error(q, c)
		}
	}
	q := "镜头1·开盖（0-4秒）\n镜头2·喝茶（4-11秒）"
	for _, extra := range []map[string]any{
		{"editVideo": "@视频1"}, {"faceReplacement": map[string]string{"videoMode": "motion"}}, {"part": 1}, {"kind": "image"},
		{"prompt": "沿用@视频1的动作和节奏。\n镜头1、开盖。\n镜头2、喝茶。"},
		{"prompt": "@音频1原声口播。\n镜头1、开盖。\n镜头2、喝茶。"},
	} {
		f := map[string]any{"kind": "video", "prompt": "镜头1、开盖。\n镜头2、喝茶。", "duration": 10}
		for k, v := range extra {
			f[k] = v
		}
		before := timedReply(f)
		if got := (AgentMemory{}).ClockPlan(before, JobInput{Prompt: q}); got != before {
			t.Error(extra, got)
		}
	}
}

func TestDeniedDurationDoesNotBindNextVersion(t *testing.T) {
	for _, q := range []string{"参考片只是看颜色，不是要拍18秒的视频", "我没让你做18秒", "不是说要做18秒", "不要18秒了", "不要按参考片的18秒来做，沿用原脚本时间", "不用按原视频的18秒"} {
		s := MemorySpec{Duration: 18}
		if w := s.adjust(q); s.Duration != 0 || w == lengthNamed || FilmSeconds(q) != 0 {
			t.Error(q, s, w, FilmSeconds(q))
		}
	}
	for q, want := range map[string]int{"不是要做成18秒吗？": 18, "不是要做18秒，是改成24秒": 24, "要24秒，不要18秒": 24, "不要改成18秒，还是24秒": 24} {
		var s MemorySpec
		if w := s.adjust(q); w != lengthNamed || s.Duration != want {
			t.Error(q, s, w)
		}
	}
}
