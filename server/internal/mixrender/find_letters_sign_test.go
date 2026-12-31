package mixrender

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/faces/facetest"
	"path/filepath"
	"testing"
)

// jarred is a video in whose middle shot somebody holds a dark jar with its name on it,
// with captions below it all through or without any.
func jarred(t *testing.T, tools Tools, captions bool) string {
	t.Helper()
	out, font := filepath.Join(t.TempDir(), "in.mp4"), "fontfile='"+fontFile(t)+"':"
	chain := "[1:v]drawtext=" + font + "text='云南高山普洱':fontsize=23:fontcolor=white:x=(w-tw)/2:y=125,drawtext=" + font + "text='净含量357克':fontsize=19:fontcolor=white:x=(w-tw)/2:y=160[jar];" +
		"[0:v][jar]overlay=x='95+5*sin(t*2)':y='270+4*sin(t*1.3)':enable='between(t,3,6)'"
	if captions {
		for _, line := range [][3]string{{"今天带大家喝一口好茶", "0.3", "2.8"}, {"这一罐是朋友送的", "3.2", "5.8"}, {"喜欢的话点个关注吧", "6.2", "8.8"}} {
			chain += ",drawtext=" + font + "text='" + line[0] + "':fontsize=24:fontcolor=white:borderw=2:bordercolor=black:x=(w-tw)/2:y=525:enable='between(t," + line[1] + "," + line[2] + ")'"
		}
	}
	if err := tools.run(t.Context(), "-f", "lavfi", "-i", "gradients=c0=0x6e8fae:c1=0x9a8a6a:size=360x640:rate=24:d=9:speed=0.02:seed=7", "-f", "lavfi", "-i", "color=0x1c2a22:s=170x210:r=24:d=9",
		"-filter_complex", chain, "-c:v", "libx264", "-pix_fmt", "yuv420p", out); err != nil {
		t.Skip("FFmpeg that writes text required: ", err)
	}
	return out
}

// The name on a jar is no caption: a video without any goes to the model as it is, and one
// whose captions are paid to be taken out keeps the name above them.
func TestTheNameOnAJarIsNoCaption(t *testing.T) {
	tools := Find()
	if !tools.Ready() || !tools.CanErase {
		t.Skip("FFmpeg with the filters to take letters out required")
	}
	bare := jarred(t, tools, false)
	v, err := tools.SourceVideo(t.Context(), bare)
	if err != nil || tools.Unworded(t.Context(), bare, &v, nil) || v.Fitted() {
		t.Errorf("the printed name was taken for captions: %q %v", v.Look, err)
	}
	said, out := jarred(t, tools, true), filepath.Join(t.TempDir(), "out.mp4")
	areas, err := tools.FindSubtitles(t.Context(), said, 80, 87)
	if err != nil || len(areas) != 1 {
		t.Fatalf("%+v %v", areas, err)
	}
	if _, err = tools.Post(t.Context(), Post{Dir: t.TempDir(), Clips: []PostClip{{Path: said, Erase: areas}}}, out); err != nil {
		t.Fatal(err)
	}
	if was, now := bright(t, tools, said, 4.5, 58, 16), bright(t, tools, out, 4.5, 58, 16); was < 60 || now*10 < was*9 {
		t.Errorf("the jar's name had %d bright points, %d are left", was, now)
	}
	if was, now := bright(t, tools, said, 4.5, 80, 10), bright(t, tools, out, 4.5, 80, 10); was < 60 || now > was/10 {
		t.Errorf("the captions had %d bright points, %d are left", was, now)
	}
	// and a model is shown the one with captions without them, the jar as it is
	if v, err = tools.SourceVideo(t.Context(), said); err != nil || !tools.Unworded(t.Context(), said, &v, nil) {
		t.Errorf("the captions stay: %v", err)
	}
}

// Whoever can look at them decides: what comes twice may be a caption, what comes often
// a label.
func TestAModelTellsCaptionsFromSigns(t *testing.T) {
	tools := Find()
	if !tools.Ready() || !tools.CanErase {
		t.Skip("FFmpeg with the filters to take letters out required")
	}
	for path, captions := range map[string]bool{jarred(t, tools, true): false, jarred(t, tools, false): true} {
		v, err := tools.SourceVideo(t.Context(), path)
		if err != nil {
			t.Fatal(err)
		}
		asked := 0
		done := tools.Unworded(t.Context(), path, &v, func(_ context.Context, pictures []int, top, foot int) (bool, error) {
			if asked++; len(pictures) == 0 || pictures[len(pictures)-1] >= 9*24 || top < 40 || foot <= top || foot > 95 {
				t.Errorf("asked of %v between %d and %d", pictures, top, foot)
			}
			return captions, nil
		})
		if asked != 1 || done != captions {
			t.Errorf("asked %d times, told %v, and taken out: %v", asked, captions, done)
		}
	}
}

// Light strokes on somebody's face are their eyes and teeth, and those that never change
// are of the scene.
func TestStrokesOnAFaceAreNoCaption(t *testing.T) {
	l := looks{width: 320, height: 568, frames: 6, rate: 2, seconds: 3}
	for range l.frames {
		grey := make([]byte, l.width*l.height)
		for i := range grey {
			grey[i] = 90
		}
		facetest.Draw(grey, l.width, l.height, 160, 220, 120, 0)
		l.data = append(l.data, grey...)
	}
	stripes := func(top int, wide ...int) seen { // as teeth are, or letters
		s := seen{dark: strokeDark, spans: [][2]float64{{0, 3}}}
		for i, wide := range wide {
			for y := top; y < top+10; y++ {
				for x := 160 - wide/2; x < 160+wide/2; x++ {
					l.picture(i)[y*l.width+x] = byte(255 * (x / 3 % 2))
				}
			}
			s.in = append(s.in, i)
		}
		s.lines = core.SubtitleRemoval{X: 5, Y: top*100/l.height - 1, Width: 90, Height: 6}
		return s
	}
	if teeth := stripes(256, 68, 68, 68, 68); !l.onFaces(teeth) {
		t.Error("strokes on the face are captions")
	}
	if said := stripes(470, 68, 68, 160, 160, 100, 220); l.onFaces(said) || l.times(said) != 4 {
		t.Error("four lines of words, one after another:", l.times(said), l.onFaces(said))
	}
	if rail := stripes(520, 120, 120, 128, 120, 122, 120); l.times(rail) != 1 {
		t.Error("a railing comes and goes:", l.times(rail))
	}
}
