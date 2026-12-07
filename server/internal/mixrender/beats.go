package mixrender

import (
	"bytes"
	"context"
	"encoding/binary"
	"math"
	"os/exec"
	"slices"
)

const (
	beatRate = 22050 // music is read mono at this rate
	beatHop  = 512   // one onset value per hop (~23 ms)
	beatWin  = 1024
	minBPM   = 70
	maxBPM   = 180
	minRise  = 0.15 // the usual beat's rise in log energy (~16% louder) at least
)

// Beats are the music's beat times in seconds (within its first seconds),
// none when it has no clear beat (ambient, a solo piano): a cut is then
// left where it was planned. The music is decoded by FFmpeg and analysed
// here: onsets, tempo, then the beat grid that best fits them.
func (t Tools) Beats(ctx context.Context, path string, seconds float64) ([]float64, error) {
	var out, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, t.FFmpeg, "-nostdin", "-hide_banner", "-loglevel", "error", "-t", num(seconds), "-i", path,
		"-ac", "1", "-ar", "22050", "-f", "f32le", "-")
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		return nil, &InputError{Cause: tail(stderr.String(), 400)}
	}
	samples := make([]float32, out.Len()/4)
	if err := binary.Read(&out, binary.LittleEndian, samples); err != nil {
		return nil, err
	}
	return beatsOf(samples, beatRate), nil
}

// beatsOf finds the beats in mono samples: the rise in loudness per hop
// (where drums and accents land), the tempo whose period repeats that best
// (70–180 BPM, leaning to ~120), then the phase of that grid that lands on
// the most onsets, each beat moved to its nearest onset peak.
func beatsOf(samples []float32, rate int) []float64 {
	onsets := onsetStrength(samples)
	if len(onsets) < 8 {
		return nil
	}
	hopSec := float64(beatHop) / float64(rate)
	period, strength := tempo(onsets, hopSec)
	if period == 0 || strength < 0.15 {
		return nil // no clear beat
	}
	// The grid's phase: the start whose beats land on the most onset.
	best, phase := -1.0, 0.0
	for p := 0.0; p < period; p++ {
		sum := 0.0
		for at := p; int(math.Round(at)) < len(onsets); at += period {
			sum += onsets[int(math.Round(at))]
		}
		if sum > best {
			best, phase = sum, p
		}
	}
	// Then each beat followed from the last: the strongest onset near
	// where it is due, so a beat a little early or late is still met.
	peaks, reach := []int{}, max(1, int(period/4))
	for at := phase; int(math.Round(at)) < len(onsets); {
		due := int(math.Round(at))
		peak := due
		for k := max(0, due-reach); k <= min(len(onsets)-1, due+reach); k++ {
			if onsets[k] > onsets[peak] {
				peak = k
			}
		}
		peaks = append(peaks, peak)
		at = float64(peak) + period
	}
	// A beat much weaker than the usual one is noise, not a beat (the very
	// first, before any rise can be heard, is often one).
	strengths := make([]float64, len(peaks))
	for i, k := range peaks {
		strengths[i] = onsets[k]
	}
	slices.Sort(strengths)
	usual := strengths[len(strengths)/2]
	if usual < minRise { // a steady sound's tiny regular wobble is no beat
		return nil
	}
	floor := usual / 4
	// An onset is heard as soon as the hit enters its window: the hit is at
	// the window's end, not its start.
	lead := float64(beatWin) / float64(rate)
	out := []float64{}
	for _, k := range peaks {
		if onsets[k] >= floor {
			out = append(out, math.Round((float64(k)*hopSec+lead)*1000)/1000)
		}
	}
	return out
}

// onsetStrength is the half-wave rectified rise of log energy per hop.
func onsetStrength(samples []float32) []float64 {
	n := (len(samples) - beatWin) / beatHop
	if n <= 1 {
		return nil
	}
	energy := make([]float64, n)
	for i := range energy {
		sum := 0.0
		for _, s := range samples[i*beatHop : i*beatHop+beatWin] {
			sum += float64(s) * float64(s)
		}
		energy[i] = math.Log(sum + 1e-6)
	}
	out := make([]float64, n)
	for i := 1; i < n; i++ {
		out[i] = math.Max(0, energy[i]-energy[i-1])
	}
	return out
}

// tempo is the beat period in hops whose autocorrelation is strongest
// (weighted toward ~120 BPM so a half or double tempo does not win on a
// small margin), and how strong it is (0–1).
func tempo(onsets []float64, hopSec float64) (float64, float64) {
	mean := 0.0
	for _, v := range onsets {
		mean += v
	}
	mean /= float64(len(onsets))
	centred, zero := make([]float64, len(onsets)), 0.0
	for i, v := range onsets {
		centred[i] = v - mean
		zero += centred[i] * centred[i]
	}
	if zero == 0 {
		return 0, 0
	}
	lo, hi := int(60/(maxBPM*hopSec)), int(math.Ceil(60/(minBPM*hopSec)))
	corr := func(lag int) float64 {
		sum := 0.0
		for i := lag; i < len(centred); i++ {
			sum += centred[i] * centred[i-lag]
		}
		return sum / zero
	}
	best, period, raw := 0.0, 0, 0.0
	for lag := max(1, lo); lag <= hi && lag < len(centred)-1; lag++ {
		r := corr(lag)
		bpm := 60 / (float64(lag) * hopSec)
		weighted := r * math.Exp(-0.5*math.Pow(math.Log2(bpm/120)/1.2, 2))
		if weighted > best {
			best, period, raw = weighted, lag, r
		}
	}
	if period == 0 {
		return 0, 0
	}
	// A beat is rarely a whole number of hops: the peak between lags.
	a, b, c := corr(period-1), raw, corr(period+1)
	shift := 0.0
	if d := a - 2*b + c; d < 0 {
		shift = math.Max(-0.5, math.Min(0.5, 0.5*(a-c)/d))
	}
	return float64(period) + shift, raw
}
