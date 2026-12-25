package core

import (
	"strings"
	"testing"
)

// What the message does not take away of the last work's materials stays in a
// revision, by the use it had there.
func TestARevisionKeepsItsMaterials(t *testing.T) {
	const scene = "近景，女孩坐在窗边看向窗外，阳光落在她的脸上，她慢慢笑了。"
	const lost = `{"kind":"video","prompt":"` + scene + `"}`
	last := func(refs string) AgentMemory {
		m := draftMemory()
		m.Draft.Prompt = scene + refs
		return m
	}
	const refs = "人物参考@图片12。配乐用@音频3。参考@视频2的运镜。"
	for q, want := range map[string]struct{ has, not string }{
		"语气再活泼一点":   {"人物参考@图片12。", ""},
		"把字幕去掉":     {"人物参考@图片12。", ""},
		"换成横屏":      {"人物参考@图片12。", ""},
		"不要这张照片了":   {"近景", "图片12"},
		"换一个人来演":    {"近景", "图片12"},
		"重新写一版开头":   {"近景", "图片12"},
		"不要图片，纯文字做": {"近景", "图片12"},
	} {
		got := revisedMemoryPlan(last(refs), q, lost)
		if !strings.Contains(got, want.has) || want.not != "" && strings.Contains(got, want.not) {
			t.Errorf("%q: %s", q, got)
		}
	}
	// Its use can be told from the last work's roles, or not at all.
	if got := revisedMemoryPlan(last("她举着@图片12。"), "语气再活泼一点", lost); !strings.Contains(got, "@图片12") {
		t.Error(got)
	}
	// Another picture in its place is asked about, unless the message speaks of one.
	const other = `{"kind":"video","prompt":"` + scene + `人物参考@图片4。配乐用@音频3。参考@视频2的运镜。"}`
	for _, q := range []string{"语气再活泼一点", "继续，语气再活泼一点"} {
		if got := revisedMemoryPlan(last(refs), q, other); got != "人物本来用的是图片12，这版却用了图片4。用哪个？" {
			t.Error(q, got)
		}
	}
	for _, q := range []string{"人物换成@图片4", "用那张红衣服的照片"} {
		if got := revisedMemoryPlan(last(refs), q, other); !strings.Contains(got, "@图片4") || strings.Contains(got, "@图片12") {
			t.Error(q, got)
		}
	}
	if got := revisedMemoryPlan(last("她举着@图片12。"), "继续，语气再活泼一点", other); got != "这版换掉了上一版用的图片。要沿用上一版的，还是用新的？" {
		t.Error(got) // what it was for was not said
	}
	// One of several with the same use is only one that was left out.
	m := last("商品外观参考@图片12、@图片5。")
	m.Files["图片5"] = "p5"
	if got := revisedMemoryPlan(m, "语气再活泼一点", `{"kind":"video","prompt":"`+scene+`商品外观参考@图片12。"}`); !strings.Contains(got, "@图片5") {
		t.Error(got)
	}
}
