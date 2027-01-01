package director

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
)

// ofFilms are the fields that only a film made anew has a use for, and
// ofLength those on how long and how large one is.
var (
	ofFilms  = []string{"rules", "cast", "scene", "style", "light", "color", "camera", "sound", "captions", "captions_look"}
	ofLength = []string{"ratio", "duration", "fixed_total", "fixed_times", "series"}
)

// planFields are those an edit may set.
var planFields = []string{"asks", "kind", "title", "duration", "fixed_total", "fixed_times", "ratio", "resolution", "original", "cast", "rules", "captions", "captions_look",
	"scene", "style", "light", "color", "camera", "sound", "picture", "series"}

// fields are those of the plan with the edit's in their place, and the names
// that no field has. Those that the plan had as another kind of work go.
func (e Edit) fields(p Plan) (fields map[string]json.RawMessage, unknown []string) {
	_ = json.Unmarshal(raw(p), &fields)
	kind := p.Kind
	for name, value := range e.Set {
		if !slices.Contains(planFields, name) {
			unknown = append(unknown, name)
			continue
		}
		if name == "original" {
			value = onto(fields[name], value)
		}
		fields[name] = value
	}
	if now := strings.Trim(string(e.Set["captions"]), `"`); e.Set["captions"] != nil && (now == "" || now == "none" || now == "null") && e.Set["captions_look"] == nil {
		delete(fields, "captions_look") // "字幕不要了": how they were to look goes with them
	}
	drop := func(names ...string) {
		for _, name := range names {
			if e.Set[name] == nil {
				delete(fields, name)
			}
		}
	}
	if _ = json.Unmarshal(fields["kind"], &kind); kind != p.Kind {
		if drop("resolution", "picture"); kind == "image" { // 720p is no size for a picture, and nothing is heard in it
			if drop("original"); e.Set["cast"] == nil {
				fields["cast"] = raw(slices.DeleteFunc(slices.Clone(p.Cast), func(r Role) bool {
					return len(r.Files) > 0 && !slices.ContainsFunc(r.Files, func(n string) bool { return strings.HasPrefix(n, "图片") })
				}))
			}
		}
	}
	var original *Original
	if _ = json.Unmarshal(fields["original"], &original); original != nil && original.Use == "change" && !p.changes() {
		drop(ofLength...) // those of the film before
		drop(ofFilms...)
	}
	slices.Sort(unknown)
	return fields, unknown
}

// ofFilm are the fields that the edit sets and a picture does not have.
func (e Edit) ofFilm() (out []string) {
	for _, name := range []string{"duration", "fixed_total", "fixed_times", "camera", "sound", "series"} {
		if v := string(e.Set[name]); v != "" && v != "null" && v != "false" && v != `""` && v != "0" {
			out = append(out, name)
		}
	}
	if slices.ContainsFunc(e.Shots, func(s ShotEdit) bool { return s.Do != "remove" }) { // a film that becomes a picture loses them
		out = append(out, "shots")
	}
	return out
}

// onto is an original with what is given of it changed. One that is given whole
// (which video, and what becomes of it) takes the place of the one before.
func onto(was, given json.RawMessage) json.RawMessage {
	var old, now map[string]json.RawMessage
	if json.Unmarshal(was, &old) != nil || json.Unmarshal(given, &now) != nil || old == nil || now == nil || now["video"] != nil && now["use"] != nil {
		return given
	}
	if now["use"] != nil && string(now["use"]) != string(old["use"]) { // it is taken for something else: only which one it is holds
		old = map[string]json.RawMessage{"video": old["video"]}
	}
	for name, value := range now {
		old[name] = value
	}
	return raw(old)
}

// Shown is the plan as the model reads it, with the number of each shot and of
// each line of the whole film to name it by ("第3句" is often in the fourth shot).
func (p Plan) Shown() string {
	type line struct {
		Nth int `json:"nth"`
		Line
	}
	type numbered struct {
		No int `json:"no"`
		Shot
		Lines []line `json:"lines,omitempty"`
	}
	shots, nth := []numbered{}, 0
	for i, s := range p.Shots {
		s.Kept = false // ours to know
		one := numbered{No: i + 1, Shot: s}
		for _, l := range s.Lines {
			nth++
			one.Lines = append(one.Lines, line{nth, l})
		}
		shots = append(shots, one)
	}
	p.Work = 0
	out := struct {
		Plan
		Shots []numbered `json:"shots,omitempty"`
	}{p, shots}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(out)
	return strings.TrimSpace(b.String())
}
