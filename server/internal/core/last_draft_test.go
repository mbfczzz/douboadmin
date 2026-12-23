package core

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// turnPlan is one Agent turn: what the user asks and how the model answers.
func turnPlan(t *testing.T, m *AgentMemory, question, prompt, notes string, faces ...faceReference) (string, string) {
	t.Helper()
	have := map[string]bool{"视频1": true, "图片1": true, "图片2": true, "图片3": true}
	body := map[string]any{"kind": "video", "editVideo": "@视频1", "prompt": prompt, "editNotes": notes, "faceReplacement": faceReplacement{VideoMode: "motion", Faces: faces}}
	reply := m.PrepareVideoPlan("```plan\n"+string(Data(body))+"\n```", question, have)
	var got struct{ Prompt, EditPrompt string }
	if block := planFence.FindStringSubmatch(reply); len(block) < 3 || json.Unmarshal([]byte(block[2]), &got) != nil {
		t.Fatalf("%s: no plan\n%s", question, reply)
	}
	m.Draft = MemoryWork{JobID: "draft", Kind: "video", Prompt: got.Prompt}
	return got.Prompt, got.EditPrompt
}

// asksFor is the directions in a prompt, sorted, with its lines to be said.
func asksFor(prompt string) []string {
	list := append(rowNotes(prompt), draftKeeps(prompt)...)
	if row := dialogueRow(prompt); row != "" {
		list = append(list, rowLead+row)
	}
	slices.Sort(list)
	return list
}

const shortPlan = "编辑@视频1。人物替换。"

// The model sees its last plan whole. On a follow-up it may copy that or
// write a short one, and note only what is new or nothing: whatever it does,
// the earlier directions stay, but those the user replaces or takes back.
func TestFollowUpKeepsEarlierDirections(t *testing.T) {
	const first = "背景换成海边|旁白：“大家好，欢迎”|店员保持原样|头发染成红色|音乐换成轻快的|把招牌改成“欢迎光临，里面请”|桌上的杯子换成@图片2|台词：“第一句”；“第二句”"
	const asked = "背景换成海边，旁白：“大家好，欢迎”，店员保持原样，头发染成红色，音乐换成轻快的，把招牌改成“欢迎光临，里面请”，台词改成“第一句”“第二句”"
	face, marks, drafts := faceReference{"女主", "@图片1"}, []string{editMark, ""}, [2]AgentMemory{} // an edit, a remake
	for i, mark := range marks {
		turnPlan(t, &drafts[i], "复刻原片：女主换成@图片1，"+asked+mark, shortPlan+"桌上的杯子换成@图片2。", asked, face)
	}
	for _, tc := range []struct{ next, without, with string }{
		{"戴墨镜", "", "戴墨镜"},
		{"再加一只猫", "", "再加一只猫"},
		{"背景虚化一点", "", "背景虚化一点"},
		{"音乐小声一点", "", "音乐小声一点"},
		{"招牌改大一点", "", "招牌改大一点"},
		{"背景不变，戴墨镜", "", "戴墨镜"}, // as in the last version
		{"背景换成雪山", "背景换成海边", "背景换成雪山"},
		{"头发不变，背景换成雪山", "背景换成海边", "背景换成雪山"},
		{"头发染成金色", "头发染成红色", "头发染成金色"},
		{"旁白：“欢迎光临”", "旁白：“大家好，欢迎”", "旁白：“欢迎光临”"},
		{"静音", "旁白：“大家好，欢迎”|音乐换成轻快的|台词：“第一句”；“第二句”", "静音"},
		{"背景不换了", "背景换成海边", ""},
		{"背景恢复原来的，戴墨镜", "背景换成海边", "戴墨镜"},
		{"不要旁白了", "旁白：“大家好，欢迎”", "不要旁白了"},
		{"头发不染了", "头发染成红色", ""},
		{"招牌不用改了", "把招牌改成“欢迎光临，里面请”", ""},
		{"杯子不换了", "桌上的杯子换成@图片2", ""},
		{"店员不用保持了", "店员保持原样", ""},
		{"台词不要了", "台词：“第一句”；“第二句”", "台词不要了"},
		{"都不要了，只换人", first, ""},
		{"衣服很好", "", ""},
		{"背景还是原来的", "", ""}, // it did not take: keep asking for it
	} {
		var want []string
		for _, line := range strings.Split(first, "|") {
			if !slices.Contains(strings.Split(tc.without, "|"), line) {
				want = append(want, line)
			}
		}
		if tc.with != "" {
			want = append(want, tc.with)
		}
		slices.Sort(want)
		t.Run(tc.next, func(t *testing.T) {
			t.Parallel()
			for i, mark := range marks {
				for _, plan := range []string{drafts[i].Draft.Prompt, shortPlan} {
					for _, notes := range []string{"", tc.next} {
						m := drafts[i]
						prompt, edit := turnPlan(t, &m, "复刻原片："+tc.next+mark, plan, notes, face)
						for _, text := range []string{prompt, edit} {
							if got := asksFor(text); !slices.Equal(got, want) || strings.Contains(text, "复刻原片") {
								t.Errorf("over %.12s, noted %q\n got %q\nwant %q", plan, notes, got, want)
							}
						}
					}
				}
			}
		})
	}
}

