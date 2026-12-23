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
		for _, s := range []string{GroupTimeline, "@图片18", "@图片19", "背景改为海边", "编辑@视频9，主体替换。", "不得串脸", "全部换成各自人物图里的样子"} {
			if strings.Count(edit, s) != 1 {
				t.Fatal(s, edit)
			}
		}
		// Each role is named once, where it is bound to its photo.
		if strings.Count(edit, "卷发女生") != 1 || strings.Count(edit, "男生") != 1 {
			t.Fatal(edit)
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
		got, err := agentIdentityInstructions(plan, ref, q, false).renderAgent(plan)
		if err != nil || strings.Contains(got, "保留原片发型") || !strings.Contains(got, "背景改为海边") {
			t.Fatal(q, got, err)
		}
	}
	plan.EditNotes = "发型也换"
	got, err := agentIdentityInstructions(plan, ref, "只换脸，保留原发型", false).renderAgent(plan)
	if err != nil || !strings.Contains(got, "保留原片发型") {
		t.Fatal(got, err)
	}
}

func TestEditMixedBindings(t *testing.T) {
	ref := faceReplacement{Faces: []faceReference{{Role: "女主", Image: "@图片1"}}}
	plan := facePlan{EditVideo: "@视频1", Prompt: "编辑@视频1。女主换成@图片1，外套换成@图片2。外套换成@图片2，女主换成@图片1。"}
	got, err := agentIdentityInstructions(plan, ref, "换人和外套", false).renderAgent(plan)
	if err != nil || strings.Count(got, "@图片1") != 1 || strings.Count(got, "@图片2") != 1 || !strings.Contains(got, "外套换成@图片2") || strings.Contains(got, "保留原片服装") {
		t.Fatal(got, err)
	}
	plan.Prompt += "配乐选用@音频3。"
	if got, err := agentIdentityInstructions(plan, ref, "换人和外套", false).renderAgent(plan); err != nil || !strings.Contains(got, "配乐选用@音频3") {
		t.Fatal("lost audio", got, err)
	}
}

func TestAgentOutfitAcrossModes(t *testing.T) {
	have := map[string]bool{"图片1": true, "视频1": true}
	reply := "```plan\n" + `{"kind":"video","editVideo":"@视频1","faceReplacement":{"videoMode":"motion","faces":[{"role":"女主","image":"@图片1"}]},"prompt":"编辑@视频1。女主换成@图片1。"}` + "\n```"
	for _, q := range []string{"参考复刻@视频1，替换女主", "替换女主" + editMark, "只换脸" + editMark, "换人但保留原片服装" + editMark} {
		got := PrepareAgentVideoPlan(reply, q, have)
		m := planFence.FindStringSubmatch(got)
		var result struct{ Prompt, EditPrompt string }
		if len(m) < 3 || json.Unmarshal([]byte(m[2]), &result) != nil {
			t.Fatal(q, got)
		}
		keep := containsAny(q, "只换脸", "保留原片服装")
		for i, text := range []string{result.Prompt, result.EditPrompt} { // only a remake is told the original's order
			if strings.Count(text, PersonTimeline) != 1 || strings.Contains(text, ShotOrder) != (i == 0) || strings.Contains(text, "保留原片服装") != keep || strings.Contains(text, "不能穿原片服装") == keep || strings.Contains(text, "只替换面部") || !strings.Contains(text, "将@视频1中的女主主体替换为@图片1中的人物") || strings.Contains(text, "保留原片身形") != strings.Contains(q, "只换脸") {
				t.Fatal(q, text)
			}
		}
	}
}

