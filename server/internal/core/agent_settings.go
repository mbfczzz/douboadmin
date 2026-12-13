package core

import (
	"regexp"
	"strconv"
	"strings"
)

// Read corrections in order. Only a named setting may be unlocked;
// "开头短一点" must not change the length of the entire film.
var (
	aspectChoice   = regexp.MustCompile(`9:16|16:9|1:1|3:4|4:3|21:9|横屏|竖屏|横版|竖版`)
	flexibleLength = regexp.MustCompile(`(?:时长|长度|秒数|片长)(?:就|由|交给|让|都|还是|你来|你|自己|重新|灵活|自行|帮我|按内容|看情况)*(?:定|决定|选|安排|调整|不限|随意|自动|看着办|自由发挥|按需|看内容)|(?:整条|整体|视频|成片|片子|时长|再|^)(?:再|稍微|更)?(?:短一点|短点|长点|长一点|缩短|加长|延长)`)
	rejectSetting  = regexp.MustCompile(`(?:不要|不想|不用|别|不再|不做|取消|放弃|去掉)(?:再|用|做|设为|做成|改成|设置为|选|拍成|原来的|之前的|这个|这次|按)*$`)
)

// Numbers inside dialogue, titles and captions describe the content.
var spokenCopy = regexp.MustCompile(`((?:台词|对白|文案|口播|字幕|旁白|标题|画面文字|说)[^。！？；\n「『“"]{0,12})(?:「[^」]*」|『[^』]*』|“[^”]*”|"[^"]*")`)

func instructions(q string) string { return spokenCopy.ReplaceAllString(q, "${1}…") }

func digitAt(s string, i int) bool { return i >= 0 && i < len(s) && s[i] >= '0' && s[i] <= '9' }

func (s *MemorySpec) adjust(q string) {
	lead := strings.ToLower(strings.SplitN(instructions(q), "\n", 2)[0])
	lead = strings.NewReplacer("：", ":", " ", "").Replace(lead)
	for _, part := range memoryClause.Split(lead, -1) {
		if part == "" || sceneTiming.MatchString(part) {
			continue
		}
		if !containsAny(part, "开头", "结尾", "镜头", "分镜", "台词", "转场", "片头", "片尾", "旁白", "文案", "口播") && flexibleLength.MatchString(part) &&
			!containsAny(part, "不要缩短", "不要加长", "不缩短", "不延长", "别缩短", "别加长") {
			s.Duration = 0
		}
		if containsAny(part, "比例你定", "比例随意", "画幅你定", "比例自动", "画幅不限") {
			s.Ratio = ""
		}
		if containsAny(part, "清晰度你定", "分辨率你定", "分辨率不限", "清晰度自动", "调高清晰度", "调低清晰度") {
			s.Resolution = ""
		}
		for _, ix := range adDuration.FindAllStringSubmatchIndex(part, -1) {
			prefix, tail := part[:ix[0]], part[ix[1]:]
			if digitAt(part, ix[0]-1) || endsWithAny(prefix, ".", "．", "第", "前", "后", "减少", "增加", "缩短", "延长", "加长") ||
				startsWithAny(tail, "内", "开", "充", "后", "前", "钟后") || memoryPart.MatchString(part[:ix[1]]) {
				continue
			}
			n, _ := strconv.Atoi(part[ix[2]:ix[3]])
			if n < 1 || n > MaxVideoSeconds {
				continue
			}
			if rejectSetting.MatchString(prefix) {
				if s.Duration == n {
					s.Duration = 0
				}
			} else {
				s.Duration = n
			}
		}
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
}
