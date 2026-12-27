package core

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"
)

// Person swaps follow the Seedance templates (B to remake, C to edit) and
// still start with the source sentence older mini-programs switch by.
func TestPersonSwapFollowsTheTemplates(t *testing.T) {
	e := EditInstructions{Source: "视频1", KeepHair: true, Notes: []string{"男顾客保持原样", "静音"}}
	e.AddPerson("女主", "图片2")
	ref, _ := e.PersonPrompt(true, 0)
	edit, _ := e.PersonPrompt(false, 0)
	order := func(text string, rows ...string) {
		at := 0
		for _, row := range rows {
			i := strings.Index(text[at:], "\n"+row)
			if i < 0 {
				t.Fatal(row, text)
			}
			at += i + 1
		}
	}
	if !strings.HasPrefix(ref, "参考@视频1的场景、镜头顺序、运镜、构图与节奏复刻成片，不参考其中被替换人物的长相和服装。") || !strings.HasPrefix(edit, "编辑@视频1，主体替换。") {
		t.Fatal(ref, edit)
	}
	// The swap and all it changes first; only a remake is told what stays.
	order(ref, "【主体】", "【约束】脸型", "【素材分工】", "【动作】", "【声音】静音。", "【重申】女主"+PersonTimeline)
	order(edit, "【主体】", "【修改】脸型", "【素材分工】", "【约束】", "【声音】静音。", "【重申】女主"+PersonTimeline)
	for _, text := range []string{ref, edit} {
		// Hair kept: the picture decides the face and figure, not the hair.
		if !strings.Contains(text, photoFace+"、身形、整套穿着和配饰全部换成人物图里的样子。") || !strings.Contains(text, "保留原片发型") || !strings.Contains(text, "男顾客保持原样") ||
			strings.Contains(text, "@视频1中的原人物") || strings.Contains(text, "保留原声") || strings.Contains(text, "字幕") {
			t.Fatal(text)
		}
	}
	// A colloquial face request still binds the subject, with styling kept.
	f := EditInstructions{Source: "视频1"}
	f.AddPerson("女主", "图片2")
	f.Request("只换脸")
	ref, _ = f.PersonPrompt(true, 0)
	edit, _ = f.PersonPrompt(false, 0)
	if !strings.Contains(ref, "不参考其中被替换人物的长相。") || strings.Contains(ref+edit, "体型") || !strings.Contains(edit, photoFace+"全部换成人物图里的样子。") ||
		!strings.Contains(edit, "将@视频1中的女主主体替换为@图片2中的人物") || !strings.Contains(ref, "保留原片服装") || strings.Contains(ref, "【声音】") {
		t.Fatal(ref, edit)
	}
}

// The caption line stays last, where clients add or take it away; a short
// limit (with room for that line) falls back to the compact form.
func TestPersonTemplateCaptionsAndLimits(t *testing.T) {
	e := EditInstructions{Source: "视频1", NoCaptions: true, Dialogue: "“你好”"}
	e.AddPerson("女主", "图片1")
	got, _ := e.PersonPrompt(true, 0)
	if !strings.HasSuffix(got, "\n【重申】女主"+PersonTimeline+"\n"+removeCaptionLine) || !strings.Contains(got, "\n【声音】台词：“你好”\n") {
		t.Fatal(got)
	}
	e.NoCaptions = false
	full, _ := e.PersonPrompt(true, 0)
	room := utf8.RuneCountInString(full) + 1 + utf8.RuneCountInString(removeCaptionLine)
	if same, _ := e.PersonPrompt(true, room); same != full {
		t.Fatal(same)
	}
	short, err := e.PersonPrompt(true, room-1)
	if err != nil || strings.Contains(short, "【约束】") || !strings.Contains(short, "【主体】") || !strings.HasPrefix(short, "参考@视频1的") || !strings.Contains(short, "女主主体替换为@图片1") || !strings.Contains(short, "台词：“你好”") {
		t.Fatal(short, err)
	}
}

// Our own draft fed back (the next turn): the kept people, sound and
// further directions come back from their rows, nothing accumulates.
func TestPersonTemplateReadsItsOwnRows(t *testing.T) {
	have := map[string]bool{"视频1": true, "图片1": true, "音频1": true}
	q := "把@视频1的女主换成@图片1，男顾客保持原样，静音" + editMark // silence is the user's to ask for: the model's note alone decides nothing, and with their own music only the original's sound goes
	body := `{"kind":"video","editVideo":"@视频1","editNotes":"背景改为海边，静音","prompt":"编辑@视频1。女主换成@图片1。配乐选用@音频1。","faceReplacement":{"videoMode":"motion","faces":[{"role":"女主","image":"@图片1"}]}}`
	got := PrepareAgentVideoPlan("```plan\n"+body+"\n```", q, have)
	for i := 0; i < 2; i++ {
		var plan struct{ Prompt, EditPrompt string }
		block := planFence.FindStringSubmatch(got)
		if len(block) < 3 || json.Unmarshal([]byte(block[2]), &plan) != nil {
			t.Fatal(got)
		}
		for _, s := range []string{plan.Prompt, plan.EditPrompt} {
			for _, want := range []string{"男顾客保持原样", "背景改为海边", "去掉原声；配乐选用@音频1", "【约束】", "【声音】", PersonTimeline} {
				if strings.Count(s, want) != 1 {
					t.Fatalf("round %d: %s: %s", i, want, s)
				}
			}
		}
		if again := PrepareAgentVideoPlan(got, strings.Replace(q, "，男顾客保持原样", "", 1), have); again != got {
			t.Fatal("next turn changed the draft", again)
		}
	}
}

func TestSubjectPriorityRecognizesOldAndNewPlans(t *testing.T) {
	e := EditInstructions{Source: "视频3", KeepOutfit: true, Notes: []string{"男主保持原样"}}
	e.AddPerson("女主", "图片2")
	newPrompt, err := e.PersonPrompt(true, 0)
	if err != nil {
		t.Fatal(err)
	}
	oldPrompt := "参考@视频3的镜头顺序。\n【约束】全片女主必须且只能使用@图片2中的人物。保留原片服装，不得融合原脸。"
	card := "```plan\n" + `{"kind":"video","editVideo":"@视频3","prompt":"女主使用@图片2。","faceReplacement":{"videoMode":"motion","faces":[{"role":"女主","image":"@图片2"}]}}` + "\n```"
	for _, prompt := range []string{oldPrompt, newPrompt} {
		m := AgentMemory{Brief: "外套照旧", Draft: MemoryWork{JobID: "old", Edit: "视频3", Kind: "video", Prompt: prompt}}
		r := m.PlanReviewFor(reviewInputJob("继续替换人物"), card)
		if r == nil || r.scopeHint("keepOutfit", "外套照旧") != "保留原片服装" {
			t.Fatal(prompt)
		}
	}
	for _, around := range keptBetween {
		if kept := draftKept(around[0] + "男主保持原样。" + around[1]); len(kept) != 1 || kept[0] != "男主保持原样" {
			t.Fatal(around, kept)
		}
	}
}
