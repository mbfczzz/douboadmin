package mixrender

import (
	"doubo/server/internal/core"
	"doubo/server/internal/mixplan"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Subtitles come out as large as they are meant to, whatever the font takes
// its size for, and two lines of the box style share one panel.
func TestSubtitlesComeOutAsLargeAsMeant(t *testing.T) {
	tools := Find()
	if !tools.Ready() {
		t.Skip("ffmpeg / ffprobe not installed")
	}
	// The ink of a line on grey, read back from its frame: how wide it is,
	// and the shades of the panel under it.
	draw := func(text, style, size string, w, h int) (wide int, shades map[byte]int) {
		dir := t.TempDir()
		ass, raw := filepath.Join(dir, "s.ass"), filepath.Join(dir, "s.gray")
		if err := tools.writeASS(ass, style, false, []mixplan.Caption{{Text: text, Out: 5}}, w, h, &core.SubtitleTrack{Position: "bottom", Size: size}); err != nil {
			t.Fatal(err)
		}
		if err := tools.run(t.Context(), "-f", "lavfi", "-i", fmt.Sprintf("color=0x808080:duration=1:size=%dx%d", w, h),
			"-vf", "subtitles=filename="+filterPath(ass)+":fontsdir="+filterPath(tools.FontsDir), "-frames:v", "1", "-pix_fmt", "gray", "-f", "rawvideo", raw); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(raw)
		first, last := w, 0
		shades = map[byte]int{}
		for i, v := range b {
			shades[v]++
			if v > 220 {
				first, last = min(first, i%w), max(last, i%w)
			}
		}
		return last - first, shades
	}
	for _, c := range []struct {
		w, h  int
		size  string
		share float64
	}{{720, 1280, "normal", 1}, {1280, 720, "normal", 1}, {720, 1280, "large", 1.2}} {
		want := 10 * float64(captionSize(c.w, c.h, "")) * c.share
		if got, _ := draw(strings.Repeat("国", 10), "", c.size, c.w, c.h); float64(got) < want*0.93 || float64(got) > want*1.03 {
			t.Errorf("%dx%d %s: ten characters are %d wide, not %.0f", c.w, c.h, c.size, got, want)
		}
	}
	if got, _ := draw("我等了你很久，外面一直在下雨，路上滑。", "bold", "large", 720, 1280); got > 720*9/10+20 {
		t.Error("two large lines run out of a portrait picture:", got)
	}
	_, shades := draw("米白毛领衬出柔和轮廓，坐下来看看上身效果", "box", "normal", 720, 1280)
	panels := 0 // even areas darker than the picture
	for shade, n := range shades {
		if shade < 110 && n > 1500 {
			panels++
		}
	}
	if panels != 1 {
		t.Error("shades of the panel behind two lines:", panels, shades)
	}
}

// A font that does not say how high it is leaves sizes as they are.
func TestAFontThatCannotBeRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f.ttf")
	if got := fontCell(path); got != 1 {
		t.Fatal(got)
	}
	os.WriteFile(path, []byte("ttcf not a font at all"), 0o600)
	if got := fontCell(path); got != 1 {
		t.Fatal(got)
	}
	if (Tools{}).fontSize(40) != 40 || (Tools{cell: 1.448}).fontSize(40) != 58 {
		t.Fatal("sizes")
	}
}
