package core

import (
	"strings"
	"testing"
)

// One more line does not have the others forgotten, one in the place of another
// holds from then on, and one that a plan has lost is not given up.
func TestLinesGivenBeforeHoldBesideANewOne(t *testing.T) {
	const script = "台词：\n老板：红肠是我自己灌的，用的都是后腿肉。\n顾客：闻着就香，能尝一块吗？\n老板：随便尝，不好吃不要钱。\n顾客：给我装两斤带走。"
	told := func(lines ...string) string {
		out := ""
		for i, line := range lines {
			by, words, _ := strings.Cut(line, "：")
			out += "镜头" + string(rune('1'+i)) + "：" + by + "开口说：“" + words + "”\n"
		}
		return out
	}
	all := []string{"老板：红肠是我自己灌的，用的都是后腿肉。", "顾客：闻着就香，能尝一块吗？", "老板：随便尝，不好吃不要钱。", "顾客：给我装两斤带走。"}
	for _, c := range []struct {
		q     string
		plan  []string
		words string
	}{
		{"开头加一句：“大家好，我是老王。”", append([]string{"老板：大家好，我是老王。"}, all...), "大家好，我是老王。红肠是我自己灌的，用的都是后腿肉。闻着就香，能尝一块吗？随便尝，不好吃不要钱。给我装两斤带走。"},
		{"最后一句台词改成“来五斤，送人。”", append(append([]string{}, all[:3]...), "顾客：来五斤，送人。"), "红肠是我自己灌的，用的都是后腿肉。闻着就香，能尝一块吗？随便尝，不好吃不要钱。来五斤，送人。"},
		{"把台词“随便尝，不好吃不要钱。”改成“随便尝，管够。”", []string{all[0], all[1], "老板：随便尝，管够。", all[3]}, "红肠是我自己灌的，用的都是后腿肉。闻着就香，能尝一块吗？随便尝，管够。给我装两斤带走。"},
		{"台词里的后腿肉改成五花肉", append([]string{"老板：红肠是我自己灌的，用的都是五花肉。"}, all[1:]...), "红肠是我自己灌的，用的都是五花肉。闻着就香，能尝一块吗？随便尝，不好吃不要钱。给我装两斤带走。"},
		{"背景换成夜市", all[:3], "红肠是我自己灌的，用的都是后腿肉。闻着就香，能尝一块吗？随便尝，不好吃不要钱。给我装两斤带走。"},
		{"台词：\n女儿：爸，咱家的馒头怎么卖？\n父亲：一块钱一个，卖了三十年没涨过价。\n女儿：那今天我来卖。", []string{"女儿：爸，咱家的馒头怎么卖？", "父亲：一块钱一个，卖了三十年没涨过价。", "女儿：那今天我来卖。"}, "爸，咱家的馒头怎么卖？一块钱一个，卖了三十年没涨过价。那今天我来卖。"},
	} {
		m := AgentMemory{}
		m.keepLines(script, told(all...))
		m.keepLines(c.q, told(c.plan...), told(all...))
		got := ""
		for _, line := range m.Given.Lines {
			got += strings.ReplaceAll(line.Words, "\n", "")
		}
		if got != c.words {
			t.Errorf("%s\n  got %s", c.q, got)
		}
	}
}

