package core

import (
	"slices"
	"strings"
	"testing"
)

// The model may note a clause just as the user wrote it. At first that tells
// how something is to be, as there is no result yet, and so it does later
// unless it says what is wrong with the result or how good it is.
func TestNotedInTheUsersWords(t *testing.T) {
	face := faceReference{"女主", "@图片1"}
	for _, tc := range []struct {
		lines        string
		first, later bool
	}{
		{"笑得很开心|表情很惊讶|拿着很多气球|身后有很多人|风很大|雪下得很大|灯光很亮|妆很浓|头发很长|画面真实|脸上有点雀斑|有点小雨|喜欢笑", true, true},
		{"背景没有路人|手里没有东西|画面没有水印|没有对话|没有转场|声音没有回音|什么都不说|手里什么都不拿|看着哪里都行", true, true},
		{"把太乱的背景换成干净的|衣服别换得太正式", true, true},
		{"语气很生气|旁白声音很低沉|声音很温柔|没有背景音乐|全程没有台词", true, true},
		{"最后人不见了|头也没回|没戴帽子|桌上多了一只猫|表情怪怪的|背景看不清|画面不像广告", true, false},
		{"背景换成什么好|背景好看吗", false, false},
	} {
		for _, line := range strings.Split(tc.lines, "|") {
			m := AgentMemory{}
			prompt, edit := turnPlan(t, &m, "女主换成@图片1，"+line+editMark, shortPlan, line, face)
			m = AgentMemory{}
			turnPlan(t, &m, "女主换成@图片1"+editMark, shortPlan, "", face)
			later, laterEdit := turnPlan(t, &m, line+editMark, shortPlan, line, face)
			for i, text := range []string{prompt, edit, later, laterEdit} {
				if want := i < 2 && tc.first || i > 1 && tc.later; slices.Contains(asksFor(text), line) != want {
					t.Errorf("%s, prompt %d: want it %v\n%s", line, i, want, text)
				}
			}
		}
	}
	// Praise and faults are none, nor what the result lacks of an earlier wish.
	for _, line := range strings.Split("背景很好|衣服特别丑|动作很尴尬|头发没变|背景没有变化|声音没有感情|脸很假|好丑|这版很不错|效果特别好|没有墨镜|没有戴墨镜", "|") {
		m := AgentMemory{}
		turnPlan(t, &m, "女主换成@图片1，戴墨镜"+editMark, shortPlan, "戴墨镜", face)
		prompt, edit := turnPlan(t, &m, line+editMark, shortPlan, line, face)
		for _, text := range []string{prompt, edit} {
			if got := asksFor(text); !slices.Equal(got, []string{"戴墨镜"}) {
				t.Errorf("%s: %q", line, got)
			}
		}
	}
}
