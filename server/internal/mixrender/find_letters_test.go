package mixrender

import (
	"doubo/server/internal/faces"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// jumping is a video whose captions come in several sizes at several heights, a
// red board above them.
func jumping(t *testing.T, tools Tools) string {
	t.Helper()
	dir := t.TempDir()
	words, out := filepath.Join(dir, "words.ass"), filepath.Join(dir, "in.mp4")
	ass := "[Script Info]\nScriptType: v4.00+\nPlayResX: 360\nPlayResY: 640\n\n[V4+ Styles]\nFormat: Name, Fontsize, PrimaryColour, OutlineColour, BorderStyle, Outline, Shadow, Alignment\n" +
		"Style: A,30,&H00FFFFFF,&H00101010,1,2,0,5\n\n[Events]\nFormat: Layer, Start, End, Style, Text\n"
	for i, line := range []struct {
		size, y int
		text    string
	}{{28, 412, "不要去喜欢小气的人"}, {46, 470, "金钱和行动"}, {24, 536, "没有付出的爱不算是爱"}, {44, 420, "你买不起"}, {26, 520, "我不物质只看真心"}} {
		ass += fmt.Sprintf("Dialogue: 0,0:00:0%d.20,0:00:0%d.90,A,{\\pos(180,%d)\\fs%d}%s\n", 2*i, 2*i+1, line.y, line.size, line.text)
	}
	if err := os.WriteFile(words, []byte(ass), 0o600); err != nil {
		t.Fatal(err)
	}
	filter := "drawbox=x=60:y=190:w=240:h=170:color=red:t=fill,noise=alls=8:allf=t,ass=" + filterPath(words)
	if tools.FontsDir != "" {
		filter += ":fontsdir=" + filterPath(tools.FontsDir)
	}
	if err := tools.run(t.Context(), "-f", "lavfi", "-i", "gradients=c0=0x2e6f9e:c1=0x4a3a2a:size=360x640:rate=24:d=10:speed=0.05:seed=7", "-vf", filter, "-c:v", "libx264", "-pix_fmt", "yuv420p", out); err != nil {
		t.Fatal(err)
	}
	return out
}

// reds is how much red there is where the captions are.
func reds(t *testing.T, tools Tools, path string, at float64) (n int) {
	t.Helper()
	data, err := exec.CommandContext(t.Context(), tools.FFmpeg, "-v", "error", "-ss", num(at), "-i", path, "-frames:v", "1", "-vf", "crop=iw:ih*0.28:0:ih*0.6", "-pix_fmt", "rgb24", "-f", "rawvideo", "-").Output()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i+2 < len(data); i += 3 {
		if data[i] > 180 && data[i+1] < 70 && data[i+2] < 70 {
			n++
		}
	}
	return n
}

// Captions that jump about take a tall box. It is not filled with what stands
// above it, upside down: only the letters go.
func TestCaptionsThatJumpAboutLeaveThePictureAsItIs(t *testing.T) {
	tools := Find()
	if !tools.Ready() || !tools.CanErase || !tools.CanClear {
		t.Skip("FFmpeg with the filters to take letters out, and libass, required")
	}
	words, out, shown := jumping(t, tools), filepath.Join(t.TempDir(), "out.mp4"), filepath.Join(t.TempDir(), "shown.mp4")
	areas, err := tools.FindSubtitles(t.Context(), words, 62, 86)
	if err != nil || len(areas) == 0 || areas[0].Letters <= 0 {
		t.Fatalf("%+v %v", areas, err)
	}
	if _, err := tools.Post(t.Context(), Post{Dir: t.TempDir(), Clips: []PostClip{{Path: words, Erase: areas}}}, out); err != nil {
		t.Fatal(err)
	}
	// And a model is shown it without them.
	v, err := tools.SourceVideo(t.Context(), words)
	if err != nil || !tools.Unworded(t.Context(), words, &v, nil) || !strings.Contains(v.Look, "[") {
		t.Fatalf("%+v %v", v, err)
	}
	if err = tools.ReadyCopy(t.Context(), words, shown, v, faces.Film{}, false); err != nil {
		t.Fatal(err)
	}
	for _, at := range []float64{1, 3, 5, 7, 9} {
		was := bright(t, tools, words, at, 60, 28)
		for name, path := range map[string]string{"去字幕": out, "for a model": shown} {
			if now, red := bright(t, tools, path, at, 60, 28), reds(t, tools, path, at); was < 60 || now > was/4 || red > 40 {
				t.Errorf("%s, at %v: %d bright points of the words, %d left, %d of the board", name, at, was, now, red)
			}
		}
	}
	// A video without any goes as it is.
	plain := subtitled(t, tools, "4", nil, nil)
	if v, _ = tools.SourceVideo(t.Context(), plain); tools.Unworded(t.Context(), plain, &v, nil) || v.Fitted() {
		t.Error(v.Look)
	}
}
