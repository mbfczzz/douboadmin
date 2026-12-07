package provider

import (
	"context"
	"doubo/server/internal/mixplan"
	"doubo/server/internal/mixrender"
	"encoding/base64"
	"math"
	"os"
	"path/filepath"
	"time"
)

// A material whose shape is this far from the cut's is cropped (and its
// subject looked for); closer, it barely is.
const cropShape = 0.12

var middle = [2]float64{0.5, 0.5}

// focusTime is all the time one render spends placing subjects (frames and
// 视频理解's answers; FFmpeg keeps its whole renderLimit besides); a failed
// answer ends the asking.
const focusTime = 60 * time.Second

// focuser decides the materials' subjects for one render: what is known
// (kept with the job), and the time spent asking.
type focuser struct {
	known   map[string][2]float64
	spent   time.Duration
	stopped bool
}

func newFocuser(known map[string][2]float64) *focuser {
	return &focuser{known: known}
}

// focus is where a material's subject is when the cut's shape crops it (主
// 体裁切): the middle frame of its first piece shown to 视频理解, which
// says where the main person's face or product is. Decided once per
// material (so its pieces are framed alike; known, kept with the job); nil
// (the middle) when no crop is needed, 视频理解 is not set up or cannot
// answer (in this render's time for it).
func (p *Mix) focus(ctx context.Context, job mixrender.Job, path string, piece mixplan.Piece, key string, f *focuser) *[2]float64 {
	known := f.known
	if v, ok := known[key]; ok {
		if v == middle {
			return nil
		}
		return &v
	}
	left := focusTime - f.spent
	if !p.Vision.Ready() || f.stopped || left <= 0 {
		return nil
	}
	started := time.Now()
	defer func() { f.spent += time.Since(started) }()
	frame := filepath.Join(job.Dir, "frame.jpg")
	defer os.Remove(frame)
	w, h, err := p.Renderer.Frame(ctx, path, (piece.In+piece.Out)/2, piece.Clip.Image, frame)
	if err != nil || w <= 0 || h <= 0 || job.Height <= 0 {
		return nil
	}
	shape, want := float64(w)/float64(h), float64(job.Width)/float64(job.Height)
	if math.Abs(shape-want)/want < cropShape {
		known[key] = middle
		return nil
	}
	data, err := os.ReadFile(frame)
	if err != nil {
		return nil
	}
	ask, cancel := context.WithTimeout(ctx, min(20*time.Second, left))
	defer cancel()
	x, y, err := p.Vision.Focus(ask, "data:image/jpeg;base64,"+base64.StdEncoding.EncodeToString(data))
	if err != nil {
		f.stopped = true // slow or down: the rest in the middle (asked again next render)
		return nil
	}
	v := [2]float64{x, y}
	if known[key] = v; v == middle {
		return nil
	}
	return &v
}
