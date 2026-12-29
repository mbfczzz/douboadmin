package core

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

// RecastWish is what the user has said of the work at hand, in any message of
// it, that tells whether 复刻模式 is best for it (agent_recast_best.go): what
// those models cannot do, and which way of making it was named
// (recast_way.go). Their film is as long as the original, in its frame and with
// its other people.
type RecastWish struct {
	Other   bool   `json:",omitempty"` // another way was named, or 复刻模式 turned down
	Offered bool   `json:",omitempty"` // the plan at hand has 复刻模式 as recommended, and not as asked for
	Broke   bool   `json:",omitempty"` // the last job ended in an error there
	Trims   bool   `json:",omitempty"` // a part of the original goes, or it is to be shorter or longer
	Anew    bool   `json:",omitempty"` // the others are to be new people too
	AtMost  bool   `json:",omitempty"` // Seconds is the most there may be
	Seconds int    `json:",omitempty"` // the length asked for, or notRead
	Frame   string `json:",omitempty"` // the frame asked for ("16:9", "横"), or anyFrame
	Said    string `json:",omitempty"` // the end of all that was said
	opens   bool   // the card of this turn can open on 复刻模式: see OnCard
}

// OnCard is the memory of a turn whose plan is shown on a card that can open on
// 复刻模式. Any other client is answered as it always was.
func (m AgentMemory) OnCard(opens bool) AgentMemory {
	m.Wish.opens = opens
	return m
}

// Spoken of in words that are not read here: the plan tells what was meant.
const (
	notRead  = -1
	anyFrame = "?"
	saidMost = 600
)

const endOfIt = `(?:片头|片尾|开头|结尾|[前后]面?半段?|最后(?:一?个?镜头|几?[0-9一二两三四五六七八九十]*秒)?|[前后]面?(?:几|[0-9一二两三四五六七八九十]+)秒)`

var (
	// trims asks for another length without saying how long ("剪短一点", "只要
	// 前半段", "片尾不要"), unless uncut or ownLength keeps it.
	trims = regexp.MustCompile(`[剪截裁掐缩压拉][短长掉到成去一]|[剪截]取|压缩|精简|(?:时长|时间|视频|片子)[^` + clauseEnd + `换的]{0,3}[短长](?:$|[一些点了吧` + clauseEnd + `])|(?:^|[` + clauseEnd + `再剪])[短长]一?[点些]|加长|延长|减半|翻倍|[要做成]一半|太长了|` +
		`(?:去掉|删掉?|不要|切掉?)[^` + clauseEnd + `]{0,4}` + endOfIt + `|` + endOfIt + `[^` + clauseEnd + `]{0,4}(?:不要|不用|去掉|删|剪|就行|就够)|(?:保留|只[要留用取做])[^` + clauseEnd + `]{0,2}(?:` + endOfIt + `|[前后]面?[^` + clauseEnd + `]{0,3}镜头)|后面的[^` + clauseEnd + `人]{0,4}(?:去掉|不要|删)|从第?[^` + clauseEnd + `]{1,4}秒开始`)
	uncut     = regexp.MustCompile(`(?:不|别|勿|无需)(?:要|用|能|再|许|做)*(?:剪|截|裁|掐|缩|压缩|加长|延长)[^` + clauseEnd + `]*`)
	ownLength = regexp.MustCompile(`原(?:来|片|视频)?的?(?:时长|长度)|(?:时长|长度)[^` + clauseEnd + `]{0,4}(?:不变|原|一样|一致)|原[^` + clauseEnd + `]{0,3}一样长|完整的?(?:长度|时长|视频|原片|版)`)
	ofLength  = regexp.MustCompile(`时长|长度|(?:[0-9一二两三四五六七八九十半几多]\s*)(?:秒|分钟|[sS]\b)|一半|前半|后半|` + endOfIt)
	atMost    = regexp.MustCompile(`以内|之内|不(?:要)?超过|别超过|最多|[小少]于`)

	upright   = regexp.MustCompile(`(?:不|别)(?:要|用|是|做成?)*[横竖]|[横竖](?:屏|版|向|构图|画面|过来|着的|的(?:$|[` + clauseEnd + `]))|画幅改[横竖]`)
	exactOnes = regexp.MustCompile(`[0-9]{1,2}(?:\.[0-9]+)?\s*[:：]\s*[0-9]{1,2}`)
	ownFrame  = regexp.MustCompile(`原(?:来|片|视频)?的?(?:比例|画幅|尺寸)|(?:比例|画幅|尺寸)[^` + clauseEnd + `]{0,4}(?:不变|原|一样|一致)`)
	ofFrame   = regexp.MustCompile(`正方|方形|方的|宽屏|宽银幕|比例|画幅|尺寸|(?:[0-9]+|[一二三四九]|十六)\s*[比:：]\s*(?:[0-9]+|[一二三四九]|十六)`)

	// othersAnew leaves the others to the model ("其他人物自己生成", "男主随意选")
	// or has none of them stay ("其他人脸也换掉"), and othersStay takes that back. ownPicture is of
	// the user's own photo.
	othersAnew = regexp.MustCompile(`(?:其[他它余]|别的|剩下|另外?|旁边|对面|对方|配角|路人|群众|小孩|[男女](?:主|的|人|生|孩))[^` + clauseEnd + `]{0,6}?(?:自己|自行|随[意便机]|你们?|模型|系统|(?i:ai))[^` + clauseEnd + `]{0,3}(?:生成|选|安排|定|发挥|换|办|找|人物)|` +
		`(?:其[他它余]|别的人?|对方)[^` + clauseEnd + `]{0,4}(?:随[意便机]|不限)(?:$|[` + clauseEnd + `])|(?:其[他它余]|别的|所有|旁边|路)[^` + clauseEnd + `]{0,3}(?:人|脸)[^` + clauseEnd + `]{0,3}(?:不要|不能|别)[^` + clauseEnd + `]{0,4}(?:原片|原视频|原来)|不(?:要|能)出现原[^` + clauseEnd + `]{0,4}(?:任何|其他)人|` +
		`(?:其[他它余]|别的|旁边|周围|路)的?(?:人物?|角色|人?脸)的?脸?[也都全要得一起]{0,4}(?:换(?:脸|[掉了]|一[张个])|更换|替换(?:掉|$|[` + clauseEnd + `]))`)
	othersStay = regexp.MustCompile(`其[他它余][^` + clauseEnd + `]{0,6}(?:不变|不动|不用?换|保留|保持|原来|原样|照原|按原)|[只仅之](?:需要?|要)?(?:替换|更换|换)掉?(?:视频|原片|里面?|中|的)*(?:[男女](?:主|的|生|人|孩)|主角|主播|博主)`)
	ownPicture = regexp.MustCompile(`自己[^` + clauseEnd + `]{0,4}生成的(?:图|照|人物|模特|形象)`)
)

