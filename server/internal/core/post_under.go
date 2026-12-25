package core

import (
	"maps"
	"slices"
	"strings"
)

// Words a 后期 laid on a video (subtitles, a title, a mark) are part of how
// it was made, not of its picture. Another frame, another colour, a mirror or "take
// the subtitles off" asked of that video in one tap is therefore done under
// them: the job that made it is done again from its own videos with this
// change, and its words are set in the new frame, left as white as they
// were, or left out. Nothing is cropped away with the foot of the picture,
// and nothing has to be repaired.

// Under is this job done so: base is the 后期 that made its one video, made
// the sounds that one has ("part" -> "asset:id"). False: it is no such job,
// and is done on the video as it came out.
func (in JobInput) Under(base JobInput, made map[string]string) (JobInput, bool) {
	base = base.lined()
	p, b := in.Post(), base.Post()
	if p == nil || b == nil || len(in.Assets) != 1 || len(p.Clips) != 1 || !p.Clips[0].Whole() ||
		b.Subtitles == nil && b.Title == "" && b.Logo == nil && len(b.Texts) == 0 { // no words on it: one more pass over it loses nothing
		return in, false
	}
	// Only what leaves the time and the sound as they are: what else is asked is done on the video as it is.
	still := *p
	still.Flip, still.Turn = false, 0
	turned := p.Flip || p.Turn != 0 // mirrored as it came out, its words would read backwards
	if turned && !base.turnsUnder(p.Flip, p.Turn) {
		return in, false
	}
	if still.Moved() || p.Joint != "" || p.Rate() != 1 || p.Voice != "" || p.Translate != "" || p.Effects != "" || p.Narration != "" || p.Subtitles != nil || p.Title != "" ||
		p.Logo != nil || p.Levels != (PostLevels{}) || len(p.Made) > 0 || in.Mix.AIMusic || in.Mix.Music != "" || in.Ratio == "" && len(p.Look) == 0 && !p.Erase && !turned {
		return in, false
	}
	out, mix := in, *base.Mix
	q := b.Clone()
	out.Assets, out.Voice, out.Mix, mix.Post = make([]string, len(base.Assets)), base.Voice, &mix, q
	for i, id := range base.Assets {
		out.Assets[i] = strings.TrimPrefix(id, "asset:") // as a client names its files
	}
	if out.Ratio, q.Crop = in.Ratio, p.Crop; in.Ratio == "" {
		out.Ratio, q.Crop = base.Ratio, b.Crop
	}
	if turned {
		q.Flip, q.Turn = p.Flip, p.Turn
	}
	q.Look = append(slices.Clone(b.Look), p.Look...)
	if p.Erase && q.Subtitles != nil {
		q.Subtitles = nil // put on here: not put on again
	} else if p.Erase {
		q.Erase = true
	}
	if q.Made = maps.Clone(b.Made); q.Made == nil {
		q.Made = map[string]string{}
	}
	maps.Copy(q.Made, made)
	if len(out.PostSteps()) == 0 { // nothing left to do: the video before the subtitles is shown as it is (provider/mix_clean.go)
		return in, false
	}
	return out, true
}

// lined is a job of the 配字幕 page as the 后期 it comes to: its lines, each
// at its own time, laid on the whole video. Any other job is itself.
func (in JobInput) lined() JobInput {
	lines := strings.Split(in.Prompt, "\n")
	if !in.editor() || in.Mix.Subtitles == nil || len(in.Mix.Subtitles.Times) == 0 || len(in.Mix.Subtitles.Times) != len(lines) {
		return in
	}
	track := in.Mix.Subtitles
	words := &PostSubtitles{Position: track.Position, Size: track.Size}
	for i, at := range track.Times {
		words.Lines = append(words.Lines, PostLine{Text: lines[i], At: at[0], To: at[1]})
	}
	in.Mix = &MixInput{Style: PostStyle, KeepOriginalAudio: true, CaptionStyle: in.Mix.CaptionStyle, Post: &PostEdit{Clips: []PostClip{{}}, Subtitles: words}}
	return in
}
