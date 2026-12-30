package core

import (
	"regexp"
	"slices"
)

// A swap may be meant for part of the video only ("前3秒保持原来的人", "变装后换成
// 图片1的人"). In the rest the original is to be seen, and must not be hidden.

const (
	numeral  = `[0-9０-９一二两三四五六七八九十]+`
	oneShot  = `(?:最后一个?|第` + numeral + `个?)镜头|最后一?幕`
	someTime = `[前后]` + numeral + `秒|[前后]半[段部]分?`
	anyPart  = `(?:` + someTime + `|变[装身][前后]|开头|结尾|一开始|` + oneShot + `)`
	laterOn  = `(?:第?` + numeral + `秒(?:以|之)?后|第` + numeral + `秒(?:开始|起)?|后` + numeral + `秒|后半[段部]分?|[变换转][装身]后|中途|` + oneShot + `)`
	andSo    = `[^` + clauseEnd + `：:不别勿没]` // between the time and what is then, never against it
)

var (
	// staysAWhile: the original's own person is there for a time, or it is left alone.
	staysAWhile = regexp.MustCompile(anyPart + andSo + `{0,8}?(?:保持|保留|沿用|还是|仍[是为]|是|用)[^` + clauseEnd + `：:]{0,3}原(?:来|片|视频)[里中]?的?(?:人|女|男|她|他|主角|演员|模特|` + faceWord + `)|` +
		`(?:` + someTime + `)(?:画面|内容|人物?|[女男]主|都|也|先)*(?:不变|不动|(?:不要?|别)换)|只替?换` + andSo + `{0,4}?(?:` + someTime + `)`)
	// comesLater: it is only then that somebody of a photo comes.
	comesLater = regexp.MustCompile(laterOn + `(` + andSo + `{0,12}?)(?:换|变|改)[成为][^` + clauseEnd + `：:]{0,3}(?:图片?\s*[0-9]|照片)([^` + clauseEnd + `]{0,8})`)
	// fromTheFirst is all along, and noOne what else changes then.
	fromTheFirst = regexp.MustCompile(`^第[1１一]秒`)
	noOne        = regexp.MustCompile(sceneThing + `|字幕|水印|标题|声音|音乐|配乐|衣|裙|裤|鞋|包|产品|商品`)
)

// SwapsForATime: only for part of the video is somebody else to be there.
func SwapsForATime(prompt string) bool {
	return staysAWhile.MatchString(prompt) || slices.ContainsFunc(comesLater.FindAllStringSubmatch(prompt, -1), func(said []string) bool {
		return !fromTheFirst.MatchString(said[0]) && !noOne.MatchString(said[1]) && !noOne.MatchString(said[2])
	})
}