// filmSounds has the film keep its own sound ("声音还是原视频的声音", "要原声"),
// which is nothing to change.
var filmSounds = regexp.MustCompile(`(?:(?:说话|讲话)?` + filmSound + `[^` + clauseEnd + `换改加配]{0,4}?)?(?:还是|就|用|要|是|按|沿用|保留)*(?:(?:原(?:来|片|视频|有|先|始|本)?|视频[里中]?(?:原来)?)的?` + filmSound + `|原声)(?:说话|就[行好]|即可|就可以)?`)

// itStays is what else such a clause has in it: with anything more it may ask for
// another sound, or for none ("原声消掉", "原声小一点").
var itStays = regexp.MustCompile(`请|把|将|都|也|全部|继续|依然|仍然?|保留|保持|沿用|使?用|要|还是|就|是|按照?|跟|和|不(?:要|用|需要?)?[变动改换]|一[样致]|[说讲]话|的|[吧了啊哦呢好行]|可以|即可`)

func withoutFilmSound(q string) string {
	for _, part := range clauses(q) {
		rest := filmSounds.ReplaceAllString(part, "")
		if left := itStays.ReplaceAllString(Compact(rest), ""); rest != part && (left == "" || isSomebody(left)) {
			q = strings.Replace(q, part, rest, 1)
		}
	}
	return q
}

// hear takes in one more message of the work. at: the plan at hand is of
// 复刻模式.
func (w *RecastWish) hear(message string, at bool) {
	w.hearWay(message, at)
	said := instructions(unmarked(message))
	all := []rune(strings.TrimSpace(w.Said + "\n" + said))
	w.Said = string(all[max(0, len(all)-saidMost):])
	w.hearLength(said)
	w.hearFrame(said)
	if othersAnew.MatchString(ownPicture.ReplaceAllString(said, "")) {
		w.Anew = true
	} else if othersStay.MatchString(said) {
		w.Anew = false
	}
}

// patient is of how long it takes to make, not of the film.
var patient = regexp.MustCompile(`[^` + clauseEnd + `]*(?:没关系|没事|无所谓|不急|生成时间|等|分钟[^` + clauseEnd + `]{0,3}太[长久慢]|[能会](?:生成|做)?(?:出来?|好|完)[吗么不])[^` + clauseEnd + `]*`)

func (w *RecastWish) hearLength(said string) {
	said = patient.ReplaceAllString(said, "")
	var now MemorySpec
	now.adjust(said)
	switch left := uncut.ReplaceAllString(said, ""); {
	case now.Duration > 0:
		w.Seconds, w.AtMost, w.Trims = now.Duration, atMost.MatchString(said), false
	case left != said, ownLength.MatchString(said):
		w.Seconds, w.Trims = 0, false
	case trims.MatchString(left):
		w.Trims = true
	case w.Seconds == 0 && ofLength.MatchString(said):
		w.Seconds = notRead
	}
}

func (w *RecastWish) hearFrame(said string) {
	var now MemorySpec
	now.adjust(said)
	ways := upright.FindAllString(said, -1)
	switch {
	case now.Ratio != "" && exactOnes.MatchString(said):
		w.Frame = now.Ratio
	case ownFrame.MatchString(said):
		w.Frame = ""
	case len(ways) > 0 && !strings.ContainsAny(ways[len(ways)-1], "不别"):
		w.Frame = "竖"
		if strings.Contains(ways[len(ways)-1], "横") {
			w.Frame = "横"
		}
	case w.Frame == "" && ofFrame.MatchString(said):
		w.Frame = anyFrame
	}
}

// beyond: some of it is not to be had in 复刻模式, for a work on this original
// that comes out this long and in this frame otherwise.
func (w RecastWish) beyond(of Original, seconds int, ratio string) bool {
	if w.Trims || w.Anew {
		return true
	}
	frame := w.Frame
	if frame == anyFrame {
		frame = ratio
	}
	switch {
	case of.Frame <= 0 || frame == "":
	case frame == "横" || frame == "竖":
		if of.Frame > 1.05 && frame == "竖" || of.Frame < 0.95 && frame == "横" {
			return true
		}
	default:
		wide, high, _ := strings.Cut(frame, ":")
		a, _ := strconv.ParseFloat(wide, 64)
		if b, _ := strconv.ParseFloat(high, 64); a > 0 && b > 0 && math.Abs(math.Log(a/b/of.Frame)) > 0.14 {
			return true
		}
	}
	n := w.Seconds
	if n == notRead {
		n = seconds
	}
	more := float64(n) - of.Seconds
	return n > 0 && of.Seconds > 0 && (more < -1.5 || more > 1.5 && !w.AtMost)
}
