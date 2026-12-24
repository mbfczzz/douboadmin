package core

import (
	"regexp"
	"slices"
	"strings"
)

// Cover is the picture a cover of one of the project's videos is drawn over,
// cut from that video as the turn is run (provider.coverTurn).
type Cover struct {
	Video   string  // by its name in the Reel
	Picture string  // its asset
	Name    string  // 图片N, in the project
	At      float64 // its second, 0: the end
	Ratio   string
	Seen    bool // the chat model is shown it
}

const (
	coverWord = `(?:封面|头图|首图)`
	coverFilm = `(?:视频|短片|片子|宣传片|大片|成片|原片|短剧|剧集|广告|vlog)`
	coverStop = `[张帧幅]?(?:$|[吧呢啊，,。！!；\s]|(?:做|当|作为?|为)(?:封面|底图|准))`
)

var (
	coverAsk = regexp.MustCompile(`(?:做|来|出|生成|设计|画|制作|配|加|要|弄|搞|选|挑|截|换|当)` + postRest + `{0,14}?` + coverWord + `|给` + postRest + `{2,14}?` + coverWord + `|^` + coverWord + `图?(?:呢|吧)?$`)
	// A cover of something else, or only what to write on one.
	coverNot = regexp.MustCompile(`(?:商品|产品|店|菜|书|专辑|单曲|歌曲?|课程|文章|公众号|ppt|直播间?|朋友圈)` + postRest + `{0,8}?` + coverWord + `|` + coverWord + postRest + `{0,4}(?:文案|怎么|如何|建议|思路)`)
	coverOf  = regexp.MustCompile(coverFilm) // but 给这条探店视频做封面 is of the video
	// Its own words, and names of the video that are 后期 where they stand alone.
	coverOwn = regexp.MustCompile(coverWord + `图?字?|标题|片名|大字|文字|整[部条]|成片|完整[版的]?`)
	coverAt  = regexp.MustCompile(`(?:用|取|拿|截|挑|选|把|以|换)` + postRest + `{0,8}?` + filmTime + postRest + `{0,6}?` + coverWord)
	// "做一条探店视频，再配一张封面": there is no video to draw it over yet.
	coverLater = regexp.MustCompile(`(?:做|拍|出|制作|创作|生成|来|写|弄|搞|要)(?:一?[条个支部段]|[几两三0-9]+[条个支部段])` + postRest + `{0,16}?` + coverFilm + `|[做变拍]成[^的，,。；！？\n]{0,8}?视频|` +
		`(?:做|拍|出|来|生成)一?条(?:$|[，,。；！!\s])|(?:做|拍|出|生成|制作)视频|` + filmLong + `的?` + postRest + `{0,10}?` + coverFilm)
	coverOfIt  = regexp.MustCompile(`^[号用]?的?[^，,。；！？\n再和跟与加配并带有还要做出]{0,8}` + coverWord)
	coverMade  = regexp.MustCompile(`刚|已经|之前|上[次一]`)
	coverThere = regexp.MustCompile(`[这那]一?[条个部段支]|第` + postRest + `{1,3}[条个部段]|[我它]的|给\s*` + filmLong)
	// Another picture for the cover just planned or drawn: a second of the
	// video (视频改成15秒 is none), or any other.
	coverMove  = regexp.MustCompile(`(?:用|取|拿|截|挑|选|以|换成?|改[成用]|要)(?:视频|它|原片|片子|成片|[里中的]){0,3}` + filmTime + coverStop)
	coverThen  = regexp.MustCompile(`^` + filmTime + `[张帧幅]?(?:$|[吧呢，,。！!]|更|[比最]?较?好|就)`)
	coverPoint = regexp.MustCompile(`第|画面|帧|^[用取拿截挑选以]`)
	coverWhole = regexp.MustCompile(`整[部条]|成片|完整|全片`)
	coverOther = regexp.MustCompile(`(?:换|改用|另?选|重新?[选挑取截找]|再[来选挑取截找出])(?:成|用)?(?:别的|其[他它]的?|另外?|一|个){0,3}(?:[张帧幅](?:$|[^脸])|(?:画面|底图|镜头|瞬间|时刻))`)
)

