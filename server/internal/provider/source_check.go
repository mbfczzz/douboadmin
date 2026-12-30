package provider

import (
	"context"
	"doubo/server/internal/faces"
	"doubo/server/internal/mixrender"
	"log/slog"
	"math"
	"time"
)

// checkLimit is the time for it: without an answer the video goes as it was to.
const checkLimit = 75 * time.Second

// checked are the faces to hide once a model has looked over the video as it is
// to be, for moments that still show one of these people as they were: a face
// that was taken for somebody else's, or one that is not hidden well enough. A
// video model needs to see the old face but once to go back to it.
func (s *SourceVideos) checked(ctx context.Context, src string, v mixrender.SourceVideo, film faces.Film, who []int, people []string) (hide []faces.Track) {
	hidden := func() (list []faces.Track) {
		for i, track := range film.Tracks {
			if who[i] > 0 {
				list = append(list, track)
			}
		}
		return list
	}
	hide = hidden()
	best := known(film.Tracks, who, len(people))
	if !s.Vision.Ready() || len(best) == 0 {
		return hide
	}
	var models []faces.Track
	var names []string
	for _, i := range best {
		models, names = append(models, film.Tracks[i]), append(names, people[who[i]-1])
	}
	ctx, cancel := context.WithTimeout(ctx, checkLimit)
	defer cancel()
	moments := film.Moments(faces.SheetMost)
	sheet, err := s.Tools.Stills(ctx, src, v, hide, models, moments)
	if err != nil {
		slog.Warn("the covered source video was not checked", "error", err)
		return hide
	}
	spots, err := s.Vision.Uncovered(ctx, jpegURL(sheet), names, len(moments))
	if err != nil {
		slog.Warn("the covered source video was not checked", "error", err)
		return hide
	}
	var others []int
	told := map[int]bool{} // each counts once, in however many of the moments it shows
	for _, spot := range spots {
		track := nearest(film.Tracks, moments[spot.Picture], spot.X, spot.Y*float64(v.Height)/float64(v.Width))
		switch {
		case track < 0:
			slog.Warn("somebody shows in the source video whose face was not found", "picture", moments[spot.Picture], "x", spot.X, "y", spot.Y)
		case told[track]:
		case who[track] > 0:
			film.Tracks[track] = film.Tracks[track].Larger()
		default: // it is shown as it is there: later it may have been followed on to somebody else
			film.Tracks[track].Best = moments[spot.Picture] - film.Tracks[track].From
			others = append(others, track)
		}
		told[track] = true
	}
	if len(others) > 0 { // whose they are is asked again, beside the ones that are sure
		if said, err := s.ask(ctx, src, v, film.Tracks, who, others, people, false, false); err == nil {
			for k, i := range others {
				who[i] = said[k]
			}
		}
	}
	slog.Info("the covered source video was checked", "moments", len(moments), "uncovered", len(spots), "hidden", len(hide), "then", len(hidden()))
	return hidden()
}

// nearest is the track whose face is nearest to a place in a picture, by its place
// in the list, -1 if there is none within a face of it.
func nearest(tracks []faces.Track, picture int, x, y float64) int {
	best, least := -1, math.Inf(1)
	for i := range tracks {
		for _, f := range faces.At(tracks[i:i+1], picture) {
			if away := math.Hypot(f.X-x, f.Y-y) / f.Size(); away < 1.5 && away < least {
				best, least = i, away
			}
		}
	}
	return best
}
