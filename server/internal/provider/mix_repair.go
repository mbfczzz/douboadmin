package provider

import (
	"cmp"
	"doubo/server/internal/core"
	"doubo/server/internal/mixplan"
	"encoding/json"
	"fmt"
	"strings"
)

// Keep the best usable draft while asking once for a complete replacement.
type filmAttempts struct {
	goal        int
	look        string // the user's choice
	shots       map[int][]mixplanShot
	best        mixplan.Film
	bestAttempt int
	bestIssues  int
	repaired    bool // the kept plan was corrected locally (cuts dropped, lines shortened)
	approved    bool // the reviewer passed the first draft
	complete    bool
	notes       []string
}

type filmVerdict int

const (
	filmRetry  filmVerdict = iota // invalid or incomplete: ask again, saying why
	filmReview                    // a complete first draft with rule issues: review it with them
	filmAccept
)

// consider keeps the best draft so far and says what to do next; feedback
// is everything wrong with this draft (repairs and rule issues), for the
// next request.
func (a *filmAttempts) consider(reply string, clips []mixplan.Clip, limit int, voices []string, attempt int) (filmVerdict, string) {
	draft, ok := decodeFilm(reply, true)
	if !ok {
		a.notes = append(a.notes, fmt.Sprintf("第%d次方案JSON无效", attempt))
		return filmRetry, "上次输出不是有效的 JSON"
	}
	f, reason := mixplan.Repair(clips, draft.Cuts, float64(limit))
	if issue := coverageIssue(f, a.goal); issue != "" {
		a.notes = append(a.notes, fmt.Sprintf("第%d次%s", attempt, issue))
		return filmRetry, issue
	}
	if len(voices) > 0 && (draft.Voice < 0 || draft.Voice > len(voices)) {
		reason = strings.Trim(reason+"、音色编号越界", "、")
		draft.Voice = 1
	}
	if draft.Voice > 0 && draft.Voice <= len(voices) {
		f.Voice = voices[draft.Voice-1]
	}
	f.Mood, f.Look = draft.Mood, cmp.Or(a.look, lookOf(draft.Style))
	f.Spoken()
	if reason != "" {
		a.notes = append(a.notes, fmt.Sprintf("第%d次%s", attempt, reason))
	}
	complete := len(f.Scenes) > 0 && len(f.Scenes) == len(draft.Cuts)
	issues := append(filmIssues(f, clips, a.shots, a.goal), shortened(reason)...)
	if a.goal > 1 { // a brief may set its own pace, one material allows only so much
		issues = append(issues, mixIssues(f, clips)...)
	}
	// A later draft replaces an earlier complete one only if it is no worse
	// by the rule checks: a review that adds problems keeps the first draft.
	if complete && (!a.complete || len(issues) <= a.bestIssues) || !a.complete && !complete && f.Duration() > a.best.Duration() {
		a.complete, a.bestIssues, a.repaired = complete, len(issues), substantial(reason)
		a.best, a.bestAttempt = f, attempt
	}
	if len(issues) > 0 {
		a.notes = append(a.notes, fmt.Sprintf("第%d次%s", attempt, strings.Join(issues, "；")))
	}
	feedback := strings.Join(append(nonEmpty(reason), issues...), "；")
	switch {
	case !complete:
		return filmRetry, feedback
	case len(issues) > 0 && attempt == 1:
		return filmReview, strings.Join(issues, "；")
	default:
		return filmAccept, ""
	}
}

// shortened turns the repair's shortened lines into a request to rewrite them.
func shortened(reason string) []string {
	var out []string
	for _, part := range strings.Split(reason, "、") {
		if n, ok := strings.CutSuffix(part, "文案过长已缩短"); ok {
			out = append(out, n+"文案过长被截短，请改写成更短的完整句")
		}
	}
	return out
}

// substantial: the repair changed more than durations (cuts dropped, lines
// shortened, a voice replaced).
func substantial(reason string) bool {
	for _, part := range strings.Split(reason, "、") {
		if part != "" && !strings.HasSuffix(part, "已调整时长") {
			return true
		}
	}
	return false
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
	f.Look = mixplan.StoryLook
	return f
}

func (a *filmAttempts) finish(p *Mix, j core.Job, clips []mixplan.Clip, shots map[int][]mixplanShot, voices []string) (mixplan.Film, error) {
	f := a.best
	if len(f.Scenes) == 0 {
		f = localFilm(clips, shots, j.Input.Duration)
		f.Look = cmp.Or(a.look, f.Look)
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
		a.notes = append(a.notes, "已使用本地混剪", "结果：本地兜底")
	} else {
		if len(a.notes) > 0 {
			a.notes = append(a.notes, fmt.Sprintf("采用第%d次方案的%d个镜头", a.bestAttempt, len(f.Scenes)))
		}
		a.notes = append(a.notes, "风格："+mixplan.Looks[f.Look].Name, "结果："+a.outcome())
	}
	if j.Input.Mix.Music != "" || j.Input.Mix.MusicVolume <= 0 || p.soundtrack(f.Mood) == "" {
		f.Mood = ""
	}
	f.PlanningNote = strings.Join(a.notes, "；")
	return f, nil
}

// outcome tells administrators how the kept plan came about.
func (a *filmAttempts) outcome() string {
	switch {
	case a.repaired || !a.complete:
		return "局部修正"
	case a.bestIssues > 0:
		return "仍有诊断问题"
	case a.approved:
		return "模型通过（审片确认）"
	case a.bestAttempt > 1:
		return "重排"
	default:
		return "模型通过"
	}
}

// Parse automatic cuts individually: a malformed field in one shot should
// not discard the valid shots around it.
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
		Style string
		Voice int
		Mood  string
		Cuts  []json.RawMessage
		Roles json.RawMessage
	}
	if json.Unmarshal(body, &raw) != nil && json.Unmarshal([]byte(wholeCuts(reply[first:])), &raw) != nil {
		return draft, false
	}
	draft.Style, draft.Voice, draft.Mood = raw.Style, raw.Voice, raw.Mood
	_ = json.Unmarshal(raw.Roles, &draft.Roles) // a storyboard's labels: unreadable ones are left out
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
