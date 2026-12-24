package api

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/provider"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// An action in the skill menu, not a chat instruction. Old clients cannot
// open the subtitle editor and must not try to pin this as a prompt.
func (a *Server) withSubtitleSkill(r *http.Request, all []core.AgentSkill) []core.AgentSkill {
	if !clientCapability(r, capabilitySubtitles) {
		return all
	}
	if _, ready := a.mixReady(r.Context()); !ready {
		return all
	}
	all = append(all, core.AgentSkill{
		ID: "subtitles", Name: "一键配字幕", Icon: "subtitle", Category: "视频后期", Output: "视频",
		Hint: "给已有视频加字幕，保留原声", Usage: "选择视频，校对字幕后另存为新作品",
	})
	if a.MixTools.CanErase && clientCapability(r, capabilityRemoveSubtitles) {
		all = append(all, core.AgentSkill{
			ID: "remove-subtitles", Name: "视频去字幕", Icon: "brush", Category: "视频后期", Output: "视频",
			Hint: "框选字幕区域，预览修补效果", Usage: "移除字幕轨或框选画面中的字幕，保留原声",
		})
	}
	return all
}

func (a *Server) subtitleSource(ctx context.Context, user, id string, model core.Model) (float64, int, error) {
	if err := a.mixAsset(ctx, user, id, "video"); err != nil {
		return 0, 0, err
	}
	row, err := a.Store.Get(ctx, "assets", id)
	var asset media.Asset
	if err != nil || row.Owner != user || json.Unmarshal(row.Data, &asset) != nil || asset.Key == "" || asset.Duration <= 0 {
		return 0, 0, fmt.Errorf("无法读取原视频时长，请重新上传")
	}
	// Use the first configured tier that covers the full source. The worker
	// settles on the rendered duration, as for every other mix.
	tier := 0
	for _, seconds := range model.Durations {
		if float64(seconds) >= asset.Duration && (tier == 0 || seconds < tier) {
			tier = seconds
		}
	}
	if tier == 0 { // longer than a mix gets: a joined drama
		tier = int(math.Ceil(asset.Duration - 0.01))
	}
	if tier > core.MaxPostSeconds {
		return 0, 0, fmt.Errorf("视频超过 %d 分钟，请先剪短", core.MaxPostSeconds/60)
	}
	return asset.Duration, tier, nil
}

func (a *Server) validateSubtitles(ctx context.Context, user string, m core.Model, in *core.JobInput) error {
	mix := in.Mix
	track := mix.Subtitles
	if track == nil || mix.Style != "subtitles" || !mix.Captions || !mix.KeepOriginalAudio ||
		mix.Narration || mix.Music != "" || mix.Transcribe || mix.Arrange || mix.Trim || mix.Batch != "" || mix.Variant != 0 {
		return fmt.Errorf("配字幕仅保留原视频和原声，请重新选择")
	}
	if len(in.Assets) != 1 || !slices.Contains(m.Resolutions, in.Resolution) {
		return fmt.Errorf("请选择一个视频和可用的清晰度")
	}
	if !slices.Contains(core.MixCaptionStyles, mix.CaptionStyle) ||
		!slices.Contains([]string{"top", "middle", "bottom"}, track.Position) ||
		!slices.Contains([]string{"small", "normal", "large"}, track.Size) {
		return fmt.Errorf("字幕样式、位置或字号无效")
	}
	seconds, tier, err := a.subtitleSource(ctx, user, in.Assets[0], m)
	if err != nil {
		return err
	}
	if in.Duration != tier {
		return fmt.Errorf("视频时长与计费档位不一致，请重新选择视频")
	}
	longPicture(seconds, m, in)
	if strings.TrimSpace(in.Prompt) == "" || utf8.RuneCountInString(in.Prompt) > core.MixScriptLimit || strings.ContainsRune(in.Prompt, 0) {
		return fmt.Errorf("请填写 1 至 %d 字字幕", core.MixScriptLimit)
	}
	if len(track.Times) > 0 {
		lines := strings.Split(in.Prompt, "\n")
		if len(lines) != len(track.Times) {
			return fmt.Errorf("字幕行与时间段不匹配")
		}
		last := 0.0
		for i, pair := range track.Times {
			if strings.TrimSpace(lines[i]) == "" || pair[0] < last || pair[1] > seconds ||
				math.Round(pair[1]*100) <= math.Round(pair[0]*100) {
				return fmt.Errorf("第 %d 行字幕或时间段无效", i+1)
			}
			last = pair[1]
		}
	}
	in.Ratio, in.TemplateID, in.Quality, in.Mode, in.Voice = "", "", "", "", ""
	mix.TTSModel, mix.MusicVolume = "", 0
	noMadeSound(mix)
	return a.checkSession(ctx, user, in)
}

// longPicture: a video over two minutes whose picture is encoded anew comes
// out at the model's lowest clarity (720p), as a long 后期 does (mixrender
// longPost): at 1080p the encode would outlast the worker's round.
func longPicture(seconds float64, m core.Model, in *core.JobInput) {
	if seconds > 120 && len(m.Resolutions) > 0 {
		in.Resolution = m.Resolutions[0]
	}
}

// Speech recognition only. The user checks the words before the usual
// quote and submission; this route cannot render or save a video.
func (a *Server) mixTranscript(w http.ResponseWriter, r *http.Request) {
	var input struct {
		AssetID string `json:"assetId"`
	}
	if !decode(w, r, &input) {
		return
	}
	user := identity(r).ID
	m, ready := a.mixReady(r.Context())
	if !ready || !a.Speech.Ready() || a.Objects == nil || a.Media == nil {
		fail(w, 503, "语音识别暂不可用，可以手动填写字幕")
		return
	}
	if !a.transcriptLimit.allow(user, time.Now()) {
		fail(w, 429, "识别请求太频繁，请稍后再试")
		return
	}
	if _, _, err := a.subtitleSource(r.Context(), user, input.AssetID, m); err != nil {
		fail(w, 400, err.Error())
		return
	}
	select {
	case a.transcriptSlots <- struct{}{}:
		defer func() { <-a.transcriptSlots }()
	default:
		reply(w, 202, map[string]string{"status": "running"})
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 55*time.Second) // finishes sending even if the phone stops waiting
	defer cancel()
	mixer := provider.Mix{Store: a.Store, Media: a.Media, Renderer: a.MixTools, Speech: a.Speech}
	lines, done, err := mixer.Transcript(ctx, user, input.AssetID)
	if err != nil {
		fail(w, 502, "原声识别失败，请稍后重试或手动填写")
	} else if !done {
		reply(w, 202, map[string]string{"status": "running"})
	} else {
		reply(w, 200, map[string]any{"status": "done", "lines": lines})
	}
}
