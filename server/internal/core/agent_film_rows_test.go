package core

import "testing"

// A row that a message changes is changed by whole clauses: a comma in brackets
// parts none, and what the new plan says the same stays where it stood.
func TestARowIsChangedByWholeClauses(t *testing.T) {
	const cast = "只出现三个人：她（@图片13的长相，黑色长卷发，正红唇）、他（黑色短发，深灰衬衫；黑裤）、男配角（年轻男，始终站在他身后，不出声）"
	for _, c := range []struct{ was, now, q, want string }{
		{"【约束】写实质感，浅景深；" + cast + "；全片无字幕，男配角不说话。", "【约束】写实质感；" + cast + "；声音清楚。", "不要第四个人",
			"【约束】写实质感，浅景深；" + cast + "；全片无字幕，男配角不说话。"},
		{"【约束】写实质感，浅景深；" + cast + "；全片无字幕。", "【约束】写实质感；只出现两个人：她（黑色长卷发，正红唇）和他（黑色短发，深灰衬衫）。", "不要第三个人",
			"【约束】写实质感，浅景深；全片无字幕；只出现两个人：她（黑色长卷发，正红唇）和他（黑色短发，深灰衬衫）。"},
		{"【约束】写实质感，浅景深；" + cast + "。", "【约束】动画质感；" + cast + "。", "最后一句说慢一点",
			"【约束】写实质感，浅景深；" + cast + "。"},
	} {
		if got := mergedRow(c.was, c.now, c.q, false); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.q, got, c.want)
		}
	}
}

// Whom somebody looks at while speaking is not the one who speaks.
func TestTheOneLookedAtDoesNotSpeak(t *testing.T) {
	for text, want := range map[string]string{
		"停一下，呼吸压住，盯着他把最后一句说完：": "",
		"女主盯着他把最后一句说完：":        "女主",
		"她拉着孩子的手，压低声音说：":       "她",
		"老板递给顾客一袋红肠，笑着说：":      "老板",
		"镜头推近，拍了拍小王，说：":        "",
		"父亲低头看看女儿，摇着头说：":       "父亲",
		"她转身离开。他盯着门口开口说：":      "他",
		"切到男人，他看着她，一字一顿地开口说：":  "他",
	} {
		if got := speakerAt(text); got != want {
			t.Errorf("%s got %q", text, got)
		}
	}
}
