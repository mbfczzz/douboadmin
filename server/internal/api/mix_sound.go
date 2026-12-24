package api

import (
	"context"
	"doubo/server/internal/core"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"
)

var soundLanguages = []string{"普通话", "英语", "日语", "韩语", "法语", "西班牙语", "德语", "泰语"}

// These skills are actions, not instructions the chat model can execute; the
// skill menu and the editor share the enabled set. Each is named by what it
// does here now: only what AI makes (a sound model on sale) is called AI, the
// rest takes the user's own audio.
func (a *Server) soundSkills(ctx context.Context, voices bool) []core.AgentSkill {
	out := []core.AgentSkill{}
	add := func(action, name, hint, icon string) {
		out = append(out, core.AgentSkill{ID: "sound-" + action, Name: name, Hint: hint, Icon: icon,
			Category: "视频后期", Output: "视频", Usage: hint})
	}
	if voices {
		add("redub", "一键重新配音", "换音色读新台词，保留画面", "microphone")
		add("cast", "多角色配音", "逐句选音色，合成多人对白", "usergroup")
		if a.Ask != nil && a.ChatReady {
			add("translate", "视频翻译配音", "把视频里的话换成另一种语言，画面不变", "translate")
		}
	}
	switch {
	case a.Objects != nil && a.postSoundModel(ctx, core.SoundDub) != "":
		add("effects", "AI 配音效", "AI 看着画面，配上动作声和环境声", "sound")
		add("music", "AI 背景音乐", "AI 写一段配乐，有人声时自动压低", "music")
	case a.arrangeReady() && a.Ask != nil:
		add("effects", "视频配音效", "上传音效，AI 推荐放在第几秒", "sound")
		add("music", "视频配乐", "上传音乐，AI 推荐起点和音量", "music")
	default:
		add("effects", "视频配音效", "上传音效，指定出现时间", "sound")
		add("music", "视频配乐", "上传音乐，铺满整条视频", "music")
	}
	if a.MixTools.CanSeparate {
		add("separate", "人声伴奏分离", "只留人声，或只留伴奏", "control-platform")
	}
	return out
}

func (a *Server) withSoundSkills(r *http.Request, all []core.AgentSkill) []core.AgentSkill {
	if !clientCapability(r, capabilitySound) {
		return all
	}
	if _, ready := a.mixReady(r.Context()); !ready {
		return all
	}
	voices, _ := a.mixVoices(r.Context())
	return append(all, a.soundSkills(r.Context(), len(voices) > 0)...)
}

func (a *Server) validateSound(ctx context.Context, user string, model core.Model, in *core.JobInput) error {
	mix, track := in.Mix, in.Mix.Sound
	if track == nil || mix.Style != "sound" || mix.Subtitles != nil || mix.Captions || mix.Transcribe ||
		mix.Arrange || mix.Trim || mix.Batch != "" || mix.Variant != 0 || mix.Narration {
		return fmt.Errorf("声音编辑不能同时剪辑、配字幕或批量提交")
	}
	if len(in.Assets) != 1 || len(model.Resolutions) == 0 || in.Resolution != model.Resolutions[0] {
		return fmt.Errorf("请选择一条原视频")
	}
	seconds, tier, err := a.subtitleSource(ctx, user, in.Assets[0], model)
	if err != nil {
		return err
	}
	if tier != in.Duration || track.Start < 0 || track.Start >= seconds {
		return fmt.Errorf("请检查视频时长和声音起点")
	}
	if strings.TrimSpace(in.Prompt) == "" || utf8.RuneCountInString(in.Prompt) > core.MixScriptLimit || strings.ContainsRune(in.Prompt, 0) {
		return fmt.Errorf("请填写 1 至 %d 字的内容", core.MixScriptLimit)
	}
	if mix.AIMusic || mix.CutSounds || mix.MusicNote != "" || track.Full && mix.SoundModel == "" {
		return fmt.Errorf("请检查声音编辑设置")
	}
	in.Ratio, in.TemplateID, in.Quality, in.Mode, in.Voice = "", "", "", "", ""
	if err := a.checkSession(ctx, user, in); err != nil {
		return err
	}
	if mix.SoundModel != "" {
		return a.validateSoundEdit(ctx, in, seconds)
	}
	switch track.Action {
	case "redub", "cast", "translate":
		if mix.Music != "" || mix.KeepOriginalAudio || track.Stem != "" || track.Start != 0 {
			return fmt.Errorf("重新配音会替换原声，请检查设置")
		}
		if track.Action == "translate" && (!slices.Contains(soundLanguages, track.Language) || !a.rewriteReady(ctx)) {
			return fmt.Errorf("请检查翻译服务和目标语言")
		}
		available, ok := a.MixVoiceOptions(ctx, mix.TTSModel)
		if !ok || len(available) == 0 {
			return fmt.Errorf("请选择可用的配音模型")
		}
		lines := []string{in.Prompt}
		if track.Action == "cast" {
			lines = strings.Split(in.Prompt, "\n")
			if len(lines) < 2 || len(lines) > core.MaxDialogueLines {
				return fmt.Errorf("请填写 2 至 %d 句对白", core.MaxDialogueLines)
			}
		}
		if len(track.Voices) != len(lines) {
			return fmt.Errorf("请为每句台词选择音色")
		}
		m, err := a.model(ctx, mix.TTSModel)
		if err != nil {
			return fmt.Errorf("配音模型不可用")
		}
		for i, text := range lines {
			if strings.TrimSpace(text) == "" || utf8.RuneCountInString(text) > m.Settings.PromptLimit("audio") || !slices.Contains(available, track.Voices[i]) {
				return fmt.Errorf("请检查第 %d 句的台词长度和音色", i+1)
			}
		}
	case "effects", "music":
		if mix.TTSModel != "" || len(track.Voices) > 0 || track.Stem != "" || !strings.HasPrefix(mix.Music, "asset:") ||
			mix.MusicVolume <= 0 || mix.MusicVolume > 1 {
			return fmt.Errorf("请上传音频并设置音量")
		}
		return a.mixAsset(ctx, user, mix.MusicAsset(), "audio")
	case "separate":
		if !a.MixTools.CanSeparate || mix.TTSModel != "" || len(track.Voices) > 0 || mix.Music != "" || track.Start != 0 ||
			(track.Stem != "vocal" && track.Stem != "backing") {
			return fmt.Errorf("请选择要保留的人声或伴奏")
		}
	default:
		return fmt.Errorf("不支持的声音编辑方式")
	}
	return nil
}
