package director

import (
	"regexp"
	"slices"
	"strings"

	"doubo/server/internal/core"
)

// laidOver is a text that is put on the picture, and onThing one that something
// in it bears: those stay where captions are none (core.NoSubtitleLine).
var (
	laidOver = regexp.MustCompile(`字幕|花字|大字|白字|黑字|祝福字|标题|贴纸|打出|打上|淡入|浮现|弹出|画面(?:最?[上下中底顶左右]|正中|角)[^，。；]{0,10}[“「『"]`)
	onThing  = regexp.MustCompile(`海报|招牌|门头|[店大房车]门|门[上口框]|玻璃|橱窗|车[身窗上尾头]|[货餐]车|书[页上封本]|[课图]书|课本|报纸|日历|电视|杯[身子上套]|[纸水酒]杯|[碗盘]|[雨]?伞|旗|石[头碑板上]|T恤|衫|裙|帽子|鞋|灯箱|大屏|包装|瓶|盒|袋|箱|牌|墙|纸条|信[封纸上]|屏幕|手机|横幅|黑板|菜单|衣|蛋糕|气球|春联|对联|奖状|证书|贺卡|卡片|红包|灯笼|霓虹|沙滩|锦旗|本子`)
	inQuotes = regexp.MustCompile(`[“「『"]([^”」』"\n]{1,40})[”」』"]`)
	// onScreen is laid over it for sure, whatever the sentence speaks of besides.
	onScreen = regexp.MustCompile(`画面|浮现|淡入|弹出|片[头尾]`)
	overAll  = regexp.MustCompile(`字幕|打出|打上|片[头尾]标题`)
	// written is a text that stands on something, or over the picture.
	written = regexp.MustCompile(`(?:[写印刻绣题贴喷标刷]|显示|大字|白字|黑字|花字|字样|字是|文字|标题|招牌|字幕|打出|打上)[^“「『《"。；]{0,8}[“「『《"]`)
	// unquoted is such a text behind a colon: "画面上方出现大字：6月18开业".
	unquoted = regexp.MustCompile(`(?:大字|白字|黑字|花字|字样|标题|字幕|打出)[^，。；：:\n]{0,6}[：:]\s*([^“「，。；\n]{1,40})`)
)

// laid is the first text that the plan's picture or shots lay over it.
func (p Plan) laid() string {
	texts := []string{p.Picture}
	for _, s := range p.Shots {
		texts = append(texts, s.Picture)
	}
	for _, one := range strings.FieldsFunc(strings.Join(texts, "\n"), func(r rune) bool { return strings.ContainsRune("。；\n", r) }) {
		for _, at := range inQuotes.FindAllStringSubmatchIndex(one, -1) {
			before, behind := one[:at[0]], one[at[1]:] // the clause that has the words, without them
			if to := strings.IndexAny(behind, "，,、"); to >= 0 {
				behind = behind[:to]
			}
			clause := before[strings.LastIndexAny(before, "，,、")+1:] + "“" + behind
			whole := one[:at[0]] + "“" + one[at[1]:]
			switch {
			case !laidOver.MatchString(clause) && (!laidOver.MatchString(whole) || onThing.MatchString(whole)):
			case overAll.MatchString(clause), !onThing.MatchString(clause) && (onScreen.MatchString(clause) || !onThing.MatchString(whole)):
				return one[at[2]:at[3]]
			}
		}
		if m := unquoted.FindStringSubmatch(one); m != nil {
			return m[1]
		}
	}
	return ""
}

// lettering is what is laid over a film: its captions field, or only those
// words that its shots tell where a rule forbids all others.
func (p Plan) lettering() string {
	if p.Captions == "" && p.laid() != "" && slices.ContainsFunc(p.Rules, core.BansCaptions) {
		return "only"
	}
	return p.Captions
}

// lettered is the plan with that row as the one place that says what is written
// on the picture: where some words are to be, "无字幕" in another row would have
// the server take them all for forbidden (core.PrepareVideoPrompt).
func (p Plan) lettered() Plan {
	if p.Captions = p.lettering(); p.Captions != "only" && p.Captions != "speech" {
		return p
	}
	return p.each(func(s string) string {
		if !core.BansCaptions(s) {
			return s
		}
		return strings.TrimSpace(clauses.ReplaceAllStringFunc(s, func(one string) string {
			if core.BansCaptions(one) {
				return ""
			}
			return one
		}))
	}, func(s string) string { return s })
}

// clauses are a text's, one that only says what is left out of the next with it
// ("除结尾那行字外，…").
var clauses = regexp.MustCompile(`(?:除[^，,。；;！!\n]+外[，,]\s*)?[^，,。；;！!\n]+[，,。；;！!\n]*`)

// onPicture is the row on that.
func (p Plan) onPicture() string {
	look := ""
	if p.Letters != "" {
		look = strings.Trim(p.Letters, "。；，, ") + "，"
	}
	return map[string]string{
		"only":   "【画面文字】后加的字只有镜头里写明要打出的那几个，字形清楚、一字不差，" + look + "没有别的后加文字；实景招牌和包装上的字照原样。",
		"speech": "【画面文字】" + p.captioned() + "。",
	}[p.Captions]
}

// captioned has all that is said written under it, as the user wants that to
// look; where and in which colour, if they do not say.
func (p Plan) captioned() string {
	where, look := "都在画面下方显示字幕，", strings.Trim(p.Letters, "。；，, ")
	if inPlace.MatchString(look) { // and it is said once, as they say it
		where = "都显示字幕，"
	}
	if look != "" {
		look += "，"
	}
	if !inColour.MatchString(look) {
		look += "白字黑边，"
	}
	return "说的每一句话" + where + look + "和声音同步，一字不差；写明了字幕内容的，照写明的显示"
}

var (
	inPlace  = regexp.MustCompile(`[上下左右][方边部面侧]|[顶底][部端]|居中|正?中[央间]|[左右][上下]角|角落|竖排|靠[上下左右]|最[上下]|两[侧边]`)
	inColour = regexp.MustCompile(`[白黑红黄蓝绿紫橙粉金银灰彩青棕米褐橘]|色|描边`)
)

// tells is a line as the prompt has it, with what is written under it where the
// user wants that to stand, and without it where they want no captions.
func (p Plan) tells(l Line) string {
	if p.Captions == "none" {
		l.Caption = ""
	}
	if said := l.said(); inPlace.MatchString(p.Letters) {
		return strings.Replace(said, "（画面下方字幕：", "（字幕：", 1)
	} else {
		return said
	}
}
