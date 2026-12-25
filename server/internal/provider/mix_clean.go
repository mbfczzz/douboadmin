package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"slices"
	"strings"
	"time"
)

// Subtitles put on a video here come off again without a repair: the video
// they were put on is still there, and its picture is shown again. Only one
// whose subtitles were burned in elsewhere has them found and taken out of
// the picture (mixrender/find_subtitles.go).

// Unsubtitled is the video another was before subtitles were put on it here
// and nothing else was done to its picture, by the user's jobs finished
// before a time (none given: all of them); "": it was not made so.
func Unsubtitled(ctx context.Context, s store.Store, user, video string, before time.Time) (was string, err error) {
	page, err := s.JobPage(ctx, core.JobQuery{User: user, Kind: "mix", Status: "succeeded", CreatedBefore: before, Page: 1, Size: 100})
	if err != nil {
		return "", err
	}
	for range 3 { // put on a video that had them put on before
		at := slices.IndexFunc(page.Items, func(made core.Job) bool { return core.ResultID(made.ID) == video && made.Input.OnlySubtitled() })
		if at < 0 {
			break
		}
		video, _ = page.Items[at].Input.PostOf()
		was = video
	}
	return was, nil
}

// unsubtitled is that video for a job, "" also when it is gone. An error: it
// could not be asked after just now.
func (p *Mix) unsubtitled(ctx context.Context, j core.Job, video string) (string, error) {
	was, err := Unsubtitled(ctx, p.Store, j.UserID, video, j.CreatedAt)
	if err != nil {
		return "", ErrRetryLater
	}
	if was == "" {
		return "", nil
	}
	if _, err := p.Media.MixAsset(ctx, j.UserID, was, "video"); passing(ctx, err) {
		return "", ErrRetryLater
	} else if err != nil {
		return "", nil
	}
	return was, nil
}

// before fetches that video; "" when it cannot be had now: the subtitles are
// then taken out of the picture, as of any other video.
func (p *Mix) before(ctx context.Context, j core.Job, id, dir string) string {
	if id == "" {
		return ""
	}
	path, err := p.fetch(ctx, j, id, dir, "video")
	if err != nil {
		return ""
	}
	return path
}

// unsubtitledOf is unsubtitled for each of a job's videos that has one, by
// its place; none when the job takes no subtitles off.
func (p *Mix) unsubtitledOf(ctx context.Context, j core.Job) (map[int]string, error) {
	clean := map[int]string{}
	if edit := j.Input.Post(); edit == nil || !edit.Erase {
		return clean, nil
	}
	for i, id := range j.Input.Assets {
		was, err := p.unsubtitled(ctx, j, strings.TrimPrefix(id, "asset:"))
		if err != nil {
			return nil, err
		}
		if was != "" {
			clean[i] = was
		}
	}
	return clean, nil
}
