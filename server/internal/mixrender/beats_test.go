package mixrender

import (
	"math"
	"math/rand/v2"
	"path/filepath"
	"testing"
)

// clicks is a drum-like track: a short burst every period seconds, quiet
// noise between.
func clicks(period, seconds float64) []float32 {
	rng := rand.New(rand.NewPCG(1, 2))
	out := make([]float32, int(seconds*beatRate))
	for i := range out {
		t := float64(i) / beatRate
		out[i] = float32(0.01 * (rng.Float64() - 0.5))
		if math.Mod(t, period) < 0.03 {
			out[i] += float32(0.8 * math.Sin(2*math.Pi*1000*t))
		}
	}
	return out
}

func offGrid(beats []float64, period float64) float64 {
	worst := 0.0
	for _, b := range beats {
		off := math.Abs(b - math.Round(b/period)*period)
		worst = math.Max(worst, off)
	}
	return worst
}

// A steady beat is found at its tempo and on its clicks; a track with no
// beat gives none.
func TestTheBeatOfASteadyTrackIsFound(t *testing.T) {
	for _, bpm := range []float64{90, 120, 150} {
		period := 60 / bpm
		beats := beatsOf(clicks(period, 10), beatRate)
		if len(beats) < int(9*bpm/60) || offGrid(beats, period) > 0.05 {
			t.Fatalf("%v BPM: %d beats, off by %.3f s: %v", bpm, len(beats), offGrid(beats, period), beats)
		}
	}
	// Drums over a loud steady pad (most pop and shop music): still found.
	drums := clicks(0.5, 10)
	for i := range drums {
		drums[i] += float32(0.3 * math.Sin(2*math.Pi*220*float64(i)/beatRate))
	}
	if beats := beatsOf(drums, beatRate); len(beats) < 18 || offGrid(beats, 0.5) > 0.05 {
		t.Fatal("drums over a pad", beats)
	}
	rng := rand.New(rand.NewPCG(3, 4))
	hum := make([]float32, 10*beatRate)
	for i := range hum {
		hum[i] = float32(0.3*math.Sin(2*math.Pi*220*float64(i)/beatRate) + 0.002*(rng.Float64()-0.5))
	}
	if beats := beatsOf(hum, beatRate); len(beats) != 0 {
		t.Fatal("a steady hum has no beat", beats)
	}
}

// Through FFmpeg: a click track it generates is decoded and its beat found.
func TestTheBeatIsReadFromAMusicFile(t *testing.T) {
	tools := Find()
	if !tools.Ready() {
		t.Skip("ffmpeg not installed")
	}
	path := filepath.Join(t.TempDir(), "clicks.m4a")
	if err := tools.run(t.Context(), "-f", "lavfi", "-i", "aevalsrc='if(lt(mod(t,0.5),0.03),0.8*sin(2*PI*1000*t),0.003*random(0))':s=44100:d=8", "-c:a", "aac", path); err != nil {
		t.Fatal(err)
	}
	beats, err := tools.Beats(t.Context(), path, 6)
	if err != nil || len(beats) < 10 || offGrid(beats, 0.5) > 0.06 || beats[len(beats)-1] > 6.01 {
		t.Fatal(err, beats)
	}
}
