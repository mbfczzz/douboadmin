package api

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/store"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"
)

// mixSoundModels are the relay models AI makes sounds with, by core.SoundModes:
// for each the first one in 模型管理 that is on and open for it.
func (a *Server) mixSoundModels(ctx context.Context) map[string]core.Model {
	out := map[string]core.Model{}
	rows, err := store.AllRecords(ctx, a.Store, "models", "")
	if err != nil {
		return out
	}
	for _, row := range rows {
		var m core.Model
		if json.Unmarshal(row.Data, &m) != nil {
			continue
		}
		for _, mode := range core.SoundModes {
			if best, ok := out[mode]; a.soundReady(m, mode) && (!ok || m.Sort < best.Sort) {
				out[mode] = m
			}
		}
	}
	return out
}

func (a *Server) mixSoundUsable(ctx context.Context, id, mode string) bool {
	m, err := a.model(ctx, id)
	return err == nil && a.soundReady(m, mode)
}

func (a *Server) soundReady(m core.Model, mode string) bool {
	m = m.Effective()
	return m.MakesSound(mode) && m.Usable() && a.Relay.Ready()
}

// offerSounds adds to /api/mix/config what AI can make and what one costs
// (rate: points a second, 0 while billing is off): soundModel for music and
// effects, soundTools for the edits that can hand the video over.
func (a *Server) offerSounds(ctx context.Context, out map[string]any) {
	models := a.mixSoundModels(ctx)
	if len(models) == 0 {
		return
	}
	_, settings, err := a.platform(ctx)
	if err != nil {
		return
	}
	rate := func(m core.Model, kind string) float64 {
		if !settings.BillingEnabled {
			return 0
		}
		return m.SoundPrice(kind)
	}
	if m, ok := models[core.SoundDub]; ok {
		out["soundModel"] = map[string]any{"id": m.ID, "name": m.Name, "rate": rate(m, core.SoundDub), "watchRate": rate(m, core.SoundDubVideo),
			"effectSeconds": core.EffectSeconds, "cutSeconds": core.CutSeconds}
	}
	tools := map[string]any{}
	for _, action := range []string{"translate", "separate"} {
		mode := core.SoundTrack{Action: action}.SoundMode()
		if m, ok := models[mode]; ok && a.Objects != nil {
			tools[action] = map[string]any{"id": m.ID, "name": m.Name, "rate": rate(m, mode)}
		}
	}
	if len(tools) > 0 {
		out["soundTools"] = tools
	}
	languages := []string{}
	for _, l := range core.SoundLanguages {
		languages = append(languages, l.Name)
	}
	out["translateLanguages"] = languages
}

// validateSoundEdit checks a sound edit its SoundModel makes. The words of
// 翻译 and 分离 are the server's own: the prompt only names the job.
func (a *Server) validateSoundEdit(ctx context.Context, in *core.JobInput, seconds float64) error {
	mix, track := in.Mix, in.Mix.Sound
	if mix.TTSModel != "" || len(track.Voices) > 0 || mix.Music != "" || !a.mixSoundUsable(ctx, mix.SoundModel, track.SoundMode()) {
		return fmt.Errorf("AI 生成声音暂不可用，请换一种方式")
	}
	if track.Full && (track.Action != "effects" || track.Start != 0) {
		return fmt.Errorf("请检查声音编辑设置")
	}
	switch track.Action {
	case "effects", "music":
		if track.Stem != "" || mix.MusicVolume <= 0 || mix.MusicVolume > 1 {
			return fmt.Errorf("请设置音量")
		}
		return nil
	case "translate":
		if core.SoundLanguageCode(track.Language) == "" || track.Stem != "" {
			return fmt.Errorf("请选择目标语言")
		}
	case "separate":
		if track.Stem != "vocal" && track.Stem != "backing" {
			return fmt.Errorf("请选择要保留的人声或伴奏")
		}
	default:
		return fmt.Errorf("请检查声音编辑设置")
	}
	if track.Start != 0 || mix.KeepOriginalAudio {
		return fmt.Errorf("请检查声音编辑设置")
	}
	var file media.Asset
	row, err := a.Store.Get(ctx, "assets", in.Assets[0])
	if err != nil || json.Unmarshal(row.Data, &file) != nil || !core.SoundVideo(seconds, file.Size) {
		return fmt.Errorf("原视频需为 4 秒以上、200 MB 以内")
	}
	return nil
}

func noMadeSound(mix *core.MixInput) {
	mix.SoundModel, mix.MusicNote, mix.AIMusic, mix.CutSounds = "", "", false, false
}

// validateMadeSound keeps only what will be made, so nothing else is
// charged: an uploaded track or a volume of 0 needs no AI 配乐.
func (a *Server) validateMadeSound(ctx context.Context, mix *core.MixInput) error {
	if mix.Music != "" || mix.MusicVolume == 0 {
		mix.AIMusic = false
	}
	if !mix.AIMusic {
		mix.MusicNote = ""
	}
	if !mix.AIMusic && !mix.CutSounds {
		noMadeSound(mix)
		return nil
	}
	if utf8.RuneCountInString(mix.MusicNote) > core.MaxMusicNote || strings.ContainsRune(mix.MusicNote, 0) {
		return fmt.Errorf("配乐要求最多 %d 字", core.MaxMusicNote)
	}
	if !a.mixSoundUsable(ctx, mix.SoundModel, core.SoundDub) {
		return fmt.Errorf("AI 配乐和转场音效暂不可用，请关闭后再试")
	}
	return nil
}

// mixWords is text of a mix besides its prompt, for 内容安全.
func mixWords(in core.JobInput) []string {
	words := in.Mix.Words()
	if in.Post() != nil && in.Voice != "" { // a 旁白's voice may be described
		words = append(words, in.Voice)
	}
	return words
}