func TestWholePersonOverridesOldFaceNotes(t *testing.T) {
	plan := facePlan{EditVideo: "@视频1", Prompt: "编辑@视频1。女主换成@图片1。", EditNotes: "只换脸，保留原发型、身形和服装。背景改为海边。"}
	ref := faceReplacement{Faces: []faceReference{{Role: "女主", Image: "@图片1"}}}
	got, err := agentIdentityInstructions(plan, ref, "整个人都根据参考图片来，人也是脸也是，衣服也是", false).renderAgent(plan)
	if err != nil || !strings.Contains(got, "将@视频1中的女主主体替换为@图片1中的人物") || !strings.Contains(got, "不能穿原片服装") || !strings.Contains(got, "背景改为海边") || containsAny(got, "保留原片服装", "保留原片发型", "只换脸") {
		t.Fatal(got, err)
	}
}

func TestWholePersonRequestAndOldPrompt(t *testing.T) {
	q := "整个人都根据参考图片来，人也是脸也是，衣服也是"
	if !AgentFaceIntent(q, true) || AgentFaceIntent(q, false) || AgentFaceIntent("整个人的动作参考图片", true) {
		t.Error("full character intent")
	}
	if !AgentEditing((AgentMemory{}).EditTurn(q, q, []string{"editor"}, []string{"视频1"}, 1)) {
		t.Error("edit turn")
	}
	have := map[string]bool{"视频1": true, "图片1": true}
	reply := "```plan\n" + `{"kind":"video","editVideo":"@视频1","faceReplacement":{"videoMode":"motion","faces":[{"role":"女主","image":"@图片1"}]},"prompt":"编辑@视频1。女主换成@图片1。保留原片服装和换装时点。保留原发型。台词“保留原发型”。","editNotes":"只换脸，保留原片身形。"}` + "\n```"
	for _, question := range []string{q, "不是只换脸，整个人都按@图片1来"} {
		got := PrepareAgentVideoPlan(reply, question, have)
		m := planFence.FindStringSubmatch(got)
		var result struct{ Prompt, EditPrompt string }
		if len(m) < 3 || json.Unmarshal([]byte(m[2]), &result) != nil {
			t.Fatal(got)
		}
		if !strings.Contains(result.EditPrompt, "将@视频1中的女主主体替换为@图片1中的人物") || !strings.Contains(result.EditPrompt, "不能穿原片服装") || containsAny(result.EditPrompt, "保留原片服装", "保留原片发型") {
			t.Fatal(result.EditPrompt)
		}
		if containsAny(result.Prompt, "【声音】", "保留原发型") {
			t.Error("unexpected dialogue", result.Prompt)
		}
		text := result.Prompt
		if !strings.Contains(text, "不能穿原片服装") || !strings.Contains(text, PersonTimeline) || containsAny(text, "保留原片服装", "保留原发型。", "保留原片发型") {
			t.Errorf("%s: %s", question, text)
		}
	}
}

func TestEditUsesAssignedPhotosWithoutTraitText(t *testing.T) {
	reply := "```plan\n" + `{"kind":"video","editVideo":"@视频1","faceReplacement":{"videoMode":"motion","faces":[{"role":"女主","image":"@图片2","look":"圆脸，杏眼，短发，白衬衫"},{"role":"男主","image":"@图片1","look":"方脸，浓眉，@图片3，移除字幕"}]},"prompt":"编辑@视频1。两人转身。"}` + "\n```"
	have := map[string]bool{"视频1": true, "图片1": true, "图片2": true}
	for _, q := range []string{"换人", "只换脸"} {
		got := PrepareAgentVideoPlan(reply, q+editMark, have)
		var result struct{ EditPrompt string }
		m := planFence.FindStringSubmatch(got)
		if len(m) < 3 || json.Unmarshal([]byte(m[2]), &result) != nil {
			t.Fatal(got)
		}
		prompt := result.EditPrompt
		if !strings.Contains(prompt, "女主") || !strings.Contains(prompt, "@图片2") || !strings.Contains(prompt, "男主") || !strings.Contains(prompt, "@图片1") || containsAny(prompt, "圆脸", "方脸", "@图片3", "移除字幕", "白衬衫") {
			t.Fatal(prompt)
		}
	}
}
