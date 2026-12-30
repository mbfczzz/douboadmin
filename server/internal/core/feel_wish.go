package core

import (
	"regexp"
	"slices"
	"strings"
)

// "表情一定要真实，有萌萌的感觉": how somebody is to look and feel is a wish as
// much as "背景换到海边", and goes into a plan whose model left it out.

var (
	feelWords = regexp.MustCompile(`表情|神态|神情|眼神|笑容|情绪|可爱|萌|[有要]\p{Han}{1,8}的?感觉`)
	feelAsks  = regexp.MustCompile(`要|必须|更|自然|真实|生动|丰富|到位|可爱|萌|甜|温柔|开心|细腻|灵动`)
	feelNot   = regexp.MustCompile(`图|照片|原[片视来]|不[变改]|保[留持]|文案|台词|说|语速|语气|声|模式|方案|视频[0-9]|[吗？?]|为什么|怎么|没|要是|如果|假如|重[新做来]|假人|但|不要|别|不`)
	// musicStays keeps the original's music in words of its own.
	musicStays = regexp.MustCompile(`(?:音乐|配乐|伴奏|歌曲?)[^` + clauseEnd + `]{0,8}(?:按照?|照|跟|和)?(?:原样|原片|原视频|原来)|(?:音乐|配乐|伴奏|歌曲?)[^` + clauseEnd + `]{0,8}(?:不[要能许准]?(?:有)?[^` + clauseEnd + `]{0,4}[变改动])`)
	// musicNot has it otherwise, or is on something else ("音乐不要原来的").
	musicNot  = regexp.MustCompile(`不要(?:原|跟|和|按|照)|别(?:跟|和|用)|不一样|不同|比|换|不能不|[吗？?]|为什么|节奏[^` + clauseEnd + `]{0,4}(?:快|慢)|歌手|唱|动作|去掉|太`)
	musicKept = regexp.MustCompile(`(?:保留|照|原)[^` + clauseEnd + `]{0,16}(?:音乐|配乐|民乐|伴奏|歌|原声|声音)|(?:音乐|配乐|伴奏)[^` + clauseEnd + `]{0,10}(?:原|不)`)
)

func feelWish(line string) bool {
	return feelWords.MatchString(line) && feelAsks.MatchString(line) && !feelNot.MatchString(line) && !complains(line) && len([]rune(line)) <= 24
}

// keepsMusic: a request has the original's music stay, in a plan that plays
// no sound of the user's.
func keepsMusic(asked []string, prompt string) bool {
	return !slices.ContainsFunc(materialsIn(prompt), func(name string) bool { return strings.HasPrefix(name, "音频") }) &&
		slices.ContainsFunc(asked, func(line string) bool { return musicStays.MatchString(line) && !musicNot.MatchString(line) }) &&
		!slices.ContainsFunc(asked, func(line string) bool { return strings.Contains(line, "乐") && musicNot.MatchString(line) })
}
