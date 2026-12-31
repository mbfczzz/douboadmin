package core

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// BindPost turns a reply's 后期 plan into one that is submitted as it stands
// ("input", what the client sends as the job): every video named is found,
// times are kept to its length, and only what can be done now stays. What
// cannot be made comes back as text, with no plan.
func (r *Reel) BindPost(reply string) string {
	at, said := lastPostPlan(reply)
	if at == nil {
		return reply
	}
	head, tail := reply[:at[0]], reply[at[1]:]
	refuse := func(why string) string {
		return strings.TrimSpace(strings.TrimSpace(planFence.ReplaceAllString(head, "")) + "\n\n" + why)
	}
	if r == nil {
		return refuse("这次没能核对项目里的视频，请再说一次要做的处理。")
	}
	r.onTapped(said)
	fields, before := said, map[string]any(nil) // before: what the finished 后期 it changes did
	base := r.revised(said)
	if base != nil {
		if r.untimed(base, said) {
			return refuse("那条视频剪掉过停顿，时间和原片对不上了。请先只说要剪哪一段，剪好后再改别的。")
		}
		if before = r.planOf(base.Edit.Input); before == nil {
			return refuse("那条视频用到的原片已经删掉了，没法只改其中一项。请说一下要处理哪条视频、怎么处理。")
		}
		if fields = r.again(base, before, said); said["base"] == nil && readYes(said["erase"]) && before["subtitles"] != nil {
			// Written for the video as it came out: the subtitles to come off are the ones put on then. It is done
			// again without them, and nothing is repaired.
			if said["subtitles"] == nil {
				delete(fields, "subtitles")
			}
			if before["erase"] == nil {
				delete(fields, "erase")
			}
		}
	} else if name := readText(said["base"], 40); name != "" {
		onVideo(fields, name) // no 后期, or done over it as it came out: it is what is worked on
	}
	delete(fields, "base")
	had, asked := readPost(before), readPost(fields)
	if asked.narration != had.narration || asked.say != had.say {
		asked.say = r.Tools.VoiceNamed(asked.say)
	}
	if base == nil && simpleJoin(fields) {
		if all, note := r.completeCuts(asked.clips); note != "" {
			asked.clips, head = all, note+"\n\n"
		}
	}
	in, clips, issue := r.cut(asked.clips)
	if issue != "" {
		return refuse(issue)
	}
	missing := r.allow(&asked, had)
	for _, lost := range missing {
		for _, key := range postFields[lost] {
			if fields[key] = before[key]; fields[key] == nil {
				delete(fields, key)
			}
		}
	}
	changes := asked.changes(had)
	r.fill(&in, asked)
	if base != nil && slices.Equal(asked.texts, had.texts) && len(had.texts) > 0 {
		if r.moveTexts(&in, base.Edit.Input); len(in.Mix.Post.Texts) == 0 {
			delete(fields, "texts")
		} else {
			fields["texts"] = in.Mix.Post.Texts
		}
	}
	if kept := asked.subtitles; base != nil && kept != nil && had.subtitles != nil && slices.Equal(kept.Lines, had.subtitles.Lines) {
		if r.moveLines(&in, base.Edit.Input); in.Mix.Post.Subtitles == nil {
			delete(fields, "subtitles")
		} else if len(kept.Lines) > 0 {
			fields["subtitles"] = withLines(fields["subtitles"], in.Mix.Post.Subtitles.Lines)
		}
	}
	total, err := in.Mix.Post.Check(r.lengths(in.Assets))
	if err != nil {
		return refuse(err.Error() + "。")
	}
	if most := r.Tools.ReadMost; most > 0 && utf8.RuneCountInString(in.Mix.Post.Narration) > most { // as the job would be refused (api validatePost)
		return refuse("旁白太长，一次最多读 " + strconv.Itoa(most) + " 字，请精简或分成两条视频。")
	}
	if base == nil { // asked of a video that words were laid on here: done under them, as the job will be taken
		in, total = r.under(in, total)
	}
	steps := in.PostSteps()
	if base != nil {
		in.keep(base, total)
		if steps = changes; len(steps) == 0 && len(missing) == 0 {
			steps = in.anew(readPost(said))
		}
	}
	lost := ""
	if len(missing) > 0 {
		lost = strings.Join(missing, "、") + "现在还做不了"
	}
	switch {
	case len(steps) == 0 && lost != "":
		return refuse(lost + "，这条视频先保持原样。")
	case len(steps) == 0 && base != nil:
		return refuse("那条视频已经是这样处理的，不用再做一遍。想改哪一项可以直接告诉我。")
	case len(steps) == 0:
		return refuse("想怎么处理这条视频？可以剪短、拼接、改横竖屏，或处理字幕和声音。")
	case lost != "" && !strings.Contains(head, "做不了"):
		head = strings.TrimSpace(head) + "\n\n" + lost + "，已经从方案里去掉。\n\n"
	}
	if cheaper := r.cheaper(in); cheaper != "" && !strings.Contains(head, "先剪") {
		head = strings.TrimSpace(head) + "\n\n" + cheaper + "\n\n"
	}
	if base != nil {
		steps = append(steps, restAsBefore)
	}
	fields["kind"], fields["clips"], fields["steps"] = "post", clips, steps
	fields["title"] = firstText(readText(fields["title"], 20), "后期处理")
	delete(fields, "prompt") // an older mini-program would show it as a video to generate
	fields["duration"], fields["input"] = trimSeconds(total), in
	if planFence.MatchString(head) { // a plan written before it, given up for this one: one reply shows one plan
		head = strings.TrimSpace(planFence.ReplaceAllString(head, "")) + "\n\n"
	}
	return head + "```plan\n" + string(Data(fields)) + "\n```" + tail
}

