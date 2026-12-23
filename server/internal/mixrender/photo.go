package mixrender

import (
	"doubo/server/internal/mixplan"
	"fmt"
)

// Feed one cropped image to zoompan, generating exactly the selected number
// of frames. Oversample to reduce integer crop jitter during slow moves.
func photoFilter(p mixplan.Piece, j Job) string {
	frames := max(1, p.Frames)
	if p.Frames == 0 {
		frames = max(1, mixplan.Frames(p.Seconds()))
	}
	progress := fmt.Sprintf("on/%d", max(1, frames-1))
	if j.PullBack {
		progress = "1-" + progress
	}
	zoom := "1+0.045*(1-cos(PI*(" + progress + ")))"
	w, h := j.Width*2, j.Height*2
	return fmt.Sprintf("[0:v]scale=%d:%d:force_original_aspect_ratio=increase,%s,setsar=1,"+
		"zoompan=z='%s':x='(iw-iw/zoom)/2':y='(ih-ih/zoom)/2':d=%d:s=%dx%d:fps=%d,format=yuv420p[v]",
		w, h, cropFilter(p, w, h), zoom, frames, j.Width, j.Height, fps)
}
