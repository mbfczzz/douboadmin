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
	if !strings.HasPrefix(ref, "参考@视频1的镜头顺序、运镜、构图与节奏复刻成片，不参考其中被替换人物的长相和服装。") {
		t.Fatal(ref)
	}
	order(ref, "【约束】", "【动作】", "【声音】静音。", "【重申】"+PersonTimeline)
	if !strings.HasPrefix(edit, "编辑@视频1，保留原片的") {
		t.Fatal(edit)
	}
	order(edit, "【约束】", "【位置】全片中每次出镜的女主。", "【修改】", "【声音】静音。", "【重申】")
	for _, text := range []string{ref, edit} {
		// Hair kept: the picture decides the face and figure, not the hair.
		if !strings.Contains(text, "身形、服装款式、颜色及配饰以对应图中可见细节为准") || strings.Contains(text, "发型、身形") || !strings.Contains(text, "保留原片发型") || !strings.Contains(text, "男顾客保持原样") ||
			strings.Contains(text, "@视频1中的原人物") || strings.Contains(text, "保留原声") || strings.Contains(text, "字幕") {
			t.Fatal(text)
		}
	}
	// Only the face: the original's figure and clothes stay.
	f := EditInstructions{Source: "视频1", FaceOnly: true, KeepHair: true}
	f.AddPerson("女主", "图片2")
	ref, _ = f.PersonPrompt(true, 0)
	edit, _ = f.PersonPrompt(false, 0)
	if !strings.Contains(ref, "不参考其中人物的五官。") || strings.Contains(ref+edit, "体型") || !strings.Contains(edit, "【位置】全片中女主的面部。") ||
		!strings.Contains(edit, "女主只替换面部，五官以@图片2为准") || !strings.Contains(ref, "保留原片服装") || !strings.Contains(ref, "【声音】沿用@视频1的原声。") {
		t.Fatal(ref, edit)
	}
}

// The caption line stays last, where clients add or take it away; a short
// limit (with room for that line) falls back to the compact form.
func TestPersonTemplateCaptionsAndLimits(t *testing.T) {
	e := EditInstructions{Source: "视频1", NoCaptions: true, Dialogue: "“你好”"}
	e.AddPerson("女主", "图片1")
	got, _ := e.PersonPrompt(true, 0)
	if !strings.HasSuffix(got, "\n【重申】"+PersonTimeline+"\n"+removeCaptionLine) || !strings.Contains(got, "\n【声音】台词：“你好”\n") {
		t.Fatal(got)
	}
	e.NoCaptions = false
	full, _ := e.PersonPrompt(true, 0)
	room := utf8.RuneCountInString(full) + 1 + utf8.RuneCountInString(removeCaptionLine)
	if same, _ := e.PersonPrompt(true, room); same != full {
		t.Fatal(same)
	}
	short, err := e.PersonPrompt(true, room-1)
	if err != nil || strings.Contains(short, "【") || !strings.HasPrefix(short, "参考@视频1的") || !strings.Contains(short, "女主必须且只能使用@图片1") || !strings.Contains(short, "台词：“你好”") {
		t.Fatal(short, err)
	}
}

// Our own draft fed back (the next turn): the kept people, sound and
// further directions come back from their rows, nothing accumulates.
func TestPersonTemplateReadsItsOwnRows(t *testing.T) {
	have := map[string]bool{"视频1": true, "图片1": true, "音频1": true}
	q := "把@视频1的女主换成@图片1，男顾客保持原样" + editMark
	body := `{"kind":"video","editVideo":"@视频1","editNotes":"背景改为海边，静音","prompt":"编辑@视频1。女主换成@图片1。配乐选用@音频1。","faceReplacement":{"videoMode":"motion","faces":[{"role":"女主","image":"@图片1"}]}}`
	got := PrepareAgentVideoPlan("```plan\n"+body+"\n```", q, have)
	for i := 0; i < 2; i++ {
		var plan struct{ Prompt, EditPrompt string }
		block := planFence.FindStringSubmatch(got)
		if len(block) < 3 || json.Unmarshal([]byte(block[2]), &plan) != nil {
			t.Fatal(got)
		}
		for _, s := range []string{plan.Prompt, plan.EditPrompt} {
			for _, want := range []string{"男顾客保持原样", "背景改为海边", "静音", "配乐选用@音频1", "【约束】", "【声音】", PersonTimeline} {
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
