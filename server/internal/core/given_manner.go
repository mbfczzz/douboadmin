package core

import (
	"regexp"
	"slices"
	"strings"
)

// "男坐在沙发上说：我妈把我养大不容易", "女冷漠讽刺的说：“…”": who says a row and
// how, in one. What they do stays with the line, and is no word of it.

var (
	mannerRow = regexp.MustCompile(`(?m)^[ \t]*(?P<c>[男女](?:主角?|[方生人孩])?)的?(?P<how>[\p{Han}，,]{1,16}?)[ \t]*(?:[：:]|[说喊吼][，,]|(?P<d>[“「"]))`)
	// noManner is on how somebody looks, on the film, or on somebody else ("女主
	// 的妈妈说", "男主听见女主说", "里面写着").
	noManner = regexp.MustCompile(`^[友士神同客店老仆妈爸哥姐弟妹婆公儿孩爷奶叔姨丈妻闺朋]|服|衣|装|发[型色]|造型|长相|年龄|身[高材份]|性格|人设|设定|形象|角色|音色|声音|名|图|照|台词|文案|口播|对[白话]|动作|表[情现]|镜头|场景|参考|素材|字幕|要求|需要|换|改|用|是|为|和|与|穿|戴|开始|时长|姿势|配音|出场|展示|一生|对方|里面|写|听|旁白|画外音|的(?:妈|爸|老|朋|同|儿|女儿|哥|姐|弟|妹|闺|孩|丈|妻|婆|公)`)
	// goesOnSo opens a second clause that is still on the same person.
	goesOnSo = regexp.MustCompile(`^(?:$|[说喊吼]|一|然后|又|再|接着|并|才|就|便|随后|突然|忽然|冷|轻|低|大声|小声|笑|哭|对着?|冲|朝|指|拍|瞪|盯|摇|转|抬|边)`)
	// ofShots is told of a shot, talks what is said to somebody.
	ofShots = regexp.MustCompile(`^\s*(?:近景|特写|中景|全景|远景|镜头|画面|跟拍|推近|拉远|俯拍|仰拍|慢动作)|[她他](?:[^，。！？]{0,4})了(?:$|[，。])|跟拍|特写|一点[吧，。]`)
	talks   = regexp.MustCompile(`[我你您咱]|[？?！!]`)
	// withFace ends a manner on the face or the voice that a line is said with
	// ("男阴森森又得意的表情：").
	withFace  = regexp.MustCompile(`([\p{Han}]{2,})的(?:表情|神情|神态|眼神|样子|语气|口气|口吻|语调|腔调|声音)$`)
	speaksTo  = regexp.MustCompile(`[我你您咱]|[吗呢吧]\s*[？?！!。]?\s*$`)
	speaksOut = regexp.MustCompile(`[说问喊吼道叫骂答怼]的?$`)
)

func headsSorted(heads [][]int) [][]int {
	slices.SortFunc(heads, func(a, b []int) int { return a[1] - b[1] })
	return heads
}

// mannerRows is where a script has such rows, as scriptRow would tell it,
// besides those that are known already.
func mannerRows(text string, known [][]int) (heads [][]int) {
	spoken := func(doing string) bool { return speaksOut.MatchString(doing) }
	sure := len(known) > 0 || linesNamed.MatchString(text) || slices.ContainsFunc(mannerRow.FindAllStringSubmatch(text, -1), func(g []string) bool { return spoken(g[mannerRow.SubexpIndex("how")]) })
	c, d, how := mannerRow.SubexpIndex("c"), mannerRow.SubexpIndex("d"), mannerRow.SubexpIndex("how")
	for _, at := range mannerRow.FindAllStringSubmatchIndex(text, -1) {
		words, _, _ := strings.Cut(text[at[1]:], "\n")
		doing := text[at[2*how]:at[2*how+1]]
		if strings.HasSuffix(strings.TrimRight(text[at[0]:at[1]], " \t"), "，") || strings.HasSuffix(text[at[0]:at[1]], ",") {
			doing += "说"
		}
		if face := withFace.FindStringSubmatch(doing); face != nil && speaksTo.MatchString(words) && !ofShots.MatchString(words) {
			doing = face[1] + "地说"
		}
		if slices.ContainsFunc(known, func(h []int) bool { return h[0] < at[1] && at[0] < h[1] }) || noManner.MatchString(doing) || strings.HasPrefix(doing, "说") && len([]rune(doing)) < 2 || lettersIn(words) < 2 ||
			!goesOnSo.MatchString(lastClause(doing)) || !spoken(doing) && (at[2*d] >= 0 || !sure || ofShots.MatchString(words) || !talks.MatchString(words)) {
			continue
		}
		head := make([]int, 2*(scriptRow.NumSubexp()+1))
		for i := range head {
			head[i] = -1
		}
		copy(head, at[:2])
		copy(head[2*scriptRow.SubexpIndex("c"):], at[2*c:2*c+2])
		copy(head[2*scriptRow.SubexpIndex("d"):], at[2*d:2*d+2])
		heads = append(heads, head)
	}
	return heads
}

// lastClause is what stands behind the last comma of a manner, "" without one.
func lastClause(doing string) string {
	at := strings.LastIndexAny(doing, "，,")
	if at < 0 {
		return ""
	}
	return strings.TrimLeft(doing[at:], "，,")
}

// otherRows is those by names and with manners: "女怒骂：" is no name.
func otherRows(text string, known [][]int) [][]int {
	manner := mannerRows(text, known)
	manner = append(manner, informalRows(text, known, manner)...)
	return append(manner, slices.DeleteFunc(namedRows(text), func(h []int) bool {
		return slices.ContainsFunc(manner, func(m []int) bool { return h[0] < m[1] && m[0] < h[1] })
	})...)
}

// mannerOf is who says a row with what they do meanwhile, "" for a plain one.
func mannerOf(head string) string {
	if scriptRow.MatchString(head) || !mannerRow.MatchString(head+"：") && !mannerRow.MatchString(head) {
		return ""
	}
	return strings.TrimRight(strings.TrimSpace(head), "：:，,"+quoteMarks+" ")
}
