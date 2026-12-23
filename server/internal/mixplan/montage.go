package mixplan

import (
	"math"
	"sort"
	"strings"
)

// A mix is more pictures than sentences: a line is said over the cut it
// starts on and those after it without words. Only automatic films have
// such cuts; a confirmed board keeps one line for each of its scenes.

const (
	maxMixScenes = 30
	minCut       = 0.6 // planned; a beat or the 配音 may shorten it to leastCut
	leastCut     = 0.45
	leastSpoken  = 0.4
	longestLine  = 6.0 // seconds words without a 配音 stay up
)

// line is one sentence's cuts, [from, to). The first may have no words.
type line struct{ from, to int }

func (f Film) lines() []line {
	var out []line
	for i, s := range f.Scenes {
		if i == 0 || s.Text != "" {
			out = append(out, line{i, i})
		}
		out[len(out)-1].to = i + 1
	}
	return out
}

func (f Film) planned(l line) float64 {
	total := 0.0
	for _, s := range f.Scenes[l.from:l.to] {
		total += s.Seconds
	}
	return Round(total)
}

// Spoken readies a film for a 配音, which starts with the first picture: its
// first words go there. A film without words has nothing to read.
func (f *Film) Spoken() {
	if strings.TrimSpace(f.Script()) == "" {
		f.Voice = ""
	}
	if f.Voice == "" || f.Scenes[0].Text != "" {
		return
	}
	for i := range f.Scenes {
		if s := &f.Scenes[i]; s.Text != "" {
			f.Scenes[0].Text, f.Scenes[0].Key, s.Text, s.Key = s.Text, s.Key, "", ""
			return
		}
	}
}

func (f Film) validMix(assets, limit int) bool {
	if len(f.Scenes) == 0 || len(f.Scenes) > maxMixScenes || f.Duration() > float64(limit) || f.Voice != "" && f.Scenes[0].Text == "" {
		return false
	}
	for i, s := range f.Scenes {
		if s.Clip < 0 || s.Clip >= assets || s.Score < 4 || s.Score > 10 || s.Start < 0 || s.Seconds < minCut ||
			s.Seconds > s.End-s.Start+0.001 || overlaps(f.Scenes[:i], s.Clip, s.Start, s.End) {
			return false
		}
	}
	for _, l := range f.lines() {
		if text := f.Scenes[l.from].Text; text != "" && !validLine(text, f.planned(l)) {
			return false
		}
	}
	return true
}

// Montage times an automatic film: with a 配音 its lines lead and the cuts
// share out the time of the line they are under; without, every cut goes
// onto the beat nearest its place. nil when the 配音 cannot be fitted.
func (f Film) Montage(clips []Clip, words []Word, voice float64, beats []float64) ([]Piece, []Caption) {
	for _, s := range f.Scenes {
		if s.Clip < 0 || s.Clip >= len(clips) || !clips[s.Clip].Image && clips[s.Clip].Seconds > 0 && s.End > clips[s.Clip].Seconds+0.001 {
			return nil, nil
		}
	}
	if voice > 0 {
		return f.underVoice(clips, words, voice, beats)
	}
	pieces, at, total, room := []Piece{}, 0.0, f.Duration(), 0.0
	for _, s := range f.Scenes {
		room += s.End - s.Start
	}
	starts, boundary := []float64{0}, 0.0
	for i, s := range f.Scenes {
		room -= s.End - s.Start
		boundary = Round(boundary + s.Seconds)
		end := total
		if left := len(f.Scenes) - i - 1; left > 0 {
			lo, hi := math.Max(at+leastCut, total-room), math.Min(at+s.End-s.Start, total-leastCut*float64(left))
			end = Round(onBeat(beats, math.Max(lo, math.Min(hi, boundary)), lo, hi, 0.4))
		}
		pieces, at = append(pieces, s.piece(clips, end-at)), end
		starts = append(starts, end)
	}
	var caps []Caption
	for _, l := range f.lines() {
		s := f.Scenes[l.from]
		if s.Text == "" {
			continue
		}
		// It stays until the next line, so no picture is left without words;
		// one the plan never followed up goes before it outlives its pictures.
		in := starts[l.from]
		out := math.Min(starts[l.to], math.Max(starts[l.from+1], in+longestLine))
		caps = append(caps, Caption{Text: s.Text, Key: s.Key, In: in, Out: Round(out)})
	}
	return pieces, caps
}

