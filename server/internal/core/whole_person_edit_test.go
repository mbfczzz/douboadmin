package core

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// Freeze both modes on the original coat example, including line breaks. A
// remake is told what to take from the original, an edit only the change.
const (
	coatReference = `参考@视频1的场景、镜头顺序、运镜、构图与节奏复刻成片，不参考其中被替换人物的长相、发型和服装。
【主体】将@视频1中的大衣女生主体替换为@图片1中的人物。人脸必须优先替换，不能只换衣服。
【约束】脸型、眉眼、鼻唇、肤色、发型、身形、整套穿着和配饰全部换成人物图里的样子。被替换角色不能出现原脸，也不能穿原片服装。声音和台词沿用原片。画面稳定，人物结构自然无变形。不要新增水印和平台标识。
【素材分工】人物图是唯一身份来源，图中的背景、姿势、边框、截图界面和拼图布局不带入，同一人的多视角图只生成一个角色。原片角色称呼只用于定位。
【动作】替换后的人物接替原角色的动作、走位和表情节奏，场景、道具、光线、机位和遮挡关系照原片。背景、手势逐帧对齐原片，人物图不作首尾帧。
【重申】指定人物全片每次出镜均与人物图一致。近景、侧脸、转身、切镜或遮挡后不得变回原人物。其他人身份不变。`
	coatEdit = `编辑@视频1，主体替换。
【主体】将@视频1中的大衣女生主体替换为@图片1中的人物。人脸必须优先替换，不能只换衣服。
【修改】脸型、眉眼、鼻唇、肤色、发型、身形、整套穿着和配饰全部换成人物图里的样子。被替换角色不能出现原脸，也不能穿原片服装。
【素材分工】人物图是唯一身份来源，图中的背景、姿势、边框、截图界面和拼图布局不带入，同一人的多视角图只生成一个角色。原片角色称呼只用于定位。
【约束】声音和台词沿用原片。画面稳定，人物结构自然无变形。不要新增水印和平台标识。
【重申】指定人物全片每次出镜均与人物图一致。近景、侧脸、转身、切镜或遮挡后不得变回原人物。其他人身份不变。`
)

// An editing model keeps what is not mentioned, and words on keeping the
// original pull its person back: at any size only the user's own are said.
func TestPersonEditSaysOnlyTheChange(t *testing.T) {
	keeps := func(text string) bool {
		text = strings.NewReplacer(RemakeOriginalAudio, "", "其他人身份不变。", "").Replace(text)
		return containsAny(text, "照原片", "保留", "保持", "沿用", "不变", "接替", ShotOrder)
	}
	for _, cast := range [][]string{{"女主"}, {"女主", "男主"}} {
		e := EditInstructions{Source: "视频1", Changes: []string{"将水杯替换为@图片3"}}
		for i, role := range cast {
			e.AddPerson(role, []string{"图片1", "图片2"}[i])
		}
		for _, limit := range []int{0, 400, 300, 220, 180} {
			got, err := e.PersonPrompt(false, limit)
			if err != nil || keeps(got) || !strings.Contains(got, "将水杯替换为@图片3") {
				t.Fatal(limit, err, got)
			}
		}
		e.Request("背景换成海边，保留原片发型，店员保持原样")
		got, _ := e.PersonPrompt(false, 0)
		if !keeps(got) || !strings.Contains(got, "。将水杯替换为@图片3；背景换成海边。\n") || !strings.Contains(got, "保留原片发型。") || !strings.Contains(got, "\n【约束】"+RemakeOriginalAudio+refSteady+"店员保持原样。") {
			t.Fatal(got)
		}
	}
}

// The model likes to add what stays by itself. Only what the user said, the
// others in the video and real changes reach the prompt.
func TestModelKeepNotesStayOutOfASwap(t *testing.T) {
	have := map[string]bool{"视频1": true, "图片1": true}
	for _, tc := range []struct{ said, notes, kept, change string }{
		{"", "其余画面、动作、光线保持原片不变", "", ""},
		{"", "保留原片动作和场景，保持原片运镜，镜头顺序不变", "", ""},
		{"", "除人物外其他内容照原片，不改变背景，人物的动作和表情跟随原片", "", ""},
		{"", "除人物替换外，其余部分无需修改，其他人保持原样", "其他人保持原样。", ""},
		{"，背景换成海边，光线调亮一点", "背景换成海边，光线调亮一点，其他不变", "", "背景换成海边；光线调亮一点。"},
		{"，背景不变，店员不变", "背景保持不变，保留原片节奏", "背景不变，店员不变。", ""},
	} {
		body := `{"kind":"video","editVideo":"@视频1","editNotes":"` + tc.notes + `","prompt":"编辑@视频1。女主换成@图片1。","faceReplacement":{"videoMode":"motion","faces":[{"role":"女主","image":"@图片1"}]}}`
		reply := "```plan\n" + body + "\n```"
		for _, q := range []string{"把@视频1的女主换成@图片1" + tc.said, "改成十秒"} { // and the next turn from our own card
			reply = PrepareAgentVideoPlan(reply, q+editMark, have)
			_, edit := personPlan(t, reply)
			if !strings.Contains(edit, "不能穿原片服装。"+tc.change+"\n") || !strings.Contains(edit, "\n【约束】"+RemakeOriginalAudio+refSteady+tc.kept+RemakeCleanFrame) {
				t.Fatal(tc.notes, q, edit)
			}
		}
	}
}

