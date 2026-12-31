package core

import (
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// Only for comparing directions. Never rewrite a user's spoken copy or
// infer what a picture represents from its place in the upload list.
var (
	allPictures    = regexp.MustCompile(`(?:用|参考|将|把)(?:本次|这次|刚刚|我)?(?:上传的?|附带的?)?(?:这|那)?([0-9０-９一二两三四五六七八九十]+|全部|所有|几)张(?:图片?|照片|相片)`)
	ordinalPicture = regexp.MustCompile(`第\s*([0-9０-９一二三四五六七八九十]+)\s*张(?:图片?|照片|相片)`)
	bindingFile    = regexp.MustCompile(`(@?)(图片?|视频|音频)\s*([0-9０-９]+)([张个幅份条段秒组套]?)`)
	afterExclusion = regexp.MustCompile(`^(?:这次|本次)?(?:都|均|全部)?(?:不用|别用|不要用?|不需要|不想要|不使用|不引用|不参与生成|排除|去掉|移除|删除|删掉|撤掉|取消|仅供分析|只用于分析)[了吧]?[！!？?；;]*$`)
	roleAlias      = strings.NewReplacer("女主角", "女主", "男主角", "男主", "产品", "商品", "背景音乐", "配乐", "起始帧", "首帧", "结束帧", "尾帧")
)

// An ordinal explicitly used by the user refers to this turn's pictures
// when present. Their stable project numbers may be different.
func MaterialQuestion(in JobInput, names map[string]string) string {
	in.Prompt = bothToo(wellQuoted(in.Prompt))
	if !ordinalPicture.MatchString(in.Prompt) && !allPictures.MatchString(in.Prompt) {
		return in.Prompt
	}
	pictures := TurnFiles(in, names, "图片")
	q := in.Prompt
	if len(pictures) > 1 && !containsAny(q, "任意", "任选", "选一", "挑一", "其中", "不用", "只用一", "仅供", "只供", "不要用", "只用于", "分析", "理解", "二选一") {
		if group := allPictures.FindStringSubmatch(scopeDirections(q)); group != nil {
			raw := strings.ReplaceAll(group[1], "两", "二")
			if containsAny(raw, "几", "全部", "所有") || materialNumber(raw, "") == len(pictures) || materialNumber("", raw) == len(pictures) {
				q += "\n用@" + strings.Join(pictures, "和@")
			}
		}
	}
	return ordinalPicture.ReplaceAllStringFunc(q, func(s string) string {
		n := ordinalPicture.FindStringSubmatch(s)[1]
		i := materialNumber(n, "")
		if i == 0 {
			i = materialNumber("", n)
		}
		if i < 1 || i > MaxAgentAssets {
			return s
		}
		if len(pictures) == 0 {
			return "@图片" + strconv.Itoa(i)
		}
		if i > len(pictures) {
			return s
		}
		return "@" + pictures[i-1]
	})
}

// MaterialDirections is a validation view. Normalize numbered shorthand
// but leave counts like "图片2张" and numbers inside dialogue alone.
func MaterialDirections(text string) string {
	q := canonicalFiles(scopeDirections(text))
	return respectively(bindingFile.ReplaceAllStringFunc(q, func(token string) string {
		m := bindingFile.FindStringSubmatch(token)
		if m[1] == "" && m[4] != "" {
			return token
		}
		kind := m[2]
		if kind == "图" {
			kind = "图片"
		}
		return "@" + kind + strconv.Itoa(materialNumber(m[3], "")) + m[4]
	}))
}

const roleName = `(女主角|男主角|男主|女主|主角|主体|背景音乐|背景|人物|模特|商品|产品|服装|配乐|音色|动作|运镜|首帧|尾帧|起始帧|结束帧)`
const roleTakes = roleName + `(?:主体)?(?:的?(?:外观|形象|长相|造型))?(?:只|仅)?(?:用|使用|选用|来自|参考|采用|换成|改为|改用|替换为|替换成|是|以|[:：])`
const sourceName = `@((?:图片|视频|音频)[0-9]+)`

var (
	roleFirst    = regexp.MustCompile(roleTakes + sourceName)
	roleBefore   = regexp.MustCompile(roleTakes + `$`)
	fileFirst    = regexp.MustCompile(sourceName + `(?:用作|用于|作为|作|当作|做|是|就是|对应|为|[:：])` + roleName)
	alsoFile     = regexp.MustCompile(`^(?:[、和与跟及]|以及)?` + sourceName)
	fileToo      = regexp.MustCompile(sourceName + `(?:[、和与跟及]|以及)?$`)
	borrowObject = regexp.MustCompile(`^(?:中|里)?的(服装|外套|衣服|裙子|穿搭|风衣|大衣|衬衫|上衣|裤子|鞋子|配饰|商品|产品|背景|动作|运镜|音色)`)
)

// Explicit assignments only. "女主使用@图片2中的衣服" binds the clothes,
// not the woman's identity.
func MaterialRoles(text string) map[string][]string {
	text = Compact(MaterialDirections(text))
	roles := map[string][]string{}
	add := func(role, file string) {
		role = roleAlias.Replace(role)
		if !slices.Contains(roles[role], file) {
			roles[role] = append(roles[role], file)
		}
	}
	for _, ix := range roleFirst.FindAllStringSubmatchIndex(text, -1) {
		role, rest := text[ix[2]:ix[3]], text[ix[1]:]
		add(borrowedRole(role, rest), text[ix[4]:ix[5]])
		for m := alsoFile.FindStringSubmatch(rest); m != nil; m = alsoFile.FindStringSubmatch(rest) { // "女主用@图片1和@图片2"
			if rest = rest[len(m[0]):]; !fileFirst.MatchString("@" + m[1] + rest[:min(len(rest), 30)]) {
				add(borrowedRole(role, rest), m[1])
			}
		}
	}
	for _, ix := range fileFirst.FindAllStringSubmatchIndex(text, -1) {
		role := borrowedRole(text[ix[4]:ix[5]], text[ix[1]:])
		var files []string // "@图片1和@图片2作为男主"
		for m := fileToo.FindStringSubmatchIndex(text[:ix[0]]); m != nil && !roleBefore.MatchString(text[:m[0]]); m = fileToo.FindStringSubmatchIndex(text[:m[0]]) {
			files = append(files, text[m[2]:m[3]])
		}
		for _, file := range slices.Backward(append([]string{text[ix[2]:ix[3]]}, files...)) {
			add(role, file)
		}
	}
	return roles
}

func borrowedRole(role, tail string) string {
	m := borrowObject.FindStringSubmatch(tail)
	if m == nil {
		return role
	}
	switch m[1] {
	case "商品", "产品", "背景", "动作", "运镜", "音色":
		return m[1]
	}
	return "服装"
}

func invalidPlanNumber(text string) bool {
	for _, m := range explicitFile.FindAllStringSubmatch(text, -1) {
		if n := materialNumber(m[2], ""); n < 1 || n > MaxAgentAssets {
			return true
		}
	}
	return false
}

// Check only physically incompatible uses. A video can supply either
// motion or audio, and a wardrobe picture need not show a person's face.
func incompatibleRoles(prompt string) string {
	roles := MaterialRoles(prompt)
	for _, role := range slices.Sorted(maps.Keys(roles)) {
		for _, ref := range roles[role] {
			sound := role == "音色" || role == "配乐"
			if sound && strings.HasPrefix(ref, "图片") || !sound && strings.HasPrefix(ref, "音频") {
				return "@" + ref + " 没法当" + role + "用。要用在哪里？"
			}
		}
	}
	return ""
}

var materialChoice = regexp.MustCompile(sourceName + `(?:\s*或(?:者)?\s*` + sourceName + `)+`)

// Resolve an explicit alternative against what the plan actually chose.
// The original prompt and the order of files are left alone.
func resolveChoices(q string, used []string) string {
	if !strings.Contains(q, "或") {
		return q
	}
	var b strings.Builder
	start := 0
	for _, pos := range materialChoice.FindAllStringIndex(q, -1) {
		if omitNamed.MatchString(strings.TrimSpace(q[:pos[0]])) {
			continue
		}
		for _, name := range AgentReferencedNames(q[pos[0]:pos[1]], "") {
			if slices.Contains(used, name) {
				b.WriteString(q[start:pos[0]] + "@" + name)
				start = pos[1]
				break
			}
		}
	}
	return b.String() + q[start:]
}

// A file can be present only under a different, incompatible role.
func otherUse(actual map[string][]string, role, ref string) string {
	var others []string
	switch role {
	case "女主", "男主", "主角", "模特", "人物":
		if slices.Contains(actual["主体"], ref) {
			return "" // the swap puts them in by another name, "大衣女生主体替换为@图片1"
		}
		others = []string{"背景", "服装", "商品"}
	case "首帧":
		others = []string{"尾帧"}
	case "尾帧":
		others = []string{"首帧"}
	case "音色":
		others = []string{"配乐"}
	case "配乐":
		others = []string{"音色"}
	}
	for _, other := range others {
		if slices.Contains(actual[other], ref) {
			return other
		}
	}
	return ""
}

// looksOf is what a picture lends of a person besides the clothes.
var looksOf = regexp.MustCompile(`长相|外[形貌]|样貌|脸|面部|五官|发型|毛色|身份|形象|人物`)

// shownAsPerson: a prompt has somebody look as in this picture, whatever else it
// takes of it ("外形、发型与整套服装使用@图片1", "@图片1的女生").
func shownAsPerson(prompt, ref string) bool {
	return slices.ContainsFunc(partsOf(prompt, "。；;\n"), func(part string) bool {
		before, after, ok := strings.Cut(part, "@"+ref)
		if !ok || strings.IndexFunc(after, unicode.IsDigit) == 0 {
			return false
		}
		last := before[strings.LastIndex(before, "@")+1:]
		next, _, _ := strings.Cut(after, "@")
		who := aPerson.FindStringIndex(next)
		return looksOf.MatchString(last) || who != nil && len([]rune(next[:who[0]])) <= 8 && !strings.ContainsAny(next[:who[0]], "，,：:")
	})
}
