package core

import (
	"strings"
	"testing"
)

func TestDialogueConditionalSpeakerIsNotGlobal(t *testing.T) {
	card := dialogueCard("镜头1：男主看向门口。镜头2：女主点头。",
		map[string]any{"line": "你来了吗？", "onCamera": "男主"},
		map[string]any{"line": "我来了。", "onCamera": "女主"})
	for _, q := range []string{"只有男主说话时才推镜，女主说话时保持固定。", "只有男主开口之后，女主才接话。"} {
		p := dialoguePlan(t, PrepareAgentVideoPlan(card, q, nil))
		if !strings.Contains(p.Prompt, "女主在画面中开口说：“我来了。”") {
			t.Error(q, p.Prompt)
		}
	}
}

func TestDialogueNoSpeakingOverridesMetadata(t *testing.T) {
	for _, q := range []string{"男主全程不开口，显示祝福语", "男主不要说话", "两人都不说话", "全片禁止开口"} {
		card := dialogueCard("男主站在窗前。", map[string]any{"line": "新年快乐！", "onCamera": "男主"})
		if got := PrepareAgentVideoPlan(card, q, nil); got != card {
			t.Error(q, got)
		}
	}
}

func TestDialogueTreatsSpokenAudioTermsAsWords(t *testing.T) {
	line := "这次的旁白是谁配音的？"
	card := dialogueCard("镜头1：男主坐在录音室。", map[string]any{"line": line, "onCamera": "男主"})
	got := PrepareAgentVideoPlan(card, "男主对着镜头说：“"+line+"”", nil)
	if !strings.Contains(got, "男主在画面中开口说：“"+line+"”") {
		t.Error(got)
	}
	for _, req := range []string{"保留原有旁白", "女声画外音", "旁白贯穿全片", "全片采用内心独白"} {
		if got := PrepareAgentVideoPlan(card, req, nil); got != card {
			t.Error(req, got)
		}
	}
}

func TestDialogueRespectsLeadingConstraintsAndWrittenCopy(t *testing.T) {
	head := "【约束】男主服装不变。\n"
	card := dialogueCard(head+"男主推开门，门上写着：“欢迎回来！”", map[string]any{"line": "欢迎回来。", "onCamera": "男主"})
	p := dialoguePlan(t, PrepareAgentVideoPlan(card, "全片只有男主说话", nil))
	if !strings.HasPrefix(p.Prompt, head) || !strings.Contains(p.Prompt, "门上写着：“欢迎回来！”") ||
		!strings.Contains(p.Prompt, "男主在画面中开口说：“欢迎回来。”") {
		t.Fatal(p.Prompt)
	}
}

func TestDialogueRepetitionAcrossShots(t *testing.T) {
	raw := dialogueCard("镜头1：小林说：“再见。”镜头2：老周微笑。",
		map[string]any{"onCamera": "小林", "line": "再见。"}, map[string]any{"onCamera": "老周", "line": "再见。"})
	got := PrepareAgentVideoPlan(raw, "两人互道再见", nil)
	if p := dialoguePlan(t, got); !strings.Contains(p.Prompt, "老周在画面中开口说：“再见。”") || strings.Count(p.Prompt, "再见。") != 2 {
		t.Fatal(p.Prompt)
	}
	if again := PrepareAgentVideoPlan(got, "两人互道再见", nil); again != got {
		t.Fatal(again)
	}
}

func TestDialogueRevisionUsesOnlyExplicitReplacement(t *testing.T) {
	const now, old = "等你回来。", "一路平安。"
	for _, mismatch := range [][2]string{{old, now}, {now, old}} {
		raw := dialogueCard("镜头1：男主轻声说：“"+mismatch[0]+"”镜头2：女主看着门外。",
			map[string]any{"line": mismatch[1], "onCamera": "男主", "scene": "男主低头", "extra": "留着"},
			map[string]any{"line": "明天见。", "onCamera": "女主", "scene": "女主转身"})
		q := "把男主台词改成“" + now + "”，其他不变。"
		got := PrepareAgentVideoPlan(raw, q, nil)
		p := dialoguePlan(t, got)
		if strings.Contains(got, old) || strings.Count(p.Prompt, now) != 1 || p.Shots[0].Line != now ||
			p.Shots[1].Line != "明天见。" || !strings.Contains(got, "留着") || !strings.Contains(p.Prompt, "男主轻声说") {
			t.Error(got)
		}
		if again := PrepareAgentVideoPlan(got, q, nil); again != got {
			t.Error("unstable", again)
		}
	}
}

func TestDialogueSilenceInAnotherShot(t *testing.T) {
	raw := dialogueCard("镜头1：男主不开口，坐在门边。镜头2：男主抬起头。",
		map[string]any{"scene": "男主不开口"}, map[string]any{"scene": "男主抬头", "line": "进来吧。", "onCamera": "男主"})
	p := dialoguePlan(t, PrepareAgentVideoPlan(raw, "按这个剧本拍", nil))
	if !strings.Contains(p.Prompt, "镜头2：男主在画面中开口说：“进来吧。”") || !strings.Contains(p.Prompt, "镜头1：男主不开口") {
		t.Error(p.Prompt)
	}
}

func TestDialogueKeepsGlobalSilenceAndNarrationOnRevision(t *testing.T) {
	for _, q := range []string{"男主全程不开口", "把男主旁白改成“等你回来。”", "整片为画外音"} {
		raw := dialogueCard("镜头1：男主低头。镜头2：男主抬起头。",
			map[string]any{"scene": "男主低头"}, map[string]any{"scene": "男主微笑", "line": "等你回来。", "onCamera": "男主"})
		if got := PrepareAgentVideoPlan(raw, q, nil); got != raw {
			t.Error(q, got)
		}
	}
}

func TestDialogueRevisionDoesNotInferOtherInstructions(t *testing.T) {
	for _, q := range []string{"把女主台词改为“你好。”", "不要把男主台词改成“你好。”", "把男主台词改成“你好。”或“好久不见。”", "让男主拿着写有“你好。”的卡片"} {
		if got := requestedDialogue(q, "男主"); got != "" {
			t.Error(q, got)
		}
	}
	for _, q := range []string{"请把男主的台词改成：“你好。”", "将男主对白改为「你好。」"} {
		if got := requestedDialogue(q, "男主"); got != "你好。" {
			t.Error(q, got)
		}
	}
}
