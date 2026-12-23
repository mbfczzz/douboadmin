package mixplan

import (
	"fmt"
	"math"
	"strings"
	"unicode/utf8"
)

// Selection is a proposed cut. Asset and Shot are one-based indexes into
// the original upload list and that file's analysis, never URLs or paths.
type Selection struct {
	Asset   int
	Shot    int
	Seconds float64
	Offset  float64
	Score   int
	Text    string
	Key     string // words of Text to stand out
}

type Scene struct {
	Clip       int
	Start, End float64 // usable interval inside the selected source shot
	Seconds    float64
	Text       string
	Key        string `json:",omitempty"`
	Score      int
}

// Film is persisted before requesting narration. Every retry uses the same
// clips, words and voice, even if the video-analysis cache has changed.
type Film struct {
	PlanningNote string `json:"planningNote,omitempty"`
	Scenes       []Scene
	Voice        string
	Mood         string
	Look         string `json:",omitempty"` // of Looks; "": plain cuts, a line for each
}

const maxFilmScenes = 24

func validLine(text string, seconds float64) bool {
	n := chars(text)
	return n > 0 && utf8.RuneCountInString(text) <= 24 && !strings.ContainsAny(text, "\r\n") &&
		float64(n) <= math.Ceil(5*seconds)
}

func overlaps(scenes []Scene, clip int, start, end float64) bool {
	for _, s := range scenes {
		if s.Clip == clip && s.End > start && s.Start < end {
			return true
		}
	}
	return false
}

// Validate saved plans before starting narration, even on a worker restart.
func (f Film) Valid(assets, limit int) bool {
	if f.Look != "" {
		return f.validMix(assets, limit)
	}
	if len(f.Scenes) == 0 || len(f.Scenes) > maxFilmScenes || f.Duration() > float64(limit) {
		return false
	}
	for i, s := range f.Scenes {
		if s.Clip < 0 || s.Clip >= assets || s.Score < 4 || s.Score > 10 ||
			s.Start < 0 || s.Seconds < 1 || s.Seconds > s.End-s.Start+0.001 ||
			!validLine(s.Text, s.Seconds) || overlaps(f.Scenes[:i], s.Clip, s.Start, s.End) {
			return false
		}
	}
	return true
}

// Sequence respects the director's order. Never fill unused time from an
// unselected source or let a long low-quality video displace a short one.
func Sequence(clips []Clip, choices []Selection, limit float64) Film {
	film, _ := sequence(clips, choices, limit, false)
	return film
}

func sequence(clips []Clip, choices []Selection, limit float64, repair bool) (Film, []string) {
	var issues []string
	var film Film
	seen, most := map[Pick]bool{}, maxFilmScenes
	if repair {
		most = maxMixScenes
	}
	for i, c := range choices {
		k, s := c.Asset-1, c.Shot-1
		record := func(reason string) {
			if repair && len(issues) < 4 {
				issues = append(issues, fmt.Sprintf("第%d段%s", i+1, reason))
			}
		}
		if c == (Selection{}) {
			record("镜头字段缺失或格式错误")
			continue
		}
		if k < 0 || k >= len(clips) || s < 0 || s >= len(clips[k].Shots) {
			record("镜头编号越界")
			continue
		}
		if seen[Pick{k, s}] && (!repair || clips[k].Image) { // a mix may cut twice from one shot
			record("镜头重复")
			continue
		}
		if c.Score < 4 || c.Score > 10 {
			record("评分不在4至10之间")
			continue
		}
		if c.Seconds <= 0 || c.Offset < 0 {
			record("时长或偏移无效")
			continue
		}
		clip := clips[k]
		shot := clip.Shots[s]
		start, end := math.Max(0, shot.Start)+c.Offset, shot.End
		if clip.Image {
			start, end = 0, 5
		} else if clip.Seconds > 0 {
			end = math.Min(clip.Seconds, end)
		}
		// Round inward to millisecond boundaries before fitting text.
		start = math.Ceil(start*1000-1e-8) / 1000
		end = math.Floor(end*1000+1e-8) / 1000
		if repair && !clip.Image {
			var free bool
			if start, end, free = film.room(k, start, end); !free {
				record(map[bool]string{true: "镜头重复", false: "时间段重叠"}[seen[Pick{k, s}]])
				continue
			}
		}
		available := math.Min(limit, end-start)
		d := Round(math.Min(available, c.Seconds))
		text := strings.TrimSpace(c.Text)
		least, silent, over := 1.0, false, 0.0
		if repair { // a mix: words may run on over the cuts after them
			if silent = text == ""; !silent {
				over = wordless(choices[i+1:])
			}
			if silent || over > 0 {
				least = minCut
			}
			if available >= least {
				d, text = fitLine(text, d, available, over)
			}
		}
		if d < least {
			record(fmt.Sprintf("可用时长不足%g秒", least))
			continue
		}
		if !silent && !validLine(text, d+over) {
			record("文案为空或超长")
			continue
		}
		if (!repair || clip.Image) && overlaps(film.Scenes, k, start, end) {
			record("时间段重叠")
			continue
		}
		if repair && text != strings.Join(strings.Fields(c.Text), " ") {
			record("文案过长已缩短")
		}
		if repair && d != c.Seconds {
			record("已调整时长")
		}
		seen[Pick{k, s}] = true
		film.Scenes = append(film.Scenes, Scene{Clip: k, Start: start, End: end, Seconds: d, Text: text, Key: keyOf(c.Key, text), Score: c.Score})
		limit = Round(limit - d)
		if limit < least && (!repair || limit < minCut) || len(film.Scenes) >= most {
			if i+1 < len(choices) {
				record("后达到时长或镜头数限制")
			}
			break
		}
	}
	if repair {
		film.settle()
	}
	return film, issues
}

