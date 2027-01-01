package director

import (
	"fmt"
	"slices"
	"strings"
)

// Numbered is a message of several rows with each row numbered, for the model
// to say of every one what becomes of it, and those rows. A message of one or
// two is left as it is.
func Numbered(message string) (string, []string) {
	rows, out := []string{}, []string{}
	for _, row := range strings.Split(message, "\n") {
		if row = strings.TrimSpace(row); row != "" {
			rows = append(rows, row)
			out = append(out, "["+itoa(len(rows))+"] "+row)
		}
	}
	if len(rows) < 3 {
		return message, nil
	}
	return strings.Join(out, "\n"), rows
}

// rows: where this message is a script (some of it is spoken in the plan),
// every row of it is spoken, or said not to be. In an edit, which takes only
// what it changes out of the message, that begins with the first row it uses.
func (f Facts) rows(p Plan, not []int, whole bool) []Problem {
	lines, names, seen := []string{}, p.names(), []string{}
	for _, l := range p.Lines() {
		if w := bare(l.Text); w != "" {
			lines = append(lines, w)
		}
	}
	for _, s := range p.Shots {
		seen = append(seen, bare(s.Picture+s.Camera))
	}
	longest := func(a, b string) int { return len(b) - len(a) } // "好" is in many a line
	slices.SortStableFunc(lines, longest)
	slices.SortStableFunc(names, longest)
	used, left, times, spoken := 0, []string{}, map[string]int{}, false // by somebody of the plan
	for _, l := range lines {
		times[l]++
	}
	own, later := map[string]bool{}, "" // what the videos after this one say stands in their stories
	for _, row := range f.Rows {
		own[bare(script(row, names).words)] = true
	}
	if p.Series != nil {
		for _, one := range p.Series.Parts {
			later += bare(one.Story) + "|"
		}
	}
	for i, row := range f.Rows {
		one := script(row, names)
		words, named := bare(one.words), one.colon || one.heads
		// What another row says by itself is not said of this one: 写完了 is in 写完了吗.
		mine := slices.DeleteFunc(slices.Clone(lines), func(l string) bool { return own[l] && l != words })
		_, hit := unsaid(row, mine)
		if !hit {
			_, hit = unsaid(cue.ReplaceAllString(row, ""), mine)
		}
		if hit {
			used++
		}
		if slices.Contains(not, i+1) || !hit && (len([]rune(words)) > 1 && strings.Contains(later, words) || one.who != "" && strings.Contains(later, one.who+words)) {
			continue
		}
		if !hit {
			// Nothing is spoken of one that announces others, or only says which picture is who.
			who := bare(cue.ReplaceAllString(strings.TrimRight(row, "：: "), "")) // a speaker in a row of their own
			if (whole || used > 0 && named) && !slices.Contains(names, who) && !one.heads && !((one.who == "" || len([]rune(words)) < 4) && label.MatchString(row)) {
				left = append(left, fmt.Sprintf("第 %d 行「%s」", i+1, clip(row, 40)))
				spoken = spoken || slices.Contains(names, one.who)
			}
			continue
		}
		if times[words] > 0 { // as often as it is written
			if times[words]--; times[words] == 0 {
				times[words] = -1
			}
		} else if times[words] < 0 {
			left = append(left, fmt.Sprintf("第 %d 行「%s」（前面说过同样的话，这里还要再说一次）", i+1, clip(row, 40)))
			continue
		}
		// What is left of it once it is spoken: who else speaks, and what they do.
		over, _ := unsaid(one.words, mine)
		for _, n := range names {
			over = strings.ReplaceAll(over, n, "")
		}
		over = strings.ReplaceAll(over, "|", "")
		if n := len([]rune(over)); named && n >= 4 && !strings.ContainsAny(one.words, "“「\"") &&
			!slices.ContainsFunc(seen, func(s string) bool { return common([]rune(over), []rune(s))*10 >= n*7 }) {
			left = append(left, fmt.Sprintf("第 %d 行「%s」只用了一部分", i+1, clip(row, 40)))
		}
	}
	if used == 0 || !whole && used < 2 && !spoken || len(left) == 0 {
		return nil
	}
	return []Problem{{Kind: "rows", Text: "用户这条消息里有几行没有着落：" + strings.Join(left, "；") + "。是要说出来的话就加进对应的镜头；是画面说明、要求或备注，就把行号写进 not_spoken，并确认画面里做到了。"}}
}

// unsaid is a row without the lines that are spoken of it, and whether there
// are any. A line may run on over several rows.
func unsaid(row string, lines []string) (rest string, hit bool) {
	rest = bare(row)
	for _, l := range lines {
		if strings.Contains(rest, l) {
			rest, hit = strings.Replace(rest, l, "|", 1), true
		} else if len([]rune(rest)) >= 4 && !hit && strings.Contains(l, rest) {
			return "", true
		}
	}
	return rest, hit
}
