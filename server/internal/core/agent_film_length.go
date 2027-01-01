package core

import (
	"regexp"
	"strconv"
	"strings"
)

// How long a film a message asks for. Not every time in it is that of the film:
// what is sold takes some ("30分钟充满80%"), what is told does ("每天5-10分钟完成"), and
// so does a breath between two words ("停约0.45秒"). One beside a word for the film
// goes before the others, and in a script, where most are like that, only it counts.

const (
	filmLong  = `[0-9一二两三四五六七八九十半.]+\s*个?(?:分钟?半?|秒钟?|s|min)(?:钟|[0-9零一二两三四五六七八九十]+秒)?`
	filmBrief = 100 // letters: a longer message is a script, or has one in it
	filmTo    = `[-–—~～到至]`
	filmNum   = `[0-9一二两三四五六七八九十半.]+`
)

var (
	filmMinutes = regexp.MustCompile(`(半|[0-9]+(?:\.[0-9]+)?|[一二两三四五六七八九十]+)\s*个?(?:分钟|分(?:半|[0-9零一二两三四五六七八九十]+秒)|min(?:ute)?s?\b)(半)?`) // not seedance 2.0 mini
	filmSecs    = regexp.MustCompile(`([0-9]{2,4})\s*(?:秒|s\b|sec)`)
	filmEach    = regexp.MustCompile(`每一?([段集条个])` + filmRest + `{0,4}?([0-9]+)\s*(?:秒|s)`)
	filmPieces  = regexp.MustCompile(`(?:^|[^第0-9一二两三四五六七八九十])([0-9]+|[二两三四五六七八九十]+)\s*[段集]`)

	// "把这条3分钟的视频剪成1分钟": how long one is, or is to be cut to.
	filmHas = regexp.MustCompile(`(?:[这那]一?[条个段部]|(?:上传|发|传|拍)(?:过?来)?[的了](?:一?[条个段])?)\s*` + filmLong + `(?:长的?|的)?(?:长)?(?:视频|片子|素材|录像|原片)|(?:视频|片子|素材|录像|原片)(?:一共|总共)?有\s*` + filmLong + `|(?:剪|裁|截|缩|压|精简|浓缩)(?:辑|短|减|缩)?(?:成|到|至|为|出|在|[一个条段]){0,4}\s*` + filmLong)

	// besideTime is what stands before the time of something else, and timeFor what
	// comes after it. The two ends of a range are read as one.
	besideTime = regexp.MustCompile(`(?:每隔?|(?:每|当|一)[天日晚周次]|天天|等[了待]?|迟到了?|提前|[距离][^` + clauseEnd + `0-9]{0,8}|相?[差隔]|[只还]剩下?|倒计时|步行|走路|骑车?|开车|车程|路程|[节堂]课|(?:^|[^是])不(?:是|要|用|需要|想要)(?:做|拍|弄|搞)?成?)(?:了|约|大约|大概|只|只要|只需|只用|需要?|仅|花|用|用时|耗时|练习?|学习?|做|走|跑|睡|看|刷|最后|的)*$`)
	timeFor    = regexp.MustCompile(`^(?:左右|多|上下|以?内|之内|的?时间|[，,\s]|就|即|便|可以?|才|能够?|会|要|轻松|快速|全部|自动)*(?:充|做[完好熟]|完成|搞定|出[餐锅炉]|[见起]效|到[达家店账货]|到(?:$|[^` + clauseEnd + `]{0,2}[的了])|送[达到]|上门|泡[好开软]|煮|蒸|炖|熬|熟|放凉|晾干|吹干|睡着|入睡|循环|提示|提醒|一次|一[班趟]|过去|前(?:$|[^面])|后(?:$|[^面])|[之以][前后]|车程|路程|热度)`)
	rangeFrom  = regexp.MustCompile(filmNum + `\s*(?:分钟?|秒钟?|s)?\s*` + filmTo + `{1,2}\s*$`)
	rangeTo    = regexp.MustCompile(`^\s*` + filmTo + `{1,2}\s*` + filmNum + `\s*(?:分钟?|秒钟?|s)`)
	oneOption  = regexp.MustCompile(`[0-9]\s*(?:分钟?|秒钟?|s)?\s*[/、|]\s*$`) // 15/30/60秒

	saysFilm = regexp.MustCompile(`视频|短?剧|影片|电影|短片|长片|[样成正]片|片[子长]|(?:宣传|广告|纪录|科普)片|动画|漫画|故事|时长|长度|[全总]长|总[共计时]|合计|共计|一共|[全总]程|整[个条体部支]|成品|生成|制作|输出|[拍剪]|控制在|定[为在成]|设[为成定]|mv|vlog|(?:做|来|要|出|写)(?:一?[个条部支集段份])(?:大?约|差不多)?$|(?:做|弄|[做拍加写弄]到)(?:大?约|差不多)?$`)
	itsPart  = regexp.MustCompile(`[集段版]`)
	fewWords = regexp.MustCompile(`大?约|大概|左右|差不多|以?内|[要做的就行好了吧吗呢啊请那先总共在钟足够来一个条给我想]|可以|不?超过|[横竖]屏|[0-9]+\s*[:：]\s*[0-9]+|[0-9]+[pPkK]`)
	// wantsTime opens a clause that has nothing before such a time ("需要3分钟", "时间：3分钟").
	wantsTime = regexp.MustCompile(`^(?:我|视频|片子|总|大约|大概)*(?:时间|需要|最好|尽量|想要|希望)(?:是|为|做|拍|[：:])?\s*$`)
)

