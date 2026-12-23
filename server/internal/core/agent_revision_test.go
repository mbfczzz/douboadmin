package core

import (
	"strings"
	"testing"
)

func TestNoUnexpectedRestoredReferences(t *testing.T) {
	for _, tc := range []struct {
		q, body string
		omit    []string
	}{
		{"其他不变，不要任何参考素材", "窗边近景。", []string{"图片", "视频", "音频"}},
		{"只用图片，继续生成", "窗边近景。", []string{"视频", "音频"}},
		{"继续调整，去掉背景音乐", "窗边近景。", []string{"音频"}},
		{"按上一版改，不要使用参考图", "窗边近景。", []string{"图片"}},
		{"继续改，只用原视频", "窗边近景。", []string{"图片", "音频"}},
		{"继续调整，去掉字幕", "窗边近景。", nil},
	} {
		got := revisedMemoryPlan(draftMemory(), tc.q, string(Data(map[string]string{"kind": "video", "prompt": tc.body})))
		if !strings.Contains(got, "```plan") {
			t.Errorf("%s lost the plan: %s", tc.q, got)
		}
		for _, kind := range []string{"图片", "视频", "音频"} {
			want := !containsAny(kind, tc.omit...)
			if strings.Contains(got, "@"+kind) != want {
				t.Errorf("%s: %s wanted %t", tc.q, kind, want)
			}
		}
	}
}

func TestMediaSelectionIsNotAnEditInsideTheMedia(t *testing.T) {
	for _, tc := range []struct {
		q    string
		want MaterialUse
	}{
		{"只使用图片和音频，继续生成", MaterialUse{WithoutVideo: true}},
		{"只用图片、视频", MaterialUse{WithoutAudio: true}},
		{"只用@图片12", MaterialUse{WithoutVideo: true, WithoutAudio: true}},
		{"只用参考图和原视频", MaterialUse{WithoutAudio: true}},
		{"只用视频里的运镜，人物用图片", MaterialUse{}},
		{"去掉原视频里的字幕", MaterialUse{}},
		{"不要删掉图片", MaterialUse{}},
		{"不用参考图了，改成只用图片", MaterialUse{WithoutVideo: true, WithoutAudio: true}},
		{"不要背景音乐，保留音频", MaterialUse{}},
		{"只保留背景音乐", MaterialUse{}},
		{"只用音乐，不要人声", MaterialUse{}},
		{"只用音频", MaterialUse{WithoutImage: true, WithoutVideo: true}},
		{"删除视频封面文字", MaterialUse{}},
		{"用@图２，不用@图片1", MaterialUse{}},
		{"用@图片2，不带@视频1", MaterialUse{WithoutVideo: true}},
	} {
		var use MaterialUse
		use.materialRules(tc.q)
		if use != tc.want {
			t.Errorf("%q got %+v want %+v", tc.q, use, tc.want)
		}
	}
}

func TestRevisionChangesMediumAndKeepsSeparateSettings(t *testing.T) {
	m := draftMemory()
	names := map[string]string{"v": "视频2", "p": "图片12", "a": "音频3"}
	job := NewJob("u", "poster", JobInput{Kind: "chat", Prompt: "改成一张商品海报"})
	job.Result = "```plan\n" + `{"kind":"image","prompt":"@图片12的商品","ratio":"3:4","resolution":"2K"}` + "\n```"
	m.Observe(job, names)
	if m.Settings != (MemorySpec{0, "3:4", "2K"}) {
		t.Fatalf("inherited film settings: %+v", m.Settings)
	}
	got := revisedMemoryPlan(m, "只改标题", `{"kind":"image","prompt":"海报正文"}`)
	if !strings.Contains(got, `"ratio":"3:4"`) || strings.Contains(got, "@视频") {
		t.Error(got)
	}
}

func TestQuotedInstructionsAndPartialNumbers(t *testing.T) {
	s := MemorySpec{15, "9:16", "720p"}
	for _, q := range []string{"台词改成“前面排队只要3秒”", "把文案换成「改成16:9」", "特写0.5秒", "转场1.2秒", "时间显示1:10", "钟表显示11:11"} {
		next := s
		next.adjust(q)
		if next != s {
			t.Errorf("%q changed settings: %+v", q, next)
		}
	}
	if got := subtitlePreference("把台词改成「不要字幕」"); got != 0 {
		t.Fatal("treated dialogue as subtitle instruction")
	}
	if outputFormat("台词改成「做一张海报」") != "" {
		t.Fatal("treated dialogue as change of medium")
	}
}

func TestLocalReplacementDoesNotResetWholeProject(t *testing.T) {
	m := draftMemory()
	names := map[string]string{"v": "视频2", "p": "图片12", "a": "音频3", "new": "图片13"}
	in := JobInput{Prompt: "把原视频里的女主换成另一个人，动作保持不变", Assets: []string{"new"}}
	if got := m.ForTurn(in, names); got.Files["视频2"] != "v" {
		t.Fatal("local replacement lost original")
	}
}

func TestRevisionDoesNotUseStaleThumbnail(t *testing.T) {
	m := draftMemory()
	for _, asset := range []string{"图片1", "音频1"} {
		got := revisedMemoryPlan(m, "只改开头", `{"kind":"video","prompt":"窗边","shots":[{"scene":"窗边","asset":"`+asset+`"}]}`)
		if strings.Contains(got, "```plan") && strings.Contains(got, asset+"\"") {
			t.Error("stale shot material", asset)
		}
	}
}

func TestAdviceAndQuotedCopyDoNotChangeSettings(t *testing.T) {
	for _, q := range []string{"如果改成横屏会好点吗？", "假如拍成8秒，效果会怎样？", "要是换成4K呢？", "把台词改成「等我3秒」", "开头停顿0.5秒", "把口播换成“1:10的比例”"} {
		m := draftMemory()
		m.Observe(NewJob("u", "q", JobInput{Kind: "chat", Prompt: q}), map[string]string{"v": "视频2", "p": "图片12", "a": "音频3"})
		if m.Settings != draftMemory().Settings {
			t.Errorf("%s overwrote specs: %+v", q, m.Settings)
		}
	}
}
