package core

import (
	"encoding/json"
	"strings"
	"testing"
)

// saidIn is one Agent turn on two people and the 【声音】 row it gives. The
// plan's own lines are as models write them: "你好", "女主：你好".
func saidIn(t *testing.T, m *AgentMemory, question, prompt, notes, lines string) string {
	t.Helper()
	faces := []faceReference{{"女主", "@图片1"}, {"男主", "@图片2"}}
	shots := []map[string]string{}
	for _, line := range strings.Split(lines, "|") {
		actor, words, ok := strings.Cut(line, "@") // "女主@你好": told in onCamera
		if !ok {
			actor, words = "", line
		}
		shots = append(shots, map[string]string{"time": "0-3秒", "line": strings.TrimSpace(words), "onCamera": actor})
	}
	body := map[string]any{"kind": "video", "editVideo": "@视频1", "prompt": prompt, "editNotes": notes, "shots": shots, "faceReplacement": faceReplacement{VideoMode: "motion", Faces: faces}}
	reply := m.PrepareVideoPlan("```plan\n"+string(Data(body))+"\n```", question+editMark, map[string]bool{"视频1": true, "图片1": true, "图片2": true})
	var got struct{ Prompt, EditPrompt string }
	if block := planFence.FindStringSubmatch(reply); len(block) < 3 || json.Unmarshal([]byte(block[2]), &got) != nil {
		t.Fatalf("%s: no plan\n%s", question, reply)
	}
	m.Draft = MemoryWork{JobID: "draft", Kind: "video", Prompt: got.Prompt}
	var rows [2]string
	for i, text := range []string{got.Prompt, got.EditPrompt} {
		for _, row := range strings.Split(text, "\n") {
			if said, ok := strings.CutPrefix(row, "【声音】"); ok {
				rows[i] = strings.TrimSuffix(said, "。")
			}
		}
		if (rows[i] == "") != strings.Contains(text, RemakeOriginalAudio) {
			t.Errorf("%s: the original's sound beside another\n%s", question, text)
		}
	}
	if rows[0] != rows[1] {
		t.Errorf("%s: 参考 %q, 编辑 %q", question, rows[0], rows[1])
	}
	return rows[0]
}

const castPair = "女主换成@图片1，男主换成@图片2，"

// firstLines checks the 【声音】 row of one turn, whether the plan notes the
// request or forgets it. Each row: 要求 / 方案里的台词 / 【声音】.
func firstLines(t *testing.T, rows string) {
	t.Helper()
	for _, row := range strings.Split(strings.TrimSpace(rows), "\n") {
		part := strings.Split(row+" ", " / ")
		for _, noted := range []string{"", part[0]} {
			if got := saidIn(t, &AgentMemory{}, castPair+part[0], shortPlan, noted, part[1]); got != strings.TrimSpace(part[2]) {
				t.Errorf("%s (%s), noted %q\n got %s\nwant %s", part[0], part[1], noted, got, part[2])
			}
		}
	}
}

// nextLines checks that of the turn after, over a copy of the last draft or a
// short plan. Each row: 第二轮 / 方案里的台词 / 【声音】.
func nextLines(t *testing.T, first, rows string) {
	t.Run(first, func(t *testing.T) {
		t.Parallel()
		last := AgentMemory{}
		saidIn(t, &last, castPair+first, shortPlan, "", "")
		for _, row := range strings.Split(strings.TrimSpace(rows), "\n") {
			part := strings.Split(row+" ", " / ")
			for _, noted := range []string{part[0], ""} {
				for _, plan := range []string{last.Draft.Prompt, shortPlan} {
					m := last
					if got := saidIn(t, &m, part[0], plan, noted, part[1]); got != strings.TrimSpace(part[2]) {
						t.Errorf("%s (%s), noted %q, over %.12s\n got %s\nwant %s", part[0], part[1], noted, plan, got, part[2])
					}
				}
			}
		}
	})
}

