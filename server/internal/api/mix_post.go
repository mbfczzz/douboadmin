package api

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/provider"
	"doubo/server/internal/store"
	"doubo/server/internal/vision"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// 后期 (core/post.go) is a job like any other: quoted, confirmed, submitted.
// A client says what is to be done; which models do it is decided here, so
// what is offered and what is taken never differ.

const (
	postBytes  = 1 << 30 // of all its videos together
	postMusic  = 0.3     // how loud music is unless asked otherwise
	postSpeech = "视频要在 4 秒到 6 分钟之间、200 MB 以内，才能处理里面的人声"
	postWatch  = "视频要在 4 秒到 6 分钟之间、200 MB 以内，才能看着画面配音效；也可以写清要哪些声音"
)

// postTools is what 后期 can do now, nil when AI混剪 is not open.
func (a *Server) postTools(ctx context.Context) *core.PostTools {
	if _, ready := a.mixReady(ctx); !ready {
		return nil
	}
	tools := &core.PostTools{Erase: a.MixTools.CanErase && a.Vision.Ready(), Hear: a.Speech.Ready() && a.Objects != nil,
		Tight: a.MixTools.CanQuiet, Clean: a.MixTools.CanClean}
	if a.Objects != nil {
		tools.Dub = a.postSoundModel(ctx, core.SoundDub) != ""
		tools.Translate = a.postSoundModel(ctx, core.SoundTranslate) != ""
		tools.Separate = a.postSoundModel(ctx, core.SoundSeparate) != ""
	}
	var reader string
	if reader, tools.Voices = a.postReader(ctx); reader != "" {
		if m, err := a.model(ctx, reader); err == nil {
			tools.ReadMost = m.Settings.PromptLimit("audio")
		}
	}
	return tools
}

// postSoundModel is the first sound model on sale that makes all of these.
func (a *Server) postSoundModel(ctx context.Context, modes ...string) string {
	rows, err := store.AllRecords(ctx, a.Store, "models", "")
	if err != nil {
		return ""
	}
	best := core.Model{}
	for _, row := range rows {
		var m core.Model
		if json.Unmarshal(row.Data, &m) == nil && (best.ID == "" || m.Sort < best.Sort) &&
			!slices.ContainsFunc(modes, func(mode string) bool { return !a.soundReady(m, mode) }) {
			best = m
		}
	}
	return best.ID
}

// postReader is the 配音 model that reads a 旁白, and its voices.
func (a *Server) postReader(ctx context.Context) (string, []string) {
	models, err := a.mixVoices(ctx)
	if err != nil || len(models) == 0 {
		return "", nil
	}
	return models[0]["id"].(string), models[0]["voices"].([]string)
}

// validatePost checks a 后期 job, says in its prompt what it does, and gives
// it the length it comes out at. One that only gives a new frame or colour
// to a video another 后期 laid words on, or takes its subtitles off, becomes
// that 后期 done again with the change (core/post_under.go): where that can
// be done for nothing more than the job asked itself.
func (a *Server) validatePost(ctx context.Context, user string, in *core.JobInput) error {
	if under, ok := a.underWords(ctx, user, *in); ok && a.checkPost(ctx, user, &under) == nil {
		p := under.Post()
		if !slices.ContainsFunc(p.SoundParts(len(under.Assets), under.Mix.AIMusic), func(part string) bool { return p.Made[part] == "" }) {
			*in = under // every sound it had is there to be used again: none is made, none paid for
			return nil
		}
	}
	return a.checkPost(ctx, user, in)
}

// underWords is a job on one video as core.JobInput.Under makes it, when a
// 后期 of this user made that video.
func (a *Server) underWords(ctx context.Context, user string, in core.JobInput) (core.JobInput, bool) {
	if in.Post() == nil || len(in.Assets) != 1 {
		return in, false
	}
	page, err := a.Store.JobPage(ctx, core.JobQuery{User: user, Kind: "mix", Status: "succeeded", Page: 1, Size: 100})
	if err != nil {
		return in, false
	}
	video := strings.TrimPrefix(in.Assets[0], "asset:")
	for _, j := range page.Items {
		if core.ResultID(j.ID) == video {
			j = provider.CameOut(ctx, a.Store, j)
			made := map[string]string{}
			if j.Input.Post() != nil {
				made = provider.MadeFor(ctx, a.Store, j)
			}
			return in.Under(j.Input, made)
		}
	}
	return in, false
}

