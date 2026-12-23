package core

import (
	"slices"
	"strings"
	"testing"
)

func list(text string) []string { return strings.Split(text, "|") }

func TestWishOnAThingInAPhoto(t *testing.T) {
	one := EditInstructions{people: []faceReference{{"女主", "@图片1"}}}
	two := EditInstructions{people: []faceReference{{"女主", "@图片1"}, {"男主", "@图片2"}}}
	for _, line := range list("背景也用图片1的|场景换成图片1里的场景|连图片1的背景一起换|姿势和图片1一样|用图片1做背景|背景：图片1|人物和背景都换成图片1|整体色调跟图片1一样|妆容按图片1来|背景用照片里的|" +
		"图片1里的包也要|把图片1里的狗也加进去|手里拿图片1里的包|坐在图片1里的沙发上|图片1手里的包也要|图片1旁边的狗也要入镜|照片里的包也带上|帽子也用图片1的|手表也要图片1的|图片1的项链也要戴上|穿图片1的外套|杯子用图片1里的|" +
		"不要图片1里的狗|图片1里的文字去掉|不要图片1的滤镜|别忘了图片1里的包要拿着") {
		if !one.photoWish(line) {
			t.Errorf("not a wish: %s", line)
		}
	}
	for _, line := range list("女主换成图片1|图片1是女主|穿图片1的衣服|发型按图片1来|用图片1的脸|不要图片1的背景|背景不要用图片1的|图片1的姿势不要|其他都按图片1|都用图片1的|这次用图片1的|换成图片1的样子|从头到脚都换成图片1|整个人换成图片1|" +
		"店长换成图片1|把新娘换成图片1里的人|老板娘：图片1|收银员是图片1|老奶奶用图片1|图片1里的人物要更清晰|图片1的清晰度不够|背景里的女生换成图片1|第一个镜头的女主换成图片1|背景没换成图片1的|背景能用图片1的吗|手里拿着包|背景换成图片3|截图里的字去掉|旁白说：“用图片1的背景”") {
		if one.photoWish(line) {
			t.Errorf("read as a wish: %s", line)
		}
	}
	for line, want := range map[string]bool{"女主穿图片2的衣服": true, "背景用图片2的": true, "男主拿着图片1里的包": true, "男主穿图片2的衣服": false, "不要图片2的背景": false} {
		if two.photoWish(line) != want {
			t.Errorf("%s: a wish is %v", line, !want)
		}
	}
	for _, line := range list("女主换成图片1|用图片1替换女主|图片1是女主|女主：图片1|把她换成图片1里的人|女主的脸换成图片1|从头到脚都换成图片1|换成图片1") {
		if !one.casts(line) {
			t.Errorf("not a swap: %s", line)
		}
	}
	named := EditInstructions{people: []faceReference{{"小明", "@图片1"}}}
	if named.photoWish("小明换成图片1") || !named.photoWish("小明的包换成图片1的") || !one.casts("新娘换成图片1") {
		t.Error("a person by their own name is a thing in the photo")
	}
	for _, line := range list("脸要像图片1|脸不像图片1|把脸换成图片1的脸|发型按图片1来|女主的衣服换成图片1的|按图片1来|图片1里的包也放进去|图片1的背景不要|没换成图片1|不要换成图片1|女主换成图片3|更像图片1一点") {
		if one.casts(line) {
			t.Errorf("read as a swap: %s", line)
		}
	}
}

