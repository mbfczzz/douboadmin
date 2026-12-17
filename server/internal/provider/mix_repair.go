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
	goal        int
	best        mixplan.Film
	bestAttempt int
	complete    bool
	notes       []string
}

func (a *filmAttempts) consider(reply string, clips []mixplan.Clip, limit int, voices []string, attempt int) bool {
	draft, ok := decodeFilm(reply, true)
	if !ok {
		a.notes = append(a.notes, fmt.Sprintf("第%d次方案JSON无效", attempt))
		return false
	}
	f, reason := mixplan.Repair(clips, draft.Cuts, float64(limit))
	if issue := coverageIssue(f, a.goal); issue != "" {
		a.notes = append(a.notes, fmt.Sprintf("第%d次%s", attempt, issue))
		return false
	}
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
	if complete || !a.complete && f.Duration() > a.best.Duration() {
		a.complete = complete
		a.best, a.bestAttempt = f, attempt
	}
	return complete
}

// Round-robin across distinct analyzed sources. Don't invent a caption,
// repeat footage or pull a file that wasn't successfully analyzed.
func localFilm(clips []mixplan.Clip, shots map[int][]mixplanShot, limit int) mixplan.Film {
	var cuts []mixplan.Selection
	seconds := 5.0
	if goal := sourceGoal(clips, shots, limit); goal >= 2 {
		seconds = min(5, float64(limit)/float64(goal))
	}
	// A bad opening frame should not push a whole source behind later
	// rounds. Take the next usable shot from each source in turn.
	next := make([]int, len(clips))
	for {
		before := len(cuts)
		for i, clip := range clips {
			for next[i] < len(clip.Shots) {
				k := next[i]
				next[i]++
				shot := shots[i][k]
				if !usableShot(clip, shot) {
					continue
				}
				cuts = append(cuts, mixplan.Selection{
					Asset: i + 1, Shot: k + 1, Seconds: seconds, Score: 5, Text: shot.visual(),
				})
				break
			}
		}
		if len(cuts) == before {
			break
		}
	}
	// Lead with the detail shot if the video's opening was unusable, or
	// if it can break up two consecutive stills with action.
	if len(cuts) > 1 && !clips[cuts[0].Asset-1].Image && clips[cuts[1].Asset-1].Image &&
		(cuts[0].Shot > 1 || len(cuts) > 2 && clips[cuts[2].Asset-1].Image) {
		cuts[0], cuts[1] = cuts[1], cuts[0]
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

func approvedFilm(reply string) bool {
	var check struct{ Approve bool }
	return json.Unmarshal([]byte(reply), &check) == nil && check.Approve
}
