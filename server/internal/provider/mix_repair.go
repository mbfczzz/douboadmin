package provider

import (
	"doubo/server/internal/core"
	"doubo/server/internal/mixplan"
	"encoding/json"
	"fmt"
	"strings"
)

// Keep the best usable draft while asking once for a complete replacement.
type filmAttempts struct {
	best        mixplan.Film
	bestAttempt int
	notes       []string
}

func (a *filmAttempts) consider(reply string, clips []mixplan.Clip, limit int, voices []string, attempt int) bool {
	draft, ok := decodeFilm(reply, true)
	if !ok {
		a.notes = append(a.notes, fmt.Sprintf("第%d次方案JSON无效", attempt))
		return false
	}
	f, reason := mixplan.Repair(clips, draft.Cuts, float64(limit))
	if len(voices) > 0 && (draft.Voice < 0 || draft.Voice > len(voices)) {
		reason = strings.Trim(reason+"、音色编号越界", "、")
		draft.Voice = 1
	}
	if draft.Voice > 0 && draft.Voice <= len(voices) {
		f.Voice = voices[draft.Voice-1]
	}
	f.Mood = draft.Mood
	if reason != "" {
		a.notes = append(a.notes, fmt.Sprintf("第%d次%s", attempt, reason))
	}
	complete := len(f.Scenes) > 0 && len(f.Scenes) == len(draft.Cuts)
	if complete || f.Duration() > a.best.Duration() {
		a.best, a.bestAttempt = f, attempt
	}
	return complete
}

// Round-robin across distinct analyzed sources. Don't invent a caption,
// repeat footage or pull a file that wasn't successfully analyzed.
func localFilm(clips []mixplan.Clip, shots map[int][]mixplanShot, limit int) mixplan.Film {
	var cuts []mixplan.Selection
	for k := 0; k < lookShots; k++ {
		for i, clip := range clips {
			if k >= len(clip.Shots) {
				continue
			}
			text := strings.TrimSpace(shots[i][k].said)
			if text == "" || strings.Contains(text, "模糊") || strings.Contains(text, "黑屏") {
				continue
			}
			cuts = append(cuts, mixplan.Selection{Asset: i + 1, Shot: k + 1, Seconds: 5, Score: 5, Text: text})
		}
	}
	f, _ := mixplan.Repair(clips, cuts, float64(limit))
	return f
}

func (a *filmAttempts) finish(p *Mix, j core.Job, clips []mixplan.Clip, shots map[int][]mixplanShot, voices []string) (mixplan.Film, error) {
	f := a.best
	if len(f.Scenes) == 0 {
		f = localFilm(clips, shots, j.Input.Duration)
		if len(f.Scenes) == 0 {
			return f, fmt.Errorf("%s；本地混剪没有可用镜头", strings.Join(a.notes, "；"))
		}
		if len(voices) > 0 {
			f.Voice = voices[0]
			for _, v := range voices {
				if v == j.Input.Voice {
					f.Voice = v
				}
			}
		}
		a.notes = append(a.notes, "已使用本地混剪")
	} else if len(a.notes) > 0 {
		a.notes = append(a.notes, fmt.Sprintf("采用第%d次方案的%d个镜头", a.bestAttempt, len(f.Scenes)))
	}
	if j.Input.Mix.Music != "" || j.Input.Mix.MusicVolume <= 0 || p.soundtrack(f.Mood) == "" {
		f.Mood = ""
	}
	f.PlanningNote = strings.Join(a.notes, "；")
	return f, nil
}

// Parse automatic cuts individually: a malformed field in one shot should
// not discard the valid shots around it. Board previews stay all-or-nothing.
func decodeFilm(reply string, automatic bool) (filmReply, bool) {
	var draft filmReply
	first, last := strings.IndexByte(reply, '{'), strings.LastIndexByte(reply, '}')
	if first < 0 || last <= first {
		return draft, false
	}
	body := []byte(reply[first : last+1])
	if !automatic {
		if json.Unmarshal(body, &draft) != nil {
			return draft, false
		}
		return draft, true
	}
	var raw struct {
		Voice int
		Mood  string
		Cuts  []json.RawMessage
	}
	if json.Unmarshal(body, &raw) != nil {
		return draft, false
	}
	draft.Voice, draft.Mood = raw.Voice, raw.Mood
	for _, cut := range raw.Cuts {
		var c mixplan.Selection
		if json.Unmarshal(cut, &c) != nil {
			c = mixplan.Selection{}
		}
		draft.Cuts = append(draft.Cuts, c)
	}
	return draft, true
}
