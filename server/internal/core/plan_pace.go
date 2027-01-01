package core

import (
	"encoding/json"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Budget the lines while the model is writing them. The final check uses
// actual dialogue, since action and speaker labels are not read aloud.
func (m AgentMemory) PaceGuide(q string) string {
	if !lineNames.MatchString(q) && !containsAny(q, "说话", "带货", "短剧", "种草", "剧本") {
		return ""
	}
	if AgentTextOnly(q) || outputFormat(q) == "image" {
		return ""
	}
	var spec MemorySpec
	spec.adjust(q)
	note := "每镜按每秒约4个汉字安排对白和旁白，多人接话合计，给动作留时间。自己写的太长先精简，用户原话不能删改。用户给了分镜秒数就逐镜沿用，不能按场景描述的字数分时间。不要承诺一定说完。"
	if spec.Duration > 0 {
		note += "本片 " + strconv.Itoa(spec.Duration) + " 秒，自拟台词控制在 " + strconv.Itoa(4*spec.Duration) + " 字以内。"
	}
	return note
}

func fixedAudio(prompt string) bool {
	if !strings.Contains(prompt, "@音频") {
		return false
	}
	for _, s := range clauses(prompt) {
		if strings.Contains(s, "@音频") && (!aMusic.MatchString(s) || containsAny(s, "口播", "原声", "卡点", "同步", "配音", "旁白", "对白")) {
			return true
		}
	}
	return false
}

var fixedPace = regexp.MustCompile(`(?:镜头|分镜|时间轴|时间点|卡点|节拍|节奏|语速)(?:的|秒数|时长|时间|快慢|绝对|保持|都)*(?:不[变动改]|固定|锁定)|逐秒|逐帧|一镜到底|快嘴|说唱|唱歌|[0-9]+秒(?:停留|空镜|定格)|(?:开头|结尾|停顿|空镜|定格|特写|镜头)\D{0,4}[0-9]+秒`)

// Rebalance an ordinary draft or a dialogue repaired after a missing line.
// Keep an explicit time sheet, an original and synchronised audio intact.
func (m AgentMemory) PacePlan(reply string, in JobInput) string {
	if fixed, ok := m.onClock(reply, in); ok {
		return fixed
	}
	q := in.Prompt
	pair := KeepsPair(q)
	repair := len(m.Given.Lines) > 1 && (useEarlierLines(q) || wantsWhole.MatchString(unspoken(q)) || containsAny(unspoken(q), "漏", "台词不全", "台词不完整", "少了一句", "少了几句")) &&
		!containsAny(q, "其余不变", "其他不变", "不要漏", "不能漏")
	if in.filmStep() != nil || m.Active().JobID != "" && !pair && !repair && m.OnlyDuration(in) == 0 ||
		!strings.Contains(reply, "秒") || memoryRange.MatchString(q) || timeLabel.MatchString(q) || fixedPace.MatchString(q) {
		return reply
	}
	plan, info, b := lastFilmPlan(reply)
	if b == nil || plan.Prompt == "" || plan.Kind == "image" || plan.Kind == "图片" || plan.EditVideo != "" ||
		readPart(info.Part) > 0 || len(plan.FaceReplacement) > 0 || len(plan.Shots) < 2 || len(plan.Shots) > shownShots ||
		len(videoMentions(plan.Prompt)) > 0 && !pair || strings.Contains(plan.Prompt, "一镜到底") || fixedAudio(plan.Prompt) {
		return reply
	}
	seconds := planSeconds(plan)
	if seconds < 1 || seconds > MaxVideoSeconds {
		return reply
	}
	widths := shotWidths(plan, seconds)
	if widths == nil || len(shotHeads(plan.Prompt)) != len(widths) {
		return reply
	}
	at := mouths(plan.Prompt)
	counts := make([]int, len(widths))
	below := belowShots(plan.Prompt)
	for _, m := range at {
		if m.shot < 0 || m.shot >= len(counts) || m.from >= below {
			return reply
		}
		counts[m.shot] += m.han()
	}
	tight := false
	for i, n := range counts {
		if n == 0 && lettersIn(plan.Shots[i].Line) > 0 {
			return reply
		}
		tight = tight || n >= 12 && n > 7*widths[i]
	}
	if !tight {
		return reply
	}
	fields := map[string]json.RawMessage{}
	var rows []map[string]json.RawMessage
	if json.Unmarshal([]byte(reply[b[4]:b[5]]), &fields) != nil || json.Unmarshal(fields["shots"], &rows) != nil {
		return reply
	}
	changed := m.trimPatter(q, &plan, rows, at, counts, widths)
	next := shareTime(widths, counts)
	t := timeline{to: map[float64]float64{0: 0}}
	from, to := 0, 0
	for i, w := range widths {
		from, to = from+w, to+next[i]
		t.to[float64(from)] = float64(to)
		changed = changed || from != to
	}
	if !changed {
		return reply
	}
	for i := range rows {
		plan.Shots[i].Time = t.within(plan.Shots[i].Time)
		rows[i]["time"] = Data(plan.Shots[i].Time)
	}
	plan.Prompt = t.within(plan.Prompt)
	fields["shots"], fields["prompt"] = Data(rows), Data(plan.Prompt)
	head := strings.TrimSpace(tightTold.ReplaceAllString(reply[:b[0]], ""))
	note := dialogueTimingNote(plan, hanIn(plan.Prompt))
	if note == "" {
		note = shotTimingNote(plan, plan.Prompt)
	}
	if note != "" && !m.toldTight(note) && !strings.Contains(head, note) {
		head = strings.TrimSpace(head + "\n\n" + note)
	}
	if head != "" {
		head += "\n\n"
	}
	return head + reply[b[0]:b[4]] + planText(fields) + reply[b[5]:]
}

func shotWidths(plan facePlan, seconds int) []int {
	var widths []int
	end := 0
	for _, shot := range plan.Shots {
		ix := memoryRange.FindStringSubmatchIndex(shot.Time)
		if ix == nil {
			return nil
		}
		a, b := rangeAt(shot.Time, ix)
		if a != float64(end) || b <= a || b > float64(seconds) || math.Trunc(b) != b {
			return nil
		}
		widths = append(widths, int(b)-end)
		end = int(b)
	}
	if end != seconds {
		return nil
	}
	return widths
}

// Lend a whole second where it reduces the highest rate. Keep every shot
// and at least half of every silent action. The total duration cannot change.
func shareTime(widths, said []int) []int {
	out := append([]int(nil), widths...)
	for step := 0; step < MaxVideoSeconds; step++ {
		fast, rate := 0, 4.5
		for i, n := range said {
			if speed := float64(n) / float64(out[i]); speed > rate {
				fast, rate = i, speed
			}
		}
		if rate == 4.5 {
			break
		}
		slow := -1
		for i, n := range said {
			if i == fast || out[i] <= 1 || n == 0 && (out[i]-1)*2 < widths[i] {
				continue
			}
			if speed := float64(n) / float64(out[i]-1); speed < rate {
				slow, rate = i, speed
			}
		}
		if slow < 0 {
			break
		}
		out[slow]--
		out[fast]++
	}
	return out
}
