package api

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/mixplan"
	"doubo/server/internal/store"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"
)

// mixReady: AI混剪 can be submitted (this server renders, its row is on
// sale, and results can be kept: OSS in production).
func (a *Server) mixReady(ctx context.Context) (core.Model, bool) {
	m, err := a.model(ctx, core.MixModelID)
	return m, err == nil && core.MixModel(m.Key) && m.Usable() && a.MixTools.Ready() && (a.Objects != nil || !a.Config.Production)
}

// validateMix checks an AI混剪 job (kind "mix") in full: the fixed row, 1–10
// of the user's own pictures and videos, a listed length and frame, the
// style, the user's own music and, with 配音, a relay tts model and voice.
func (a *Server) validateMix(ctx context.Context, user string, in *core.JobInput) error {
	m, ready := a.mixReady(ctx)
	if !ready || in.Model != m.ID {
		return fmt.Errorf("AI混剪暂未开放")
	}
	in.VideoTimeoutMinutes = 0
	if m.Settings.VideoTimeoutMinutes != nil {
		in.VideoTimeoutMinutes = *m.Settings.VideoTimeoutMinutes
	}
	mix := in.Mix
	if mix.Later() {
		in.VideoTimeoutMinutes = core.LaterMinutes(in.VideoTimeoutMinutes)
	}
	if mix != nil && (mix.Post != nil || mix.Style == core.PostStyle) {
		return a.validatePost(ctx, user, in)
	}
	auto, most := mix != nil && mix.Style == core.AutoFilm, core.MixMaxMaterials
	if mix != nil && mix.Pool != nil {
		if err := validPool(in); err != nil {
			return err
		}
		most = core.MaxLibraryFiles
	}
	if mix != nil && mix.Vary != nil {
		if auto || mix.Subtitles != nil || mix.RemoveSubtitles != nil || mix.Sound != nil {
			return fmt.Errorf("画面变化仅适用于手动混剪")
		}
		if mix.Vary.Piece != 0 && !slices.Contains(mixplan.Pieces, mix.Vary.Piece) {
			return fmt.Errorf("请重新选择单段时长")
		}
		if mix.Vary.Order && (mix.Transcribe || mix.Arrange) {
			return fmt.Errorf("随机顺序不能与语音转文字、按文案配画面同时使用")
		}
	}
	if mix != nil && mix.CaptionPlace != "" && !slices.Contains(core.MixCaptionPlaces, mix.CaptionPlace) {
		return fmt.Errorf("请重新选择字幕位置")
	}
	if mix != nil && mix.Plans != nil {
		return fmt.Errorf("请从 AI混剪 重新看方案")
	}
	if mix != nil && mix.Board != nil && !auto {
		return fmt.Errorf("混剪方案仅适用于 AI 自动混剪")
	}
	if mix != nil && mix.Look != "" && (!auto || mixplan.Looks[mix.Look].Name == "") {
		return fmt.Errorf("请重新选择混剪风格")
	}
	if mix != nil && mix.Unique && (mix.Batch == "" || mix.Subtitles != nil || mix.RemoveSubtitles != nil || mix.Sound != nil) {
		return fmt.Errorf("请重新确认混剪批次")
	}
	if mix != nil && mix.Unique && !a.mixBatchReady(ctx) {
		return fmt.Errorf("混剪批次暂不可用，请稍后重试")
	}
	if auto {
		if !a.autoFilmReady() {
			return fmt.Errorf("AI 自动混剪暂不可用，请改用手动混剪")
		}
		if mix.Sound != nil || mix.Subtitles != nil || mix.RemoveSubtitles != nil ||
			mix.Transcribe || mix.Trim || mix.Arrange || (mix.Batch != "" || mix.Variant != 0) && (mix.Board == nil || !mix.Unique) {
			return fmt.Errorf("AI 自动混剪请单独提交")
		}
	}
	if mix != nil && (mix.RemoveSubtitles != nil || mix.Style == "remove-subtitles") {
		return a.validateSubtitleRemoval(ctx, user, m, in)
	}
	if mix != nil && (mix.Sound != nil || mix.Style == "sound") {
		return a.validateSound(ctx, user, m, in)
	}
	if mix != nil && (mix.Subtitles != nil || mix.Style == "subtitles") {
		return a.validateSubtitles(ctx, user, m, in)
	}
	switch {
	case mix == nil:
		return fmt.Errorf("混剪参数缺失，请重新打开 AI混剪")
	case !auto && !slices.Contains(core.MixStyles, mix.Style):
		return fmt.Errorf("请选择剪辑风格")
	case !slices.Contains(m.Durations, in.Duration):
		return fmt.Errorf("请选择可用的目标时长")
	case !slices.Contains(m.Resolutions, in.Resolution) || !slices.Contains(m.Ratios, in.Ratio):
		return fmt.Errorf("请选择可用的分辨率和画面比例")
	case len(in.Assets) == 0:
		return fmt.Errorf("先添加图片或视频素材")
	case len(in.Assets) > most:
		return fmt.Errorf("最多添加 %d 个素材", most)
	case utf8.RuneCountInString(in.Prompt) > core.MixScriptLimit:
		return fmt.Errorf("文案最多 %d 字", core.MixScriptLimit)
	case mix.Transcribe && (!a.Speech.Ready() || a.Objects == nil):
		return fmt.Errorf("语音转文字暂不可用，请关闭后再试")
	case mix.Transcribe && (!mix.KeepOriginalAudio || mix.Narration):
		return fmt.Errorf("语音转文字需要保留素材原声，且不能同时使用 AI 配音")
	case mix.CaptionStyle != "" && !slices.Contains(core.MixCaptionStyles, mix.CaptionStyle):
		return fmt.Errorf("请选择字幕样式")
	case mix.Trim && !mix.Transcribe:
		return fmt.Errorf("去掉停顿和口癖需要开启语音转文字")
	case mix.Arrange && !a.arrangeReady():
		return fmt.Errorf("按文案配画面暂不可用，请关闭后再试")
	case mix.Arrange && mix.Transcribe:
		return fmt.Errorf("按文案配画面不能与语音转文字同时使用")
	case mix.Arrange && strings.TrimSpace(in.Prompt) == "":
		return fmt.Errorf("按文案配画面需要填写文案")
	case mix.Variant < 0 || mix.Variant >= core.MixMaxVariants || !batchID(mix.Batch):
		return fmt.Errorf("批量生成参数无效，请重新提交")
	case !auto && (mix.Narration || mix.Captions && !mix.Transcribe) && strings.TrimSpace(in.Prompt) == "":
		return fmt.Errorf("开启配音或字幕时请填写文案")
	}
	for _, id := range in.Assets {
		if err := a.mixAsset(ctx, user, id, "image", "video"); err != nil {
			return err
		}
	}
	if mix.Music != "" {
		if !strings.HasPrefix(mix.Music, "asset:") {
			return fmt.Errorf("请重新上传背景音乐")
		}
		if err := a.mixAsset(ctx, user, mix.MusicAsset(), "audio"); err != nil {
			return err
		}
	}
	if mix.Music == "" && !mix.AIMusic && !auto {
		mix.MusicVolume = 0
	} else {
		mix.MusicVolume = math.Max(0, math.Min(1, mix.MusicVolume))
	}
	if err := a.validateMadeSound(ctx, mix); err != nil {
		return err
	}
	if mix.Narration {
		voices, ok := a.MixVoiceOptions(ctx, mix.TTSModel)
		if !ok {
			return fmt.Errorf("请选择可用的配音模型")
		}
		if (auto || len(voices) > 0) && !slices.Contains(voices, in.Voice) {
			return fmt.Errorf("请选择配音音色")
		}
	} else {
		mix.TTSModel, in.Voice = "", ""
	}
	in.Mode, in.Quality, in.TemplateID, in.SessionID = "", "", "", ""
	if mix.Board != nil {
		return a.validateBoard(ctx, user, *in)
	}
	if mix.Pool != nil {
		return a.poolHolds(ctx, user, *in)
	}
	return nil
}

