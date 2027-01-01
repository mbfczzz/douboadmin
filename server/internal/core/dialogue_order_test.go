package core

import (
	"slices"
	"strings"
	"testing"
)

func TestDialogueKeepsPersonalDetailsAndInformalHeadings(t *testing.T) {
	const q = "男：明天一起量尺寸吗？\n女：我身高一米六，等你选好衣服我再来。\n男的说，先试试蓝色。\n女的说行，我下午再来。\n男的问带伞吗？\n以上是台词，拍成短剧。"
	g := ReadLines(q)
	if len(g.Lines) != 5 || !g.All {
		t.Fatal(g)
	}
	for i, line := range g.Lines {
		if voiceOf(line.By) != []string{"男", "女"}[i%2] {
			t.Errorf("wrong speaker %d, %+v", i, line)
		}
	}
	if !strings.Contains(g.Lines[1].Words, "身高") || !strings.HasPrefix(g.Lines[3].Words, "行，") {
		t.Fatal(g.Lines)
	}
	if again := GivenLines(AsGiven(q)); len(again) != len(g.Lines) {
		t.Error(AsGiven(q), again)
	}
	for _, q := range []string{
		"人物设定：\n男：身高一米七，戴帽子\n女：长发，穿长裙\n男：我们走吧！\n女：快点！",
		"男的说话快一点\n女的说话轻一点",
		"男的说完就走\n女的说话不要太大声",
	} {
		for _, l := range GivenLines(q) {
			if containsAny(l.Words, "身高", "长发", "话快", "完就", "话轻", "太大声") {
				t.Errorf("stage direction became speech: %v", l)
			}
		}
	}
}

func TestRestoredDialogueOrderReachesBothPromptAndShots(t *testing.T) {
	q := "男人说：这是谁的手套？\n女人说：我的。\n男的说，那快戴上吧。\n女的说好，一起走。\n以上是台词，做成短片。"
	prompt := "镜头1：两人站在树下。女性开口说：“我的。”男性开口说：“那快戴上吧。”\n镜头2：两人并排走。男性开口说：“这是谁的手套？”男性开口说：“好，一起走。”"
	raw := dialogueCard(prompt,
		map[string]any{"scene": "树下", "time": "0-7秒", "onCamera": "女性", "line": "我的。"},
		map[string]any{"scene": "并排走", "time": "7-15秒", "onCamera": "男性", "line": "那快戴上吧。"})
	m := AgentMemory{}.Hearing(q)
	got := m.PrepareVideoPlan(raw, AsGiven(q), nil)
	p := dialoguePlan(t, got)
	checkSpokenScript(t, p.Prompt, GivenLines(q))
	if len(p.Shots) != 2 || string(p.Shots[0].OnCamera) != `"男性"` {
		t.Fatal(got)
	}
	for _, row := range p.Shots {
		if !strings.Contains(p.Prompt, row.Line) || strings.Count(row.Line, "开口说") != 2 {
			t.Error(row.Line, p.Prompt)
		}
	}
	if !strings.Contains(p.Prompt, "两人并排走") {
		t.Fatal(got)
	}
}

func checkSpokenScript(t *testing.T, prompt string, want []GivenLine) {
	t.Helper()
	var actual []GivenLine
	for _, m := range mouths(prompt) {
		if !m.blank {
			actual = append(actual, GivenLine{voiceOf(m.by), bareText(m.words)})
		}
	}
	if !slices.EqualFunc(actual, want, func(a, b GivenLine) bool {
		return a.By == voiceOf(b.By) && a.Words == bareText(b.Words)
	}) {
		t.Fatalf("got %v, want %v\n%s", actual, want, prompt)
	}
}

func TestDialogueOrderRespectsAnIntentionalChange(t *testing.T) {
	const p = "镜头1：女生问：“我先走吗？”镜头2：男生说：“等一下。”"
	g := Given{All: true, Lines: []GivenLine{{"男", "等一下。"}, {"女", "我先走吗？"}}}
	for _, ask := range []string{"让女生先说", "调整台词顺序", "改成倒叙"} {
		if got := inScriptOrder(p, ask, g); got != p {
			t.Fatal(ask, got)
		}
	}
	g.Lines[1].By = "旁白"
	if got := inScriptOrder(p, "", g); got != p {
		t.Fatal(got)
	}
}
