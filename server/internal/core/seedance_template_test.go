package core

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"
)

// The Seedance edit template: the source line first (an edit is read by it),
// then 【约束】【修改】【声音】; a short-limit model gets the compact form, and
// every binding survives both.
func TestEditPromptFollowsTheTemplate(t *testing.T) {
	e := EditInstructions{Source: "@视频1", Changes: []string{"将桌上的白色杯子替换为@图片1"}, Product: true}
	long, err := e.Prompt(2000)
	if err != nil || !strings.HasPrefix(long, "编辑@视频1，只改下列内容。\n【修改】将桌上的白色杯子替换为@图片1") ||
		!strings.Contains(long, "\n【约束】除【修改】所列对象外，原片其余画面") || !strings.Contains(long, "光影、透视自然融合") ||
		!strings.Contains(long, "不新增未要求的运镜") || !strings.HasSuffix(long, "【声音】保留原声。") || strings.Contains(long, "原片的人物") {
		t.Fatal(long, err)
	}
	// Room is kept for the caption-removal line a client may add (移除字幕).
	room := utf8.RuneCountInString(long) + 1 + utf8.RuneCountInString(removeCaptionLine)
	if got, _ := e.Prompt(room); got != long {
		t.Fatal("with room for the caption line", got)
	}
	short, err := e.Prompt(room - 1)
	if err != nil || strings.Contains(short, "【约束】") || !strings.HasPrefix(short, "编辑@视频1。将桌上的白色杯子替换为@图片1") {
		t.Fatal("no room: the compact form", short, err)
	}
	// A person swap is an edit too, told by the swap and never by what stays.
	p := EditInstructions{Source: "@视频1"}
	p.AddPerson("女主", "图片1")
	if got, _ := p.Prompt(2000); !strings.HasPrefix(got, "编辑@视频1，主体替换。\n【主体】将@视频1中的女主主体替换为@图片1中的人物。") || !strings.Contains(got, "\n【修改】脸型") || strings.Contains(got, "其余") || strings.Contains(got, "照原片") {
		t.Fatal(got)
	}
}

// A model that writes 【约束】 above the source sentence: it goes back in
// front, and a reference remake never keeps an 编辑 line.
func TestTheSourceSentenceStaysFirst(t *testing.T) {
	got := videoSourcePrompt("视频2", "【约束】女主全程一致。\n编辑@视频2，把杯子换成@图片1", "", false)
	if !strings.HasPrefix(got, "编辑@视频2，把杯子换成@图片1\n【约束】") || strings.Count(got, "编辑@视频2") != 1 {
		t.Fatal(got)
	}
	got = videoSourcePrompt("视频2", "【约束】女主全程一致。\n编辑@视频2，把杯子换成@图片1", "", true)
	if !strings.HasPrefix(got, "参考@视频2，把杯子换成@图片1") || strings.Contains(got, "编辑@视频2") {
		t.Fatal(got)
	}
	if got := videoSourcePrompt("视频2", "女孩在海边，【约束】不变", "", false); !strings.HasPrefix(got, "编辑@视频2。") {
		t.Fatal("no source sentence: the guide goes first as before", got)
	}
}

// 优化提示词 lays a video out constraints first (the three templates); a
// picture keeps its own description.
func TestOptimizeLaysVideosOutConstraintsFirst(t *testing.T) {
	video := WritingDirection(JobInput{Kind: "chat", Purpose: "prompt-optimize", Prompt: "改写\n类型：视频，时长 10 秒。\n原提示词：\n女孩在海边奔跑"})
	image := WritingDirection(JobInput{Kind: "chat", Purpose: "prompt-optimize", Prompt: "改写\n类型：图片。\n原提示词：\n一杯咖啡"})
	for _, want := range []string{"【约束】", "【主体】", "【镜头】", "【声音】", "禁止项保留，并配一句正面写法", "字幕、水印、标识和画面文字的禁用保留原话", "这句仍不加标签放最前", "去字幕句原样留在最后一行", "开头那句即【参考】", "即【原片】", "每镜把一个主要动作和它的一种运镜写在一起", "没有替换人物时只写【参考】", "比例和时长由参数决定", "参考@视频N", "编辑@视频N", "【重申】"} {
		if !strings.Contains(video, want) {
			t.Error("video layout:", want)
		}
	}
	if strings.Contains(image, "【约束】") {
		t.Fatal("a picture gets no video sections")
	}
	if strings.Contains(video, "无字幕水印") {
		t.Fatal("no subtitle or watermark ban added on its own")
	}
}

