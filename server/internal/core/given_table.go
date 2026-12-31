package core

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
)

// A script copied out of a table: its cells part at tabs, or at the bars that a
// chat app writes them with, and one column has the lines.

var (
	// linesColumn heads that column, with other sounds in it or without.
	linesColumn = regexp.MustCompile(`^\s*(?:台词|口播|对白|对话|旁白|文案)(?:内容|文案|[（(][^）)]*[）)])?\s*(?P<too>[/&、和与／]\s*[\p{Han}]{2,4})?\s*$`)
	// cellRow is one line of a cell, with who says it and in what way.
	cellRow = regexp.MustCompile(`^\s*(?:(?P<by>[\p{Han}A-Za-z0-9]{1,10}?)(?:小声|大声|边走边说|[内]?心?独白|说|喊|问)?\s*[：:])?\s*(?P<words>[^\n]*?)\s*(?P<how>[（(][^）)]{1,16}[）)])?\s*$`)
	// cellVoice is a line of nobody seen, by what its label says of it ("【内心独白，低沉
	// 小声】他终于来了").
	cellVoice = regexp.MustCompile(`^\s*【\s*(?P<by>[^】，,]{0,6}(?:独白|旁白|画外音|心声))(?P<how>[，,][^】]{1,10})?\s*】\s*(?P<words>.+?)\s*$`)
	// cellTurn has another speaker in the same cell ("你再说一遍？／乙：说你咋了！").
	cellTurn = regexp.MustCompile(`\s*[/／]\s*([\p{Han}A-Za-z0-9]{1,6}[：:])`)
	// whoColumn heads the one with who says them.
	whoColumn  = regexp.MustCompile(`^\s*(?:说话人?|讲话人|角色|人物|出镜(?:人物?)?|谁说)\s*$`)
	silentCell = regexp.MustCompile(`^\s*(?:无|没有|不说话|静音)`)
	barredRow  = regexp.MustCompile(`(?m)^[ ]*\|[^\n]*\|[^\n]*\|[ ]*$`)
	// nameCell is who says a line, in a cell of its own.
	nameCell = regexp.MustCompile(`(?m)^( *` + rowName + `)\t+ *`)
)

// inCells is a message with the cells of a copied table apart, its lines in
// quotes behind who says them.
func inCells(text string) string {
	text = barredRow.ReplaceAllStringFunc(text, func(row string) string {
		cells := strings.Split(strings.Trim(strings.TrimSpace(row), "|"), "|")
		for i, cell := range cells {
			cells[i] = strings.TrimSpace(strings.ReplaceAll(cell, "*", ""))
		}
		return strings.Join(cells, "\t")
	})
	if !strings.ContainsRune(text, '\t') {
		return text
	}
	column, who, mixed := -1, -1, false
	rows := strings.Split(text, "\n")
	for i, row := range rows {
		if strings.TrimSpace(row) == "" { // the table ends
			column = -1
		}
		cells := strings.Split(row, "\t")
		if at := slices.IndexFunc(cells, linesColumn.MatchString); at >= 0 && len(cells) > 2 {
			column, who, mixed = at, slices.IndexFunc(cells, whoColumn.MatchString), named(linesColumn, cells[at])["too"] != ""
			rows[i] = ""
			continue
		}
		at := column
		if len(cells) == 1 && i > 0 && cellRow.MatchString(row) { // a cell of several rows goes on
			at = 0
		}
		if column < 0 || at >= len(cells) {
			continue
		}
		if at == column && who >= 0 && who < len(cells) {
			if by := strings.TrimSpace(cells[who]); by != "" && len([]rune(by)) < 8 && lettersIn(cells[at]) > 0 && !strings.ContainsAny(cells[at], "：:") {
				cells[at], cells[who] = by+"："+strings.TrimSpace(cells[at]), ""
			}
		}
		cells[at] = inCell(cells[at], mixed || at != column)
		rows[i] = strings.Join(cells, "\t")
	}
	return strings.ReplaceAll(nameCell.ReplaceAllString(strings.Join(rows, "\n"), "${1}："), "\t", "\n\n")
}

// inCell is one cell of that column, onlyNamed if it may have other sounds.
func inCell(cell string, onlyNamed bool) string {
	lines := strings.Split(cellTurn.ReplaceAllString(cell, "\n${1}"), "\n")
	for i, line := range lines {
		it := named(cellRow, line)
		if voice := named(cellVoice, line); voice != nil {
			if it = voice; it["how"] != "" {
				it["how"] = "（" + strings.TrimLeft(it["how"], "，,") + "）"
			}
		}
		if lettersIn(it["words"]) < 2 || silentCell.MatchString(line) || it["by"] == "" && onlyNamed || dialogueQuote.MatchString(it["words"]) && !quotesOther(it["words"]) {
			continue
		}
		lines[i] = cmp.Or(it["by"], "台词") + "：“" + inQuotes(it["words"]) + "”" + it["how"]
	}
	return strings.Join(lines, "\n")
}

// quotesOther: a line has a word of somebody's in it and goes on ("孩子说“我会了”，下次照
// 样错"), it is not told in quotes itself.
func quotesOther(words string) bool {
	quotes := dialogueQuote.FindAllStringIndex(words, -1)
	after := strings.TrimSpace(words[quotes[len(quotes)-1][1]:])
	return lettersIn(unquoted(words))*2 > lettersIn(words) && lettersIn(after) > 3 && !strings.HasPrefix(after, "（") && !meanwhile.MatchString(strings.TrimLeft(after, "，,。 "))
}
