package mixrender

import (
	"doubo/server/internal/core"
	"doubo/server/internal/mixplan"
	"math"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// postFixtures: a red portrait video at 24 fps with a 440 Hz tone (its last
// second green), a blue one of another size and no sound, a landscape one at
// 30 fps, and 880 Hz and 1500 Hz sounds.
func postFixtures(t *testing.T) (Tools, string) {
	t.Helper()
	tools := Find()
	if !tools.Ready() {
		t.Skip("FFmpeg missing")
	}
	dir := t.TempDir()
	make := func(args ...string) {
		if err := tools.run(t.Context(), args...); err != nil {
			t.Fatal(err)
		}
	}
	make("-f", "lavfi", "-i", "color=red:size=360x640:rate=24:d=2", "-f", "lavfi", "-i", "color=0x00ff00:size=360x640:rate=24:d=1", "-f", "lavfi", "-i", "sine=frequency=440:duration=3",
		"-filter_complex", "[0:v][1:v]concat=n=2[v]", "-map", "[v]", "-map", "2:a", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", filepath.Join(dir, "red.mp4"))
	make("-f", "lavfi", "-i", "color=blue:size=352x640:rate=24:d=2", "-c:v", "libx264", "-pix_fmt", "yuv420p", filepath.Join(dir, "blue.mp4"))
	make("-f", "lavfi", "-i", "color=white:size=640x360:rate=30:d=2", "-f", "lavfi", "-i", "sine=frequency=440:duration=2", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", filepath.Join(dir, "wide.mp4"))
	make("-f", "lavfi", "-i", "sine=frequency=880:duration=3", filepath.Join(dir, "effect.wav"))
	make("-f", "lavfi", "-i", "sine=frequency=1500:duration=1", filepath.Join(dir, "music.wav"))
	return tools, dir
}

// pixel is a colour of the picture at a time, x and y in hundredths.
func pixel(t *testing.T, tools Tools, path string, at float64, x, y int) [3]int {
	t.Helper()
	filter := "crop=2:2:iw*" + num(float64(x)/100) + ":ih*" + num(float64(y)/100)
	data, err := exec.CommandContext(t.Context(), tools.FFmpeg, "-v", "error", "-ss", num(at), "-i", path, "-frames:v", "1", "-vf", filter, "-pix_fmt", "rgb24", "-f", "rawvideo", "-").Output()
	if err != nil || len(data) < 3 {
		t.Fatal(path, at, err)
	}
	return [3]int{int(data[0]), int(data[1]), int(data[2])}
}

func like(got [3]int, want string) bool {
	for i, c := range want { // r, g, b: H high, L low, ? any
		if c == 'H' && got[i] < 170 || c == 'L' && got[i] > 70 {
			return false
		}
	}
	return true
}

func streamOf(t *testing.T, tools Tools, path string) (width, height, frames int) {
	t.Helper()
	text, err := tools.probe(t.Context(), "-select_streams", "v:0", "-count_frames", "-show_entries", "stream=width,height,nb_read_frames", "-of", "csv=p=0", path)
	v := strings.Split(strings.TrimSpace(text), ",")
	if err != nil || len(v) < 3 {
		t.Fatal(text, err)
	}
	width, _ = strconv.Atoi(v[0])
	height, _ = strconv.Atoi(v[1])
	frames, _ = strconv.Atoi(v[2])
	return
}

// Two clips of different sizes, the first cut short, joined in one frame at
// their own rate, each with its sound (or silence) and the music under it.
func TestPostJoinsClipsInOneFrame(t *testing.T) {
	tools, dir := postFixtures(t)
	out := filepath.Join(dir, "out.mp4")
	seconds, err := tools.Post(t.Context(), Post{Dir: dir, Music: filepath.Join(dir, "music.wav"), MusicVolume: 0.5, Clips: []PostClip{
		{Path: filepath.Join(dir, "red.mp4"), To: 1.5}, {Path: filepath.Join(dir, "blue.mp4")}, {Path: filepath.Join(dir, "red.mp4"), From: 2.25},
	}}, out)
	if err != nil || math.Abs(seconds-4.25) > 0.05 {
		t.Fatal(seconds, err)
	}
	if w, h, frames := streamOf(t, tools, out); w != 360 || h != 640 || frames != 102 {
		t.Fatal(w, h, frames)
	}
	for at, want := range map[float64]string{0.1: "HLL", 1.4: "HLL", 1.6: "LLH", 3.4: "LLH", 3.7: "LHL", 4.1: "LHL"} {
		if got := pixel(t, tools, out, at, 50, 50); !like(got, want) {
			t.Error(at, got, want)
		}
	}
	amp := toneMeter(t, t.Context(), tools, out)
	if amp(440, 0.7) < 200 || amp(440, 2.5) > 60 || amp(440, 3.8) < 200 {
		t.Error("each clip keeps its own sound", amp(440, 0.7), amp(440, 2.5), amp(440, 3.8))
	}
	if amp(1500, 2.5) < 100 || amp(1500, 0.8) > amp(1500, 2.5)*0.7 {
		t.Error("the music plays on and stays under the sound", amp(1500, 0.8), amp(1500, 2.5))
	}
}

// Sound alone leaves the picture untouched, bit for bit; what is made is
// laid over the video's own sound, or instead of it.
func TestPostSoundKeepsThePicture(t *testing.T) {
	tools, dir := postFixtures(t)
	red, effect := filepath.Join(dir, "red.mp4"), filepath.Join(dir, "effect.wav")
	hash := func(path string) string {
		b, err := exec.CommandContext(t.Context(), tools.FFmpeg, "-v", "error", "-i", path, "-map", "0:v:0", "-c", "copy", "-f", "hash", "-").Output()
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	for name, tc := range map[string]struct {
		clip     PostClip
		read     string
		own, add bool
	}{
		"over":    {PostClip{Path: red, Effects: effect}, "", true, true},
		"instead": {PostClip{Path: red, Sound: effect}, "", false, true},
		"mute":    {PostClip{Path: red, Mute: true}, "", false, false},
		"read":    {PostClip{Path: red, Mute: true}, effect, false, true},
	} {
		out := filepath.Join(dir, name+".mp4")
		seconds, err := tools.Post(t.Context(), Post{Dir: dir, Clips: []PostClip{tc.clip}, Narration: tc.read}, out)
		if err != nil || math.Abs(seconds-3) > 0.05 || hash(out) != hash(red) {
			t.Fatal(name, seconds, err)
		}
		amp := toneMeter(t, t.Context(), tools, out)
		if (amp(440, 1) > 200) != tc.own || (amp(880, 1) > 60) != tc.add {
			t.Error(name, amp(440, 1), amp(880, 1))
		}
	}
}

// Another shape over a blurred copy or cropped, played faster, through black
// between clips, with subtitles and a title burned in.
func TestPostReshapesSpeedsAndWrites(t *testing.T) {
	tools, dir := postFixtures(t)
	red, wide, out := filepath.Join(dir, "red.mp4"), filepath.Join(dir, "wide.mp4"), filepath.Join(dir, "out.mp4")
	clips := []PostClip{{Path: wide}, {Path: red}}
	seconds, err := tools.Post(t.Context(), Post{Dir: dir, Clips: clips, Ratio: "9:16", Whole: true, Joint: core.PostFade, Speed: 2}, out)
	if err != nil || math.Abs(seconds-2.5) > 0.05 {
		t.Fatal(seconds, err)
	}
	if w, h, frames := streamOf(t, tools, out); w != 360 || h != 640 || frames != 75 { // 24 and 30 fps meet at 30
		t.Fatal(w, h, frames)
	}
	if middle, top := pixel(t, tools, out, 0.5, 50, 50), pixel(t, tools, out, 0.5, 50, 5); !like(middle, "HHH") || top[0] > middle[0]-10 || top[0] < 100 {
		t.Error("the whole picture over a darker copy of itself", middle, top)
	}
	if black := pixel(t, tools, out, 0.98, 50, 50); black[0] > 60 {
		t.Error("through black", black)
	}
	if amp := toneMeter(t, t.Context(), tools, out); amp(440, 1.8) < 200 {
		t.Error("the pitch stays as it was", amp(440, 1.8))
	}
	if _, err := tools.Post(t.Context(), Post{Dir: dir, Clips: clips[:1], Ratio: "9:16"}, out); err != nil { // unless all of it is asked for
		t.Fatal(err)
	}
	if top := pixel(t, tools, out, 0.5, 50, 5); !like(top, "HHH") {
		t.Error("cropped to fill", top)
	}
	// A tall picture made wide keeps more of its upper half than of its lower: that is where the faces are.
	tall := filepath.Join(dir, "tall.mp4")
	if err := tools.run(t.Context(), "-f", "lavfi", "-i", "color=blue:size=360x640:rate=24:d=1", "-vf", "drawbox=x=0:y=ih*30/100:w=iw:h=ih*35/1000:color=white:t=fill", "-c:v", "libx264", "-pix_fmt", "yuv420p", tall); err != nil {
		t.Fatal(err)
	}
	if _, err := tools.Post(t.Context(), Post{Dir: t.TempDir(), Clips: []PostClip{{Path: tall}}, Ratio: "16:9"}, out); err != nil {
		t.Fatal(err)
	}
	if w, h, _ := streamOf(t, tools, out); w != 640 || h != 360 {
		t.Error("made wide", w, h)
	}
	if band, below := pixel(t, tools, out, 0.5, 50, 9), pixel(t, tools, out, 0.5, 50, 50); !like(band, "HHH") || !like(below, "LLH") {
		t.Error("its frame sits above the middle of the tall picture:", band, below)
	}
	words := Post{Dir: dir, Clips: []PostClip{{Path: red}}, Title: "雨夜归人", Captions: []mixplan.Caption{{Text: "你回来了", In: 0.2, Out: 2}}, CaptionStyle: "box", Track: &core.SubtitleTrack{Position: "bottom", Size: "large"}}
	if seconds, err := tools.Post(t.Context(), words, out); err != nil || math.Abs(seconds-3) > 0.05 {
		t.Fatal(seconds, err)
	}
	if bright(t, tools, out, 1, 36, 12) == 0 || bright(t, tools, out, 1, 78, 14) == 0 {
		t.Error("the title and the subtitles are on the picture")
	}
	if bright(t, tools, out, 2.8, 36, 12) != 0 || bright(t, tools, out, 2.8, 78, 14) != 0 {
		t.Error("and off it afterwards")
	}
}

// Areas are repaired in the video's own time, wherever the clip starts.
func TestPostErasesWhileTheWordsShow(t *testing.T) {
	tools, dir := postFixtures(t)
	if !tools.CanErase {
		t.Skip("FFmpeg delogo required")
	}
	src, out := filepath.Join(dir, "words.mp4"), filepath.Join(dir, "out.mp4")
	if err := tools.run(t.Context(), "-f", "lavfi", "-i", "color=black:size=320x240:rate=25:d=3", "-vf", "drawbox=x=64:y=192:w=192:h=12:color=white:t=fill", "-c:v", "libx264", "-pix_fmt", "yuv420p", src); err != nil {
		t.Fatal(err)
	}
	area := core.SubtitleRemoval{X: 10, Y: 76, Width: 80, Height: 14, Start: 1, End: 2}
	clip := PostClip{Path: src, From: 0.5, Erase: []core.SubtitleRemoval{area, {X: 1, Y: 1, Width: 5, Height: 2, End: 0.4}}}
	if seconds, err := tools.Post(t.Context(), Post{Dir: dir, Clips: []PostClip{clip}}, out); err != nil || math.Abs(seconds-2.5) > 0.05 {
		t.Fatal(seconds, err)
	}
	for at, shown := range map[float64]bool{0.2: true, 0.8: false, 1.4: false, 1.8: true} {
		if got := pixel(t, tools, out, at, 50, 82); (got[0] > 150) != shown {
			t.Error(at, got, shown)
		}
	}
}

// bright counts white points in a band of the picture (y, height: hundredths).
func bright(t *testing.T, tools Tools, path string, at float64, y, height int) (n int) {
	t.Helper()
	filter := "crop=iw:ih*" + num(float64(height)/100) + ":0:ih*" + num(float64(y)/100)
	data, err := exec.CommandContext(t.Context(), tools.FFmpeg, "-v", "error", "-ss", num(at), "-i", path, "-frames:v", "1", "-vf", filter, "-pix_fmt", "rgb24", "-f", "rawvideo", "-").Output()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i+2 < len(data); i += 3 {
		if data[i] > 230 && data[i+1] > 230 && data[i+2] > 230 {
			n++
		}
	}
	return n
}
