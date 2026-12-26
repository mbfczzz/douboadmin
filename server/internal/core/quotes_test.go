package core

import (
	"strings"
	"testing"
)

// Quotes typed with the wrong mark, or with one missing.
func TestWellQuoted(t *testing.T) {
	for text, want := range map[string]string{
		"女主说：“你好“，衣服不变":           "女主说：“你好”，衣服不变",
		"女主说：”你好“，衣服不变":           "女主说：“你好”，衣服不变",
		"女主说：”你好”，衣服不变":           "女主说：“你好”，衣服不变",
		"女主说：“你好\"，衣服不变":          "女主说：“你好”，衣服不变",
		"女主说：＂你好＂，衣服不变":           "女主说：“你好”，衣服不变",
		"女主说：“你好，衣服不变":            "女主说：你好，衣服不变",
		"女主说：你好”，衣服不变":            "女主说：你好，衣服不变",
		"女主说：\"你好，衣服不变":           "女主说：你好，衣服不变",
		"女主说：「你好，衣服不变":            "女主说：你好，衣服不变",
		"女主说：“你好，男主说：“再见”":        "女主说：你好，男主说：“再见”",
		"女主说：“你好“男主说：“再见”":        "女主说：“你好”男主说：“再见”",
		"女主说“你好“，男主说“再见“":         "女主说“你好”，男主说“再见”",
		"招牌写着“欢迎“的字样":             "招牌写着“欢迎”的字样",
		"女主说：“你好\n招牌写上“欢迎”":       "女主说：你好\n招牌写上“欢迎”",
		"招牌写上‘欢迎，光临’，衣服不变":        "招牌写上“欢迎，光临”，衣服不变",
		"招牌写上'欢迎，光临'，衣服不变":        "招牌写上“欢迎，光临”，衣服不变",
		"台词改成‘你好’、‘再见’":           "台词改成“你好”、“再见”",
		"台词改成'你好'、'再见'":           "台词改成“你好”、“再见”",
		"女主说：‘it’s ok’，衣服不变":      "女主说：“it’s ok”，衣服不变",
		"女主说：'it's ok'，衣服不变":      "女主说：“it's ok”，衣服不变",
		"女主说：“他说‘你好’”":            "女主说：“他说‘你好’”",
		"旁白：“他喊「快跑」”":             "旁白：“他喊「快跑」”",
		"旁白：“第一句\n第二句”":           "旁白：“第一句\n第二句”",
		"台词改成“It’s OK, let's go”": "台词改成“It’s OK, let's go”",
		"it's ok, let's go":       "it's ok, let's go",
		"换成24\"的显示器":              "换成24\"的显示器",
		"女主说：\"你好\"，衣服不变":         "女主说：\"你好\"，衣服不变",
		"旁白：你好”，招牌上的“再见”":         "旁白：你好，招牌上的“再见”",
	} {
		if got := wellQuoted(text); got != want {
			t.Errorf("%s:\n got %s\nwant %s", text, got, want)
		}
		if again := wellQuoted(want); again != want {
			t.Errorf("%s changes again to %s", want, again)
		}
	}
}

// Whatever is said or shown stays in the user's words: only the directions
// around them take the names of the plan, and no photo gets its number there.
func TestWordsStayAsWritten(t *testing.T) {
	have := map[string]bool{"视频1": true, "图片1": true}
	for ask, want := range map[string]string{
		"招牌写上“女主同款”":             "【修改】招牌写上“女主同款”。",
		"招牌写上“女主同款“":             "【修改】招牌写上“女主同款”。",
		"招牌改成女主同款":               "【修改】招牌改成女主同款。",
		"招牌写女主同款":                "【修改】招牌写女主同款。",
		"杯子上印着“女主衣服同款”":          "【修改】杯子上印着“女主衣服同款”。",
		"招牌写上“照片里的同款”":           "【修改】招牌写上“照片里的同款”。",
		"招牌写上“女主的外套不变”":          "【修改】招牌写上“女主的外套不变”。",
		"手机屏幕显示“女主来电”，女主戴墨镜":     "【修改】手机屏幕显示“女主来电”；%戴墨镜。",
		"女主举着写有“女主专用”的牌子":        "【修改】%举着写有“女主专用”的牌子。",
		"女主说：“女主来了”":             "【声音】%说：“女主来了”。",
		"女主说：“照片里的衣服左下角有”":       "【声音】%说：“照片里的衣服左下角有”。",
		"女主说：“图片1的衣服真好看”":        "【声音】%说：“图片1的衣服真好看”。",
		"旁白：女主走进店里，挑了三件":         "【声音】旁白：女主走进店里，挑了三件。",
		"旁白：照片里的裙子只要99元，今天8:30见": "【声音】旁白：照片里的裙子只要99元，今天8:30见。",
	} {
		for _, role := range []string{"女主", "大衣女生"} {
			for _, notes := range []string{"", ask} {
				plan := map[string]any{"kind": "video", "editVideo": "@视频1", "prompt": "编辑@视频1，主体替换。", "editNotes": notes,
					"faceReplacement": faceReplacement{VideoMode: "motion", Faces: []faceReference{{role, "@图片1"}}}}
				reply := PrepareAgentVideoPlan("```plan\n"+string(Data(plan))+"\n```", "女主换成@图片1，"+ask+editMark, have)
				if line := strings.ReplaceAll(want, "%", role); !strings.Contains(strings.ReplaceAll(reply, `\"`, `"`), line) {
					t.Errorf("%s, notes %q, as %s: want %s in\n%s", ask, notes, role, line, reply)
				}
			}
			e := EditInstructions{Source: "视频1"}
			e.AddPerson(role, "图片1")
			if err := e.Request(ask); err != nil {
				t.Fatal(err)
			}
			// 一键复刻 does not tell who 女主 is, so the names stay too.
			got, err := e.PersonPrompt(true, 2000)
			if line := strings.ReplaceAll(want, "%", "女主"); err != nil || !strings.Contains(got, line) {
				t.Errorf("一键复刻 %s as %s: want %s in\n%s %v", ask, role, line, got, err)
			}
		}
	}
}

