package core

import (
	"strings"
	"testing"
)

func TestNotedLookReadsOnlyLabelledHairAndClothes(t *testing.T) {
	for note, want := range map[string][2]string{
		"年轻女性，发型：黑色长直发，穿着：白色高领毛衣":          {"黑色长直发", "白色高领毛衣"},
		"年轻男性, 发型: 黑色短发, 穿着: 白色T恤，蓝色牛仔裤":   {"黑色短发", "白色T恤、蓝色牛仔裤"},
		"穿着：灰色西装，发型：寸头，年龄：中年":              {"寸头", "灰色西装"},
		"年轻女性，发型：棕色卷发，穿着：米色风衣，手持：香薰蜡烛":     {"棕色卷发", "米色风衣"},
		"年轻女性，穿着：米色风衣，手持香薰蜡烛，坐在沙发上":        {"", "米色风衣"},
		"年轻女性，发型：看不清，穿着：黑色吊带裙":             {"", ""},
		"年轻女性，黑色长发，白色毛衣":                   {"", ""}, // a note from before the labels
		"年轻女性，发型：长、黑色，穿着：白色短袖衬衫，表情微笑，看向镜头": {"长、黑色", "白色短袖衬衫"},
		"两名女性": {"", ""},
		"":     {"", ""},
		"女性，发型：黑发，穿着：用@图片3的裙子，“说你好”":       {"黑发", ""},
		"女性，穿着：" + strings.Repeat("长", 40): {"", ""},
		"中年男性，手里拿着保温杯，发型：黑色短发，穿着：深灰色西装外套、白色衬衫、藏蓝色领带、黑色皮鞋、银色手表": {"黑色短发", "深灰色西装外套、白色衬衫、藏蓝色领带、黑色皮鞋"},
		"年轻女性，发型：黑色长直发、微卷，穿着：米色风衣、裙摆及膝的白裙，桌上有香薰蜡烛":             {"黑色长直发、微卷", "米色风衣、裙摆及膝的白裙"},
		"年轻女性，发型：棕色卷发，穿着：米色风衣、蓝色牛…":                            {"棕色卷发", "米色风衣"},
	} {
		if hair, worn := notedLook(note); hair != want[0] || worn != want[1] {
			t.Errorf("%s: %q %q", note, hair, worn)
		}
	}
}

// The words follow what the photo replaces: nothing the user keeps, and each
// actor their own.
func TestPhotoLooksFollowTheRequest(t *testing.T) {
	const note, his = "年轻女性，发型：黑色长直发，穿着：白色毛衣", "中年男性，发型：短发，穿着：灰色西装"
	all := photoFace + "、发型、身形、整套穿着和配饰全部换成"
	for _, tc := range []struct {
		request, wardrobe, want string
	}{
		{"", "", all + "人物图里的样子（黑色长直发，白色毛衣）。"},
		{"保留原片发型", "", photoFace + "、身形、整套穿着和配饰全部换成人物图里的样子（白色毛衣）。"},
		{"保留原片服装", "", photoFace + "、发型、身形全部换成人物图里的样子（黑色长直发）。"},
		{"只换脸", "", photoFace + "全部换成人物图里的样子。"},
		{"头发染成红色", "", all + "人物图里的样子（白色毛衣）。"}, // never two colours
		{"戴墨镜", "", photoFace + "、发型、身形、其余穿着和配饰全部换成人物图里的样子（黑色长直发）。"},
		{"", "@图片3", photoFace + "、发型、身形全部换成人物图里的样子（黑色长直发）。"},
	} {
		e := EditInstructions{Source: "视频1", Wardrobe: tc.wardrobe}
		e.AddPerson("女主", "图片1")
		e.SetLook("图片1", note)
		if err := e.Request(tc.request); err != nil {
			t.Fatal(err)
		}
		for _, reference := range []bool{true, false} {
			got, err := e.PersonPrompt(reference, 2000)
			if err != nil || strings.Count(got, tc.want) != 1 || strings.Count(got, "@图片1") != 1 || strings.Contains(got, "年轻") {
				t.Fatal(tc.request, err, got)
			}
		}
	}
	pair := EditInstructions{Source: "视频1"}
	pair.AddPerson("男主", "图片2")
	pair.AddPerson("女主", "@图片1")
	pair.AddPerson("店员", "图片4") // no note on this one
	pair.SetLook("@图片1", note)
	pair.SetLook("图片2", his)
	got, err := pair.PersonPrompt(false, 2000)
	if err != nil || !strings.Contains(got, all+"各自人物图里的样子（男主是短发，灰色西装；女主是黑色长直发，白色毛衣）。") {
		t.Fatal(err, got)
	}
	// An older page appends who keeps what: the words go with the default.
	in := JobInput{Kind: "video", Feature: "remake", Prompt: got + remakeNoteMarker + "女主保留原片服装"}
	PrepareVideoPrompt(&in)
	if !strings.Contains(in.Prompt, castStyleStart+"女主保留原片服装"+castStyleEnd) || strings.Contains(in.Prompt, "白色毛衣") || strings.Count(in.Prompt, photoFace) != 1 {
		t.Fatal(in.Prompt)
	}
	pair.Request("女主保留原片服装")
	if got, err = pair.PersonPrompt(true, 2000); err != nil || !strings.Contains(got, "里的样子（男主是短发，灰色西装；女主是黑色长直发）。"+castStyleStart) {
		t.Fatal(err, got)
	}
}