func (s Scene) piece(clips []Clip, seconds float64) Piece {
	clip := clips[s.Clip]
	clip.Shots = []Shot{{Start: s.Start, End: s.End, Score: s.Score}}
	return Piece{Clip: clip, In: s.Start, Out: Round(s.Start + seconds)}
}

// onBeat is the beat nearest to t between lo and hi, t itself when none is
// within reach.
func onBeat(beats []float64, t, lo, hi, reach float64) float64 {
	best, off := t, reach+0.0001
	for i := sort.SearchFloat64s(beats, math.Max(lo, t-reach)); i < len(beats) && beats[i] <= math.Min(hi, t+reach); i++ {
		if d := math.Abs(beats[i] - t); d < off {
			best, off = beats[i], d
		}
	}
	return best
}

// underVoice times each line as one long cut the way every film is timed,
// then divides it among the line's own pictures.
func (f Film) underVoice(clips []Clip, words []Word, voice float64, beats []float64) ([]Piece, []Caption) {
	lines := f.lines()
	whole := Film{}
	for _, l := range lines {
		s := Scene{Seconds: f.planned(l), Text: f.Scenes[l.from].Text}
		for _, c := range f.Scenes[l.from:l.to] {
			s.End += c.End - c.Start
		}
		whole.Scenes = append(whole.Scenes, s)
	}
	spans, caps := whole.Timeline([]Clip{{Image: true}}, words, voice, beats)
	spans = whole.FitRead(spans, caps, voice)
	if len(spans) != len(lines) {
		return nil, nil
	}
	var pieces []Piece
	at := 0.0
	for i, l := range lines {
		caps[i].Key = f.Scenes[l.from].Key
		for k, d := range f.share(l, spans[i].Seconds(), at, beats) {
			pieces = append(pieces, f.Scenes[l.from+k].piece(clips, d))
		}
		at = Round(at + spans[i].Seconds())
	}
	return pieces, caps
}

// share divides seconds (starting at) among a line's cuts as planned, none
// longer than its footage. Cuts there is no time for are left out.
func (f Film) share(l line, seconds, at float64, beats []float64) []float64 {
	scenes := f.Scenes[l.from:l.to]
	for len(scenes) > 1 && seconds < leastSpoken*float64(len(scenes)) {
		scenes = scenes[:len(scenes)-1]
	}
	planned, room := 0.0, 0.0
	for _, s := range scenes {
		planned, room = planned+s.Seconds, room+s.End-s.Start
	}
	var out []float64
	from, left := at, seconds
	for i, s := range scenes {
		room -= s.End - s.Start
		after := float64(len(scenes) - i - 1)
		d := left
		if after > 0 {
			lo := math.Max(leastSpoken, left-room)
			hi := math.Min(s.End-s.Start, left-leastSpoken*after)
			d = math.Max(lo, math.Min(hi, left*s.Seconds/planned))
			d = onBeat(beats, from+d, from+lo, from+hi, 0.15) - from
		}
		d = Round(d)
		out = append(out, d)
		planned -= s.Seconds
		from, left = Round(from+d), Round(left-d)
	}
	return out
}

// Under is the i-th cut and the wordless ones its words run on over.
func (f Film) Under(i int) []Scene {
	to := i + 1
	for f.Scenes[i].Text != "" && to < len(f.Scenes) && f.Scenes[to].Text == "" {
		to++
	}
	return f.Scenes[i:to]
}
