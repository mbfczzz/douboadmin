package provider

import (
	"cmp"
	"context"
	"doubo/server/internal/billing"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/store"
	"encoding/json"
	"errors"
	"slices"
	"strings"
)

// MixSharesVoice: the versions of a batch have one script, voice and length,
// so one 配音 and one AI 配乐 serve them all. Automatic films each make
// their own.
func MixSharesVoice(in core.JobInput) bool {
	return in.Mix != nil && (in.Mix.Narration || in.Mix.SoundModel != "") && in.Mix.Sound == nil && in.Mix.Style != core.AutoFilm
}

// laterVersion: a batch's first version already pays for what they share.
func laterVersion(in core.JobInput) bool {
	return MixSharesVoice(in) && in.Mix.Batch != "" && in.Mix.Variant != 0
}

// MixVoiceUnits prices a mix's audio turns at most, its 配音 (once a line of
// a voice edit) and its AI 配乐 or effect: the hold.
func MixVoiceUnits(ctx context.Context, s store.Store, in core.JobInput) (int64, error) {
	return voiceUnits(ctx, s, in, nil)
}

// MixVoiceUsed is what they came to: each made sound by its actual seconds.
func MixVoiceUsed(ctx context.Context, s store.Store, j core.Job, in core.JobInput) (int64, error) {
	return voiceUnits(ctx, s, in, func(part string) (float64, error) { return madeSeconds(ctx, s, soundID(j, part)) })
}

func voiceUnits(ctx context.Context, s store.Store, in core.JobInput, made func(string) (float64, error)) (int64, error) {
	mix, reads := in.Mix, 0
	switch {
	case mix == nil || mix.TTSModel == "":
	case mix.Sound != nil:
		if slices.Contains([]string{"cast", "redub", "translate"}, mix.Sound.Action) {
			reads = len(mix.Sound.Voices)
		}
	case mix.Narration && !laterVersion(in):
		reads = 1
	}
	units, err := soundUnits(ctx, s, in, made)
	if err != nil || reads == 0 {
		return units, err
	}
	voice, err := audioUnits(ctx, s, mix.TTSModel)
	return units + voice*int64(reads), err
}

// MixSoundUnits is the made sounds' part of MixVoiceUnits.
func MixSoundUnits(ctx context.Context, s store.Store, in core.JobInput) (int64, error) {
	return soundUnits(ctx, s, in, nil)
}

// soundUnits prices each made sound by its seconds: the most it may last, or
// what made says it did. One the relay gave no length stays at the most.
func soundUnits(ctx context.Context, s store.Store, in core.JobInput, made func(part string) (float64, error)) (int64, error) {
	mix := in.Mix
	if mix == nil || mix.SoundModel == "" || laterVersion(in) || mix.Sound == nil && !mix.AIMusic && !mix.CutSounds {
		return 0, nil
	}
	m, err := audioModel(ctx, s, mix.SoundModel)
	if err != nil {
		return 0, err
	}
	total := int64(0)
	add := func(part, kind string, seconds float64) {
		if made != nil {
			actual, e := made(part)
			if err = cmp.Or(err, e); actual > 0 {
				seconds = min(seconds, actual)
			}
		}
		units, e := billing.SoundUnits(m, kind, seconds)
		total, err = total+units, cmp.Or(err, e)
	}
	if mix.Sound != nil && len(in.Assets) > 0 {
		row, e := s.Get(ctx, "assets", strings.TrimPrefix(in.Assets[0], "asset:"))
		var video media.Asset
		if e == nil {
			e = json.Unmarshal(row.Data, &video)
		}
		if e != nil && !errors.Is(e, core.ErrNotFound) { // deleted meanwhile: by the length paid for
			return 0, e
		}
		if video.Duration <= 0 {
			video.Duration = float64(in.Duration)
		}
		kind, seconds := mix.Sound.SoundKind(video.Duration, video.Size)
		add(soundPart(mix.Sound), kind, seconds)
	}
	if mix.AIMusic {
		add("music", core.SoundDub, core.DubSeconds(float64(in.Duration)))
	}
	if mix.CutSounds {
		add("cut", core.SoundDub, core.CutSeconds)
	}
	return total, err
}

// madeSeconds is how long the sound of a turn came out, 0 when not said.
func madeSeconds(ctx context.Context, s store.Store, id string) (float64, error) {
	row, err := s.Get(ctx, "executions", id)
	if errors.Is(err, core.ErrNotFound) {
		return 0, nil
	}
	var e Execution
	if err == nil {
		err = json.Unmarshal(row.Data, &e)
	}
	return e.SoundSeconds, err
}

func audioUnits(ctx context.Context, s store.Store, model string) (int64, error) {
	m, err := audioModel(ctx, s, model)
	if err != nil {
		return 0, err
	}
	return billing.VoiceUnits(m)
}

func audioModel(ctx context.Context, s store.Store, id string) (core.Model, error) {
	row, err := s.Get(ctx, "models", id)
	var m core.Model
	if err == nil {
		err = json.Unmarshal(row.Data, &m)
	}
	return m.Effective(), err
}