// What the user wants said reaches the prompt in their words and with who
// says it, whether the plan has it, forgets it or lists the original's.
// Each row: 要求 / 方案里的台词 / 【声音】.
func TestLinesAskedForAreTheOnesSaid(t *testing.T) {
	firstLines(t, `
台词改成“早上好”“今天上新” / 早上好|今天上新 / 台词：“早上好”；“今天上新”
台词改成“早上好”“今天上新” / 原片的话 / 台词：“早上好”；“今天上新”
台词改成“早上好”“今天上新” /  / 台词：“早上好”；“今天上新”
把台词改成“早上好”“今天上新” / 原片的话 / 台词：“早上好”；“今天上新”
台词改成：早上好 / 原片的话 / 台词改成：早上好
女主说：“你好”，男主说：“再见” / 你好|再见 / 女主说：“你好”；男主说：“再见”
女主说：“你好”，男主说：“再见” / 女主：你好|男主：“再见” / 女主说：“你好”；男主说：“再见”
女主说：“你好”，男主说：“再见” / 女主@你好|男主@再见 / 女主说：“你好”；男主说：“再见”
女主说：“你好”，男主说：“再见” /  / 女主说：“你好”；男主说：“再见”
女主说：“别走” / 别走 / 女主说：“别走”
女主说：别走，我还没吃饭 /  / 女主说：别走，我还没吃饭
女主说：“你好”，男主回她一句 / 女主：你好|男主：你也好 / 女主说：“你好”；男主说：“你也好”
旁白：“大家好” / 旁白：大家好 / 旁白：“大家好”
旁白：“大家好” / 大家好 / 旁白：“大家好”
加一句旁白：“好物推荐” / 好物推荐 / 加一句旁白：“好物推荐”
第一句台词改成“晚上好” / 晚上好|今天上新 / 台词：“晚上好”；“今天上新”
第一句台词改成“晚上好” /  / 第一句台词改成“晚上好”
让台词更有感染力 / 早安|新品到 / 让台词更有感染力。台词：“早安”；“新品到”
台词重新写一版 / 女主@早安|男主@新品到 / 女主说：“早安”；男主说：“新品到”
台词换成英文 / Morning|New in / 台词换成英文。台词：“Morning”；“New in”
台词改短一点 /  / 台词改短一点
台词全部由男主说出 /  / 台词全部由男主说出
台词全部由男主说出 / 早安 / 台词全部由男主说出。台词：“早安”
台词不变 / 原片的话 /
戴墨镜 / 原片的话 /
戴墨镜 / 女主：原片的话 /
`)
}