// What the user takes of a photo besides the person is in every prompt, in
// their words and by the photo's number, whether the model noted it or not;
// the row on what stays out of the photo says no different.
func TestPhotoThingsInEveryPrompt(t *testing.T) {
	const out = "图中的背景、姿势、边框"
	for _, tc := range []struct{ ask, wish, row string }{
		{"背景也用图片1的", "背景也用@图片1的", "图中的姿势、边框"},
		{"用图1做背景", "用@图片1做背景", "图中的姿势、边框"},
		{"背景用照片里的", "背景用@图片1里的", "图中的姿势、边框"},
		{"姿势按图片1", "姿势按@图片1", "图中的背景、边框"},
		{"图片1里的包也要", "@图片1里的包也要", out},
		{"不要图片1里的狗", "不要@图片1里的狗", out},
		{"只换脸，眼镜用图片1的", "眼镜用@图片1的", out},
		{"图片1的眼镜去掉", "女主的眼镜去掉", out},
		{"图片1的女生戴墨镜", "女主戴墨镜", out},
		{"把图片1的头发改成短发", "把女主的头发改成短发", out},
		{"鞋子不用图片1的", "女主的鞋子不变", out},
		{"不要图片1的背景", "", out},
		{"除了衣服，其他都不变", "其他都不变", out},
	} {
		check := func(from, prompt string) {
			t.Helper()
			if got := strings.Join(asksFor(prompt), "|"); got != tc.wish || !strings.Contains(prompt, tc.row) {
				t.Errorf("%s, %s: %q\n%s", tc.ask, from, got, prompt)
			}
			if scene := strings.Contains(prompt, "的场景、"); strings.HasPrefix(prompt, "参考") && scene == strings.HasPrefix(tc.row, "图中的姿势") {
				t.Errorf("%s, %s: the original's scene is %v\n%s", tc.ask, from, scene, prompt)
			}
		}
		for _, notes := range []string{"", tc.ask} {
			var m AgentMemory
			reference, edit := turnPlan(t, &m, "女主换成@图片1，"+tc.ask+editMark, shortPlan, notes, faceReference{"女主", "@图片1"})
			check("a remake, noted "+notes, reference)
			check("an edit, noted "+notes, edit)
		}
		for _, reference := range []bool{true, false} {
			e := EditInstructions{Source: "视频1"}
			e.AddPerson("女主", "图片1")
			if err := e.Request(tc.ask); err != nil {
				t.Fatal(err)
			}
			prompt, err := e.PersonPrompt(reference, 2000)
			if err != nil {
				t.Fatal(err)
			}
			check("one click", prompt)
		}
		// A released page appends the note itself.
		e := EditInstructions{Source: "视频1"}
		e.AddPerson("女主", "图片1")
		base, _ := e.PersonPrompt(true, 2000)
		if got := normalizeSubjectNote(base + remakeNoteMarker + strings.ReplaceAll(tc.ask, "图片1", "@图片1")); !strings.Contains(got, tc.row) {
			t.Errorf("%s, appended:\n%s", tc.ask, got)
		}
	}
}

// What the user does not take of the person is the original's.
func TestLookOfThePhotoRefused(t *testing.T) {
	const clothes, hair, build = "保留原片服装", "保留原片发型", "保留原片身形"
	for ask, kept := range map[string][]string{
		"不要图片1的衣服": {clothes}, "图片1的衣服不要": {clothes}, "不穿照片里的衣服": {clothes}, "头发用图片1的，衣服别用": {clothes}, "其他都按图片1，衣服不要": {clothes},
		"除了衣服，其他都按图片1来": {clothes}, "除了衣服和发型都换成图片1": {clothes, hair}, "衣服以外都换": {clothes}, "不要图片1的发型": {hair}, "除了发型，其他都换": {hair},
		"只要图片1的脸": {clothes, hair, build}, "图片1只提供脸": {clothes, hair, build}, "脸用图片1的，其他不变": {clothes, hair, build}, "只要图片1的脸和发型": {clothes, build},
		"衣服也用图片1的": nil, "图片1的发型不要换": nil, "其他都按图片1来": nil,
	} {
		var m AgentMemory
		agent, _ := turnPlan(t, &m, "女主换成@图片1，"+ask+editMark, shortPlan, ask, faceReference{"女主", "@图片1"})
		e := EditInstructions{Source: "视频1"}
		e.AddPerson("女主", "图片1")
		if err := e.Request(ask); err != nil {
			t.Fatal(err)
		}
		click, _ := e.PersonPrompt(false, 2000)
		for _, prompt := range []string{agent, click} {
			for _, rule := range []string{clothes, hair, build} {
				if strings.Contains(prompt, rule) != slices.Contains(kept, rule) {
					t.Errorf("%s: %s\n%s", ask, rule, prompt)
				}
			}
			if notes := strings.Join(asksFor(prompt), "|"); notes != "" && notes != "其他不变" {
				t.Errorf("%s: left over %q\n%s", ask, notes, prompt)
			}
		}
	}
}

