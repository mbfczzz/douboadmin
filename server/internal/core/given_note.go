package core

import (
	"strconv"
	"strings"
)

// LinesNote has the model keep to the lines that a user gave, in this message
// or before it: it likes to polish them, leave some out and add its own.
func (m AgentMemory) LinesNote(message string, history []Job) string {
	const keep = "一字不改、一句不漏，不另编对白、旁白或画外音"
	given := ReadLines(message)
	changes, misses := onItsLines(message)
	m.Given = m.Given.following(message, m.Active().Prompt).again(message) // some are said another way from now on, or missed
	if m.Given.Made && m.Draft.JobID == "" && len(given.Lines) == 0 && !misses && !complains(message) && (nextFilm.MatchString(message) && ownSubject(message) || lettersIn(message) > 30) {
		return "" // of the film to come nobody has said that it has these lines
	}
	switch {
	case given.free, len(given.Lines) > 0 && len(m.Given.Lines) > 0 && changes, len(given.Lines) == 0 && (len(m.Given.Lines) == 0 || changes || !m.revises(message)):
		return ""
	case given.Within:
		return "【台词照用】用户分镜里写好的台词，照原话写进对应镜头，不改写、不漏、不重复。"
	case len(given.Lines) > 0:
		return "【台词照用】用户这次给了台词，" + given.size() + "。全片只说这些：" + keep + "，顺序不变；明显打错的字写对，真改了哪个字才告诉用户，没改就不提错字。写进 prompt 的对应镜头，写成「谁开口说：“原话”」，不写「说完这句」代替；shots 的 line 与它一致。"
	}
	note := "【台词照用】用户前面给过的台词仍要" + keep + "，" + m.Given.size() + "。" + noNewLines
	if m.Given.Within { // the rest are the plan's own
		note = "【台词照用】用户自己定过的台词，照原话留在对应镜头，不改写、不漏、不重复。"
	}
	if !m.Given.toldBefore(history) {
		note += "原话："
		for _, line := range m.Given.Lines {
			if line.By != "" {
				note += line.By + "："
			}
			note += "“" + inOneRow(line.Words) + "”"
		}
	}
	return note
}

// toldBefore: the messages the model is shown have all of these lines.
func (g Given) toldBefore(history []Job) bool {
	all := ""
	for _, j := range history {
		all += bareText(plainText(j.Input.Prompt))
	}
	for _, line := range g.Lines {
		if !strings.Contains(all, bareText(line.Words)) {
			return false
		}
	}
	return true
}

// size is how much there is to say ("共 6 句，正常语速约 32 秒说完").
func (g Given) size() string {
	letters := 0
	for _, line := range g.Lines {
		letters += lettersIn(line.Words)
	}
	return "共 " + strconv.Itoa(len(sentencesOf(g.Lines))) + " 句，正常语速约 " + strconv.Itoa(max((letters*2+6)/7, 1)) + " 秒说完"
}
