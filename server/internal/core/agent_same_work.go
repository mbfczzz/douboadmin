package core

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// Talk in a project goes on. 台词短一点 and 背景换到海边 are of the work at hand,
// and so is a photo sent with 用这张 after the Agent asked for it. A work of its
// own begins where one is asked for by what it is about (做一条咖啡广告), where
// the user says so (重新开始), or with another video to change.

const (
	pieceOf    = `(?:一?[个条张段份套组部支幅篇首版]|[几两三四五六七八九十0-9]+\s*[个条张段份套组部支幅篇首版])`
	pieceNamed = `(?:短视频|视频|短片|广告片?|宣传片|大片|短剧|动画|海报|图片?|照片|插画|封面|写真|主图|套图|口播|(?i:vlog)|文案|脚本|剧本|提示词)`
)

var (
	asksPiece = regexp.MustCompile(`(?:(?:做|拍|剪|制作|设计|创作|生成|写|画)(?:` + pieceOf + `|一下|关于)?|(?:来|出|弄|搞|整|要)` + pieceOf + `|关于)(?P<about>[^，。；！？,;!?\n]{0,30}?)` + pieceNamed)
	// What a piece is like, or made with, says nothing of what it is about.
	pieceLike = regexp.MustCompile(`[@＠]?(?:图片?|照片|视频|音频|成片)\s*[0-9０-９]+(?:[里中]?的)?|[这那](?:[一两几]?[个条张段些]|样)?|\d+\s*(?:秒钟?|分钟?|s)|\d+\s*[:：比]\s*\d+|(?i:[0-9]+[pk])|` +
		`竖[屏版]|横[屏版]|高清|完整|新|好看|漂亮|高级|精美|简单|真实|自然|搞笑|有趣|吸引人|(?:更|再)[^的，。]{1,4}|一样|类似|相同|同样|同款|这种|出来|完成|给我|帮我|需要|想要|可以|直接|关于|有|带|好|成|完|到|在|上|里|中|下|了|过|的|地|得|个|一|用|根据|参考|按`)
	// What was said before is needed to read the message.
	saidBefore = regexp.MustCompile(`刚[才刚]|上面|前面|之前|以前|上一|那[张个条]|还是`)
)

// asksOwn: a piece is asked for (asked), by what it is about (own).
func asksOwn(q string) (asked, own bool) {
	for _, g := range asksPiece.FindAllStringSubmatch(instructions(q), -1) {
		about := pieceLike.ReplaceAllString(g[asksPiece.SubexpIndex("about")], "")
		asked, own = true, own || len([]rune(strings.TrimSpace(about))) > 1
	}
	return asked, own
}

// looksOnly: what a message brings is to be looked at, nothing made of it yet.
func looksOnly(q string) bool {
	lead := requestLead(q)
	asked, _ := asksOwn(lead)
	return (analysisContext(lead) || adviceOnly(q)) && !asked && !wantsCard(lead) && !AgentFaceIntent(lead, true) && !replacesWithMaterial(lead)
}

// NewBrief: a message begins a work of its own, and the talk before it is
// not read again. It is where the message may be of that talk: 用这张图做一张
// 海报 does not say of what.
func (m AgentMemory) NewBrief(in JobInput, names map[string]string) bool {
	q := strings.TrimSpace(in.Prompt)
	if m.fresh || freshBrief(instructions(q)) || m.Film == nil && len(m.ofKind("视频")) > 0 && photoStoryboard(in, names) {
		return true
	}
	if m.Active().JobID == "" || !m.begins(in, names) || looksOnly(q) || saidBefore.MatchString(q) {
		return false
	}
	_, own := asksOwn(q)
	return own || m.newScript(in, names) || len(m.lastCast()) > 0 || len(TurnFiles(in, names, "视频")) > 0
}