// On a follow-up, a word on the photo is no new request: what was asked before
// stays, but for what it is on.
func TestPhotoSpokenOfNextTurn(t *testing.T) {
	const first = "背景也用@图片1的|@图片1里的包也要|戴墨镜"
	face, start := faceReference{"女主", "@图片1"}, AgentMemory{}
	turnPlan(t, &start, "女主换成@图片1，"+strings.NewReplacer("@", "", "|", "，").Replace(first)+editMark, shortPlan, "", face)
	for _, tc := range []struct{ next, without, with string }{
		{"脸要像图片1", "", ""},
		{"图片1的脸没换上", "", ""},
		{"发型按图片1来", "", ""},
		{"不要图片1的衣服", "", ""},
		{"图片1的女生戴帽子", "", "女主戴帽子"},
		{"图片1里的狗也要", "", "@图片1里的狗也要"},
		{"姿势也按图片1", "", "姿势也按@图片1"},
		{"背景虚化一点", "", "背景虚化一点"},
		{"图片1的背景不要了", "背景也用@图片1的", ""},
		{"背景恢复原来的", "背景也用@图片1的", ""},
		{"背景换成海边", "背景也用@图片1的", "背景换成海边"},
		{"包不要了", "@图片1里的包也要", ""},
		{"不要图片1里的包", "@图片1里的包也要", ""},
		{"不戴图片1的墨镜", "戴墨镜", "女主不戴墨镜"},
		{"女主换成图片1，背景换成雪山", first, "背景换成雪山"},
	} {
		want := slices.DeleteFunc(append(list(first), list(tc.with)...), func(line string) bool { return line == "" || slices.Contains(list(tc.without), line) })
		slices.Sort(want)
		for _, notes := range []string{"", tc.next} {
			m := start
			got, _ := turnPlan(t, &m, tc.next+editMark, shortPlan, notes, face)
			if asks := asksFor(got); !slices.Equal(asks, want) {
				t.Errorf("%s, noted %q: %q, want %q", tc.next, notes, asks, want)
			}
		}
	}
	// "不要图片1的背景" is not on the background asked for.
	var m AgentMemory
	turnPlan(t, &m, "女主换成@图片1，背景换成海边"+editMark, shortPlan, "", face)
	if got, _ := turnPlan(t, &m, "图片1的背景不要"+editMark, shortPlan, "", face); !slices.Equal(asksFor(got), []string{"背景换成海边"}) {
		t.Errorf("the background asked for: %q", asksFor(got))
	}
}

// The check of what each picture is for knows the person by any name.
func TestPhotoThingsPassTheMaterialCheck(t *testing.T) {
	have := map[string]bool{"视频1": true, "图片1": true}
	for _, role := range []string{"女主", "大衣女生", "主体"} {
		for _, wish := range []string{"背景换成@图片1的背景", "用@图片1做背景", "背景也用图片1的，衣服不变", "女主的衣服和背景都用@图片1的", "图片1的商品也拿着"} {
			ask := "女主换成@图片1，" + wish
			plan := map[string]any{"kind": "video", "editVideo": "@视频1", "prompt": shortPlan, "editNotes": wish,
				"faceReplacement": faceReplacement{VideoMode: "motion", Faces: []faceReference{{role, "@图片1"}}}}
			reply := PrepareAgentVideoPlan("```plan\n"+string(Data(plan))+"\n```", ask+editMark, have)
			if got := (AgentMemory{}).CheckPlanSources(reply, JobInput{Prompt: ask}, have, "", "a"); got != reply || !planFence.MatchString(got) {
				t.Errorf("%s as %s: %s", ask, role, got)
			}
		}
	}
}
