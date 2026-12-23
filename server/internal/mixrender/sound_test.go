package mixrender

import (
	"context"
	"doubo/server/internal/core"
	"math"
	"os/exec"
	"path/filepath"
	"testing"
)

// A centre-panned tone (440 Hz) and a left-only tone (880 Hz) exercise
// real stereo separation. The two spoken lines have distinct test tones.
func TestSoundEditsKeepThePictureAndChangeTheAudio(t *testing.T) {
	tools := Find()
	if !tools.Ready() {
		t.Skip("FFmpeg missing")
	}
	ctx, dir := t.Context(), t.TempDir()
	src := filepath.Join(dir, "video.mp4")
	left := "0.2*sin(2*PI*440*t)+0.2*sin(2*PI*880*t)"
	if err := tools.run(ctx, "-f", "lavfi", "-i", "testsrc2=size=360x640:rate=25:d=2", "-f", "lavfi", "-i", "aevalsrc="+left+"|0.2*sin(2*PI*440*t):d=2", "-c:v", "libx264", "-c:a", "aac", src); err != nil {
		t.Fatal(err)
	}
	makeLine := func(name, tone string) string {
		path := filepath.Join(dir, name+".wav")
		if err := tools.run(ctx, "-f", "lavfi", "-i", "sine=frequency="+tone+":duration=0.65", path); err != nil {
			t.Fatal(err)
		}
		return path
	}
	one, two := makeLine("one", "600"), makeLine("two", "1200")
	videoHash := func(path string) string {
		b, err := exec.CommandContext(ctx, tools.FFmpeg, "-v", "error", "-i", path, "-map", "0:v:0", "-c", "copy", "-f", "hash", "-").Output()
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	original := videoHash(src)
	for _, tc := range []struct {
		action, stem string
		inputs       []string
		start        float64
	}{
		{"redub", "", []string{one}, 0}, {"translate", "", []string{two}, 0}, {"cast", "", []string{one, two}, 0},
		{"effects", "", []string{one}, 1}, {"music", "", []string{one}, 0},
		{"separate", "vocal", nil, 0}, {"separate", "backing", nil, 0},
	} {
		t.Run(tc.action+tc.stem, func(t *testing.T) {
			out := filepath.Join(dir, tc.action+tc.stem+".mp4")
			in := core.JobInput{Duration: 10, Mix: &core.MixInput{MusicVolume: 0.8, KeepOriginalAudio: true,
				Sound: &core.SoundTrack{Action: tc.action, Stem: tc.stem, Start: tc.start}}}
			duration, err := tools.EditSound(ctx, src, tc.inputs, out, in)
			if err != nil || math.Abs(duration-2) > .1 {
				t.Fatal(duration, err)
			}
			if videoHash(out) != original {
				t.Fatal("video was re-encoded or cut")
			}
			amp := toneMeter(t, ctx, tools, out)
			switch tc.action + tc.stem {
			case "separatevocal":
				if amp(440, .5) < amp(880, .5)*5 || amp(440, .5) < 300 {
					t.Fatal("centre not isolated")
				}
			case "separatebacking":
				if amp(880, .5) < amp(440, .5)*5 || amp(880, .5) < 300 {
					t.Fatal("backing not isolated")
				}
			case "cast":
				if amp(600, .2) < 200 || amp(1200, .85) < 200 {
					t.Fatal("dialogue order")
				}
			case "effects":
				if amp(600, .3) > 60 || amp(600, 1.2) < 200 || amp(440, .3) < 200 {
					t.Fatal("effect offset")
				}
			case "music":
				if amp(600, 1.15) < 35 || amp(440, .3) < 200 {
					t.Fatal("music not looped or original muted")
				}
			case "redub":
				if amp(600, .2) < 200 || amp(440, .2) > 60 {
					t.Fatal("original voice was not replaced")
				}
			case "translate":
				if amp(1200, .2) < 200 {
					t.Fatal("missing translated audio")
				}
			}
		})
	}
}

// A made effect is heard at the time chosen, whatever pause it starts with.
func TestAMadeEffectSkipsItsSilentStart(t *testing.T) {
	tools := Find()
	if !tools.Ready() {
		t.Skip("FFmpeg missing")
	}
	ctx, dir := t.Context(), t.TempDir()
	src, late, out := filepath.Join(dir, "v.mp4"), filepath.Join(dir, "late.wav"), filepath.Join(dir, "out.mp4")
	if err := tools.run(ctx, "-f", "lavfi", "-i", "testsrc2=size=180x320:rate=25:d=2", "-c:v", "libx264", src); err != nil {
		t.Fatal(err)
	}
	if err := tools.run(ctx, "-f", "lavfi", "-i", "sine=frequency=600:duration=0.6", "-af", "adelay=900", late); err != nil {
		t.Fatal(err)
	}
	in := core.JobInput{Duration: 10, Mix: &core.MixInput{MusicVolume: 0.8, SoundModel: "seed", Sound: &core.SoundTrack{Action: "effects", Start: 1}}}
	if _, err := tools.EditSound(ctx, src, []string{late}, out, in); err != nil {
		t.Fatal(err)
	}
	if amp := toneMeter(t, ctx, tools, out); amp(600, .4) > 60 || amp(600, 1.2) < 200 {
		t.Fatal("effect offset", amp(600, .4), amp(600, 1.2))
	}
}

func toneMeter(t *testing.T, ctx context.Context, tools Tools, path string) func(int, float64) float64 {
	raw, err := exec.CommandContext(ctx, tools.FFmpeg, "-v", "error", "-i", path, "-vn", "-af", "pan=mono|c0=c0", "-ar", "8000", "-f", "s16le", "-").Output()
	if err != nil || len(raw) < 28000 {
		t.Fatal("cannot read track", err)
	}
	return func(hz int, at float64) float64 {
		var x, y float64
		for i := range 1600 {
			k := 2 * (int(at*8000) + i)
			v := float64(int16(raw[k]) | int16(raw[k+1])<<8)
			a := 2 * math.Pi * float64(hz*i) / 8000
			x += v * math.Sin(a)
			y += v * math.Cos(a)
		}
		return math.Hypot(x, y) / 800
	}
}

// The sound a model returned for the video, in a video or alone, replaces
// the original even where 普通分离 would need stereo.
func TestAMadeTranslationOrStemReplacesTheSound(t *testing.T) {
	tools := Find()
	if !tools.Ready() {
		t.Skip("FFmpeg missing")
	}
	ctx, dir := t.Context(), t.TempDir()
	src, made, mute := filepath.Join(dir, "v.mp4"), filepath.Join(dir, "made.mp4"), filepath.Join(dir, "mute.mp4")
	picture := []string{"-f", "lavfi", "-i", "testsrc2=size=180x320:rate=25:d=2"}
	for path, args := range map[string][]string{
		src:  append(append([]string{}, picture...), "-f", "lavfi", "-i", "sine=frequency=440:duration=2", "-c:a", "aac", src),
		made: append(append([]string{}, picture...), "-f", "lavfi", "-i", "aevalsrc=0.3*sin(2*PI*if(lt(t\\,1)\\,1200\\,700)*t):d=4", "-c:a", "aac", made),
		mute: append(append([]string{}, picture...), mute),
	} {
		if err := tools.run(ctx, args...); err != nil {
			t.Fatal(path, err)
		}
	}
	if !tools.Audible(ctx, src) || tools.Audible(ctx, mute) {
		t.Fatal("silence not told from sound")
	}
	for _, track := range []core.SoundTrack{{Action: "translate"}, {Action: "separate", Stem: "backing"}} {
		out := filepath.Join(dir, track.Action+".mp4")
		in := core.JobInput{Duration: 10, Mix: &core.MixInput{SoundModel: "seed", Sound: &track}}
		if seconds, err := tools.EditSound(ctx, src, []string{made}, out, in); err != nil || math.Abs(seconds-2) > .1 {
			t.Fatal(track.Action, seconds, err)
		}
		if amp := toneMeter(t, ctx, tools, out); amp(1200, .7) < 200 || amp(700, 1.3) < 200 || amp(440, .5) > 60 {
			t.Fatal(track.Action, "not the made sound")
		}
		if _, err := tools.EditSound(ctx, src, []string{mute}, out, in); err == nil {
			t.Fatal("silent result taken")
		}
	}
}