func TestCoatPortraitInBothModesAndEverySize(t *testing.T) {
	e := EditInstructions{Source: "视频1"}
	e.AddPerson("大衣女生", "图片1")
	for _, limit := range []int{125, 180, 220, 330, 400, 500, 2000} {
		ref, err := e.PersonPrompt(true, limit)
		if err != nil || limit >= 500 && ref != coatReference {
			t.Fatal(limit, err, ref)
		}
		edit, err := e.Prompt(limit)
		if err != nil || limit >= 400 && edit != coatEdit {
			t.Fatal(limit, err, edit)
		}
		for _, text := range []string{ref, edit} {
			// The original's clothes are named once, to find the person.
			if utf8.RuneCountInString(text) > limit || strings.Count(text, "大衣女生") != 1 || strings.Count(text, "@图片1") != 1 || !strings.Contains(text, RemakeOriginalAudio) {
				t.Fatal(limit, text)
			}
			if utf8.RuneCountInString(text+"\n"+RemoveCaptionLine) > limit {
				t.Fatal("no room for the subtitle toggle", limit, text)
			}
			if !samePortraitCast(renderedPortraits(text), e.people) {
				t.Fatal("lost material binding", text)
			}
		}
		if limit >= 180 && !strings.HasPrefix(edit, "编辑@视频1，主体替换") {
			t.Fatal("missing edit objective", limit, edit)
		}
	}
}

// What the user keeps is never listed among what the photo replaces, and a
// name telling the look is said again only when that look is kept.
func TestWholePersonDoesNotOverrideStyling(t *testing.T) {
	for _, tc := range []struct {
		e          EditInstructions
		role, gone string
		again      bool
	}{
		{EditInstructions{KeepHair: true}, "黑衣女士", "、发型", false},
		{EditInstructions{KeepBody: true}, "黑衣女士", "、身形", false},
		{EditInstructions{KeepOutfit: true}, "黑衣女士", "整套穿着", true},
		{EditInstructions{Wardrobe: "@图片2"}, "黑衣女士", "整套穿着", false},
		{EditInstructions{KeepHair: true}, "卷发女生", "、发型", true},
		{EditInstructions{KeepOutfit: true}, "卷发女生", "整套穿着", false},
		{EditInstructions{Product: true}, "女主", "以对应图", true},
	} {
		tc.e.Source = "视频1"
		tc.e.AddPerson(tc.role, "图片1")
		for _, reference := range []bool{true, false} {
			got, err := tc.e.PersonPrompt(reference, 2000)
			if err != nil || strings.Contains(got, tc.gone) || !strings.Contains(got, photoFace) ||
				strings.Contains(got, "【重申】"+tc.role) != tc.again || strings.Contains(got, "只用于定位") == tc.again {
				t.Fatal(tc.role, err, got)
			}
		}
	}
}

func TestWholePersonKeepsDirectionsOnRevision(t *testing.T) {
	e := EditInstructions{Source: "视频1", Notes: []string{"男主保持原样", "背景改为海边", "静音"}, NoCaptions: true}
	e.AddPerson("大衣女生", "图片1")
	for _, reference := range []bool{true, false} {
		text, err := e.PersonPrompt(reference, 2000)
		if err != nil {
			t.Fatal(err)
		}
		for range 2 {
			plan := facePlan{EditVideo: "@视频1", Prompt: text}
			next := agentIdentityInstructions(plan, faceReplacement{Faces: e.people}, "改成十秒", true)
			text, err = next.PersonPrompt(reference, 2000)
			if err != nil || !strings.HasSuffix(text, RemoveCaptionLine) || strings.Contains(text, RemakeOriginalAudio) || strings.Contains(text, "的场景、") {
				t.Fatal(err, text)
			}
			for _, s := range []string{"男主保持原样", "背景改为海边。\n", "【修改】", "【声音】静音。", "大衣女生", "全部换成人物图里的样子"} {
				if strings.Count(text, s) != 1 {
					t.Fatal(s, text)
				}
			}
		}
	}
}

func TestCoatEditSurvivesAgentAndSubmission(t *testing.T) {
	ref := faceReplacement{VideoMode: "motion", Faces: []faceReference{{"大衣女生", "@图片1"}}}
	card := map[string]any{"kind": "video", "editVideo": "@视频1", "prompt": "编辑@视频1，将大衣女生换成@图片1中的人物。", "faceReplacement": ref}
	reply := "```plan\n" + string(Data(card)) + "\n```"
	for _, question := range []string{"将@视频1中的大衣女生换成@图片1中的人物", "时长改为十秒"} {
		reply = PrepareAgentVideoPlan(reply, question+editMark, map[string]bool{"视频1": true, "图片1": true})
		reference, edit := personPlan(t, reply)
		if reference != coatReference || edit != coatEdit {
			t.Fatal(reference, edit)
		}
		prompt, err := RemakeEditReferences(edit, 1)
		if err != nil || prompt != edit {
			t.Fatal(prompt, err)
		}
		in := JobInput{Kind: "video", Mode: VideoEdit, Feature: "remake", Prompt: edit}
		for range 2 {
			PrepareVideoPrompt(&in)
			if in.Prompt != edit || CheckReplacementPhotos(in.Prompt, []string{"photo1"}) != nil {
				t.Fatal(in.Prompt)
			}
		}
	}
}
