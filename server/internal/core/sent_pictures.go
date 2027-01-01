package core

import (
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// People count the pictures they send ("图一是女主，图二是男主"), while the project
// numbers on, and the app writes that under each: 图片14. So 图一 is the first of
// those sent, unless a message means what stands under them.

// SentPictures is the pictures that a user counts, and how.
type SentPictures struct {
	Files  []string          `json:",omitempty"` // by ID, in order
	Called map[string]string `json:",omitempty"` // what each of them is called, once they are counted
	Plain  bool              `json:",omitempty"` // 图片1 is the first of them as well
	Last   bool              `json:",omitempty"` // none was made since: "第一张" is one of them
	now    bool              // they are of this message
}

// pictureCall is a picture as a message calls it, plain in the app's own way.
type pictureCall struct {
	n     int
	word  string
	plain bool
}

func (c pictureCall) label() string { return "图片" + strconv.Itoa(c.n) }

var (
	// severalOf is more of them under one word ("图片1和2").
	severalOf = regexp.MustCompile(`([@＠]?\s*` + photoWord + `)(\s*(?:[0-9]+|[一二三四五六七八九十]+))((?:\s*[和、与跟及]\s*(?:[0-9]+|[一二三四五六七八九十]+))+)`)
	oneOf     = regexp.MustCompile(`([和、与跟及]\s*)([0-9一二三四五六七八九十]+)`)
	// otherWord goes on with another word than a number ("图一样", "图一个乐").
	otherWord = regexp.MustCompile(`^\s*(?:[样致张个种些点边直起般共乐时次条段套组份幅秒分百千万维]|[0-9])`)
	// besideIt points at what a message sends ("穿这件衣服", "背景用这张图").
	besideIt = regexp.MustCompile(`[这那](?:[件套款条双顶只幅]|[张个](?:图|照片|人|女|男|背景|产品|商品))|(?:照片|图片?)[里中上]的`)
)

// eachCall rewrites the pictures that a text calls by a number, outside of what
// is said in it.
func eachCall(text string, name func(pictureCall) string) string {
	text = severalOf.ReplaceAllStringFunc(text, func(all string) string {
		m := severalOf.FindStringSubmatch(all)
		return m[1] + m[2] + oneOf.ReplaceAllString(m[3], "${1}"+m[1]+"${2}")
	})
	return eachClause(text, func(part, _ string) string {
		return besideWords(part, func(s string) string {
			return rename(byNumber, s, func(found []string, before, after string) string {
				c := pictureCall{materialNumber(found[3], found[4]), Compact(found[2] + found[3] + found[4]), found[2] == "图片" && found[3] != ""}
				// “图一分别用作” names a picture, unlike “图一分半”.
				if found[1] != "" || found[2] == "音频" || c.n < 1 || c.n > MaxAgentAssets ||
					otherWord.MatchString(after) && !strings.HasPrefix(strings.TrimSpace(after), "分别") || found[2] == "图" && endsWithAny(before, compound...) {
					return ""
				}
				return name(c)
			})
		})
	})
}

func callsIn(text string) (calls []pictureCall) {
	eachCall(text, func(c pictureCall) string {
		calls = append(calls, c)
		return ""
	})
	return calls
}

// After is how the pictures are counted from this message on.
func (s SentPictures) After(in JobInput, names map[string]string) SentPictures {
	sent := slices.DeleteFunc(slices.Clone(in.Assets), func(id string) bool { return !strings.HasPrefix(names[id], "图片") })
	out := s.counting(in.Prompt, sent, names)
	out.Last, out.now = len(sent) > 0 || s.Last, len(sent) > 0
	return out
}

func (s SentPictures) counting(message string, sent []string, names map[string]string) SentPictures {
	calls, more := callsIn(message), slices.Concat(s.Files, sent)
	switch counts := len(s.Called) > 0; {
	case len(sent) == 0 && (counts || len(calls) == 0):
		return s.calling(calls)
	case len(calls) == 0 && counts:
		s.Files = more
		return s
	case len(calls) == 0:
		return SentPictures{Files: sent}
	}
	points := len(sent) == 1 && besideIt.MatchString(unquoted(message))
	if len(sent) == 0 { // of those before it
		sent, more = s.Files, nil
	}
	// Which way of counting has it speak of what it sends?
	speaksOf := func(files []string) (n int) {
		for _, c := range calls {
			if c.n > len(files) {
				return -1
			} else if slices.Contains(sent, files[c.n-1]) {
				n++
			}
		}
		return n
	}
	written, plain := 0, false
	for _, c := range calls {
		plain = plain || c.plain
		known := sent
		if more == nil && len(sent) == 1 { // one that came alone is "这张": a number is that of any in the project
			known = slices.Collect(maps.Keys(names))
		}
		if slices.ContainsFunc(known, func(id string) bool { return names[id] == c.label() }) {
			written++
		}
	}
	anew := speaksOf(sent)
	if points { // it speaks of another, and of this one besides
		anew = -1
	}
	switch {
	case len(s.Called) > 0 && speaksOf(more) > max(anew, written):
		return SentPictures{Files: more, Called: s.Called, Plain: s.Plain || plain}.calling(calls)
	case anew > written:
		return SentPictures{Files: sent, Plain: plain}.calling(calls)
	case len(s.Called) > 0:
		if more != nil {
			s.Files = more
		}
		return s.calling(calls)
	}
	return SentPictures{}
}

// file is the one that a call is of, "" for the one with that number under it.
func (s SentPictures) file(c pictureCall) string {
	if c.n > len(s.Files) || c.plain && !s.Plain {
		return ""
	}
	return s.Files[c.n-1]
}

func (s SentPictures) calling(calls []pictureCall) SentPictures {
	called := maps.Clone(s.Called)
	for _, c := range calls {
		if id := s.file(c); id != "" {
			if called == nil {
				called = map[string]string{}
			}
			called[id] = c.word
		}
	}
	s.Called = called
	return s
}

// Named is a message with the pictures it counts by their labels in the
// project ("图一是女主": "@图片14是女主").
func (s SentPictures) Named(message string, names map[string]string) string {
	other := false
	is := func(n int, id string) string {
		if names[id] == "" {
			return ""
		}
		other = other || names[id] != "图片"+strconv.Itoa(n)
		return "@" + names[id]
	}
	text := message
	if len(s.Called) > 0 {
		text = eachCall(text, func(c pictureCall) string { return is(c.n, s.file(c)) })
	}
	if s.Last && !s.now && len(s.Files) > 1 { // beside one alone, "第一张" is the first of the project
		text = eachClause(text, func(part, _ string) string {
			return besideWords(part, func(t string) string {
				return rename(byPlace, t, func(found []string, _, after string) string {
					n := materialNumber(found[1], found[2])
					if n < 1 || n > len(s.Files) || found[3] == "" && !nameEnds.MatchString(after) {
						return ""
					}
					return is(n, s.Files[n-1])
				})
			})
		})
	}
	if !other {
		return message
	}
	return text
}
