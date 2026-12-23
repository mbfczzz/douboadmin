package core

import (
	"fmt"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

func validSelection[T comparable](chosen, allowed []T) bool {
	for _, v := range chosen {
		if !slices.Contains(allowed, v) {
			return false
		}
	}
	return true
}
func validRate(n float64) bool { return !math.IsNaN(n) && !math.IsInf(n, 0) && n >= 0 && n <= 1e9 }

// MaxConfigVideoSeconds limits new choices. Saved models and historical
// jobs keep the previous runtime range up to MaxVideoSeconds.
const MaxConfigVideoSeconds = 60

func (s ModelSettings) Validate(m Model) error {
	if n := s.VideoTimeoutMinutes; n != nil && *n != 0 {
		if (m.Kind != "video" && m.Kind != "mix") || *n < 1 || *n > MaxVideoTimeoutMinutes {
			return fmt.Errorf("视频任务超时请填写 1–1440 分钟，0 恢复默认")
		}
		if m.Kind == "video" && (ArkDirect(m.Key) || IsArkVideoModelID(m.ID)) && *n < ArkTimeoutMinutes {
			return fmt.Errorf("方舟直连视频任务超时不能少于 60 分钟")
		}
	}
	if len([]rune(s.Description)) > 500 || s.EstSeconds < 0 || s.EstSeconds > 86400 || len(s.Badges) > 4 {
		return fmt.Errorf("描述、预计耗时或标签数量无效")
	}
	if len(s.Icon) > 2000 {
		return fmt.Errorf("图标地址过长")
	}
	if s.Icon != "" && !strings.HasPrefix(s.Icon, "/media/model-icons/") {
		u, e := url.Parse(s.Icon)
		if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
			if len([]rune(s.Icon)) > 8 || strings.ContainsAny(s.Icon, "<>:/\\") {
				return fmt.Errorf("图标请使用品牌图标、简短字符或 HTTPS 图片地址")
			}
		}
	}
	if strings.Contains(s.Icon, "..") {
		return fmt.Errorf("图标地址无效")
	}
	if s.CostUSD != "" {
		v, e := strconv.ParseFloat(s.CostUSD, 64)
		if e != nil || !validRate(v) {
			return fmt.Errorf("成本价无效")
		}
	}
	if len(s.SoundPrices) > 0 && (!m.Sounds() || !validSoundPrices(s.SoundPrices)) {
		return fmt.Errorf("声音单价应大于 0 且不超过 1000 积分/秒；不想开放的功能请在「生成能力」里关闭")
	}
	if !validRate(s.TokenInputPrice) || !validRate(s.TokenOutputPrice) || s.TokenInputPrice > 1000 || s.TokenOutputPrice > 1000 || s.MaxOutputTokens < 0 || s.MaxOutputTokens > 32768 {
		return fmt.Errorf("按量价格应为 0–1000 积分/千 token，最大回复长度为 0–32768 token")
	}
	if s.TokenCachedPrice != nil && (!validRate(*s.TokenCachedPrice) || *s.TokenCachedPrice > 1000) || !validRate(s.PeakPriceRate) || s.PeakPriceRate > 10 {
		return fmt.Errorf("缓存命中单价应为 0–1000 积分/千 token，高峰倍数为 0–10")
	}
	if s.TokenPriced() && m.Kind != "chat" {
		return fmt.Errorf("只有对话模型可以按 token 计费")
	}
	// Only directly called models report their usage; a relay chat model
	// priced per token would be charged its whole hold every time.
	if _, _, direct := DirectChat(m.Key); s.TokenPriced() && !direct {
		return fmt.Errorf("只有直连的 DeepSeek、豆包对话模型可以按 token 计费，中转站模型请按次计费")
	}
	for i, b := range s.Badges {
		if strings.TrimSpace(b.Text) == "" || len([]rune(b.Text)) > 16 {
			return fmt.Errorf("第 %d 个模型标签需填写 1–16 个字，或删除该标签", i+1)
		}
		if !slices.Contains([]string{"hot", "new", "info"}, b.Tone) {
			return fmt.Errorf("第 %d 个模型标签样式无效", i+1)
		}
	}
	if !validSelection(s.Modes, m.Modes) {
		return fmt.Errorf("生成方式不在上游支持范围内，请重新同步模型")
	}
	if !validModelParameterOptions(s, m.Kind) {
		return fmt.Errorf("请选择界面提供的参数选项，新增视频时长为 1–%d 秒，选项不能重复", MaxConfigVideoSeconds)
	}
	if m.Kind == "video" {
		current := parameterSelection(m.Durations, m.Settings.Durations)
		for _, n := range parameterSelection(m.Durations, s.Durations) {
			if n > MaxConfigVideoSeconds && !slices.Contains(current, n) {
				return fmt.Errorf("新增视频时长最长为 %d 秒", MaxConfigVideoSeconds)
			}
		}
	}
	if s.MaxRefImages < 0 || s.MaxRefImages > 20 || s.MaxRefImageSizeMB < 0 || s.MaxRefImageSizeMB > 50 || !validRate(s.MaxRefImageSizeMB) {
		return fmt.Errorf("参考图数量或大小限制无效")
	}
	for key, n := range s.RefLimits {
		allowed := false
		for _, mode := range []string{"i2v", "keyframe", "omniRef"} {
			for _, typ := range []string{"image", "video", "audio"} {
				if key == mode+"."+typ+"Count" || key == mode+"."+typ+"SizeMB" {
					allowed = true
				}
			}
		}
		if key == "omniRef.videoSeconds" || key == "omniRef.audioSeconds" { // 1–60 whole seconds
			if !validRate(n) || n > 60 || math.Trunc(n) != n {
				return fmt.Errorf("参考视频或音频时长限制无效")
			}
			continue
		}
		// Sizes up to the 500 MB video upload limit; at most 20 of a kind
		// (a job takes 20 materials).
		if !allowed || !validRate(n) || n > 500 || (strings.HasSuffix(key, "Count") && (n > 20 || math.Trunc(n) != n)) {
			return fmt.Errorf("素材限制字段无效")
		}
	}
	for typ, enabled := range s.OmniReferences {
		if !slices.Contains([]string{"image", "video", "audio"}, typ) || (enabled && !slices.Contains(m.ReferenceTypes, typ)) {
			return fmt.Errorf("上游不支持该参考素材类型")
		}
	}
	if s.MaxPromptChars < 0 || s.MaxPromptChars > MaxPromptChars(m.Kind) {
		return fmt.Errorf("提示词字数上限需为 0–%d 的整数，0 使用模型类型默认值", MaxPromptChars(m.Kind))
	}
	limit := s.PromptLimit(m.Kind)
	if len([]rune(s.DefaultPrompt)) > limit {
		return fmt.Errorf("默认提示词最多 %d 字", limit)
	}
	if len(s.Ideas) > 10 {
		return fmt.Errorf("最多设置 10 条灵感提示词")
	}
	for _, idea := range s.Ideas {
		if len([]rune(idea)) > limit {
			return fmt.Errorf("灵感提示词最多 %d 字", limit)
		}
	}
	if !slices.Contains([]string{"", "duration", "per_request"}, s.VideoBillingMode) {
		return fmt.Errorf("视频计费方式无效")
	}
	if len(s.PriceMatrix) > 600 || len(s.PricePerRequestByResolution) > 40 {
		return fmt.Errorf("积分配置过多")
	}
	for k, row := range s.PriceMatrix {
		if len(k) > 32 || len(row) > 40 {
			return fmt.Errorf("积分矩阵格式无效")
		}
		for col, n := range row {
			if len(col) > 32 || !validRate(n) {
				return fmt.Errorf("积分单价无效")
			}
		}
	}
	for col, n := range s.PricePerRequestByResolution {
		if len(col) > 32 || !validRate(n) {
			return fmt.Errorf("按次积分无效")
		}
	}
	if err := s.validateReferenceVideoBilling(m); err != nil {
		return err
	}
	if err := s.validateReferenceVideoTotal(m); err != nil {
		return err
	}
	if err := s.validateVideoTokenPrices(m); err != nil {
		return err
	}
	if err := s.validateArkImagePrices(m); err != nil {
		return err
	}
	if len(s.ErrorHints) > 20 {
		return fmt.Errorf("最多设置 20 条错误提示映射")
	}
	for _, h := range s.ErrorHints {
		if strings.TrimSpace(h.Contains) == "" || strings.TrimSpace(h.Message) == "" || len([]rune(h.Contains)) > 200 || len([]rune(h.Message)) > 300 {
			return fmt.Errorf("请填写完整的错误匹配片段和提示文案")
		}
	}
	if !slices.Contains([]string{"", "normal", "maintenance"}, s.AvailabilityStatus) {
		return fmt.Errorf("运行状态无效")
	}
	return nil
}

// validateArkImagePrices: 火山方舟 Seedream is priced per picture, above 0,
// for each resolution it offers (an empty cell would fall back to the base
// points, 0) plus each input picture (0 allowed); only it has a
// reference-picture price.
func (s ModelSettings) validateArkImagePrices(m Model) error {
	_, ark := ArkImage(m.Key)
	if s.RefImagePrice != nil && (!validRate(*s.RefImagePrice) || *s.RefImagePrice > 100000) {
		return fmt.Errorf("参考图单价应为 0–100000 积分")
	}
	if !ark {
		if s.RefImagePrice != nil {
			return fmt.Errorf("只有火山方舟直连的图片模型单独按参考图计费")
		}
		return nil
	}
	if s.HideResolution {
		return fmt.Errorf("火山方舟图片模型按清晰度计费，不能隐藏清晰度")
	}
	if s.RefImagePrice == nil {
		return fmt.Errorf("请填写每张参考图积分")
	}
	e := m
	e.Settings = s
	for _, res := range e.Effective().Resolutions {
		if p, ok := s.PriceMatrix["default"][res]; !ok || !(p > 0) {
			return fmt.Errorf("请填写 %s 的单张积分（大于 0）", strings.ToUpper(res))
		}
	}
	return nil
}
