package core

import (
	"encoding/json"
	"math"
	"regexp"
	"slices"
	"strings"
)

// A complete time sheet in the user's own script. A length in a product
// description, a single cut or a list which restarts at zero isn't one.
var (
	clockHeading = regexp.MustCompile(`(?m)^[ \t]*[【\[(（]?(?:(?:分?镜头?|场景)\s*[0-9一二三四五六七八九十]+[：:（( \t]*)?(?:[0-9.]+\s*(?:秒|s)?\s*[-–—~～至到]\s*[0-9.]+\s*(?:秒|[sS])|[0-9]{1,2}:[0-9]{2}\s*[-–—~～至到]\s*[0-9]{1,2}:[0-9]{2})`)
	reviseCuts   = regexp.MustCompile(`(?:调整|重新|改|变|加长|缩短|重排|重分|删|增加|合并|拆分|不用|不按|取消)[^，。！\n]{0,7}(?:分镜时间|时间轴|时间分配|分配(?:一下)?时间|时长|秒数|镜头数|节奏|分镜数)|(?:删去?|去掉|增加|合并|拆分|加上?)(?:第)?[一二三四五六七八九十0-9]+个?镜头|(?:镜头|分镜|第[一二三四五六七八九十0-9]+[镜段]|时间轴|节奏|语速|时长)[^，。！\n]{0,6}(?:拉长|加长|缩短|延长|重排|重新分配|分配|变快|变慢|快一点|慢一点|短一点|长一点|(?:改为|改成|调整到|调整为|变成)[一二两三四五六七八九十0-9.]+秒)`)
)

func scriptCuts(text string) []float64 {
	if !strings.ContainsAny(text, "-–—~～至到") {
		return nil
	}
	text = scriptOnly(plainText(text))
	labels := clockHeading.FindAllString(text, MaxVideoSeconds+1)
	if titled := titledRanges(text); len(titled) > len(labels) {
		labels = titled
	}
	if len(labels) < 2 || len(labels) > MaxVideoSeconds {
		return nil
	}
	ends := []float64{0}
	for _, label := range labels {
		var a, b float64
		if pair := clockSpan.FindStringSubmatch(label); pair != nil {
			a, b = readSeconds(pair[1]), readSeconds(pair[2])
		} else if at := memoryRange.FindStringSubmatchIndex(label); at != nil {
			a, b = rangeAt(label, at)
		}
		if a != ends[len(ends)-1] || b <= a || b > MaxVideoSeconds {
			return nil
		}
		ends = append(ends, b)
	}
	return ends
}

// Like a line, a time sheet belongs to this particular work. The user can
// always replace the sheet or move a single boundary explicitly.
func (m AgentMemory) shotClock(q string, w MemoryWork) []float64 {
	if w.Kind != "video" || w.Part != 0 || w.Edit != "" || w.Duration < 1 || movesCuts(q) {
		return nil
	}
	ends := scriptCuts(q)
	if len(ends) == 0 {
		prior := m.Active()
		if len(prior.Cuts) == 0 || prior.Duration != w.Duration || changesBoundary(q, prior.Cuts) ||
			cutsPart(q) || freshBrief(q) || m.anotherWork(q, w) {
			return nil
		}
		ends = prior.Cuts
	}
	if int(math.Ceil(ends[len(ends)-1])) != w.Duration {
		return nil
	}
	return ends
}

func movesCuts(q string) bool {
	text := unspoken(q)
	for _, ix := range reviseCuts.FindAllStringIndex(text, -1) {
		if !endsWithAny(text[:ix[0]], "不", "不要", "别", "不用", "无需", "不允许", "不能", "不再", "不必") {
			return true
		}
	}
	return false
}

// A span can name the very shot whose scene is to be modified.
func changesBoundary(q string, cuts []float64) bool {
	if clockSpan.MatchString(q) {
		return true
	}
	for _, ix := range memoryRange.FindAllStringSubmatchIndex(q, -1) {
		a, b := rangeAt(q, ix)
		i := slices.Index(cuts, a)
		if i < 0 || i+1 >= len(cuts) || cuts[i+1] != b {
			return true
		}
	}
	return false
}

func (m AgentMemory) timedDraft(w MemoryWork, q string) MemoryWork {
	w.Cuts = m.shotClock(q, w)
	if len(w.Cuts) == 0 && w.Part == 0 && w.Kind == "video" && w.Edit == "" && !w.EditMode && w.Recast == "" {
		p := facePlan{Prompt: w.Prompt, Kind: w.Kind}
		if visualSource(p, q) != "" {
			w.Cuts = m.requestedClock(q, p)
		}
	}
	return w
}

