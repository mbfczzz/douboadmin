package director

import (
	"encoding/json"
	"math"
	"slices"
)

// Edit changes a plan, and says only what is to be otherwise.
type Edit struct {
	Base  int                        `json:"base,omitempty"` // the number of the plan, 0: the one at hand
	Set   map[string]json.RawMessage `json:"set,omitempty"`  // whole fields of Plan but its shots; null clears one
	Shots []ShotEdit                 `json:"shots,omitempty"`
	Bare  bool                       `json:"no_shots,omitempty"` // shots: null, which only a change of an original can be without
}

// ShotEdit changes shot No, as the plan at hand numbers it.
type ShotEdit struct {
	No      int      `json:"no"`
	Do      string   `json:"do,omitempty"`      // change, insert_after (0: before the first) or remove
	Seconds *float64 `json:"seconds,omitempty"` // 0: what its lines take, see Fit
	Hold    bool     `json:"hold,omitempty"`    // the user wants to see it for longer
	Picture *string  `json:"picture,omitempty"`
	Camera  *string  `json:"camera,omitempty"`
	Lines   *[]Line  `json:"lines,omitempty"`
}

func (s ShotEdit) changes() bool { return s.Do == "" || s.Do == "change" }

// Apply is the plan with the edit made. What the edit does not name stays as
// it was, byte for byte. Where it makes shots longer, adds or removes some and
// says nothing of the whole, the whole is as long as they are, unless the user
// has set how long that is.
func (e Edit) Apply(p Plan) (out Plan, problems []Problem) {
	fields, unknown := e.fields(p)
	for _, name := range unknown {
		problems = append(problems, hard("set 里没有「"+name+"」这个字段。"))
	}
	if err := json.Unmarshal(raw(fields), &out); err != nil {
		return p, append(problems, hard("set 里有字段的格式不对："+err.Error()))
	}
	if out.Kind == "image" {
		if stray := e.ofFilm(); len(stray) > 0 {
			problems = append(problems, hard("这份方案是一张图片，没有 "+joinedBy("、", stray...)+"。要改的是视频，就写那条视频的编号 base；要把这张图做成视频，set.kind 写 video。"))
		}
		return out, problems
	}
	shots, recut, wrong := e.cut(p, out.Duration)
	problems = append(problems, wrong...)
	if out.Shots = shots; out.changes() && (!p.changes() || e.Bare) { // made from that, and not from these
		out.Shots = nil
		return out, problems
	}
	_, whole := e.Set["duration"]
	if recut && !whole && !out.FixedTotal && len(out.Shots) > 0 {
		out.Duration = out.asLong()
	}
	out.hold(whole, e.Set["fixed_times"] != nil)
	if _, set := e.Set["series"]; !set && out.Series != nil && len(out.Series.Parts) > 0 && (whole || recut) { // this one is its first
		s := *out.Series
		s.Parts = slices.Clone(s.Parts)
		s.Parts[0].Seconds, out.Series = out.Duration, &s
	}
	return out, problems
}

// cut are the shots that come of the edit; where they have other places now, each
// is called what an edit of the plan before would call it. recut: they are not
// as many or as long as before.
func (e Edit) cut(p Plan, seconds int) (out []Shot, recut bool, problems []Problem) {
	if len(p.Shots) == 0 { // a picture that becomes a film: these are its shots
		return e.first(), len(e.Shots) > 0, nil
	}
	after := make([][]Shot, len(p.Shots)+1)
	shots, gone, all := slices.Clone(p.Shots), make([]bool, len(p.Shots)), e.fills(p, seconds)
	for i := range shots {
		gone[i] = all && !slices.ContainsFunc(e.Shots, func(s ShotEdit) bool { return s.No == i+1 })
	}
	for _, s := range e.Shots {
		switch {
		case s.No < 0 || s.No > len(p.Shots) || s.No == 0 && s.Do != "insert_after":
			problems = append(problems, hard("没有第 "+itoa(s.No)+" 镜，这版方案共 "+itoa(len(p.Shots))+" 镜。"))
		case s.Do == "insert_after":
			after[s.No] = append(after[s.No], s.on(Shot{Seconds: 3}))
		case s.Do == "remove":
			gone[s.No-1] = true
		case s.changes():
			shots[s.No-1] = s.on(shots[s.No-1])
		default:
			problems = append(problems, hard("shots 里的 do 只能是 change、insert_after 或 remove，没有「"+s.Do+"」。"))
		}
		recut = recut || s.Seconds != nil && *s.Seconds > 0 || !s.changes()
	}
	for i := 0; i <= len(shots); i++ {
		if i > 0 && !gone[i-1] {
			if out = append(out, shots[i-1]); len(out) != i {
				out[len(out)-1].called = "第 " + itoa(i) + " 镜"
			}
		}
		for k, one := range after[i] {
			if one.called = "新加在第 " + itoa(i) + " 镜后面的"; i == 0 {
				one.called = "新加在最前面的"
			}
			if len(after[i]) > 1 {
				one.called += "第 " + itoa(k+1) + " 个"
			} else {
				one.called += "那个"
			}
			one.called += "镜头"
			out = append(out, one)
		}
	}
	return out, recut || all && slices.Contains(gone, true), problems
}

