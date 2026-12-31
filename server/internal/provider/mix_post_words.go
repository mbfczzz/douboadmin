package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/mixplan"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"
)

// postHeard is what is said in each video of a 后期 job subtitled as heard,
// and in its 旁白 (voiceKey), in its own time; missed: 语音识别 failed on one
// of the videos. ok is false while it still has one of them.
func (p *Mix) postHeard(ctx context.Context, j core.Job, videos []media.MixAsset, made map[string]string) (said map[int][]TranscriptLine, missed, ok bool) {
	edit := j.Input.Post()
	said, ok = map[int][]TranscriptLine{}, true
	if edit.Subtitles == nil || len(edit.Subtitles.Lines) > 0 {
		return said, false, true
	}
	if !p.Speech.Ready() { // the words of a 旁白 are known without it
		return said, edit.Narration == "", true
	}
	hear := func(key int, id string) {
		lines, done, err := p.said(ctx, j, strings.TrimPrefix(id, "asset:"))
		if passing(ctx, err) { // the store could not be asked: heard again next round, not left out
			done, err = false, nil
		}
		said[key], ok, missed = lines, ok && done, missed || err != nil && key != voiceKey
	}
	if made["reading"] != "" {
		hear(voiceKey, made["reading"])
	}
	if edit.Voice == "mute" || edit.Voice == "backing" {
		return said, missed, ok
	}
	for i, a := range videos {
		if id := made["translate-"+strconv.Itoa(i)]; id != "" {
			hear(i, id)
		} else {
			hear(i, a.ID)
		}
	}
	if ok {
		p.checkSpellings(ctx, j, videos, said, made)
	}
	return said, missed, ok
}

// said is one recording's words, waited for listenWait at most; an error
// when it could not be heard.
func (p *Mix) said(ctx context.Context, j core.Job, id string) ([]TranscriptLine, bool, error) {
	lines, done, err := p.transcript(ctx, j, id)
	if err != nil || done {
		return lines, ctx.Err() == nil, err
	}
	var n speechNote
	row, err := p.Store.Get(ctx, "speech_notes", id)
	if err == nil && json.Unmarshal(row.Data, &n) == nil && n.Status == "submitted" && time.Since(n.SubmittedAt) >= listenWait {
		return nil, true, errNotHeard
	}
	return nil, false, nil
}

// postCaptions are the subtitles in the time of what comes out: the user's
// own lines, or what was heard, where it is after the cutting. While the
// 旁白 is read only its words show.
// parts: which clip each of edit's clips is a piece of (去停顿), none: each its own.
func postCaptions(edit *core.PostEdit, videos []media.MixAsset, said map[int][]TranscriptLine, rate float64, parts ...int) []mixplan.Caption {
	out := []mixplan.Caption{}
	if edit.Subtitles == nil {
		return nil
	}
	for _, l := range edit.Subtitles.Lines {
		out = append(out, mixplan.Caption{Text: l.Text, In: l.At, Out: l.To})
	}
	if len(out) > 0 {
		return fitSubtitleLines(out)
	}
	for _, l := range said[voiceKey] {
		out = append(out, mixplan.Caption{Text: l.Text, In: l.Start / rate, Out: l.End / rate})
	}
	reading, spans := out[:len(out):len(out)], make([]float64, len(edit.Clips))
	for i, c := range edit.Clips {
		from, to := c.Span(videos[c.Asset].Seconds)
		spans[i] = to - from
	}
	if len(parts) != len(spans) {
		parts = nil
	}
	starts, _ := edit.Laid(spans, parts) // where each begins in the film: clips that run into each other share some of it
	for i, k := 0, 0; i < len(edit.Clips); i = k {
		for k = i + 1; k < len(edit.Clips) && parts != nil && parts[k] == parts[i]; k++ { // the pieces of one clip
		}
		for _, l := range said[edit.Clips[i].Asset] {
			line, kept := mixplan.Caption{Text: l.Text, In: -1}, 0.0
			for n := i; n < k; n++ { // a sentence with a pause cut out of it shows from its first word to its last
				from := edit.Clips[n].From
				in, end := max(l.Start, from), min(l.End, from+spans[n])
				if end <= in {
					continue
				}
				if kept += end - in; line.In < 0 {
					line.In = starts[n] + (in-from)/edit.Rate()
				}
				line.Out = starts[n] + (end-from)/edit.Rate()
			}
			if kept < 0.2 || kept < (l.End-l.Start)/2 { // most of it is cut away
				continue
			}
			if !slices.ContainsFunc(reading, func(r mixplan.Caption) bool { return r.In < line.Out && line.In < r.Out }) {
				out = append(out, line)
			}
		}
	}
	slices.SortStableFunc(out, func(a, b mixplan.Caption) int {
		if a.In < b.In {
			return -1
		}
		return 1
	})
	out = fitHeardLines(out)
	for i := range out {
		out[i].Text = strings.TrimRight(out[i].Text, "，。、；：,.;: ")
	}
	return slices.DeleteFunc(out, func(c mixplan.Caption) bool { return c.Text == "" })
}
