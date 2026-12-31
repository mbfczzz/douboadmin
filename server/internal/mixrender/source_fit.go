package mixrender

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"os/exec"
	"regexp"
	"strconv"

	"doubo/server/internal/core"
)

// A source video too narrow or too wide for every model gets a frame that they
// take. The black bars that an app saved with it go first, which is better for
// the model too: it would make them again. What is still out of shape is set on
// black.

// cropFound is where FFmpeg says that a picture is not black.
var cropFound = regexp.MustCompile(`crop=(-?\d+):(-?\d+):(\d+):(\d+)`)

const (
	fitNarrow = 0.42 // a little within what is taken (core.FrameTaken), sizes are rounded
	fitWide   = 2.38
)

// area is a part of a picture.
type area struct{ w, h, x, y int }

// fit sets how this video is to be shown, if it is out of shape.
func (t Tools) fit(ctx context.Context, path string, v *SourceVideo) {
	if core.FrameTaken(v.Width, v.Height) || !core.FrameFits(v.Width, v.Height) {
		return
	}
	v.Look, v.Width, v.Height = fitted(v.Width, v.Height, t.lit(ctx, path))
}

// lit is the part of a video that is not black at some time, all zero where
// nobody can say.
func (t Tools) lit(ctx context.Context, path string) (found area) {
	var said bytes.Buffer
	cmd := exec.CommandContext(ctx, t.FFmpeg, "-nostdin", "-hide_banner", "-loglevel", "info", "-nostats", "-threads", threads, "-i", path, "-map", "0:v:0", "-an", "-sn",
		"-vf", "fps=4,cropdetect=limit=24:round=2:reset=0", "-f", "null", "-")
	cmd.Stderr = &said
	if cmd.Run() != nil {
		return found
	}
	if all := cropFound.FindAllStringSubmatch(said.String(), -1); len(all) > 0 { // the last one is of all pictures
		last := all[len(all)-1]
		for i, to := range []*int{&found.w, &found.h, &found.x, &found.y} {
			*to, _ = strconv.Atoi(last[i+1])
		}
	}
	return found
}

// fitted is the filter that gives a picture of this size a frame that models
// take, "" for none, and the size it has then.
func fitted(width, height int, lit area) (look string, w, h int) {
	w, h = width, height
	narrow := w < h
	whole := lit.x >= 0 && lit.y >= 0 && lit.w > 0 && lit.h > 0 && lit.x+lit.w <= w && lit.y+lit.h <= h
	// Bars lie where the picture is too long, and take no more than three
	// quarters of it: a dark film has other black parts.
	if barred := narrow && 10*lit.w >= 9*w && 4*lit.h >= h && lit.h < h || !narrow && 10*lit.h >= 9*h && 4*lit.w >= w && lit.w < w; whole && barred {
		if narrow {
			lit.x, lit.w = 0, w // a dark edge beside the film is of the film
		} else {
			lit.y, lit.h = 0, h
		}
		lit.w, lit.h = lit.w/2*2, lit.h/2*2
		look, w, h = fmt.Sprintf("crop=%d:%d:%d:%d", lit.w, lit.h, lit.x/2*2, lit.y/2*2), lit.w, lit.h
	}
	if core.FrameTaken(w, h) {
		return look, w, h
	}
	wide, high := w, h
	if w < h {
		wide = int(math.Ceil(float64(h)*fitNarrow/2)) * 2
	} else {
		high = int(math.Ceil(float64(w)/fitWide/2)) * 2
	}
	if look != "" {
		look += ","
	}
	return look + fmt.Sprintf("pad=%d:%d:%d:%d:black", wide, high, (wide-w)/4*2, (high-h)/4*2), wide, high
}

// Fitted: the video is not shown as it came.
func (v SourceVideo) Fitted() bool { return v.Look != "" }

// shown is the filters that show it, with a comma behind them.
func (v SourceVideo) shown() string {
	if v.Look == "" {
		return ""
	}
	return v.Look + ","
}
