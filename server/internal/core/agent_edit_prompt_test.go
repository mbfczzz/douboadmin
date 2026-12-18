package core

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestAgentIdentityTimeline(t *testing.T) {
	have := map[string]bool{"视频9": true, "图片18": true, "图片19": true}
	reply := "```plan\n" + `{"kind":"video","editVideo":"@视频9","faceReplacement":{"videoMode":"motion","faces":[{"role":"卷发女生","image":"@图片18"},{"role":"男生","image":"@图片19"}]},"prompt":"编辑@视频9。保留原发型。【人脸参考】卷发女生对应@图片18，男生对应@图片19。","editPrompt":"错误绑定","editNotes":"背景改为海边。背景改为海边。","shots":[{"time":"0–7秒","scene":"两人走开"},{"time":"10–13秒","scene":"两人回来"}]}` + "\n```"
	for _, only := range []bool{false, true} {
		question := "替换@视频9里两个人，背景改为海边" + editMark
		if only {
			question += "，只换脸，移除字幕"
		}
		got := PrepareAgentVideoPlan(reply, question, have)
		m := planFence.FindStringSubmatch(got)
		var result struct{ Prompt, EditPrompt string }
		if len(m) < 3 || json.Unmarshal([]byte(m[2]), &result) != nil || !strings.Contains(result.Prompt, "卷发女生") {
			t.Fatal(got)
		}
		edit := result.EditPrompt
		for _, s := range []string{FullTimeline, "将卷发女生替换为@图片18", "将男生替换为@图片19", "背景改为海边", "@视频9", "禁止串脸"} {
			if strings.Count(edit, s) != 1 {
				t.Fatal(s, edit)
			}
		}
		if containsAny(edit, "错误绑定", "0–7秒", "【人脸参考】", "两人走开") || strings.Contains(edit, "保留原片发型") != only || strings.Contains(edit, "字幕") != only {
			t.Fatal(edit)
		}
		input := JobInput{Kind: "video", Prompt: edit}
		PrepareVideoPrompt(&input)
		if input.Prompt != edit {
			t.Fatal(input.Prompt)
		}
	}
}

func TestEditNotesDoNotOverrideUser(t *testing.T) {
	ref := faceReplacement{Faces: []faceReference{{Role: "女主", Image: "@图片1"}}}
	plan := facePlan{EditVideo: "@视频1", Prompt: "编辑@视频1。女主换成@图片1。", EditNotes: "保留原发型，背景改为海边。"}
	for _, q := range []string{"连发型一起换", "不要只换脸，发型也换", "不要保留原发型"} {
		got, err := agentIdentityEdit(plan, ref, q, false)
		if err != nil || strings.Contains(got, "保留原片发型") || !strings.Contains(got, "背景改为海边") {
			t.Fatal(q, got, err)
		}
	}
	plan.EditNotes = "发型也换"
	got, err := agentIdentityEdit(plan, ref, "只换脸，保留原发型", false)
	if err != nil || !strings.Contains(got, "保留原片发型") {
		t.Fatal(got, err)
	}
}

func TestEditMixedBindings(t *testing.T) {
	ref := faceReplacement{Faces: []faceReference{{Role: "女主", Image: "@图片1"}}}
	plan := facePlan{EditVideo: "@视频1", Prompt: "编辑@视频1。女主换成@图片1，外套换成@图片2。外套换成@图片2，女主换成@图片1。"}
	got, err := agentIdentityEdit(plan, ref, "换人和外套", false)
	if err != nil || strings.Count(got, "@图片1") != 1 || strings.Count(got, "@图片2") != 1 || !strings.Contains(got, "外套换成@图片2") || strings.Contains(got, "保留原片服装") {
		t.Fatal(got, err)
	}
	plan.Prompt += "配乐选用@音频3。"
	if got, err := agentIdentityEdit(plan, ref, "换人和外套", false); err != nil || got != "" {
		t.Fatal("lost audio", got, err)
	}
}
