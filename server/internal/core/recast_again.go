package core

import (
	"regexp"
	"slices"
	"strings"
)

// A swap made once more, where the card can open on 复刻模式: "再来一版", "不像，
// 重新生成", "换成480p再做一个". It is an edit of the same original, whether the
// last one is only planned, was made, or did not take. Any other message after a
// work was made may be of a new one ("让图片1的人在海边跳舞"), and is read as it
// always was.

const timesMore = `[一两二三几0-9]+[次个条遍版份下张]`

var (
	// faceMissed is reportedFaceMiss in a message that goes on to ask for a plan.
	faceMissed = regexp.MustCompile(`(?:脸没有?换|脸没变|五官没变)(?:成功?|过来|掉|了)*|只换了衣服，还是原来的人`)
	// filmedAnew has a film told anew from its photos, elsewhere.
	filmedAnew = regexp.MustCompile(`重新(?:拍|做|生成)|重[拍做]`)
	// toMake is that it is to be made, asksNoMore that and what else such a
	// message has in it that asks for nothing.
	toMake     = regexp.MustCompile(`生成|复刻|翻拍|重新?|再[^加` + clauseEnd + `]{0,2}[一两二三几0-9]+[次个条遍版份]|[来做出试弄搞整跑拍抽换]`)
	asksNoMore = regexp.MustCompile(`再?换一?[遍次下]人|` + toMake.String() + `|原来|刚才|之前|(?i:ok)|[你您]|请|帮我|麻烦|给我|我?[想还]?要|我想|那就?|可以|好[的吧]?|直接|开始|继续|还是|现在|先|再|多|就|也|[按照用拿选改]着?|成|[把将过]|[这那上]一?[个条版样张次]|` + timesMore + `|一?模?一样|同样|相同|同款|同一?个?|视频|片子|方案|效果|人?脸|看看?|的|[吧了啊哦呀嘛呢]|` +
		`[@＠]?图片?[0-9]+(?:[里中上]?的?(?:这?个?人|人物|样子))?`)
	// itsSharpness is the one setting that a swap may have otherwise, as any other
	// makes another film of it; otherFilm has another original.
	itsSharpness = regexp.MustCompile(`(?i)^(?:[0-9]{3,4}p|[124]k)$`)
	otherFilm    = regexp.MustCompile(`换(?:一?[个条段])?(?:别的|其[他它]的?|另外?的?)?(?:视频|片子|原片)`)
	discontent   = regexp.MustCompile(`不(?:太)?(?:满意|理想|喜欢|行|对|好)|失败|太[假差丑]`)
)

// withoutMiss leaves out what is wrong with the last one: the original is edited
// once more, and not told anew from the photo.
func (m AgentMemory) withoutMiss(text string) string {
	if !m.Wish.opens {
		return text
	}
	return faceMissed.ReplaceAllString(text, "")
}

// onceMore: a message asks for the swap at hand again, as it is or in other
// settings, and for nothing else, nor has the user named another way for it.
func (m AgentMemory) onceMore(message string) bool {
	cast, asked := m.lastCast(), false
	if !m.Wish.opens || m.leavesOffer(message) || len(cast) == 0 || m.WithoutVideo || len(videoMentions(m.Active().Prompt)) == 0 { // told anew from the photo, it has no original
		return false
	}
	for _, line := range clauses(Compact(instructions(unmarked(message)))) {
		if otherFilm.MatchString(line) || slices.ContainsFunc(aSetting.FindAllString(line, -1), func(s string) bool { return !itsSharpness.MatchString(s) }) {
			return false
		}
		rest := aWay.ReplaceAllString(aSetting.ReplaceAllString(line, ""), "")
		if asksNoMore.ReplaceAllString(rest, "") == "" {
			asked = asked || wayIn(line) == RecastWay || aSetting.MatchString(line) || toMake.MatchString(strings.ReplaceAll(rest, "原来", ""))
		} else if setsOnly(line) {
			asked = true
		} else if !SmallTalk(line) && !complains(line) && !discontent.MatchString(line) && wayIn(line) == "" && asksElse(line, cast, line) {
			return false
		}
	}
	return asked
}
