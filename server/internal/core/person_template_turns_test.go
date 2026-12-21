package core

import (
	"encoding/json"
	"strings"
	"testing"
)

func personPlan(t *testing.T, reply string) (prompt, edit string) {
	t.Helper()
	block := planFence.FindStringSubmatch(reply)
	var p struct{ Prompt, EditPrompt string }
	if len(block) < 3 || json.Unmarshal([]byte(block[2]), &p) != nil {
		t.Fatal(reply)
	}
	return p.Prompt, p.EditPrompt
}

// A model's own 【约束】 never adds people kept as they are (only ours does),
// and a part binding a face with another material keeps that material.
func TestModelConstraintsAreNotKeptPeople(t *testing.T) {
	have := map[string]bool{"视频1": true, "图片1": true, "图片2": true}
	q := "复刻这个视频，把女主换成@图片1" + editMark
	body := `{"kind":"video","editVideo":"@视频1","prompt":"参考@视频1复刻。\n【约束】女主形象保持不变，@图片1 的女主手持@图片2 的杯子，不出现原片人物。\n女主使用@图片1。","faceReplacement":{"videoMode":"motion","faces":[{"role":"女主","image":"@图片1"}]}}`
	ref, edit := personPlan(t, PrepareAgentVideoPlan("```plan\n"+body+"\n```", q, have))
	for _, s := range []string{ref, edit} {
		if strings.Contains(s, "形象保持不变") || !strings.Contains(s, "被替换角色不能出现原脸") || !strings.Contains(s, "@图片2 的杯子") {
			t.Fatal(s)
		}
	}
	if !strings.Contains(ref, "不参考其中被替换人物的长相和服装") {
		t.Fatal(ref)
	}
}

// Kept people come back on the next turn, changes stay changes, and an
// edit draft fed back does not repeat its own outfit rule.
func TestPersonDraftRowsOnTheNextTurn(t *testing.T) {
	have := map[string]bool{"视频1": true, "图片1": true, "图片2": true, "图片3": true}
	q := "把@视频1的女主换成@图片1" + editMark
	body := `{"kind":"video","editVideo":"@视频1","editNotes":"男主的脸保持不变","prompt":"编辑@视频1。女主换成@图片1。桌上的杯子换成@图片2，其余保持原样。女主穿@图片3的裙子。","faceReplacement":{"videoMode":"motion","faces":[{"role":"女主","image":"@图片1"}]}}`
	got := PrepareAgentVideoPlan("```plan\n"+body+"\n```", q+"，女主穿@图片3的裙子", have)
	for round := 0; round < 2; round++ {
		ref, edit := personPlan(t, got)
		for _, s := range []string{ref, edit} {
			constraints := strings.Split(strings.SplitN(s, "【约束】", 2)[1], "\n")[0]
			if !strings.Contains(constraints, "男主的脸保持不变") || strings.Contains(constraints, "杯子") || strings.Contains(s, "@视频1中的原人物") ||
				strings.Count(s, "桌上的杯子换成@图片2，其余保持原样") != 1 || strings.Count(s, "不沿用原片服装") != 1 || strings.Count(s, "女主穿@图片3的裙子") != 1 {
				t.Fatalf("round %d: %s", round, s)
			}
		}
		// The next turn may start from either draft (确认生成 used the edit one).
		next := strings.Replace(body, `"editNotes":"男主的脸保持不变",`, "", 1)
		draft, _ := json.Marshal(edit)
		next = strings.Replace(next, `"编辑@视频1。女主换成@图片1。桌上的杯子换成@图片2，其余保持原样。女主穿@图片3的裙子。"`, string(draft), 1)
		got = PrepareAgentVideoPlan("```plan\n"+next+"\n```", q, have)
	}
}

// A 【声音】 row with a speaker: its lines are dialogue, not a direction.
func TestSoundRowSpeakerIsNotANote(t *testing.T) {
	ref := faceReplacement{Faces: []faceReference{{Role: "女主", Image: "@图片1"}}}
	plan := facePlan{EditVideo: "@视频1", Prompt: "参考@视频1复刻。\n【声音】保留原声，女主台词：“欢迎光临”"}
	e := agentIdentityInstructions(plan, ref, "把女主换成@图片1", false)
	if len(e.Notes) != 1 || e.Notes[0] != "保留原声" || e.Dialogue != "“欢迎光临”" {
		t.Fatal(e.Notes, e.Dialogue)
	}
	// Memory restores a material from our 【声音】 row, without the tag.
	if got := referenceClause("参考@视频1复刻。\n【声音】背景音乐使用@音频1。", "音频1"); got != "背景音乐使用@音频1。" {
		t.Fatal(got)
	}
}

// Only the face, with an outfit picture: the clothes change as well.
func TestFaceOnlyWithWardrobe(t *testing.T) {
	e := EditInstructions{Source: "视频1", Wardrobe: "@图片3"}
	e.AddPerson("女主", "图片2")
	e.Request("只换脸")
	ref, _ := e.PersonPrompt(true, 0)
	edit, _ := e.PersonPrompt(false, 0)
	if !strings.Contains(ref, "不参考其中被替换人物的长相和服装。") || !strings.Contains(edit, "【位置】全片中每次出镜的女主。") || !strings.Contains(edit, "衣着以@图片3为准") {
		t.Fatal(ref, edit)
	}
}

// The source sentence is found as clients read it: ＠ or no @ too.
func TestSourceLineAsClientsReadIt(t *testing.T) {
	for _, line := range []string{"参考＠视频1复刻", "编辑视频1，保留", "参考 @视频1"} {
		if !sourceLine(line, "视频1") {
			t.Error(line)
		}
	}
	if sourceLine("参考@视频10复刻", "视频1") || sourceLine("女主参考@视频1", "视频1") {
		t.Fatal("another video or a later mention")
	}
	if got := sourceFirst("【约束】全片一致。\n参考＠视频1复刻。", "视频1"); !strings.HasPrefix(got, "参考＠视频1复刻。\n【约束】") {
		t.Fatal(got)
	}
}