func (a *Server) checkPost(ctx context.Context, user string, in *core.JobInput) error {
	asked, tools := in.Mix, a.postTools(ctx)
	if tools == nil || asked.Post == nil || asked.Style != core.PostStyle {
		return fmt.Errorf("请重新选择要做的处理")
	}
	p := asked.Post.Clone()
	before := a.madeBefore(ctx, user, in.SessionID, p)
	lengths, err := a.postVideos(ctx, user, in.Assets, p, before)
	if err != nil {
		return err
	}
	total, err := p.Check(lengths)
	if err != nil {
		return err
	}
	switch {
	case in.Ratio != "" && !slices.Contains(core.PostRatios, in.Ratio):
		return fmt.Errorf("请选择可用的画面比例")
	case asked.CaptionStyle != "" && !slices.Contains(core.MixCaptionStyles, asked.CaptionStyle):
		return fmt.Errorf("请选择字幕样式")
	case p.Erase && !tools.Erase:
		return fmt.Errorf("去字幕暂不可用，请去掉这一项再试")
	case p.Tight && !tools.Tight:
		return fmt.Errorf("剪掉停顿暂不可用，请去掉这一项再试")
	case p.Clean && !tools.Clean:
		return fmt.Errorf("降噪暂不可用，请去掉这一项再试")
	case p.Subtitles != nil && len(p.Subtitles.Lines) == 0 && !tools.Hear && p.Narration == "":
		return fmt.Errorf("自动识别字幕暂不可用，可以自己填写字幕")
	}
	if l := p.Logo; l != nil && l.Image != "" {
		if err := a.mixAsset(ctx, user, strings.TrimPrefix(l.Image, "asset:"), "image"); err != nil {
			return fmt.Errorf("logo 图片不可用，请换一张图片")
		}
	}
	mix := core.MixInput{Style: core.PostStyle, Post: p, KeepOriginalAudio: p.Voice != "mute", CaptionStyle: asked.CaptionStyle,
		Music: asked.Music, AIMusic: asked.AIMusic && asked.Music == ""}
	if err := a.postSounds(ctx, user, in, asked, &mix, before); err != nil {
		return err
	}
	in.Mix = &mix
	in.Mode, in.Quality, in.Resolution, in.TemplateID, in.Feature = "", "", "", "", ""
	steps := in.PostSteps()
	if len(steps) == 0 {
		return fmt.Errorf("请选择要做的处理")
	}
	in.Prompt, in.Duration = strings.Join(steps, "，"), int(math.Ceil(total-0.01))
	return a.checkSession(ctx, user, in) // unlike a cut, it stays in its project
}

// postVideos are the lengths of the user's videos, each one that can be
// worked over as asked.
func (a *Server) postVideos(ctx context.Context, user string, ids []string, p *core.PostEdit, before map[string]bool) ([]float64, error) {
	if len(ids) == 0 || len(ids) > core.MaxPostVideos {
		return nil, fmt.Errorf("请选择 1 至 %d 条视频", core.MaxPostVideos)
	}
	lengths, bytes := make([]float64, len(ids)), int64(0)
	for i, id := range ids {
		if slices.Contains(ids[:i], id) {
			return nil, fmt.Errorf("有视频重复，请重新选择")
		}
		if err := a.mixAsset(ctx, user, id, "video"); err != nil {
			return nil, err
		}
		var file media.Asset
		row, err := a.Store.Get(ctx, "assets", id)
		if err != nil || json.Unmarshal(row.Data, &file) != nil || file.Duration <= 0 {
			return nil, fmt.Errorf("读不出第 %d 条视频的时长，请重新上传", i+1)
		}
		voiced := p.Translate != "" || p.Voice == "vocal" || p.Voice == "backing"
		effects := p.Effects != "" && !a.reused(ctx, user, p.Made["effects-"+strconv.Itoa(i)], before) // to be made
		switch bytes += file.Size; {
		case bytes > postBytes:
			return nil, fmt.Errorf("视频一共超过 1 GB，请分几次处理")
		case voiced && !core.SoundVideo(file.Duration, file.Size):
			return nil, fmt.Errorf(postSpeech)
		case effects && file.Duration > core.MaxPostSeconds: // made from its start, six minutes at most: a later clip would be silent
			return nil, fmt.Errorf("第 %d 条视频超过 %d 分钟，请先剪短，再配音效", i+1, core.MaxPostSeconds/60)
		case effects && core.ByPicture(p.Effects) && !core.SoundVideo(file.Duration, file.Size):
			return nil, fmt.Errorf(postWatch)
		case p.Erase && file.Size > vision.FileLimit:
			return nil, fmt.Errorf("第 %d 条视频太大，去不了字幕，请压缩后再试", i+1)
		}
		lengths[i] = file.Duration
	}
	return lengths, nil
}

