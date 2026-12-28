package mixrender

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"doubo/server/internal/mixplan"
)

// Seam is how one segment of an automatic film meets the next: its planned
// length, the transition it comes in with, and how much longer it was made
// to play on under the next one's.
type Seam struct {
	Seconds, Tail float64
	Enter         string
}

func Seams(pieces []mixplan.Piece) []Seam {
	out := make([]Seam, len(pieces))
	for i, p := range pieces {
		out[i] = Seam{Seconds: p.Seconds(), Tail: p.Tail, Enter: p.Enter}
	}
	return out
}

func atFrame(n int) string { return fmt.Sprintf("%.5f", float64(n)/fps) }

// parts makes the picture of an automatic film ready to be read as one
// file: a list of clips that hold exactly the frames the plan gave each cut,
// a transition already laid over the start of the one it leads into. Only
// two segments are open at a time: a graph over all of them would hold
// dozens of large decoders in memory at once.
func (t Tools) parts(ctx context.Context, j Job, segs []string) (string, error) {
	starts := mixplan.Grid(lengthsOf(j.Seams))
	var list strings.Builder
	list.WriteString("ffconcat version 1.0\n")
	for i, s := range j.Seams {
		n, path := starts[i+1]-starts[i], segs[i]
		var args []string
		switch {
		case s.Enter != "":
			before := starts[i] - starts[i-1]
			args = []string{"-i", segs[i-1], "-i", segs[i], "-filter_complex", fmt.Sprintf(
				"[0:v]trim=start_frame=%d,setpts=PTS-STARTPTS,fps=%d,settb=AVTB[a];[1:v]trim=end_frame=%d,setpts=PTS-STARTPTS,fps=%d,settb=AVTB[b];[a][b]xfade=transition=%s:duration=%s:offset=0,%s[v]",
				before, fps, n, fps, s.Enter, atFrame(mixplan.Frames(j.Seams[i-1].Tail)), plainColour)}
		case s.Tail > 0:
			args = []string{"-i", segs[i], "-filter_complex", fmt.Sprintf("[0:v]trim=end_frame=%d,setpts=PTS-STARTPTS[v]", n)}
		}
		if args != nil {
			path = filepath.Join(j.Dir, fmt.Sprintf("part%03d.mp4", i))
			if err := t.run(ctx, append(args, "-map", "[v]", "-frames:v", strconv.Itoa(n),
				"-c:v", "libx264", "-preset", "veryfast", "-crf", "18", "-threads", threads, path)...); err != nil {
				return "", err
			}
		}
		fmt.Fprintf(&list, "file '%s'\nduration %s\n", strings.ReplaceAll(path, "'", `'\''`), atFrame(n))
	}
	out := filepath.Join(j.Dir, "parts.txt")
	return out, os.WriteFile(out, []byte(list.String()), 0o600)
}

func lengthsOf(seams []Seam) []float64 {
	out := make([]float64, len(seams))
	for i, s := range seams {
		out[i] = s.Seconds
	}
	return out
}

// overlap is how much each segment lies over the next: nothing once they are
// one picture (parts).
func (j Job) overlap() float64 {
	if j.picture != "" {
		return 0
	}
	return mixplan.Styles[j.Style].Fade
}

// plainColour gives every clip the same colour marks: read as one file, a
// change of them midway would restart the filters.
const plainColour = "format=yuv420p,setparams=range=limited:color_primaries=unknown:color_trc=unknown:colorspace=unknown"

// seamSound joins the segments' sound (inputs from first on) on the same
// frames. A segment's own is a little longer or shorter than asked (AAC
// blocks); left alone, that adds up until sound and picture part.
func seamSound(seams []Seam, first int) []string {
	starts := mixplan.Grid(lengthsOf(seams))
	var graph []string
	a := ""
	for i, s := range seams {
		length := float64(starts[i+1]-starts[i]+mixplan.Frames(s.Tail)) / fps
		// A short ramp at each cut: joined mid-wave, the sound would click.
		ramp := math.Min(0.03, length/4)
		one := fmt.Sprintf("[sa%d]", i)
		graph = append(graph, fmt.Sprintf("[%d:a]apad,atrim=end=%.5f,asetpts=PTS-STARTPTS,afade=t=in:d=%s,afade=t=out:st=%s:d=%s%s",
			first+i, length, num(ramp), num(length-ramp), num(ramp), one))
		if i == 0 {
			a = one
			continue
		}
		joined := fmt.Sprintf("[ja%d]", i)
		if s.Enter != "" {
			graph = append(graph, fmt.Sprintf("%s%sacrossfade=d=%s%s", a, one, atFrame(mixplan.Frames(seams[i-1].Tail)), joined))
		} else {
			graph = append(graph, fmt.Sprintf("%s%sconcat=n=2:v=0:a=1%s", a, one, joined))
		}
		a = joined
	}
	return append(graph, a+"anull[ac]")
}

// punchFilter lands a cut with a quick zoom back to the full frame.
func punchFilter(j Job) string {
	return fmt.Sprintf(",zoompan=z='1+0.14*pow(max(0,1-on/9),2)':x='(iw-iw/zoom)/2':y='(ih-ih/zoom)/2':d=1:s=%dx%d:fps=%d", j.Width, j.Height, fps)
}

// grade is a look's colour. Clothes and goods keep their true colours.
func grade(look string) []string {
	switch look {
	case "beat":
		return []string{"eq=contrast=1.05:saturation=1.12"}
	case "food":
		return []string{"eq=contrast=1.03:saturation=1.14", "colorbalance=rm=0.03:bm=-0.03"}
	case "mood":
		return []string{"eq=contrast=1.05:saturation=0.88", "colorbalance=rs=-0.02:bs=0.03:rh=0.04:bh=-0.04"}
	}
	return nil
}

// musicLed: the music carries these looks when nobody speaks over them; the
// clips' own chopped-up sound stays behind it.
func (j Job) musicLed() bool {
	return (j.Look == "beat" || j.Look == "mood") && j.Music != "" && j.Narration == ""
}

// spare is how much of a piece's tail its own shot still has.
func spare(p mixplan.Piece) float64 {
	if p.Rest > 0 {
		return math.Min(p.Tail, p.Rest)
	}
	if len(p.Clip.Shots) != 1 {
		return 0
	}
	return math.Max(0, math.Min(p.Tail, p.Clip.Shots[0].End-p.Out))
}
