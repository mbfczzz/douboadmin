package core

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// FirstClip is a reply that plans several films at once ("分两条拍", "上下集").
// One card is shown, the last plan's: so that it is the first film's, that goes
// last, the others staying before it for the turn that asks for them. The same
// film planned twice is one that was written better the second time.
func FirstClip(reply string) string {
	var at [][]int
	var titles []string
	for _, b := range planFence.FindAllStringSubmatchIndex(reply, -1) {
		var p struct{ Title, Kind, Prompt string }
		var part struct{ Part json.RawMessage }
		body := []byte(reply[b[4]:b[5]])
		if json.Unmarshal(body, &p) != nil || p.Prompt == "" || p.Kind == "image" || p.Kind == "图片" {
			continue
		}
		title := strings.TrimSpace(p.Title)
		if _ = json.Unmarshal(body, &part); title == "" || part.Part != nil || slices.Contains(titles, title) {
			return reply
		}
		at, titles = append(at, b), append(titles, title)
	}
	n := len(at)
	if n < 2 || n > 9 {
		return reply
	}
	var out strings.Builder
	done := 0
	for i, b := range at {
		next := at[(i+1)%n]
		out.WriteString(reply[done:b[0]] + reply[next[0]:next[1]])
		done = b[1]
	}
	said, tail := CutNext(out.String() + reply[done:])
	said += fmt.Sprintf("\n\n一共 %d 条，先给你第 1 条「%s」的方案。第 2 条「%s」也写好了，要的时候说一声「出第 2 条」。", n, titles[0], titles[1])
	return WithNext(said+tail, "出第 2 条")
}
