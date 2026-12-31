package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/mixrender"
	"fmt"
	"time"
)

// A model that takes the original by reference copies the captions burned into
// it, whatever the prompt says: "一定不要有任何字幕" was paid for with all of them in
// the film, one of them misspelt. Where the user wants none it is shown the
// original without them. An edit takes them out itself, and keeps all else.

func unworded(in core.JobInput, videos int, who swap) bool {
	return in.Kind == "video" && (videos == 1 || who.video > 0) && (!isEdit(in) || in.RecastMode != "") && core.NoSourceCaptions(in.Prompt)
}

// replaces: the job puts somebody in the place of somebody in its video.
func replaces(in core.JobInput) bool {
	_, video := core.SwappedOut(in.Prompt)
	return video > 0 || in.RecastMode == core.RecastSwap
}

// wordsLimit is the time for finding the captions of an original and trying how they are
// taken out: it is more important that the face of whoever is replaced is covered in time.
const wordsLimit = 50 * time.Second

// unworded has a source video shown without its captions, if it has any. Where somebody is
// replaced in it a model looks at the lines found: a shop's sign and a label stay. For any
// other job what the pictures show has to do.
func (s *SourceVideos) unworded(ctx context.Context, job, src string, v *mixrender.SourceVideo, who swap) bool {
	ctx, cancel := context.WithTimeout(ctx, wordsLimit)
	defer cancel()
	seen := *v
	var ask mixrender.Captions
	if who.asks && s.Vision.Ready() {
		ask = func(ctx context.Context, pictures []int, top, foot int) (bool, error) {
			lines := fmt.Sprint(job, who.video, top) // a job whose people could not be hidden comes again
			if are, asked := s.known.Load(lines); asked {
				return are.(bool), nil
			}
			sheet, err := s.Tools.Stills(ctx, src, seen, nil, nil, pictures)
			if err != nil {
				return false, err
			}
			ctx, cancel := context.WithTimeout(ctx, wordsLimit/2)
			defer cancel()
			are, err := s.Vision.Captioned(ctx, jpegURL(sheet), len(pictures), top, foot)
			if err == nil {
				s.known.Store(lines, are)
			}
			return are, err
		}
	}
	return s.Tools.Unworded(ctx, src, v, ask)
}
