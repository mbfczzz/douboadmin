package mixrender

import (
	"context"
	"errors"
	"os"
)

// Still is a video's picture at a time as JPEG: as large as the video
// (full), or at most 720 px wide to look at. No picture there (past the
// last one) is an error.
func (t Tools) Still(ctx context.Context, src, out string, at float64, full bool) ([]byte, error) {
	return t.still(ctx, src, out, at, full, "-frames:v", "1")
}

// LastStill is the last picture from a time on: each overwrites the one
// before it, whatever length the file claims.
func (t Tools) LastStill(ctx context.Context, src, out string, from float64, full bool) ([]byte, error) {
	return t.still(ctx, src, out, from, full, "-update", "1")
}

func (t Tools) still(ctx context.Context, src, out string, at float64, full bool, pick ...string) ([]byte, error) {
	_ = os.Remove(out)
	args := append([]string{"-ss", num(at), "-i", src, "-map", "0:v:0", "-an", "-sn"}, pick...)
	if full {
		args = append(args, "-q:v", "2")
	} else {
		args = append(args, "-vf", "scale='min(720,iw)':'min(1280,ih)':force_original_aspect_ratio=decrease:force_divisible_by=2", "-q:v", "5")
	}
	if err := t.run(ctx, append(args, out)...); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(out)
	if err != nil || len(data) == 0 {
		return nil, errors.New("no picture at this time")
	}
	return data, nil
}
