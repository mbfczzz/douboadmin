package director

import (
	"encoding/json"
	"slices"
	"strings"
)

// A model hands over its changes in several calls, and puts a call right by
// another. Here they become the one edit that they mean.

// Then is this edit put right by a later one, which says only what is wrong
// with it. Of a shot it lays what is new over what was said before; a shot put
// in takes the place of the one that it is most like, or comes in addition.
func (e Edit) Then(later Edit) Edit {
	shots, more := slices.DeleteFunc(slices.Clone(e.Shots), func(s ShotEdit) bool {
		return s.Do == "remove" && slices.ContainsFunc(later.Shots, func(again ShotEdit) bool { return again.No == s.No && again.changes() })
	}), []ShotEdit{}
	right := map[int]bool{} // those put right already
	for _, s := range later.Shots {
		at := -1
		if s.changes() {
			at = slices.IndexFunc(shots, func(was ShotEdit) bool { return was.No == s.No && was.changes() })
		} else if most := 0.49; s.Do == "insert_after" {
			for i, was := range shots {
				if like := was.like(s); was.No == s.No && was.Do == s.Do && !right[i] && like > most {
					at, most = i, like
				}
			}
		}
		if at < 0 {
			more = append(more, s)
			continue
		}
		shots[at], right[at] = shots[at].under(s), true
	}
	was := e.Set["original"]
	e.Shots, later.Shots = shots, more
	out := e.And(later)
	if given := later.Set["original"]; was != nil && given != nil {
		out.Set["original"] = onto(was, given)
	}
	return out
}

// And is both edits in one, as a model makes them that hands over each change
// by itself.
func (e Edit) And(more Edit) Edit {
	if more.Base != 0 {
		e.Base = more.Base
	}
	set := map[string]json.RawMessage{}
	for _, from := range []map[string]json.RawMessage{e.Set, more.Set} {
		for name, value := range from {
			if was := set[name]; was != nil && name == "original" {
				value = both(was, value)
			}
			set[name] = value
		}
	}
	e.Set, e.Shots, e.Bare = set, append(slices.Clone(e.Shots), more.Shots...), e.Bare || more.Bare
	return e
}

// both is an original with what each of two calls changes of it.
func both(was, more json.RawMessage) json.RawMessage {
	var old, now map[string]json.RawMessage
	if json.Unmarshal(was, &old) != nil || json.Unmarshal(more, &now) != nil || old == nil || now == nil {
		return more
	}
	for name, value := range now {
		var a, b []json.RawMessage
		if json.Unmarshal(old[name], &a) == nil && json.Unmarshal(value, &b) == nil && len(a) > 0 && name != "lines" {
			for _, one := range b {
				a = append(slices.DeleteFunc(a, func(r json.RawMessage) bool {
					return string(r) == string(one) || name == "swaps" && whoOf(r) == whoOf(one)
				}), one)
			}
			value = raw(a)
		}
		old[name] = value
	}
	return raw(old)
}

func whoOf(swap json.RawMessage) string {
	var s Swap
	_ = json.Unmarshal(swap, &s)
	return s.Who
}

// under is this change with what a later one says laid over it.
func (s ShotEdit) under(later ShotEdit) ShotEdit {
	if s.Hold = s.Hold || later.Hold; later.Seconds != nil && *later.Seconds <= 0 { // taken back
		s.Seconds, s.Hold = nil, false
	} else if later.Seconds != nil || later.Lines != nil { // those given before were for other words
		s.Seconds = later.Seconds
	}
	if later.Picture != nil {
		s.Picture = later.Picture
	}
	if later.Camera != nil {
		s.Camera = later.Camera
	}
	if later.Lines != nil {
		s.Lines = later.Lines
	}
	return s
}

// like is how much a shot that was put in is the one put in now: by its words
// or its picture; one without a picture is what is being put right.
func (s ShotEdit) like(now ShotEdit) float64 {
	words := func(s ShotEdit) (all []rune) {
		if s.Lines != nil {
			for _, l := range *s.Lines {
				all = append(all, []rune(bare(l.Text))...)
			}
		}
		return all
	}
	best := 0.0
	if a, b := words(s), words(now); len(a)+len(b) > 0 {
		best = alike(a, b)
	}
	if s.Picture == nil || strings.TrimSpace(*s.Picture) == "" {
		return max(best, 0.5)
	} else if now.Picture != nil {
		best = max(best, alike([]rune(bare(*s.Picture)), []rune(bare(*now.Picture))))
	}
	return best
}

// Fits is the edit without what that plan has no place for. That was told of,
// and must not stand in the way of what puts it right.
func (e Edit) Fits(p Plan) Edit {
	set := map[string]json.RawMessage{}
	for name, value := range e.Set {
		if slices.Contains(planFields, name) {
			set[name] = value
		}
	}
	e.Set = set
	e.Shots = slices.DeleteFunc(slices.Clone(e.Shots), func(s ShotEdit) bool {
		return len(p.Shots) > 0 && (s.No < 0 || s.No > len(p.Shots) || s.No == 0 && s.Do != "insert_after") || !s.changes() && s.Do != "insert_after" && s.Do != "remove"
	})
	return e
}

// Without names what this edit has and a later one has not, and counts all that
// it has.
func (e Edit) Without(later Edit) (gone []string, all int) {
	for name := range e.Set {
		if name == "asks" || name == "title" {
			continue
		}
		if all++; later.Set[name] == nil {
			gone = append(gone, name)
		}
	}
	slices.Sort(gone)
	left := slices.Clone(later.Shots)
	for _, s := range e.Shots {
		all++
		i := slices.IndexFunc(left, func(now ShotEdit) bool {
			return now.No == s.No && (now.changes() && s.changes() || now.Do == s.Do && (s.Do != "insert_after" || s.like(now) > 0.49))
		})
		if i >= 0 {
			left = slices.Delete(left, i, i+1)
		} else if s.Do == "insert_after" {
			gone = append(gone, "新加在第 "+itoa(s.No)+" 镜后面的镜头")
		} else {
			gone = append(gone, "第 "+itoa(s.No)+" 镜")
		}
	}
	return gone, all
}
