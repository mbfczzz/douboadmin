package vision

import (
	"doubo/server/internal/core"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// A watched video is paid for and waited for, so its breakdown is read as far
// as it can be: a time written "00:03", a list where a word was asked for.

type looseBreakdown struct {
	Subjects                               []looseSubject
	Summary, Hook, Structure, Style, Music word
	SellingPoints                          words
	Shots                                  []looseShot
}

type looseSubject struct{ Name, Kind, Look, When word }

type looseShot struct {
	Start, End                             seconds
	Scene, Action, Camera, Speech, Caption word
}

// words is a list of them, or one.
type words []string

func (w *words) UnmarshalJSON(data []byte) error {
	*w = nil
	var any any
	_ = json.Unmarshal(data, &any)
	list, ok := any.([]interface{})
	if !ok {
		list = []interface{}{any}
	}
	for _, one := range list {
		switch v := one.(type) {
		case nil, map[string]interface{}:
		default:
			if s := strings.TrimSpace(fmt.Sprint(v)); s != "" {
				*w = append(*w, s)
			}
		}
	}
	return nil
}

// word is one, or a list of them put together.
type word string

func (w *word) UnmarshalJSON(data []byte) error {
	var list words
	_ = list.UnmarshalJSON(data)
	*w = word(strings.Join(list, "；"))
	return nil
}

func readBreakdown(text string) (b Breakdown, ok bool) {
	var in looseBreakdown
	if data := core.LooseJSON(text); data == nil || json.Unmarshal(data, &in) != nil {
		return b, false
	}
	b = Breakdown{Summary: string(in.Summary), Hook: string(in.Hook), Structure: string(in.Structure), Style: string(in.Style), Music: string(in.Music), SellingPoints: in.SellingPoints}
	for _, s := range in.Subjects {
		b.Subjects = append(b.Subjects, Subject{Name: string(s.Name), Kind: string(s.Kind), Look: string(s.Look), When: string(s.When)})
	}
	for _, s := range in.Shots {
		b.Shots = append(b.Shots, Shot{Start: float64(s.Start), End: float64(s.End), Scene: string(s.Scene), Action: string(s.Action),
			Camera: string(s.Camera), Speech: string(s.Speech), Caption: string(s.Caption)})
	}
	return b, true
}

// Unreadable is an answer on a video that is no breakdown: whoever only wants
// to be told of the video can still read it.
type Unreadable struct{ Answer, Reason string }

func (e *Unreadable) Error() string { return e.Reason }

// ends is how an answer begins and ends, for the log.
func ends(text string) string {
	r := []rune(text)
	if len(r) <= 240 {
		return text
	}
	return string(r[:120]) + " … " + string(r[len(r)-120:])
}

// brokenAt is what stands around the place where an answer is no JSON any more,
// for the log: both its ends may look well.
func brokenAt(text string) string {
	from := max(strings.IndexByte(text, '{'), 0)
	var wrong *json.SyntaxError
	if !errors.As(json.Unmarshal([]byte(text[from:]), &map[string]any{}), &wrong) {
		return ""
	}
	at := from + int(wrong.Offset)
	return strings.ToValidUTF8(text[max(0, at-150):min(len(text), at+90)], "")
}
