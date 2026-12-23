package core

import (
	"strings"
	"testing"
)

func TestMultiPortraitListsFollowNamedOrder(t *testing.T) {
	have := map[string]bool{"视频1": true, "图片1": true, "图片2": true, "图片3": true}
	cast := []faceReference{{"男主", "@图片1"}, {"店员", "@图片2"}, {"女主", "@图片3"}}
	wrong := []faceReference{{"男主", "@图片3"}, {"店员", "@图片2"}, {"女主", "@图片1"}}
	for _, q := range []string{
		"女主、男主和店员分别换成图3、图1和图2",
		"请把@视频1中的女主角、男主角、店员分别替换为@图片3、@图片1、@图片2中的人物",
		"用@图片３、@图片１、@图片２分别替换女主、男主、店员",
	} {
		for i, faces := range [][]faceReference{cast, wrong, cast[:2]} {
			e := EditInstructions{Source: "视频1", people: faces}
			p, err := e.PersonPrompt(true, 2000)
			if err != nil {
				t.Fatal(err)
			}
			ok := i == 0
			if err := e.Request(q); (err == nil) != ok {
				t.Errorf("remake case %d: %s %v", i, q, err)
			}
			if err := CheckReplacementPhotos(p+remakeNoteMarker+q, []string{"p1", "p2", "p3"}); (err == nil) != ok {
				t.Errorf("submission case %d: %s %v", i, q, err)
			}
			reply := PrepareAgentVideoPlan(portraitCard("", faces...), q+editMark, have)
			// The list tells the Agent whom a plan forgot.
			if planFence.MatchString(reply) != (ok || i == 2) || i == 2 && !strings.Contains(reply, "女主主体替换为@图片3") {
				t.Errorf("agent case %d: %s", i, q)
			}
		}
	}
}

func TestMultiPortraitPartialCast(t *testing.T) {
	cast := []faceReference{{"男主", "@图片1"}, {"女主", "@图片2"}, {"店员", "@图片3"}}
	for _, q := range []string{"只换女主和男主", "只替换男主、女主", "仅将女主和男主分别替换为图片2、图片1"} {
		for i, faces := range [][]faceReference{cast[:2], cast, cast[:1], cast[1:]} {
			e := EditInstructions{Source: "视频1", people: faces}
			if err := e.Request(q); (err == nil) != (i == 0) {
				t.Errorf("case %d %s %v", i, q, err)
			}
		}
	}
	for _, q := range []string{"保留女主和店员", "店员和男主保持原样", "女主、男主、店员分别用图2、图1", "女主、男主和店员分别用图2、图1、图2"} {
		e := EditInstructions{Source: "视频1", people: cast}
		if err := e.Request(q); err == nil {
			t.Errorf("accepted %s", q)
		}
	}
	for _, q := range []string{"不要只换男主和女主", "女主和男主的衣服保持原样", "台词：“只换男主和女主。”", "女主和男主分别使用图1和图2的外套", "保留女主和店员的台词", "只替换女主和男主的背景音乐"} {
		e := EditInstructions{Source: "视频1", people: cast}
		if err := e.Request(q); err != nil {
			t.Error(q, err)
		}
	}
}

func TestMultiPortraitRejectsCollectiveRoles(t *testing.T) {
	for _, role := range []string{"三人", "4位演员", "三个人物", "女主、男主、店员", "女主和男主及店员", "三位女生主体"} {
		e := EditInstructions{Source: "视频1"}
		e.AddPerson(role, "图片1")
		if p, err := e.PersonPrompt(true, 2000); err == nil || p != "" {
			t.Error("group treated as one portrait", role)
		}
	}
	for _, role := range []string{"三人中间的女生", "穿白衣和黑裤的店员", "女主和男主之间的孩子"} {
		e := EditInstructions{Source: "视频1"}
		e.AddPerson(role, "图片1")
		if p, err := e.PersonPrompt(true, 2000); err != nil || !strings.Contains(p, role+"主体替换为@图片1") {
			t.Error(role, err)
		}
	}
}

func TestMultiPortraitCountAndTurnOrder(t *testing.T) {
	faces := []faceReference{{"女主", "@图片3"}, {"男主", "@图片1"}, {"店员", "@图片2"}}
	have := map[string]bool{"视频1": true, "图片1": true, "图片2": true, "图片3": true}
	for _, q := range []string{"把三个人都换掉", "3位演员全部替换", "请将@视频1里的这三人都换掉"} {
		if checkPortraitLists(q, faces) != "" || checkPortraitLists(q, faces[:2]) == "" {
			t.Error(q)
		}
		plain := "```plan\n" + `{"kind":"video","prompt":"参考@视频1复刻。"}` + "\n```"
		if planFence.MatchString(PrepareAgentVideoPlan(plain, q, have)) {
			t.Error("cast omitted", q)
		}
	}
	// Words to be said name no material, even between mistyped quotes.
	if q := MaterialQuestion(JobInput{Prompt: "女主说：“图片2是女主“，女主换成第一张图"}, nil); q != "女主说：“图片2是女主”，女主换成@图片1" {
		t.Error(q)
	}
	input := JobInput{Prompt: "女主、男主、店员分别用第一张图、第二张图、第三张图", Assets: []string{"c", "a", "b"}}
	input.Prompt = MaterialQuestion(input, map[string]string{"a": "图片1", "b": "图片2", "c": "图片3"})
	for _, ok := range []bool{true, false} {
		if !ok {
			faces[0].Image, faces[1].Image = faces[1].Image, faces[0].Image
		}
		reply := PrepareAgentVideoPlan(portraitCard("", faces...), "复刻换人"+editMark, have)
		got := (AgentMemory{}).CheckPlanSources(reply, input, have, "", "a", "b", "c")
		if planFence.MatchString(got) != ok {
			t.Fatal(ok, got)
		}
	}
}

func TestMultiPortraitPositiveAndNegativeCommands(t *testing.T) {
	for _, q := range []string{"女主、男主和店员分别用@图片3、@图片1和@图片2", "分别使用@图片1和@图片2", "分别参考@图片1和@图片2"} {
		for _, ref := range sourceRequests(q) {
			if ref.exclude || !ref.require {
				t.Error(q, ref)
			}
		}
		use := MaterialUse{WithoutImage: true}
		use.materialRules(q)
		if use.WithoutImage {
			t.Error(q)
		}
	}
	for _, q := range []string{"别用@图片1", "请别用@图片1", "别参考@图片1", "分别用@图片1和@图片2，别用@图片3"} {
		refs := sourceRequests(q)
		if len(refs) == 0 || !refs[len(refs)-1].exclude {
			t.Error(q, refs)
		}
	}
}
