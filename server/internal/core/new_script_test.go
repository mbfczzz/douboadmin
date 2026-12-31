package core

import (
	"strings"
	"testing"
)

const (
	oldScript = "图里是女主\n男：你怎么又加班？\n女：因为项目明天就要交。\n以上是台词，给我出一个多镜头的完整视频"
	newLines  = "图里是女主\n男：这套房子写的是你的名字。\n女：你就不怕我走吗？\n以上是台词，给我出一个剧情反转，多镜头，有运镜的完整视频"
)

// dramaOf is a project whose drama has one part made.
func dramaOf(t *testing.T) (AgentMemory, map[string]string) {
	t.Helper()
	names := map[string]string{"p1": "图片1", "p2": "图片2"}
	m := AgentMemory{}
	in := JobInput{Kind: "chat", Purpose: "agent", Prompt: oldScript, Assets: []string{"p1"}, AgentTurn: &AgentTurn{Film: true}}
	plan := "好。\n```plan\n" + `{"kind":"video","title":"加班之夜","duration":15,"ratio":"9:16","resolution":"720p","prompt":"【约束】结尾反转只用一张银行卡；全程同一间客厅。\n@图片1 是女主。男开口说：“你怎么又加班？”女开口说：“因为项目明天就要交。”","part":1,"film":{"title":"加班之夜","cast":[{"name":"女主","look":"长发","image":"@图片1"}],"parts":[{"title":"一","seconds":15,"story":"她加班"},{"title":"二","seconds":15,"story":"他等她"}]}}` + "\n```"
	m.Observe(Job{ID: "a", Input: in, Result: plan, Status: "succeeded"}, names)
	m.Observe(Job{ID: "b", Input: JobInput{Kind: "video", Mode: "omni_ref", Part: 1, Prompt: "@图片1 是女主。男开口说：“你怎么又加班？”", Assets: []string{"p1"}, Duration: 15}, Status: "succeeded"}, names)
	if m.Film == nil || m.made() != 1 {
		t.Fatal("no drama", m.Film, m.made())
	}
	return m, names
}

func TestANewScriptIsAFilmOfItsOwn(t *testing.T) {
	m, names := dramaOf(t)
	for q, c := range map[string]struct {
		files []string
		own   bool
	}{
		newLines: {[]string{"p2"}, true},
		"独立视频，不要扯其他\n" + newLines: {[]string{"p2"}, true},
		"不要和其他视频混合，这是独立的新视频":      {nil, true},
		"这是一个新的视频，不要跟其他的弄混了":      {nil, true},
		"第2段用这个\n" + newLines:     {[]string{"p2"}, false},
		"接着拍\n" + newLines:        {[]string{"p2"}, false},
		oldScript:                 {[]string{"p1"}, true}, // all of its lines once more, and the video of them
		"不要接上一段的尾帧，重新开场":          {nil, false},
		"女主换这件衣服":                 {[]string{"p2"}, false},
		"男：你好\n女：你好呀\n台词改成这个":     {nil, false},
		"不要把女主和其他人混在一起":           {nil, false},
	} {
		in := JobInput{Kind: "chat", Purpose: "agent", Prompt: AsGiven(q), Assets: c.files, AgentTurn: &AgentTurn{Film: true}}
		if got := m.ForTurn(in, names).Aside(); got != c.own {
			t.Errorf("%q: beside the drama %v, want %v", q, got, c.own)
		}
	}
}

func TestTheNewFilmStaysItsOwn(t *testing.T) {
	m, names := dramaOf(t)
	say := func(id, q string, files ...string) JobInput {
		return JobInput{Kind: "chat", Purpose: "agent", Prompt: q, Assets: files, AgentTurn: &AgentTurn{Film: true}}
	}
	plan := "好。\n```plan\n" + `{"kind":"video","title":"房子","duration":20,"prompt":"@图片2 是女主。男开口说：“这套房子写的是你的名字。”女开口说：“你就不怕我走吗？”"}` + "\n```"
	m.Observe(Job{ID: "c", Input: say("c", newLines, "p2"), Result: plan, Status: "succeeded"}, names)
	for _, q := range []string{"男人第一段台词漏掉了", "你又搞乱了", "扯到上个视频去了", "不要和其他视频混合，这是独立的新视频", "前后不要留白", "不要有卡"} {
		now := m.ForTurn(say("d", q), names)
		if !now.Aside() || now.Draft.Title != "房子" {
			t.Errorf("%q goes back to the drama: %v %q", q, now.Aside(), now.Draft.Title)
		}
	}
	for _, q := range []string{"接着拍第2段", "继续拍那部剧的下一段"} {
		if m.ForTurn(say("d", q), names).Aside() {
			t.Errorf("%q does not go on with the drama", q)
		}
	}
}

func TestNewLinesInAnOrdinaryProject(t *testing.T) {
	names := map[string]string{"p1": "图片1", "p2": "图片2"}
	m := AgentMemory{}
	in := JobInput{Kind: "chat", Purpose: "agent", Prompt: oldScript, Assets: []string{"p1"}}
	m.Observe(Job{ID: "a", Input: in, Result: "好。\n```plan\n" + `{"kind":"video","title":"加班","duration":15,"prompt":"@图片1 是女主。男开口说：“你怎么又加班？”女开口说：“因为项目明天就要交。”"}` + "\n```"}, names)
	in.Prompt, in.Assets = AsGiven(newLines), []string{"p2"}
	if !m.NewBrief(in, names) {
		t.Error("the new script goes on with the last one")
	}
	m.Subtitle = -1
	if m.ForTurn(in, names).Subtitle != -1 {
		t.Error("captions are back in the next film")
	}
	in.Prompt = AsGiven(oldScript)
	if m.newScript(in, names) {
		t.Error("the same script is taken for a new one")
	}
	if strings.Contains(m.ForTurn(JobInput{Kind: "chat", Prompt: AsGiven(newLines), Assets: []string{"p2"}}, names).Note(in, nil), "加班") {
		t.Error("the last script is told again")
	}
}
