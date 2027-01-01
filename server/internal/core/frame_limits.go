package core

import (
	"regexp"
	"strings"
)

var (
	behindOnly        = regexp.MustCompile(`(?:只|仅)(?:拍摄?|留|要|给|见|露出?)(?:人物|女主|男主|她|他|的)*背影|全程背对`)
	outlineOnly       = regexp.MustCompile(`(?:全程|纯|只见|只留|只要|只拍|只保留)(?:人物|的|轮廓)*剪影`)
	shoesOnly         = regexp.MustCompile(`(?:只|仅)(?:拍摄?|展示|要|露出?)(?:这双|那双|脚上|脚下|一双|两只|的|运动|跑|球|高跟|皮)*鞋`)
	hideFace          = regexp.MustCompile(`(?:不(?:要|能|许|需要|用)?|别|严禁|禁止|避免)(?:再|让|人物|女主|男主|她|他)*(?:拍到?|拍摄|拍出|露出?|出现|显示|看见|看到|展示|有)(?:任何|人物|女主|男主|她|他|的)*(?:人脸|面部|脸部|正脸|脸|五官)|(?:人脸|脸部|正脸|面部|脸)(?:不要|不|别)(?:露|入镜|出现)`)
	paperWithoutWords = regexp.MustCompile(`(?:不(?:能|要|许|用)?|禁止|避免|无|别)(?:有|出现|显示|展示|看见|露出|任何|可见|可读|的|加|一个)*(?:文字|汉字|字)(?:[。；，,、！？\s]|$)`)
	requiresFace      = regexp.MustCompile(`眼窝|眼神|眼睛|近眼|鼻影|嘴角|嘴部|口型|脸部|面部|侧脸|瞳孔|双眼|眼平|正脸|眉间`)
)

// A local framing is not a restriction on the entire video. A more
// specific request ("只拍鞋子") takes precedence over a general face ban.
func restrictedFrame(q string) string {
	fallback := ""
	for _, line := range strings.FieldsFunc(q, func(r rune) bool { return strings.ContainsRune("。；!?！？\n", r) }) {
		if localView.MatchString(line) && !lockEvery.MatchString(line) {
			continue
		}
		for _, option := range []struct {
			re   *regexp.Regexp
			kind string
		}{{outlineOnly, "silhouette"}, {behindOnly, "back"}, {handsOnly, "hands"}, {shoesOnly, "shoe"}, {hideFace, "concealed"}} {
			for _, hit := range option.re.FindAllStringIndex(line, -1) {
				if notLocked.MatchString(line[:hit[0]]) || strings.HasSuffix(line[:hit[0]], "不是") {
					continue
				}
				if option.kind != "concealed" {
					return option.kind
				}
				fallback = option.kind
			}
		}
	}
	return fallback
}
