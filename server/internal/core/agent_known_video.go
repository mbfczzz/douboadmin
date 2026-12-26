package core

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// A video called by a number the project does not have ("替换视频17中的人物",
// of sixteen) is a slip. The turn is run as if the one meant had been named,
// and the reply says so, instead of asking for what can be told.

var (
	videoNumber = regexp.MustCompile(`视频[\p{Zs}\t]*([0-9０-９]{1,2})`)
	// numberEnds may follow a name, unlike 视频10秒 and 视频16:9.
	numberEnds = regexp.MustCompile(`^(?:$|[@＠，,。；;、！!？?“”"'()（）「」\s]|[中的里上内和与及跟或是作为用换改剪编替删去加参考复做生这那把将就也都接拼连合并变给有没看说配])`)
)

// KnownVideo is the message with that number put right, and what the user is
// told of it, both "" where nothing is wrong or nobody could tell. made: the
// project has made videos too, which may be meant by a number.
func (m AgentMemory) KnownVideo(in JobInput, names map[string]string, made bool) (prompt, note string) {
	newest, has := 0, map[int]bool{}
	for _, name := range names {
		if n, err := strconv.Atoi(strings.TrimPrefix(name, "视频")); err == nil {
			has[n], newest = true, max(newest, n)
		}
	}
	quotes, wrong, known := dialogueQuote.FindAllStringIndex(in.Prompt, -1), 0, false
	var slips [][]int
	for _, at := range videoNumber.FindAllStringSubmatchIndex(in.Prompt, -1) {
		n := materialNumber(in.Prompt[at[2]:at[3]], "")
		if n < 1 || !numberEnds.MatchString(in.Prompt[at[1]:]) || slices.ContainsFunc(quotes, func(q []int) bool { return q[0] < at[0] && at[0] < q[1] }) {
			continue
		}
		if has[n] || wrong != 0 && wrong != n {
			known = true // two videos: which is which cannot be told
			continue
		}
		wrong, slips = n, append(slips, at)
	}
	if wrong == 0 || known || newest == 0 {
		return "", ""
	}
	meant := "视频" + strconv.Itoa(newest)
	if sent, spoken := TurnFiles(in, names, "视频"), m.ofKind("视频"); len(sent) == 1 {
		meant = sent[0]
	} else if len(spoken) == 1 {
		meant = spoken[0]
	} else if made || len(sent) > 1 {
		return "", ""
	}
	at := 0
	for _, slip := range slips {
		prompt += in.Prompt[at:slip[0]] + meant
		at = slip[1]
	}
	return prompt + in.Prompt[at:], "项目里没有视频" + strconv.Itoa(wrong) + "，这次按" + meant + "来；要用别的，说一下编号就行。"
}

// anyVideo: the project has a video.
func anyVideo(have map[string]bool) bool {
	for name := range have {
		if strings.HasPrefix(name, "视频") {
			return true
		}
	}
	return false
}
