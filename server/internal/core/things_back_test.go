package core

import "testing"

// A thing that the user would not have is back as soon as they want it, in whatever
// words, and not for having been found there once more.
func TestARefusedThingComesBack(t *testing.T) {
	for q, rule := range map[string]string{
		"戴上眼镜": "不要戴眼镜", "眼镜还是戴上吧": "不要戴眼镜", "桌上摆瓶花": "桌上不要放花", "来只狗": "不要有狗", "手里拎着包": "不要包", "还是摆瓶花吧": "桌上不要放花",
		"再做一条，花店的，主推玫瑰花": "桌上不要放花", "手机可以有": "不要出现手机", "最后递给他一张卡": "不要有卡",
	} {
		m := AgentMemory{Rules: []string{rule}}
		if note := m.OffNote(q); note != "" {
			t.Errorf("%s: %s", q, note)
		}
		if m.hearThings(q); len(m.Rules) != 0 {
			t.Errorf("%s: %q", q, m.Rules)
		}
	}
	for q, rule := range map[string]string{
		"卡怎么还在": "不要有卡", "还是有手机": "不要手机", "上一版的卡没去掉": "不要有卡", "积分白花了": "桌上不要放花", "手机拍摄的质感": "不要手机", "换成手机竖屏": "不要手机", "背景换成花园": "桌上不要放花",
		"再亮一点": "不要有卡", "我相信你": "不要信", "不要卡": "不要有卡", "这张卡太突兀了": "不要有卡",
	} {
		if m := (AgentMemory{Rules: []string{rule}}); m.OffNote(q) == "" {
			t.Errorf("%s: %s is given up", q, rule)
		}
	}
}