// The Agent's plan takes the notes by project label into both modes, and a
// revision neither repeats them nor takes them for directions.
func TestAgentPlanSaysThePhotosLook(t *testing.T) {
	m := AgentMemory{Looks: map[string]string{"图片2": "年轻女性，发型：黑色长直发，穿着：白色毛衣", "图片1": "女性，穿着：红色旗袍"}}
	have := map[string]bool{"视频1": true, "图片1": true, "图片2": true}
	reply := "```plan\n" + `{"kind":"video","editVideo":"@视频1","prompt":"女主换成@图片2。","faceReplacement":{"videoMode":"motion","faces":[{"role":"大衣女生","image":"@图片2"}]}}` + "\n```"
	for _, q := range []string{"把大衣女生换成@图片2", "时长改为十秒", "镜头推近一点"} {
		reply = m.PrepareVideoPlan(reply, q+editMark, have)
		ref, edit := personPlan(t, reply)
		for _, text := range []string{ref, edit} {
			if strings.Count(text, "（黑色长直发，白色毛衣）") != 1 || strings.Count(text, "白色毛衣") != 1 || strings.Contains(text, "旗袍") || strings.Count(text, "大衣女生") != 1 {
				t.Fatal(q, text)
			}
		}
	}
}

// What someone wears in the photo, asked for by name, is the photo's look.
func TestAskedForTheLookInThePhoto(t *testing.T) {
	e := EditInstructions{Source: "视频1"}
	e.AddPerson("女主", "图片1")
	e.SetLook("图片1", "年轻女性，发型：黑色长直发，穿着：米色风衣")
	if err := e.Request("穿图片1的风衣"); err != nil {
		t.Fatal(err)
	}
	const want = "、发型、身形、整套穿着和配饰全部换成人物图里的样子（黑色长直发，米色风衣）。"
	if got, err := e.PersonPrompt(false, 2000); err != nil || !strings.Contains(got, want) || !strings.Contains(got, "。穿@图片1的风衣。") {
		t.Error(err, got)
	}
}

// The reference names what it does not lend: exactly what is replaced.
func TestReferenceNamesWhatIsNotCopied(t *testing.T) {
	for want, e := range map[string]EditInstructions{
		"长相、发型和服装": {},
		"长相和服装":    {KeepHair: true},
		"长相和发型":    {KeepOutfit: true},
		"长相":       {KeepHair: true, KeepOutfit: true},
	} {
		e.Source = "视频1"
		e.AddPerson("女主", "图片1")
		if got, err := e.PersonPrompt(true, 0); err != nil || !strings.Contains(got, "复刻成片，不参考其中被替换人物的"+want+"。\n") {
			t.Error(want, err, got)
		}
	}
}

// The scene stays referenced when the user asks to keep it.
func TestOnlyANewSceneLeavesTheReference(t *testing.T) {
	for note, keeps := range map[string]bool{"保留原场景": true, "场景保持不变": true, "镜头推近": true, "背景改为海边": false, "换到室外": false} {
		e := EditInstructions{Source: "视频1", Notes: []string{note}, Places: "（餐厅）"}
		e.AddPerson("女主", "图片1")
		got, err := e.PersonPrompt(true, 0)
		if err != nil || strings.HasPrefix(got, "参考@视频1的场景、") != keeps || strings.Contains(got, "场景（餐厅）") != keeps || strings.Count(got, note) != 1 {
			t.Error(note, err, got)
		}
	}
}
