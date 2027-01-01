package director

import (
	"encoding/json"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// reader has the values of a call in the shape of its schema. What it cannot
// read, and a name inside that no field has, goes to lost by its path, if there
// is a text in it: the model is told, for else the user reads that it was done.
type reader struct{ lost []string }

func (r *reader) leaves(path string, v any) {
	said := slices.ContainsFunc(texts(v), func(s string) bool { return bare(s) != "" })
	if path = strings.Trim(path, "."); said && !slices.Contains(r.lost, path) {
		r.lost = append(r.lost, path)
	}
}

// coerced is a value in the shape that its schema has for it, nil for none.
func (r *reader) coerced(v any, schema object, path string) any {
	if text, ok := v.(string); ok && schema["type"] != "string" {
		var inside any
		if s := strings.TrimSpace(text); strings.HasPrefix(s, "{") || strings.HasPrefix(s, "[") {
			if json.Unmarshal([]byte(s), &inside) == nil {
				v = inside
			}
		}
	}
	switch schema["type"] {
	case "object":
		return r.fields(v, schema, path)
	case "array":
		list, ok := v.([]any)
		if !ok {
			list = []any{v}
		}
		out := []any{}
		for _, one := range list {
			if one = r.coerced(one, schema["items"].(object), path); one != nil && one != "" {
				out = append(out, one)
			}
		}
		return out
	case "integer", "number":
		n, ok := v.(float64)
		if text, is := v.(string); is {
			text = narrow(text)
			f, err := strconv.ParseFloat(number.FindString(text), 64)
			if m := minutes.FindStringSubmatch(text); m != nil { // 1分30秒
				more, _ := strconv.ParseFloat(m[1], 64)
				f = f*60 + more
			}
			if n, ok = f, err == nil; !ok && inHan.MatchString(strings.TrimSpace(text)) { // 三十秒; not 自动, nor 与原片一致
				r.leaves(path, text)
			}
		}
		if !ok {
			return nil // 自动, 不限: as if it was left out
		}
		if schema["type"] == "integer" {
			return math.Round(n)
		}
		return n
	case "boolean":
		if text, is := v.(string); is {
			return text == "true" || text == "是"
		}
		if _, is := v.(bool); !is {
			return nil
		}
		return v
	}
	return r.text(v, schema, path)
}

// minutes are those of a length, and inHan a number in words.
var (
	minutes = regexp.MustCompile(`^\s*[0-9]+(?:\.[0-9]+)?\s*分钟?\s*(?:([0-9]+)\s*秒)?$`)
	inHan   = regexp.MustCompile(`^(?:约|大约)?[一二三四五六七八九十两半百]+(?:秒|分|$)`)
)

// called are names that models give to a field inside a shot, a line or a role,
// with the fields that may be meant.
var called = map[string][]string{
	"duration": {"seconds"}, "scene": {"picture"}, "visual": {"picture"}, "description": {"picture", "look"}, "content": {"text", "picture"}, "index": {"no"}, "number": {"no"}, "op": {"do"}, "action": {"do"},
	"dialogue": {"text", "lines"}, "dialog": {"text", "lines"}, "line": {"text", "lines"}, "words": {"text"}, "speaker": {"who"}, "character": {"who", "name"}, "role": {"who", "name"}, "tone": {"how"}, "emotion": {"how"},
	"image": {"files"}, "images": {"files"}, "file": {"files"}, "appearance": {"look"},
}

// fields are those of an object. A line or a role that is a plain text is one
// where its parts can be told: 男主：这里有人吗？
func (r *reader) fields(v any, schema object, path string) any {
	known, _ := schema["properties"].(object)
	if text, is := v.(string); is {
		who, words, cut := strings.Cut(strings.Replace(text, ":", "：", 1), "：")
		switch {
		case known["who"] != nil && known["text"] != nil && cut && len([]rune(who)) <= 12 && bare(words) != "":
			v = map[string]any{"who": who, "text": words}
		case known["name"] != nil && known["files"] != nil && !cut && len([]rune(text)) <= 12:
			v = map[string]any{"name": text}
		}
	}
	fields, ok := v.(map[string]any)
	if !ok {
		r.leaves(path, v)
		return nil
	}
	for name, value := range fields { // by another name that says the same
		if known[name] != nil {
			continue
		}
		if i := slices.IndexFunc(called[name], func(as string) bool { return known[as] != nil && fields[as] == nil }); i >= 0 {
			fields[called[name][i]] = value
			delete(fields, name)
		}
	}
	for name, value := range fields {
		if value == nil {
			continue // left out; an edit clears a field so
		}
		if of, ok := known[name].(object); ok {
			fields[name] = r.coerced(value, of, path+"."+name)
		} else if name != "nth" && path != "" && path != ".set" { // those of the call itself and of set are looked at elsewhere
			r.leaves(path+"."+name, value)
		}
	}
	return fields
}

// text is a text, or the choice that one stands for.
func (r *reader) text(v any, schema object, path string) any {
	switch v := v.(type) {
	case string:
		of, ok := schema["enum"].([]string)
		if !ok {
			return v
		}
		if one, ok := chosen(v, of); ok {
			return one
		} else if v != "" && (slices.Contains(of, "remove") || slices.Contains(of, "reference")) {
			return v // what is to be done: refused by its name
		} else if slices.Contains(of, "画外音") && bare(v) != "" && !strings.Contains(v, "出镜") && !strings.Contains(v, "画面") {
			return "画外音" // 旁白（女声）, voiceover: whatever it is, no lips move to it
		}
		return nil // the others may be left out
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case []any: // several sentences as a list
		parts := []string{}
		for _, one := range v {
			if text, ok := one.(string); ok {
				parts = append(parts, strings.TrimRight(text, "。；"))
			} else {
				r.leaves(path, one)
			}
		}
		return strings.Join(parts, "；")
	}
	r.leaves(path, v)
	return nil
}
