package core

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Who speaks in a prompt, and whether a line of the user's is one of theirs.

const (
	surname = `[王李张刘陈杨赵黄周吴徐孙胡朱高林何郭马罗梁宋郑谢韩唐冯于董萧程曹袁邓许傅沈曾彭吕苏卢蒋蔡贾丁魏薛叶余潘杜戴夏钟汪田任姜范方石姚谭廖邹熊金陆郝孔白崔康毛邱秦江史顾侯邵孟龙万段雷钱汤尹黎常武乔贺赖龚文]`
	// callName has none that are on a thing as well ("小黄车", "小白鞋").
	callName = `[小老阿][王李张刘陈杨赵周吴徐孙胡朱林何郭罗梁宋郑谢韩唐冯董萧程曹袁邓许傅沈曾彭吕苏卢蒋蔡贾丁魏薛叶潘杜戴钟汪田任姜范姚谭廖邹陆郝崔邱秦顾侯邵孟钱汤尹黎乔贺赖龚]`
)

var (
	// aPerson is somebody in a sentence, by a name of theirs or none.
	aPerson = regexp.MustCompile(`旁白|画外音|解说|[她他]|(?:` + paint + `|[中青老少]年|年轻|[短长卷直]发)*(?:` + castActor + `|[男女](?:[方士声孩性]|[12一二]号?|前辈|[同学闺友邻]\p{Han}))|` +
		surname + `(?:总|姐|哥|叔|姨|伯|老师|老板|经理|师傅|医生|大夫|主任|先生|小姐|太太)|` + callName + `|老师|小豆播|主播|博主|主讲人|主理人|数字人|创始人|当事人|(?:美容|理疗|按摩|技|医|厨|讲|导|律|设计)师|教练|大夫|病[人号]|患者|[店厂院校]长|嘉宾|歌手|客服|导购|学员|同事|护士|警察|保安|司机|[快外]\p{Han}员|` +
		`[男女]?(?:老人|老板|姑娘|闺蜜|前辈|员工[A-Za-z甲乙丙丁]?|记者|店主|医生|同事|邻居|客人|主人公|掌柜|孩子|[爷奶妈爸哥姐叔]{2}|大[哥姐爷妈叔]|二姨)|丈夫|妻子|老[公婆]|媳妇|儿媳|女婿|[公婆]{2}|岳[父母]|外[公婆]|姥[姥爷]|舅[舅妈]|姑[姑妈]|姨妈|婶[婶子]|嫂子|[表堂][姐妹哥弟]|室友|老师傅|人物|[女男]`)
	// anyOne tells no more of somebody than their sex, or that the film is on them.
	anyOne  = regexp.MustCompile(`^(?:` + paint + `|[中青老少]年|年轻|[短长卷直]发)*(?:[男女](?:主(?:角|人公|播)?|人|子|生|性|士|孩|方|声|的|[12一二]号?)?|[她他]|人物|主角|主人公|模特儿?|主播|博主|主持人|主讲人|主理人|数字人|创始人|讲师|歌手|老人|姑娘)$`)
	heOrShe = strings.NewReplacer("她", "女", "他", "男")
	// besideOne is what may stand before the one that a clause is on.
	besideOne = regexp.MustCompile(`^\s*(?:(?:[切转][到回至]|反打|特写)?(?:[^，：看望向对朝把将给递跟和与同从让叫盯瞪找扶拉推拍指]{0,8}[的里中旁边侧时后景])?|这时|此时|同时|接着|然后|最后|随后|突然|忽然|只见)?(?:另?一[位个名])?\s*$`)
)

// speakerAt is whom the sentence that ends here is on: the last that a clause
// of it begins with ("女儿举起袋子，父亲低头看看，摇着头说"), else the first it names.
// What it quotes is none of it ("她指着“老板专用”的牌子问").
func speakerAt(text string) string {
	text = dialogueQuote.ReplaceAllString(lastRows(text), "")
	text = text[strings.LastIndexAny(text, "。！？；\n”」』")+1:]
	clauses := strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune("，,：:", r) })
	for _, clause := range slices.Backward(clauses) {
		if at := aPerson.FindStringIndex(clause); at != nil && besideOne.MatchString(clause[:at[0]]) {
			return clause[at[0]:at[1]]
		}
	}
	for _, at := range aPerson.FindAllStringIndex(text, -1) {
		if before, _ := utf8.DecodeLastRuneInString(text[:at[0]]); !strings.ContainsRune("看见望盯向对朝把将给跟和与让叫比", before) && !toAnother.MatchString(text[:at[0]]) {
			return text[at[0]:at[1]]
		}
	}
	return ""
}

// lastRows is the end of a text from where a row begins, a few sentences or more
// of it: a script is read once for each of its quotes.
func lastRows(text string) string {
	return text[strings.LastIndexByte(text[:max(len(text)-600, 0)], '\n')+1:]
}

// voiceOf is one name for all that a prompt calls somebody.
func voiceOf(who string) string {
	if who = heOrShe.Replace(who); anyOne.MatchString(who) {
		if isHer(who) {
			return "女"
		} else if isHim(who) {
			return "男"
		}
	}
	return who
}

// mayBe: a line of the user's by such a one may be said by such a one of the
// plan.
func mayBe(by, who string) bool {
	by, who = voiceOf(by), voiceOf(who)
	switch {
	case by == "", who == "", by == who:
		return true
	case narrators.MatchString(by), narrators.MatchString(who):
		return narrators.MatchString(by) && narrators.MatchString(who)
	case otherSex(by, who), strings.Contains(by+who, "配角") && (anyOne.MatchString(by) || anyOne.MatchString(who)):
		return false
	}
	return strings.Contains(who, by) || strings.Contains(by, who) || anyOne.MatchString(by) || anyOne.MatchString(who)
}

// notTheirs: a line given to such a one is said by another.
func notTheirs(by, who string) bool {
	by, who = voiceOf(by), voiceOf(who)
	return otherSex(by, who) || strings.Contains(who, "配角") && aLead.MatchString(by) || strings.Contains(by, "配角") && aLead.MatchString(who)
}

// surely: it is one of theirs, as far as names tell.
func surely(by, who string) bool {
	by, who = voiceOf(by), voiceOf(who)
	return by != "" && who != "" && mayBe(by, who) && (strings.Contains(who, by) || strings.Contains(by, who) || isHer(by) && isHer(who) || isHim(by) && isHim(who))
}

var (
	theLead      = regexp.MustCompile(`(?:^|[^男女\p{Han}]|[^男女])(主角|主人公)`)
	herOrHisLead = regexp.MustCompile(`[男女]主(?:人公|角)?`)
	aLead        = regexp.MustCompile(`[男女]主|主角|主人公`)
)

// mainOne is the one that a prompt is most on, by its name there, "" if there
// are two.
func mainOne(prompt string) string {
	if m := theLead.FindStringSubmatch(prompt); m != nil {
		return m[1]
	}
	who := ""
	for _, name := range herOrHisLead.FindAllString(prompt, -1) {
		if who != "" && voiceOf(who) != voiceOf(name) {
			return ""
		}
		who = name
	}
	if who != "" {
		return who
	}
	return soleOne(prompt)
}

// firstShown is the first one that a prompt has a picture of.
func firstShown(prompt string) string {
	for _, clause := range memoryClause.Split(prompt, -1) {
		if who := aPerson.FindString(clause); who != "" && len(pictureRefs(clause)) > 0 {
			return who
		}
	}
	return ""
}