// cheaper tells how the same takes fewer points: a sound made from a video is
// paid for by the whole of it, however little of it is used.
func (r *Reel) cheaper(in JobInput) string {
	p, used := in.Mix.Post, map[string]float64{}
	for _, c := range p.Clips {
		from, to := c.Span(r.of(in.Assets[c.Asset]).Seconds)
		used[strconv.Itoa(c.Asset)] += to - from
	}
	for _, part := range p.SoundParts(len(in.Assets), false) {
		what, at, made := strings.Cut(part, "-")
		if !made { // 旁白 has a length of its own
			continue
		}
		i, _ := strconv.Atoi(at)
		whole, some := r.of(in.Assets[i]).Seconds, used[at]
		if p.Made[part] == "" && whole-some > 10 && some < whole*0.6 {
			name := map[string]string{"effects": "音效", "translate": "翻译", "separate": "人声分离"}[what]
			return name + "按整条原片 " + trimNumber(math.Round(whole)) + " 秒算积分，这次只用其中 " + trimNumber(math.Round(some)) + " 秒。想省积分，回复「先剪出来」：剪好不扣积分，再处理声音就按剪好的长度算。"
		}
	}
	return ""
}

// fill puts what is asked for into the job.
func (r *Reel) fill(in *JobInput, asked postAsked) {
	p := in.Mix.Post
	p.Joint, p.Speed, p.Crop, p.Erase, p.Voice = asked.joint, asked.speed, asked.ratio != "" && !asked.whole, asked.erase, asked.voice
	p.Translate, p.Effects, p.Narration, p.Subtitles, p.Title = asked.translate, asked.effects, asked.narration, asked.subtitles, asked.title
	p.Levels, p.Look, p.Logo = asked.levels, asked.look, asked.logo
	p.Tight, p.Reverse, p.Flip, p.Turn, p.Fades, p.Clean, p.Texts = asked.tight, asked.reverse, asked.flip, asked.turn, asked.fades, asked.clean, asked.texts
	if asked.logoFile != "" && p.Logo != nil {
		p.Logo.Image = "asset:" + storedAs(r.Pictures, asked.logoFile)
	}
	in.Ratio, in.Mix.CaptionStyle = asked.ratio, asked.style
	if asked.wantsMusic {
		if in.Mix.MusicVolume = min(asked.volume, 100) / 100; asked.file != "" {
			in.Mix.Music = "asset:" + storedAs(r.Sounds, asked.file)
		} else {
			in.Mix.AIMusic, in.Mix.MusicNote = true, asked.music
		}
	}
	if p.Narration != "" {
		in.Voice = asked.say
	}
}

