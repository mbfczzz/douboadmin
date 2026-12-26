package core

import (
	"regexp"
	"slices"
	"strings"
)

// While a plan waits for 确认生成, "不要字幕" or "改成竖屏" is said of the plan.
// It asks for 后期 only when a video that is there is spoken of.

var (
	postMade = regexp.MustCompile(`(?:刚才|刚刚|刚|之前|最新|已经)` + postRest + `{0,8}?(?:视频|片子|短片|成片|[那这一]条)|[上前](?:[一那这]?条|一?个视频)|第\s*` + filmCount + `\s*[条个](?:视频|片子)|(?:生成|制作|做|拍|出)(?:好|完)了?的`)
	postTold = regexp.MustCompile(`上传|发[来过的]|传[来过]|说|方案|提示词`) // 刚才说的视频 is the plan
	postUnit = regexp.MustCompile(postUnites + `|完整(?:版|的?一?部|成?片|视频)|整部|合集|集锦`)
	// A picture has no sound and no length.
	postTimed = regexp.MustCompile(`视频|片[子头尾]|[成短影]片|音|声|配乐|旁白|解说|翻译|歌|剪|截|拼|秒|[倍变加减]速|慢放|快放|慢动作|放慢|[快慢]一?点|太[慢快长]`)
	postBack  = regexp.MustCompile(`[?？]|请(?:你|先)?(?:说|告诉|发|选|补充|指|确认)|说一下|告诉我|要不要|需要的话`)
)

// asksTimed: what is asked can only be said of a video.
func asksTimed(text string) bool { return postTimed.MatchString(asked(text)) }

// Waits: a message is about the plan that was not generated yet, or about
// what the last reply asked back for. jobs: the project's, the newest first.
func (r *Reel) Waits(in JobInput, jobs []Job) bool {
	text := filmText(in.Prompt)
	for _, j := range jobs {
		plan, chat := planWork(j), j.Input.Kind == "chat"
		if plan.JobID == "" {
			plan.Prompt = canonicalFiles(j.Input.Prompt)
		}
		switch {
		case j.Status == "failed" || chat && j.Input.Purpose != "" && j.Input.Purpose != "agent": // nothing came of it
		case j.Input.Kind == "image": // 标题换一个, said of the picture just drawn
			return !r.speaksOf(in, MemoryWork{}) && !asksTimed(text) && !strings.Contains(text, "字幕")
		case IsWork(j.Input.Kind) || HasPostPlan(j.Result):
			return false
		case plan.JobID != "" || chat && asksWork(j.Input.Prompt):
			return !r.speaksOf(in, plan) && !(plan.Kind == "image" && asksTimed(text))
		case r.speaksOf(j.Input, MemoryWork{}): // 刚才那条怎么样: the talk has turned to it
			return false
		}
	}
	return false
}

// Answers: a few words that answer what the last reply asked back about 后期:
// 第3秒到第8秒, 英语, 可以.
func (r *Reel) Answers(in JobInput, jobs []Job) bool {
	short := func(q string) bool { return len([]rune(q)) <= 30 }
	if !short(in.Prompt) || MakesNew(in.Prompt) || GoesOn(in.Prompt, false) || AgentTextOnly(in.Prompt) {
		return false
	}
	last := true
	for _, j := range jobs {
		if j.Status == "failed" {
			continue
		}
		if j.Input.Kind != "chat" || strings.Contains(j.Result, "```") {
			return false
		}
		said := []rune(j.Result)
		if end := string(said[max(0, len(said)-120):]); last && !postBack.MatchString(end) {
			return false
		} else if last && asksPost(filmText(end)) || AsksPost(j.Input.Prompt) || AsksPaint(j.Input.Prompt, true) {
			return true
		}
		if last = false; !short(j.Input.Prompt) {
			return false
		}
	}
	return false
}

// VideoLast: the last thing made, planned or spoken of is a video or 后期 of
// one, so a bare 亮一点 is said of it.
func (r *Reel) VideoLast(jobs []Job) bool {
	for _, j := range jobs {
		switch {
		case j.Status == "failed":
		case j.Input.Reworked() || j.Input.Kind == "video" || HasPostPlan(j.Result):
			return true
		case IsWork(j.Input.Kind) || planWork(j).JobID != "":
			return false
		case r.speaksOf(j.Input, MemoryWork{}):
			return true
		}
	}
	return false
}

func asksWork(q string) bool {
	return !AgentTextOnly(q) && !PostOnly(q) && (MakesNew(q) || AgentRemakeEdit(q, true))
}

// named are the videos a text calls by name, as it does: 视频1, 第2段.
func (r *Reel) named(text string) []string {
	names := append(appendMaterialNames(filmNamed.FindAllString(text, -1), text, false), r.placed(text)...)
	return slices.DeleteFunc(names, func(name string) bool { return r.find(name) == nil })
}

// placed are the videos a text calls by their place in the list (第二个视频):
// the user's own, then those made here. A drama's parts are not counted so.
func (r *Reel) placed(text string) (names []string) {
	var listed []string
	for _, v := range r.Videos {
		if v.Part > 0 {
			return nil
		}
		if v.Name != ReelTapped {
			listed = append(listed, v.Name)
		}
	}
	for _, g := range saidNth.FindAllStringSubmatch(text, -1) {
		if n := placeSaid(g); n >= 1 && n <= len(listed) {
			names = append(names, listed[n-1])
		}
	}
	return names
}

// speaksOf: a finished video is named, tapped or sent, and it is not what the
// plan itself works from.
func (r *Reel) speaksOf(in JobInput, plan MemoryWork) bool {
	done := 0
	for _, v := range r.Videos {
		if v.Asset != "" {
			done++
		}
		if in.About != "" || v.Asset != "" && slices.Contains(in.Assets, v.Asset) {
			return true
		}
	}
	text, uses := filmText(canonicalFiles(in.Prompt)), append(videoMentions(plan.Prompt), plan.Edit)
	for _, name := range r.named(text) {
		if v := r.find(name); v.Asset != "" && !slices.Contains(uses, name) && (v.Part == 0 || v.Part != plan.Part) {
			return true
		}
	}
	return done > 1 && postUnit.MatchString(text) ||
		slices.ContainsFunc(postMade.FindAllString(text, -1), func(said string) bool { return !postTold.MatchString(said) })
}
