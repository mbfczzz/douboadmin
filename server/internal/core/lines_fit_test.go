package core

import (
	"strings"
	"testing"
)

// Lines that nobody has the time to say are told of, however the plan came.
func TestLinesThatCannotBeSaidInTime(t *testing.T) {
	long := strings.Repeat("为了叫你更安心所以我给你留了铺子", 6) // 96 letters
	plan := func(seconds int, rows string) facePlan { return facePlan{Prompt: rows, Duration: Data(seconds)} }
	for _, c := range []struct {
		seconds     int
		rows, wants string
	}{
		{20, "镜头1（0-20秒）：男主开口说：“" + long + long[:len(long)/2] + "”", "可能说不完"},
		{60, "镜头1（0-7秒）：男主开口说：“" + long + "”\n镜头2（7-60秒）：女主落泪。", "第 1 个镜头只有 7 秒，却要说 96 个字"},
		{40, "镜头1（0-20秒）：男主开口说：“" + long[:len(long)/2] + "”\n镜头2（20-40秒）：女主开口说：“" + long[:len(long)/2] + "”", ""},
		{15, "镜头1（0-5秒）：她推门进来。\n镜头2（5-15秒）：她开口说：“你昨天去哪了？”", ""},
	} {
		_, note, _ := AgentMemory{}.spoken(plan(c.seconds, c.rows), "做一条短剧")
		if c.wants == "" && note != "" || !strings.Contains(note, c.wants) {
			t.Errorf("%d seconds: %q", c.seconds, note)
		}
	}
}

// It is said once: who has read it and goes on with that length knows.
func TestTheNoteOnTightLinesIsNotRepeated(t *testing.T) {
	rows := func(n int) string {
		return "镜头1：男主开口说：“" + strings.Repeat("为了叫你更安心所以我给你留了铺子", n) + "”\n镜头2：女主落泪。"
	}
	reply := func(note, prompt string) string {
		return note + "\n```plan\n" + string(Data(map[string]any{"kind": "video", "duration": 15, "title": "x", "prompt": prompt})) + "\n```"
	}
	plan := facePlan{Prompt: rows(6), Duration: Data(15)}
	_, note, _ := AgentMemory{}.spoken(plan, "做一条短剧")
	if note == "" {
		t.Fatal("not told at all")
	}
	m := AgentMemory{}
	m.Observe(Job{ID: "a", Status: "succeeded", Input: JobInput{Kind: "chat", Purpose: "agent", Prompt: "做一条短剧，15秒"}, Result: reply(note, rows(6))}, nil)
	for _, q := range []string{"就15秒", "女主哭得再伤心一点"} {
		if _, again, _ := m.spoken(plan, q); again != "" {
			t.Errorf("%s: %s", q, again)
		}
		m.Observe(Job{ID: q, Status: "succeeded", Input: JobInput{Kind: "chat", Purpose: "agent", Prompt: q}, Result: reply("好的。", rows(6))}, nil)
	}
	copied := reply("好的，这版更紧凑。\n\n这段现场对白约140字，正常语速约需40秒，还要留出动作和停顿。当前15秒可能说不完，建议加长或分段生成。\n", "镜头1：男主开口说：“你来了。”\n镜头2：女主落泪。")
	if got := PrepareAgentVideoPlan(copied, "节奏紧凑一点", nil); strings.Contains(got, "说不完") || !strings.HasPrefix(got, "好的，这版更紧凑。") {
		t.Errorf("one of an earlier reply: %s", got)
	}
	if _, more, _ := m.spoken(facePlan{Prompt: rows(9), Duration: Data(15)}, "台词再多一点"); more == "" {
		t.Error("there is half as much again to say, and nothing is told")
	}
}

// A plan that has people talk and does not say what gets the lines the user
// gave, and a note to itself stays out of a role.
func TestAPlanWithoutWordsGetsThem(t *testing.T) {
	m := AgentMemory{}
	script := "台词：\n男：你昨天去哪了？\n女：我在公司加班到十二点。\n男：你同事说你六点就走了。"
	told := "镜头1：男主说：“你昨天去哪了？”\n镜头2：女主说：“我在公司加班到十二点。”\n镜头3：男主说：“你同事说你六点就走了。”"
	m.keepLines(script, told)
	m.Draft = MemoryWork{JobID: "d", Kind: "video", Prompt: told}
	visual, _, _ := m.spoken(facePlan{Prompt: "镜头1：男主堵在门口开口发问。\n镜头2：女主低头回答。\n镜头3：男主冷笑着追问。", Duration: Data(15)}, "节奏再紧凑一点")
	for _, words := range []string{"你昨天去哪了？", "我在公司加班到十二点。", "你同事说你六点就走了。"} {
		if !strings.Contains(visual, words) {
			t.Errorf("%s is not said: %s", words, visual)
		}
	}
	visual, _, _ = AgentMemory{}.spoken(facePlan{Prompt: "【主体】女主（@图片1）：长发。男主（图片1之外，自设）：三十岁，短发。\n镜头1：男主（左侧）坐着。"}, "做一条短剧")
	if strings.Contains(visual, "自设") || !strings.Contains(visual, "男主：三十岁") || !strings.Contains(visual, "女主（@图片1）") || !strings.Contains(visual, "男主（左侧）") {
		t.Error(visual)
	}
}

func TestALengthWithoutItsUnit(t *testing.T) {
	for q, want := range map[string]int{"时长45": 45, "时长改成45，语速快一点": 45, "总时长：60": 60, "时长45秒": 45, "竖屏9:16": 0, "时长 30\n竖屏": 30, "时长随意": 0, "图片45": 0} {
		var s MemorySpec
		if s.adjust(q); s.Duration != want {
			t.Errorf("%s: %d, not %d", q, s.Duration, want)
		}
	}
}

// What a user retells of the story in anger is no other script.
func TestARetellingIsNoScript(t *testing.T) {
	script := "台词：\n男：为了叫你更安心，所以我给你留了铺子、账本和钥匙。\n女：你就不怕我把它们弄丢了吗？\n男：铺子是给你的依靠，账本是给你的底气。\n男：我也要陪你把店开好。"
	told := "镜头1：男主说：“为了叫你更安心，所以我给你留了铺子、账本和钥匙。”\n镜头2：女主说：“你就不怕我把它们弄丢了吗？”\n镜头3：男主说：“铺子是给你的依靠，账本是给你的底气。我也要陪你把店开好。”"
	m := AgentMemory{}
	m.keepLines(script, told)
	m.Draft = MemoryWork{JobID: "d", Kind: "video", Prompt: told}
	angry := "说了一百遍不要花，你哪里来的花？剧情是男的把店交给女的，因为要你安心，所以给你留了钥匙留了铺子，然后女的说，如果我把这些全都弄没怎么办？你给我弄的是什么乱七八糟的东西啊？"
	visual, _, _ := m.Hearing(angry).spoken(facePlan{Prompt: "镜头1：男主说：“为了叫你更安心，所以我给你留了铺子、账本和钥匙。”\n镜头2：女主说：“如果我把这些全都弄没怎么办？”\n镜头3：男主说：“铺子是给你的依靠，账本是给你的底气。”"}, angry)
	if !strings.Contains(visual, "你就不怕我把它们弄丢了吗？") || strings.Contains(visual, "全都弄没怎么办") || !strings.Contains(visual, "我也要陪你把店开好。") {
		t.Error(visual)
	}
	if note := m.LinesNote(angry, nil); !strings.Contains(note, "那不是新台词") {
		t.Error(note)
	}
}
