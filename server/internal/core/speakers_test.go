package core

import (
	"slices"
	"strings"
	"testing"
)

// Someone with a name of their own speaks as the cast does, and the name is
// never read out. Each row: 要求 / 方案里的台词 / 【声音】.
func TestLinesOfThoseNoListHas(t *testing.T) {
	firstLines(t, `
老王：“你好” 小李：“嗯” / 老王：你好|小李：嗯 / 老王说：“你好”；小李说：“嗯”
老王：“你好”，女主：“嗯” / 你好|嗯 / 老王说：“你好”；女主说：“嗯”
老王：“你好”，女主：“嗯” /  / 老王说：“你好”；女主说：“嗯”
萧炎：“你来了”，薰儿：“嗯” /  / 萧炎说：“你来了”；薰儿说：“嗯”
老王：你好，小李：嗯 / 你好|嗯 / 老王说：你好；小李说：嗯
老王（笑）：“你好” / 老王（笑）：你好 / 老王（笑）说：“你好”
老王笑着说：“你好” / 老王笑着说：你好 / 老王笑着说：“你好”
店小二说：“客官里边请” / 店小二：客官里边请|女主：来壶茶 / 店小二说：“客官里边请”；女主说：“来壶茶”
台词如下：老王：“你好”；小李：“嗯” / 老王：你好|小李：嗯 / 老王说：“你好”；小李说：“嗯”
台词：老王：“你好”，小李：“嗯” / 老王：你好|小李：嗯 / 老王说：“你好”；小李说：“嗯”
医生说两句 / 医生：你好 / 医生说：“你好”
“你好”是老王说的，“嗯”由女主说 / 老王：你好|女主：嗯 / 老王说：“你好”；女主说：“嗯”
她：“你好” /  / 女主说：“你好”
A：“你好”，B：“嗯” /  / A说：“你好”；B说：“嗯”
女主打招呼：“哈喽” / 女主：哈喽 / 女主打招呼说：“哈喽”
女主打电话：“喂” / 女主：喂 / 女主打电话说：“喂”
女主问：你去哪，男主答：回家 / 女主：你去哪|男主：回家 / 女主问：“你去哪”；男主答：“回家”
广告语：“今年过节不收礼” / 今年过节不收礼 / 台词：“今年过节不收礼”
`)
}

// Other labels are none, nor is what someone looks like.
func TestLabelsThatNameNobody(t *testing.T) {
	for _, row := range strings.Split(strings.TrimSpace(`
招牌：“欢迎光临” / 欢迎光临
店名：“小王面馆” / 小王面馆
字幕：“今日特价” / 今日特价
价格：99元 / 99元
老王：蓝衣服 / 老王：你好
女主：红裙子，男主：黑西装 / 红裙子好看
女主的名字：“小美” /
女主举着牌子：“加油” /
内容：“嗨” / 原片的话
`), "\n") {
		request, lines, _ := strings.Cut(row, " /")
		if said := saidIn(t, &AgentMemory{}, castPair+request, shortPlan, "", strings.TrimSpace(lines)); said != "" {
			t.Errorf("%s (%s): %s", request, lines, said)
		}
	}
	firstLines(t, `
旁白：今天上新，价格：99元 / 今天上新，价格：99元 / 旁白：今天上新，价格：99元
店名：“小王面馆”，女主：“欢迎” / 欢迎 / 女主说：“欢迎”
第一句：“你好”，第二句：“嗯” / 你好|嗯 / 台词：“你好”；“嗯”
`)
}

// Each row: 第二轮 / 方案里的台词 / 【声音】.
func TestTheirLinesOnTheNextTurn(t *testing.T) {
	nextLines(t, "老王：“你好”，女主：“嗯”", `
老王那句改成“明天见” / 老王：明天见|女主：嗯 / 老王说：“明天见”；女主说：“嗯”
老王那句改成“明天见” /  / 老王说：“明天见”；女主说：“嗯”
老王：“明天见” / 明天见 / 老王说：“明天见”；女主说：“嗯”
老王说：“明天见” /  / 老王说：“明天见”；女主说：“嗯”
老王不要说话 / 女主：嗯 / 老王不要说话；女主说：“嗯”
老王的台词不要了 / 女主：嗯 / 老王的台词不要了；女主说：“嗯”
女主说：“哦” / 老王：你好|女主：哦 / 老王说：“你好”；女主说：“哦”
老王的话给男主说 / 男主：你好|女主：嗯 / 男主说：“你好”；女主说：“嗯”
老王再说一句“走吧” /  / 老王说：“你好”；女主说：“嗯”；老王说：“走吧”
老王对女主说：“走吧” / 老王：走吧|女主：嗯 / 老王对女主说：“走吧”；女主说：“嗯”
老王和女主一起说：“走吧” / 走吧 / 老王和女主一起说：“走吧”
小李：“来了” / 小李：来了 / 老王说：“你好”；女主说：“嗯”；小李说：“来了”
“嗯”给老王说 /  / 老王说：“你好”；老王说：“嗯”
开头加一句“哈喽” / 哈喽 / 开头说：“哈喽”；老王说：“你好”；女主说：“嗯”
结尾：“拜拜” / 拜拜 / 老王说：“你好”；女主说：“嗯”；结尾说：“拜拜”
结尾加一句“拜拜” / 老王：你好|女主：嗯|女主：拜拜 / 老王说：“你好”；女主说：“嗯”；女主说：“拜拜”
戴墨镜 / 老王：原片的话 / 老王说：“你好”；女主说：“嗯”`)
}

// A one-click remake has no plan: its request alone tells the lines, also when
// a released client adds that itself.
func TestLinesInAOneClickRequest(t *testing.T) {
	e := EditInstructions{Source: "视频1"}
	e.AddPerson("女主", "图片1")
	for request, want := range map[string]string{
		"女主：“你好”，男主：“再见”":      "女主说：“你好”；男主说：“再见”",
		"女主：“你好” 老王：“再见”":      "女主说：“你好”；老王说：“再见”",
		"台词改成：女主：“你好”，男主：“再见”": "女主说：“你好”；男主说：“再见”",
		"“你好”是女主说的":            "女主说：“你好”", "女主小声嘀咕：“真烦”": "女主小声嘀咕说：“真烦”", "女主大声点说": "女主大声点说", "声音温柔一点": "声音温柔一点",
		"女主：红裙子": "", "招牌：“欢迎光临”": "", "女主T恤上：“LOVE”": "",
	} {
		asked := e
		if err := asked.Request(request); err != nil {
			t.Fatal(err)
		}
		if _, sound, _ := asked.SortedNotes(); strings.Join(sound, "；") != want {
			t.Errorf("%s: %s", request, sound)
		}
		base, _ := e.PersonPrompt(true, 2000)
		in := JobInput{Kind: "video", Feature: "remake", Prompt: base + remakeNoteMarker + request}
		PrepareVideoPrompt(&in)
		if before, note, _ := strings.Cut(in.Prompt, remakeNoteMarker); note != request || strings.Contains(before, RemakeOriginalAudio) != (want == "") {
			t.Errorf("%s, by a released client:\n%s", request, in.Prompt)
		}
	}
	if asked := e; asked.Request("女主：“你好”，戴墨镜") != nil || !slices.Equal(asked.Notes, []string{"女主说：“你好”", "戴墨镜"}) {
		t.Error(asked.Notes)
	}
}
