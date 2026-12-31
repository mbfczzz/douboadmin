package core

import (
	"regexp"
	"slices"
	"strings"
)

// Our row on captions (noSubtitlePrefix) is the same on every plan, and the
// clients know it by its words. To the model it goes as the film needs it: "keep
// the writing in the scene" went beside the user's own "no signs, no phone
// numbers", and "nothing but filmed pictures" on a drawn film.

const signOrPhone = `(?:招牌|门牌|店招|电话|可读|任何文字|所有文字|文字和数字)`

var (
	// noWriting has no writing of the scene's in the picture either ("不出现招牌和电
	// 话", not "不虚构招牌"), wantsSign has the shop's own sign read.
	noWriting = regexp.MustCompile(`(?:不(?:要|再|会|得|能|许|可)*(?:出现|显示|复制|露出|展示|附?带入?|拍到?|有|保留|生成)|禁止(?:出现|生成)?|避免(?:出现)?|去掉|忽略)(?:[^。；;，,地\n]{0,14}|[】：:][^。；;\n]{0,14})` + signOrPhone +
		`|(?:没有|无)(?:任何|其他|多余|可读的?|真实|清晰的?|店名|店铺|门店|商家|人名|地名|品牌|字幕|水印|标识|(?i:logo)|二维码|价格|文字|[、和及或与])*` + signOrPhone)
	wantsSign = regexp.MustCompile(`(?:招牌|门头|店名|店招|门牌)[^。；;，,\n]{0,10}(?:清[晰楚]|可读|可见|入画|保留|照原|为准|写着)`)
	// noPhone is on the numbers alone, beside a sign that is to be read.
	noPhone = regexp.MustCompile(`(?:不(?:要|能|许|得)?(?:出现|显示|露出|带|拍到?|有|保留)|无|禁止(?:出现)?|避免(?:出现)?|去掉)[^。；;\n]{0,10}(?:电话|手机号|号码)`)
	// drawnFilm is one that nobody filmed, not a print on something in it.
	drawnFilm = regexp.MustCompile(`(?:动画|动漫|卡通|漫画|插画|手绘|水墨|水彩|皮克斯|迪士尼|黏土|粘土|像素|赛璐璐|二维|(?i:[23]d)|三维)\s*(?:动画|动漫|渲染|风|片|短片|视频|质感|效果|感|画面|形式|版)|(?:全片|全程|整体|画风|风格|做成|整条|影片)[^。；;，,\n]{0,6}(?:动画|动漫|卡通|漫画|插画|手绘|水墨|皮克斯|迪士尼)`)
	// avoids opens a list of what is not to be seen ("避免：塑料感，卡通感"), which a clause
	// on how the film is made ends.
	avoids  = regexp.MustCompile(`不|非|无|避免|禁止|别|负面|反向`)
	madeSo  = regexp.MustCompile(`做成|改成|采用|使用|画成|整体|全片|全程|画风|风格(?:为|是|：)`)
	sayings = regexp.MustCompile(`[^。；;，,\n]+|[。；;\n]`)
)

// isDrawn: a prompt is of a film that nobody films.
func isDrawn(prompt string) bool {
	list := false
	for _, part := range sayings.FindAllString(prompt, -1) {
		switch no := avoids.MatchString(part); {
		case strings.ContainsAny(part, "。；;\n"), !no && madeSo.MatchString(part):
			list = false
		case no:
			list = true
		}
		if !list && drawnFilm.MatchString(part) {
			return true
		}
	}
	return false
}

// SentPrompt is a video prompt as its model gets it with these files, never longer
// than it was.
func SentPrompt(prompt string, refs []Reference) string {
	rest := strings.ReplaceAll(prompt, noSubtitlePrefix, "")
	if rest == prompt {
		return prompt
	}
	row := noSubtitlePrefix
	if !slices.ContainsFunc(refs, func(r Reference) bool { return r.Type == "video" }) {
		row = strings.Replace(row, "参考视频中已有的字幕和文字叠层必须移除，不继承、不复刻。", "", 1)
	}
	if own := "保留真实场景及商品包装本身的文字。"; !wantsSign.MatchString(rest) && noWriting.MatchString(rest) {
		row = strings.Replace(row, own, "只留商品包装文字，招牌电话不可读。", 1)
	} else if noPhone.MatchString(rest) {
		row = strings.Replace(row, own, "只留招牌和包装文字，电话不可读。", 1)
	}
	if isDrawn(rest) {
		row = strings.Replace(row, "纯净的实拍画面", "纯净的画面", 1)
	}
	return strings.ReplaceAll(prompt, noSubtitlePrefix, row)
}
