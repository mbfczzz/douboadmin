package core

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// Freeze the reference wording from the original coat example, including line breaks.
const coatReference = `参考@视频1的镜头顺序、运镜、构图与节奏复刻成片，不参考其中被替换人物的长相和服装。
【主体】将@视频1中的大衣女生主体替换为@图片1中的人物。人脸必须优先替换，不能只换衣服。
【约束】被替换角色不能出现原脸，也不能穿原片服装。声音和台词沿用原片。画面稳定，人物结构自然无变形。不要新增水印和平台标识。
【素材分工】人物图是对应角色的唯一身份来源。优先匹配脸型、眉眼、鼻唇和肤色。发型、身形、服装款式、颜色及配饰以对应图中可见细节为准。原片角色称呼只用于定位。同一人的多视角图只生成一个角色，不带入拼图布局、姿势或图片背景。
【动作】除指定修改外，替换后的人物接替原角色的动作、走位和表情节奏，保持原场景、机位和遮挡关系。
【重申】大衣女生全片每次出镜均与人物图一致。近景、侧脸、转身、切镜或遮挡后不得变回原人物。其他人身份不变。`

func TestCoatPortraitOnlyChangesNativeEdit(t *testing.T) {
	e := EditInstructions{Source: "视频1"}
	e.AddPerson("大衣女生", "图片1")
	for _, limit := range []int{125, 180, 220, 330, 400, 500, 2000} {
		ref, err := e.PersonPrompt(true, limit)
		if err != nil || limit >= 500 && ref != coatReference || containsAny(ref, wholeMotion, "优先完整替换", "整人替换") {
			t.Fatal(limit, err, ref)
		}
		edit, err := e.Prompt(limit)
		if err != nil || utf8.RuneCountInString(edit) > limit || strings.Count(edit, "大衣女生") != 1 || strings.Count(edit, "@图片1") != 1 || !strings.Contains(edit, RemakeOriginalAudio) {
			t.Fatal(limit, err, edit)
		}
		if limit == 125 && utf8.RuneCountInString(edit+"\n"+RemoveCaptionLine) > limit {
			t.Fatal("short prompt lost subtitle toggle space", edit)
		}
		if limit >= 180 && !containsAny(edit, "优先完整替换指定人物", "整人替换") {
			t.Fatal("missing edit objective", limit, edit)
		}
		if !samePortraitCast(renderedPortraits(edit), e.people) {
			t.Fatal("lost material binding", edit)
		}
		if limit >= 500 {
			if !strings.HasPrefix(edit, "编辑@视频1，优先完整替换指定人物。") || strings.Contains(edit, editRest) {
				t.Fatal(edit)
			}
			for _, want := range []string{"原服装仅用于定位", "不融合原脸", "仅继承动作、表情、视线和走位", "服装款式、颜色及配饰", "其他人身份不变"} {
				if !strings.Contains(edit, want) {
					t.Fatal(want, edit)
				}
			}
		}
	}
}

func TestWholePersonDoesNotOverrideStyling(t *testing.T) {
	for _, e := range []EditInstructions{{KeepHair: true}, {KeepBody: true}, {KeepOutfit: true}, {Wardrobe: "@图片2"}, {Product: true}} {
		e.Source = "视频1"
		e.AddPerson("黑衣女士", "图片1")
		got, err := e.Prompt(2000)
		if err != nil || !strings.Contains(got, editRest) || containsAny(got, wholeMotion, "优先完整替换", "原服装仅用于定位") {
			t.Fatal(err, got)
		}
	}
}

func TestWholePersonKeepsDirectionsOnRevision(t *testing.T) {
	e := EditInstructions{Source: "视频1", Notes: []string{"男主保持原样", "背景改为海边", "静音"}, NoCaptions: true}
	e.AddPerson("大衣女生", "图片1")
	text, err := e.Prompt(2000)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		plan := facePlan{EditVideo: "@视频1", Prompt: text}
		next := agentIdentityInstructions(plan, faceReplacement{Faces: e.people}, "改成十秒", true)
		text, err = next.Prompt(2000)
		if err != nil || !strings.HasSuffix(text, RemoveCaptionLine) || strings.Contains(text, RemakeOriginalAudio) {
			t.Fatal(err, text)
		}
		for _, s := range []string{"男主保持原样", "背景改为海边", "静音", "大衣女生", "优先完整替换"} {
			if strings.Count(text, s) != 1 {
				t.Fatal(s, text)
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
		if reference != coatReference || strings.Count(edit, "大衣女生") != 1 || !strings.Contains(edit, wholeMotion) {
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
