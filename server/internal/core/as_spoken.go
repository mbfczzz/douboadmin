package core

import "regexp"

// How a wish on the sound comes in when it is dictated, or typed in a hurry:
// with words that only fill the pauses ("那个声音这块换成男声"), under a name that
// the same keys gave ("声因", "南声"), or with the voice that is wanted right
// after the one that is not ("不要原声，用男的").

// heardName is what such a wish is on, or what else lies over the picture.
const heardName = `(?:声音|配音|人声|原声|背景音乐|音乐|字幕|水印)`

var (
	// pauses come before a wish, justSaid behind its verb ("把那个声音"), thisPart
	// says no more than the name itself, trails ends a swap as people talk
	// ("换成图片1嘛然后…").
	pauses   = regexp.MustCompile(`(^|[` + clauseEnd + `\s]|然后|还有|另外)(?:(?:嗯+|呃+|额+|那什么|那个|也?就是说?|我是说|的?意思是)[，,\s]*)+([把将]?` + heardName + `)`)
	justSaid = regexp.MustCompile(`([把将]|去[掉除]|删[掉除]|[换关]掉)那个(` + heardName + `)`)
	thisPart = regexp.MustCompile(`(` + heardName + `)(?:这一?块儿?|方面|部分|这边)(?:的话|呢|嘛)?`)
	trails   = regexp.MustCompile(`(图片?\s*[0-9]+|照片)[嘛哈啊呀呢吧哦]+(然后|还有|另外|同时|再|[把将]|` + heardName + `)`)
	// sameKeys are names given by the same keys, each with what was meant.
	sameKeys = []struct {
		typed *regexp.Regexp
		meant string
	}{
		{regexp.MustCompile(`声因`), "声音"},
		{regexp.MustCompile(`(^|[^男女学先原新花陌考医师])生音([^乐效频响箱像色轨]|$)`), "${1}声音$2"}, // not 女生音色, 学生音乐
		{regexp.MustCompile(`(^|[^单多美公复欧一二三四五六七八九十百千万0-9])[元圆]声([^音]|$)`), "${1}原声$2"},
		{regexp.MustCompile(`(^|[^河湖云海越西东济岭])南声`), "${1}男声"},
	}
	// insteadOf is the voice wanted for the one that a clause before refuses.
	insteadOf = regexp.MustCompile(`((?:不想?要|别[用要]|不用|去[掉除])(?:原声|声音|[男女]声|原来的声音|原视频的声音)|(?:声音|原声|[男女]声)[^` + clauseEnd + `]{0,8}(?:不想?要|别用|不用|去[掉除])[^` + clauseEnd + `]{0,6})([，,\s]+)(要|用|[换改变]成?|[改换]用)个?([男女])的($|[` + clauseEnd + `\s])`)
)

// asSpoken is a text outside of quotes in the words that the rules know.
func asSpoken(text string) string {
	for _, slip := range sameKeys {
		text = slip.typed.ReplaceAllString(text, slip.meant)
	}
	text = trails.ReplaceAllString(text, "$1，$2")
	text = justSaid.ReplaceAllString(pauses.ReplaceAllString(text, "$1$2"), "$1$2")
	return insteadOf.ReplaceAllString(thisPart.ReplaceAllString(text, "$1"), "$1$2$3${4}声$5")
}
