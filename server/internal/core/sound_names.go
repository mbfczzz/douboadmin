package core

import (
	"iter"
	"regexp"
	"strings"
)

// People call the sound of a video 音频 and 音轨 too. That is what they mean
// where they name the video's ("原视频的音频") or give it a voice ("音频换成
// 男声"); by itself ("去掉音频") only in a project without a sound file of the
// user's, which may be meant as well.
var (
	itsAudio   = regexp.MustCompile(`(` + original + `|` + aVideo + `)(?:音频|音轨)([^0-9０-９]|$)`)
	givenVoice = regexp.MustCompile(`(?:音频|音轨)([^0-9０-９` + clauseEnd + `]{0,6}[改换变][^` + clauseEnd + `]{0,12}[男女童](?:[声音的生性人士]|孩))`)
	anyAudio   = regexp.MustCompile(`(^|[^@＠])(?:音频|音轨)([^0-9０-９]|$)`)
	// theirFile puts a sound file of the user's in the place of the original's
	// sound ("原声换成@音频1", "用@音频1代替原声"); fileOff leaves one out.
	theirFile = regexp.MustCompile(`^` + itsSound + everyOne + `(?:换|改|替换)(?:成|为)` + aFile + `$|^` + itsSound + `(?:用|由|拿|以)` + aFile + inPlaceOf + `$|^(?:用|拿|以|让)` + aFile + `(?:来|去)?` + inPlaceOf + itsSound + `$`)
	// likeOne has the voice go with whom a photo shows ("声音要像图片1的人").
	likeOne = regexp.MustCompile(`^` + whoseBody + `(?:` + aVoice + `|语气|语调|口音)[^换替]{1,8}` + inPicture + `[^换替]*$`)
	ofOne   = regexp.MustCompile(inPicture)
	fileOff = regexp.MustCompile(`^(?:` + offVerb + `|不)` + aFile + `$|^` + aFile + midWay + offVerb + `$`)
)

const (
	aFile     = `[@＠]?音频\s*[0-9一二三四五]+(?:[里中])?的?(?:声音|配音|录音|人声|音乐|歌曲?)?`
	itsSound  = `(?:` + sourceWords + `|` + videoSound + `|声音|音频|音轨)`
	inPlaceOf = `(?:替换|代替|替代|取代|顶替|覆盖|换)掉?`
)

// inSound is a message with that called 声音, in each clause that says then
// what is to become of it. The rest stays as it was typed.
func (m AgentMemory) inSound(message string) string {
	if !containsAny(message, "音频", "音轨") {
		return message
	}
	return eachClause(message, func(part, _ string) string {
		told := strings.NewReplacer("原音频", "原声", "原音轨", "原声").Replace(part)
		told = givenVoice.ReplaceAllString(itsAudio.ReplaceAllString(told, "${1}声音$2"), "声音$1")
		if m.noSounds {
			told = anyAudio.ReplaceAllString(told, "${1}声音$2")
		}
		if told == part || unspoken(part) != part {
			return part
		}
		if w := wishOfSound(ruleLead.ReplaceAllString(told, ""), false); w == (soundWish{open: w.open}) {
			return part
		}
		return told
	})
}

// soundless: none of these names of a project's files is that of a sound.
func soundless(names iter.Seq[string]) bool {
	for name := range names {
		if strings.HasPrefix(name, "音频") {
			return false
		}
	}
	return true
}

// likeNew has such a wish name the new person instead of the photo: a note
// that names that goes with its binding.
func likeNew(text string) string {
	if !containsAny(text, "图", "照片") {
		return text
	}
	return eachClause(text, func(part, _ string) string {
		if !likeOne.MatchString(strings.TrimSpace(part)) || unspoken(part) != part {
			return part
		}
		return ofOne.ReplaceAllStringFunc(part, func(one string) string {
			if strings.HasSuffix(one, "的") && !strings.HasSuffix(part, one) {
				return "新人物的"
			}
			return "新人物"
		})
	})
}