// What a user typed for one shot is theirs as well: a later version that forgets
// it has it put back.
func TestALineTypedForAShotHolds(t *testing.T) {
	plan := func(lines ...string) string {
		out, rows := "", []any{}
		for i, line := range lines {
			out += "镜头" + string(rune('1'+i)) + "：猛火灶前，老王开口说：“" + line + "”\n"
			rows = append(rows, map[string]any{"time": string(rune('0'+i*4)) + "-" + string(rune('4'+i*4)) + "秒", "scene": "猛火灶前", "line": line, "onCamera": "老王"})
		}
		return "好的。\n```plan\n" + string(Data(map[string]any{"kind": "video", "duration": 4 * len(lines), "prompt": out, "shots": rows})) + "\n```"
	}
	m, turn := AgentMemory{}, &AgentTurn{}
	say := func(id, q, reply string) string {
		in := JobInput{Kind: "chat", Purpose: "agent", Prompt: q, AgentTurn: turn}
		now := m.ForTurn(in, nil).Planned(reply, in).Hearing(q)
		out := now.PrepareVideoPlan(now.RestorePlan(reply, in, q), q, nil)
		m.Observe(Job{ID: id, Input: in, Result: out, Status: "succeeded"}, nil)
		return planWork(Job{ID: id, Result: out}).Prompt
	}
	say("a", "做一条炒鸡店的视频", plan("后厨一整排灶。", "鸡肉现切现炒。"))
	say("b", "0-4秒口播改成：来尝一口柴火鸡", plan("来尝一口柴火鸡。", "鸡肉现切现炒。"))
	say("c", "4-8秒口播换成：大铁锅柴火旺，新鲜看得见", plan("来尝一口柴火鸡。", "大铁锅柴火旺，新鲜看得见。"))
	if len(m.Given.Lines) != 2 || !m.Given.Within || m.Given.All {
		t.Fatal(m.Given)
	}
	for _, line := range []string{"来尝一口柴火鸡", "大铁锅柴火旺，新鲜看得见"} {
		if note := m.LinesNote("背景换成夜市", nil); !strings.Contains(note, "照原话") || strings.Contains(note, "不另编") || !strings.Contains(note, line) {
			t.Error(note)
		}
		if got := say("d", "衣服换成黑色", plan("来尝一口柴火鸡。", "大铁锅柴火旺，新鲜看得见。")); !strings.Contains(got, line) {
			t.Error(got)
		}
	}
}

// A line that a message has said in other words is not put back.
func TestALineInOtherWordsTakesItsPlace(t *testing.T) {
	g := Given{Lines: []GivenLine{{"快递员", "小王，你的到付快递，出来签收一下。"}, {"同事", "怪不得最近总加班。"}}}
	for q, want := range map[string]int{
		"台词有点多了，小王，你的到付快递开始，前面都不要": 2, "台词说错了，小王，你的到付快递那句": 2,
		"快递员放下箱子，咬牙说最后一句台词，不要了？你的到付快递，小王，快出来签收": 1,
		"不要放在工位上，放在地上，说：小王的快递，到付 出来签收下":         1, "快递员喊，小王有你的到付快递出来签收": 1,
		"放在地上，快递员说完就走": 2, "快递员说：小王，你的到付快递，出来签收一下。": 2, "背景换成仓库": 2, "同事说话声音小一点，不要抢戏": 2,
	} {
		if got := g.withoutReworded(q); len(got.Lines) != want || len(g.Lines) != 2 {
			t.Errorf("%s: %v", q, got.Lines)
		}
		if note := (AgentMemory{Given: g}).LinesNote(q, nil); want == 1 && strings.Contains(note, g.Lines[0].Words) {
			t.Errorf("%s: %s", q, note)
		}
	}
}

// A narration that a plan has left out goes on over the shots where nobody speaks, one
// after another, not all of it over one of them or behind the talk at the end.
func TestANarrationGoesOnOverTheSilentShots(t *testing.T) {
	g := Given{Within: true, All: true, Lines: []GivenLine{{"旁白", "炉火烧得正旺，窗外落着小雨。"}, {"旁白", "忙了一整天，总该有一碗热汤等着你。"}, {"旁白", "汤是外婆的方子，小火慢慢炖六个钟头。"}, {"旁白", "喝下第一口，肩膀就松了下来。"}, {"旁白", "明天的事，留给明天再去操心吧。"}, {"老板", "锅里还有，别客气。"}}}
	plan := "镜头1：灶台边。旁白：“炉火烧得正旺，窗外落着小雨。”\n镜头2：她推门进来。旁白：“忙了一整天，总该有一碗热汤等着你。”\n镜头3：汤锅冒着热气。\n镜头4：静音，只拍切葱。\n镜头5：她捧起碗。\n镜头6：她望着窗外。\n镜头7：老板回头说：“锅里还有，别客气。”"
	got := strings.Split(fitLines(plan, "", g), "\n")
	for i, want := range []string{"小雨", "热汤等着你", "六个钟头", "", "肩膀", "留给明天", "别客气"} {
		if said := wordsIn(got[i]); !strings.Contains(said, want) || want == "" && said != "" {
			t.Errorf("shot %d says %q in\n%s", i+1, said, strings.Join(got, "\n"))
		}
	}
	if len(got) != 7 {
		t.Error(strings.Join(got, "\n"))
	}
}
