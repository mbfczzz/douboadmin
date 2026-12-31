package core

import "regexp"

// How a voice is to sound is no line: in quotes behind "旁白：" or "男士声音：" it
// would be said ("旁白：“用浑厚的男声”"), and be carried from draft to draft.

const soundsSo = `(?:用|以|由|采用)?[^“”！？!?。；我你您咱]{0,16}(?:[男女童]声|声线|嗓音|音色|口吻|语气|语调|语速[^“”，。；]{1,6})(?:[，,、；][^“”！？!?。我你您咱]{1,20})*`

var (
	quotedVoice = regexp.MustCompile(`((?:配音|旁白|画外音|口播|声音|对白|台词)\s*[：:]\s*)[“「『"](` + soundsSo + `)[”」』"]`)
	// soundLabel names no words at all ("语气：“絮叨、急切”").
	soundLabel = regexp.MustCompile(`((?:语气|语速|语调|音色|音效|背景音乐|配乐)\s*[：:]\s*)[“「『"]([^“”「」『』"\n]{1,40})[”」』"]`)
	// dubsSo is said to whoever makes the film.
	dubsSo = regexp.MustCompile(`(^|[；;。，,\n】])\s*由?模型(?:照|按)?台词(?:重新)?配音(?:[：:]\s*|$|([；;。，,]))`)
)

func voicePlain(text string) string {
	return dubsSo.ReplaceAllString(soundLabel.ReplaceAllString(quotedVoice.ReplaceAllString(text, "$1$2"), "$1$2"), "$1")
}
