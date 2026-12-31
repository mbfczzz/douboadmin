package core

import (
	"cmp"
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// What a user takes out of the last plan, by the times and shots its card shows
// ("21-30那段不要", "21秒后面的都去掉", "第一个镜头不要", "最后两段多余的镜头去掉").

// PlanRow is a row of a plan, kept with the work so that a message can be read.
type PlanRow struct {
	From, To    float64
	Scene, Line string `json:",omitempty"`
}

func planRows(raw json.RawMessage) (rows []PlanRow) {
	var shots []planShot
	if json.Unmarshal(raw, &shots) != nil {
		return nil
	}
	for _, shot := range shots {
		line, scene := allSaid(shot)
		row := PlanRow{Scene: shortMemory(scene, 80), Line: line}
		if at := memoryRange.FindStringSubmatchIndex(shot.Time); at != nil {
			row.From, row.To = rangeAt(shot.Time, at)
		}
		rows = append(rows, row)
	}
	return rows
}

const (
	takeOut   = `(?:不要|不需要|不用|去掉|去除|除掉|删[掉除去]?|剪[掉去]?|砍掉?|裁掉|截掉|拿掉|移除|取消)`
	countWord = `(?:[0-9]+(?:\.[0-9]+)?|[一二两三四五六七八九十]+)`
	shotWord  = `(?:镜头?|段|分镜|幕|部分)`
)

var (
	cutAtEnd   = regexp.MustCompile(`^(?P<what>.*?)` + takeOut + `[了吧掉呀啊]*$`)
	cutUpFront = regexp.MustCompile(`^(?:请|帮我|给我|直接|麻烦|再|先|就|把)*` + takeOut + `[了掉]*(?P<what>.+)$`)
	// rowNamed is a row, or some, by time, by number or from an end.
	rowNamed = regexp.MustCompile(`(?P<from>[0-9]+(?:\.[0-9]+)?)\s*(?:秒|s)?\s*[-–—~～至到]\s*(?P<to>[0-9]+(?:\.[0-9]+)?)\s*(?:秒|s)?` +
		`|(?P<after>` + countWord + `)\s*(?:秒|s)钟?(?:往后|之后|以后|后面|后|开始|起)` +
		`|(?:最前|前面?|开头|开始)的?(?P<first>` + countWord + `)\s*(?:秒|s)钟?` +
		`|(?:最后|后面?|结尾|末尾)的?(?P<final>` + countWord + `)\s*(?:秒|s)钟?` +
		`|第(?P<nth>` + countWord + `)个?` + shotWord + `|镜头?\s*(?P<no>` + countWord + `)` +
		`|(?P<end>最后|后面?|结尾|末尾|最前|前面?|开头)[的那这]*(?P<count>` + countWord + `)?个?` + shotWord)
	// allOfIt is all that may be said of them where they go as a whole, not
	// something in them ("后面两段的多余动作去掉").
	allOfIt = regexp.MustCompile(`^(?:请|帮我|给我|麻烦|把|将|从|在|[那这就再先也都全的一个里中整和跟与]|直接|全部|以及|还有|、|多余|视频|片子|方案|镜头|画面|内容|分镜|片段|段|部分|戏|\s)*$`)
)

func countIn(word string) float64 {
	if n, err := strconv.ParseFloat(word, 64); err == nil {
		return n
	}
	return float64(materialNumber("", strings.ReplaceAll(word, "两", "二")))
}

// cutBy is which rows of a work a message takes out, none where that is not
// certain or would be all of them.
func (w MemoryWork) cutBy(message string) (cut []PlanRow) {
	n := len(w.Rows)
	if n == 0 {
		return nil
	}
	gone, last := make([]bool, n), w.Rows[n-1].To
	within := func(from, to float64) {
		for i, row := range w.Rows {
			if long := row.To - row.From; long > 0 && min(to, row.To)-max(from, row.From) >= 0.6*long {
				gone[i] = true
			}
		}
	}
	for _, part := range memoryClause.Split(unspoken(message), -1) {
		part = strings.TrimSpace(part)
		what := cmp.Or(named(cutAtEnd, part)["what"], named(cutUpFront, part)["what"])
		if what == "" || !allOfIt.MatchString(rowNamed.ReplaceAllString(what, "")) {
			continue
		}
		for _, item := range rowNamed.FindAllString(what, -1) {
			at := named(rowNamed, item)
			number := countIn(cmp.Or(at["nth"], at["no"]))
			switch count := int(max(countIn(at["count"]), 1)); {
			case at["to"] != "":
				within(countIn(at["from"]), countIn(at["to"]))
			case at["after"] != "":
				within(countIn(at["after"]), last)
			case at["first"] != "":
				within(0, countIn(at["first"]))
			case at["final"] != "":
				within(last-countIn(at["final"]), last)
			case number >= 1 && int(number) <= n:
				gone[int(number)-1] = true
			case at["end"] != "" && count < n && startsWithAny(at["end"], "最后", "后", "结", "末"):
				for i := n - count; i < n; i++ {
					gone[i] = true
				}
			case at["end"] != "" && count < n:
				for i := range count {
					gone[i] = true
				}
			}
		}
	}
	if !slices.Contains(gone, false) {
		return nil
	}
	for i, row := range w.Rows {
		if gone[i] {
			cut = append(cut, row)
		}
	}
	return cut
}

// CutNote tells the model what they are: asked to take them out it likes to
// move them, or to write another end.
func (m AgentMemory) CutNote(message string) string {
	var told []string
	for _, row := range m.Active().cutBy(message) {
		one := "「" + row.Scene + "」"
		if row.To > 0 {
			one = trimNumber(row.From) + "-" + trimNumber(row.To) + "秒" + one
		}
		if row.Line != "" {
			one += "（台词“" + inOneRow(row.Line) + "”）"
		}
		told = append(told, one)
	}
	if len(told) == 0 {
		return ""
	}
	return "【本轮删减】用户不要的是上一版的" + strings.Join(told, "、") + "。整段删掉：里面的动作和台词都不再出现，不挪到别处，也不补新的。其余镜头照旧往前接，总时长随之缩短，用户另说了时长的除外。"
}
