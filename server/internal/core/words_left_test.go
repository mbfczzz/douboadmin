package core

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// A part whose people talk without a word being told says the next of the lines.
func TestAPartThatOnlySaysTheyTalkGetsTheNextLines(t *testing.T) {
	m := AgentMemory{}
	message := "分三段拍这个剧本\n" + strings.Join(partScript, "\n")
	m.keepLines(message, partPlan(1, "", 1, 2, 3).Prompt)
	m.Film = readFilm(partPlan(1, "").Film)
	m.Confirmed = MemoryWork{JobID: "made", Kind: "video", Part: 1, Prompt: partPlan(1, "", 1, 2, 3).Prompt}
	plan := partPlan(2, "")
	plan.Prompt = "镜头1：女主抬头开口反问。\n镜头2：男主冷着脸把话说完。"
	if said := strings.Join(scriptSaid(m.given(plan, "接着拍")), ""); !strings.HasPrefix(said, "你查我？你凭什么查我？") {
		t.Error(said)
	}
	m.Draft = MemoryWork{JobID: "d", Kind: "video", Part: 2, Prompt: partPlan(2, "", 4, 5).Prompt} // this part's plan told its own
	if said := strings.Join(scriptSaid(m.given(plan, "光线暗一点")), ""); !strings.Contains(said, "别人的车") || strings.Contains(said, "接我的司机") {
		t.Error(said)
	}
}

// "哼！" stands by itself in a line, and is missed when it is gone.
func TestACryOfItsOwnIsNotLost(t *testing.T) {
	script := "台词：\n女：哼！我说句不好听的，你别介意。\n男：你说吧，我听着呢。"
	m := AgentMemory{}
	m.keepLines(script, "镜头1：女主说：“哼！我说句不好听的，你别介意。”\n镜头2：男主说：“你说吧，我听着呢。”")
	visual, _, _ := m.spoken(facePlan{Prompt: "镜头1：女主说：“我说句不好听的，你别介意。”\n镜头2：男主说：“你说吧，我听着呢。”", Duration: Data(15)}, "语气再冷一点")
	if !strings.Contains(visual, "哼！我说句不好听的，你别介意。") || strings.Count(visual, "不好听的") != 1 {
		t.Error(visual)
	}
}

// The first line of a script goes before the one that opens the plan.
func TestALineBeforeTheFirstIsSaidFirst(t *testing.T) {
	script := "台词：\n旁白：这一年，她三十二岁。\n女：我不想再等了。\n男：那就走吧。"
	m := AgentMemory{}
	m.keepLines(script, "镜头1：旁白：“这一年，她三十二岁。”女主说：“我不想再等了。”\n镜头2：男主说：“那就走吧。”")
	visual, _, _ := m.spoken(facePlan{Prompt: "镜头1：女主合上电脑，说：“我不想再等了。”\n镜头2：男主说：“那就走吧。”", Duration: Data(15)}, "光线暗一点")
	a, b := strings.Index(visual, "这一年，她三十二岁。"), strings.Index(visual, "我不想再等了。")
	if a < 0 || b < a {
		t.Error(visual)
	}
}

func TestTheOnePersonOfAText(t *testing.T) {
	for text, want := range map[string]string{
		"一位年轻男子走进来，男子坐下": "年轻男子", "女主看着男主": "", "主角为@图片5的男子，他走进店里": "男子", "主角和男子握手": "", "人物站在窗边": "人物", "店里空无一物": "",
	} {
		if got := soleOne(text); got != want {
			t.Errorf("%s: %q, want %q", text, got, want)
		}
	}
	for text, want := range map[string]string{"镜头切到女主": "女主", "男主的正面特写": "男主", "切到女主，再给到男主特写": "", "推近窗外的海": ""} {
		if got := shotIsOn(text); got != want {
			t.Errorf("%s: %q, want %q", text, got, want)
		}
	}
}

// A long shot is told on the card by what somebody does in it.
func TestAGlimpseOfALongShot(t *testing.T) {
	const shot = "（门头到诊室）：镜头从街道对面缓慢推近，越过来往的车流和自行车，门头招牌逐渐清晰，树影落在台阶上。孙大夫低头给病人把脉，说：“别着急。”随后写下药方；窗外的光慢慢变暖，灰尘在光里浮动。"
	got := glimpse(shot, 40)
	if n := utf8.RuneCountInString(got); n > 40 || !strings.Contains(got, "孙大夫低头给病人把脉") || strings.Contains(got, "别着急") || strings.Contains(got, "门头到诊室") {
		t.Errorf("%d %s", n, got)
	}
	if got := glimpse("（收尾）：她转身离开；", 40); got != "她转身离开" {
		t.Error(got)
	}
}

// The words of a card's line, without who says them or how.
func TestTheWordsOfARow(t *testing.T) {
	for line, want := range map[string]string{
		"男主：“走吧。”": "走吧。", "背影对话者：你再说一遍。": "你再说一遍。", "他低声说「别回头」，又说「快走」": "别回头快走", "欢迎光临": "欢迎光临", "旁白（低沉）：那一年": "那一年",
	} {
		if got := spokenOnly(line); bareText(got) != bareText(want) {
			t.Errorf("%s: %q", line, got)
		}
	}
}

// Whose the words of a song are, where the row of its shot tells of singing.
func TestARowOfASong(t *testing.T) {
	for _, c := range []struct {
		shot planShot
		by   string
		want bool
	}{
		{planShot{Line: "女主（唱）：春风吹过小镇"}, "女主", true},
		{planShot{Line: "女主：你听见了吗"}, "女主", false},
		{planShot{Line: "春风吹过小镇", Scene: "空镜，田野"}, "女主", true},
		{planShot{Line: "春风吹过小镇", OnCamera: Data("男主")}, "女主", false},
	} {
		if got := (teller{}).sings(c.shot, c.by); got != c.want {
			t.Errorf("%+v by %s: %v", c.shot, c.by, got)
		}
	}
}
