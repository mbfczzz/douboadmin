package core

import (
	"encoding/json"
	"io"
	"strings"
	"unicode/utf8"
)

// encoding/json accepts duplicate object keys and matches struct fields
// case-insensitively. The reviewer and the app must see the same values.
// Skip optional review if the draft or patch is ambiguous.
func reviewJSON(text string) bool {
	if !utf8.ValidString(text) {
		return false
	}
	d := json.NewDecoder(strings.NewReader(text))
	d.UseNumber()
	if !reviewValue(d, 0) {
		return false
	}
	_, err := d.Token()
	return err == io.EOF
}

func reviewValue(d *json.Decoder, depth int) bool {
	token, err := d.Token()
	if err != nil || depth > 16 {
		return false
	}
	switch token {
	case json.Delim('{'):
		keys := map[string]bool{}
		for d.More() {
			key, err := d.Token()
			name, ok := key.(string)
			name = strings.ToLower(name)
			if err != nil || !ok || keys[name] || !reviewValue(d, depth+1) {
				return false
			}
			keys[name] = true
		}
	case json.Delim('['):
		for d.More() {
			if !reviewValue(d, depth+1) {
				return false
			}
		}
	default:
		s, _ := token.(string)
		return !strings.ContainsRune(s, utf8.RuneError)
	}
	_, err = d.Token()
	return err == nil
}