// FilmSeconds is the longest length a request speaks of, 0 for none:
// 3分钟, 1分半, 6段每段30秒.
func FilmSeconds(q string) int {
	most, _ := filmLengths(q)
	return most
}

// filmLengths is the longest length asked for, and the longest time named at all.
func filmLengths(q string) (most, named int) {
	q = rejectedSeries.ReplaceAllString(outputSettings(filmText(q)), "")
	order := requestedClips(q)
	q = filmHas.ReplaceAllString(q, "")
	likely := 0
	see := func(at []int, seconds int) {
		if rejectsTime(q[:at[0]], q[at[1]:]) {
			return
		}
		named = max(named, seconds)
		switch may, says := ofTheFilm(q[:at[0]], q[at[1]:]); {
		case says:
			most = max(most, seconds)
		case may:
			likely = max(likely, seconds)
		}
	}
	for _, at := range filmMinutes.FindAllStringSubmatchIndex(q, -1) {
		whole, count := q[at[0]:at[1]], q[at[2]:at[3]]
		n, err := strconv.ParseFloat(count, 64)
		if count == "半" {
			n = 0.5
		} else if err != nil {
			n = float64(filmNumber(count))
		}
		seconds := n * 60
		_, rest, _ := strings.Cut(whole, "分")
		if strings.HasPrefix(rest, "半") || at[4] >= 0 {
			seconds += 30
		} else if rest, found := strings.CutSuffix(rest, "秒"); found {
			seconds += float64(filmNumber(strings.TrimPrefix(rest, "零")))
		}
		see(at, int(seconds))
	}
	for _, at := range filmSecs.FindAllStringSubmatchIndex(q, -1) {
		if before := tailOf(q[:at[0]], 2); !digitAt(q, at[0]-1) && (len(before) < 2 || before[1] != '.' || !digitAt(before, 0)) {
			see(at, filmNumber(q[at[2]:at[3]]))
		}
	}
	if from, to := scriptRun(q); to > 0 {
		most = max(most, int(to-from+0.5))
	}
	if order.total > 0 && (order.specified() || separateClips(q)) {
		return order.total, max(order.total, named)
	}
	if each, pieces := filmEach.FindStringSubmatch(q), filmPieces.FindStringSubmatch(q); each != nil && pieces != nil && eachClipNamed(q) {
		most = max(most, filmNumber(each[2])*filmNumber(pieces[1]))
	}
	if most == 0 && lettersIn(q) <= filmBrief {
		most = likely
	}
	return most, max(most, named)
}

// ofTheFilm: the time between these two may be how long the film is to be, and is
// said to be.
func ofTheFilm(before, after string) (may, says bool) {
	ranged := rangeFrom.MatchString(before)
	before, after = rangeFrom.ReplaceAllString(before, ""), rangeTo.ReplaceAllString(after, "")
	if besideTime.MatchString(before) || usedFor.MatchString(before) || timeFor.MatchString(after) || oneOption.MatchString(before) {
		return false, false
	}
	if at := strings.LastIndexAny(before, clauseMarks+"\t"); at >= 0 {
		before = strings.TrimLeft(before[at:], clauseMarks+"\t")
	}
	if at := strings.IndexAny(after, clauseMarks+"\t"); at >= 0 {
		after = after[:at]
	}
	near := tailOf(before, 12) + "…" + string([]rune(after)[:min(len([]rune(after)), 10)])
	return true, saysFilm.MatchString(near) || !ranged && itsPart.MatchString(near) || saysFilm.MatchString(tailOf(before, 12)) || wantsTime.MatchString(before) || lettersIn(fewWords.ReplaceAllString(before+after, "")) == 0
}

// scriptRun is the run of seconds a script tells ("0-5s …", "5-10s …"), with one
// between two steps at most ("0-3秒", "4-8秒"); zeros for none.
func scriptRun(q string) (from, to float64) {
	steps := 0
	for _, r := range memoryRange.FindAllStringSubmatchIndex(q, -1) {
		switch a, b := rangeAt(q, r); {
		case b <= a:
		case steps > 0 && a >= to && a <= to+1:
			to, steps = b, steps+1
		case steps < 2:
			from, to, steps = a, b, 1
		}
	}
	if steps < 2 {
		return 0, 0
	}
	return from, to
}
