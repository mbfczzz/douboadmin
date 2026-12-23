package core

import (
	"strings"
	"testing"
)

// What people write to keep, or to replace, the original's look; each word
// list is one reading: clothes, hair, build (1 kept, -1 the photo's, 0 not said).
func TestLookReadsEverydayWords(t *testing.T) {
	for _, tc := range []struct {
		clothes, hair, build int
		notes                string
	}{
		{1, 0, 0, "衣服不变|衣服都不变|衣服保持不变|衣服不要变|衣服别换|衣服不要换|衣服不用换|衣服不需要换|衣服不能换|衣服别动|衣服千万别换了|衣服可以不换|衣服保持原样|衣服颜色不变"},
		{1, 0, 0, "别换衣服|不用换衣服|不要换装|不要动衣服|不改衣服|不能换衣服|别把衣服换了|不要把女主的衣服也换了|不要换背景和衣服|只换脸不换衣服"},
		{1, 0, 0, "保留衣服|保留她的衣服|保留女主的衣服|保留原来的穿搭|保持原来的衣服|一定要保留她的衣服|沿用原片服装|衣服沿用原片|衣服用原片的|衣服照原片|衣服以原片为准|保留动作和衣服|穿原来的衣服|继续穿原来的衣服|衣服跟原片一样|衣服和原片保持一致|衣服与原视频相同"},
		{1, 0, 0, "用她原来的衣服|还是用原来的衣服|穿她原来的衣服|衣服要原来的|衣服用她原来的|衣服还是原来的吧|还是原来的衣服好看|衣服还是原来的比较合适|女主用原来的衣服"},
		{0, 1, 0, "头发用她原来的|发型还是原来的好看|还是原来的发型吧"},
		{-1, 0, 0, "衣服还是换吧|衣服还是换掉吧|衣服还是都换了吧|不要用原来的衣服|不要穿她原来的衣服"},
		{1, 0, 0, "衣服不要用图片里的|衣服不要换成图片里的|不要穿图片里的衣服|别用图片1的衣服|女主换成图片1衣服不要换|女主换成图片1里的女生衣服不变"},
		{0, 1, 0, "头发不变|头发别换|头发不要换|别换发型|不用换头发|保留她的头发|沿用原片发型|发型用原片的|发型都不变|别把她的头发换掉|保留妆容、发型"},
		{1, 1, 0, "发型和衣服都不变|头发、衣服不变|衣服发型不变|衣服和头发都不要换|头发、妆容和衣服都不变|不要换头发和衣服|用图片1的脸，衣服和头发用原片的|除了脸，头发衣服都不变"},
		{0, 0, 1, "身材不变|体型保持不变|保留原来的身材"},
		{1, 1, 1, "头发、衣服、身材都不变|衣服头发身材按原片"},
		{-1, 0, 0, "不要保留她的衣服|衣服不要原片的|衣服不用原片的|不要穿原来的衣服|衣服用图片1的|衣服以图片为准|她的衣服和图片2一样|衣服保持和图片1一致"},
		{0, -1, 0, "发型和图片1一致|头发按照片来|发型不要沿用原片|用图片1的发型"},
		{-1, -1, 0, "参考图片1的发型和衣服|换上照片里的头发和衣服"},
		{-1, 1, 0, "衣服换成图片里的，发型不变"},
		{1, -1, 0, "发型跟图片一样，衣服别换|保留原片服装，头发按图片"},
		{1, 0, 0, "不要换成别的衣服|别换成其他的衣服|衣服别换太多"},
		{0, 1, 0, "头发不要改变太大"},
		// how a new one is to be
		{0, 0, 0, "衣服别换得太正式|衣服不要换太暴露的|衣服别换成黑色|衣服不要换成裙子|不要换成黑色的衣服|别把衣服换得太花|头发不要改得太长|发型别换太夸张的"},
		// quality, complaints, questions, the photo's, someone else's, exceptions, speech
		{0, 0, 0, "衣服不变形|衣服不变色|衣服不要变来变去|衣服不要反光|头发不要遮住脸|衣服没换|衣服还是原来的|还是原来的衣服|衣服还是没换|不想要还穿着原来的衣服|为什么衣服不变|衣服怎么都不变|衣服要不要换|能不能换衣服"},
		{0, 0, 0, "图片1的衣服不变|保留图片里的发型|保留图片1人物的发型和衣服|发型不要变回原来的|衣服不要变成原片的|除了衣服都不要换|除衣服外都不变|其他人的衣服不变"},
		{0, 0, 0, "不要只换衣服|不是换衣服，是换人|还穿着原来的衣服|仍穿原来的衣服|衣服和原片不一样|穿蓝衣服的女生保持原样|长头发的女生不变|不换脸只换衣服|服装店背景不变|发型师保持原样|背景不变，衣服换成红色|不要动作太大，头发自然|台词：“别换衣服”|旁白：衣服别换。"},
	} {
		for _, note := range strings.Split(tc.notes, "|") {
			if c, h, b := clothesLook.says(note), hairLook.says(note), buildLook.says(note); c != tc.clothes || h != tc.hair || b != tc.build {
				t.Errorf("%s: clothes %d hair %d build %d", note, c, h, b)
			}
		}
	}
}

