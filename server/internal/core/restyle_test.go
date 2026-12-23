package core

import (
	"strings"
	"testing"
)

// Everyday words on hair and clothes: another look, one to keep, the photo's,
// or only something about them.
func TestRestylesReadsEverydayWords(t *testing.T) {
	for want, notes := range map[bool]string{
		true: "穿红色连衣裙|换上西装|头发改成金色短发|头发染成红色|发型改成短发|发型也换成马尾|戴墨镜|带墨镜|鞋子换成@图片2|把裙子换成@图片3|扎马尾|剪短发|穿@图片3的旗袍|女主的衣服换成@图片3|" +
			"衣服换成红色|衣服也改成红色|上衣改成白色|让大衣女生戴墨镜|将运动鞋替换为@图片2中的商品|换件风衣|穿白衬衫和牛仔裤|衣服改成民国风|打扮成公主|头发扎起来|加一顶帽子|换上工作服|脱掉外套",
		false: "裙摆随风飘动|整理衣服|突出衣服质感|背景换成海边|换成特写|让大衣女生坐下|卷发女生换个姿势|衣服用图片里的|发型跟图片一样|衣服别换|西装男换成微笑|背景换成服饰街|出发前换个表情|镜头对准沙发|" +
			"衣服没换|为什么衣服不变|头发怎么染成红色了|衣服也要换|衣服换掉|换掉衣服|衣服鞋子都换|外套也换|裙子也换掉|头发也要换|衣服和头发都换|换上她的衣服|衣服用她的|衣服换成新的|换条裙子|换双鞋|换个发型|衣服换成人物图的|" +
			"衣服不要变形|用手撩头发|穿着时尚一点|带货的衣服要突出|衣服上的logo换成@图片3|视频里女主穿着白裙|换脸换装",
	} {
		for _, note := range strings.Split(notes, "|") {
			if restyles(note) != want {
				t.Errorf("%s: restyles %v", note, !want)
			}
		}
	}
	for want, notes := range map[bool]string{
		true:  "保留西装|外套不变|裙子别换|别换裙子|裙子用原片的|保留她的裙子|西装不换|保留原来的连衣裙|外套和裤子都不变|女主的裙子不变|不要换掉她的外套|旗袍保持不变|穿原来的裙子|工作服不变",
		false: "穿红色连衣裙|换上西装|裙子换成红色|裙摆随风飘动|保留裙摆飘动|不要穿裙子|西装男保持原样|大衣女生保持原样|穿西装的男生不变|白裙女生不变|让大衣女生戴墨镜|突出裙子质感|图片1的裙子不变|其他人的外套不变|除了外套都不变",
	} {
		for _, note := range strings.Split(notes, "|") {
			if kept := garmentLook.says(note) > 0; kept != want {
				t.Errorf("%s: garment kept %v", note, kept)
			}
		}
	}
}

// The photo gives the whole outfit unless the user names another one, and the
// rest of it when they name a part; "衣服也要换" once read as another one.
func TestTheListLeavesOutOnlyWhatIsRestyled(t *testing.T) {
	const whole, rest = "、整套穿着和配饰", "、其余穿着和配饰"
	for _, tc := range []struct {
		notes, hair, outfit string
		said                bool // the user's words are in the prompt
	}{
		{"衣服也要换|衣服换掉|把衣服换掉|衣服都要换|衣服和头发都换|头发也要换|脸和衣服都要换|从头到脚都换|全部换掉|换上她的衣服|她的衣服也要|视频里女主穿着白裙", "、发型", whole, false},
		{"衣服要红色的|衣服换成红色|衣服也改成红色|头发染成红色|头发长一点|外套也换|换条裙子|不要穿裙子|别戴帽子|突出衣服质感|穿着时尚一点|身材瘦一点", "、发型", whole, true},
		{"鞋子换成黑色皮鞋|戴墨镜|上衣换成白衬衫|加一件外套|换件风衣", "、发型", rest, true},
		{"穿红色连衣裙|换上西装|衣服改成民国风|打扮成公主|穿白衬衫和牛仔裤", "、发型", "", true},
		{"发型改成短发|头发扎起来|扎马尾|头发改成金色短发", "", whole, true},
	} {
		for _, note := range strings.Split(tc.notes, "|") {
			question := "把@视频1的女主换成@图片1，" + note
			remake := EditInstructions{Source: "视频1", people: []faceReference{{"女主", "@图片1"}}}
			if err := remake.Request(question); err != nil {
				t.Fatal(note, err)
			}
			ref := faceReplacement{VideoMode: "motion", Faces: remake.people}
			for i, e := range []EditInstructions{
				remake,
				agentIdentityInstructions(facePlan{EditVideo: "@视频1", EditNotes: note}, ref, question, false),
				agentIdentityInstructions(facePlan{EditVideo: "@视频1", EditNotes: "镜头推近"}, ref, question, false), // the model left it out
			} {
				for _, reference := range []bool{true, false} {
					got, err := e.PersonPrompt(reference, 2000)
					if err != nil || !strings.Contains(got, photoFace+tc.hair+"、身形"+tc.outfit+"全部换成人物图里的样子。") || strings.Contains(got, note) != tc.said {
						t.Errorf("%d reference=%v %s\n%s\n%v", i, reference, note, got, err)
					}
				}
			}
		}
	}
}

// Words after a quoted line are directions again, and a line keeps its own.
func TestDirectionsAfterASpokenLine(t *testing.T) {
	ref := faceReplacement{VideoMode: "motion", Faces: []faceReference{{"女主", "@图片1"}}}
	for note, kept := range map[string]string{
		"台词：“你好”，衣服不变":          "服装",
		"台词：女：“你好”，男：“再见”，衣服不变": "服装",
		"旁白：“大家好，欢迎。”头发别换":      "发型",
		"字幕：“上新”，只换脸":           "发型、身形、服装",
		"旁白：大家好，衣服不变":           "服装",
		"旁白：别换衣服，女主只换脸":         "发型、身形、服装",
		"台词：“衣服不变”，衣服不变":        "服装",
		"台词：“衣服不变”":             "",
		"旁白：衣服不变":               "",
		"台词：“别换衣服，只换脸。”，背景换成海边": "",
	} {
		remake := EditInstructions{Source: "视频1", people: ref.Faces}
		if err := remake.Request("女主换成@图片1，" + note); err != nil {
			t.Fatal(note, err)
		}
		agent := agentIdentityInstructions(facePlan{EditVideo: "@视频1"}, ref, "女主换成@图片1，"+note, false)
		if a, b := keptOf(remake, "女主"), keptOf(agent, "女主"); a != kept || b != kept {
			t.Errorf("%s: %q %q, want %q", note, a, b, kept)
		}
	}
	// The words of a sign are the user's, commas and all.
	e := agentIdentityInstructions(facePlan{EditVideo: "@视频1", EditNotes: "把招牌改成“欢迎光临，里面请。”，镜头推近"}, ref, "女主换成@图片1", false)
	if strings.Join(e.Notes, "|") != "把招牌改成“欢迎光临，里面请。”|镜头推近" {
		t.Error(e.Notes)
	}
}