// arrangeReady: 按文案配画面 is offered (videos watched by 视频理解, shots
// picked by a chat model).
func (a *Server) arrangeReady() bool { return a.Vision.Ready() && a.ChatReady }

func (a *Server) autoFilmReady() bool {
	return a.Objects != nil && a.arrangeReady() && a.Ask != nil
}

// batchID: none, or a short id of letters, digits and dashes.
func batchID(s string) bool {
	return len(s) <= 40 && strings.Trim(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_") == ""
}

// mixAsset: one of the user's own files of a kind, not refused by 内容安全.
func (a *Server) mixAsset(ctx context.Context, user, id string, kinds ...string) error {
	r, err := a.Store.Get(ctx, "assets", id)
	if err != nil || r.Owner != user {
		return fmt.Errorf("素材不存在或不属于当前用户")
	}
	var asset media.Asset
	_ = json.Unmarshal(r.Data, &asset)
	if asset.SecCheck == "risky" {
		return fmt.Errorf("有素材未通过内容安全检测，请更换后重试")
	}
	for _, k := range kinds {
		if strings.HasPrefix(asset.Type, k+"/") {
			return nil
		}
	}
	switch {
	case slices.Contains(kinds, "audio"):
		return fmt.Errorf("背景音乐需要上传音频文件")
	case !slices.Contains(kinds, "image"):
		return fmt.Errorf("这里只能处理视频，请重新选择")
	}
	return fmt.Errorf("AI混剪只能使用图片和视频素材")
}

// MixVoiceOptions: a usable relay 配音 model and its voices.
func (a *Server) MixVoiceOptions(ctx context.Context, id string) ([]string, bool) {
	m, err := a.model(ctx, id)
	if err != nil || m.Kind != "audio" || !m.Usable() || !a.Relay.Ready() || core.ArkDirect(m.Key) || m.Sounds() {
		return nil, false
	}
	var schema struct {
		Voice []string `json:"voice"`
	}
	_ = json.Unmarshal(m.ParamsSchema, &schema)
	return schema.Voice, true
}

// GET /api/mix/config: what the AI混剪 page offers. Older mini-programs read
// /api/config's mixAvailable, which stays false: they cannot submit a mix.
func (a *Server) mixConfig(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	m, ready := a.mixReady(ctx)
	out := map[string]any{"enabled": ready, "message": "", "styles": core.MixStyles, "maxMaterials": core.MixMaxMaterials, "scriptLimit": core.MixScriptLimit, "voiceModels": []any{},
		"transcribe":      a.Speech.Ready() && a.Objects != nil, // 语音转文字 offered
		"rewrite":         a.rewriteReady(ctx),                  // AI 改写文案 offered (with AI混剪 open)
		"postCopy":        a.rewriteReady(ctx),                  // 标题、话题和团购文案 (mix_copy.go)
		"maxVariants":     core.MixMaxVariants,                  // 批量多版本: versions per submission
		"arrange":         a.arrangeReady(),                     // 按文案配画面 offered
		"captionStyles":   core.MixCaptionStyles,
		"captionPlaces":   core.MixCaptionPlaces,
		"pieces":          mixplan.Pieces, // 单段时长 and 画面变化 of 手动混剪 offered
		"maxPlans":        core.MixMaxPlans,
		"libraries":       a.libraryConfig(ctx),
		"subtitles":       ready,
		"removeSubtitles": ready && a.MixTools.CanErase,
		"stills":          a.stillsReady(), // a picture out of any of the user's videos (video_frame.go)
	}
	if !ready {
		out["message"] = "AI混剪暂未开放"
		reply(w, 200, out)
		return
	}
	out["model"] = map[string]any{"id": m.ID, "name": m.Name, "durations": m.Durations, "resolutions": m.Resolutions, "ratios": m.Ratios}
	voices, err := a.mixVoices(ctx)
	if err != nil {
		dbError(w, err)
		return
	}
	out["voiceModels"] = voices
	out["autoFilm"] = a.autoFilmReady()
	out["looks"] = mixplan.LookNames
	out["storyboard"] = a.Media != nil && a.autoFilmReady()
	out["planQueue"] = out["storyboard"] // 看方案 as a task (mix_plans.go)
	out["distinctBatch"] = a.mixBatchReady(ctx)
	out["autoMusic"] = a.MixMusic
	a.offerSounds(ctx, out)
	out["post"] = a.postTools(ctx) // 后期 in one job (mix_post.go)
	out["soundSkills"] = a.soundSkills(ctx, len(voices) > 0)
	out["soundLanguages"] = soundLanguages
	out["maxDialogueLines"] = core.MaxDialogueLines
	out["toolSeconds"] = core.MaxPostSeconds // the longest video 声音, 配字幕 and 去字幕 take
	reply(w, 200, out)
}

func (a *Server) mixVoices(ctx context.Context) ([]map[string]any, error) {
	rows, err := store.AllRecords(ctx, a.Store, "models", "")
	if err != nil {
		return nil, err
	}
	voices := []map[string]any{}
	for _, row := range rows {
		var vm core.Model
		if json.Unmarshal(row.Data, &vm) != nil || vm.Kind != "audio" {
			continue
		}
		if list, ok := a.MixVoiceOptions(ctx, row.ID); ok && len(list) > 0 {
			voices = append(voices, map[string]any{"id": row.ID, "name": vm.Name, "voices": list, "sort": vm.Sort})
		}
	}
	slices.SortStableFunc(voices, func(x, y map[string]any) int { return x["sort"].(int) - y["sort"].(int) })
	return voices, nil
}
