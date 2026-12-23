package core

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

// Cards saved with the earlier layouts (reference, then edit): a timing-only
// revision keeps every direction the user gave in them.
func savedDrafts(t *testing.T) map[string][2]string {
	t.Helper()
	raw, err := os.ReadFile("testdata/person_drafts_2026_12.json")
	var rows map[string][2][]string
	if err != nil || json.Unmarshal(raw, &rows) != nil || len(rows) != 6 {
		t.Fatal(err, len(rows))
	}
	drafts := map[string][2]string{}
	for name, modes := range rows {
		drafts[name] = [2]string{strings.Join(modes[0], "\n"), strings.Join(modes[1], "\n")}
	}
	return drafts
}

func TestSavedDraftsKeepTheirDirections(t *testing.T) {
	notes := []string{"男主保持原样", "背景改为海边", "静音"}
	drafts := savedDrafts(t)
	for name, want := range map[string]EditInstructions{
		"whole":  {Notes: notes, NoCaptions: true},
		"outfit": {Notes: notes, KeepOutfit: true},
		"hair":   {KeepHair: true, Dialogue: "“你好”；“再见”"},
		"all":    {KeepHair: true, KeepBody: true, KeepOutfit: true},
		"cast":   {Notes: []string{"店员保持原样"}, castStyle: castStyleStart + "女主保留原片服装，男主保留原片发型" + castStyleEnd},
		"group":  {Notes: []string{"店员保持原样"}},
	} {
		want.Source = "视频1"
		switch name {
		case "whole":
			want.AddPerson("大衣女生", "图片1")
		case "cast", "group":
			want.AddPerson("女主", "图片1")
			want.AddPerson("男主", "图片2")
		default:
			want.AddPerson("女主", "图片1")
		}
		for i, draft := range drafts[name] {
			if !samePortraitCast(renderedPortraits(draft), want.people) {
				t.Fatal("cast", name, i)
			}
			plan := facePlan{EditVideo: "@视频1", Prompt: draft}
			want.say(&plan, draft, "改成十秒")
			got := agentIdentityInstructions(plan, faceReplacement{Faces: want.people}, "改成十秒", want.NoCaptions)
			slices.Sort(got.Notes)
			sorted := slices.Sorted(slices.Values(want.Notes))
			if !slices.Equal(got.Notes, sorted) || got.Dialogue != want.Dialogue || got.castStyle != want.castStyle || got.Wardrobe != "" ||
				got.KeepHair != want.KeepHair || got.KeepBody != want.KeepBody || got.KeepOutfit != want.KeepOutfit {
				t.Errorf("%s %d: %+v", name, i, got)
			}
			for _, reference := range []bool{true, false} {
				next, err := got.PersonPrompt(reference, MaxPlanPromptChars)
				if err != nil || containsAny(next, "优先完整替换", "【位置】", "以对应图中可见细节为准") {
					t.Error(name, i, err, next)
				}
			}
		}
	}
}

// A page still showing an older prompt appends the request to it.
func TestSavedDraftsTakeAnAppendedRequest(t *testing.T) {
	for i, draft := range savedDrafts(t)["group"] {
		in := JobInput{Kind: "video", Feature: "remake", Prompt: draft + remakeNoteMarker + "女主保留原片服装，男主只换脸"}
		PrepareVideoPrompt(&in)
		if !strings.Contains(in.Prompt, castStyleStart+"女主保留原片服装，男主保留原片发型、身形、服装"+castStyleEnd) || !strings.Contains(in.Prompt, "店员保持原样") ||
			containsAny(in.Prompt, defaultPersonRule, legacyFeatures, "不参考其中被替换人物的长相和服装") {
			t.Fatal(i, in.Prompt)
		}
	}
	for i, draft := range savedDrafts(t)["all"] {
		in := JobInput{Kind: "video", Feature: "remake", Prompt: draft + remakeNoteMarker + "只换脸，背景换成海边"}
		PrepareVideoPrompt(&in)
		if !strings.HasSuffix(in.Prompt, "换主体，背景换成海边") {
			t.Fatal(i, in.Prompt)
		}
	}
}
