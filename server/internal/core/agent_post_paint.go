package core

import (
	"regexp"
	"slices"
)

// Colours and a logo are asked of a picture as well as of a video: they are
// 后期 only where a video is meant.

const paintMark = `(?:logo|标志|商标|水印|角标|店名|品牌名)`

var (
	paintLook = regexp.MustCompile(`太[亮暗灰]|[偏有发]一?点?[亮暗黄灰蓝]|[调提弄变]` + postRest + `{0,2}[亮暗]|压暗|[亮暗暖冷]一?[点些]|调色|校色|滤镜|色调|色温|饱和|对比度|曝光|亮度|鲜艳|黑白|[暖冷]色|` +
		`(?:颜色|色彩)` + postRest + `{0,3}(?:太|偏|更|再|淡|浓|丰富)`)
	paintLogo = regexp.MustCompile(`(?:加|放|打|贴|盖|印|带|当|换|显示|写)` + postRest + `{0,8}` + paintMark + `|` + paintMark + postRest + `{0,6}(?:加|放|打|贴|盖|印|挪|移|换|大|小)`)
	paintOn   = regexp.MustCompile(`上的?` + paintMark)                     // of a thing in the picture: 瓶子上的logo
	paintFile = regexp.MustCompile(`图片?[0-9]+|[这那]一?张(?:图片?|照片)?|图片?|照片`) // the logo's own
	// Which one: a video by name, or something that is none.
	paintVideo = regexp.MustCompile(`视频|片子|成片|短片|原片|第` + postRest + `{1,3}[段条集]|[上这那前]一?[条段]|整[条部段]`)
	paintOther = regexp.MustCompile(`图|照片|海报|封面|头像|插画|后面|以后|接下来|下一|下个`)
)

// AsksPaint: only colours or a logo are asked for, of a video: one that is
// named, or the one just spoken of (after).
func AsksPaint(q string, after bool) bool {
	text := filmText(q)
	logo := asksLogo(text)
	if logo {
		text = paintFile.ReplaceAllString(text, "")
	}
	return (logo || paintLook.MatchString(text)) && (after || paintVideo.MatchString(text)) &&
		!paintOther.MatchString(text) && !postTexts.MatchString(text) && !postNever.MatchString(text) && !MakesNew(q)
}

func asksLogo(text string) bool { return paintLogo.MatchString(text) && !paintOn.MatchString(text) }

// Paints: this message asks for them of one of the project's videos. last:
// the last thing made or planned there is one.
func (r *Reel) Paints(in JobInput, last bool) bool {
	if !AsksPaint(in.Prompt, true) {
		return false
	}
	if r.About != "" || AsksPaint(in.Prompt, false) || slices.ContainsFunc(in.Assets, func(id string) bool { return r.of(id) != nil }) {
		return true
	}
	picture := slices.ContainsFunc(in.Assets, func(id string) bool { return nameOf(r.Pictures, id) != id })
	return (!picture || asksLogo(filmText(in.Prompt))) && last
}
