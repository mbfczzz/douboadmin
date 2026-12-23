package core

import (
	"regexp"
	"strings"
)

// People name what a wish is on first and then stop ("背景的话，换成海边", "女主
// 呢戴墨镜"), or say "可以的话". Without that it reads as any other.

var (
	onTopic = regexp.MustCompile(`^(?:那|还有|然后|至于|对于)*(?:(?P<of>` + things + `|@?图片?[0-9]+|` + voiceName + `|台词|对白)(?:的话|呢|嘛)|(?P<thing>[^` + clauseEnd + `的]{1,6})的话|(?P<who>` + castActor + `)[这那]边)[呢嘛]?[\s：:]*(?P<rest>.*)$`)
	// theyDo is no change to what someone says ("女主的话改短一点").
	theyDo = regexp.MustCompile(`^[也都就先还再更要给让]*(?:` + byPhoto + `|(?:不|别)[用要]?再?[换管动戴穿染剪坐站拿抱笑]|换(?:[一个]*[件套身条顶副双]|掉)|[戴穿染剪坐站拿抱]|(?:保[留持]|去掉)?(?:原来|原片)?的?(?:` + lookWords + `|` + accessory + `|脸|表情|动作)|[脸手头瘦胖高矮白笑哭走跑看]|年轻|好看|漂亮|开心|高兴|放松)`)
	wool   = regexp.MustCompile(`^(?:[子绒料]|大衣|外套|裙|帽)`)
	unsure = regexp.MustCompile(`太|喜欢|想|能|行|可以|方便|合适|需要|觉得|如果|要是|[说讲喊念]|感觉|时间|空$`)
	// joins only ties a wish to the one before.
	joins = regexp.MustCompile(`^(?:但是?|可是|不过|而且|并且|顺便)[，,\s]*(` + things + `|台词|对白|` + voiceName + `|[把将让给请要别换改加去保]|不[要用变换改])`)
	ifSo  = regexp.MustCompile(`^(?:(?:如果|要是|若)?(?:可以|能|行|方便|有?可能|允许)的话|(?:如果|要是)(?:可以|能|行|方便))[呢吧]?[\s]*`)
)

// topical is a request without such words.
func topical(text string) string {
	if !containsAny(text, "的话", "呢", "嘛", "边", "如果", "要是", "但", "可是", "不过", "且", "顺便") {
		return text
	}
	of := ""
	return withoutLeftOvers(eachClause(text, func(part, next string) string {
		if of != "" {
			part, of = of+strings.TrimSpace(part), ""
		}
		part = joins.ReplaceAllString(strings.TrimLeft(part, " "), "$1")
		bare := strings.TrimSpace(part)
		if polite := ifSo.FindString(bare); polite != "" {
			if part, bare = bare[len(polite):], bare[len(polite):]; bare == "" {
				return leftOver
			}
		}
		it := named(onTopic, bare)
		if it == nil || openLine.MatchString(bare) || wool.MatchString(it["rest"]) || it["thing"] != "" && (sortOf(it["thing"]) == "" || unsure.MatchString(it["thing"])) {
			return part // "外套呢绒材质", "不行的话"
		}
		it["of"] += it["who"] + it["thing"]
		rest, ends := it["rest"], it["rest"] == ""
		if ends {
			rest = strings.TrimSpace(next)
		}
		switch {
		case rest == "", ends && !anyActor.MatchString(it["of"]) && thingHead.MatchString(rest): // "背景的话，灯光亮一点"
			return part
		case becoming.MatchString(unquoted(rest)), (anyActor.MatchString(it["of"]) || someone.MatchString(it["of"])) && !theyDo.MatchString(rest):
			if ends && becoming.MatchString(unquoted(rest)) { // "女主的话，改成“再见”"
				of = bare
				return leftOver
			}
			return part
		case ends:
			of = it["of"]
			return leftOver
		}
		return it["of"] + rest
	}))
}
