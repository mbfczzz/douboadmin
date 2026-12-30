package mixrender

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"math"

	"doubo/server/internal/faces"
)

// view is a part of one picture of a source video, in shares of its width, and
// the face in it that is meant. Its high may reach beyond the picture.
type view struct {
	at                    int
	left, top, wide, high float64
	face                  *faces.Face // nil: the whole picture is
}

// closeUp is the view of a face by which its owner is known.
func closeUp(track faces.Track) view {
	face := track.Faces[track.Best]
	left, top, wide := face.Cutting()
	return view{track.From + track.Best, left, top, wide, wide * faces.CutHeight / faces.CutWidth, &face}
}

// FaceSheet is one JPEG of these faces, each cut out of the picture that shows
// it best, with its number.
func (t Tools) FaceSheet(ctx context.Context, path string, v SourceVideo, tracks []faces.Track) ([]byte, error) {
	views := make([]view, len(tracks))
	for i, track := range tracks {
		views[i] = closeUp(track)
	}
	return t.sheet(ctx, path, v, nil, views, faces.CutWidth, faces.CutHeight)
}

// Stills is one JPEG of whole pictures of a source video as its model is to get
// them, with the faces of hide hidden. Before them come the faces of who, as they
// are, to know them by. All are numbered.
func (t Tools) Stills(ctx context.Context, path string, v SourceVideo, hide, who []faces.Track, at []int) ([]byte, error) {
	var views []view
	for _, track := range who {
		views = append(views, closeUp(track))
	}
	high := float64(v.Height) / float64(v.Width)
	for _, picture := range at {
		views = append(views, view{at: picture, wide: 1, high: high})
	}
	width, height := fitShort(v.Width, v.Height, 270)
	return t.sheet(ctx, path, v, hide, views, width, height)
}

// sheet puts views together in one picture: the faces of hide are hidden where a
// whole picture is shown.
func (t Tools) sheet(ctx context.Context, path string, v SourceVideo, hide []faces.Track, views []view, width, height int) ([]byte, error) {
	cuts, left, at, seen := make([]faces.Cut, len(views)), len(views), 0, errors.New("all are seen")
	_, err := eachPicture(t.sourcePictures(ctx, path, v, v.Width, v.Height, "yuv420p"), v.Width*v.Height*3/2, func(picture []byte) error {
		light, part := v.Width*v.Height, v.Width/2*(v.Height/2)
		shown := &image.YCbCr{Y: picture[:light], Cb: picture[light : light+part], Cr: picture[light+part:], YStride: v.Width, CStride: v.Width / 2,
			SubsampleRatio: image.YCbCrSubsampleRatio420, Rect: image.Rect(0, 0, v.Width, v.Height)}
		for _, whole := range []bool{false, true} { // faces first: they are shown as they are
			for i, one := range views {
				if one.at != at || (one.face == nil) != whole {
					continue
				}
				if whole {
					faces.Cover(picture, v.Width, v.Height, faces.At(hide, at))
				}
				cuts[i] = one.cut(shown, width, height)
				left--
			}
		}
		if at++; left == 0 {
			return seen
		}
		return ctx.Err()
	})
	switch {
	case err != nil && !errors.Is(err, seen):
		return nil, err
	case left > 0:
		return nil, errors.New("the video ends before all of its faces were seen")
	}
	var sheet bytes.Buffer
	err = jpeg.Encode(&sheet, faces.Sheet(cuts, width, height), &jpeg.Options{Quality: 85})
	return sheet.Bytes(), err
}

// cut is what a view shows of a picture, as large as fits.
func (one view) cut(picture image.Image, width, height int) faces.Cut {
	all := picture.Bounds()
	scale := float64(all.Dx())
	x0, y0 := max(0, one.left*scale), max(0, one.top*scale)
	x1, y1 := min(scale, (one.left+one.wide)*scale), min(float64(all.Dy()), (one.top+one.high)*scale)
	by := min(float64(width)/max(1, x1-x0), float64(height)/max(1, y1-y0))
	to := image.NewRGBA(image.Rect(0, 0, max(1, int((x1-x0)*by)), max(1, int((y1-y0)*by))))
	parts := max(1, int(math.Ceil(1/by))) // of a point: the picture's may be smaller
	for y := range to.Rect.Dy() {
		for x := range to.Rect.Dx() {
			var sum [3]int
			for k := range parts * parts {
				u, w := float64(x)+(float64(k%parts)+0.5)/float64(parts), float64(y)+(float64(k/parts)+0.5)/float64(parts)
				r, g, b, _ := picture.At(min(int(x0+u/by), all.Max.X-1), min(int(y0+w/by), all.Max.Y-1)).RGBA()
				sum[0], sum[1], sum[2] = sum[0]+int(r>>8), sum[1]+int(g>>8), sum[2]+int(b>>8)
			}
			to.SetRGBA(x, y, color.RGBA{uint8(sum[0] / (parts * parts)), uint8(sum[1] / (parts * parts)), uint8(sum[2] / (parts * parts)), 255})
		}
	}
	made := faces.Cut{Picture: to}
	if f := one.face; f != nil {
		at := func(x, y float64) image.Point { return image.Pt(int((x*scale-x0)*by), int((y*scale-y0)*by)) }
		made.Face = image.Rectangle{Min: at(f.X-0.6*f.Wide, f.Y-0.55*f.High), Max: at(f.X+0.6*f.Wide, f.Y+0.55*f.High)}
	}
	return made
}
