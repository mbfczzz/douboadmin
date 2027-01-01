package core

import (
	"encoding/json"
	"slices"
	"strings"
	"time"
)

// FilmState is what a project remembers of its long drama. It outlasts the
// other works of the project (a picture of the lead between two parts).
type FilmState struct {
	CastPictures rolePhotos        `json:",omitempty"` // explicit groups from the user's latest role assignments
	Film         *Film             `json:",omitempty"`
	Takes        []FilmTake        `json:",omitempty"` // each part's newest video, in the order they were made
	Portraits    map[string]string `json:",omitempty"` // a cast member -> the job that drew them
	Began        time.Time         `json:",omitzero"`  // when its outline was first written
	Held         *AgentMemory      `json:",omitempty"` // all else known of it, while another work is talked of (agent_aside.go)
	SplitClock   bool              `json:",omitempty"` // a single requested run time is shared across the parts
	ScriptCuts   []float64         `json:",omitempty"` // original boundaries, before splitting into clips
}

type FilmTake struct {
	Part  int
	Video string  // its asset
	Post  string  `json:",omitempty"` // the same one worked over since (后期)
	End   float64 `json:",omitempty"` // and cut to end at this second of it
	Moved bool    `json:",omitempty"` // Post does not play second for second as Video does
	FilmStart
}

// Shown is the version of it a film is put together from.
func (t FilmTake) Shown() string { return firstText(t.Post, t.Video) }

// FilmStart is the video a part goes on from, and the second of it (0: its end).
type FilmStart struct {
	From string  `json:",omitempty"`
	At   float64 `json:",omitempty"`
}

// ResultID is the durable asset key for a job's primary output.
func ResultID(jobID string) string { return Digest(jobID + ":result")[:32] }

// TailID is the picture kept of a video's last frame: made once, however
// often the drama goes on from it.
func TailID(video string) string { return Digest(video + ":tail")[:32] }

// FrameID is the picture kept of another second of it, TailID for its end.
func FrameID(video string, at float64) string {
	if at <= 0 {
		return TailID(video)
	}
	return Digest(video + ":at:" + trimNumber(at))[:32]
}

// SoundID is the sound kept of a video in which its people speak.
func SoundID(video string) string { return Digest(video + ":voice")[:32] }

// Video is the newest video of a part, "" while there is none.
func (s FilmState) Video(part int) string { return s.Take(part).Video }

// Take is the newest video of a part, none while there is none.
func (s FilmState) Take(part int) (take FilmTake) {
	for _, t := range s.Takes {
		if t.Part == part {
			return t
		}
	}
	return take
}

// Place finds a job of the project in the drama: the part it is a video of
// (0: none), and on v whether that part is shown by it and up to where.
func (s FilmState) Place(v *ReelVideo, job Job) int {
	asset, part := ResultID(job.ID), 0
	if !job.CreatedAt.Before(s.Began) { // else a part of the drama before
		part = job.Input.Part
	}
	for _, t := range s.Takes {
		if t.Video != asset && t.Post != asset {
			continue
		}
		if part = t.Part; t.Shown() != asset {
			break
		}
		v.Part = part
		next := s.Take(part + 1)
		if next.From == t.Video && next.At > 0 && (t.Post == "" || !t.Moved && (t.End == 0 || next.At < t.End)) {
			v.Until = next.At
		}
	}
	return part
}

// PlaceOwn finds one of the user's own videos in the drama, which may begin
// with it (接着这个视频往下拍 makes it the first part): its part and, as Place
// has it, up to where it is shown. Worked over since, that version is the part.
func (s FilmState) PlaceOwn(v *ReelVideo) {
	for _, t := range s.Takes {
		if t.Video != v.Asset || t.Post != "" {
			continue
		}
		v.Part = t.Part
		if next := s.Take(t.Part + 1); next.From == t.Video && next.At > 0 {
			v.Until = next.At
		}
	}
}

// made is the part generated last, 0 for none.
func (s FilmState) made() int {
	if len(s.Takes) == 0 {
		return 0
	}
	return s.Takes[len(s.Takes)-1].Part
}

func (s *FilmState) take(part int, video string, start FilmStart) {
	kept := slices.DeleteFunc(slices.Clone(s.Takes), func(t FilmTake) bool { return t.Part == part })
	s.Takes = append(kept, FilmTake{Part: part, Video: video, FilmStart: start})
}

// workedOver: a part's video went through 后期; the one shown changes, not
// the one the next part goes on from.
func (s *FilmState) workedOver(in JobInput, result string) {
	video, end := in.PostOf()
	at := slices.IndexFunc(s.Takes, func(t FilmTake) bool { return video != "" && (t.Video == video || t.Post == video) })
	if at < 0 {
		return
	}
	s.Takes = slices.Clone(s.Takes)
	t := &s.Takes[at]
	if t.Video == video {
		t.Post, t.End, t.Moved = result, end, !in.SameTime()
		return
	}
	if end > 0 && !t.Moved { // a second of the earlier version is the same one of the video
		t.End = end
	}
	t.Post, t.Moved = result, t.Moved || !in.SameTime()
}

