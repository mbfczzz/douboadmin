package core

import (
	"encoding/json"
	"strings"
	"testing"
)

func portraitCard(notes string, faces ...faceReference) string {
	return "```plan\n" + string(Data(map[string]any{
		"kind": "video", "prompt": "参考@视频1。", "editVideo": "@视频1", "editNotes": notes,
		"faceReplacement": faceReplacement{VideoMode: "motion", Faces: faces},
	})) + "\n```"
}

func TestPortraitScopeChecksBothEntryPointsAndAppendedNotes(t *testing.T) {
	have := map[string]bool{"视频1": true, "图片1": true, "图片2": true}
	woman, man := faceReference{"女主", "@图片1"}, faceReference{"男主", "@图片2"}
	card := portraitCard("", woman, man)
	e := EditInstructions{Source: "视频1"}
	e.AddPerson(woman.Role, woman.Image)
	e.AddPerson(man.Role, man.Image)
	ref, _ := e.PersonPrompt(true, 2000)
	edit, _ := e.PersonPrompt(false, 125)
	for _, q := range []string{
		"只换女主", "只换女主的脸", "只替换女主角，其他人不动", "这次只把@视频1里的女主换成@图片1",
		"男主、店员保持原样", "店员、男主不换",
		"保留男主", "男主不要换，女主换成@图片1", "女主用@图片1，男主不换", "男主保持不变",
	} {
		both := e
		if err := both.Request(q); err == nil {
			t.Error("remake accepted extra role", q)
		}
		for _, p := range []string{ref, edit} {
			if err := CheckReplacementPhotos(p+remakeNoteMarker+q, []string{"a", "b"}); err == nil {
				t.Error("accepted conflicting appended note", q)
			}
		}
		// The Agent leaves out whom the plan puts in too many.
		if got := PrepareAgentVideoPlan(card, q+editMark, have); !strings.Contains(got, "将@视频1中的女主主体替换为@图片1") || strings.Contains(got, "@图片2") {
			t.Error("agent accepted extra role", q, got)
		}
		if got := PrepareAgentVideoPlan(portraitCard("", woman), q+editMark, have); !planFence.MatchString(got) {
			t.Error("allowed actor rejected", q, got)
		}
	}
	for _, q := range []string{"女主换成@图片1，男主换成@图片1", "女主换成@图片1，男主也换成@图片1", "用@图片1替换男主"} {
		for _, draft := range []string{card, portraitCard("", woman)} {
			if got := PrepareAgentVideoPlan(draft, q+editMark, have); planFence.MatchString(got) {
				t.Error("wrong actor for the selected photo", q, got)
			}
		}
		if err := CheckReplacementPhotos(ref+remakeNoteMarker+q, []string{"a", "b"}); err == nil {
			t.Error("accepted conflicting portrait assignment", q)
		}
	}
	if got := PrepareAgentVideoPlan(portraitCard("", man), "只换女主"+editMark, have); planFence.MatchString(got) {
		t.Error("wrong actor", got)
	}
	for _, q := range []string{
		"不要只换女主，两人都替换", "只换女主和男主", "女主的台词不变，保留男主的声音",
		"男主、女主的台词不变", "男主也换成@图片1的衣服",
		"台词：“只换女主，男主不换。”", "旁白：只换女主，男主不换。", "女主只换发型，男主按原来的动作走",
	} {
		if err := CheckReplacementPhotos(ref+remakeNoteMarker+q, []string{"a", "b"}); err != nil {
			t.Error(q, err)
		}
	}
}

func TestPortraitGroupLabelsCannotHideSharedFile(t *testing.T) {
	for _, name := range []string{"男女主", "两人", "男主和女主", "女主角、男主角", "两位女生"} {
		e := EditInstructions{Source: "视频1"}
		e.AddPerson(name, "图片1")
		if got, err := e.PersonPrompt(false, 2000); got != "" || err == nil {
			t.Error(name)
		}
		got := PrepareAgentVideoPlan(portraitCard("", faceReference{name, "@图片1"}), "换人"+editMark, map[string]bool{"图片1": true, "视频1": true})
		if planFence.MatchString(got) || !strings.Contains(got, "拆分角色") {
			t.Error(name, got)
		}
	}
	owners := PortraitOwners{}
	if err := owners.Bind("两人中左侧的女生", "图片1"); err != nil {
		t.Error(err)
	}
}

func TestPortraitOnlyExplicitReassignmentRemovesOldKeep(t *testing.T) {
	woman, man := faceReference{"女主", "@图片1"}, faceReference{"男主", "@图片2"}
	have := map[string]bool{"视频1": true, "图片1": true, "图片2": true}
	card := portraitCard("男主、店员保持原样", woman, man)
	reply := PrepareAgentVideoPlan(card, "女主换成@图片1，男主也换成@图片2"+editMark, have)
	ref, edit := personPlan(t, reply)
	for _, text := range []string{ref, edit} {
		if !strings.Contains(text, "男主主体替换为@图片2") || !strings.Contains(text, "店员保持原样") ||
			containsAny(text, "男主、店员保持原样", "男主保持原样") {
			t.Error(text)
		}
	}
	for _, q := range []string{"继续上一版", "台词：“男主换成@图片2。”"} {
		if got := PrepareAgentVideoPlan(portraitCard("男主保持原样", woman, man), q+editMark, have); planFence.MatchString(got) {
			t.Error("contradictory keep", got)
		}
	}
}

func TestPortraitTimingRevisionComparesStructuredCast(t *testing.T) {
	e := EditInstructions{Source: "视频1"}
	e.AddPerson("女主", "图片2")
	e.AddPerson("男主", "图片1")
	woman, man := faceReference{"女主", "@图片2"}, faceReference{"男主", "@图片1"}
	for _, mode := range []bool{true, false} {
		previous, _ := e.PersonPrompt(mode, 2000)
		m := AgentMemory{Draft: MemoryWork{JobID: "old", Kind: "video", Prompt: previous}}
		q := "调整到8秒"
		restore := func(card string) string {
			return m.RestorePlan(card, JobInput{Kind: "chat", Prompt: q}, q)
		}
		if got := restore(portraitCard("", faceReference{"女主", "@图片1"}, faceReference{"男主", "@图片2"})); planFence.MatchString(got) {
			t.Error(got)
		}
		for _, card := range []string{portraitCard("", man, woman), portraitCard("", woman)} { // another order, or one forgotten
			var plan struct{ FaceReplacement faceReplacement }
			block := planFence.FindStringSubmatch(restore(card))
			if block == nil || json.Unmarshal([]byte(block[2]), &plan) != nil || !samePortraitCast(plan.FaceReplacement.Faces, []faceReference{woman, man}) {
				t.Error(card, block)
			}
		}
		q = "改成8秒，只换女主"
		if got := restore(portraitCard("", woman)); !planFence.MatchString(got) {
			t.Error("explicit cast revision ignored", got)
		}
	}
}
