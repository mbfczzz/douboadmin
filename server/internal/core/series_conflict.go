package core

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	declinedSeries = regexp.MustCompile(`(?:不要|不需要|不是|不用|不做|不想|别|取消|无需|不)(?:再|要|做|拍|分成|写成|做成|拍成|用|给我|搞|搞成)*(?:分集|多集|续集|连续剧|长剧|连载|长视频|长片)`)
	separateWorks  = regexp.MustCompile(`互不(?:相关|关联|相连|相干)|(?:两个?|[2-9二三四五六七八九十]个?)(?:独立|不同)(?:的|创意|风格)*(?:视频|短片|广告|创意)|不同创意各|不是连续剧|(?:做|拍|要|给我)[两二三四五六七八九十2-9]个(?:短)?视频[，,]每个`)
	oneFinished    = regexp.MustCompile(`(?:一条|一个|一部)[^，。；！？\n]{0,10}(?:完整|一次性)|不(?:要|用|必)?分集|不(?:要|用)?拆成多条|一条拍完|一条做完`)
)

// A wrong part/film on an ordinary turn bypasses the usual series timing
// checks. Never offer a partial episode in place of a requested single
// work or present several independent drafts as a continuing series.
func (m AgentMemory) SeriesConflict(reply string, in JobInput) string {
	if in.filmStep() != nil || in.AgentTurn == nil || !in.AgentTurn.Film || m.Film != nil || m.Draft.Part != 0 ||
		!strings.Contains(reply, `"part"`) || AgentTextOnly(in.Prompt) {
		return ""
	}
	p, meta, at := lastFilmPlan(reply)
	if at == nil || readPart(meta.Part) != 1 || p.Kind == "image" || p.Kind == "图片" || p.EditVideo != "" || len(p.FaceReplacement) > 0 {
		return ""
	}
	f := readFilm(meta.Film)
	if f == nil || len(f.Parts) < 2 {
		return ""
	}
	text := filmText(in.Prompt)
	if separateWorks.MatchString(text) || filmSeveral.MatchString(text) {
		return "你要的是独立作品，这版却把它们写成了连续分集。请回复「分别出独立方案」，按每条视频单独安排。"
	}
	if AsksInOne(in.Prompt) || oneFinished.MatchString(text) || singleTake(text) {
		return "你要求整条拍完，这版只写了第一段。请回复「出完整的一条视频方案」，保留全部内容。"
	}
	order := requestedClips(text)
	if order.count == 0 {
		n := len(orderedTime.FindAllString(text, MaxFilmParts+1))
		if n >= 2 && n <= MaxFilmParts {
			order = requestedClips(fmt.Sprintf("分%d段，%s", n, text))
		}
	}
	if order.count > 0 && (len(f.Parts) != order.count || !order.matches(f.Parts)) {
		return "这版大纲和指定的分段时间不一致。请回复「按我的分段时间重写」，保留原顺序。"
	}
	want := order.total
	if want == 0 && !order.specified() {
		var spec MemorySpec
		if spec.adjust(in.Prompt) == lengthNamed {
			want = spec.Duration
		}
	}
	if got := sumParts(f.Parts); want > 0 && got != want {
		return fmt.Sprintf("你指定的是 %d 秒，这版大纲合计 %d 秒。请回复「整条 %d 秒重排」，按总时长重新安排。", want, got, want)
	}
	return ""
}
