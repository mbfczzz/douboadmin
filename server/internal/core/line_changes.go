package core

import (
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// A model that is to change the clothes or one shot sometimes words a line anew as
// well, and says that all the rest is as it was. The user finds out much later that
// a line of theirs is gone.

// onWordsOrStory is a message after which other lines are no surprise.
var onWordsOrStory = regexp.MustCompile(lineNames.String() + `|剧情|故事|脚本|剧本|内容|歌词|重[新来写做拍]|再[来给发]|换一?[个种版条]|另[一外]|新的?视频|搞笑|幽默|钩子|爆款|抓人|共鸣|购买欲|感情|平淡|拖|突出|反转|主题|` +
	`语[气速言]|英文|翻译|[缩拉加]?[长短]一?[点些]|缩[短减]|压缩|精简|对不上|不对|逻辑|矛盾|合理|什么意思|(?:^|[^0-9\-–—~～至到])[0-9]{1,3}\s*(?:秒|分钟)|` +
	`价格?|违禁|敏感|[0-9一二两三四五六七八九十百千]+(?:块|元|折)|卖|(?:不要|别|不能|不许)(?:再)?[提说讲]|(?:不要|去掉|删掉?|不用)[^` + clauseEnd + `]{0,6}(?:人|主持|顾客|员|客|角色)`)

// swapsWord is one word put right ("下手改成入手").
var swapsWord = regexp.MustCompile(`(?P<was>[^` + clauseEnd + `：:\s]{1,8}?)(?:都|全部?)?[改换][成为乘]?(?P<now>[^` + clauseEnd + `：:\s]{1,8})`)

// SayChanged has a revision tell of the lines it changed though nothing was said of
// them, and how to have them back.
func (m AgentMemory) SayChanged(reply, message string) string {
	was, blocks := m.Active(), planFence.FindAllStringSubmatchIndex(reply, -1)
	q := instructions(AsGiven(message))
	if len(blocks) == 0 || len(was.Rows) < 2 || was.Kind != "video" || onWordsOrStory.MatchString(q) || complains(q) || strings.ContainsAny(message, quoteMarks) {
		return reply
	}
	var plan facePlan
	b := blocks[len(blocks)-1]
	if json.Unmarshal([]byte(reply[b[4]:b[5]]), &plan) != nil || len(plan.FaceReplacement) > 0 || len(plan.Shots) != len(was.Rows) {
		return reply
	}
	all, told, gone := "", 0, []string{}
	for _, shot := range plan.Shots {
		all += spokenOnly(shot.Line) + "\n"
	}
	for _, m := range mouths(plan.Prompt) { // a cell has one line of several
		all += m.words + "\n"
	}
	for i, row := range was.Rows {
		before := spokenOnly(row.Line)
		if lettersIn(before) < 4 {
			continue
		}
		told++
		now := spokenOnly(plan.Shots[i].Line)
		if pairsIn(before, all) >= 0.75 || asksThat(bareText(q), q, bareText(before), bareText(now)) {
			continue
		}
		gone = append(gone, "第"+strconv.Itoa(i+1)+"镜原来是「"+clipText(inQuotes(before), 60)+"」")
	}
	if len(gone) == 0 || len(gone)*2 > told { // or written anew, and seen to be
		return reply
	}
	note := "另外，这几句台词也跟着变了：" + strings.Join(gone, "，") + "。要用回原来的，说「" + linesBack + "」就行。"
	return strings.TrimSpace(strings.TrimSpace(reply[:b[0]])+"\n\n"+note) + "\n\n" + reply[b[0]:]
}

// linesBack asks for the lines that such a plan has changed, wantsLinesBack in other words.
const linesBack = "台词用回上一版的"

var wantsLinesBack = regexp.MustCompile(`(?:台词|文案|口播|对白)[^` + clauseEnd + `]{0,6}(?:用|换|改|恢复|还原|退)(?:回|成|到|为)*(?:上一?|前一?|之前那?|原来那?)[版个次]|(?:用|换|改|恢复|还原|退)(?:回|成|到|为)*(?:上一?|前一?|之前那?|原来那?)[版个次](?:方案)?的(?:台词|文案|口播|对白)`)

// WantsLinesBack: a message has the lines be as they were one plan before.
func WantsLinesBack(message string) bool {
	return wantsLinesBack.MatchString(unspoken(unmarked(message)))
}

// LinesBackNote tells the model those lines, of the reply before the last with a plan: it
// is shown no more than the title. "" where that had none, or was of another film.
func LinesBackNote(reply, last string) string {
	was, now := planWork(Job{ID: "plan", Result: reply}), planWork(Job{ID: "plan", Result: last})
	if was.Part != now.Part || was.Kind != now.Kind || sharedText(was.Prompt, now.Prompt) < 0.3 {
		return ""
	}
	var lines []string
	for i, row := range was.Rows {
		if words := spokenOnly(row.Line); lettersIn(words) > 0 {
			lines = append(lines, "第"+strconv.Itoa(i+1)+"镜「"+inQuotes(words)+"」")
		}
	}
	if len(lines) == 0 {
		return ""
	}
	return "【上一版的台词】用户要用回的是再前一版的台词，原话：" + strings.Join(lines, "；") + "。照原话写回对应镜头和 shots 的 line，画面和其余要求按最近一版，不另改。"
}

// asksThat: a message has the words of such a line, or of the one in its place.
func asksThat(bare, q, before, now string) bool {
	if bare != "" && strings.Contains(now, bare) || sameRun(bare, now) >= 4 || sameRun(bare, before) >= 4 || sharedPairs(bare, before) >= 2 {
		return true
	}
	return slices.ContainsFunc(swapsWord.FindAllString(q, -1), func(swap string) bool {
		at := named(swapsWord, swap)
		return strings.Contains(before, bareText(at["was"])) || strings.Contains(now, bareText(at["now"]))
	})
}

// sharedPairs is how many pairs of letters two texts have in common.
func sharedPairs(a, b string) (n int) {
	seen, r := map[string]bool{}, []rune(a)
	for i := range len(r) - 1 {
		if pair := string(r[i : i+2]); !seen[pair] && strings.Contains(b, pair) {
			n, seen[pair] = n+1, true
		}
	}
	return n
}

// spokenOnly is the words of a card's line, which may have told how they are said.
func spokenOnly(line string) string {
	line, more, _ := strings.Cut(line, "\n") // the others of its shot
	quotes := dialogueQuote.FindAllString(line, -1)
	if len(quotes) == 0 {
		return strings.TrimSpace(shortLabel.ReplaceAllString(unlabelled(line+more), "")) // "背影对话者：你再说一遍。"
	}
	for i := range quotes {
		quotes[i] = strings.Trim(quotes[i], quoteMarks)
	}
	return strings.Join(quotes, "") + more
}

var shortLabel = regexp.MustCompile(`^[^：:，,。！？!?\s]{1,8}[：:]\s*`)

// sameRun is how many letters in a row two texts have in common, at most.
func sameRun(a, b string) (most int) {
	x, y := []rune(a), []rune(b)
	run := make([]int, len(y)+1) // that ends at this letter of both
	for _, r := range x {
		for k := len(y); k > 0; k-- {
			if run[k] = 0; r == y[k-1] {
				run[k] = run[k-1] + 1
				most = max(most, run[k])
			}
		}
	}
	return most
}
