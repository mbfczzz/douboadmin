package core

import (
	"strings"
	"testing"
)

// Who is not content with the last plan wants it put right, not talked over.
func TestComplaintsAreNoQuestions(t *testing.T) {
	for _, q := range []string{
		"台词你全部弄错了", "台词呢", "乱七八糟", "你搞的什么呀", "很差劲", "完全错了", "你做的完全不是按我的要求", "还是不行", "你这老出错", "真服了", "什么玩意？",
		"口播不行，没有钩子", "台词怎么给我变了", "台词全改了？！", "台词为啥改了，让你用视频里面的台词", "你为啥要改", "哪里来三个人，不需要", "这不是浪费我积分吗", "为什么没有配角呢，我晕死",
		"不是只有一个图片吗，你哪来的两个",
	} {
		if !findsFault(unspoken(instructions(q))) || adviceOnly(q) {
			t.Errorf("%q is a complaint: %v, advice %v", q, findsFault(q), adviceOnly(q))
		}
		if guide := AgentResponseGuide(nil, q); !strings.Contains(guide, "这不是新要求") || strings.Contains(guide, "本轮是咨询") {
			t.Errorf("%q: %s", q, guide)
		}
	}
	for _, q := range []string{
		"需要多少秒", "分析这个视频", "帮我看看去干净了没", "什么原因又失败了", "为什么这版没有换脸？", "为什么复刻模式失败了", "怎么确认？", "把客人说的那句改成我为什么没去呢", "换个结尾", "加一段客人道谢的",
	} {
		if findsFault(unspoken(instructions(q))) {
			t.Errorf("%q finds no fault with a plan", q)
		}
	}
}

// Who wants to read it all first gets it in the reply.
func TestWhoWantsToReadThePlanFirst(t *testing.T) {
	for _, q := range []string{"不要加台词，每个分段先给我看", "你把每段发出来我先看", "你再发一遍，我看后再做", "你列出来呀", "你出来分镜头我看看"} {
		if guide := AgentResponseGuide(nil, q); !strings.Contains(guide, "把全片逐段写在正文里") {
			t.Errorf("%q: %s", q, guide)
		}
	}
	for _, q := range []string{"换个结尾", "女主看看镜头再转身", "第一段给我加个特写"} {
		if guide := AgentResponseGuide(nil, q); strings.Contains(guide, "把全片逐段写在正文里") {
			t.Errorf("%q asks to see nothing first", q)
		}
	}
}

// What is to be made is no consultation, though a word of it asks something;
// words alone are wanted only where that is said.
func TestWhatIsAskedForIsMade(t *testing.T) {
	for _, q := range []string{
		"用图1的人物出15秒的口播视频", "按我给你的提示词生成", "用方案二的提示词给我生成视频", "我只要口播，不要生成任何的标题", "《火锅底料怎么选》\n镜头1：老板拿起一包底料。\n镜头2：下锅。\n做成15秒视频", "如果有违禁词就去掉。生成一条15秒的视频",
	} {
		if adviceOnly(q) || AgentTextOnly(q) {
			t.Errorf("%q: advice %v, words only %v", q, adviceOnly(q), AgentTextOnly(q))
		}
	}
	for _, q := range []string{"火锅底料怎么选？", "这个视频怎么样"} {
		if !adviceOnly(q) {
			t.Errorf("%q asks for advice", q)
		}
	}
	for _, q := range []string{"把每一集的提示词都发给我", "提示词给我看看", "只要文案，不要生成视频"} {
		if !AgentTextOnly(q) {
			t.Errorf("%q wants words", q)
		}
	}
}
