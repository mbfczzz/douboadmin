package core

import (
	"encoding/json"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var frames = []string{"9:16", "3:4", "1:1", "4:3", "16:9", "21:9"}

// frameOf is a ratio as a number, 0 for none.
func frameOf(ratio string) float64 {
	wide, high, _ := strings.Cut(ratio, ":")
	a, _ := strconv.ParseFloat(wide, 64)
	if b, _ := strconv.ParseFloat(high, 64); a > 0 && b > 0 {
		return a / b
	}
	return 0
}

// InItsFrame has the plan that puts somebody else into an original in the shape
// of that, unless the user asked for another. The model guesses it: made by
// reference, a tall film came out lying down.
func (m AgentMemory) InItsFrame(text, reply string, original func(name string) Original) string {
	at := planFence.FindAllStringSubmatchIndex(reply, -1)
	if len(at) == 0 {
		return reply
	}
	b, fields, plan := at[len(at)-1], map[string]json.RawMessage{}, facePlan{}
	body := []byte(reply[b[4]:b[5]])
	if json.Unmarshal(body, &fields) != nil || json.Unmarshal(body, &plan) != nil || len(plan.FaceReplacement) == 0 || plan.EditVideo == "" {
		return reply
	}
	of, wish := original(strings.TrimPrefix(plan.EditVideo, "@")), m.Wish
	if wish.hear(text, m.Active().Recast != ""); of.Frame <= 0 || wish.Frame != "" || slices.ContainsFunc(clauses(text), func(line string) bool { return forPhones.MatchString(line) && !whereFrom.MatchString(line) }) {
		return reply
	}
	off := func(ratio string) float64 {
		if frame := frameOf(ratio); frame > 0 {
			return math.Abs(math.Log(frame / of.Frame))
		}
		return math.Inf(1)
	}
	if off(readText(readRaw(fields["ratio"]), 8)) <= 0.14 {
		return reply
	}
	best := frames[0]
	for _, ratio := range frames[1:] {
		if off(ratio) < off(best) {
			best = ratio
		}
	}
	fields["ratio"] = Data(best)
	return reply[:b[4]] + planText(fields) + reply[b[5]:]
}

// slower is what a swap that is to run longer than its original is told: with
// only another number of seconds nobody said what fills the rest.
const slower = "成片比原片长，按原顺序把动作和停顿放慢，不重复，也不加新镜头。"

// InItsTime has the plan of a swap run no longer than its original, unless the
// user named a length: then it is told how to fill that.
func (m AgentMemory) InItsTime(text, reply string, original func(name string) Original) string {
	at := planFence.FindAllStringSubmatchIndex(reply, -1)
	if len(at) == 0 {
		return reply
	}
	b, fields, plan := at[len(at)-1], map[string]json.RawMessage{}, facePlan{}
	body := []byte(reply[b[4]:b[5]])
	if json.Unmarshal(body, &fields) != nil || json.Unmarshal(body, &plan) != nil || len(plan.FaceReplacement) == 0 || plan.EditVideo == "" {
		return reply
	}
	const row = "\n【动作】"
	of, was, wish, head := original(strings.TrimPrefix(plan.EditVideo, "@")), plan.Prompt, m.Wish, reply[:b[4]]
	wish.hear(text, m.Active().Recast != "")
	plan.Prompt = strings.Replace(plan.Prompt, slower, "", 1)
	from, longer := strings.Index(plan.Prompt, row), of.Seconds > 0 && float64(planSeconds(plan)) > of.Seconds+1.5
	open, whole := wish.Seconds == 0 && !m.Timed, int(math.Round(of.Seconds))
	last := m.Active()
	if asksLonger(text) || last.Edit == strings.TrimPrefix(plan.EditVideo, "@") && strings.Contains(last.Prompt, slower) && last.Duration == planSeconds(plan) ||
		lettersToSay(plan.Prompt, text)*2 > whole*9 { // asked for, seen before, or its lines need it
		open = false
	}
	switch {
	case open && planSeconds(plan) == whole-1 && float64(planSeconds(plan)) < of.Seconds && whole <= everyModel: // its last half second is part of it
		fields["duration"] = Data(whole)
	case longer && open:
		seconds := max(int(math.Ceil(of.Seconds)), shortestFilm)
		if t := timelineOf(plan); t.end() > seconds && t.fit(seconds) {
			if plan.Prompt = t.within(plan.Prompt); len(plan.Shots) > 0 {
				fields["shots"] = Data(t.shots(fields["shots"]))
			}
		}
		fields["duration"] = Data(seconds)
		named := regexp.MustCompile(`(^|[^0-9.\-–—~～至到])` + strconv.Itoa(planSeconds(plan)) + `(\s*秒)`)
		head = saidAsMade(head, func(one string) string { return named.ReplaceAllString(one, "${1}"+strconv.Itoa(seconds)+"${2}") })
	case longer && from >= 0:
		end := from + len(row)
		if next := strings.Index(plan.Prompt[end:], "\n"); next >= 0 {
			end += next
		} else {
			end = len(plan.Prompt)
		}
		plan.Prompt = plan.Prompt[:end] + slower + plan.Prompt[end:]
	case plan.Prompt == was:
		return reply
	}
	fields["prompt"] = Data(plan.Prompt)
	return head + planText(fields) + reply[b[5]:]
}

var (
	// runLonger wants more time than the original has, without a number, unless it is
	// said of hair or a skirt.
	runLonger  = regexp.MustCompile(`加长|延长|拉长|[再更]?长一?[点些]|更长|久一?[点些]|翻[一1]?倍|太短|不够长|多拍`)
	longThings = regexp.MustCompile(`发|刘海|辫|裙|裤|衣|袖|衫|袍|外套|鞋|靴|袜|甲|睫毛|胡|围巾|耳[环坠]|项链|[腿脖脸]|字幕`)
	// forPhones is where a film is held upright, whereFrom only where the original is from
	// ("去掉抖音水印"): the plan knows its frame.
	forPhones = regexp.MustCompile(`抖音|快手|视频号|小红书|朋友圈|适[合配]手机|手机(?:全屏|竖屏|上?看|观看|播放|屏幕)|全屏|竖着|竖过来`)
	whereFrom = regexp.MustCompile(`水印|(?i:logo)|标[志识]|账号|[抖快]音?号|下载|链接|来的|看到`)
	// labelledWords is where a row of ours has the user's own words without quotes.
	labelledWords = regexp.MustCompile(`(?:口播|台词|旁白|配音|解说|文案|独白|对白|对话)(?:内容|文案|全文|词|[改换][成为]|是|为)?\s*[：:]|[说念讲]\s*[：:]`)
)

func asksLonger(text string) bool {
	return slices.ContainsFunc(clauses(unspoken(text)), func(line string) bool { return runLonger.MatchString(line) && !longThings.MatchString(line) })
}

// lettersToSay is how much a film has to say, by its prompt or by the lines that the
// message gives it.
func lettersToSay(prompt, text string) (most int) {
	most = lettersIn(strings.Join(dialogueQuote.FindAllString(prompt, -1), ""))
	if at := strings.Index(prompt, "【声音】"); at >= 0 {
		row, _, _ := strings.Cut(prompt[at:], "\n")
		if label := labelledWords.FindStringIndex(row); label != nil {
			most = max(most, lettersIn(row[label[1]:]))
		}
	}
	given := 0
	for _, line := range ReadLines(text).Lines {
		given += lettersIn(line.Words)
	}
	return max(most, given)
}

// shortestFilm and everyModel are the ends of what every model can make.
const shortestFilm, everyModel = 4, 15

// traceTold is that some of the original person may remain, which a reply says
// once and we say in our own words.
var traceTold = regexp.MustCompile(`\n*[^\n]{0,20}保留[^\n，。]{0,12}作?参考，成片可能仍带有原人物的外观特征。?`)