// AsksCover: a cover is to be made for a video that is there, and nothing
// done to it.
func AsksCover(q string) bool {
	text := filmText(q)
	other := slices.ContainsFunc(coverNot.FindAllString(text, -1), func(said string) bool { return !coverOf.MatchString(said) })
	return coverAsk.MatchString(text) && !other && !AgentTextOnly(q) && !coverComes(text) && !asksEdit(coverOwn.ReplaceAllString(text, ""))
}

// coverComes: the video itself is to be made first.
func coverComes(text string) bool {
	return !coverMade.MatchString(text) && slices.ContainsFunc(coverLater.FindAllStringIndex(text, -1), func(at []int) bool {
		clause := text[max(0, strings.LastIndexAny(text[:at[0]], "，,。；！？!?\n")):at[1]]
		return !coverThere.MatchString(clause) && !coverOfIt.MatchString(text[at[1]:])
	})
}

// CoverSecond is the second of the video a cover was asked from, 0 for none.
func CoverSecond(q string) float64 { return saidSecond(filmText(q), coverAt) }

// MovesCover: another picture of the video is wanted for its cover, at this
// second (用第8秒的画面) or any other (换一张).
func MovesCover(q string) (at float64, other bool) {
	text := filmText(q)
	if at = saidSecond(text, coverAt, coverThen); at == 0 && coverPoint.MatchString(coverMove.FindString(text)) {
		at = saidSecond(text, coverMove)
	}
	return at, coverOther.MatchString(text)
}

// CoverGoesOn is the video whose cover was just planned or drawn when a
// message picks another picture for it, "" else. jobs: the project's, the
// newest first; names, frames: its files, and those cut from a video.
func CoverGoesOn(q string, jobs []Job, names map[string]string, frames map[string]FilmStart) string {
	if at, other := MovesCover(q); at == 0 && !other || AsksCover(q) {
		return ""
	}
	for _, j := range jobs {
		plan, over := planWork(j), []string{}
		switch {
		case j.Status == "failed":
			continue
		case j.Input.Kind == "image":
			for _, id := range j.Input.Assets {
				over = append(over, names[id])
			}
		case plan.Kind == "image":
			over = pictureRefs(plan.Prompt)
		case plan.JobID == "" && !IsWork(j.Input.Kind) && !HasPostPlan(j.Result):
			continue // only talk
		}
		for _, name := range over {
			if from := frames[name].From; from != "" {
				return from
			}
		}
		return ""
	}
	return ""
}

// Covered is the video a cover is of: the one a message names, else the one
// (its asset) whose cover is made again, else, for 整部, the one put together
// from others, else the one it is about.
func (r *Reel) Covered(q, was string) *ReelVideo {
	text := filmText(canonicalFiles(q))
	named := len(r.named(text)) > 0
	if v := r.of(was); v != nil && !named {
		return v
	}
	if !named && r.About == "" && coverWhole.MatchString(text) {
		for i := len(r.Videos) - 1; i >= 0; i-- {
			if v := &r.Videos[i]; v.Asset != "" && v.Edit != nil && len(v.Edit.Input.Assets) > 1 {
				return v
			}
		}
	}
	if names := r.Watched(q, 1); len(names) > 0 {
		return r.find(names[0])
	}
	return nil
}

func (c *Cover) note() string {
	if c == nil {
		return ""
	}
	at := "最后"
	if c.At > 0 {
		at = "第" + trimNumber(c.At) + "秒"
	}
	shape := ""
	if c.Ratio != "" {
		shape = "，画幅 " + c.Ratio
	}
	return strings.Join([]string{
		"【封面】用户要的是" + c.Video + "的封面。底图已经从它" + at + "的画面取好：@" + c.Name + "，已加进项目素材，不用让用户上传。",
		"出一份 kind 为 image 的方案" + shape + "，以 @" + c.Name + " 的画面为准：人物长相、服装、场景和构图不变，只把光线、清晰度做好。",
		"再加一行不超过 8 字的标题，放在中上部，不挡脸；标题按视频内容写，用户给了就一字不差用原文，说不要字就不加。",
		"正文说一句用的是哪一秒的画面，想换可以说「用第几秒的画面」。",
	}, "")
}