// postSounds names the models that make what is asked for and keeps only
// what will be made, so nothing else is charged.
func (a *Server) postSounds(ctx context.Context, user string, in *core.JobInput, asked, mix *core.MixInput, before map[string]bool) error {
	p, modes, voice := mix.Post, []string{}, strings.TrimSpace(in.Voice)
	in.Voice = ""
	if mix.Music != "" {
		if !strings.HasPrefix(mix.Music, "asset:") {
			return fmt.Errorf("请重新选择背景音乐")
		}
		if err := a.mixAsset(ctx, user, mix.MusicAsset(), "audio"); err != nil {
			return err
		}
	}
	if mix.Music != "" || mix.AIMusic {
		if mix.MusicVolume = min(1, asked.MusicVolume); mix.MusicVolume < 0.01 { // unsaid, or too low to be heard at all
			mix.MusicVolume = postMusic
		}
	}
	if mix.AIMusic {
		if mix.MusicNote = strings.TrimSpace(asked.MusicNote); utf8.RuneCountInString(mix.MusicNote) > core.MaxMusicNote || strings.ContainsRune(mix.MusicNote, 0) {
			return fmt.Errorf("配乐要求最多 %d 字", core.MaxMusicNote)
		}
	}
	parts := p.SoundParts(len(in.Assets), mix.AIMusic)
	for part, ref := range p.Made { // only what this job needs, and the user has
		if !slices.Contains(parts, part) || !a.reused(ctx, user, ref, before) {
			delete(p.Made, part)
		}
	}
	toMake := func(kind string) bool {
		return slices.ContainsFunc(parts, func(part string) bool { return strings.HasPrefix(part, kind) && p.Made[part] == "" })
	}
	if toMake("reading") {
		model, voices := a.postReader(ctx)
		if mix.TTSModel = model; model != "" {
			if m, err := a.model(ctx, model); err != nil || utf8.RuneCountInString(p.Narration) > m.Settings.PromptLimit("audio") {
				return fmt.Errorf("旁白太长，请精简后再试")
			}
			voice = core.PostTools{Voices: voices}.VoiceNamed(voice)
		}
	}
	if p.Narration != "" {
		if in.Voice = voice; utf8.RuneCountInString(voice) > 40 || strings.ContainsAny(voice, "\x00\n“”\"") {
			return fmt.Errorf("旁白的声音请用一句话描述")
		}
	}
	add := func(yes bool, mode string) {
		if yes {
			modes = append(modes, mode)
		}
	}
	add(toMake("effects") || toMake("music") || toMake("reading") && mix.TTSModel == "", core.SoundDub)
	add(toMake("translate"), core.SoundTranslate)
	add(toMake("separate"), core.SoundSeparate)
	if len(modes) == 0 {
		return nil
	}
	mix.SoundModel = a.postSoundModel(ctx, modes...)
	if mix.SoundModel == "" && len(modes) == 2 { // no model makes both: one for each
		if mix.VoicesModel = a.postSoundModel(ctx, modes[1]); mix.VoicesModel != "" {
			mix.SoundModel = a.postSoundModel(ctx, modes[0])
		}
	}
	if mix.SoundModel == "" || a.Objects == nil {
		return fmt.Errorf("AI 声音暂不可用，请去掉配音效、配乐这类处理再试")
	}
	return nil
}
