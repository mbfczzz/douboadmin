package core

import "regexp"

// postPolish: all it takes to make a finished video ready to be shown, left to
// the Agent (一键精修 on its card says it this way).
const postPolish = `精修(?:$|[^图照])|(?:直接|可以|能)发布?的?成片|包装(?:一下|成片)`

// How the moves of post_moves.go are asked for. A generation's prompt has the
// same words of what it shows (镜头旋转, 节奏紧凑的短片, 无缝转场), so each takes
// what is said of a film that is there.
var (
	postMoveAsk = regexp.MustCompile(`镜像(?:$|[^世空人宇])|(?:左右|水平|上下)` + postRest + `{0,2}(?:翻转|颠倒|反了|反过来)|` +
		`(?:^|[^头绕])旋转\s*(?:90|180|270|九十|一百八十?|两百七十?)\s*度|(?:^|[我面频子下帧它后再，,\s])(?:向|往)?[左右]转\s*(?:90|180|270|九十|一百八十?)\s*度|时针` + postRest + `{0,2}转\s*(?:90|180|270|九十|一百八十?)\s*度|拍[歪倒横反]了|(?:^|画面|视频|片子|把它|帮我|给我|[，,])转正|` +
		`[加用换改做]` + postRest + `{0,4}(?:叠化|溶解|擦除)|(?:开头|结尾|片头|片尾|最后|两头|首尾)` + postRest + `{0,4}渐[显隐入出]|` +
		`紧凑(?:一|些|点|$)|(?:冷场|卡壳)(?:太|了|的?(?:地方|部分|片段)|都?[剪去删])|[剪去删减]` + postRest + `{0,6}(?:冷场|卡壳)|气口|电流声|` + postPolish)
	// Words for its picture by what they say: 加个花字, 把卖点打在画面上.
	postMoveWrite = regexp.MustCompile(`[加打放印贴标]` + postRest + `{0,6}(?:文字|花字|大字|引导语|价格|卖点)(?:$|[^案说的战号])|` +
		`(?:花字|大字|引导语|价格|卖点)` + postRest + `{0,3}[写打标放加印贴](?:在|到|上)`)
)