// The user's words of this turn win over an old list the model repeats, and
// a cancel nobody can place is left to the model.
func TestModelRepeatsItsOldNotes(t *testing.T) {
	face := faceReference{"女主", "@图片1"}
	const asked = "背景换成海边，上衣换成白衬衫，戴墨镜"
	for _, tc := range []struct{ next, notes, want string }{
		{"背景换成雪山", asked + "，背景换成雪山", "上衣换成白衬衫|戴墨镜|背景换成雪山"},
		{"衣服换成蓝色", asked + "，衣服换成蓝色", "上衣换成衬衫|戴墨镜|背景换成海边|衣服换成蓝色"},
		{"墨镜不戴了", asked, "上衣换成白衬衫|背景换成海边"},
		{"时长改成8秒", "", "上衣换成白衬衫|戴墨镜|背景换成海边"}, // told by the job's settings
		{"不要大海", "上衣换成白衬衫，戴墨镜", "上衣换成白衬衫|戴墨镜"},
		{"眼镜不好看", "墨镜不戴了", "上衣换成白衬衫|背景换成海边"},
		{"背景换成雪山", "背景为雪山，头发自然", "上衣换成白衬衫|头发自然|戴墨镜|背景为雪山"},
	} {
		for _, copied := range []bool{true, false} {
			m := AgentMemory{}
			draft, _ := turnPlan(t, &m, "女主换成@图片1，"+asked+editMark, shortPlan, asked, face)
			plan := shortPlan
			if copied && tc.next != "不要大海" { // it leaves the background out there
				plan = draft
			}
			_, edit := turnPlan(t, &m, tc.next+editMark, plan, tc.notes, face)
			if got := strings.Join(asksFor(edit), "|"); got != tc.want {
				t.Errorf("%s, noted %s: got %q, want %q", tc.next, tc.notes, got, tc.want)
			}
		}
	}
}

// What the user wants left alone holds on the next turn too, but where that
// is on the same thing.
func TestSceneLeftAloneUntilItIsNamed(t *testing.T) {
	face := faceReference{"女主", "@图片1"}
	for _, row := range []string{
		"背景别动 / 戴墨镜 / 戴墨镜|背景别动",
		"背景别动 / 背景里的女生去掉 / 背景别动|背景里的女生去掉",
		"保留原来的背景 / 背景里的招牌去掉 / 保留原来的背景|背景里的招牌去掉",
		"背景别动 / 背景换成海边 / 背景换成海边",
		"背景别动 / 背景虚化一点 / 背景虚化一点",
		"镜头不要动 / 背景换成海边 / 背景换成海边|镜头不要动",
		"镜头不要动 / 镜头推近 / 镜头推近",
	} {
		part := strings.Split(row, " / ")
		for _, copied := range []bool{true, false} {
			m := AgentMemory{}
			draft, _ := turnPlan(t, &m, "女主换成@图片1，"+part[0]+editMark, shortPlan, "", face)
			plan := shortPlan
			if copied {
				plan = draft
			}
			prompt, edit := turnPlan(t, &m, part[1]+editMark, plan, "", face)
			for _, text := range []string{prompt, edit} {
				if got := strings.Join(asksFor(text), "|"); got != part[2] {
					t.Errorf("%s, then %s (copied %v): got %q, want %q", part[0], part[1], copied, got, part[2])
				}
			}
		}
	}
}

