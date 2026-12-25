package mixrender

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
)

// 去停顿: the pauses in a video's sound, and a clip of it without them.

const (
	pauseLeast = 0.45 // seconds of quiet that are a pause
	pauseKept  = 0.12 // …of which this much stays on each side: no word is clipped
	scrapLeast = 0.15 // seconds of sound between two pauses that are a word, not a click or a breath
	pieceLeast = 0.25 // seconds a piece is long at least
	// PiecesMost is how many pieces a film is cut into at most: the shortest
	// pauses stay where there would be more.
	PiecesMost = 60
)

var (
	meanVolume = regexp.MustCompile(`mean_volume:\s*(-?[0-9.]+) dB`)
	quietEdge  = regexp.MustCompile(`silence_(start|end):\s*(-?[0-9.]+)`)
)

// Quiet finds the pauses in a file's sound: each from one second to another,
// in order. A pause is quiet next to how loud the sound is on the whole, so
// one with music or street noise under all of it has none.
func (t Tools) Quiet(ctx context.Context, path string) ([][2]float64, error) {
	if !t.CanQuiet || !t.HasAudio(ctx, path) {
		return nil, nil
	}
	heard, err := t.listen(ctx, path, "volumedetect")
	if err != nil {
		return nil, err
	}
	m := meanVolume.FindStringSubmatch(heard)
	if m == nil {
		return nil, nil
	}
	mean, _ := strconv.ParseFloat(m[1], 64)
	level := min(max(mean-14, -58), -26)
	heard, err = t.listen(ctx, path, fmt.Sprintf("silencedetect=noise=%.1fdB:d=%s", level, num(pauseLeast)))
	if err != nil {
		return nil, err
	}
	pauses, open := [][2]float64{}, -1.0
	for _, edge := range quietEdge.FindAllStringSubmatch(heard, -1) {
		at, _ := strconv.ParseFloat(edge[2], 64)
		if edge[1] == "start" {
			open = max(at, 0)
		} else if open >= 0 && at > open {
			pauses, open = append(pauses, [2]float64{open, at}), -1
		}
	}
	if open >= 0 { // quiet to its end
		if seconds, err := t.Duration(ctx, path); err == nil && seconds > open {
			pauses = append(pauses, [2]float64{open, seconds})
		}
	}
	return pauses, nil
}

// listen runs a sound through a filter that only reports, and returns what
// it reported.
func (t Tools) listen(ctx context.Context, path, filter string) (string, error) {
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, t.FFmpeg, "-nostdin", "-hide_banner", "-loglevel", "info", "-threads", threads, "-i", path, "-vn", "-sn", "-af", filter, "-f", "null", "-")
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", fmt.Errorf("渲染超时：%w", ctx.Err())
		}
		return "", &InputError{Cause: tail(stderr.String(), 400)}
	}
	return stderr.String(), nil
}

// Tight is a clip (from one second of its video to another) without the
// pauses in it: the pieces that stay, in order, most of them at most. A
// little of each pause stays at the words on either side; what is left
// between two pauses too short to be a word goes with them. One piece that
// is the clip itself: there is nothing to cut.
func Tight(from, to float64, pauses [][2]float64, most int) [][2]float64 {
	whole := [][2]float64{{from, to}}
	quiet := [][2]float64{}
	for _, p := range pauses { // within the clip; a scrap of sound between two of them goes with them
		a, b := max(p[0], from), min(p[1], to)
		if last := len(quiet) - 1; b <= a {
		} else if last >= 0 && a-quiet[last][1] < scrapLeast {
			quiet[last][1] = b
		} else if last < 0 && a-from < scrapLeast {
			quiet = append(quiet, [2]float64{from, b})
		} else {
			quiet = append(quiet, [2]float64{a, b})
		}
	}
	if last := len(quiet) - 1; last >= 0 && to-quiet[last][1] < scrapLeast {
		quiet[last][1] = to
	}
	cuts := [][2]float64{}
	for _, p := range quiet {
		a, b := p[0]+pauseKept, p[1]-pauseKept
		if p[0] <= from+0.05 { // quiet as it begins: all of that goes, but the breath before the first word
			a = from
		}
		if p[1] >= to-0.05 {
			b = to
		}
		if a, b = max(a, from), min(b, to); b-a >= pauseLeast-2*pauseKept {
			cuts = append(cuts, [2]float64{a, b})
		}
	}
	for len(cuts) > 0 { // what is left between two cuts, or before the first or after the last, and is too short to be heard as anything
		short := -1
		for i := 0; i <= len(cuts) && short < 0; i++ {
			a, b := from, to
			if i > 0 {
				a = cuts[i-1][1]
			}
			if i < len(cuts) {
				b = cuts[i][0]
			}
			if long := b - a; long > 0.001 && long < pieceLeast {
				short = i
			}
		}
		switch {
		case short < 0:
		case short == 0:
			cuts[0][0] = from
			continue
		case short == len(cuts):
			cuts[short-1][1] = to
			continue
		default:
			cuts[short-1][1] = cuts[short][1]
			cuts = slices.Delete(cuts, short, short+1)
			continue
		}
		break
	}
	for len(cuts)+1 > max(most, 1) && len(cuts) > 0 { // too many pieces: the shortest pause stays
		least := 0
		for i, c := range cuts {
			if c[1]-c[0] < cuts[least][1]-cuts[least][0] {
				least = i
			}
		}
		cuts = slices.Delete(cuts, least, least+1)
	}
	pieces, at := [][2]float64{}, from
	for _, c := range cuts {
		if c[0]-at > 0.001 {
			pieces = append(pieces, [2]float64{at, c[0]})
		}
		at = c[1]
	}
	if to-at > 0.001 {
		pieces = append(pieces, [2]float64{at, to})
	}
	if len(pieces) == 0 { // quiet from end to end: left as it is
		return whole
	}
	return pieces
}
