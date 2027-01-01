package provider

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"slices"

	"doubo/server/internal/core"
	"doubo/server/internal/director"
	"doubo/server/internal/store"
)

// faces: somebody of an original is to be replaced by who is seen in another
// video of the project ("换成我，我就第一个视频里那个"). That needs a picture of
// them: it is cut from there at the second that the model names, as "截一张第3秒"
// does, and takes the video's place in the plan. notes tell the user of it.
func (d *desk) faces(p *director.Plan) (notes []string, problems []director.Problem) {
	if p.Original == nil || p.Original.Use != "change" {
		return nil, nil
	}
	o := *p.Original
	o.Swaps = slices.Clone(o.Swaps)
	for i := range o.Swaps {
		s := &o.Swaps[i]
		from := d.facts.Files[s.To]
		if from.Kind != "video" || s.To == o.Video {
			continue
		}
		picture, at := "", 0.0
		if d.cut != nil {
			picture, at = d.cut(s.To, s.At, from.Seconds)
		}
		if picture == "" {
			problems = append(problems, director.Problem{Hard: true, Text: "从" + s.To + "里截不出「" + s.Who + "」要换成的那个人。不要出方案，请用户发一张他的清晰正脸照。",
				User: "从" + s.To + "里没截到人物画面，发一张清晰的正脸照给我，就能换。"})
			continue
		}
		notes = append(notes, fmt.Sprintf("人物图用的是从%s第 %.3g 秒截下来的画面，已经放进项目（%s）。脸不够清楚的话，发一张正脸照给我再换，会更像。", s.To, at, picture))
		d.facts.Brought = append(d.facts.Brought, s.To) // that video is used by this
		s.To, s.At = picture, 0
		d.facts.Files[picture] = director.File{Kind: "image", Shows: "人物照"}
	}
	p.Original = &o
	return notes, problems
}

// cutsFrom cuts a picture from a video of the project, once a turn from each,
// and keeps it among the project's materials. Without a second it is one from
// the middle.
func cutsFrom(ctx context.Context, s store.Store, j core.Job, session *sessionRow, files projectFiles) func(video string, at, seconds float64) (string, float64) {
	if FrameOf == nil || j.Input.AgentTurn.Post == nil { // the app does not see what joins its materials
		return nil
	}
	type picture struct {
		name string
		at   float64
	}
	done := map[string]picture{}
	return func(video string, at, seconds float64) (string, float64) {
		if was, ok := done[video]; ok {
			return was.name, was.at
		}
		if at <= 0 || seconds > 0 && at > seconds-0.3 {
			at = max(0.1, math.Round(seconds*5)/10)
		}
		f := &filmProject{store: s, job: j, session: session, files: files, quiet: true}
		got := picture{at: at}
		for id, name := range files.names {
			if name != video {
				continue
			}
			wait, cancel := context.WithTimeout(ctx, frameWait)
			cut, err := FrameOf(wait, j.UserID, id, at)
			cancel()
			if err == nil {
				err = f.join(ctx, cut, &pictureNote{Kind: "人物照", Note: fmt.Sprintf("从%s第 %.3g 秒截的画面", video, at)})
			}
			if err != nil {
				slog.Warn("no picture of somebody in a video", "task", j.ID, "video", video, "at", at, "error", err)
			} else {
				got.name = f.files.names[cut]
			}
		}
		done[video] = got
		return got.name, got.at
	}
}
