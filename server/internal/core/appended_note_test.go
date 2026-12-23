package core

import (
	"cmp"
	"strings"
	"testing"
)

// Someone the prompt names besides is not another name for who is replaced.
func TestAppendedNoteOnSomeoneElse(t *testing.T) {
	e := EditInstructions{Source: "视频1", Notes: []string{"口罩女生保持原样"}}
	e.AddPerson("大衣女生", "图片1")
	base, err := e.PersonPrompt(true, 2000)
	if err != nil {
		t.Fatal(err)
	}
	for note, kept := range map[string]bool{"口罩女生的衣服不变": false, "大衣女生的衣服不变": true, "衣服不变": true} {
		in := JobInput{Kind: "video", Feature: "remake", Prompt: base + remakeNoteMarker + note}
		if PrepareVideoPrompt(&in); strings.Contains(in.Prompt, "保留原片服装") != kept {
			t.Errorf("%s:\n%s", note, in.Prompt)
		}
	}
}

// Released clients append the user's request to the prompt themselves. The
// breakdown names people by look, the user by part, and the request may be
// for everyone: the template must never say the opposite of the note.
func TestAppendedNoteAgreesWithTheTemplate(t *testing.T) {
	const all = "发型、身形、服装"
	coat, both := []string{"大衣女生"}, []string{"大衣女生", "眼镜男生"}
	for _, tc := range []struct {
		names []string
		note  string
		kept  []string
		sent  string // the note as sent, when it is reworded
	}{
		{coat, "把@视频1的女主换成@图片1，只换脸", []string{all}, "把@视频1的女主换成@图片1，换主体"},
		{coat, "女主换成@图片1里的女生，衣服不变，背景换成海边", []string{"服装"}, ""},
		{coat, "女主只换脸", []string{all}, "换主体"},
		{coat, "把主角换成@图片1，保留原片发型", []string{"发型"}, ""},
		{coat, "女主换成@图片1，女主的衣服不要换", []string{"服装"}, ""},
		{coat, "女主换成@图片1，男主衣服不变", []string{""}, ""}, // the man is not replaced
		{coat, "男主只换脸", []string{""}, ""},
		{coat, "女主换成@图片1，整套按图片来", []string{""}, ""},
		{coat, "女主换成@图片1，旁白：“只换脸，别换衣服。”", []string{""}, ""},
		{coat, "女主换成@图片1，旁白：大家好，今天只要99元，别换衣服", []string{"服装"}, ""},
		{both, "女主换成@图片1，男主换成@图片2，只换脸", []string{all, all}, "女主换成@图片1，男主换成@图片2，换主体"},
		{both, "两个人的衣服都不变", []string{"服装", "服装"}, ""},
		{both, "女主换成@图片1，男主换成@图片2，女主只换脸", []string{all, ""}, "女主换成@图片1，男主换成@图片2，女主换主体"},
		{both, "女主换成@图片1，衣服别换，男主换成@图片2，头发不变", []string{"服装", "发型"}, ""},
	} {
		e := EditInstructions{Source: "视频1"}
		for i, name := range tc.names {
			e.AddPerson(name, []string{"图片1", "图片2"}[i])
			e.SetLook([]string{"图片1", "图片2"}[i], "发型：黑色长直发，穿着：白色毛衣")
		}
		for _, reference := range []bool{true, false} {
			for _, limit := range []int{250, 400, 2000} {
				base, err := e.PersonPrompt(reference, limit)
				if err != nil {
					t.Fatal(err)
				}
				in := JobInput{Kind: "video", Feature: "remake", Prompt: base + remakeNoteMarker + tc.note}
				PrepareVideoPrompt(&in)
				once := in.Prompt
				PrepareVideoPrompt(&in)
				got, sent, _ := strings.Cut(once, remakeNoteMarker)
				if once != in.Prompt || sent != tc.note && sent != tc.sent || tc.sent != "" && sent != tc.sent {
					t.Errorf("%s: sent as %q, then %q", tc.note, once, in.Prompt)
				}
				read := EditInstructions{Source: "视频1", people: e.people}
				want := e
				want.KeepHair, want.KeepBody, want.KeepOutfit = tc.kept[0] == all || tc.kept[0] == "发型", tc.kept[0] == all, tc.kept[0] == all || tc.kept[0] == "服装"
				if len(tc.names) > 1 && tc.kept[0] != tc.kept[1] {
					want = EditInstructions{people: e.people, castStyle: read.castAppearance(read.inRoles(tc.note), nil)}
				}
				if !strings.Contains(got, want.appearanceRule()) || strings.Contains(got, "、整套穿着") != (want.castStyle == "" && !want.KeepOutfit && strings.Contains(base, "、整套穿着")) {
					t.Errorf("reference=%v limit=%d %s\n%s", reference, limit, tc.note, got)
				}
			}
		}
		if len(tc.names) == 1 {
			o := RemakeOrigin{Project: "p", Note: tc.note, Refs: map[string]string{"视频1": "v", "图片1": "photo"}}
			var scope EditInstructions
			scope.setSharedAppearance(o.PersonScope(tc.names[0], "photo"), "", false)
			if keptOf(scope, "") != tc.kept[0] {
				t.Errorf("hand-off %s: %q", tc.note, keptOf(scope, ""))
			}
		}
	}
}

// What is said without quotes is sent on word by word, and a wish beside it
// still in plain words.
func TestAppendedNarrationStaysVerbatim(t *testing.T) {
	e := EditInstructions{Source: "视频1"}
	e.AddPerson("女主", "图片1")
	for note, want := range map[string]string{
		"旁白：很多人拍照表情僵硬，动作生硬，灯光太暗了": "", "旁白：今天的话，带大家看看海边": "", "旁白：你好 衣服不变 背景换成海边": "",
		"女主说：可以的话，背景的话，都太暗了": "", "旁白：“灯光太暗了，亮一点”": "",
		"灯光太暗了，旁白：你好，动作太慢了。背景的话，换成海边": "灯光亮一点，旁白：你好，动作太慢了。背景换成海边",
		"旁白：“你好”，灯光太暗了":               "旁白：“你好”，灯光亮一点",
	} {
		for _, reference := range []bool{true, false} {
			base, err := e.PersonPrompt(reference, 2000)
			if err != nil {
				t.Fatal(err)
			}
			in := JobInput{Kind: "video", Feature: "remake", Prompt: base + remakeNoteMarker + note}
			PrepareVideoPrompt(&in)
			if _, sent, _ := strings.Cut(in.Prompt, remakeNoteMarker); sent != cmp.Or(want, note) {
				t.Errorf("%s: sent as %q", note, sent)
			}
		}
	}
}
