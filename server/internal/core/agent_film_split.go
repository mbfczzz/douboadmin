package core

import (
	"regexp"
	"strings"
)

// "分段" is said of two things: a film in several videos, one after another, and
// the shots of one plan told apart. "分段发给我看", "台词也写进你的分段里" and "不要
// 分段" are of the plan: no drama begins with them.

const (
	tellsApart = `(?:分(?:成|为)?(?:` + filmCount + `)?段|一段一段)(?:[地的]|再|先|都|来|详细|全部)*(?:发|给我(?:发|看|说|讲|写出来|列|$|[^\p{Han}])|写(?:出|清|给)|列|说|讲|展示|看)`
	noSplit    = `(?:不要|别|不用|不必|无需|没必要|不)(?:再|给我|把|将|这条|这个|视频|成片|片子)*(?:分|拆)(?:成|为|开)?(?:几|[一二两三四五六七八九十0-9]+)?段`
	planShots  = `(?:每一?个?|各个?|你的?|那些?|这些?|运镜|镜头|逐)分段(?:[^0-9一二两三四五六七八九十做拍生]|$)|分段(?:里|的?(?:口播|台词|脚本|文案|提示词|描述|内容|说明))|你?分的段`
)

var inRows = regexp.MustCompile(noSplit + `|` + tellsApart + `|` + planShots)

var writingParts = regexp.MustCompile(`分(?:成|为)?(?:` + filmCount + `)?段(?:来|分别|先)?(?:朗读|念|读|写(?:文案|台词|剧本|脚本|故事|出来|出|[，,。；;]))`)

func splitWriting(q string) bool {
	if !writingParts.MatchString(q) {
		return false
	}
	q = scopeDirections(q)
	return writingParts.MatchString(q) && !makeClips.MatchString(q) && !independentClips.MatchString(q)
}

// ofFilms is what a message says of films, without what is on the shots of a plan.
func ofFilms(q string) string {
	if strings.Contains(q, "集") {
		q = episodeHint.ReplaceAllString(q, "…")
	}
	return inRows.ReplaceAllString(q, "…")
}
