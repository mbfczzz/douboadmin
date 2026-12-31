package core

import (
	"strings"
	"testing"
)

// A sofa that is to be in the film, and that no shot is on, is told of before the
// user pays.
func TestAPictureInNoShotIsToldOf(t *testing.T) {
	const intro = "@图片1是老板。@图片2是黑沙发；@图片3是灰布沙发；@图片4是餐桌。\n"
	reply := func(prompt string, assets ...string) string {
		rows := []any{}
		for i, asset := range assets {
			rows = append(rows, map[string]any{"time": string(rune('0'+i*4)) + "-" + string(rune('4'+i*4)) + "秒", "scene": "展厅", "asset": asset})
		}
		return "好的。\n```plan\n" + string(Data(map[string]any{"kind": "video", "prompt": prompt, "shots": rows})) + "\n```"
	}
	m := AgentMemory{Pictures: []string{"图片1", "图片2", "图片3", "图片4"}}
	const q, note = "图片1是老板，把图片2、图片3、图片4放到视频里", "图片3只写在开头的说明里"
	for _, c := range []struct {
		q, reply string
		told     bool
	}{
		{q, reply(intro+"镜头1：老板坐在@图片2上。\n镜头2：老板转动@图片4的转盘。", "图片2", "图片4"), true},
		{q, reply(intro+"镜头1：老板坐在@图片2上。\n镜头2：老板走到@图片3旁，转动@图片4的转盘。", "图片2", "图片4"), false},
		{q, reply(intro+"镜头1：老板坐在@图片2上。\n镜头2：老板转动@图片4的转盘。", "图片2", "图片3"), false}, // its row has it
		{q, reply(intro+"镜头1：老板坐在黑沙发上。\n镜头2：老板走到灰布沙发旁，转动餐桌的转盘。", "", ""), false},  // by what they show
		{q, reply(intro + "老板坐在@图片2上，转动@图片4的转盘。"), false},
		{"图片1是老板，图片2到图片4是参考", reply(intro+"镜头1：老板坐在@图片2上。\n镜头2：老板转动@图片4的转盘。", "图片2", "图片4"), false},
	} {
		got := m.SayUnused(c.reply, c.q)
		if strings.Contains(got, note) != c.told || !c.told && got != c.reply {
			t.Errorf("%s: %s", c.q, got)
		}
	}
	if got := m.SayUnused(reply(intro+"镜头1：老板坐在黑沙发上。\n镜头2：老板走到灰布沙发旁。", "", ""), q); !strings.Contains(got, "图片4只写在开头的说明里") {
		t.Error("the table is in no shot, by number or by name")
	}
	// a row that has two of them for what they are, which the shots then call by name
	listed := reply("主理人的长相以@图片1为准，酒瓶和礼盒以@图片2、@图片3为准，餐桌参考@图片4。\n镜头1：主理人举起酒瓶，手扶@图片4的转盘。\n镜头2：礼盒特写。", "", "")
	if got := m.SayUnused(listed, q); got != listed {
		t.Error(got)
	}
	m.Looks = map[string]string{"图片3": "短发女士"} // a person is called by who they are
	if got := m.SayUnused(reply(intro+"镜头1：老板坐在@图片2上。\n镜头2：老板转动@图片4的转盘。", "图片2", "图片4"), q); strings.Contains(got, note) {
		t.Error(got)
	}
}
