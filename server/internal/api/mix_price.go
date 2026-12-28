package api

import (
	"context"
	"doubo/server/internal/billing"
	"doubo/server/internal/core"
	"doubo/server/internal/provider"
	"doubo/server/internal/store"
	"log/slog"
)

// AI混剪 is charged only for the models it calls, each by its price in 模型管理:
// the 配音 by its voice model, AI 配乐 by its sound model, the planning by the chat model (按量, held
// at most and settled on use). Cutting on this server is free, and so are
// 视频理解 and 语音转文字, as for the Agent's materials.

// mixAsks is how many planning calls a mix job makes: an automatic film
// drafts and checks itself (none on a chosen plan); a manual one scores its
// shots when it can watch them. Subtitle, sound and erase jobs plan nothing,
// nor does one of a 素材库 (its slices are the user's).
func (a *Server) mixAsks(in core.JobInput) int {
	mix := in.Mix
	switch {
	case mix == nil || mix.Subtitles != nil || mix.Sound != nil || mix.RemoveSubtitles != nil || mix.Post != nil || mix.Pool != nil:
		return 0
	case mix.Style == core.AutoFilm && mix.Board != nil:
		return 0
	case mix.Style == core.AutoFilm:
		return 2
	case a.arrangeReady():
		return 1
	}
	return 0
}

// askHold is the most calls planning calls can cost (0 with no chat model).
func (a *Server) askHold(ctx context.Context, calls int) (int64, error) {
	if calls <= 0 || a.AskModel == nil {
		return 0, nil
	}
	m, err := a.AskModel(ctx)
	if err != nil {
		return 0, nil // nothing to call: nothing charged
	}
	return billing.AskHold(m, calls)
}

// mixHold is the most a mix job costs, and the part of it its
// 配音 and AI 配乐 are.
func (a *Server) mixHold(ctx context.Context, in core.JobInput) (total, voice int64, err error) {
	if voice, err = provider.MixVoiceUnits(ctx, a.Store, in); err != nil {
		return 0, 0, err
	}
	asks, err := a.askHold(ctx, a.mixAsks(in))
	return voice + asks, voice, err
}

// chargeAsks runs work, whose chat calls the user pays for (按量, at most
// calls calls' hold), and charges what they cost once it succeeds. A wallet
// that cannot hold it is refused before any call; with billing off nothing
// is charged.
func (a *Server) chargeAsks(ctx context.Context, user, note string, calls int, work func(context.Context) error) error {
	_, settings, err := a.platform(ctx)
	if err != nil {
		return err
	}
	if !settings.BillingEnabled {
		return work(ctx)
	}
	hold, err := a.askHold(ctx, calls)
	if err != nil {
		return err
	}
	if hold > 0 {
		wallet, err := a.Billing.Wallet(ctx, user)
		if err != nil {
			return err
		}
		if wallet.Available < hold {
			return core.ErrInsufficient
		}
	}
	tally := &provider.AskTally{}
	if err := work(provider.WithAskTally(ctx, tally)); err != nil {
		return err
	}
	used := min(tally.Units(), hold)
	if used <= 0 {
		return nil
	}
	entry := core.LedgerEntry{UserID: user, Reference: "mixask:" + core.NewID(), Kind: "job_charge", AvailableDelta: -used, Note: note}
	if err := a.Store.Atomic(context.WithoutCancel(ctx), func(tx store.Transaction) error {
		_, e := store.ApplyFunds(tx, entry)
		return e
	}); err != nil { // the user keeps what was made; the platform bears it
		slog.Warn("AI混剪对话模型扣费失败", "user", user, "units", used, "error", err)
	}
	return nil
}
