package core

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// People put a line in many ways: as in a script, by a photo, by "she", or
// only as what is to be said.
func TestWaysToAskForLines(t *testing.T) {
	firstLines(t, `
女主：“你好”，男主：“再见” /  / 女主说：“你好”；男主说：“再见”
台词：女主：“你好”，男主：“再见” / 你好|再见 / 女主说：“你好”；男主说：“再见”
女主：你好，男主：再见 / 女主：你好|男主：再见 / 女主说：你好；男主说：再见
女主：你好 男主：再见 / 女主：你好|男主：再见 / 女主说：你好；男主说：再见
台词改成“早上好”，“今天上新” /  / 台词：“早上好”；“今天上新”
男主问：“你去哪”，女主答：“回家” / 你去哪|回家 / 男主问：“你去哪”；女主答：“回家”
女主不耐烦地说：“走开” / 走开 / 女主不耐烦地说：“走开”
女主挥手，说“嗨” / 嗨 / 女主说“嗨”
让女主打个招呼 / 大家好 / 女主说：“大家好”
女主说两句 / 你好|今天真热 / 女主说：“你好”；女主说：“今天真热”
@图片1说：“你好” / 你好 / 女主说：“你好”
视频里她说的话改成“你好” / 你好 / 女主说：“你好”
第一句由女主说，第二句由男主说 / 早上好|再见 / 女主说：“早上好”；男主说：“再见”
女主说英语，男主说中文 / Hello|你好 / 女主说英语；男主说中文。台词：“Hello”；“你好”
配音：温柔女声 / 原片的话 / 配音：温柔女声
加一段旁白 / 这款防晒衣很轻 / 旁白：“这款防晒衣很轻”
加一段旁白介绍产品 /  / 加一段旁白介绍产品
旁白：“大家好”，女主说：“你好” / 大家好|你好 / 旁白：“大家好”；女主说：“你好”
不要旁白 / 原片的话 / 不要旁白
静音 / 原片的话 / 静音
只要背景音乐 / 原片的话 / 只要背景音乐
台词去掉价格 / 今天上新 / 台词：“今天上新”
台词不要提价格 /  / 台词不要提价格
台词里加上“包邮” / 今天上新，包邮 / 台词：“今天上新，包邮”
把“早上好”改成“晚上好” / 晚上好 / 台词：“晚上好”
台词太长了 /  /
台词改成女主说：“你好”，男主说：“再见” /  / 女主说：“你好”；男主说：“再见”
女主说：“你好”，其他的你来写 / 你好|男主：在呢 / 女主说：“你好”；男主说：“在呢”
女主说：“你好” / “你好“ / 女主说：“你好”
女主慢点说 / 原片的话 / 女主慢点说
女主带着哭腔说 /  / 女主带着哭腔说
女主角声音温柔一点 /  / 女主角声音温柔一点
`)
}

