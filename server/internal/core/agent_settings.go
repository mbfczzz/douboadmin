package core

import (
	"regexp"
	"strings"
)

// Read corrections in order. Only a named setting may be unlocked;
// "开头短一点" must not change the length of the entire film.
var (
	aspectChoice   = regexp.MustCompile(`9:16|16:9|1:1|3:4|4:3|21:9|横屏|竖屏|横版|竖版`)
	flexibleLength = regexp.MustCompile(`(?:时长|长度|秒数|片长)(?:就|由|交给|让|都|还是|你来|你|自己|重新|灵活|自行|帮我|按内容|看情况)*(?:定|决定|选|安排|调整|不限|随意|自动|看着办|自由发挥|按需|看内容)|(?:整条|整体|视频|成片|片子|时长|再|^)(?:再|稍微|更)?(?:短一点|短点|长点|长一点|缩短|加长|延长)`)
	// exactCopy is "1:1" for a true copy, which is no frame ("1:1复刻", "动作跟
	// 原片1:1").
	exactCopy = regexp.MustCompile(`1:1(?:[的地来去]|直接|完整|完全|高度|精准|全部)*(?:还原|复刻|复制|复原|重现|照[搬抄着做拍]|模仿|仿|翻拍|同款|一样|一致|跟拍)|(?:原[片视]频?|动作|表情|镜头|运镜|场景|完全|严格|高度)[^` + clauseEnd + `]{0,3}1:1[来做拍]?$`)
	// bareLength is one without its unit ("时长45").
	bareLength    = regexp.MustCompile(`((?:时长|片长|总长度?)[：:为是到要改成调整控制在大约\s]*)([0-9]{1,3})(\s*(?:$|[，,。；;！!\n]))`)
	rejectSetting = regexp.MustCompile(`(?:不要|不想|不用|别|不再|不做|取消|放弃|去掉)(?:再|用|做|设为|做成|改成|设置为|选|拍成|原来的|之前的|这个|这次|按)*$`)
)

// Numbers inside dialogue, titles and captions describe the content.
var spokenCopy = regexp.MustCompile(`((?:台词|对白|文案|口播|字幕|旁白|标题|画面文字|说)[^。！？；\n「『“"]{0,12})(?:「[^」]*」|『[^』]*』|“[^”]*”|"[^"]*")`)

func instructions(q string) string { return spokenCopy.ReplaceAllString(q, "${1}…") }

func digitAt(s string, i int) bool { return i >= 0 && i < len(s) && s[i] >= '0' && s[i] <= '9' }

// adjust also tells what it found of the length.
func (s *MemorySpec) adjust(q string) (wish lengthWish) {
	q = outputSettings(q)
	lead, more, _ := strings.Cut(bareLength.ReplaceAllString(aLongShot.ReplaceAllString(instructions(q), ""), "${1}${2}秒${3}"), "\n")
	for _, part := range memoryClause.Split(unspoken(more), -1) {
		n := int(countIn(named(completeLength, part)["n"]))
		whole := n > 0
		if !whole {
			n = int(countIn(named(wholeLength, part)["n"]))
		}
		if cutsPart(part) {
			s.Duration, wish = 0, lengthOpen
		} else if n > 0 && n <= MaxVideoSeconds && !sceneTiming.MatchString(part) && (whole || !memoryPart.MatchString(part)) {
			s.Duration, wish = n, lengthNamed
		}
	}
	if rows := strings.Split(strings.TrimSpace(more), "\n"); wish == lengthUnsaid && more != "" {
		if n := int(countIn(named(lastLength, rows[len(rows)-1])["n"])); n >= 5 && n <= MaxVideoSeconds {
			s.Duration, wish = n, lengthNamed
		}
	}
	lead = strings.NewReplacer("：", ":", " ", "").Replace(strings.ToLower(lead))
	for _, part := range memoryClause.Split(lead, -1) {
		timed := sceneTiming.MatchString(part)
		if !timed || cutsPart(part) {
			wish = s.length(part, wish)
		}
		if timed && containsAny(part, "之间", "都可以", "都行") { // 15到20秒之间的都可以
			s.Duration, wish = 0, lengthOpen
		}
		if part == "" || timed {
			continue
		}
		if containsAny(part, "比例你定", "比例随意", "画幅你定", "比例自动", "画幅不限") {
			s.Ratio = ""
		}
		if containsAny(part, "清晰度你定", "分辨率你定", "分辨率不限", "清晰度自动", "调高清晰度", "调低清晰度") {
			s.Resolution = ""
		}
		part = exactCopy.ReplaceAllString(part, "")
		for _, ix := range aspectChoice.FindAllStringIndex(part, -1) {
			if strings.Contains(part[ix[0]:ix[1]], ":") && (digitAt(part, ix[0]-1) || digitAt(part, ix[1])) {
				continue
			}
			ratio := part[ix[0]:ix[1]]
			switch ratio {
			case "横屏", "横版":
				ratio = "16:9"
			case "竖屏", "竖版":
				ratio = "9:16"
			}
			if rejectSetting.MatchString(part[:ix[0]]) {
				if s.Ratio == ratio {
					s.Ratio = ""
				}
			} else {
				s.Ratio = ratio
			}
		}
		for _, ix := range memoryResolution.FindAllStringIndex(part, -1) {
			res := part[ix[0]:ix[1]]
			if strings.HasSuffix(res, "k") {
				res = strings.ToUpper(res)
			}
			if rejectSetting.MatchString(part[:ix[0]]) {
				if strings.EqualFold(s.Resolution, res) {
					s.Resolution = ""
				}
			} else {
				s.Resolution = res
			}
		}
	}
	if s.Duration > 0 && wish != lengthNamed && timelineSaid(q) > float64(s.Duration) { // a script of its own, longer than the film before
		s.Duration, wish = 0, lengthOpen
	}
	return wish
}

var (
	aSetting = regexp.MustCompile(`(?i)[0-9一二两三四五六七八九十半]+(?:秒钟?|s$|分钟)|` + aspectChoice.String() + `|[0-9]{3,4}p|[124]k|(?:时长|长度|片长|视频|成片|片子|整[条体]|^)[再稍微更]*(?:[长短]一?点|缩短|加长|延长)|(?:时长|长度|片长)[再稍微更]*(?:缩短|加长|延长)`)
	settles  = regexp.MustCompile(`时长|长度|片长|秒数|比例|画幅|尺寸|清晰度|分辨率|画质|高清|超清|画面|视频|成片|片子|整[条体]|全片|[改换调变设做弄剪压缩延加控拍生][成为到在至短长制]*|[不别][要用]?|左右|以内|就?[行好]|可以|还是|稍微|一?[个条段版]|[把将给帮我的请要用是就也都再还吧了一点些先按出到至成为]`)
)

// setsOnly is a direction that only sets what the card has fields for ("改成10
// 秒", "竖屏"). In a prompt it would contradict the next one, and an edit, which
// goes by the original's length and frame.
func setsOnly(line string) bool {
	line = strings.ToLower(strings.ReplaceAll(Compact(line), "：", ":"))
	return aSetting.MatchString(line) && settles.ReplaceAllString(aSetting.ReplaceAllString(line, ""), "") == ""
}
