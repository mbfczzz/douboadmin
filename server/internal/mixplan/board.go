package mixplan

import (
	"fmt"
	"math"
	"strings"
)

// Asset is the one-based position in the submitted, owner-checked list.
// No client-supplied file paths, rendered URLs or speech timings are accepted.
type BoardScene struct {
	Role    int     `json:"role,omitempty"`
	Asset   int     `json:"asset"`
	Start   float64 `json:"start"`
	Seconds float64 `json:"seconds"`
	Text    string  `json:"text"`
	Score   int     `json:"score,omitempty"`
	Locked  bool    `json:"locked,omitempty"`
}

type Board struct {
	Scenes []BoardScene `json:"scenes"`
	Mood   string       `json:"mood,omitempty"`
	Logo   string       `json:"logo,omitempty"`
	Look   string       `json:"look,omitempty"` // transitions and colour only: its cuts stay exact
}

func FromFilm(f Film) Board {
	b := Board{Mood: f.Mood, Look: f.Look}
	for _, s := range f.Scenes {
		b.Scenes = append(b.Scenes, BoardScene{Asset: s.Clip + 1, Start: s.Start, Seconds: s.Seconds, Text: s.Text, Score: s.Score})
	}
	return b
}

// Freeze the exact selected intervals, including edits. Available media
// outside an interval may not be pulled into it by beat or narration alignment.
func (b Board) Film(clips []Clip, limit int) (Film, error) {
	var f Film
	if len(b.Scenes) == 0 || len(b.Scenes) > maxFilmScenes {
		return f, fmt.Errorf("请保留 1～%d 个镜头", maxFilmScenes)
	}
	for i, s := range b.Scenes {
		if s.Asset < 1 || s.Asset > len(clips) || s.Role < 0 || s.Role > 5 {
			return f, fmt.Errorf("第 %d 镜的素材不存在", i+1)
		}
		a := clips[s.Asset-1]
		start, d := Round(s.Start), Round(s.Seconds)
		end := Round(start + d)
		if math.IsNaN(end) || math.IsInf(end, 0) || s.Start < 0 || start > 86400 || d < 1 || d > float64(limit) ||
			a.Image && (start != 0 || d > 5) || !a.Image && a.Seconds > 0 && end > a.Seconds+0.001 {
			return f, fmt.Errorf("第 %d 镜超出素材范围，图片限 1～5 秒，视频至少 1 秒", i+1)
		}
		if overlaps(f.Scenes, s.Asset-1, start, end) {
			return f, fmt.Errorf("第 %d 镜与已有片段重叠", i+1)
		}
		text := strings.TrimSpace(s.Text)
		if !validLine(text, d) {
			return f, fmt.Errorf("第 %d 镜请填写 1～%d 字的单行文案", i+1, min(24, int(math.Ceil(d*5))))
		}
		score := s.Score
		if score == 0 {
			score = 5
		}
		f.Scenes = append(f.Scenes, Scene{Clip: s.Asset - 1, Start: start, End: end, Seconds: d, Text: text, Score: score})
	}
	if f.Duration() > float64(limit) {
		return f, fmt.Errorf("分镜合计 %.2f 秒，超过 %d 秒上限", f.Duration(), limit)
	}
	if !f.Valid(len(clips), limit) {
		return f, fmt.Errorf("请检查分镜内容")
	}
	if b.Look != "" && Looks[b.Look].Name == "" {
		return f, fmt.Errorf("请重新选择混剪风格")
	}
	f.Mood, f.Look = b.Mood, b.Look
	return f, nil
}

// Signature compares picture edits at the renderer's frame rate, independent
// of descriptions, voice, scores and variant numbers.
func Signature(pieces []Piece) string {
	var s strings.Builder
	for _, p := range pieces {
		fmt.Fprintf(&s, "%q/%d/%d;", p.Clip.Path, int64(math.Round(p.In*30)), int64(math.Round(p.Out*30)))
	}
	return s.String()
}

// The basic batch planner is deterministic for a given lane. Unknown source
// lengths and semantic / speech edits are checked by the worker instead.
func DistinctLanes(clips []Clip, target float64, style Style, count int) []int {
	if len(clips) == 0 {
		return nil
	}
	var lanes []int
	seen := map[string]bool{}
	for v := 0; v < count; v++ {
		style.Lane = v + 1
		n := v % len(clips)
		rotated := append(append([]Clip{}, clips[n:]...), clips[:n]...)
		pieces, _ := Cut(rotated, target, style, 0)
		key := Signature(pieces)
		if key != "" && !seen[key] {
			seen[key] = true
			lanes = append(lanes, v)
		}
	}
	return lanes
}

// Keep the opening and closing anchored even when another cut changes the
// number of scenes. An interior lock must retain its original slot.
func (b *Board) KeepLocks(old Board) bool {
	used := map[int]bool{}
	for i, scene := range old.Scenes {
		if !scene.Locked {
			continue
		}
		at := i
		if i > 0 && i == len(old.Scenes)-1 {
			at = len(b.Scenes) - 1
		}
		if at < 0 || at >= len(b.Scenes) || used[at] {
			return false
		}
		b.Scenes[at] = scene
		used[at] = true
	}
	b.Logo = old.Logo
	return true
}

// Compare source intervals at the same playback time. Relabelling the same
// cut or moving a boundary by a few frames does not create a fresh version.
func CompareBoards(previous []Board, candidate Board, withScript bool) error {
	for i, other := range previous {
		if similarity(other, candidate) >= 0.9 {
			return fmt.Errorf("与所选第 %d 版画面高度重复，请替换镜头或调整顺序", i+1)
		}
		if withScript && scriptKey(other) == scriptKey(candidate) {
			return fmt.Errorf("与所选第 %d 版文案相同，请修改旁白或只选一版", i+1)
		}
	}
	return nil
}

func scriptKey(b Board) string {
	var s strings.Builder
	for _, scene := range b.Scenes {
		s.WriteString(strings.TrimSpace(scene.Text))
	}
	return s.String()
}

func similarity(a, b Board) float64 {
	var overlap, at, bt float64
	for _, x := range a.Scenes {
		bt = 0
		for _, y := range b.Scenes {
			if x.Asset == y.Asset && math.Abs((x.Start-at)-(y.Start-bt)) < 0.5 {
				overlap += max(0, min(at+x.Seconds, bt+y.Seconds)-max(at, bt))
			}
			bt += y.Seconds
		}
		at += x.Seconds
	}
	if max(at, bt) == 0 {
		return 1
	}
	return overlap / max(at, bt)
}
