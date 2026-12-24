package mixrender

import (
	"doubo/server/internal/mixplan"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A caption that does not fit breaks after a phrase near the middle, never
// inside a number or an English word; a short one is left alone.
func TestCaptionsBreakAtPhrases(t *testing.T) {
	fit := perLine(720, captionSize(720, 1280, "")) // portrait 720p: about 14 characters
	for _, c := range []struct{ in, want string }{
		{"系带勾出腰线", "系带勾出腰线"},
		{"米白毛领衬出柔和轮廓，坐下来看看上身效果", `米白毛领衬出柔和轮廓，\N坐下来看看上身效果`},
		{"这件大衣只要299元就能带回家还包邮", `这件大衣只要299元\N就能带回家还包邮`},
		{"新款OVERSIZE廓形大衣今天上新到店", `新款OVERSIZE廓形\N大衣今天上新到店`},
	} {
		if got := wrapCaption(c.in, fit); got != c.want {
			t.Errorf("%s: %s", c.in, got)
		}
	}
	if got := CaptionOverflow([]string{"短句", strings.Repeat("很长的字幕", 8)}, 720, 1280, ""); len(got) != 1 || got[0] != 2 {
		t.Fatal(got)
	}
	if CaptionOverflow([]string{strings.Repeat("很长的字幕", 4)}, 1280, 720, "") != nil {
		t.Fatal("landscape fits more")
	}
	path := filepath.Join(t.TempDir(), "s.ass")
	if err := (Tools{Font: "Noto"}).writeASS(path, "", true, []mixplan.Caption{{Text: "米白毛领衬出柔和轮廓，坐下来看看上身效果", Out: 2}}, 720, 1280, nil); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	if !strings.Contains(string(b), `\fscy100)}米白毛领衬出柔和轮廓，\N坐下来`) {
		t.Fatal(string(b))
	}
}

func TestWrapKeepsFullWidthNumbersAndBrackets(t *testing.T) {
	fit := perLine(720, captionSize(720, 1280, ""))
	got := wrapCaption("今天的价格是１２３４５６７８９０元一件还包邮哦", fit)
	if !strings.Contains(got, `１２３４５６７８９０`) || !strings.Contains(got, `\N`) {
		t.Fatal(got)
	}
	for _, text := range []string{"推荐大家去读一读《人类简史与未来简史合集》", "她说“这件毛领大衣真的特别好看”"} {
		if got := wrapCaption(text, fit); strings.Contains(got, `《\N`) || strings.Contains(got, `“\N`) {
			t.Fatal(got)
		}
	}
}

// Large yellow words on a portrait picture fit about ten to a line: every
// line stays inside it, however many that takes, and ends where a phrase does
// when one ends nearby. The editor's preview breaks the same
// (miniprogram/scripts/mix-frame.test.cjs has these cases too).
func TestEveryLineOfACaptionFits(t *testing.T) {
	for _, c := range []struct {
		fit      float64
		in, want string
	}{
		{10.6, "我等了你很久，外面一直在下雨，路上滑。", "我等了你很久，外面/一直在下雨，路上滑。"},
		{15.8, "我等了你很久，外面一直在下雨，路上滑。", "我等了你很久，/外面一直在下雨，路上滑。"},
		{15.8, "你走吧……我不会再回头了，真的不会了。", "你走吧……我不会再回头了，/真的不会了。"},
		{10.6, "她说：“这件毛领大衣真的特别好看！”然后就买了两件", "她说：“这件毛领大/衣真的特别好看！”/然后就买了两件"},
		{15.8, "那一年——我还记得很清楚——我们第一次来到海边看日出，风很大，浪也很高。", "那一年——我还记得很清楚——/我们第一次来到海边看日出，/风很大，浪也很高。"},
		{10.6, "I have been waiting for you here since yesterday evening", "I have been waiting/for you here since/yesterday evening"},
		{10.6, "新款大衣只要¥1299.99包邮到家", "新款大衣只要/¥1299.99包邮到家"},
	} {
		if got := strings.ReplaceAll(wrapCaption(c.in, c.fit), `\N`, "/"); got != c.want {
			t.Errorf("%.1f %s: %s", c.fit, c.in, got)
		}
		for fit := 5.0; fit < 30; fit += 0.7 {
			lines := strings.Split(wrapCaption(c.in, fit), `\N`)
			for i, line := range lines {
				if textWidth(line) > fit || line == "" || i > 0 && strings.ContainsAny(line[:1], ",.;:!?") {
					t.Errorf("%.1f: %q", fit, lines)
				}
			}
			if strings.ReplaceAll(strings.Join(lines, ""), " ", "") != strings.ReplaceAll(c.in, " ", "") {
				t.Errorf("%.1f: words lost: %q", fit, lines)
			}
		}
	}
	if got := wrapCaption("看aaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", 10.6); got != `看\Naaaaaaaaaaaaaaaaaaa\Naaaaaaaaaaa` {
		t.Error("a word wider than the picture:", got)
	}
}

// FFmpeg writes times with %g; a click at the start of a silent read gives
// "silence_start: 2.26757e-05", which is the start, not 2.3 seconds.
func TestDetectionsReadFFmpegNumbers(t *testing.T) {
	log := "[silencedetect @ 0x1] silence_start: 2.26757e-05\n[silencedetect @ 0x1] silence_end: 4 | silence_duration: 4\n" +
		"[blackdetect @ 0x2] black_start:-0.02 black_end:1.5 black_duration:1.52\n"
	got := detections(log, 4, Expect{Voice: true, VoiceSeconds: 4})
	kinds := []string{}
	for _, f := range got {
		kinds = append(kinds, f.Kind)
	}
	if strings.Join(kinds, ",") != "黑屏,配音几乎无声" || got[0].From != 0 {
		t.Fatal(got)
	}
}