// outdated: a part was made from an earlier take of the part before it.
func (s FilmState) outdated(part int) bool {
	at := func(part int) int { return slices.IndexFunc(s.Takes, func(t FilmTake) bool { return t.Part == part }) }
	return part > 1 && at(part) >= 0 && at(part) < at(part-1)
}

// partMade is the part of the drama that a generated video is, 0 for none:
// the one its plan was for, or the one whose video was edited in it.
func (s FilmState) partMade(in JobInput, draft MemoryWork) int {
	switch {
	case draft.OldPart > 0 && in.Part == draft.OldPart && NormalizeGenerationMode(in.Mode) != VideoEdit:
		return draft.Part
	case in.Part > 0:
		return in.Part
	case NormalizeGenerationMode(in.Mode) == VideoEdit:
		for _, t := range s.Takes {
			if slices.Contains(in.Assets, t.Video) || t.Post != "" && slices.Contains(in.Assets, t.Post) {
				return t.Part
			}
		}
	case draft.Kind == "video":
		return draft.Part
	}
	return 0
}

// observeFilm follows the drama through one job of the project; before is
// what was known until then (another work may have reset the memory).
func (m *AgentMemory) observeFilm(before FilmState, draft MemoryWork, j Job) {
	m.FilmState = before
	switch {
	case j.Input.Kind == "video":
		part := m.partMade(j.Input, draft)
		start := m.Take(part).FilmStart // edited: it still goes on from where it did
		if NormalizeGenerationMode(j.Input.Mode) != VideoEdit {
			if start = (FilmStart{}); part == draft.Part {
				start = draft.FilmStart
			}
		}
		if part > 0 && m.Film != nil {
			m.take(part, ResultID(j.ID), start)
		}
	case j.Input.Reworked():
		m.workedOver(j.Input, ResultID(j.ID))
	case j.Input.Kind == "image" && draft.Kind == "image" && draft.Role != "":
		drawn := map[string]string{draft.Role: j.ID}
		for name, id := range m.Portraits {
			if name != draft.Role {
				drawn[name] = id
			}
		}
		m.Portraits = drawn
	case j.Input.Kind == "chat":
		film, part, from := planFilm(j.Result)
		if film == nil {
			return
		}
		if part <= 1 && film.another(m.Film) {
			m.FilmState = FilmState{Portraits: m.portraitsFor(film)}
		}
		if m.Film == nil {
			m.Began = j.CreatedAt
		}
		m.pastEpisode(film, part, j.Input.Prompt)
		film.after(m.Film)
		m.rememberCast(film, j.Input.Prompt)
		if part == 1 && len(film.Parts) > 1 && (separateClips(filmText(j.Input.Prompt)) || clockEnd(scriptCuts(j.Input.Prompt)) == sumParts(film.Parts)) {
			order := requestedClips(filmText(j.Input.Prompt))
			m.SplitClock = !eachClipNamed(j.Input.Prompt) || order.specified() && order.matches(film.Parts)
			if cuts := scriptCuts(j.Input.Prompt); clockEnd(cuts) == sumParts(film.Parts) {
				m.ScriptCuts = cuts
			} else if clockEnd(draft.Cuts) == sumParts(film.Parts) {
				m.ScriptCuts = draft.Cuts
			} else if clockEnd(m.ScriptCuts) != sumParts(film.Parts) {
				m.ScriptCuts = nil
			}
		}
		m.Film = film
		if part > 1 && from != "" && m.Video(part-1) == "" {
			m.take(part-1, from, FilmStart{})
		}
	}
}

// portraitsFor are the pictures of those who play in another drama as well.
func (s FilmState) portraitsFor(film *Film) map[string]string {
	kept := map[string]string{}
	for _, r := range film.Cast {
		if id := s.Portraits[r.Name]; id != "" && s.Film.samePerson(r) {
			kept[r.Name] = id
		}
	}
	if len(kept) == 0 {
		return nil
	}
	return kept
}

// planFilm reads the outline, the part and the video it goes on from off a
// reply's plan.
func planFilm(reply string) (film *Film, part int, from string) {
	blocks := planFence.FindAllStringSubmatch(reply, -1)
	for i := len(blocks) - 1; i >= 0; i-- {
		var p filmPlan
		if json.Unmarshal([]byte(blocks[i][2]), &p) == nil && strings.Contains(blocks[i][2], `"prompt"`) {
			return readFilm(p.Film), readPart(p.Part), readText(readRaw(p.From), 64)
		}
	}
	return nil, 0, ""
}
