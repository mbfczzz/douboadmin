package core

import (
	"regexp"
	"slices"
	"strings"
)

// What a model is told of how the new person of a covered swap looks
// (swap_photo.go). It goes to the model behind the user's own words, so it is
// silent on all that they speak of themselves.

var (
	// photoHair is our own words for it that the hair comes from the photo too, and
	// saysLook tells already what that looks like (photoLooks).
	photoHair = regexp.MustCompile(`发型[^。\n]*全部换成(?:各自)?人物图里的样子`)
	saysLook  = regexp.MustCompile(`全部换成(?:各自)?人物图里的样子（`)
	saysHair  = regexp.MustCompile(hairWords.String() + `|盘发|碎发|锁骨发|披肩|[银灰蓝紫粉绿]发|波波头|[平背油]头|板寸|丸子|狼尾|[中偏侧]分|三七分|鬓|发际|发髻|` +
		`[发头]饰|妆[发造]|造型|扎[起成个着]|秃|剃|假发|脱发`)
	aPhoto = regexp.MustCompile(onePhoto)
	// lookTopics are what else a look may tell.
	lookTopics = []*regexp.Regexp{
		regexp.MustCompile(`眼镜|墨镜|镜[框片]|眼罩`),
		regexp.MustCompile(`胡|络腮|剃须`),
		regexp.MustCompile(`帽|头[巾饰盔箍]|发[卡带箍夹]`),
		faceShape,
	}
	faceShape = regexp.MustCompile(`脸型|[圆方尖瘦胖长小大蛋子字形]脸|脸[^、` + clauseEnd + `]{0,4}[圆方尖瘦胖长小大]|下巴`) // 瓜子脸, 国字脸
	// picksOne tells whom of several in a photo they mean ("照片里左边的是我"), not what
	// is there ("图片1右下角的水印", "衣服用图片1穿的").
	picksOne = regexp.MustCompile(onePhoto + `\s*[里中上]?面?的?[最靠坐站]?(?:` +
		`(?:左|右|中间|前[面排边]|后[面排边]|旁边)[边侧面]?的?(?:$|[` + clauseEnd + `]|` + personIn + `)|` +
		`(?:穿|戴|第[一二三]个|[高矮]的|[长短卷]发)` + personIn + `)`)
	// noHead is no look, but why there is none.
	noHead = regexp.MustCompile(`没有?(?:任何)?(?:人|真人|脸|露)|无人|对不起|抱歉|不能|[猫狗]`)
)

const (
	onePhoto = `(?:图片?\s*[0-9０-９一二三四五]+|照片|相片|人物图)`
	personIn = `[^` + clauseEnd + `]{0,10}?(?:人|[男女她他我]|那[个位])`
)

// takesHair: a clause wants just the photo's ("发型也用图片1的").
func takesHair(clause string) bool {
	return containsAny(clause, "发型", "头发", "发色") && aPhoto.MatchString(clause) && !strings.ContainsAny(clause, "不别没保留原比染剪烫扎披剃盘梳放点些")
}

// namesStay: a clause is of people who stay as they are ("光头大哥、店员保持原样").
func namesStay(clause string) bool {
	m := castKeep.FindStringSubmatch(clause)
	return m != nil && !slices.ContainsFunc(strings.Split(m[1]+m[2], "、"), func(name string) bool { return personSaid(name) == "" })
}

// ownWish is a prompt less our own words for what the photo gives, a wish for just
// that, and what people are called ("长发女生"): what still speaks of a look is a
// wish for another. hair: they ask for the photo's.
func ownWish(prompt string, people []string) (wish string, hair bool) {
	prompt = notCopiedLine.ReplaceAllString(featuresLine.ReplaceAllString(prompt, ""), "")
	var left []string
	for _, clause := range strings.FieldsFunc(prompt, func(r rune) bool { return strings.ContainsRune(clauseMarks, r) }) {
		if namesStay(clause) {
			continue
		}
		for _, name := range people {
			clause = strings.ReplaceAll(clause, name, "")
		}
		if clause = nameless(clause); takesHair(clause) {
			hair = true
		} else {
			left = append(left, clause)
		}
	}
	return strings.Join(left, "，"), hair
}

// HairFromPhoto: the hair of the new person is that of their photo. It is, unless
// the user speaks of another, of the original's, or of the face alone.
func HairFromPhoto(prompt string, people []string) bool {
	if ours, _ := SwappedOut(prompt); len(ours) > 0 && !photoHair.MatchString(prompt) {
		return false
	}
	wish, hair := ownWish(prompt, people)
	return !saysHair.MatchString(wish) && (hair || !faceOnlyRequest(strings.ReplaceAll(wish, "长相", "五官")))
}

// ShapesFace: they want another shape of the face than the photo's.
func ShapesFace(prompt string, people []string) bool {
	wish, _ := ownWish(prompt, people)
	return faceShape.MatchString(wish)
}

// TellsLook: the prompt says already what the photo's hair and clothes are.
func TellsLook(prompt string) bool { return saysLook.MatchString(prompt) }

// PicksInPhoto: the photo is of several, and the prompt says who of them is meant.
// Whoever looks at the photo alone may take another one.
func PicksInPhoto(prompt string) bool { return picksOne.MatchString(prompt) }

// LookFor leaves out of a photo's look what the prompt has otherwise: with 不要戴眼镜
// nothing is said of glasses.
func LookFor(look, prompt string, people []string) string {
	wish, _ := ownWish(prompt, people)
	hair := HairFromPhoto(prompt, people)
	return strings.Join(slices.DeleteFunc(strings.Split(look, "，"), func(part string) bool {
		return !hair && saysHair.MatchString(part) ||
			slices.ContainsFunc(lookTopics, func(topic *regexp.Regexp) bool { return topic.MatchString(part) && topic.MatchString(wish) })
	}), "，")
}

// lookMost bounds what is said of a head, in characters.
const lookMost = 40

// HeadInWords keeps of what a model says of a head ("棕黑色齐耳短发，碎刘海，圆脸")
// what can be drawn, nothing where it does not speak of one.
func HeadInWords(said string) string {
	if noHead.MatchString(said) {
		return ""
	}
	var kept []string
	long := 0
	for _, part := range strings.FieldsFunc(said, func(r rune) bool { return strings.ContainsRune("，,、；;。.\n", r) }) {
		part = strings.Trim(part, " \"“”‘’")
		n := len([]rune(part))
		if n < 2 || notLook.MatchString(part) || long+n > lookMost {
			continue
		}
		kept, long = append(kept, part), long+n+1
	}
	look := strings.Join(kept, "，")
	if !saysHair.MatchString(look) && !strings.Contains(look, "脸") {
		return ""
	}
	return look
}