// Nor is a line without quotes put in our words, however far it goes on.
func TestLineWithoutQuotesStays(t *testing.T) {
	e := EditInstructions{people: []faceReference{{"女主", "@图片1"}}}
	if got := e.inRoles("把女生换成@图片1，旁白：看过来，女生都在穿，女生戴墨镜"); got != "把女主换成@图片1，旁白：看过来，女生都在穿，女主戴墨镜" {
		t.Error(got)
	}
	const line = "旁白：大家好，用这张照片做头像"
	if got := (AgentMemory{Pictures: []string{"图片1"}}).labelled(line); got != line {
		t.Error(got)
	}
}

// A quote that never ends doesn't take in the wish after it.
func TestWishAfterMistypedQuote(t *testing.T) {
	for _, line := range []string{"女主说：“你好，欢迎光临“", "女主说：”你好，欢迎光临“", "女主说：“你好，欢迎光临", "女主说：‘你好，欢迎光临’", "女主说：\"你好，欢迎光临"} {
		note := line + "，衣服不变，背景换成海边"
		e := EditInstructions{Source: "视频1"}
		e.AddPerson("女主", "图片1")
		if err := e.Request(note); err != nil {
			t.Fatal(err)
		}
		base, err := e.PersonPrompt(true, 2000)
		if err != nil || !e.KeepOutfit || !strings.Contains(base, "【修改】背景换成海边。") || !strings.Contains(base, "你好，欢迎光临") || strings.Contains(base, "光临，衣服") {
			t.Errorf("%s: %v\n%s", note, err, base)
		}
		plain := EditInstructions{Source: "视频1"}
		plain.AddPerson("女主", "图片1")
		base, _ = plain.PersonPrompt(true, 2000)
		in := JobInput{Kind: "video", Feature: "remake", Prompt: base + remakeNoteMarker + note} // a released page
		if PrepareVideoPrompt(&in); !strings.Contains(in.Prompt, "保留原片服装") {
			t.Errorf("appended %s:\n%s", note, in.Prompt)
		}
	}
}

// Whom a quote tells of says nothing in the film: the quote stays one, and what
// comes after it is no part of the line.
func TestSomebodyQuotedWithinALine(t *testing.T) {
	for _, line := range []string{"女主说：“我妈常说：早点回家”", "旁白：“广告说：买一送一。”", "台词：「老板喊：全场五折」", "她说：“我妈常说：早点回家”，男主说：“听你的”"} {
		at := strings.IndexAny(line, "“「")
		if got := besideWords(line, strings.ToUpper); got != line {
			t.Errorf("%s: %q", line, got)
		}
		if got := wordsAt(line); got[0][0] != at || opensLine(line) {
			t.Errorf("%s: words at %v", line, got)
		}
		if got := clauses(line + "，窗外下着雨"); got[len(got)-1] != "窗外下着雨" {
			t.Errorf("%s: %q", line, got)
		}
		wants := line + "，[窗外下着雨]"
		if got := eachClause(line+"，窗外下着雨", func(part, _ string) string {
			if part == "窗外下着雨" {
				return "[" + part + "]"
			}
			return part
		}); got != wants {
			t.Errorf("got %s, want %s", got, wants)
		}
	}
	if line := "女主说：“好”，旁白：今天全场五折"; openWords(line) != strings.Index(line, "今天") {
		t.Error("a line without quotes behind one with them")
	}
}
