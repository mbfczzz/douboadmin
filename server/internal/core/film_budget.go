package core

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// "分成三段拍" makes separate clips. "分三段：开场、经过、结尾"
// is still a single screenplay. A per-part duration is not a total.
var (
	makeClips     = regexp.MustCompile(`(?:分|拆)(?:成|为|开)?(?:几|[一二两三四五六七八九十0-9]+)?段(?:来|分别|单独|依次|逐一|单个|地)*(?:做|拍|生成|出片|出视频|制作|给我出|出(?:来|$))|(?:把|将|给我把)[^，。！？\n]{0,20}(?:视频|片子|短片|短剧)(?:拆|分)(?:成|为|开)?(?:几|[一二两三四五六七八九十0-9]+)?段(?:$|[吧。！])`)
	clipCount     = regexp.MustCompile(`(?:拆|分)(?:成|为|开)?([一二两三四五六七八九十0-9]+)段`)
	clipLength    = regexp.MustCompile(`每一?[个条]?[段集][^，。；;！？\n]{0,5}[0-9一二两三四五六七八九十]+\s*(?:秒|分钟|s)`)
	totalForParts = regexp.MustCompile(`^(?:一共|总共|共计|合计|共)\s*([一二两三四五六七八九十0-9]+)\s*段[，,、。\s]*(?:一共|总共|合计|总时长|总长|总计|共)?[为是：:\s]*([0-9一二两三四五六七八九十]+)\s*秒(?:钟|的|视频|整|左右|即可|就行|[。.！!\s])*$`)
)

func separateClips(text string) bool {
	if inRows.MatchString(text) || filmSeveral.MatchString(text) || containsAny(text, "不要分", "不用分", "不分段", "不拆", "不要拆", "不想分", "分段文案", "分段口播") {
		return false
	}
	order := requestedClips(text)
	return makeClips.MatchString(text) || independentClips.MatchString(text) || order.specified() ||
		order.total > 0 && (joinedCount.MatchString(text) || strings.Contains(text, "拆成") || strings.Contains(text, "拆为"))
}

func namedClipCount(q string) int {
	if g := totalForParts.FindStringSubmatch(q); g != nil {
		return filmNumber(g[1])
	}
	if g := clipCount.FindStringSubmatch(q); g != nil {
		return filmNumber(g[1])
	}
	return requestedClips(q).count
}

func eachClipNamed(q string) bool {
	for _, at := range clipLength.FindAllStringIndex(q, -1) {
		if !refusedTime.MatchString(q[:at[0]]) {
			return true
		}
	}
	return false
}

// A split of the current draft inherits the running time of that draft.
// Don't import the length of an earlier take into a new story or a sequel.
func (m AgentMemory) splitTotal(s *FilmStep, in JobInput) int {
	if s == nil || s.Part != 1 || s.From != "" || m.made() > 0 {
		return 0
	}
	q := filmText(in.Prompt)
	if eachClipNamed(q) || AsksInOne(q) || filmSeveral.MatchString(q) {
		return 0
	}
	if g := totalForParts.FindStringSubmatch(q); g != nil && m.Film != nil {
		return filmNumber(g[2])
	}
	if !filmSplit.MatchString(q) && !separateClips(q) || inRows.MatchString(q) || containsAny(q, "不要分", "不要拆", "不必分") {
		return 0
	}
	if n := clockEnd(scriptCuts(in.Prompt)); n > 0 {
		return n
	}
	if n := requestedClips(q).total; n > 0 {
		return n
	}
	var spec MemorySpec
	if spec.adjust(in.Prompt) == lengthNamed && spec.Duration > 0 {
		return spec.Duration
	}
	if n := FilmSeconds(in.Prompt); n > 0 {
		return n
	}
	if m.Film != nil && m.SplitClock && len(in.Assets) == 0 && !freshBrief(q) {
		return sumParts(m.Film.Parts)
	}
	w := m.Active()
	if m.Film != nil || w.JobID == "" || w.Part != 0 || w.Kind != "video" || w.Edit != "" || w.Recast != "" || in.About != "" || len(in.Assets) > 0 ||
		freshBrief(q) || !m.revises(q) || GoesOn(q, false) || len([]rune(q)) > 90 {
		return 0
	}
	return w.Duration
}

func splitBrief(total int, request string) string {
	text := fmt.Sprintf("把同一条片子分段制作，整部总长 %d 秒，各段 seconds 相加必须等于 %d。保留原来的剧情顺序、台词和素材分工，按动作收束处分段。duration 只填当前段秒数。", total, total)
	if n := namedClipCount(request); n > 0 {
		text += fmt.Sprintf("用户指定分 %d 段。", n)
	}
	return text + requestedClips(filmText(request)).note()
}

func sumParts(parts []FilmPart) int {
	total := 0
	for _, p := range parts {
		total += p.Seconds
	}
	return total
}

// Match the exact target using only lengths the models sell. Minimising
// squared lengths gives even parts, including on a sparse duration list.
// If a full script supplies a clock, cuts must lie on its boundaries.
func splitTimes(total, n int, allowed []int, ends []float64) []int {
	return (clipRequest{}).times(total, n, allowed, ends)
}

func (c clipRequest) times(total, n int, allowed []int, ends []float64) []int {
	if n < 2 || n > MaxFilmParts || total < n || total > n*MaxVideoSeconds {
		return nil
	}
	allowed = slices.Clone(allowed)
	if len(allowed) == 0 {
		for i := shortestFilm; i <= min(total, MaxVideoSeconds); i++ {
			allowed = append(allowed, i)
		}
	}
	slices.Sort(allowed)
	allowed = slices.Compact(allowed)
	valid := make([]bool, total+1)
	if len(ends) > 0 {
		for _, v := range ends {
			if v >= 0 && v <= float64(total) && v == float64(int(v)) {
				valid[int(v)] = true
			}
		}
	}
	cost := make([]int, total+1)
	cost[0] = 1
	choice := make([][]int, n)
	for i := range choice {
		choice[i] = make([]int, total+1)
		next := make([]int, total+1)
		for at, prev := range cost {
			if prev == 0 {
				continue
			}
			for _, v := range allowed {
				if v <= 0 || !c.accepts(i+1, v) {
					continue
				}
				if v > MaxVideoSeconds || at+v > total {
					break
				}
				if len(ends) > 0 && !valid[at+v] {
					continue
				}
				sum := prev + v*v
				if next[at+v] == 0 || sum < next[at+v] {
					next[at+v], choice[i][at+v] = sum, v
				}
			}
		}
		cost = next
	}
	if cost[total] == 0 {
		return nil
	}
	out := make([]int, n)
	for i := n - 1; i >= 0; i-- {
		out[i] = choice[i][total]
		total -= out[i]
	}
	return out
}

func splitSummary(parts []FilmPart, total int) string {
	times := make([]string, len(parts))
	for i, p := range parts {
		times[i] = strconv.Itoa(p.Seconds) + " 秒"
	}
	return fmt.Sprintf("全片共 %d 秒，分 %d 段，依次为 %s。当前是第 1 段。", total, len(parts), strings.Join(times, "、"))
}
