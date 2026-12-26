package core

import (
	"strings"
	"testing"
)

// sevenShots is the last plan: what each row shows, up to when, and who speaks.
var sevenShots = MemoryWork{JobID: "last", Kind: "video", Duration: 30, Rows: []PlanRow{
	{0, 4, "推开店门", "早啊老板。"}, {4, 8, "老板抬头", "今天想吃什么？"}, {8, 13, "指着菜单", "来一碗招牌的。"}, {13, 18, "面下锅", ""},
	{18, 21, "端碗上桌", "趁热吃，小心烫。"}, {21, 26, "大口吃面", "这汤真鲜。"}, {26, 30, "挥手出门", "明天还来。"}}}

// Parts of the film are taken out by time, by number and from an end; what is
// only wanted out of a part leaves it in.
func TestPartsTakenOutOfTheFilm(t *testing.T) {
	const none = ""
	for _, tc := range [][2]string{
		{"21-30那段不要", "大口吃面 挥手出门"}, {"21秒后面的都去掉", "大口吃面 挥手出门"}, {"8-13秒删除", "指着菜单"}, {"把8-13秒和21-26秒删掉", "指着菜单 大口吃面"},
		{"我再说一遍，最后两段多余的镜头去掉", "大口吃面 挥手出门"}, {"从20秒往后全部不要", "大口吃面 挥手出门"}, {"保持15秒以内，第一个镜头不要", "推开店门"},
		{"第2段和第5段不要", "老板抬头 端碗上桌"}, {"不要最后那个镜头", "挥手出门"}, {"镜头3去掉", "指着菜单"}, {"前4秒不要", "推开店门"}, {"最后4秒剪掉", "挥手出门"}, {"结尾那段不要了", "挥手出门"},
		{"把第3镜删掉，第4镜加长", "指着菜单"}, {"第一段不要，第二段也不要", "推开店门 老板抬头"},
		{"后面两段的多余动作去掉", none}, {"3-6秒不要音乐", none}, {"第一个镜头不要字幕", none}, {"最后一段台词不要", none}, {"0-30秒都不要", none},
		{"7-12秒改一下，不要出现撕开包装的画面", none}, {"8-13秒的口播不要", none}, {"不要背景音乐", none}, {"改成8秒，不要15秒", none},
	} {
		var got []string
		for _, row := range sevenShots.cutBy(tc[0]) {
			got = append(got, row.Scene)
		}
		if strings.Join(got, " ") != tc[1] {
			t.Errorf("%q takes out %q, want %q", tc[0], got, tc[1])
		}
	}
	m := AgentMemory{Draft: sevenShots}
	if note := m.CutNote("第一个镜头不要"); !strings.Contains(note, "0-4秒「推开店门」（台词“早啊老板。”）") || !strings.Contains(note, "总时长随之缩短") {
		t.Error(note)
	}
	if note := m.CutNote("第一个镜头不要字幕"); note != "" {
		t.Error(note)
	}
}

// A plan that still has them loses them, and is as much shorter; the shots
// behind them move up.
func TestShotsLeftInAreCut(t *testing.T) {
	m := AgentMemory{Draft: sevenShots}
	card := func(rows []PlanRow) string {
		prompt, shots, now := "@图片1为顾客。", []map[string]any{}, 0.0
		for i, row := range rows {
			said := ""
			if row.Line != "" {
				said = "，说：“" + row.Line + "”"
			}
			next := now + row.To - row.From
			prompt += "\n镜头" + trimNumber(float64(i+1)) + "（" + trimNumber(now) + "-" + trimNumber(next) + "秒）：" + row.Scene + said
			shots = append(shots, map[string]any{"time": trimNumber(now) + "-" + trimNumber(next) + "秒", "scene": row.Scene, "line": row.Line})
			now = next
		}
		return "好的，已经去掉。\n```plan\n" + string(Data(map[string]any{"duration": now, "kind": "video", "prompt": prompt + "\n【约束】全片同一家面馆。", "shots": shots})) + "\n```"
	}
	rows := sevenShots.Rows
	want := card(append(append([]PlanRow{}, rows[:2]...), rows[3:5]...))
	if got := strings.Replace(m.CutShots(card(rows), "8-13秒删除，21秒后面的都去掉"), "}```", "}\n```", 1); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if got := m.CutShots(want, "8-13秒删除，21秒后面的都去掉"); got != want {
		t.Errorf("nothing was left in: %s", got)
	}
	if got := m.CutShots(card(rows), "第一个镜头不要字幕"); got != card(rows) {
		t.Error(got)
	}
}
