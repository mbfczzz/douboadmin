package core

import (
	"regexp"
	"slices"
	"strings"
)

// A script first tells who is in it ("人物：\n妈妈：温柔，爱唠叨。"), and what one does
// may stand where their words would ("女：转身离开"). Neither is a line.

var (
	peopleHead = regexp.MustCompile(`^[【\[#*\s]*(?:主要|出场|固定)?(?:人物|角色|人设|演员)(?:设定|介绍|关系|设置|形象|表)?[】\]*]*\s*[：:]?\s*$`)
	oneOfThem  = regexp.MustCompile(`^[^\n：:]{1,14}[：:]\s*\S`)
	// someTrait tells of a person what no line says of itself.
	someTrait = regexp.MustCompile(`温柔|善良|活泼|调皮|霸道|高冷|冷漠|沉稳|稳重|老实|憨厚|精明|热情|内向|外向|幽默|傲[慢娇]|嘴笨|外冷内热|沉默寡言|慈[祥爱]|能干|爱唠叨|好面子|心软|[一二三四五六七八九十0-9]岁|白领|总裁|程序员|服务员|快递员|外卖员|少爷|少奶奶|全程|不露脸|不说话|不需要|只在|声音(?:甜美|低沉|温柔|沙哑)|饰演|扮演|愧疚|委屈`)
	// justLabel is no name of anybody's: "人物：女友小雅／男友阿哲".
	justLabel = regexp.MustCompile(`^(?:人物|主角|角色|主体|演员|客户)$`)
	// saysNone is in the row of a shot where nobody speaks ("台词：无。").
	saysNone = regexp.MustCompile(`^(?:无|没有|暂无|/|-+)(?:台词|对白|旁白|口播)?[。.]?$`)
	// doesOnly is what somebody does, and no more.
	doesOnly = regexp.MustCompile(`^(?:(?:轻轻|缓缓|慢慢|突然|默默|直接|红着眼|流着泪|笑着|哭着|低着头)*(?:转身(?:离开|走开?|就走)?|(?:转|扭)头(?:离开|就走)|离开|哭了|[大痛]哭|哭起来|[流落]泪|[微苦冷大]笑|笑了|[点摇低抬仰]头|[点摇]了[点摇]头|[低抬]起?下?头|沉默|不说话|不[语理]|无语|愣住|愣了一?下?|愣在原地|怔住|叹气|叹了口气|起身|坐下|站起来?|(?:接过|端起|递过|抱住|甩开|捂住|推开)[^我你您咱吗吧呢啊！？!?，,。]{1,8})[，,、]?){1,3}[。.]?$`)
	// speaksToThem has whom one speaks to, no name of the one who does ("当众批评老李").
	speaksToThem = regexp.MustCompile(`批评|嘲[讽笑]|质问|训斥|责[备怪]|安慰|提醒|告诉|反驳|指责|吐槽|[喊骂问说看对向跟]`)
	// aLoudness is how loud one speaks, behind their name ("女友小声").
	aLoudness = regexp.MustCompile(`(?:小|大|低|轻|柔|冷|厉|齐)声?$`)
)

// spokenRows is these rows without those that tell who somebody is or what they
// do, where from is the first line in quotes, past all of the text if there is none.
func spokenRows(text string, rows []standing, from int) []standing {
	talking := false                                                      // a row of the script came
	announced := linesAbove(text) != nil || strings.Contains(text, "台词：") // these are the lines, it says
	return slices.DeleteFunc(rows, func(l standing) bool {
		words := strings.TrimSpace(l.Words)
		switch {
		case saysNone.MatchString(words):
			return true
		case l.exact || l.By == "" || narrators.MatchString(l.By):
		case doesOnly.MatchString(words), stageAction(words):
			return true
		case !talking && !chats.MatchString(words) && (l.to <= from && from < len(text) || justLabel.MatchString(l.By) || someTrait.MatchString(words) && !announced || amongPeople(text[:l.head])):
			return true
		}
		talking = true
		return false
	})
}

// amongPeople: what stands before a row is a list of the film's people, by a
// heading of its own.
func amongPeople(before string) bool {
	rows := strings.Split(strings.TrimRight(before, " \t•·-*"), "\n")
	for _, row := range slices.Backward(rows) {
		if row = strings.TrimLeft(row, " \t•·-*"); peopleHead.MatchString(row) {
			return true
		} else if row != "" && !oneOfThem.MatchString(row) {
			return false
		}
	}
	return false
}