// begins: nothing set for the last work holds for what a message brings. With
// no work yet, all that was said is of the one to come.
func (m AgentMemory) begins(in JobInput, names map[string]string) bool {
	q := strings.TrimSpace(in.Prompt)
	if len(in.Assets) == 0 || m.Film != nil && !m.Aside() || in.filmTurn() && GoesOn(q, false) || GoesBack(q) {
		return false // a picture for the next part of a drama, or for a plan from before
	}
	video := len(TurnFiles(in, names, "视频")) > 0
	if video && m.otherOriginalOf(in, names) != "" {
		return false
	}
	if in.AgentTurn != nil && in.AgentTurn.Made != "" && !video {
		return false // a picture made here: what was said of it still holds
	}
	if containsAny(q, "原片", "原视频", "刚才", "上一", "之前", "替换", "换成", "换脸", "换掉", "加到", "沿用", "接着", "继续", "一起用", "原来的", "刚上传的那", "视频里", "视频中") {
		return video
	}
	for _, label := range AgentReferencedNames(q, "") {
		for id, name := range names {
			if label == name && !slices.Contains(in.Assets, id) {
				return false
			}
		}
	}
	return !m.goesOn(in, names) || m.newScript(in, names)
}

// revises: what a message says is of the last work, or may be: all but a piece
// of its own, a question beside it and small talk.
func (m AgentMemory) revises(q string) bool {
	_, own := asksOwn(q)
	return m.follows(q) || m.Active().JobID != "" && !own && !freshBrief(instructions(q)) && !sideRequest(q) && !SmallTalk(q)
}

// otherWork asks for a piece of its own ("用这张图做一条视频"), or for the
// picture itself to be changed ("把这张图变成动漫风格").
var otherWork = regexp.MustCompile(`(?:做|拍|剪|出|制作|设计|创作|生成)(?:一?[个条张段份套组部支幅]|[几两三0-9])|[写画来]一?[条张段份首篇幅部支]|` +
	`文案|脚本|分镜|海报|写真|主图|套图|封面|详情页|广告|宣传|提示词|复刻|分析|头像|壁纸|表情包|证件照|模特图|试穿|短片|短剧|动画|(?:` + photoWord + `|[这那]张)[的\p{Zs}]*(?:[变改修抠转]|放大|高清|动起来)`)

// goesOn: what a message brings is for the work at hand: the last swap ("给女主
// 穿这件衣服", "用这张更清楚的"), though it speaks of no change to it, or the
// piece being planned ("手机上显示这个活动套餐", "参考这个视频的运镜").
func (m AgentMemory) goesOn(in JobInput, names map[string]string) bool {
	q, video := instructions(in.Prompt), len(TurnFiles(in, names, "视频")) > 0
	if len(m.lastCast()) > 0 {
		return !video && !otherWork.MatchString(q) && outputFormat(q) == "" && !AgentTextOnly(q) && !sideRequest(q) && !complains(q)
	}
	asked, own := asksOwn(q)
	return !own && !looksOnly(q) && !(asked && m.Active().JobID != "") && !(video && (m.Active().Edit != "" || AgentRemakeEdit(q, true)))
}

// anotherWork: what a message was answered with is no version of the last
// work, but a piece of its own.
func (m AgentMemory) anotherWork(q string, now MemoryWork) bool {
	was := m.Active()
	if was.JobID == "" || now.JobID == "" {
		return false
	}
	asked, own := asksOwn(q)
	switch shared := sharedText(was.Prompt, now.Prompt); {
	case freshBrief(instructions(q)), was.otherOriginal(now):
		return true
	case own:
		return shared < 0.45
	case asked, m.follows(q): // 再做一张海报: of what was talked of
		return false
	default:
		return shared < 0.2
	}
}

// otherOriginal: a plan changes another video than the last one did.
func (w MemoryWork) otherOriginal(now MemoryWork) bool {
	was, videos := videoMentions(w.Prompt+"\n@"+w.Edit), videoMentions(now.Prompt+"\n@"+now.Edit)
	return (now.Edit != "" || len(renderedPortraits(now.Prompt)) > 0) && len(videos) > 0 &&
		!slices.ContainsFunc(videos, func(name string) bool { return slices.Contains(was, name) })
}

// sharedText is how much of the shorter of two prompts the other one has, by
// pairs of characters: a revision keeps most of them, however it is worded.
func sharedText(a, b string) float64 {
	pairs := func(text string) map[string]bool {
		var last rune
		out := map[string]bool{}
		for _, r := range text {
			if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
				continue
			}
			if last != 0 {
				out[string([]rune{last, r})] = true
			}
			last = r
		}
		return out
	}
	was, now := pairs(a), pairs(b)
	if len(was) > len(now) {
		was, now = now, was
	}
	if len(was) == 0 {
		return 0
	}
	n := 0
	for pair := range was {
		if now[pair] {
			n++
		}
	}
	return float64(n) / float64(len(was))
}
