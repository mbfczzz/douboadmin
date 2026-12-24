package core

import (
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// A long drama is made part by part in one project: every part is a plan
// the user confirms, and starts from the last picture of the part before.
// Its outline goes on each part's plan, so the card shows it and the
// project's memory can be rebuilt from the jobs alone.
type Film struct {
	Title string     `json:"title,omitempty"`
	Cast  []FilmRole `json:"cast,omitempty"`
	Parts []FilmPart `json:"parts"`
}

type FilmRole struct {
	Name  string `json:"name"`
	Look  string `json:"look,omitempty"`
	Voice string `json:"voice,omitempty"`
	Image string `json:"image,omitempty"` // 图片N, the picture of them
}

type FilmPart struct {
	Title   string `json:"title,omitempty"`
	Seconds int    `json:"seconds,omitempty"`
	Story   string `json:"story,omitempty"`
}

// FilmSkill is 长剧 in the skill list, for a mini-program that follows one.
const FilmSkill = "series"

const (
	MaxFilmParts = 60
	maxFilmCast  = 10
	maxPartStory = 800 // the user's own lines for a part are kept in it
)

// filmPlan is what a plan says of the drama beside its picture and sound.
type filmPlan struct {
	Part, Role, From json.RawMessage
	StartAt          json.RawMessage // a second of the part before the model chose
	Film             json.RawMessage
}

var digits = regexp.MustCompile(`[0-9]+`)

func readText(raw any, limit int) string {
	switch v := raw.(type) {
	case string:
		if r := []rune(strings.TrimSpace(v)); len(r) > limit {
			return string(r[:limit])
		}
		return strings.TrimSpace(v)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	return ""
}

func readNumber(raw any) int {
	n, _ := strconv.Atoi(digits.FindString(readText(raw, 20)))
	return n
}

// readPart is a part's number, 0 for none that can be.
func readPart(raw json.RawMessage) int {
	if n := readNumber(readRaw(raw)); n <= MaxFilmParts {
		return n
	}
	return 0
}

func readRaw(raw json.RawMessage) (v any) {
	_ = json.Unmarshal(raw, &v)
	return v
}

// readFilm takes an outline as models write it: 时长 as "30秒", a part under
// another key, the cast as plain names.
func readFilm(raw json.RawMessage) *Film {
	v, _ := readRaw(raw).(map[string]any)
	pick := func(from map[string]any, limit int, keys ...string) string {
		for _, key := range keys {
			if text := readText(from[key], limit); text != "" {
				return text
			}
		}
		return ""
	}
	list := func(raw any) (out []map[string]any) {
		items, _ := raw.([]any)
		for _, item := range items {
			if name, ok := item.(string); ok {
				item = map[string]any{"name": name, "story": name}
			}
			if fields, ok := item.(map[string]any); ok {
				out = append(out, fields)
			}
		}
		return out
	}
	f := &Film{Title: pick(v, 30, "title", "name")}
	for _, item := range list(v["cast"]) {
		name, _, _ := strings.Cut(strings.ReplaceAll(pick(item, 24, "name", "role"), "(", "（"), "（")
		role := FilmRole{Name: clipText(strings.TrimSpace(name), 12), Look: pick(item, 200, "look", "appearance"), Voice: pick(item, 100, "voice")}
		if refs := appendMaterialNames(nil, canonicalFiles(pick(item, 20, "image", "asset")), false); len(refs) > 0 && strings.HasPrefix(refs[0], "图片") {
			role.Image = refs[0]
		}
		if role.Name != "" && len(f.Cast) < maxFilmCast {
			f.Cast = append(f.Cast, role)
		}
	}
	for _, item := range list(v["parts"]) {
		part := FilmPart{Title: pick(item, 20, "title"), Story: pick(item, maxPartStory, "story", "content", "desc", "summary")}
		if part.Seconds = readNumber(item["seconds"]); part.Seconds == 0 {
			part.Seconds = readNumber(item["duration"])
		}
		if (part.Title != "" || part.Story != "") && len(f.Parts) < MaxFilmParts {
			f.Parts = append(f.Parts, part)
		}
	}
	if len(f.Parts) == 0 {
		return nil
	}
	return f
}

// after fills what a rewritten outline leaves out: what is known of people it
// keeps, and parts told as 不变 or cut short.
func (f *Film) after(old *Film) {
	if old == nil {
		return
	}
	if len(f.Cast) == 0 {
		f.Cast = slices.Clone(old.Cast)
	}
	for i := range f.Cast {
		for _, was := range old.Cast {
			if role := &f.Cast[i]; was.Name == role.Name {
				role.Look, role.Voice, role.Image = firstText(role.Look, was.Look), firstText(role.Voice, was.Voice), firstText(role.Image, was.Image)
			}
		}
	}
	for i := range f.Parts {
		p := &f.Parts[i]
		at := slices.IndexFunc(old.Parts, func(was FilmPart) bool { return was.Title != "" && was.Title == p.Title })
		if at < 0 {
			at = i
		}
		if at >= len(old.Parts) {
			continue
		}
		was := old.Parts[at]
		if cut, ok := strings.CutSuffix(p.Story, "…"); sameStory(p.Story) || ok && strings.HasPrefix(was.Story, cut) {
			p.Story = was.Story
		}
		if p.Seconds == 0 {
			p.Seconds = was.Seconds
		}
	}
}

// plainTitle is what a part of any outline may be called.
var plainTitle = regexp.MustCompile(`^(?:第?\s*[0-9一二三四五六七八九十]+\s*[段幕集]?|开场|开头|开端|发展|推进|转折|高潮|结尾|结局|尾声|收尾)$`)

var storyKept = regexp.MustCompile(`^[（(]?(?:同上|同前|不变|略|保持不变|无变化|没有变化)?[）)]?[。.]?$`)

func sameStory(story string) bool { return storyKept.MatchString(story) }

// another: an outline of a different story, not this one rewritten: under
// another title, with other people or with none of its parts. One that says
// nothing of its people has not changed them, and a part left 不变 is a part
// of the outline before, whatever else was renamed.
func (f *Film) another(old *Film) bool {
	if old == nil || f.Title == old.Title || f.leaves(old) {
		return false
	}
	return len(f.Cast) > 0 && !f.sharesCast(old) || !f.keeps(old)
}

// leaves: a part that was there is told to stay as it is.
func (f *Film) leaves(old *Film) bool {
	for i, p := range f.Parts {
		if i < len(old.Parts) && p.Story != "" && sameStory(p.Story) {
			return true
		}
	}
	return false
}

func (f *Film) sharesCast(old *Film) bool {
	return slices.ContainsFunc(f.Cast, func(r FilmRole) bool {
		return slices.ContainsFunc(old.Cast, func(was FilmRole) bool { return was.Name == r.Name })
	})
}

// keeps: some part of an outline is still in this one.
func (f *Film) keeps(old *Film) bool {
	for i, p := range f.Parts {
		if i < len(old.Parts) && p.Story != "" && sameStory(p.Story) || slices.ContainsFunc(old.Parts, func(was FilmPart) bool {
			return p.Title != "" && p.Title == was.Title && !plainTitle.MatchString(p.Title) || p.Story != "" && p.Story == was.Story
		}) {
			return true
		}
	}
	return false
}

// samePerson: someone of another drama is one of this one's people, not only
// called 女主 as well.
func (f *Film) samePerson(r FilmRole) bool {
	return slices.ContainsFunc(f.Cast, func(was FilmRole) bool {
		return was.Name == r.Name && (!plainRole.MatchString(r.Name) || r.Look == "" || r.Look == was.Look)
	})
}

func (f *Film) clone() *Film {
	if f == nil {
		return nil
	}
	return &Film{f.Title, slices.Clone(f.Cast), slices.Clone(f.Parts)}
}

func firstText(texts ...string) string {
	for _, text := range texts {
		if text != "" {
			return text
		}
	}
	return ""
}