func (r *Reel) lengths(assets []string) []float64 {
	list := make([]float64, len(assets))
	for i, id := range assets {
		list[i] = r.of(id).Seconds
	}
	return list
}

const (
	postNoVideo = "项目里还没有可以处理的视频。先生成或上传一条，再说要怎么处理。"
	postNotMade = "那条视频还在生成。等它完成后再说一次，我马上处理。"
)

// cut finds the clips' videos. The last of one part and the first of the next
// are joined where the next one was made to go on from.
func (r *Reel) cut(asked []postCut) (JobInput, []map[string]any, string) {
	in := JobInput{Kind: "mix", Model: MixModelID, Assets: []string{}, Mix: &MixInput{Style: PostStyle, Post: &PostEdit{}}}
	if len(asked) == 0 { // of the one spoken of; with none to speak of, said as it is
		switch v := r.meant(); {
		case v != nil:
			asked = []postCut{{video: v.Name}}
		case len(r.Videos) == 0:
			return in, nil, postNoVideo
		default:
			return in, nil, postNotMade
		}
	}
	shown, videos := []map[string]any{}, []*ReelVideo{}
	for _, c := range asked {
		v := r.find(c.video)
		if c.video == "" { // a stretch, of the one spoken of
			v = r.meant()
		}
		switch {
		case v == nil && len(r.Videos) == 0:
			return in, nil, postNoVideo
		case v == nil && c.video == "": // a stretch of the one spoken of, and none is finished yet
			return in, nil, postNotMade
		case v == nil:
			return in, nil, "没找到要处理的是哪条视频。请说一下是第几段，或者说「最新的那条」。"
		case v.Asset == "":
			return in, nil, postNotMade
		case v.Seconds <= 0:
			return in, nil, "读不出那条视频的时长，暂时处理不了。可以把它保存后重新上传再试。"
		case c.from >= v.Seconds-postClipMin || c.to > 0 && c.to-c.from < postClipMin:
			return in, nil, "这条视频一共 " + trimNumber(v.Seconds) + " 秒，要用的时间段对不上。请说一下从第几秒到第几秒。"
		}
		if !slices.Contains(in.Assets, v.Asset) {
			in.Assets = append(in.Assets, v.Asset)
		}
		videos = append(videos, v)
	}
	for i, v := range videos {
		c := asked[i]
		if c.to >= v.Seconds-0.1 {
			c.to = 0
		}
		if next := i + 1; c.to == 0 && v.Until > c.from+1 && next < len(videos) && v.Part > 0 && videos[next].Part == v.Part+1 && asked[next].from < 0.5 {
			c.to = v.Until
		}
		clip, show := PostClip{slices.Index(in.Assets, v.Asset), c.from, c.to}, map[string]any{"video": v.Name}
		if c.from > 0 {
			show["from"] = c.from
		}
		if c.to > 0 {
			show["to"] = c.to
		}
		in.Mix.Post.Clips, shown = append(in.Mix.Post.Clips, clip), append(shown, show)
	}
	return in, shown, ""
}

func trimSeconds(v float64) float64 {
	n, _ := strconv.ParseFloat(trimNumber(v), 64)
	return n
}

// WithoutPostInput is an earlier 后期 plan as its writer wrote it, without
// what was added to submit it.
func WithoutPostInput(reply string) string {
	at, fields := lastPostPlan(reply)
	if at == nil {
		return reply
	}
	for _, key := range []string{"input", "steps", "duration"} {
		delete(fields, key)
	}
	return reply[:at[0]] + "```plan\n" + string(Data(fields)) + "\n```" + reply[at[1]:]
}