// Someone else is put in: the look asked for the last person goes with them,
// unless they stay beside; so does the rest. The model may leave the old row in
// its copy.
func TestAnotherPhotoKeepsTheScene(t *testing.T) {
	const asked = "背景换成海边，旁白：“大家好”，男主保持原样，头发染成红色，女主穿风衣，桌上的杯子换成@图片2"
	her, new, him := faceReference{"女主", "@图片1"}, faceReference{"女主", "@图片3"}, faceReference{"男主", "@图片3"}
	for _, tc := range []struct {
		next, want string
		faces      []faceReference
	}{
		{"女主换成@图片3", "旁白：“大家好”|桌上的杯子换成@图片2|男主保持原样|背景换成海边", []faceReference{new}},
		{"换成@图片3这个人", "旁白：“大家好”|桌上的杯子换成@图片2|男主保持原样|背景换成海边", []faceReference{new}},
		{"男主也换成@图片3", "女主头发染成红色|女主穿风衣|旁白：“大家好”|桌上的杯子换成@图片2|背景换成海边", []faceReference{her, him}},
		{"整个人都要换", "头发染成红色|女主穿风衣|旁白：“大家好”|桌上的杯子换成@图片2|男主保持原样|背景换成海边", []faceReference{her}},
	} {
		for _, copied := range []bool{true, false} {
			m := AgentMemory{}
			draft, _ := turnPlan(t, &m, "女主换成@图片1，"+asked+editMark, shortPlan+"桌上的杯子换成@图片2。", asked, her)
			plan := shortPlan
			if copied {
				plan = draft
			}
			prompt, edit := turnPlan(t, &m, tc.next+editMark, plan, "", tc.faces...)
			for _, text := range []string{prompt, edit} {
				want := strings.Split(tc.want, "|")
				slices.Sort(want)
				if got := asksFor(text); !slices.Equal(got, want) || !samePortraitCast(renderedPortraits(text), tc.faces) {
					t.Errorf("%s (copied %v)\n got %q\nwant %q\n%s", tc.next, copied, got, want, text)
				}
			}
		}
	}
}

// To keep someone after a swap is to keep them as the last version has them.
// To keep the original's person, or either in the first request, is refused.
func TestKeepingThePersonOfTheLastVersion(t *testing.T) {
	woman, man := faceReference{"女主", "@图片1"}, faceReference{"男主", "@图片2"}
	have := map[string]bool{"视频1": true, "图片1": true, "图片2": true}
	last := AgentMemory{}
	turnPlan(t, &last, "女主换成@图片1，男主换成@图片2"+editMark, shortPlan, "", woman, man)
	for asked, want := range map[string]string{
		"人物不变，背景换成海边": "背景换成海边", "女主不变，男主戴墨镜": "男主戴墨镜", "女主保持原样，背景换成海边": "背景换成海边",
		"只换背景，换成海边": "背景换成海边", "只换女主的衣服，换成红色": "女主的衣服换成红色", "只换装，换成红裙": "换成红裙", "旁白：“人物不变”": "旁白：“人物不变”",
	} {
		for _, noted := range []string{"", want} {
			m := last
			prompt, edit := turnPlan(t, &m, asked+editMark, shortPlan, noted, woman, man)
			if strings.Join(asksFor(prompt), "；") != want || strings.Join(asksFor(edit), "；") != want {
				t.Errorf("%s, noted %q: %q", asked, noted, asksFor(prompt))
			}
		}
	}
	body := map[string]any{"kind": "video", "editVideo": "@视频1", "prompt": shortPlan, "faceReplacement": faceReplacement{VideoMode: "motion", Faces: []faceReference{woman, man}}}
	made := func(m AgentMemory, asked string) string {
		return m.PrepareVideoPlan("```plan\n"+string(Data(body))+"\n```", asked+editMark, have)
	}
	refused := func(m AgentMemory, asked string) bool { return !planFence.MatchString(made(m, asked)) }
	for _, asked := range []string{"保留原人物，背景换成海边", "保留原片人物，女主戴墨镜", "女主不换，背景换成海边"} {
		if !refused(last, asked) {
			t.Error("made all the same:", asked)
		}
	}
	if !refused(AgentMemory{}, "人物不变，背景换成海边") {
		t.Error("made at first")
	}
	// Without a last version she stays the original's.
	if got := made(AgentMemory{}, "女主不变，男主换成@图片2"); !strings.Contains(got, "男主主体替换为@图片2") || strings.Contains(got, "@图片1") {
		t.Error(got)
	}
}
