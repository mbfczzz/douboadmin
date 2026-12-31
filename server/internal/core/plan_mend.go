package core

import (
	"encoding/json"
	"maps"
	"regexp"
	"strings"
	"unicode"
)

// A plan whose brackets a model got wrong: closed before its last keys, a list
// without its opening, one bracket too many, words after the end, a second
// plan in the same block. What it means is still plain, so it is read as it
// was meant and written anew.

// looseKey is a key of a plan that lost the quote before it ("…。" shots":[).
var looseKey = regexp.MustCompile(`^\s*(?:kind|title|duration|ratio|resolution|prompt|shots|time|scene|asset|line|onCamera|editVideo|faceReplacement)"\s*:`)

// strayKey is one of the model's own, behind a sentence.
var strayKey = regexp.MustCompile(`^\s*[A-Za-z][A-Za-z_]{2,30}"\s*:\s*["\[{0-9tfn]`)

// looseWord is a value written without its quotes (720p, 9:16).
var looseWord = regexp.MustCompile(`^[\p{Han}A-Za-z0-9.:%@-]{1,16}$`)

type mender struct {
	rs    []rune
	at    int
	lists int  // open around what is read
	whole bool // the text ends where the plan does: what is open then is closed
}

func (m *mender) peek() rune {
	for m.at < len(m.rs) && unicode.IsSpace(m.rs[m.at]) {
		m.at++
	}
	if m.at == len(m.rs) {
		return 0
	}
	return m.rs[m.at]
}

// text reads the string that begins here.
func (m *mender) text() (s string, ok bool) {
	for i := m.at + 1; i < len(m.rs); i++ {
		if m.rs[i] == '\\' {
			i++
		} else if m.rs[i] == '"' {
			ok = json.Unmarshal([]byte(string(m.rs[m.at:i+1])), &s) == nil
			m.at = i + 1
			return s, ok
		}
	}
	return "", false
}

// key reads a string if it is one of a member.
func (m *mender) key() (string, bool) {
	from := m.at
	if m.peek() == '"' {
		if name, ok := m.text(); ok && m.peek() == ':' {
			m.at++
			return name, true
		}
	}
	m.at = from
	return "", false
}

// members reads those of an object up to its end.
func (m *mender) members(into map[string]any) bool {
	for {
		switch m.peek() {
		case 0:
			return m.whole && len(into) > 0
		case '}':
			m.at++
			return true
		case ']': // a row that was not closed, or one too many: …。"],"shots":[
			if m.lists > 0 {
				return true
			}
			m.at++
			continue
		case ',':
			m.at++
			continue
		}
		name, ok := m.key()
		if !ok {
			if empty, read := m.text(); read && empty == "" { // a member without a name: …,""}
				continue
			}
			return false
		}
		value, ok := m.value()
		if !ok {
			return false
		}
		into[name] = value
	}
}

func (m *mender) value() (any, bool) {
	switch m.peek() {
	case '{':
		m.at++
		object := map[string]any{}
		return object, m.members(object)
	case '[':
		m.at++
		m.lists++
		defer func() { m.lists-- }()
		return m.list()
	case '"':
		s, ok := m.text()
		return s, ok
	}
	from := m.at
	for m.at < len(m.rs) && !strings.ContainsRune(",}]\n", m.rs[m.at]) {
		m.at++
	}
	word := strings.TrimSpace(string(m.rs[from:m.at]))
	if json.Valid([]byte(word)) {
		return json.RawMessage(word), true
	}
	return word, looseWord.MatchString(word)
}

func (m *mender) list() (any, bool) {
	list := []any{}
	for {
		switch m.peek() {
		case 0:
			return list, m.whole
		case ']':
			m.at++
			return list, true
		case ',':
			m.at++
			continue
		case '"': // the members of one that lost its opening: …},"time":"5-10秒",…}
			from := m.at
			if _, ok := m.key(); ok {
				m.at = from
				object := map[string]any{}
				if !m.members(object) {
					return nil, false
				}
				list = append(list, object)
				continue
			}
		}
		value, ok := m.value()
		if !ok {
			return nil, false
		}
		list = append(list, value)
	}
}

// mendPlan is the plans in a broken block, and the words after them.
func mendPlan(body string, whole bool) (plans []map[string]any, words string) {
	m := mender{rs: []rune(body), whole: whole}
	for {
		var last map[string]any
		if len(plans) > 0 {
			last = plans[len(plans)-1]
		}
		switch m.peek() {
		case 0:
			return plans, ""
		case ',', '}', ']':
			m.at++
		case '{':
			m.at++
			part := map[string]any{}
			if !m.members(part) {
				return nil, ""
			}
			switch {
			case last == nil || part["prompt"] != nil && last["prompt"] != nil:
				plans = append(plans, part)
			case part["shots"] == nil && (part["scene"] != nil || part["time"] != nil): // of a list that was never opened
				shots, _ := last["shots"].([]any)
				last["shots"] = append(shots, part)
			default:
				maps.Copy(last, part)
			}
		default:
			from := m.at
			if _, ok := m.key(); !ok || last == nil {
				return plans, strings.TrimLeft(string(m.rs[from:]), "-—*#` \t\r\n")
			}
			m.at = from
			if !m.members(last) {
				return nil, ""
			}
		}
	}
}

// mendedBlock is a broken block's plans, each in one of its own, "" if they
// cannot be told.
func mendedBlock(body string, whole bool) string {
	plans, words := mendPlan(body, whole)
	var out []string
	for _, plan := range plans {
		if prompt, _ := plan["prompt"].(string); strings.TrimSpace(prompt) == "" {
			return ""
		}
		out = append(out, "```plan\n"+string(Data(plan))+"\n```")
	}
	if words = strings.TrimSpace(strings.TrimPrefix(words, "</plan>")); words != "" && len(out) > 0 {
		out = append(out, words)
	}
	return strings.Join(out, "\n\n")
}

// closedPlan ends the block of a plan that is whole but was never closed.
func closedPlan(reply string) string {
	at := strings.LastIndex(reply, "```")
	if at < 0 || strings.Count(reply, "```")%2 == 0 {
		return reply
	}
	body, ok := strings.CutPrefix(reply[at+3:], "plan")
	if !ok {
		if body, ok = strings.CutPrefix(reply[at+3:], "json"); !ok || !strings.Contains(body, `"prompt"`) {
			return reply
		}
	}
	if block := mendedBlock(repairStrings(body), false); block != "" {
		return reply[:at] + block
	}
	return reply
}