// first are the shots of a plan that had none, in the order of their numbers.
func (e Edit) first() (out []Shot) {
	for _, s := range e.Shots {
		if s.Do == "insert_after" || s.No < 1 {
			out = append(out, s.on(Shot{}))
			continue
		}
		for len(out) < min(s.No, 60) {
			out = append(out, Shot{})
		}
		out[min(s.No, 60)-1] = s.on(out[min(s.No, 60)-1])
	}
	return slices.DeleteFunc(out, func(s Shot) bool { return s.Picture == "" && s.Camera == "" && len(s.Lines) == 0 })
}

// fills: the shots that the edit tells in full, from the first on without a gap,
// run as long as the film. Then they are the film, as a model means it that hands
// over a new list of them, and the others are to go. A second shot that is to be
// as long as the film was is no list, nor are shots that only say again what they
// show.
func (e Edit) fills(p Plan, seconds int) bool {
	each, anew := map[int]float64{}, false // told twice, where it was put right
	for _, s := range e.Shots {
		if s.Picture == nil || s.Seconds == nil || !s.changes() {
			return false
		}
		each[s.No], anew = *s.Seconds, anew || s.No > len(p.Shots) || s.No > 0 && bare(*s.Picture) != bare(p.Shots[s.No-1].Picture)
	}
	sum := 0.0
	for no, s := range each {
		if sum += s; no < 1 || no > len(each) {
			return false
		}
	}
	return anew && sum > 0 && math.Abs(sum-float64(seconds)) < 0.5
}

// hold settles which shots stay as long as they are when others need time (see
// Fit). Seconds that an edit gives to every shot are how the model shares out
// the whole, and hold for this once. Where another length is set and the shots
// do not add up to it, one that was to linger has as much more or less of it.
func (p *Plan) hold(whole, times bool) {
	none := !slices.ContainsFunc(p.Shots, func(s Shot) bool { return s.now })
	all := !slices.ContainsFunc(p.Shots, func(s Shot) bool { return !s.now })
	for i := range p.Shots {
		if s := &p.Shots[i]; s.now && s.other {
			s.Kept = !all || s.held
		}
	}
	if all := lasts(p.Shots); whole && none && all > 0 && math.Abs(all-float64(p.Duration)) > 0.1 {
		if !times {
			p.FixedTimes = false
		}
		for i := range p.Shots {
			if s := &p.Shots[i]; s.Kept {
				s.Seconds *= float64(p.Duration) / all
			}
		}
	}
}

func (s ShotEdit) on(shot Shot) Shot {
	if s.Seconds != nil {
		shot.now, shot.other = *s.Seconds > 0, *s.Seconds != shot.Seconds
		if shot.Seconds = max(0, *s.Seconds); !shot.now {
			shot.Kept = false
		}
	} else if s.Lines != nil { // it takes as long as they do
		shot.Kept = false
	}
	if shot.held = s.Hold && shot.Seconds > 0; shot.held {
		shot.Kept = true
	}
	if s.Picture != nil {
		shot.Picture = *s.Picture
	}
	if s.Camera != nil {
		shot.Camera = *s.Camera
	}
	if s.Lines != nil {
		shot.Lines = *s.Lines
	}
	return shot
}

// asLong is how long its shots run, in whole seconds.
func (p Plan) asLong() int { return int(math.Round(lasts(p.Shots))) }

// changes: the plan puts something else into a video that there is.
func (p Plan) changes() bool { return p.Original != nil && p.Original.Use == "change" }