func (f Film) Script() string {
	var lines []string
	for _, s := range f.Scenes {
		if s.Text != "" { // a wordless cut of a mix
			lines = append(lines, s.Text)
		}
	}
	return strings.Join(lines, "\n")
}

func (f Film) Duration() float64 {
	var total float64
	for _, s := range f.Scenes {
		total += s.Seconds
	}
	return Round(total)
}

// Timeline never extends a cut beyond its selected shot. A spoken line's
// start takes priority over a nearby music beat. With no speech the text
// stays exactly with its picture. The final boundary remains fixed.
func (f Film) Timeline(clips []Clip, words []Word, voice float64, beats []float64) ([]Piece, []Caption) {
	total := f.Duration()
	var caps []Caption
	if voice > 0 {
		lines := strings.Split(f.Script(), "\n")
		caps = AlignCaptions(lines, words, voice)
		if !usableTiming(caps, len(lines), voice) {
			caps = Captions(lines, 0, voice)
		}
		speed := math.Max(1, voice/total)
		for i := range caps {
			caps[i].In = Round(caps[i].In / speed)
			caps[i].Out = Round(caps[i].Out / speed)
		}
	}
	var pieces []Piece
	capacity := 0.0
	for _, s := range f.Scenes {
		capacity += s.End - s.Start
	}
	at, boundary := 0.0, 0.0
	for i, s := range f.Scenes {
		if s.Clip < 0 || s.Clip >= len(clips) {
			return nil, nil
		}
		clip := clips[s.Clip]
		capacity -= s.End - s.Start
		boundary = Round(boundary + s.Seconds)
		end := boundary
		if i+1 < len(f.Scenes) {
			want := boundary
			if voice > 0 {
				want = math.Max(boundary-snapMost, math.Min(boundary+snapMost, caps[i+1].In))
				// Keep spoken lines authoritative. Only nudge the transition to a beat
				// if it is within three frames of the actual sentence boundary.
				if beat, ok := nearest(beats, want); ok && math.Abs(beat-caps[i+1].In) <= 0.1 && math.Abs(beat-boundary) <= snapMost {
					want = beat
				}
			} else if beat, ok := nearest(beats, boundary); ok && math.Abs(beat-boundary) <= snapMost {
				want = beat
			}
			// Reserve enough footage for every later cut, especially the
			// final shot, even if a short spoken line moves a cut earlier.
			lo := math.Max(at+0.8, total-capacity)
			hi := math.Min(at+s.End-s.Start, total-0.8*float64(len(f.Scenes)-i-1))
			end = Round(math.Max(lo, math.Min(hi, want)))
		}
		d := Round(end - at)
		if d < 0.79 || d > s.End-s.Start+0.001 || !clip.Image && clip.Seconds > 0 && s.End > clip.Seconds+0.001 {
			return nil, nil
		}
		start := s.Start
		clip.Shots = []Shot{{Start: s.Start, End: s.End, Score: s.Score}}
		pieces = append(pieces, Piece{Clip: clip, In: start, Out: Round(start + d)})
		if voice <= 0 {
			caps = append(caps, Caption{Text: s.Text, In: at, Out: end})
		}
		at = end
	}
	return pieces, caps
}

// A partial speech result can assign two sentences the same start time.
// In that case distribute the full script over the measured narration.
func usableTiming(caps []Caption, lines int, duration float64) bool {
	if len(caps) != lines || lines == 0 || caps[len(caps)-1].Out < duration*0.7 {
		return false
	}
	for _, c := range caps {
		if c.In < 0 || c.Out-c.In < 0.2 {
			return false
		}
	}
	return true
}
