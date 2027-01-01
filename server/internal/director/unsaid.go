package director

import (
	"regexp"
	"strings"
)

// Unsaid is a text without the sentences that another says as well. What is for
// the user to copy, in a block of its own, is always something else, and a few
// words before one are its name.
func Unsaid(text, other string) string {
	all, parts := []rune(bare(other)), strings.Split(text, "```")
	for i := 0; i < len(parts); i += 2 {
		parts[i] = wholeSentence.ReplaceAllStringFunc(parts[i], func(one string) string {
			words := []rune(bare(one))
			named := len(parts) > 1 && len(words) < 8
			if !named && (len(words) < 2 || opener.MatchString(string(words)) || float64(common(words, all)) > 0.45*float64(len(words))) {
				return ""
			}
			return one
		})
	}
	return strings.TrimSpace(strings.Join(parts, "```"))
}

// opener says no more than that the work begins.
var opener = regexp.MustCompile(`^(?:好的?|行|可以|没问题|收到|明白了?|ok|嗯|稍等|马上|这就|我来|我|先)*(?:[改写出做弄调看]\p{Han}{0,4})?$`)

// wholeSentence does not end within quotes: 结尾说「学会了没？」不变。
var wholeSentence = regexp.MustCompile(`(?:[^。！？!?\n“「]|“[^”\n]*”?|「[^」\n]*」?)+[。！？!?]*\n*`)
