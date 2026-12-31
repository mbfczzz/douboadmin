package provider

import (
	"doubo/server/internal/core"
	"strings"
	"testing"
)

const pastryBrief = `9:16竖屏｜12秒｜出镜人参考@图片1，保持人物一致，口型跟随台词。
分镜与运镜
0–3s｜近景，左手拿起盒子
口播：“今天来做点心。”
3–8s｜镜头推近，双手打开盒盖
口播：“刚烤好的饼，趁热掰开看一看。”
8–12s｜特写，展示馅料
口播：“这里面有桂花和红豆。”
负面提示词：
手部变形，换人，镜头跳动，水印，字幕，文字，过度美颜。
Negative prompt: distorted hands, watermark, subtitles, text, blurry`

const pastryShots = "女主参考@图片1，站在木桌前。\n镜头1：她拿起礼盒说：“今天来做点心。”\n镜头2：她打开盒子说：“刚烤好的饼，趁热掰开看一看。”\n镜头3：她展示馅料说：“这里面有桂花和红豆。”\n【约束】不出现水印、贴纸和画面文字。"
const previousScene = "参考@视频1的场景、镜头顺序、运镜、构图与节奏复刻成片。"

func TestNoCaptionStoryboardAfterASwap(t *testing.T) {
	d := filmProjectOf(t)
	d.put("models", "v2", "", core.Model{Key: "v2", Kind: "video", Available: true, Published: true,
		Durations: []int{10, 12, 15}, Modes: []string{"omni_ref"}, ReferenceTypes: []string{"image", "video"}})
	turn := func(q string, files ...string) core.Job {
		j := d.turn(q, files...)
		j.Input.AgentTurn = &core.AgentTurn{Card: true, Film: true, Editors: []string{"editor"}, EditVideos: []string{"视频1"}}
		return j
	}
	swap := turn("把@视频1的女主换成@图片1，保留原片字幕", "old", "oldpic")
	raw := filmPlan(map[string]any{"kind": "video", "editVideo": "@视频1", "duration": 10,
		"prompt": "编辑@视频1，女主换成@图片1。", "faceReplacement": map[string]any{"videoMode": "motion",
			"faces": []map[string]string{{"role": "女主", "image": "@图片1"}}}})
	first := markedPlan(t.Context(), d, swap, raw)
	if !strings.Contains(core.PlanPrompt(first), "@视频1") {
		t.Fatal(first)
	}
	d.save(swap, first)
	made := d.turn(core.PlanPrompt(first), "old", "oldpic")
	made.Input.Kind, made.Input.Mode, made.Input.Duration = "video", "omni_ref", 10
	d.save(made, "asset:made")
	plan := func(prompt string) string {
		return filmPlan(map[string]any{"kind": "video", "prompt": prompt, "duration": 12})
	}
	check := func(got string) {
		t.Helper()
		s := core.PlanPrompt(got)
		if !core.NoSourceCaptions(s) || strings.Count(s, "【画面文字限制】") != 1 || !strings.Contains(s, "@图片1") ||
			strings.Contains(s, "@视频") || strings.Contains(got, "faceReplacement") || !strings.Contains(s, "桂花和红豆") {
			t.Error(got)
		}
	}
	script := turn(pastryBrief)
	if request := d.request(script); !strings.Contains(request, "不带上次视频") || strings.Contains(request, "保留原片字幕") {
		t.Error(request)
	}
	got := markedPlan(t.Context(), d, script, plan(pastryShots))
	check(got)
	check(markedPlan(t.Context(), d, script, plan(pastryShots+"\n"+previousScene)))
	d.save(script, got)
	changed := strings.Replace(pastryShots, "拿起礼盒", "双手拿起礼盒", 1)
	check(markedPlan(t.Context(), d, turn("第一个镜头改成双手拿起，其余不变"), plan(changed)))
	if on := markedPlan(t.Context(), d, turn("改成保留字幕"), plan(changed)); core.NoSourceCaptions(core.PlanPrompt(on)) || !strings.Contains(on, "@图片1") {
		t.Error(on)
	}
}

func TestNegativeListWithNamedVideoKeepsSourceAndEnablesCleaning(t *testing.T) {
	s := story(t)
	q := "只参考@视频1的运镜和场景，女生参考@图片1。\n负面提示词：水印、字幕、文字"
	got := markedPlan(t.Context(), s, s.turn(q, "old", "oldpic"), memoryPlan("参考@视频1的运镜与场景，女生参考@图片1，展示糕点。"))
	in := core.JobInput{Kind: "video", Mode: "omni_ref", Prompt: core.PlanPrompt(got)}
	if !strings.Contains(in.Prompt, "@视频1") || !unworded(in, 1, swap{}) {
		t.Fatal(got)
	}
}
