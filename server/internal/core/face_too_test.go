package core

import (
	"slices"
	"strings"
	"testing"
)

// swapRoutes is the prompts of a swap of the woman with something said of it:
// in the message with the swap, in the next one, with a 一键复刻 and in the
// note a released page appends, each as a remake and as an edit.
func swapRoutes(t *testing.T, said string) map[string][2]string {
	t.Helper()
	out := map[string][2]string{}
	for _, noted := range []string{"", said} {
		m := seenPeople()
		ref, edit := turnPlan(t, &m, "女主换成@图片1，"+said+editMark, shortPlan, noted, people("女主1")...)
		out["at once"+noted] = [2]string{ref, edit}
		m = seenPeople()
		turnPlan(t, &m, "女主换成@图片1"+editMark, shortPlan, "", people("女主1")...)
		ref, edit = turnPlan(t, &m, said+editMark, shortPlan, noted, people("女主1")...)
		out["later"+noted] = [2]string{ref, edit}
	}
	e := EditInstructions{Source: "视频1", people: people("女主1")}
	in := JobInput{Kind: "video", Feature: "remake"}
	in.Prompt, _ = e.PersonPrompt(true, 2000)
	in.Prompt += remakeNoteMarker + said
	if err := CheckReplacementPhotos(in.Prompt, []string{"p1"}); err != nil {
		t.Error(said, err)
	}
	PrepareVideoPrompt(&in)
	base, _, _ := strings.Cut(in.Prompt, remakeNoteMarker)
	if err := e.Request(said); err != nil {
		t.Error(said, err)
	}
	ref, _ := e.PersonPrompt(true, 2000)
	edit, _ := e.PersonPrompt(false, 2000)
	out["one-click"], out["released"] = [2]string{ref, edit}, [2]string{base, base}
	return out
}

// "一定要换脸" beside a swap, or "没换脸" of its last result, never keeps the
// original's clothes, hair and build. Only "只换脸" does.
func TestStressedFaceKeepsTheWholeSwap(t *testing.T) {
	for _, q := range strings.Split("一定要换脸|必须换脸，换脸是重点|记得换脸|别忘了换脸|主要是换脸|每个镜头都要换脸|人脸替换要像|脸一定要换掉|没换脸|上次没换脸，这次一定要换脸|只换了衣服没换脸|"+
		"换脸没成功，再来一次|不能只换衣服不换脸|不能只换衣服，不换脸|光换衣服不换脸可不行|不能只换脸不换衣服|换脸，换衣服，换发型|女主一定要换脸", "|") {
		for route, texts := range swapRoutes(t, q) {
			for _, text := range texts {
				if !strings.Contains(text, "整套穿着和配饰全部换成") || strings.Contains(text, "保留原片") || route != "released" && len(asksFor(text)) > 0 {
					t.Error(route, q, text)
				}
			}
		}
	}
	for _, q := range strings.Split("只换脸|换脸就行|只换脸，其他不变|换脸，衣服不变", "|") {
		for route, texts := range swapRoutes(t, q) {
			for _, text := range texts {
				if !strings.Contains(text, "保留原片服装") || !strings.Contains(text, "保留原片发型") {
					t.Error(route, q, text)
				}
			}
		}
	}
}

func TestStressedFaceOfOneOfSeveral(t *testing.T) {
	for q, kept := range map[string]string{
		"女主换成@图片1，男主换成@图片2，都要换脸":    "",
		"女主换成@图片1，男主换成@图片2，女主一定要换脸": "",
		"女主换成@图片1，男主换成@图片2，女主只换脸":   "女主保留原片发型、身形、服装",
		"女主换脸用@图片1，男主换成@图片2":        "女主保留原片发型、身形、服装",
	} {
		m := seenPeople()
		ref, edit := turnPlan(t, &m, q+editMark, shortPlan, "", people("女主1 男主2")...)
		for _, text := range []string{ref, edit} {
			if kept == "" && strings.Contains(text, "保留原片") || !strings.Contains(text, kept) {
				t.Error(q, text)
			}
		}
	}
}

