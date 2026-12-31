package core

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestFaceBindingConsistencyAcrossDrafts(t *testing.T) {
	have := map[string]bool{"视频4": true, "图片5": true, "图片6": true}
	const faces = `"faceReplacement":{"videoMode":"motion","faces":[{"role":"女生","image":"@图片5","look":"圆脸，杏眼，栗色长发"},{"role":"男生","image":"@图片6","look":"方脸，浓眉"}]}`
	run := func(question, prompt, scene string) string {
		body := `{"kind":"video","editVideo":"@视频4","prompt":"` + prompt + `","shots":[{"scene":"` + scene + `"}],` + faces + `}`
		return PrepareAgentVideoPlan("```plan\n"+body+"\n```", question+editMark, have)
	}
	q := "把@视频4里的女生换成@图片5，男生换成@图片6"
	good := "编辑@视频4。女生换成@图片5，男生换成@图片6。"
	for _, got := range []string{run(q, "女生替换为@图片6，男生换成@图片5。", ""), run(q, good, "女生的脸参考@图片6")} {
		if strings.Contains(got, "```plan") {
			t.Error("accepted conflicting face binding")
		}
	}
	// the two the wrong way round are put right
	if got := run("女生换成@图片6，男生换成@图片5", good, ""); !strings.Contains(got, "女生主体替换为@图片6") || !strings.Contains(got, "男生主体替换为@图片5") || strings.Contains(got, "女生主体替换为@图片5") {
		t.Error(got)
	}
	got := run(q, good+"台词“女生换成@图片6”。", "女生走进咖啡馆，男生跟上。")
	m := planFence.FindStringSubmatch(got)
	var result struct{ Prompt, EditPrompt string }
	if len(m) < 3 || json.Unmarshal([]byte(m[2]), &result) != nil {
		t.Fatal(got)
	}
	for _, text := range []string{result.Prompt, result.EditPrompt} {
		if !strings.Contains(text, "女生主体替换为@图片5") || !strings.Contains(text, "男生主体替换为@图片6") || containsAny(text, "圆脸", "浓眉") {
			t.Error("incorrect bindings", text)
		}
	}
}

func TestReplacementDropsCarriedOverAppearance(t *testing.T) {
	have := map[string]bool{"视频4": true, "图片5": true}
	q := "我需要将@视频4中的人物替换为@图片5"
	body := `{"kind":"video","prompt":"编辑@视频4。保留原片发型与发际线。保留原片服装和换装时点。` + FullTimeline + `女生转身。","editNotes":"保留原发型，保留原片服装，背景改为海边","faceReplacement":{"videoMode":"motion","faces":[{"role":"女生","image":"@图片5"}]}}`
	got := PrepareAgentVideoPlan("```plan\n"+body+"\n```", q+editMark, have)
	m := planFence.FindStringSubmatch(got)
	var p struct{ Prompt, EditPrompt string }
	if len(m) < 3 || json.Unmarshal([]byte(m[2]), &p) != nil {
		t.Fatal(got)
	}
	if strings.Count(p.Prompt, PersonTimeline) != 1 || !strings.Contains(p.Prompt, "不能穿原片服装") || !strings.Contains(p.EditPrompt, "不能穿原片服装") || !strings.Contains(p.EditPrompt, "背景改为海边") || containsAny(p.Prompt+p.EditPrompt, "保留原片发型", "保留原片服装") {
		t.Error(p)
	}
}

func TestFaceAssignmentsDistinguishWardrobeAndOverlappingRoles(t *testing.T) {
	ref := faceReplacement{Faces: []faceReference{{Role: "女生", Image: "@图片5"}, {Role: "眼镜女生", Image: "@图片6"}}}
	plan := facePlan{Prompt: "眼镜女生换成@图片6，女生换成@图片5。女生参考@图片7的外套。"}
	if issue := checkMotionBindings("", plan, ref); issue != "" {
		t.Fatal(issue)
	}
	ref.Faces = ref.Faces[:1]
	if issue := checkMotionBindings("将@视频4中的人物替换为@图片6", facePlan{}, ref); issue == "" {
		t.Fatal("ignored explicit assignment")
	}
}

