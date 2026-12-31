package core

import (
	"strings"
	"testing"
)

// A line that changed though the message was on something else is told of.
func TestALineChangedUnaskedIsToldOf(t *testing.T) {
	had := []string{"来尝一口柴火鸡。", "一排柴火灶，锅锅都炖着鸡。", "这一口，就是家乡的味儿。", "走的时候再带一盒。"}
	reply := func(lines ...string) string {
		prompt, rows := "", []any{}
		for i, line := range lines {
			prompt += "镜头" + string(rune('1'+i)) + "：老王开口说：“" + line + "”\n"
			rows = append(rows, map[string]any{"time": string(rune('0'+i*2)) + "-" + string(rune('2'+i*2)) + "秒", "scene": "灶前", "line": line})
		}
		return "好的，其他不动。\n```plan\n" + string(Data(map[string]any{"kind": "video", "prompt": prompt, "shots": rows})) + "\n```"
	}
	m := AgentMemory{Draft: planWork(Job{ID: "a", Result: reply(had...)})}
	with := func(i int, line string) string {
		now := append([]string{}, had...)
		now[i] = line
		return reply(now...)
	}
	const note = "另外，这几句台词也跟着变了：第2镜原来是「一排柴火灶，锅锅都炖着鸡。」。要用回原来的，说「台词用回上一版的」就行。"
	for _, c := range []struct {
		q, reply string
		told     bool
	}{
		{"衣服换成黑色厨师服", with(1, "出锅就换精美餐盘。"), true}, {"4-6秒换成精美的盘子", with(1, "出锅就换精美餐盘。"), true}, {"可以", with(1, "出锅就换盘子。"), true},
		{"衣服换成黑色厨师服", reply(had...), false}, {"衣服换成黑色厨师服", with(1, "一排柴火灶，锅锅都炖着鸡！"), false}, {"衣服换成黑色厨师服", with(1, "哎，一排柴火灶，锅锅都炖着鸡。"), false},
		{"第2镜的口播换一句", with(1, "出锅就换盘子。"), false}, {"换个剧情", with(1, "出锅就换盘子。"), false}, {"缩短到6秒", with(1, "出锅就换盘子。"), false}, {"柴火灶改成大铁锅", with(1, "一排大铁锅，锅锅香。"), false},
		{"出锅就换精美餐盘", with(1, "出锅就换精美餐盘。"), false},                    // typed for the line
		{"衣服换成黑色厨师服", reply("一。", "二二二二。", "三三三三。", "四四四四。"), false}, // written anew
	} {
		got := m.SayChanged(c.reply, c.q)
		if strings.Contains(got, note) != c.told || !c.told && got != c.reply {
			t.Errorf("%s: %s", c.q, got)
		}
	}
}
