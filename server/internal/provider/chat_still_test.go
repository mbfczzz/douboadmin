package provider

import (
	"context"
	"doubo/server/internal/core"
	"errors"
	"strings"
	"testing"
)

// 截一张第3秒的画面: the Agent cuts it then and there from the video that is
// meant, it is among the project's materials by the time the reply is
// written, and the reply is told its name. No video is watched for it, no
// plan is asked for; a cover, a cut and the next part are other turns.
func TestAStillAskedForInWordsIsCutThenAndThere(t *testing.T) {
	d := filmProjectOf(t)
	older := d.make(0, "一只猫在窗台上看雨。")
	video := d.make(0, "林晚在雨里回头。")
	for q, c := range map[string]struct {
		about string
		of    string
		at    float64
	}{
		"截一张第3秒的画面": {"", video, 3},
		"把最后一帧存成图片": {"", video, 0},
		"帮我截个图":     {older, older, 0},
		"取这条视频的第一帧": {older, older, 0.1},
		"第50秒截一张图":  {"", video, 0}, // it is not that long: its end
	} {
		j := d.reelAsk(q)
		j.Input.About = c.about
		j = projectTurn(t.Context(), d, j, false)
		r := reelOf(j)
		if r == nil || r.Still == nil || !strings.HasPrefix(r.Still.Name, "图片") || r.Still.At != c.at || d.labels()[core.FrameID(c.of, c.at)] != r.Still.Name || r.Told || len(d.seen) != 0 {
			t.Fatalf("%s: still %+v, told %v, watched %v, labels %v", q, r.Still, r.Told, d.seen, d.labels())
		}
		system, note := d.told(j)
		if strings.Contains(system, "clips 按播放顺序写") || !strings.Contains(note, "【截帧】已按用户这句话截好") || !strings.Contains(note, "@"+r.Still.Name) || !strings.Contains(note, "不出方案") {
			t.Errorf("%s: %s", q, note)
		}
	}
	// Other turns: nothing is cut for them here.
	for _, q := range []string{"截取前5秒", "给刚才的视频加个字幕", "这条视频怎么样", "把字幕去掉"} {
		if r := reelOf(projectTurn(t.Context(), d, d.reelAsk(q), false)); r != nil && r.Still != nil {
			t.Errorf("%s: %+v", q, r.Still)
		}
	}
	// It cannot be had just now: the user is shown where to take it themselves.
	cut := FrameOf
	FrameOf = func(context.Context, string, string, float64) (string, error) { return "", errors.New("no picture") }
	defer func() { FrameOf = cut }()
	j := projectTurn(t.Context(), d, d.reelAsk("截一张第2秒的画面"), false)
	if r := reelOf(j); r == nil || r.Still == nil || r.Still.Name != "" {
		t.Fatalf("%+v", r)
	}
	if _, note := d.told(j); !strings.Contains(note, "这次没截到") || !strings.Contains(note, "「更多 → 截帧」") {
		t.Error(note)
	}
}