// Use the original clock before WithTimes can estimate boundaries from
// paragraph lengths. When the model sent a row per second or none, derive
// preview rows from the numbered shots, without changing the actual lines.
func (m AgentMemory) ClockPlan(reply string, in JobInput) string {
	out, _ := m.onClock(reply, in)
	return out
}

func (m AgentMemory) onClock(reply string, in JobInput) (string, bool) {
	if in.filmStep() != nil || len(m.Active().Cuts) == 0 && !strings.ContainsAny(in.Prompt, "-–—~～至到") {
		return reply, false
	}
	p, _, at := lastFilmPlan(reply)
	if at == nil || p.Prompt == "" || len(p.FaceReplacement) > 0 || len(videoMentions(p.Prompt)) > 0 && !KeepsPair(in.Prompt) && visualSource(p, in.Prompt) == "" {
		return reply, false
	}
	ends := m.planClock(p, in.Prompt, reply)
	retime := false
	if len(ends) == 0 {
		ends = m.requestedClock(in.Prompt, p)
		retime = len(ends) > 0 && planSeconds(p) != clockEnd(ends)
	}
	n := len(ends) - 1
	if n < 2 {
		return reply, false
	}
	heads := shotStarts(p.Prompt)
	if len(heads) > 0 && len(heads) != n || len(heads) == 0 && len(p.Shots) != n {
		return reply, true
	}
	fields := map[string]json.RawMessage{}
	if json.Unmarshal([]byte(reply[at[4]:at[5]]), &fields) != nil {
		return reply, true
	}
	var rows []map[string]json.RawMessage
	if len(p.Shots) == n {
		if json.Unmarshal(fields["shots"], &rows) != nil {
			return reply, true
		}
	} else {
		for _, shot := range p.Shots {
			if shot.Line != "" && !strings.Contains(p.Prompt, shot.Line) {
				return reply, true
			}
			for _, ref := range AgentReferencedNames(shot.Asset, "") {
				if !strings.Contains(p.Prompt, ref) {
					return reply, true
				}
			}
		}
		for i, h := range heads {
			end := len(p.Prompt)
			if i+1 < n {
				end = heads[i+1][0]
			}
			body := strings.TrimLeft(p.Prompt[h[1]:end], "：:、，, \t")
			body, _, _ = strings.Cut(body, "\n【")
			if body == "" {
				return reply, true
			}
			row := map[string]json.RawMessage{"scene": Data(glimpse(body, 120))}
			if quotes := saidQuotes(body); len(quotes) > 0 {
				row["line"] = Data(fromQuotes(body, quotes))
			}
			rows = append(rows, row)
		}
	}
	changed := len(p.Shots) != n
	var edits []edit
	for i, row := range rows {
		if row == nil {
			return reply, true
		}
		stamp := trimNumber(ends[i]) + "-" + trimNumber(ends[i+1]) + "秒"
		if len([]rune(stamp)) > shotTimeRunes {
			return reply, true
		}
		if !changed {
			ix := memoryRange.FindStringSubmatchIndex(p.Shots[i].Time)
			if ix == nil {
				changed = true
			} else {
				a, b := rangeAt(p.Shots[i].Time, ix)
				changed = a != ends[i] || b != ends[i+1]
			}
		}
		row["time"] = Data(stamp)
		if len(heads) == 0 {
			continue
		}
		start := heads[i][1]
		tail := p.Prompt[start:]
		if ix := memoryRange.FindStringSubmatchIndex(tail); ix != nil && strings.Trim(tail[:ix[0]], "（(【[：: \t") == "" {
			a, b := rangeAt(tail, ix)
			if a != ends[i] || b != ends[i+1] {
				edits = append(edits, edit{start + ix[0], start + ix[1], stamp})
			}
		}
	}
	if !changed && !retime && len(edits) == 0 {
		return reply, true
	}
	fields["shots"] = Data(rows)
	if len(edits) > 0 {
		fields["prompt"] = Data(withEdits(p.Prompt, edits))
	}
	if retime {
		return withClockTotal(reply, at, fields, clockEnd(ends)), true
	}
	return reply[:at[4]] + planText(fields) + reply[at[5]:], true
}
