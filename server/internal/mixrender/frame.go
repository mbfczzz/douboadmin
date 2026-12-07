package mixrender

import (
	"context"
	"fmt"
	"image"
	_ "image/jpeg" // frames are JPEG
	"os"

	"doubo/server/internal/mixplan"
)

// Frame writes one small JPEG of a material (a video at seconds, a picture
// as it is), turned the way it plays, and returns its shape.
func (t Tools) Frame(ctx context.Context, path string, at float64, image bool, out string) (w, h int, err error) {
	args := []string{}
	if !image {
		args = append(args, "-ss", num(at))
	}
	args = append(args, "-i", path, "-frames:v", "1", "-vf", "scale='min(512,iw)':-2", "-q:v", "5", out)
	if err := t.run(ctx, args...); err != nil {
		return 0, 0, err
	}
	return frameSize(out)
}

func frameSize(path string) (int, int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	c, _, err := image.DecodeConfig(f)
	return c.Width, c.Height, err
}

// cropFilter fills the frame (w×h) from a larger one: in the middle, or
// around the piece's subject (kept inside the picture).
func cropFilter(p mixplan.Piece, w, h int) string {
	if p.Focus == nil {
		return fmt.Sprintf("crop=%d:%d", w, h)
	}
	return fmt.Sprintf("crop=%d:%d:'min(max(iw*%s-ow/2,0),iw-ow)':'min(max(ih*%s-oh/2,0),ih-oh)'", w, h, num(p.Focus[0]), num(p.Focus[1]))
}