func TestReferenceRulesDoNotAccumulate(t *testing.T) {
	q := "把女主换成@图片1，台词改成“保留原片服装”" + editMark
	have := map[string]bool{"视频1": true, "图片1": true}
	reply := "```plan\n" + `{"kind":"video","editVideo":"@视频1","prompt":"编辑@视频1。女主推开门。台词“保留原片服装”。","faceReplacement":{"videoMode":"motion","faces":[{"role":"女主","image":"@图片1","look":"圆脸，短发"}]}}` + "\n```"
	for i := 0; i < 3; i++ {
		reply = PrepareAgentVideoPlan(reply, q, have)
		m := planFence.FindStringSubmatch(reply)
		var result struct{ Prompt, EditPrompt string }
		if len(m) < 3 || json.Unmarshal([]byte(m[2]), &result) != nil {
			t.Fatal(reply)
		}
		for _, s := range []string{PersonTimeline, "将@视频1中的女主主体替换为@图片1中的人物", "不能穿原片服装", "台词：“保留原片服装”"} {
			if strings.Count(result.Prompt, s) != 1 {
				t.Fatalf("round %d: %s: %s", i, s, result.Prompt)
			}
		}
		if strings.Contains(result.EditPrompt, "女主推开门") || !strings.Contains(result.EditPrompt, PersonTimeline) || containsAny(result.Prompt, "圆脸", "【人脸参考】") {
			t.Fatal(result.EditPrompt)
		}
	}
}

func TestPersonTemplateDoesNotRebuildTheLongPlan(t *testing.T) {
	long := strings.Repeat("【人脸参考】女主在每次出镜时只用@图片5，柳眉细长。", 2) + strings.Repeat("镜头1：餐厅里酒杯特写，镜头跟随女主的动作。", 55)
	body := `{"kind":"video","editVideo":"@视频4","editNotes":"镜头推近，背景改为海边","prompt":"编辑@视频4。` + long + `台词：“第一句”。","faceReplacement":{"videoMode":"motion","faces":[{"role":"女主","image":"@图片5","look":"柳眉细长"}]},"shots":[{"time":"0-5秒","scene":"酒杯特写","line":"第一句"},{"time":"5-10秒","scene":"重新坐下","line":"第二句"}]}`
	for _, q := range []string{"完整复刻，把@视频4的女主换成@图片5", "把@视频4的女主换成@图片5，保留台词"} {
		reply := PrepareAgentVideoPlan("```plan\n"+body+"\n```", q+editMark, map[string]bool{"视频4": true, "图片5": true})
		if !strings.Contains(reply, RemakeOriginalAudio) || containsAny(reply, "第一句", "第二句", "【声音】") {
			t.Fatal(reply)
		}
	}
	got := PrepareAgentVideoPlan("```plan\n"+body+"\n```", "把@视频4的女主换成@图片5，台词改成“第一句”“第二句”"+editMark, map[string]bool{"视频4": true, "图片5": true})
	again := PrepareAgentVideoPlan(got, "把@视频4的女主换成@图片5，台词改成“第一句”“第二句”"+editMark, map[string]bool{"视频4": true, "图片5": true})
	if again != got {
		t.Fatal("repeated turn lost directions or dialogue", again)
	}
	block := planFence.FindStringSubmatch(got)
	var result struct {
		Prompt, EditPrompt string
		Shots              []any
		Duration           int
	}
	if len(block) < 3 || json.Unmarshal([]byte(block[2]), &result) != nil || result.Duration != 10 || len(result.Shots) != 0 {
		t.Fatal(got)
	}
	if !strings.HasPrefix(result.Prompt, "参考@视频4的镜头顺序") || !strings.HasPrefix(result.EditPrompt, "编辑@视频4") {
		t.Fatal(got)
	}
	for _, s := range []string{result.Prompt, result.EditPrompt} {
		if len([]rune(s)) > 400 || containsAny(s, "柳眉", "酒杯", "分镜", "人脸参考", "镜头1") || !strings.Contains(s, "\n【约束】") || !strings.Contains(s, "\n【声音】台词：“第一句”；“第二句”") {
			t.Fatal(s)
		}
		for _, want := range []string{"女主主体替换为@图片5", PersonTimeline, "镜头推近", "背景改为海边", "“第一句”；“第二句”"} {
			if strings.Count(s, want) != 1 {
				t.Fatal(want, s)
			}
		}
		t.Log(s)
	}
}
