package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
)

// postSound is one sound a 后期 job (core/post.go) has made: a relay turn of
// its own, sent with the others, paid for once, reused by a later round.
type postSound struct {
	part, kind string
	seconds    float64 // at most
	video      int     // the one it is made from, whole; -1: none
	ask        core.JobInput
}

// postSounds lists them: of video N its speech in another language
// ("translate-N") or taken apart ("separate-N") and the sounds made to its
// picture ("effects-N"); of what comes out its "music", and its "reading"
// where no 配音 model reads the 旁白. mood: what the video is about (moodOf).
func postSounds(in core.JobInput, videos []media.MixAsset, mood string) []postSound {
	p := in.Post()
	if p == nil || in.Mix.SoundModel == "" {
		return nil
	}
	list := []postSound{}
	edit := func(i int, words string, track core.SoundTrack) {
		turn := core.Job{Input: core.JobInput{Prompt: words, Mix: &core.MixInput{Sound: &track}}}
		kind, seconds := track.SoundKind(videos[i].Seconds, videos[i].Size)
		list = append(list, postSound{track.Action + "-" + strconv.Itoa(i), kind, seconds, i, soundAsk(turn, videos[i])})
	}
	for i := range videos {
		switch {
		case p.Translate != "":
			edit(i, "", core.SoundTrack{Action: "translate", Language: p.Translate})
		case p.Voice == "vocal" || p.Voice == "backing":
			edit(i, "", core.SoundTrack{Action: "separate", Stem: p.Voice})
		}
		if p.Effects != "" {
			edit(i, p.Effects, core.SoundTrack{Action: "effects", Full: true})
		}
	}
	dub := func(part, prompt string) {
		most := core.DubSeconds(float64(in.Duration))
		list = append(list, postSound{part, core.SoundDub, most, -1, dubAsk(prompt, most)})
	}
	if in.Mix.AIMusic {
		mix := *in.Mix
		mix.Narration = p.Narration != ""
		feel := "轻松自然，节奏舒服"
		if mood != "" {
			feel = "贴合视频内容的情绪，自然耐听"
		}
		dub("music", scorePrompt(float64(in.Duration), feel, mood, &mix))
	}
	if p.Narration != "" && in.Mix.TTSModel == "" {
		voice := "自然亲切的声音"
		if in.Voice != "" {
			voice = in.Voice
		}
		dub("reading", fmt.Sprintf("用%s朗读引号里的话，一字不差，只读一遍，一开始就出声，读完就停，语速自然，不要背景音乐、音效和环境声。“%s”", voice, strings.NewReplacer("“", "", "”", "", `"`, "").Replace(p.Narration)))
	}
	return kept(p, list)
}

// postVideos are the job's videos as its sounds are priced by; one deleted
// meanwhile counts as long as what comes out.
func postVideos(in core.JobInput, find func(id string) (media.Asset, error)) ([]media.MixAsset, error) {
	videos := make([]media.MixAsset, len(in.Assets))
	for i, id := range in.Assets {
		id = strings.TrimPrefix(id, "asset:")
		a, err := find(id)
		if err != nil && !errors.Is(err, core.ErrNotFound) {
			return nil, err
		}
		if a.Duration <= 0 {
			a.Duration = float64(in.Duration)
		}
		videos[i] = media.MixAsset{ID: id, Seconds: a.Duration, Size: a.Size}
	}
	return videos, nil
}

// postState is what a 后期 job found out before its first sound, kept on its
// row (MixWords): the videos with nothing to translate or take apart.
type postState struct {
	Silent []int `json:"silent"`
}

// makePostSounds has every sound made, by part. A silent video is left out of
// 翻译 and 分离, so nothing is paid for it.
func (p *Mix) makePostSounds(ctx context.Context, j core.Job, videos []media.MixAsset, row *core.Record, e *Execution) (map[string]string, error) {
	sounds, made, waiting := postSounds(j.Input, videos, p.moodOf(ctx, j)), map[string]string{}, false
	maps.Copy(made, j.Input.Post().Made)
	silent, err := p.silent(ctx, j, videos, sounds, row, e)
	if err != nil {
		return nil, err
	}
	if j.Input.ParentID != "" { // tried again: what the failed one had made is not made twice
		turns := []string{Narration(j).ID}
		for _, s := range sounds {
			turns = append(turns, soundID(j, s.part))
		}
		p.inherit(ctx, j, turns)
	}
	for _, s := range sounds {
		if s.needsVoice() && slices.Contains(silent, s.video) {
			continue
		}
		ref, err := p.makeSound(ctx, j, s.part, s.ask, row, *e)
		if errors.Is(err, ErrPending) {
			waiting = true
			continue
		}
		if err != nil {
			return nil, err
		}
		made[s.part] = ref
	}
	if text := j.Input.Post().Narration; text != "" && j.Input.Mix.TTSModel != "" && made["reading"] == "" {
		turn := Narration(j)
		turn.Input.Prompt = text
		_ = p.Store.Progress(ctx, j, 8, "正在配音…")
		ref, err := p.narrate(ctx, j, turn)
		switch {
		case errors.Is(err, ErrPending):
			waiting = true
		case errors.Is(err, ErrUncertain), errors.Is(err, ErrRetryLater):
			return nil, err
		case err != nil:
			return nil, p.narrationFailed(ctx, j, row, *e, err)
		}
		made["reading"] = ref
	}
	if waiting {
		return nil, ErrPending
	}
	return made, nil
}

func (s postSound) needsVoice() bool {
	return s.kind == core.SoundTranslate || s.kind == core.SoundSeparate
}

// silent finds the videos without a sound before 翻译 or 分离 is paid for.
func (p *Mix) silent(ctx context.Context, j core.Job, videos []media.MixAsset, sounds []postSound, row *core.Record, e *Execution) ([]int, error) {
	state := postState{Silent: []int{}}
	if len(e.MixWords) > 0 && json.Unmarshal(e.MixWords, &state) == nil || !slices.ContainsFunc(sounds, postSound.needsVoice) {
		return state.Silent, nil
	}
	dir, err := os.MkdirTemp("", "post-listen-")
	if err != nil {
		return nil, ErrRetryLater
	}
	defer os.RemoveAll(dir)
	for i, a := range videos {
		path, temp, err := p.Media.MixFetch(ctx, a, dir)
		if err != nil {
			return nil, ErrRetryLater
		}
		if !p.Renderer.(postRenderer).Audible(ctx, path) {
			state.Silent = append(state.Silent, i)
		}
		if temp {
			_ = os.Remove(path)
		}
	}
	if ctx.Err() != nil {
		return nil, ErrRetryLater
	}
	if len(state.Silent) == len(videos) {
		return nil, p.fail(ctx, row, *e, 5103, "原视频没有声音，请换一段有声音的视频", "")
	}
	e.MixWords = core.Data(state)
	if p.checkpoint(ctx, row, *e) != nil {
		return nil, ErrPending
	}
	return state.Silent, nil
}

// readingRate is how much faster a 旁白 is read to end with the picture.
func readingRate(seconds, total float64) float64 {
	return math.Max(1, math.Min(1.4, seconds/math.Max(1, total-0.2)))
}