func TestHalfASwapIsWarnedOf(t *testing.T) {
	for text, want := range map[string]string{
		"女主换成图片1，不能只换衣服不换脸":     "女主换成图片1，不能只换衣服",
		"别只换衣服，脸不换" + editMark:  "别只换衣服" + editMark,
		"不能只换女主不换男主":            "不能只换女主",
		"只换衣服不换脸可不行，背景换成海边":     "不要只换衣服，背景换成海边",
		"只换衣服不换脸":               "只换衣服，不换脸",
		"台词：“不能只换衣服不换脸”":        "台词：“不能只换衣服不换脸”",
		"旁白：不能只换衣服，不换脸":         "旁白：不能只换衣服，不换脸",
		"不要只换女主，男主也换成图片2":       "不要只换女主，男主也换成图片2",
		"只换脸，衣服不换":              "只换脸，衣服不换",
		"把招牌改成“只换衣服不换脸”，背景换成海边": "把招牌改成“只换衣服不换脸”，背景换成海边",
	} {
		if got := bothToo(text); got != want {
			t.Errorf("%s: %s", text, got)
		}
	}
	// Without a warning it is a wish to keep the person.
	e := EditInstructions{Source: "视频1", people: people("女主1")}
	base, _ := e.PersonPrompt(true, 2000)
	if e.Request("只换衣服不换脸") == nil || CheckReplacementPhotos(base+remakeNoteMarker+"只换衣服不换脸", []string{"p1"}) == nil {
		t.Error("the face goes though the user keeps it")
	}
	if got := PrepareAgentVideoPlan(portraitCard("", people("女主1")...), "女主换成@图片1，只换衣服不换脸"+editMark, map[string]bool{"视频1": true, "图片1": true}); planFence.MatchString(got) {
		t.Error(got)
	}
}

// What went wrong last time is no wish for this one.
func TestLastResultIsNoDirection(t *testing.T) {
	base, _ := EditInstructions{Source: "视频1", people: people("女主1")}.PersonPrompt(true, 2000)
	for note, want := range map[string]string{
		"上次没换脸，这次一定要换脸": remakeNoteMarker + "这次一定要换脸",
		"没换脸":         "",
		"背景换成海边，脸没换":  remakeNoteMarker + "背景换成海边",
		"旁白：“没换脸，别怕”": remakeNoteMarker + "旁白：“没换脸，别怕”",
	} {
		if got := normalizeSubjectNote(base + remakeNoteMarker + note); !strings.HasSuffix(got, "。"+want) && !strings.HasSuffix(got, want) || want == "" && strings.Contains(got, "用户补充") {
			t.Error(note, got)
		}
	}
	for _, q := range strings.Split("脸崩了|脸糊了|手变形了|手指多了一根|眼睛怪怪的|后面变回去了|后半段变回原来的人了|女主变丑了|背景变了|嘴型对不上|只换了衣服|远景看不清脸|女主的脸一直在变|重新生成|再来一次|重做|优化一下|好的|就这样|只要女主", "|") {
		m := seenPeople()
		turnPlan(t, &m, "女主换成@图片1"+editMark, shortPlan, "", people("女主1")...)
		_, edit := turnPlan(t, &m, q+editMark, shortPlan, q, people("女主1")...)
		if asks := asksFor(edit); len(asks) > 0 {
			t.Error(q, asks)
		}
	}
	for _, wish := range []string{"背景变成海边", "头发变长一点", "表情崩溃一点", "背景要模糊", "多一点笑容", "少一点动作"} {
		if complains(wish) {
			t.Error(wish)
		}
	}
	if !slices.Equal(clauses("背景变了，换成海边"), []string{"背景变了", "换成海边"}) {
		t.Error("clauses")
	}
}