// The next turn may give other words, leave them to the plan, or be on
// something else. Each row: 第一轮 / 第二轮 / 方案里的台词 / 【声音】.
func TestLinesOnTheNextTurn(t *testing.T) {
	const two, pair, voice = "台词改成“早上好”“今天上新”", "女主说：“你好”，男主说：“再见”", "旁白：“大家好”"
	for first, rows := range map[string]string{
		two: `
台词改短一点 / 早|上新 / 台词：“早”；“上新”
台词太长了 / 早|上新 / 台词：“早”；“上新”
台词不要太广告 / 早|上新 / 台词：“早”；“上新”
让台词更有感染力 / 早安|新品到 / 让台词更有感染力。台词：“早安”；“新品到”
台词重新写一版 / 女主：早安|男主：新品到 / 女主说：“早安”；男主说：“新品到”
台词换成英文 / Morning|New in / 台词换成英文。台词：“Morning”；“New in”
台词再加一句“明天见” / 早上好|今天上新|明天见 / 台词：“早上好”；“今天上新”；“明天见”
台词再加一句“明天见” / 明天见 / 台词：“早上好”；“今天上新”；“明天见”
台词再加一句“明天见” /  / 台词：“早上好”；“今天上新”；“明天见”
最后加一句台词“明天见” / 早上好|今天上新|明天见 / 台词：“早上好”；“今天上新”；“明天见”
开头加一句“姐妹们” / 姐妹们|早上好|今天上新 / 台词：“姐妹们”；“早上好”；“今天上新”
结尾加一句引导下单的话 / 早上好|今天上新|点左下角 / 台词：“早上好”；“今天上新”；“点左下角”
第一句台词改成“晚上好” / 晚上好|今天上新 / 台词：“晚上好”；“今天上新”
把“今天上新”改成“明天上新” / 早上好|明天上新 / 台词：“早上好”；“明天上新”
把“今天上新”改成“明天上新” /  / 台词：“早上好”；“明天上新”
第二句不要了 / 早上好 / 台词：“早上好”
去掉“今天上新” /  / 台词：“早上好”
台词改成“晚上好” / 晚上好 / 台词：“晚上好”
台词改成“晚上好” / 原片的话 / 台词：“晚上好”
台词不要改，戴墨镜 / 原片的话 / 台词：“早上好”；“今天上新”
台词不变，戴墨镜 /  / 台词：“早上好”；“今天上新”
台词很好，戴墨镜 / 早上好|今天上新 / 台词：“早上好”；“今天上新”
戴墨镜 / 原片的话 / 台词：“早上好”；“今天上新”
最后一段背景换成海边 / 原片的话 / 台词：“早上好”；“今天上新”
女主说话慢一点 / 原片的话 / 女主说话慢一点。台词：“早上好”；“今天上新”
台词由男主说 / 早上好|今天上新 / 台词由男主说。台词：“早上好”；“今天上新”
加一句旁白：“好物推荐” / 早上好|今天上新|好物推荐 / 旁白：“好物推荐”。台词：“早上好”；“今天上新”
台词不要了 /  / 台词不要了`,
		pair: `
台词改短一点 / 嗨|拜 / 女主说：“嗨”；男主说：“拜”
台词改短一点 / 女主：嗨|男主：拜 / 女主说：“嗨”；男主说：“拜”
台词对调一下 / 女主：再见|男主：你好 / 女主说：“再见”；男主说：“你好”
台词改成“嗨”“拜” / 嗨|拜 / 女主说：“嗨”；男主说：“拜”
男主的台词改短一点 / 你好|拜 / 女主说：“你好”；男主说：“拜”
男主的台词改成“回见” / 你好|回见 / 女主说：“你好”；男主说：“回见”
女主说：“晚上好” / 晚上好|再见 / 女主说：“晚上好”；男主说：“再见”
女主说：“晚上好” /  / 女主说：“晚上好”；男主说：“再见”
男主再说一句“谢谢” / 你好|再见|谢谢 / 女主说：“你好”；男主说：“再见”；男主说：“谢谢”
台词再加一句“明天见” / 你好|再见|明天见 / 女主说：“你好”；男主说：“再见”。台词：“明天见”
男主的台词不要了 / 你好 / 男主的台词不要了；女主说：“你好”
戴墨镜 / 女主：你好|男主：再见 / 女主说：“你好”；男主说：“再见”
戴墨镜 / 原片的话 / 女主说：“你好”；男主说：“再见”
台词不要了 /  / 台词不要了`,
		voice: `
旁白改短一点 / 嗨 / 旁白：“嗨”
旁白改短一点 / 旁白：嗨 / 旁白：“嗨”
台词改短一点 / 嗨 / 旁白：“嗨”
旁白再加一句“好物推荐” / 大家好|好物推荐 / 旁白：“大家好”；旁白：“好物推荐”
加一句旁白：“好物推荐” / 大家好|好物推荐 / 旁白：“大家好”；旁白：“好物推荐”
旁白：“欢迎” / 欢迎 / 旁白：“欢迎”
旁白语速慢一点 / 原片的话 / 旁白语速慢一点；旁白：“大家好”
旁白换成男声 / 大家好 / 旁白换成男声；旁白：“大家好”
女主说：“欢迎” / 大家好|欢迎 / 旁白：“大家好”；女主说：“欢迎”
不要旁白了 /  / 不要旁白了`,
	} {
		nextLines(t, first, rows)
	}
}
