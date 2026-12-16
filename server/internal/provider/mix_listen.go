package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/mixplan"
	"doubo/server/internal/speech"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	listenWait  = 6 * time.Minute // a mix waits this long for a video's words, then goes on without them
	listenRetry = time.Hour       // a failed video is not sent again sooner
	sendWait    = 2 * time.Minute // a claim to send it this old was given up (its worker stopped)
)

// speechNote is what was said in one video (speech_notes, by asset): kept,
// so a video is heard once whatever mixes use it.
type speechNote struct {
	Status      string        `json:"status"` // sending | submitted | done | failed
	TaskID      string        `json:"taskId,omitempty"`
	Lines       []speech.Line `json:"lines,omitempty"`
	Error       string        `json:"error,omitempty"`
	SubmittedAt time.Time     `json:"submittedAt"`
	At          time.Time     `json:"at"`
}

// voiceKey keeps the 配音's own words among the videos' (by index).
const voiceKey = -1

// listen returns what is heard, decided once per job and kept on its row:
// what is said in each video (语音转文字), or the 配音 as read (voice, so
// its subtitles follow it). ok is false while still being heard: the job
// asks again next round (at most listenWait from its submission).
func (p *Mix) listen(ctx context.Context, j core.Job, row *core.Record, e *Execution, voice string) (map[int][]mixplan.Word, bool) {
	out, mix := map[int][]mixplan.Word{}, j.Input.Mix
	ids := map[int]string{}
	switch {
	case !p.Speech.Ready():
	case mix.Transcribe:
		for i, id := range j.Input.Assets {
			ids[i] = id
		}
	case (mix.Captions || mix.Arrange) && voice != "" && strings.TrimSpace(j.Input.Prompt) != "":
		ids[voiceKey] = voice
	}
	if len(ids) == 0 {
		return out, true
	}
	if len(e.MixWords) > 0 {
		_ = json.Unmarshal(e.MixWords, &out)
		return out, true
	}
	_ = p.Store.Progress(ctx, j, 10, map[bool]string{true: "正在识别原声…", false: "正在对齐字幕…"}[mix.Transcribe])
	dir, err := os.MkdirTemp("", "mix-listen-")
	if err != nil {
		return nil, false
	}
	defer os.RemoveAll(dir)
	waiting := false
	for i, id := range ids {
		a, err := p.Media.MixAsset(ctx, j.UserID, id, "video", "audio")
		if err != nil {
			continue // a picture (or a 配音 gone: its subtitles go by length)
		}
		words, done := p.hear(ctx, j, a, dir)
		waiting = waiting || !done
		if len(words) > 0 {
			out[i] = words
		}
	}
	if waiting {
		return nil, false
	}
	e.MixWords = core.Data(out)
	if p.checkpoint(ctx, row, *e) != nil {
		e.MixWords = nil
	}
	return out, true
}

// hear moves one recording's recognition on: its words when known (or given up
// on: none, done), or done false while 语音识别 still has it.
func (p *Mix) hear(ctx context.Context, j core.Job, a media.MixAsset, dir string) ([]mixplan.Word, bool) {
	row, err := p.Store.Get(ctx, "speech_notes", a.ID)
	var n speechNote
	switch {
	case err == nil:
		_ = json.Unmarshal(row.Data, &n)
	case !errors.Is(err, core.ErrNotFound):
		return nil, false
	}
	switch {
	case n.Status == "done":
		return wordsOf(n.Lines), true
	case n.Status == "failed" && time.Since(n.At) < listenRetry:
		return nil, true
	case n.Status == "submitted":
		// Still asked after listenWait (a long recording heard late is kept
		// for the next use); only a mix stops waiting for it then.
		waited := time.Since(n.SubmittedAt) >= listenWait
		state, err := p.Speech.Query(ctx, n.TaskID)
		switch {
		case err != nil || state.Queued:
			return nil, waited // waited long enough: this mix goes on without its words
		case state.Error != "":
			n.Status, n.Error = "failed", state.Error
		default:
			n.Status, n.Lines = "done", state.Lines
		}
		n.At = time.Now().UTC()
		_, _ = p.Store.Put(ctx, "speech_notes", core.Record{ID: a.ID, Owner: j.UserID, Data: core.Data(n)}, row.Version)
		return wordsOf(n.Lines), true
	case n.Status == "sending" && time.Since(n.SubmittedAt) < sendWait:
		return nil, false // another job is sending it
	}
	return nil, p.submit(ctx, j, a, dir, row.Version) // never heard, or failed long ago
}

// submit sends a recording's sound to 语音识别 (done: nothing to wait for).
// It is claimed first (sending): one job sends it, the others wait for it.
func (p *Mix) submit(ctx context.Context, j core.Job, a media.MixAsset, dir string, version int64) bool {
	now := time.Now().UTC()
	claim, err := p.Store.Put(ctx, "speech_notes", core.Record{ID: a.ID, Owner: j.UserID, Data: core.Data(speechNote{Status: "sending", SubmittedAt: now, At: now})}, version)
	if err != nil {
		return false // another job got there first: ask again next round
	}
	note := speechNote{At: now}
	video, temp, err := p.Media.MixFetch(ctx, a, dir)
	if err == nil {
		if temp {
			defer os.Remove(video)
		}
		if !p.Renderer.HasAudio(ctx, video) {
			note.Status = "done" // no sound track: nothing said
		} else {
			audio := filepath.Join(dir, a.ID+".m4a")
			url := ""
			if err = p.Renderer.ExtractAudio(ctx, video, audio); err == nil {
				url, err = p.Media.MixPutAudio(ctx, a, audio)
			}
			if err == nil {
				note.TaskID, note.SubmittedAt = core.NewID(), time.Now().UTC()
				err = p.Speech.Submit(ctx, note.TaskID, url, "m4a")
				note.Status = "submitted"
			}
		}
	}
	if err != nil {
		note.Status, note.Error = "failed", err.Error()
	}
	if _, perr := p.Store.Put(ctx, "speech_notes", core.Record{ID: a.ID, Owner: j.UserID, Data: core.Data(note)}, claim.Version); perr != nil {
		return false // ask again next round
	}
	return note.Status != "submitted"
}

func wordsOf(lines []speech.Line) []mixplan.Word {
	out := []mixplan.Word{}
	for k, l := range lines {
		for _, w := range l.Words {
			out = append(out, mixplan.Word{Text: w.Text, Start: w.Start, End: w.End, Line: k})
		}
	}
	return out
}
