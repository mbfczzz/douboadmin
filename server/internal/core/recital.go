package core

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// A greeting pasted as a complete text, without a "台词" label. Requiring
// multiple lines, a greeting and a clean start/end keeps directions and
// short additions on the usual revision path.
var (
	wishCopy    = regexp.MustCompile(`新年|新春|元旦|春节|除夕|生日|节日|祝福|祝你|愿你|愿大家|愿我们|祝大家|祝您|恭祝|拜年|万事如意|岁岁平安`)
	copyChange  = regexp.MustCompile(`口播|旁白|台词|歌词|字幕|镜头|视频|换成|改为|改成|加一|加上|保留|不要改|生成|帮我|请把|提示词|参考图|图[一二三1-9]`)
	recitalLead = regexp.MustCompile(`^(?:祝愿?|愿|希望|恭祝)(?:我们|大家|你们|各位|[你您他她])|^(?:不管|无论|即使|不论|记得|也有)`)
)

func standaloneCopy(message string) Given {
	if strings.Count(message, "\n") < 2 || !wishCopy.MatchString(message) || strings.ContainsAny(message, "@＠：:？?") ||
		copyChange.MatchString(message) || timeLabel.MatchString(message) || onTheirs.MatchString(message) || lettersIn(message) < 24 {
		return Given{}
	}
	var lines []GivenLine
	for _, row := range strings.Split(plainText(message), "\n") {
		row = strings.TrimSpace(row)
		if lettersIn(row) == 0 {
			continue
		}
		if toldUs.MatchString(row) || directs(row) || strings.ContainsAny(row, quoteMarks) {
			return Given{}
		}
		lines = append(lines, GivenLine{Words: row})
	}
	if len(lines) < 3 || len(lines) > 100 || lettersIn(message) > 3000 {
		return Given{}
	}
	return Given{Lines: lines, Recital: true, Exact: true, All: true}
}

// Some replies number every shot but omit the colon. Treat that as a
// heading only when the numbers and the preview rows agree throughout.
func recitalHeadings(p facePlan) string {
	h := shotName.FindAllStringSubmatchIndex(p.Prompt, -1)
	if len(h) < 2 || len(h) != len(p.Shots) || len(sceneHeading.FindAllString(p.Prompt, 1)) > 0 {
		return p.Prompt
	}
	var changes []edit
	for i, pair := range h {
		if sub(p.Prompt, pair, 1) != strconv.Itoa(i+1) || !startsWithAny(p.Prompt[pair[1]:], "她", "他", "人物", "主角", "女主", "男主") {
			return p.Prompt
		}
		changes = append(changes, edit{pair[1], pair[1], "："})
	}
	return withEdits(p.Prompt, changes)
}

// Read the new copy once, in order. Use punctuation to split a longer
// line across extra shots and combine adjacent lines if there are fewer.
func (g Given) recital(prompt string, rows []planShot) (string, map[int]string) {
	at := mouths(prompt)
	if len(g.Lines) == 0 || len(at) == 0 || len(at) > maxRows || len(at) != len(rows) || len(videoMentions(prompt)) > 0 {
		return prompt, nil
	}
	for i, m := range at {
		if m.blank || narrators.MatchString(m.by) || !mayBe(m.by, at[0].by) || m.shot != i && m.shot != 0 {
			return prompt, nil
		}
	}
	words := make([]string, len(g.Lines))
	for i, l := range g.Lines {
		words[i] = l.Words
	}
	for len(words) < len(at) {
		row, cut, best := -1, 0, 1
		for i, w := range words {
			for j, r := range w {
				if strings.ContainsRune("，,。！!；;、", r) {
					end := j + len(string(r))
					if n := min(lettersIn(w[:j]), lettersIn(w[end:])); n > best {
						row, cut, best = i, end, n
					}
				}
			}
		}
		if row < 0 {
			// A short lead-in can flow across the cut, without repeating a
			// previous sentence to occupy an extra shot.
			for i, w := range words {
				if lead := recitalLead.FindString(w); lead != "" && lettersIn(w[len(lead):]) >= 3 {
					row, cut = i, len(lead)
					break
				}
			}
			if row < 0 {
				break
			}
		}
		w := words[row]
		words = slices.Replace(words, row, row+1, w[:cut], w[cut:])
	}
	for len(words) > len(at) {
		shortest := 0
		for i := 1; i+1 < len(words); i++ {
			if lettersIn(words[i]+words[i+1]) < lettersIn(words[shortest]+words[shortest+1]) {
				shortest = i
			}
		}
		words = slices.Replace(words, shortest, shortest+2, saidOn(words[shortest], words[shortest+1]))
	}
	var edits []edit
	lines := map[int]string{}
	for i, m := range at {
		if i >= len(words) {
			// Keep the closing gesture, not an invented repeat.
			lines[i] = ""
			edits = append(edits, silenced(prompt, m))
			continue
		}
		lines[i] = inQuotes(words[i])
		edits = append(edits, edit{m.from, m.to, lines[i]})
	}
	return withEdits(prompt, edits), lines
}