// The Agent: constraints first in its video prompts, a series keeps its
// settings; an edit of the original blends in and adds no camera move.
func TestAgentWritesConstraintsFirst(t *testing.T) {
	if !strings.Contains(agentContract, "用一行【约束】") || !strings.Contains(agentContract, "引用@视频时放在开头的「参考/编辑@视频N」句之后") ||
		!strings.Contains(agentContract, "禁止项保留并配正面写法") || !strings.Contains(agentContract, "系列方案原样沿用上一版的【约束】") {
		t.Fatal("contract")
	}
	if got := videoSourcePrompt("视频1", "把杯子换成@图片1", "", false); !strings.Contains(got, "除下文指定外不新增运镜") || !strings.HasPrefix(got, "编辑@视频1") {
		t.Fatal(got)
	}
}

// The source sentence moves back in front across blank lines and CRLF, and
// never above the no-subtitle line; a plain single-video plan gets it too
// (clients switch 参考/编辑 at the start).
func TestSourceFirstEdges(t *testing.T) {
	for in, want := range map[string]string{
		"【约束】一致。\n\n编辑@视频1，把杯子换成@图片1":               "编辑@视频1，把杯子换成@图片1\n【约束】一致。\n",
		"【约束】一致。\r\n编辑@视频1，换杯子":                     "编辑@视频1，换杯子\n【约束】一致。",
		noSubtitlePrefix + "\n【约束】一致。\n参考@视频1，跟随节奏": noSubtitlePrefix + "\n参考@视频1，跟随节奏\n【约束】一致。",
		"参考@视频1，跟随节奏\n【约束】一致。":                      "参考@视频1，跟随节奏\n【约束】一致。",
		"女孩在海边奔跑\n参考@视频1":                           "女孩在海边奔跑\n参考@视频1",
	} {
		if got := sourceFirst(in, "视频1"); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
	plan := "```plan\n" + `{"kind":"video","title":"广告","prompt":"【约束】@图片1 的商品外观全程一致。\n参考@视频1的节奏，商品在桌上旋转展示","shots":[]}` + "\n```"
	out := PrepareAgentVideoPlan(plan, "用@视频1的节奏和@图片1的商品做一条广告", map[string]bool{"视频1": true, "图片1": true})
	if !strings.Contains(out, `"prompt":"参考@视频1的节奏，商品在桌上旋转展示\n【约束】`) {
		t.Fatal(out)
	}
	if again := PrepareAgentVideoPlan(out, "用@视频1的节奏和@图片1的商品做一条广告", map[string]bool{"视频1": true, "图片1": true}); again != out {
		t.Fatal("a saved reply checked again changes", again)
	}
	if got := referenceClause("【约束】保持@视频1的节奏。参考@视频1复刻动作", "视频1"); got != "参考@视频1复刻动作。" {
		t.Fatal("a restored line is never a 【…】 line", got)
	}
	if got := referenceClause("【约束】崔作非的长相按@图片1；猫脸老太太按@图片2。", "图片1"); got != "崔作非的长相按@图片1。" {
		t.Fatal("what a picture is for is put back without the row it stood in", got)
	}
}

// A 【约束】 line the model wrote above a person swap: only its other
// bindings reach the person template (the face is bound once, the model's
// restatement dropped).
func TestConstraintsLineDoesNotEnterThePersonPrompt(t *testing.T) {
	body := `{"kind":"video","editVideo":"@视频1","prompt":"参考@视频1的镜头顺序、运镜与节奏。\n【约束】@图片1 的女主全程一致，@图片2 的商品外观不变，不出现原片人物。\n女主使用@图片1。商品使用@图片2。","faceReplacement":{"videoMode":"motion","faces":[{"role":"女主","image":"@图片1"}]},"shots":[]}`
	q := "复刻这个视频，把女主换成@图片1，商品换成@图片2" + editMark
	got := PrepareAgentVideoPlan("```plan\n"+body+"\n```", q, map[string]bool{"视频1": true, "图片1": true, "图片2": true})
	block := planFence.FindStringSubmatch(got)
	var plan struct{ Prompt, EditPrompt string }
	if len(block) < 3 || json.Unmarshal([]byte(block[2]), &plan) != nil {
		t.Fatal(got)
	}
	for _, s := range []string{plan.Prompt, plan.EditPrompt} {
		if s == "" {
			continue
		}
		if strings.Count(s, "【约束】") != 1 || strings.Count(s, "@图片1") != 1 || strings.Contains(s, "原片人物") || strings.Contains(s, "全程一致") || !strings.Contains(s, "@图片2 的商品外观不变") {
			t.Fatal(len([]rune(s)), s)
		}
	}
}
