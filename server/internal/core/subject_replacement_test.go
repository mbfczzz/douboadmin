package core

import (
	"strings"
	"testing"
)

func TestAlwaysReplaceSubjectInEveryModeAndSize(t *testing.T) {
	for _, q := range []string{"只换脸", "只替换女主的脸", "仅修改面部", "只换视频人物头像", "只换脸，衣服也换", "只换脸，发型也换", "整个人按图片来"} {
		e := EditInstructions{Source: "视频1"}
		e.AddPerson("女主", "图片1")
		e.Request(q)
		for _, ref := range []bool{true, false} {
			for _, limit := range []int{125, 210, 330, 2000} {
				text, err := e.PersonPrompt(ref, limit)
				if err != nil || !strings.Contains(text, "女主主体替换为@图片1中的人物") || !strings.Contains(text, FaceReplacementPriority) ||
					containsAny(text, "只换脸", "只替换面部", "仅修改面部", "女主的面部", "五官以@", "不参考其中人物的五官") {
					t.Fatal(q, ref, limit, text, err)
				}
				if limit == 2000 && !ref && !strings.Contains(text, "【位置】全片中每次出镜的女主。") {
					t.Fatal(text)
				}
				if q != "整个人按图片来" && !strings.Contains(text, "保留原片身形。") {
					t.Fatal(q, text)
				}
			}
		}
	}
}

func TestLegacyRemakeNoteDoesNotOverrideSubject(t *testing.T) {
	for _, ref := range []bool{true, false} {
		e := EditInstructions{Source: "视频1"}
		e.AddPerson("女主", "图片1")
		e.Request("只换脸")
		base, _ := e.PersonPrompt(ref, 2000)
		const quoted = "台词：“只换脸，别改衣服。”"
		in := JobInput{Kind: "video", Feature: "remake", Prompt: base + "\n用户补充要求（优先）：只换脸，背景换成海边，" + quoted + "\n" + RemoveCaptionLine}
		PrepareVideoPrompt(&in)
		first := in.Prompt
		PrepareVideoPrompt(&in)
		if first != in.Prompt || !strings.Contains(first, "换主体，背景换成海边，"+quoted) || strings.Count(first, "只换脸") != 1 || !strings.HasSuffix(first, RemoveCaptionLine) {
			t.Fatal(first)
		}
	}
}

func TestLegacyFaceWordingCannotCreateUnboundCard(t *testing.T) {
	const raw = "```plan\n" + `{"kind":"video","prompt":"编辑@视频1，仅替换面部。"}` + "\n```"
	have := map[string]bool{"视频1": true, "图片1": true}
	if got := PrepareAgentVideoPlan(raw, "只换脸", have); strings.Contains(got, "```plan") {
		t.Fatal(got)
	}
	if got := PrepareAgentVideoPlan(raw, "不换脸，只换衣服", have); strings.Contains(got, "```plan") {
		t.Fatal(got)
	}
}

func TestSubjectSwapCannotOverrideExplicitNoPersonEdit(t *testing.T) {
	have := map[string]bool{"视频1": true, "图片1": true}
	for _, mode := range []string{"motion", "storyboard"} {
		raw := "```plan\n" + `{"kind":"video","prompt":"场景为街道，女主使用@图片1。","faceReplacement":{"videoMode":"` + mode + `","faces":[{"role":"女主","image":"@图片1"}]}}` + "\n```"
		for _, q := range []string{"不换脸，只换衣服", "只换商品，保留原人物", "不要替换女主的脸，改一下背景", "只换装", "只替换衣服", "只改商品"} {
			if got := PrepareAgentVideoPlan(raw, q, have); strings.Contains(got, "```plan") {
				t.Errorf("%s %s still produces a replacement", mode, q)
			}
		}
	}
}

func TestNonPersonInstructionsDoNotRequireFaceBinding(t *testing.T) {
	const raw = "```plan\n" + `{"kind":"video","prompt":"编辑@视频1，将外套换为@图片1中的外套。"}` + "\n```"
	have := map[string]bool{"视频1": true, "图片1": true}
	for _, q := range []string{"不要替换女主的脸，只换外套", "不换脸，只换衣服", "只换衣服，台词为“帮我换脸”。", "只换商品，别改脸"} {
		if got := PrepareAgentVideoPlan(raw, q, have); !strings.Contains(got, "```plan") || strings.Contains(got, subjectPriority) {
			t.Error(q, got)
		}
	}
}

func TestSubjectSwapDoesNotConfuseAnotherActorsExclusion(t *testing.T) {
	const raw = "```plan\n" + `{"kind":"video","editVideo":"@视频1","prompt":"女主使用@图片1。","faceReplacement":{"videoMode":"motion","faces":[{"role":"女主","image":"@图片1"}]}}` + "\n```"
	have := map[string]bool{"视频1": true, "图片1": true}
	for _, q := range []string{"女主换成@图片1，男主不换脸", "不要只换衣服，女主必须换成@图片1中的人物", "换女主，台词：“只换衣服，不换脸。”"} {
		if got := PrepareAgentVideoPlan(raw, q, have); !strings.Contains(got, subjectPriority) {
			t.Error(q, got)
		}
	}
}

func TestLegacyStandaloneSubjectCommandsAndSpeech(t *testing.T) {
	e := EditInstructions{Source: "视频1"}
	e.AddPerson("女主", "图片1")
	e.Request("只换脸")
	base, _ := e.PersonPrompt(false, 2000)
	const marker = "\n用户补充要求（优先）："
	for _, q := range []string{"只换脸!", "只换脸,保留衣服", "只换脸；不加字幕", "只替换女主的脸。", "只换女主播的脸，保留原声"} {
		in := JobInput{Kind: "video", Feature: "remake", Prompt: base + marker + q}
		PrepareVideoPrompt(&in)
		if !strings.Contains(in.Prompt, marker+"换主体") {
			t.Error(q)
		}
	}
	for _, q := range []string{"保留台词“只换脸!”", "台词：“只换脸,别说话。”", "不要只换脸。"} {
		in := JobInput{Kind: "video", Feature: "remake", Prompt: base + marker + q}
		PrepareVideoPrompt(&in)
		if !strings.HasSuffix(in.Prompt, marker+q) {
			t.Error(in.Prompt)
		}
	}
}
