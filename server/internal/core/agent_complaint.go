package core

import "regexp"

// What a user says who is not content with the last plan or film. It is no
// wish, and no question to be talked over: they want it put right, with a plan
// to press ("为什么没有配角呢，我晕死").

var (
	upset = regexp.MustCompile(`乱七八糟|差劲|[很太真好]差(?:$|[了啊呀` + clauseEnd + `])|什么(?:鬼|玩意|破)|狗屁|个屁|垃圾|糊弄|敷衍|服了|晕死|无语|气死|你在干[嘛吗啥]|浪费[^` + clauseEnd + `]{0,8}积分|` +
		`(?:搞|弄|做|写|生成)(?:出来)?的[都这全是]*[啥什]么?(?:[呀啊呢]|$|[` + clauseEnd + `])|看不[到懂见][吗么？?]|[懂白]吗`)
	// wrongDone is what they find wrong, whyDone asks why it is so.
	wrongDone = regexp.MustCompile(`(?:弄|搞|做|写|理解|抽|说|老出|又出)错|完全(?:不对|错)|不是按|没有?按我|(?:台词|对白|口播|文案|剧情|内容|画面|镜头|节奏|效果|人物|开头|结尾|还是|都|这[个版条样])(?:生成|写|做)?得?不(?:行|对)|不(?:协调|搭调|匹配|符合|连贯)|` +
		`(?:台词|对白|口播|文案|剧情|内容)[^` + clauseEnd + `]{0,3}[全都又](?:给我)?(?:改|变|换|丢|漏)了|你这个?[^` + clauseEnd + `]{0,4}(?:没有?|不)|做的[^` + clauseEnd + `]{0,4}不是|哪[里儿]?来的?[^` + clauseEnd + `]{0,2}[0-9一二两三四五六七八九十几这那个]|` +
		`^(?:台词|对白|口播|旁白|字幕|配角|人物?|[男女]主角?|产品|音乐|声音|配音)呢[呀啊？?！!]*$`)
	whyDone = regexp.MustCompile(`(?:为什么|为啥|为何)[^` + clauseEnd + `]{0,4}?(?:一定|非得?|总是?|老是?)?[要把给让][^` + clauseEnd + `]*|(?:为什么|为啥|为何|怎么|咋)[^` + clauseEnd + `]{0,14}?(?:没|不[^是会]|要[加改说有用突放写让拿强]|非要|老是|总是|乱|又|还[有给在是要]|多[了出]|少了|[改变丢漏换加]了|成了|变成|一样)[^` + clauseEnd + `]*(?:[，,][^` + clauseEnd + `]{0,12})?`)
	// proves shows by a question that something of it makes no sense ("他不在
	// 现场，如果在，还需要打电话吗").
	proves = regexp.MustCompile(`(?:如果|要是|既然)[^。！？；!?;\n]{1,20}还(?:需要|用得着|用|有必要|至于)[^` + clauseEnd + `]{1,16}[吗么]`)
	remade = regexp.MustCompile(`重新|生成|上传|再[拍发传做]|[换改]成|[付花]`)
	// notOurs is about the making of it, the account or a face, which are told
	// of in their own way.
	notOurs = regexp.MustCompile(`要这[样么](?:拍|写|做|设计|安排|处理)|失败|出来|还没|没好|排队|审核|积分|扣|充值|会员|下载|保存|模式|模型|卡[住着]|多久|脸|五官|上传|注册|登录|实名|认证|授权|绑定|手机号|[付收]费|付[款钱]|花钱|要钱|多少钱|么久|等[^` + clauseEnd + `]{0,3}久|确认|提交|能不能|可不可以|怎么(?:才能|用|弄|拍|写|选|做|改|办)`)
	// toBeSeen asks to read it all before it is made.
	toBeSeen = regexp.MustCompile(tellsApart + `|(?:每|各|逐)[个一]?(?:分?段|镜头?|分镜)[^` + clauseEnd + `]{0,6}(?:给我|发|列|写出|看)|(?:列|发)出来|(?:先|再)(?:给我|发|列)[^` + clauseEnd + `]{0,8}(?:看|一遍)|我先?看[看完过一]{0,3}(?:再|后)|分(?:镜头?|段)[^` + clauseEnd + `]{0,3}我?看看?`)
	// toldThere: what follows is a line to be said, not said of the plan.
	toldThere = regexp.MustCompile(`(?:改[成为]|换成|写成)[^` + clauseEnd + `]*$`)
)

// findsFault: a message is about what is wrong with the last plan.
func findsFault(q string) bool {
	if why := proves.FindString(q); upset.MatchString(q) || wrongDone.MatchString(q) || why != "" && !notOurs.MatchString(why) && !remade.MatchString(why) {
		return true
	}
	for _, at := range whyDone.FindAllStringIndex(q, -1) {
		if !notOurs.MatchString(q[at[0]:at[1]]) && !toldThere.MatchString(q[:at[0]]) {
			return true
		}
	}
	return false
}
