package core

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The model is told what each picture is called, a reply calls them so as well,
// and a plan that took "图一" for @图片1 is put right.

// Calls is what the user calls each picture that goes by another number in the
// project, by its label there.
func (s SentPictures) Calls(names map[string]string) map[string]string {
	out := map[string]string{}
	for i, id := range s.Files {
		if word, label := s.Called[id], names[id]; word != "" && label != "" && label != "图片"+strconv.Itoa(i+1) {
			out[label] = word
		}
	}
	return out
}

// Told is that in words, "" where the numbers are the same.
func (s SentPictures) Told(names map[string]string) string {
	var out []string
	calls := s.Calls(names)
	for _, id := range s.Files {
		if word := calls[names[id]]; word != "" {
			out = append(out, word+"是@"+names[id])
		}
	}
	return strings.Join(out, "，")
}

// Note tells the model of it.
func (s SentPictures) Note(names map[string]string) string {
	told := s.Told(names)
	if told == "" {
		return ""
	}
	return "【图片对应】用户说的" + told + "。方案里写 @图片编号，正文里照用户的叫法称呼，不写编号。"
}

// Asked is what a message asks, as the project is read for it: its lines in
// quotes, and its pictures by their labels.
func (m AgentMemory) Asked(in JobInput, names map[string]string) JobInput {
	in.Prompt = m.Sent.Named(AsGiven(in.Prompt), names)
	return in
}

// ofAPrompt is a row of a prompt to be copied, where a picture keeps its label.
var ofAPrompt = regexp.MustCompile(`^\s*(?:[【\[]|镜头|分镜|(?:编辑|参考|复刻)\s*[@＠]|[0-9.]+\s*[-–—~～]\s*[0-9.]+\s*(?:秒|s))`)

var writtenLabel = regexp.MustCompile(` ?[@＠]?图片([0-9]+) ?`)

// CallPictures is a reply that calls the pictures as the user does, but for its
// plans and prompts.
func CallPictures(reply string, calls map[string]string) string {
	if len(calls) == 0 {
		return reply
	}
	plain := func(text string, planned bool) string {
		rows := strings.Split(text, "\n")
		for i, row := range rows {
			if ofAPrompt.MatchString(row) || !planned && len([]rune(row)) > 120 {
				continue
			}
			rows[i] = rename(writtenLabel, row, func(found []string, _, after string) string {
				if startsWithAny(after, "张", "个", "幅") {
					return ""
				}
				return calls["图片"+found[1]]
			})
		}
		return strings.Join(rows, "\n")
	}
	var out strings.Builder
	at, blocks := 0, planFence.FindAllStringIndex(reply, -1)
	for _, block := range blocks {
		out.WriteString(plain(reply[at:block[0]], true) + reply[block[0]:block[1]])
		at = block[1]
	}
	return out.String() + plain(reply[at:], len(blocks) > 0)
}

var anyLabel = regexp.MustCompile(`图片([0-9]+)`)

// InPlace is a reply whose plan has the pictures that a user counts by their
// labels, where it took their place for one: @图片1 for "图一", which is @图片14.
func (m AgentMemory) InPlace(reply, message string, names map[string]string) string {
	counted := map[int]bool{}
	for _, c := range callsIn(message) {
		counted[c.n] = m.Sent.file(c) != ""
	}
	if len(m.Sent.Called) == 0 || !m.Sent.now && len(counted) == 0 {
		return reply
	}
	labels, trade := map[string]bool{}, map[string]string{}
	for i, id := range m.Sent.Files {
		labels[names[id]] = true
		trade["图片"+strconv.Itoa(i+1)] = names[id]
	}
	used, other := pictureRefs(strings.Join(AgentReferencedNames("", reply), " ")), false
	written := pictureRefs(canonicalFiles(message))
	for _, name := range used {
		label := trade[name]
		switch n, _ := strconv.Atoi(strings.TrimPrefix(name, "图片")); {
		case label == "":
		case slices.Contains(written, name) && !counted[n], // by its label
			!counted[n] && m.Files[name] != "", // of the last version
			trade[label] == "" && slices.Contains(used, label):
			return reply
		default:
			other = other || !labels[name]
		}
	}
	if !other {
		return reply
	}
	return anyLabel.ReplaceAllStringFunc(reply, func(name string) string {
		if label := trade[name]; label != "" {
			return label
		}
		return name
	})
}
