package provider

import (
	"context"
	"doubo/server/internal/billing"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/store"
	"encoding/json"
	"errors"
	"slices"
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
	list, err := voiceCharges(ctx, s, in, nil)
	return chargedUnits(list), err
}

// MixVoiceUsed is what they came to: each made sound by its actual seconds.
func MixVoiceUsed(ctx context.Context, s store.Store, j core.Job, in core.JobInput) ([]MixCharge, error) {
	return voiceCharges(ctx, s, in, func(part string) (float64, error) {
		e, err := madeSound(ctx, s, soundID(j, part))
		if err == nil && in.Post() != nil && e.Phase == "" {
			return 0, errUnmade
		}
		return e.SoundSeconds, err
	})
}

// errUnmade: a 后期 job left this sound out (a silent video), so it is free.
var errUnmade = errors.New("没有生成这段声音")

func voiceCharges(ctx context.Context, s store.Store, in core.JobInput, made func(string) (float64, error)) ([]MixCharge, error) {
	mix, reads := in.Mix, 0
	switch {
	case mix == nil || mix.TTSModel == "":
	case mix.Post != nil:
		if mix.Post.Narration != "" && mix.Post.Made["reading"] == "" {
			reads = 1
		}
	case mix.Sound != nil:
		if slices.Contains([]string{"cast", "redub", "translate"}, mix.Sound.Action) {
			reads = len(mix.Sound.Voices)
		}
	case mix.Narration && !laterVersion(in):
		reads = 1
	}
	list, err := soundCharges(ctx, s, in, made)
	if err != nil || reads == 0 {
		return list, err
	}
	voice, err := audioUnits(ctx, s, mix.TTSModel)
	return append(list, MixCharge{Part: "voice", Times: reads, Units: voice * int64(reads)}), err
}

// MixSoundUnits is the made sounds' part of MixVoiceUnits.
func MixSoundUnits(ctx context.Context, s store.Store, in core.JobInput) (int64, error) {
	list, err := soundCharges(ctx, s, in, nil)
	return chargedUnits(list), err
}

// soundCharges prices each made sound by its seconds: the most it may last,
// or what made says it did. One the relay gave no length stays at the most.
func soundCharges(ctx context.Context, s store.Store, in core.JobInput, made func(part string) (float64, error)) ([]MixCharge, error) {
	list, err := soundParts(ctx, s, in)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	charges, models := list[:0], map[string]core.Model{}
	for _, c := range list {
		id := in.Mix.SoundModelOf(c.Part)
		m, known := models[id]
		if !known {
			if m, err = audioModel(ctx, s, id); err != nil {
				return nil, err
			}
			models[id] = m
		}
		c.AtMost = true
		if made != nil {
			actual, err := made(c.Part)
			if errors.Is(err, errUnmade) {
				continue
			}
			if err != nil {
				return nil, err
			}
			if actual > 0 {
				c.Seconds, c.AtMost = min(c.Seconds, actual), false
			}
		}
		if c.Units, err = billing.SoundUnits(m, c.kind, c.Seconds); err != nil {
			return nil, err
		}
		c.CostFen = supplierFen(c.kind, c.Seconds)
		charges = append(charges, c)
	}
	return charges, nil
}

// soundParts are the sounds a mix has made, each with the most it may last.
func soundParts(ctx context.Context, s store.Store, in core.JobInput) ([]MixCharge, error) {
	mix := in.Mix
	if mix == nil || mix.SoundModel == "" || laterVersion(in) {
		return nil, nil
	}
	var list []MixCharge
	if mix.Post != nil || mix.Sound != nil && len(in.Assets) > 0 {
		videos, err := postVideos(in, func(id string) (a media.Asset, err error) {
			row, err := s.Get(ctx, "assets", id)
			if err == nil {
				err = json.Unmarshal(row.Data, &a)
			}
			return a, err
		})
		if err != nil {
			return nil, err
		}
		if mix.Post != nil {
			for _, made := range postSounds(in, videos, "") {
				list = append(list, MixCharge{Part: made.part, kind: made.kind, Seconds: made.seconds})
			}
			return list, nil
		}
		kind, seconds := mix.Sound.SoundKind(videos[0].Seconds, videos[0].Size)
		list = append(list, MixCharge{Part: soundPart(mix.Sound), kind: kind, Seconds: seconds})
	}
	if mix.AIMusic {
		list = append(list, MixCharge{Part: "music", kind: core.SoundDub, Seconds: core.DubSeconds(float64(in.Duration))})
	}
	if mix.CutSounds {
		list = append(list, MixCharge{Part: "cut", kind: core.SoundDub, Seconds: core.CutSeconds})
	}
	return list, nil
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