// "别换衣服" holds "换衣服": it once asked for the opposite.
func TestKeptLookReachesBothPrompts(t *testing.T) {
	ref := faceReplacement{VideoMode: "motion", Faces: []faceReference{{"女主", "@图片1"}}}
	for _, tc := range []struct{ note, list, rule string }{
		{"女主换成@图片1，别换衣服", "、发型、身形全部换成", "保留原片服装，不得融合原脸。"},
		{"女主换成@图片1，头发不变", "、身形、整套穿着和配饰全部换成", defaultPersonRule + "保留原片发型。"},
		{"女主换成@图片1，头发和衣服都别动，身材也不变", photoFace + "全部换成", "保留原片服装，不得融合原脸。保留原片身形。保留原片发型。"},
		{"女主换成@图片1，换张脸就行", photoFace + "全部换成", "保留原片服装，不得融合原脸。保留原片身形。保留原片发型。"},
		{"只换女主的脸，衣服用@图片1的", photoFace + "、整套穿着和配饰全部换成", "服装以对应人物图为准，不沿用原片服装。保留原片身形。保留原片发型。"},
		{"只换脸，不要穿@图片1里的衣服", photoFace + "全部换成", "保留原片服装，不得融合原脸。保留原片身形。保留原片发型。"},
		{"只换脸，用@图片1的发型", photoFace + "、发型全部换成", "保留原片服装，不得融合原脸。保留原片身形。"},
		{"女主换成@图片1，不光换脸", "、发型、身形、整套穿着和配饰全部换成", defaultPersonRule},
	} {
		remake := EditInstructions{Source: "视频1"}
		remake.AddPerson("女主", "图片1")
		if err := remake.Request(tc.note); err != nil {
			t.Fatal(tc.note, err)
		}
		agent := agentIdentityInstructions(facePlan{EditVideo: "@视频1"}, ref, tc.note, false)
		for _, e := range []EditInstructions{remake, agent} {
			for _, reference := range []bool{true, false} {
				p, err := e.PersonPrompt(reference, 2000)
				if err != nil || !strings.Contains(p, tc.list) || !strings.Contains(p, "里的样子。"+tc.rule) || len(e.Notes) > 0 {
					t.Errorf("%s\n%s\n%v", tc.note, p, err)
				}
			}
		}
	}
}

// "别换衣服" on a later turn adds to what was already kept.
func TestKeptLookSurvivesALaterTurn(t *testing.T) {
	ref := faceReplacement{VideoMode: "motion", Faces: []faceReference{{"女主", "@图片1"}}}
	first := agentIdentityInstructions(facePlan{EditVideo: "@视频1"}, ref, "女主换成@图片1，头发和身材都不变", false)
	for _, reference := range []bool{true, false} {
		p, err := first.PersonPrompt(reference, 2000)
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct{ next, kept string }{
			{"别换衣服", "发型、身形、服装"}, {"衣服也别动", "发型、身形、服装"}, {"时长改成8秒", "发型、身形"},
			{"头发还是用图片里的", "身形"}, {"整个人都按图片来", ""}, {"换衣服", ""},
		} {
			e := agentIdentityInstructions(facePlan{EditVideo: "@视频1", Prompt: p}, ref, tc.next, false)
			if got := keptOf(e, "女主"); got != tc.kept {
				t.Errorf("reference=%v %s: kept %q, want %q", reference, tc.next, got, tc.kept)
			}
		}
	}
}

// Someone else's look stays with the people kept, now and on a later turn;
// a remake that replaces nobody keeps every direction on hair and clothes.
func TestOtherLooksAreFiledWhereTheyBelong(t *testing.T) {
	ref := faceReplacement{VideoMode: "motion", Faces: []faceReference{{"女主", "@图片1"}}}
	e := agentIdentityInstructions(facePlan{EditVideo: "@视频1"}, ref, "女主换成@图片1，店员别换衣服", false)
	for _, reference := range []bool{true, false} {
		for range 2 {
			p, err := e.PersonPrompt(reference, 2000)
			if err != nil || !strings.Contains(p, refSteady+"店员别换衣服。"+RemakeCleanFrame) || strings.Count(p, "店员") != 1 || e.KeepOutfit {
				t.Fatal(p, err)
			}
			e = agentIdentityInstructions(facePlan{EditVideo: "@视频1", Prompt: p}, ref, "时长改成8秒", false)
		}
	}
	var nobody EditInstructions
	if err := nobody.Request("发型换成短发，衣服不变，头发染成红色"); err != nil || strings.Join(nobody.Notes, "；") != "发型换成短发；衣服不变；头发染成红色" {
		t.Error(nobody.Notes, err)
	}
}

// The template says that the hair is the photo's, not how it is to be.
func TestHowTheHairIsToBe(t *testing.T) {
	for _, line := range []string{"发型是高马尾", "发型用短发", "头发要黑长直发", "发型不要太夸张", "发型整齐", "发型别换太夸张的"} {
		if lookNote(line) {
			t.Error(line, "is left out")
		}
	}
	for _, line := range []string{"发型也要换", "发型和脸都要换", "参考图片1的脸和发型", "发型要对", "发型不能变形"} {
		if !lookNote(line) {
			t.Error(line, "says something new")
		}
	}
	for line, want := range map[string]bool{"发型是高马尾": true, "头发用短发": true, "头发不要短发": false, "别把衣服换得太花": false} {
		e := EditInstructions{Notes: []string{line}}
		e.AddPerson("女主", "图片1")
		if got := e.restyled(newHair, newDress) > 0; got != want {
			t.Errorf("%s: another look %v", line, got)
		}
	}
}