func TestWaysToChangeLines(t *testing.T) {
	const two, pair, voice = "台词改成“早上好”“今天上新”", "女主说：“你好”，男主说：“再见”", "旁白：“大家好”"
	nextLines(t, two, `
第一句女主说，第二句男主说 /  / 女主说：“早上好”；男主说：“今天上新”
女主说第一句，男主说第二句 / 早上好|今天上新 / 女主说：“早上好”；男主说：“今天上新”
第二句给男主说 / 早上好|今天上新 / 男主说：“今天上新”。台词：“早上好”
让男主来说这些台词 / 早上好|今天上新 / 让男主来说这些台词。台词：“早上好”；“今天上新”
第一句不要了，第二句改成“新品到” /  / 台词：“新品到”
只保留第一句台词 / 早上好 / 台词：“早上好”
把“上新”改成“打折” /  / 台词：“早上好”；“今天打折”
早上好改成早安 / 早安|今天上新 / 台词：“早安”；“今天上新”
台词不要提上新 / 早上好|欢迎 / 台词：“早上好”；“欢迎”
台词不要，改成“嗨” /  / 台词：“嗨”
原来的台词不要，改成“嗨” /  / 原来的台词不要。台词：“嗨”
台词去掉，换成旁白：“很轻” /  / 台词去掉；旁白：“很轻”
男主也说一句 / 早上好|今天上新|男主：好的 / 男主说：“好的”。台词：“早上好”；“今天上新”
台词说错了 / 早安|新品到 / 台词：“早安”；“新品到”
台词自然一点 / 早上好|今天上新 / 台词自然一点。台词：“早上好”；“今天上新”
台词用刚才那版 / 原片的话 / 台词：“早上好”；“今天上新”
台词用原片的 / 原片的话 /
不要人声 /  / 不要人声
静音 /  / 静音`)
	nextLines(t, pair, `
女主：“在吗”，男主：“在的” /  / 女主说：“在吗”；男主说：“在的”
女主说在吗，男主说在的 /  / 女主说“在吗”；男主说“在的”
男主那句改成“回见” /  / 女主说：“你好”；男主说：“回见”
他的话改成“回见” /  / 女主说：“你好”；男主说：“回见”
男主的台词不要，改成“回见” /  / 女主说：“你好”；男主说：“回见”
女主不说“你好”，说“嗨” /  / 男主说：“再见”；女主说“嗨”
不是“你好”，是“你好呀” /  / 女主说：“你好呀”；男主说：“再见”
“你好”后面加一句“吃了吗” /  / 女主说：“你好”；女主说：“吃了吗”；男主说：“再见”
在“再见”前面加一句“走了” / 你好|走了|再见 / 女主说：“你好”；男主说：“走了”；男主说：“再见”
台词加上“亲” / 你好亲|再见亲 / 女主说：“你好亲”；男主说：“再见亲”
女主看着男主说“嗨” /  / 女主看着男主说“嗨”；男主说：“再见”
女主多说几句 / 你好|今天真热|再见 / 女主说：“你好”；女主说：“今天真热”；男主说：“再见”
女主的台词给男主说 /  / 男主说：“你好”；男主说：“再见”
只有男主说话 / 再见 / 只有男主说话；男主说：“再见”
男主不要说话 /  / 男主不要说话；女主说：“你好”
男主说慢一点 / 你好|再见 / 男主说慢一点；女主说：“你好”；男主说：“再见”
女主用温柔的语气说 /  / 女主用温柔的语气说；女主说：“你好”；男主说：“再见”
男主先说 / 再见|你好 / 男主先说；男主说：“再见”；女主说：“你好”
男主说英文 / 你好|Bye / 男主说英文；女主说：“你好”；男主说：“Bye”
都改成旁白 /  / 都改成旁白；旁白：“你好”；旁白：“再见”
台词就一句：“嗨” /  / 台词：“嗨”
他们一起说：“大家好” /  / 他们一起说：“大家好”
女主和男主一起说：“大家好” /  / 女主和男主一起说：“大家好”
男主说：“你好” /  / 男主说：“你好”；男主说：“再见”
男主的台词礼貌一点 / 你好|再见 / 男主的台词礼貌一点；女主说：“你好”；男主说：“再见”
只有男主说话 / 男主：你好|男主：再见 / 只有男主说话；男主说：“你好”；男主说：“再见”`)
	nextLines(t, "女主笑着说：“你好”", `
台词改成“早上好”“今天上新” /  / 女主笑着说：“早上好”；女主笑着说：“今天上新”
再加一句“嗨” /  / 女主笑着说：“你好”；女主说：“嗨”`)
	nextLines(t, "女主说英语", `
女主说日语 /  / 女主说日语
男主说日语 /  / 女主说英语；男主说日语`)
	nextLines(t, voice, `
旁白改成女主说 / 大家好 / 女主说：“大家好”
旁白去掉，女主说：“你好” /  / 旁白去掉；女主说：“你好”
旁白内容改成“欢迎” /  / 旁白：“欢迎”
旁白说慢一点 / 大家好 / 旁白说慢一点；旁白：“大家好”
开头加一句旁白“嗨” / 嗨|大家好 / 开头加一句旁白“嗨”；旁白：“大家好”`)
}

