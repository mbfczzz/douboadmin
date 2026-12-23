package core

import (
	"strings"
	"testing"
)

func TestNamedCastAppearanceStaysWithItsActor(t *testing.T) {
	faces := []faceReference{{"女主", "@图片3"}, {"男主", "@图片1"}, {"店员", "@图片2"}}
	ref := faceReplacement{Faces: faces, VideoMode: "motion"}
	for _, tc := range []struct{ request, want string }{
		{"女主保留原片服装，男主保留原片发型", "女主保留原片服装，男主保留原片发型"},
		{"保留女主的衣服，男主的发型不变", "女主保留原片服装，男主保留原片发型"},
		{"店员只换脸", "店员保留原片发型、身形、服装"},
		{"女主和店员保留原片服装", "女主保留原片服装，店员保留原片服装"},
	} {
		q := "女主、男主和店员分别换成图3、图1和图2，" + tc.request
		remake := EditInstructions{Source: "视频1", people: faces}
		if err := remake.Request(q); err != nil {
			t.Fatal(q, err)
		}
		agent := agentIdentityInstructions(facePlan{EditVideo: "@视频1"}, ref, q, false)
		for _, e := range []EditInstructions{remake, agent} {
			for _, reference := range []bool{true, false} {
				text, err := e.PersonPrompt(reference, 2000)
				if err != nil || !strings.Contains(text, castStyleStart+tc.want+castStyleEnd) || containsAny(text, "不能穿原片服装", "被替换人物的长相、发型和服装", "整套穿着和配饰全部换成", "只换脸") {
					t.Errorf("%s: %s %v", q, text, err)
					continue
				}
				next := agentIdentityInstructions(facePlan{EditVideo: "@视频1", Prompt: text}, ref, "改成8秒", false)
				updated, err := next.PersonPrompt(reference, 2000)
				if err != nil || strings.Count(updated, castStyleStart+tc.want+castStyleEnd) != 1 || strings.Count(updated, "其余造型") != 1 {
					t.Error(q, updated, err)
				}
			}
		}
	}
}

func TestMultiPortraitMatchingDoesNotBorrowOtherStyles(t *testing.T) {
	e := EditInstructions{Source: "视频1"}
	e.AddPerson("女生", "图片1")
	e.AddPerson("眼镜女生", "图片2")
	if err := e.Request("眼镜女生保留原片发型，台词：“女生保留原片服装。”"); err != nil {
		t.Fatal(err)
	}
	if style := e.alias.shown(e.castStyle); style != castStyleStart+"眼镜女生保留原片发型"+castStyleEnd {
		t.Fatal(style)
	}
}

func TestAppendedCastStyleOnlyReplacesGeneratedDefaults(t *testing.T) {
	e := EditInstructions{Source: "视频1", Notes: []string{"顾客保持原样"}}
	e.AddPerson("女主", "图片1")
	e.AddPerson("男主", "图片2")
	e.AddPerson("店员", "图片3")
	for _, reference := range []bool{true, false} {
		for _, limit := range []int{185, 300, 2000} {
			p, err := e.PersonPrompt(reference, limit)
			if err != nil {
				t.Fatal(err)
			}
			const words = "台词：“店员只换脸，女主保留原片衣服。”"
			in := JobInput{Kind: "video", Feature: "remake", Prompt: p + remakeNoteMarker + "女主保留原片服装，男主保留原片发型，店员只换脸，" + words}
			PrepareVideoPrompt(&in)
			once := in.Prompt
			PrepareVideoPrompt(&in)
			if once != in.Prompt || !strings.Contains(once, "女主保留原片服装，男主保留原片发型，店员保留原片发型、身形、服装"+castStyleEnd) ||
				!strings.Contains(once, "店员换主体，"+words) || !strings.Contains(once, "顾客保持原样") || containsAny(once, defaultPersonRule, "不参考其中被替换人物的长相、", "整套穿着和配饰全部换成") {
				t.Fatal(limit, reference, in.Prompt)
			}
			manual := strings.Replace(p, defaultPersonRule, "女主穿蓝色夹克。", 1) + remakeNoteMarker + "男主保留原片发型"
			if normalizeSubjectNote(manual) != manual {
				t.Fatal("rewrote manual directions")
			}
		}
	}
}
