package mixrender

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"

	"doubo/server/internal/faces"
)

// FaceSheet is one JPEG of these faces, each cut out of the picture that shows
// it best, with its number.
func (t Tools) FaceSheet(ctx context.Context, path, scratch string, v SourceVideo, tracks []faces.Track) ([]byte, error) {
	cuttings := make([]faces.Cut, len(tracks))
	for i, track := range tracks {
		w, h, face := float64(v.Width), float64(v.Height), track.Faces[track.Best]
		left, top, wide := face.Cutting()
		x0, y0 := max(0, left*w), max(0, top*w)
		x1, y1 := min(w, (left+wide)*w), min(h, (top+wide*faces.CutHeight/faces.CutWidth)*w)
		if x1-x0 < 8 || y1-y0 < 8 {
			return nil, fmt.Errorf("no room round face %d", i+1)
		}
		filter := fmt.Sprintf("scale=%d:%d,crop=%d:%d:%d:%d,scale=%d:%d:force_original_aspect_ratio=decrease,pad=%[7]d:%[8]d:(ow-iw)/2:(oh-ih)/2:gray",
			v.Width, v.Height, int(x1-x0), int(y1-y0), int(x0), int(y0), faces.CutWidth, faces.CutHeight)
		data, err := t.still(ctx, path, scratch, float64(track.From+track.Best)/float64(v.even()), true, "-frames:v", "1", "-vf", filter)
		if err != nil {
			return nil, err
		}
		if cuttings[i].Picture, err = jpeg.Decode(bytes.NewReader(data)); err != nil {
			return nil, err
		}
		scale := min(faces.CutWidth/(x1-x0), faces.CutHeight/(y1-y0))
		at := func(x, y float64) image.Point { // of the picture, in the cutting
			return image.Pt(int((x*w-x0)*scale+(faces.CutWidth-(x1-x0)*scale)/2), int((y*w-y0)*scale+(faces.CutHeight-(y1-y0)*scale)/2))
		}
		half := face.Size * 0.6
		cuttings[i].Face = image.Rectangle{Min: at(face.X-half, face.Y-half), Max: at(face.X+half, face.Y+half)}
	}
	var sheet bytes.Buffer
	err := jpeg.Encode(&sheet, faces.Sheet(cuttings), &jpeg.Options{Quality: 85})
	return sheet.Bytes(), err
}
