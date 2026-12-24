package api

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/provider"
	"slices"
)

// leaveBatch: a batch's later version leaves the 配音 and 配乐 they share to
// its first, which pays for them. They share them only when they are the
// same sounds: one sent with no first of this user's, or with another
// script, voice or music than its first has, is a version on its own, as a
// retried one is. It makes its own and pays for them, so naming a batch
// never makes them free. A first that failed still counts: the versions
// after it were priced with it, and none is charged more than was confirmed.
func (a *Server) leaveBatch(ctx context.Context, user string, in *core.JobInput) error {
	mix := in.Mix
	if in.Kind != "mix" || mix == nil || mix.Batch == "" || mix.Variant == 0 || !provider.MixSharesVoice(*in) {
		return nil
	}
	page, err := a.Store.JobPage(ctx, core.JobQuery{User: user, Kind: "mix", Page: 1, Size: 100})
	if err != nil {
		return err
	}
	if slices.ContainsFunc(page.Items, func(j core.Job) bool {
		first := j.Input.Mix
		return first != nil && first.Batch == mix.Batch && first.Variant == 0 && sameSounds(j.Input, *in)
	}) {
		return nil
	}
	alone := *mix
	alone.Batch, alone.Unique = "", false
	in.Mix = &alone
	return nil
}

// sameSounds: all that names a batch's shared 配音, 配乐 and 转场音效
// (provider.Narration, soundID) is the same in both versions.
func sameSounds(first, later core.JobInput) bool {
	a, b := first.Mix, later.Mix
	return first.Prompt == later.Prompt && first.Voice == later.Voice && first.Duration == later.Duration &&
		a.Narration == b.Narration && a.TTSModel == b.TTSModel && a.SoundModel == b.SoundModel &&
		a.Style == b.Style && a.AIMusic == b.AIMusic && a.MusicNote == b.MusicNote && a.CutSounds == b.CutSounds
}
