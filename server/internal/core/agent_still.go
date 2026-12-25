package core

import (
	"regexp"
	"strings"
)

// Still is a picture cut from one of the project's videos because the user
// asked for one in words (截一张第3秒的画面, 把最后一帧存下来): taken as the
// turn is run (provider.stillTurn) and kept among the project's materials,
// so the next message can use it. No model is asked, nothing is paid.
type Still struct {
	Video string  // by its name in the Reel
	Name  string  // 图片N, in the project; "": it could not be taken
	At    float64 // its second, 0: the end
}

var (
	stillAsk = regexp.MustCompile(`截帧|截[一个张]*图|定格|(?:截|取|抽|抓|存|保存|导出|拿)` + postRest + `{0,10}?(?:一?[张帧幅]|画面)|` +
		`(?:最后一?帧|尾帧|第一帧|首帧|(?:结尾|开头|最后|秒)的?(?:那一?)?(?:画面|帧))` + postRest + `{0,6}?(?:截|取|存|保存|导出|拿|发我|给我)`)
	// A picture of the user's own, a cut of the video by seconds, or a frame for the next part (a drama's own turn).
	stillNot    = regexp.MustCompile(`上传|发你|发给你|手机截|聊天|[这那]张|图片?[0-9]|首尾帧|接着|继续|往下|下一[段条集]`)
	stillSecond = regexp.MustCompile(`第?\s*(?:([0-9]+)\s*(?:分钟?|[:：])\s*)?([0-9]+(?:\.[0-9]+)?|[一二两三四五六七八九十]+)\s*秒`)
	stillOut    = strings.NewReplacer("导出", "取", "截出", "截", "取出", "取", "抽出", "抽") // 导出1分20秒那一帧 makes nothing new
	stillLast   = regexp.MustCompile(`最后|结尾|末尾|尾帧|结束`)
	stillFirst  = regexp.MustCompile(`第一帧|首帧|开头|开始|片头`)
	stillHalf   = regexp.MustCompile(`中间|一半`)
)

// AsksStill: a picture is to be cut from a video that is there.
func AsksStill(q string) bool {
	text := filmText(q)
	return stillAsk.MatchString(text) && !stillNot.MatchString(text) && !AsksCover(q) && !MakesNew(stillOut.Replace(q))
}

// StillSecond is the second asked for of a video so long; 0 its end, which
// it also is where none was said.
func StillSecond(q string, seconds float64) float64 {
	text := filmText(q)
	switch at := saidSecond(text, stillSecond); {
	case at > 0:
		return at
	case stillFirst.MatchString(text) && !stillLast.MatchString(text):
		return 0.1 // the first picture that is surely there
	case stillHalf.MatchString(text):
		return seconds / 2
	}
	return 0
}

// StillOf is the video a still is asked from.
func (r *Reel) StillOf(q string) *ReelVideo {
	if names := r.Watched(q, 1); len(names) > 0 {
		return r.find(names[0])
	}
	return nil
}

// note tells the turn what was cut, or that it could not be.
func (s *Still) note() string {
	const own = "点那条视频卡片的「更多 → 截帧」可以自己拖着选一帧，还能保存到相册"
	switch {
	case s == nil:
		return ""
	case s.Name == "":
		return "【截帧】用户要从" + s.Video + "截一张画面，这次没截到。告诉用户：" + own + "。不出方案。\n"
	}
	when := "最后一帧"
	if s.At > 0 {
		when = "第 " + trimNumber(s.At) + " 秒的画面"
	}
	return "【截帧】已按用户这句话截好" + s.Video + when + "，就是 @" + s.Name + "，已放进项目素材。告诉用户截好了、截的是哪一秒、它叫" + s.Name +
		"，可以直接说「用" + s.Name + "做首帧拍下一条」「拿它做封面」；想要别的时刻再说第几秒，" + own + "。不出方案。\n"
}
