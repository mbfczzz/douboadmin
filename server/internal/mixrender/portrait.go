package mixrender

import (
	"cmp"
	"context"
	"doubo/server/internal/faces"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
)

// ErrNoPortrait: the photo gives none, or needs none.
var ErrNoPortrait = errors.New("no portrait of this photo")

const (
	portraitSide  = 1.6  // of a square with all of a head, in the height of its face
	portraitAbove = 0.13 // how much more of it lies above the face than below, for the hair
	portraitFill  = 0.6  // of the photo: a head this large needs no picture of its own
	portraitLeast = 110  // points: a face lower than this has nothing to tell
	portraitSmall = 640  // points: the side of what is made of a small one
	portraitOther = 0.6  // of the largest face: another this large may be the one that is meant
)

// Portrait cuts the head out of a photo of one person, for a model to know the
// face by. Of a selfie with half a car in it, or a screenshot, it takes the face
// for the little that it is; the makers of Seedance ask for a picture of the head
// alone beside the whole one, against a face that changes on the way.
func (t Tools) Portrait(ctx context.Context, path, out string) error {
	upright := out + ".upright.jpg" // a phone's photo may lie on its side, with a word of how to turn it
	defer func() { _ = os.Remove(upright) }()
	if err := t.run(ctx, "-i", path, "-map", "0:v:0", "-frames:v", "1", "-q:v", "2", "-f", "image2", upright); err != nil {
		return err
	}
	path = upright
	frame, err := t.subtitleInfo(ctx, path)
	if err != nil {
		return err
	}
	width, height := fitShort(frame.Width, frame.Height, lookSide)
	var found []faces.Face
	look := exec.CommandContext(ctx, t.FFmpeg, "-nostdin", "-v", "error", "-threads", threads, "-i", path, "-map", "0:v:0", "-vf", fmt.Sprintf("scale=%d:%d,format=gbrp", width, height), "-frames:v", "1", "-f", "rawvideo", "-")
	if _, err = eachPicture(look, 3*width*height, func(picture []byte) error {
		found = faces.Find(picture, width, height)
		return nil
	}); err != nil {
		return err
	}
	slices.SortFunc(found, func(a, b faces.Face) int { return cmp.Compare(b.Size(), a.Size()) })
	if len(found) == 0 || found[0].Score < 0.75 || len(found) > 1 && found[1].Size() > portraitOther*found[0].Size() {
		return ErrNoPortrait
	}
	w, h := float64(frame.Width), float64(frame.Height)
	high := found[0].High * w
	half, x, y := portraitSide*high/2, found[0].X*w, found[0].Y*w-portraitAbove*high
	x0, y0, x1, y1 := int(max(0, x-half)), int(max(0, y-half)), int(min(w, x+half)), int(min(h, y+half))
	if high < portraitLeast || float64((x1-x0)*(y1-y0)) > portraitFill*w*h {
		return ErrNoPortrait
	}
	large := max(portraitSmall, x1-x0, y1-y0)
	return t.run(ctx, "-i", path, "-map", "0:v:0", "-vf", fmt.Sprintf("crop=%d:%d:%d:%d,scale=%[5]d:%[5]d:force_original_aspect_ratio=decrease:flags=lanczos", x1-x0, y1-y0, x0, y0, large), "-frames:v", "1", "-q:v", "2", "-f", "image2", out)
}
