package core

import (
	"strings"
	"testing"
)

const wholeScript = "图里是出镜女主\n男烦躁的说：我想搬走，但我不想先开口。怎么办\n女：那你就天天加班，别回来吃饭。\n男得意又心虚的表情：那最后就是她先开口，我什么都不用说。\n女：放下杯子，说，你还真信了，我说的是你自己。\n\n这是台词，给我出一个有反转的完整视频，台词一定要说完"

// partCard is a drama's plan of one part, as a reply has it.
func partCard(part, prompt string) string {
	return "好。\n```plan\n" + `{"kind":"video","title":"搬家","duration":14,"ratio":"9:16","resolution":"720p","prompt":"` + prompt + `","part":` + part +
		`,"film":{"title":"搬家","cast":[{"name":"女主","look":"长发"}],"parts":[{"title":"一","seconds":14,"story":"他问她"},{"title":"二","seconds":8,"story":"她泼水"}]}}` + "\n```"
}

func TestTheWholeScriptAgainEndsTheParts(t *testing.T) {
	names := map[string]string{"p1": "图片1", "p2": "图片2"}
	say := func(q string, files ...string) JobInput {
		return JobInput{Kind: "chat", Purpose: "agent", Prompt: q, Assets: files, AgentTurn: &AgentTurn{Film: true}}
	}
	first := partCard("1", "@图片1 是女主。男开口说：“我想搬走，但我不想先开口。怎么办”女开口说：“那你就天天加班，别回来吃饭。”")
	m := AgentMemory{}
	m.Observe(Job{ID: "a", Input: say(wholeScript, "p1"), Result: first, Status: "succeeded"}, names)
	if m.Film == nil || len(m.Given.Lines) != 4 {
		t.Fatalf("no drama, or not its lines: %+v", m.Given.Lines)
	}
	for q, c := range map[string]struct {
		files []string
		parts bool
	}{
		wholeScript:                    {[]string{"p2"}, false},
		strings.TrimSpace(wholeScript): {nil, false},
		"不要分段，一口气全做下来":                 {nil, false},
		"别分段了，做成一整条":                   {nil, false},
		"接着拍第2段":                       {nil, true},
		"第2段用这些台词\n" + wholeScript:     {[]string{"p2"}, true},
		"第一段的台词换成：\n男：你好\n女：你好呀，出一个视频": {nil, true},
		"女主换成短发": {nil, true},
		"台词漏了一句": {nil, true},
	} {
		now := m.ForTurn(say(q, c.files...), names)
		if got := now.Film != nil && !now.Aside(); got != c.parts {
			t.Errorf("%q: still in parts %v, want %v", q, got, c.parts)
		}
	}
	now := m.ForTurn(say("不要分段，一口气全做下来"), names)
	if now.Draft.JobID != "a" || now.Draft.Part != 0 || len(now.Given.Lines) != 4 || now.Settings.Duration != 0 {
		t.Errorf("the plan, or its lines, are gone with the parts: %+v %d lines, %d s", now.Draft, len(now.Given.Lines), now.Settings.Duration)
	}
	m.Observe(Job{ID: "b", Input: JobInput{Kind: "video", Mode: "omni_ref", Part: 1, Prompt: "@图片1 是女主。", Assets: []string{"p1"}, Duration: 14}, Status: "succeeded"}, names)
	if now = m.ForTurn(say(wholeScript, "p2"), names); !now.Aside() || m.ForTurn(say("接着拍第2段"), names).Aside() {
		t.Error("a drama that has a part made cannot be gone on with")
	}
}

func TestAWholeFilmIsNoFirstPart(t *testing.T) {
	all := partCard("1", "男开口说：“我想搬走，但我不想先开口。怎么办”女开口说：“那你就天天加班，别回来吃饭。”男开口说：“那最后就是她先开口，我什么都不用说。”女开口说：“你还真信了，我说的是你自己。”")
	some := partCard("1", "男开口说：“我想搬走，但我不想先开口。怎么办”")
	for _, c := range []struct {
		reply, message string
		whole          bool
	}{
		{all, wholeScript, true},
		{some, wholeScript, false},
		{some, "不要分段，一口气全做下来", true},
		{partCard("2", "女开口说：“你还真信了”"), "不要分段", false},
		{all, "分成三段拍，第一段的台词：\n" + wholeScript, false},
		{all, "做一个两分钟的短剧\n" + wholeScript, false},
		{all, "接着拍", false},
		{"没有方案", wholeScript, false},
	} {
		if got := WholeInOne(c.reply, c.message); got != c.whole {
			t.Errorf("%q: whole %v, want %v", c.message, got, c.whole)
		}
	}
	if got := OffDrama(all, wholeScript, true); strings.Contains(got, `"part"`) || strings.Contains(got, `"film"`) || !strings.Contains(got, "你还真信了") {
		t.Errorf("still a part of a drama: %s", got)
	}
}

// "分段" is said of the shots of one plan as well.
func TestSegmentsToldApartAreNoDrama(t *testing.T) {
	for q, parts := range map[string]bool{
		"分段发给我": false, "分段给我看": false, "30秒行吗\n分段发给我看": false, "每个分段先给我看": false, "运镜分段口播都给我加上": false,
		"台词也写进你的分段里": false, "不要分段，一口气全做下来": false, "一段一段发给我": false, "你分的段我看不懂": false, "把分镜分段列出来": false,
		"分成两段去做，但是要衔接好": true, "分两段": true, "分段做": true, "分段生成": true, "拆成三段": true, "一段一段做": true, "分段给我做": true,
	} {
		if got := WantsFilm(q, 60); got != parts {
			t.Errorf("%q: several videos %v, want %v", q, got, parts)
		}
	}
	for _, q := range []string{"分段发给我", "分段给我看", "一段一段列给我"} {
		if !toBeSeen.MatchString(q) {
			t.Errorf("%q does not ask to read the plan", q)
		}
	}
}
