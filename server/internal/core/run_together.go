package core

import "regexp"

// Wishes typed in one breath, with nothing between them ("女主换成图片1声音改成
// 男声", "去掉字幕改成男声"): a comma goes where one ends and the next starts,
// where each of the two is a wish by itself.

// bridges lead over to one more wish.
const bridges = `(?:把|将|请|并且?|然后|再|同时|还要|也要|要求)*`

var (
	// thenWish is another wish right after the picture that somebody becomes,
	// unlike what tells who is meant in it ("换成图片1穿红裙的女生").
	thenWish = regexp.MustCompile(`(?P<one>(?:替换|更换|[换改])[成为]\s*(?:[@＠]?图片?\s*[0-9]+(?:[里中上]?的?(?:人物?|样子|[女男]生))?|我|照片里?的?人))(?P<two>` + bridges +
		`(?:去[掉除]|删[掉除]|不要|禁止|保留|静音|[换改][成为]?` + aGender + `|换个?声音|重新配音|[加配带]上?(?:` + captions + `|[^` + clauseEnd + `]{0,6}(?:音乐|配乐|(?i:bgm)))|[戴穿][^` + clauseEnd + `的图过0-9]{1,8}(?:$|[` + clauseEnd + `\s])|` +
		`(?:` + things + `|原声|配音|台词|旁白|其[他它余]的?)[^` + clauseEnd + `的图0-9]{0,4}?(?:不[变动换改要]|保持|保留|去[掉除]|删[掉除]|[换改变染][成为])))`)
	// mayStart is where a wish on what is heard, or laid over the picture, may
	// start; linesAt, the lines to be said.
	mayStart = regexp.MustCompile(bridges + `(?:去[掉除]|删[掉除]|不要|保留|静音|[换改][成为]?` + aGender + `|换个?声音|重新配音|[加配来放]上?[点段首个一些]*[^` + clauseEnd + `]{0,6}(?:音乐|配乐|(?i:bgm))|[加配带]上?字幕|` + origSound + `|声音|配音|背景音乐|音乐|(?i:bgm)|字幕|水印|说话|语[速气调])`)
	linesAt  = regexp.MustCompile(`(?:台词|对白)(?:是|为|[换改][成为])?\s*[：:]?\s*[“「『"]`)
	// staysAsIs ends a wish for something to stay ("衣服不变去掉字幕"); notDone
	// may be on the change that follows it.
	staysAsIs = regexp.MustCompile(`[^` + clauseEnd + `]{2}(?:保持)?不[变动]$`)
	notDone   = regexp.MustCompile(`(?:不[要用想能许必]?|别)$`)
	changesIt = regexp.MustCompile(`^` + bridges + `[换改重]`)
)

// afterPhoto is a text with a comma between a swap and what follows its
// picture.
func afterPhoto(text string) string { return thenWish.ReplaceAllString(text, "${one}，${two}") }

// nextWish parts a clause of two such wishes or more after the first, "" for
// any other. A long one is no such clause but a story.
func nextWish(part string) (one, rest string) {
	if len([]rune(part)) > 48 {
		return "", ""
	}
	for _, at := range mayStart.FindAllStringIndex(part, -1) {
		if one, rest = part[:at[0]], part[at[0]:]; at[0] == 0 || !standsAlone(one) && !staysAsIs.MatchString(one) || notDone.MatchString(one) && changesIt.MatchString(rest) {
			continue // "声音不要改成男声" is one
		} else if _, more := nextWish(rest); more != "" || standsAlone(rest) {
			return one, rest
		}
	}
	return "", ""
}

// standsAlone: a part is one wish on what is heard, or laid over the picture.
func standsAlone(part string) bool {
	bare := wishAlone(part)
	return offFirst.MatchString(bare) || offLast.MatchString(bare) || captionsOn(part) != "" || subtitlePreference(part) != 0 && len([]rune(bare)) <= 8 ||
		asksVoice(bare) || soundGoes(part) || videoHushed(part) || soundStays.MatchString(bare) || keepsOne.MatchString(bare) || keptSaid.MatchString(bare) || stillSaid.MatchString(bare) || voiceGone.MatchString(bare) || saidHow.MatchString(bare) ||
		soundNote(bare) && len([]rune(bare)) <= 16 && plainChange(bare)
}