// The plan may have the lines in its notes, or tell there what was asked, and
// name someone as the user does.
func TestLinesInTheNotes(t *testing.T) {
	if said := saidIn(t, &AgentMemory{}, castPair+"让女主打个招呼", shortPlan, "女主说：“你好呀”", ""); said != "女主说：“你好呀”" {
		t.Error(said)
	}
	if said := saidIn(t, &AgentMemory{}, castPair+"女主说两句", shortPlan, "台词改成女主说两句话", "你好|今天真热"); said != "女主说：“你好”；女主说：“今天真热”" {
		t.Error(said)
	}
	e, plan := EditInstructions{}, facePlan{}
	e.AddPerson("大衣女生", "图片1")
	if err := json.Unmarshal([]byte(`{"shots":[{"line":"女主：你好"}]}`), &plan); err != nil {
		t.Fatal(err)
	}
	if e.say(&plan, "", "女主换成@图片1，女主说两句"); !slices.Equal(plan.lines, []string{"大衣女生说：“你好”"}) {
		t.Error(plan.lines)
	}
}

// A line named in a wish for the picture is only the moment of that, and the
// wish reaches the prompt when the plan forgets it. Each row: 第二轮 / 方案里的
// 台词 / what stays said.
func TestWishesBesideTheLines(t *testing.T) {
	const kept = "女主说：“你好”；男主说：“再见”"
	first := AgentMemory{}
	saidIn(t, &first, castPair+"女主说：“你好”，男主说：“再见”", shortPlan, "", "")
	for _, row := range strings.Split(strings.TrimSpace(`
说到“再见”的时候镜头推近 / 你好|再见 / `+kept+`
女主说话的时候看镜头 / 你好|再见 / `+kept+`
女主说完“你好”后挥手 /  / `+kept+`
女主说完后转身 /  / `+kept+`
招牌上写“拜拜” /  / `+kept+`
女主举着写有“加油”的牌子 /  / `+kept+`
蛋糕换成面包 / 你好|再见 / `+kept+`
`), "\n") {
		part := strings.Split(row, " / ")
		for _, noted := range []string{part[0], ""} {
			m := first
			said := saidIn(t, &m, part[0], shortPlan, noted, part[1])
			if !strings.HasSuffix(said, part[2]) || strings.Count(m.Draft.Prompt, part[0]) != 1 {
				t.Errorf("%s, noted %q\n%s", part[0], noted, m.Draft.Prompt)
			}
		}
	}
}

// What stays of the original's sound is told beside a wish on it, and never
// what that changes, also when a released client adds the wish itself.
func TestSoundThatStays(t *testing.T) {
	all := []string{RemakeOriginalAudio, originalSpeech, originalWords}
	for note, want := range map[string]string{
		"戴墨镜": RemakeOriginalAudio, "背景换成海边": RemakeOriginalAudio,
		"音乐换成轻快的": originalSpeech, "背景音乐小一点": originalSpeech, "加点音效": originalSpeech,
		"不要背景音": originalSpeech, "声音不要有杂音": originalSpeech, "去掉杂音": originalSpeech, "只留人声": originalSpeech, "只保留人声": originalSpeech, "只要人声，音乐去掉": originalSpeech,
		"声音换成女声": originalWords, "女主说话温柔一点": originalWords, "旁白语速慢一点": originalWords,
		"只要背景音乐": "", "只保留背景音乐": "", "不要音乐也不要人声": "", "纯音乐": "", "静音": "", "不要旁白": "", "男主不要说话": "", "女主说：“你好”": "", "女主说英文": "",
		"声音用@音频1": "", "女主大声说你好呀": "", "台词由女主大声说": "", "台词改短一点": "",
	} {
		plain := EditInstructions{Source: "视频1"}
		plain.AddPerson("女主", "图片1")
		wished := plain
		wished.Notes = []string{note}
		for _, reference := range []bool{true, false} {
			base, err := plain.PersonPrompt(reference, 2000)
			own, fault := wished.PersonPrompt(reference, 2000)
			if err != nil || fault != nil {
				t.Fatal(err, fault)
			}
			in := JobInput{Kind: "video", Feature: "remake", Prompt: base + remakeNoteMarker + note}
			PrepareVideoPrompt(&in)
			sent, _, _ := strings.Cut(in.Prompt, remakeNoteMarker)
			for _, prompt := range []string{own, sent} {
				said := strings.Split(strings.ReplaceAll(prompt, "\n【约束】", ""), "。")
				for _, kept := range all {
					if (kept == want) != slices.Contains(said, strings.TrimSuffix(kept, "。")) {
						t.Errorf("%s, 参考 %v: want %q\n%s", note, reference, want, prompt)
					}
				}
			}
		}
	}
}
