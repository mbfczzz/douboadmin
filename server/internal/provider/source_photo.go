package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/mixrender"
	"doubo/server/internal/relay"
	"encoding/json"
	"errors"
	"log/slog"
	"time"
	"unicode/utf8"
)

const (
	lookTime      = 20 * time.Second // to look at one photo; without an answer it goes unsaid
	introduceTime = 90 * time.Second // for all of it, photos that do not come too
)

// introduced adds to a job whose source video is covered what makes its model
// draw the new person from the first picture on: in words what their head looks
// like, and a picture of it by itself, cut out of their photo, where the model has
// room for one more. An edit gets the words only. Nothing of it is needed: what
// does not work out, or makes the prompt longer than most, is left out.
func (s *SourceVideos) introduced(ctx context.Context, j core.Job, m core.Model, refs []core.Reference, people []string, most int) (string, []core.Reference) {
	if core.PicksInPhoto(j.Input.Prompt) {
		return j.Input.Prompt, refs
	}
	ctx, cancel := context.WithTimeout(ctx, introduceTime)
	defer cancel()
	var photos []int // where in refs
	for i, r := range refs {
		if r.Type == "image" {
			photos = append(photos, i)
		}
	}
	room := pictureRoom(m, len(photos), len(refs))
	if isEdit(j.Input) || core.NamesMissingPicture(j.Input.Prompt, len(photos)) {
		room = 0 // one more would be taken for the picture that they forgot
	}
	tell, out := s.Vision.Ready() && !core.TellsLook(j.Input.Prompt), refs
	list := make([]core.Newcomer, len(people))
	for i, n := range core.SwapPhotos(j.Input.Prompt, people, len(photos)) {
		if list[i] = (core.Newcomer{Role: people[i], Photo: n}); n == 0 || photos[n-1] >= len(j.Input.Assets) {
			continue
		}
		at := photos[n-1]
		if tell {
			list[i].Look = core.LookFor(s.look(ctx, j, at, refs[at].URL), j.Input.Prompt, people)
		}
		if room > 0 {
			if url := s.head(ctx, j, at); url != "" {
				out, room = append(out, core.Reference{URL: url, Type: "image"}), room-1
				list[i].Head = len(photos) + len(out) - len(refs)
			}
		}
	}
	if row := core.NewcomersRow(list, core.ShapesFace(j.Input.Prompt, people)); row != "" {
		if prompt := core.WithNewcomers(j.Input.Prompt, row); utf8.RuneCountInString(prompt) <= most {
			return prompt, out
		}
	}
	return j.Input.Prompt, refs
}

// look is what the head in a job's photo looks like in words. It is asked for once.
func (s *SourceVideos) look(ctx context.Context, j core.Job, photo int, url string) string {
	key := j.ID + "look" + j.Input.Assets[photo]
	if words, ok := s.known.Load(key); ok {
		return words.(string)
	}
	ctx, cancel := context.WithTimeout(ctx, lookTime)
	defer cancel()
	words, err := s.Vision.Head(ctx, url)
	if err != nil {
		slog.Warn("a photo was not put in words", "job", j.ID, "error", err)
		return ""
	}
	s.known.Store(key, words)
	return words
}

// head is the address of a picture of that head alone, "" where the photo gives none.
func (s *SourceVideos) head(ctx context.Context, j core.Job, photo int) string {
	id := j.Input.Assets[photo]
	if _, none := s.known.Load(j.ID + "head" + id); none {
		return ""
	}
	url, err := s.Files.SourceCopy(ctx, j.UserID, id, "ready/"+id+"-head-v1.jpg", s.Tools.Portrait)
	if err != nil {
		slog.Info("no picture of the head alone", "job", j.ID, "asset", id, "reason", err)
		if errors.Is(err, mixrender.ErrNoPortrait) {
			s.known.Store(j.ID+"head"+id, true)
		}
		return ""
	}
	return url
}

// pictureRoom is how many reference pictures more a model takes beside so many
// pictures among so many files, 0 where nobody says so.
func pictureRoom(m core.Model, pictures, files int) int {
	var schema relay.Schema
	_ = json.Unmarshal(m.ParamsSchema, &schema)
	most, _ := schema.RefLimit("image")
	if set := m.Settings.RefLimits["omniRef.imageCount"]; set > 0 { // the operator's word is above the relay's
		most = int(set)
	}
	room := most - pictures
	if total, ok := schema.RefLimit("total"); ok {
		room = min(room, total-files)
	}
	return room
}
