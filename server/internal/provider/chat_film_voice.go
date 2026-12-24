package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/vision"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strconv"
	"strings"
)

// SoundOf, set by the API at start, keeps a stretch of a user's video as a
// sound of theirs, once for each video, and returns its asset.
var SoundOf func(ctx context.Context, owner, video string, from, seconds float64) (string, error)

const (
	voiceMost = 14.5 // seconds of it: a model that takes a sound takes 15
	voiceBack = 3    // videos looked at for one in which someone speaks
	voiceSaid = 260  // characters told of what is said in it
)

// voice has a part spoken by the voices of one before it, where that is asked
// for, and from then on: a stretch of that video in which its people speak
// joins the project, and the prompt takes their tone from it (core.voiceNote).
func (f *filmProject) voice(ctx context.Context, s *core.FilmStep) {
	q, had := f.job.Input.Prompt, f.voiceBefore(s)
	if s.Voices = f.files.voiceNames(); !f.memory.KeepsVoice(q, had != "") {
		return
	}
	switch {
	case SoundOf == nil || len(f.heard) == 0:
		s.Voiceless = "现在没有能参考声音的模型"
		return
	case f.planned(s.Part) > slices.Max(f.heard):
		s.Voiceless = "能参考声音的模型一条最长 " + strconv.Itoa(slices.Max(f.heard)) + " 秒，做不了这一段"
		return
	case s.Frame == "" && len(s.Portraits) == 0: // a sound goes beside a picture
		s.Voiceless = "这一段没有画面可以一起参考"
		return
	}
	for _, video := range f.speakers(s, had) {
		if name, spoken := f.voiceOf(ctx, video); name != "" {
			s.Voice, s.Spoken, s.Lengths = name, spoken, f.heard
			s.Voices = f.files.voiceNames()
			return
		}
	}
	s.Voiceless = "前面几段里没有取到清楚的说话声"
}

// speakers are the videos to take the voices from, the best first: of the part
// that is named, else the one this drama's voices already come from, so they
// do not drift, else the last ones before this part.
func (f *filmProject) speakers(s *core.FilmStep, had string) (videos []string) {
	if named := f.memory.Video(core.VoicePart(f.job.Input.Prompt, s.Part)); named != "" {
		return []string{named}
	}
	if had != "" {
		return []string{f.files.voices[had]}
	}
	videos = []string{s.From}
	for part := s.Part - 1; part > 0 && len(videos) < voiceBack; part-- {
		if video := f.memory.Video(part); video != "" && !slices.Contains(videos, video) {
			videos = append(videos, video)
		}
	}
	return videos
}

// voiceOf is the sound in which a video's people speak, in the project's
// materials, and who says what in it; "" when nobody does.
func (f *filmProject) voiceOf(ctx context.Context, video string) (name, spoken string) {
	from, seconds := 0.0, voiceMost
	if seen, ok := f.watched(ctx, video, "视频"); ok {
		if from, seconds, spoken = spokenIn(seen); seconds == 0 {
			return "", ""
		}
	}
	if !f.quiet {
		_ = f.store.Progress(ctx, f.job, 5, "正在取人物的声音…")
		defer func() { _ = f.store.Progress(ctx, f.job, 10, "") }()
	}
	wait, cancel := context.WithTimeout(ctx, frameWait)
	defer cancel()
	id, err := SoundOf(wait, f.job.UserID, video, from, seconds)
	if err == nil {
		err = f.join(ctx, id, nil)
	}
	if err != nil {
		slog.Warn("voices of a part", "video", video, "from", from, "error", err)
		return "", ""
	}
	return f.files.names[id], spoken
}

// spokenIn is the stretch of a video, voiceMost seconds at most, in which the
// most is said, and who says what in it; none when nobody speaks.
func spokenIn(seen vision.Reading) (from, seconds float64, said string) {
	best, spoken, length := 0.0, false, 0.0
	for i, first := range seen.Shots {
		length = max(length, float64(first.End))
		if first.Speech == "" {
			continue
		}
		start, end, talk, lines := float64(first.Start), 0.0, 0.0, []string{}
		for _, shot := range seen.Shots[i:] {
			if shot.Speech == "" {
				continue
			}
			if len(lines) > 0 && float64(shot.End)-start > voiceMost {
				break
			}
			end = min(float64(shot.End), start+voiceMost)
			talk += end - float64(shot.Start)
			lines = append(lines, fmt.Sprintf("%g–%g秒 %s", tenth(float64(shot.Start)-start), tenth(end-start), shot.Speech))
		}
		if spoken = true; talk > best {
			best, from, seconds, said = talk, start, end-start, strings.ReplaceAll(boundedNote(lines, voiceSaid), "\n", "；")
		}
	}
	if spoken && best == 0 { // it is not told when
		return 0, voiceMost, ""
	}
	if least := core.MinRefAudioSeconds + 1.; spoken && seconds < least {
		from, seconds = tenth(max(0, min(from, length-least))), least
	}
	return from, seconds, said
}

func tenth(v float64) float64 { return math.Round(v*10) / 10 }

// voiceBefore is the 音频N this drama's voices come from already: in the part
// before, in this one's plan, or as it was made last.
func (f *filmProject) voiceBefore(s *core.FilmStep) string {
	prompts := []string{s.Last.Prompt}
	if draft := f.memory.Draft; draft.Part == s.Part {
		prompts = append(prompts, draft.Prompt)
	}
	for _, v := range f.videos {
		if core.ResultID(v.ID) == f.memory.Video(s.Part) {
			prompts = append(prompts, core.GeneratedWork(v, f.files.names).Prompt)
		}
	}
	for _, prompt := range prompts {
		for _, name := range core.AgentReferencedNames(prompt, "") {
			if f.files.voices[name] != "" {
				return name
			}
		}
	}
	return ""
}

// planned is how long the outline has a part, 0 when it does not tell.
func (f *filmProject) planned(part int) int {
	if film := f.memory.Film; film != nil && part <= len(film.Parts) {
		return film.Parts[part-1].Seconds
	}
	return 0
}
