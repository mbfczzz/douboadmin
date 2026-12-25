package api

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/relay"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// errNotReady: storage or the generation service is not configured. Users are
// not told which part (the admin console's 系统检查 says so).
var errNotReady = errors.New("服务暂未就绪，请稍后再试")

func (a *Server) validateJob(ctx context.Context, user string, in *core.JobInput) error {
	// Recipe prompts live on the server. Resolve them for both quote and submit.
	if err := a.bindTemplateRecipe(ctx, in); err != nil {
		return err
	}
	if in.Kind == "mix" { // AI混剪: its own materials and choices (mix.go)
		return a.validateMix(ctx, user, in)
	}
	if !core.IsGeneration(in.Kind) {
		return fmt.Errorf("该任务类型暂未开放")
	}
	if a.Config.Production && core.IsWork(in.Kind) && a.Objects == nil {
		return errNotReady
	}
	m, err := a.model(ctx, in.Model)
	if err != nil || !m.Usable() || m.Kind != in.Kind {
		return fmt.Errorf("请选择已上架的有效模型")
	}
	if m.Sounds() { // used only within AI混剪, which checks what it is given
		return fmt.Errorf("请在 AI混剪 或视频声音里使用此模型")
	}
	in.VideoTimeoutMinutes = 0
	if in.Kind == "video" && m.Settings.VideoTimeoutMinutes != nil {
		in.VideoTimeoutMinutes = *m.Settings.VideoTimeoutMinutes
	}
	// Direct providers are for Agent text only. Every media generation must use
	// the site's relay-backed creation catalog, even if a model row is mis-set.
	_, _, direct := core.DirectChat(m.Key)
	if direct && in.Kind != "chat" {
		return fmt.Errorf("请选择豆播创作中已上架的模型")
	}
	if core.ArkDirect(m.Key) { // Seedance / Seedream at 火山方舟, with its own key
		if !a.ArkVideo.Ready() {
			return errNotReady
		}
	} else if !direct && !a.Relay.Ready() {
		return errNotReady
	}
	if err = a.checkSession(ctx, user, in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Prompt) == "" {
		return fmt.Errorf("请输入创作描述")
	}
	if in.Kind == "video" && in.Duration == 0 && len(m.Durations) > 0 {
		// An older mini-program shows lengths up to 30 s only: a model offering
		// only longer ones gets no length from it.
		return fmt.Errorf("当前小程序版本不支持此模型的时长，请关闭小程序重新打开（更新到最新版）后再试")
	}
	if in.Kind == "video" && !slices.Contains(m.Durations, in.Duration) {
		return lengthError(m.Durations)
	}
	if !core.ParameterValuesAllowed(in.Kind, in.Resolution, in.Ratio, in.Quality, in.Duration) {
		return fmt.Errorf("请选择已开放的参数")
	}
	// Quote and submit must validate the same final text seen by both
	// video providers. Never truncate the description or its references.
	mode := core.NormalizeGenerationMode(in.Mode)
	edit := mode == core.VideoEdit
	if in.Feature == core.VideoEdit && !edit {
		return fmt.Errorf("编辑模式不能切换到参考生成")
	}
	if !edit && m.EditOnly() {
		return fmt.Errorf("该模型仅支持视频编辑，请切换至编辑模式")
	}
	if in.Kind == "video" && in.Feature == "remake" && !edit &&
		m.Settings.RemakeReference != nil && !*m.Settings.RemakeReference {
		return fmt.Errorf("该模型未开放参考复刻，请重新选择模型")
	}
	if edit && in.Kind == "video" {
		in.Prompt, err = core.RemakeEditReferences(in.Prompt, len(in.Assets)-1)
		if err != nil {
			return err
		}
	}
	original := in.Prompt
	core.PrepareVideoPrompt(in)
	if limit := m.Settings.PromptLimit(m.Kind); len([]rune(in.Prompt)) > limit {
		if in.Prompt != original && strings.HasPrefix(in.Prompt, "【画面文字限制】") {
			return fmt.Errorf("添加无字幕约束后超过此模型的 %d 字上限，请精简提示词", limit)
		}
		return fmt.Errorf("此模型的提示词最多 %d 字", limit)
	}
	if in.Kind != "chat" {
		if (len(m.Resolutions) > 0 && !slices.Contains(m.Resolutions, in.Resolution)) || (!edit && len(m.Ratios) > 0 && !slices.Contains(m.Ratios, in.Ratio)) {
			return fmt.Errorf("该模型不支持所选分辨率或画幅")
		}
		if len(m.Qualities) > 0 && !slices.Contains(m.Qualities, in.Quality) {
			return fmt.Errorf("请选择该模型支持的质量档位")
		}
	}
	if in.Kind == "audio" {
		var schema struct {
			Voice []string `json:"voice"`
		}
		_ = json.Unmarshal(m.ParamsSchema, &schema)
		if len(schema.Voice) > 0 && !slices.Contains(schema.Voice, in.Voice) {
			return fmt.Errorf("配音音色无效")
		}
	}
	if len(in.Assets) > 20 {
		return fmt.Errorf("最多上传 20 个素材")
	}
	if len(in.Assets) > 0 && a.Objects == nil {
		return errNotReady
	}
	counts := map[string]int{}
	sizes := map[string][]int64{}
	type loadedReference struct {
		row   core.Record
		asset media.Asset
		kind  string
	}
	references := []loadedReference{}
	var pictureKeys []string
	for _, id := range in.Assets {
		r, e := a.Store.Get(ctx, "assets", id)
		if e != nil || r.Owner != user {
			return fmt.Errorf("素材不存在或不属于当前用户")
		}
		var asset media.Asset
		_ = json.Unmarshal(r.Data, &asset)
		if asset.SecCheck == "risky" {
			return fmt.Errorf("有素材未通过内容安全检测，请更换后重试")
		}
		typ := strings.Split(asset.Type, "/")[0]
		if typ == "image" {
			if err := a.validateReferenceImage(ctx, r, &asset); err != nil {
				return err
			}
			pictureKeys = append(pictureKeys, asset.PictureKey(id))
		}
		references = append(references, loadedReference{r, asset, typ})
		counts[typ]++
		if typ != "video" {
			size, err := a.referenceAssetSize(ctx, r, &asset, typ)
			if err != nil {
				return err
			}
			if size > 0 {
				sizes[typ] = append(sizes[typ], size)
			}
		}
		// DeepSeek / 豆包 hear about videos from 视频理解 (provider/chat_video.go);
		// audio goes with an Agent project's chat by its name only (音频N),
		// never to the chat model.
		_, _, direct := core.DirectChat(m.Key)
		named := in.Kind == "chat" && typ == "audio" && in.SessionID != ""
		if watched := in.Kind == "chat" && typ == "video" && direct; !slices.Contains(m.ReferenceTypes, typ) && !watched && !named {
			return fmt.Errorf("此模型不支持该类型参考素材")
		}
	}
	if in.Kind == "video" {
		// Check the selected roles against the user's unabridged note, before
		// legacy wording is folded into the appearance instructions.
		if err := core.CheckReplacementPhotos(original, pictureKeys); err != nil {
			return err
		}
	}
	if edit {
		recast, err := a.validateRemakeEdit(ctx, user, m, *in, counts, sizes)
		if err != nil {
			return err
		}
		if in.RecastMode = recast; recast != "" { // it takes far longer than other videos (core/recast.go)
			in.VideoTimeoutMinutes = max(in.VideoTimeoutMinutes, core.RecastMinutes)
		}
		// Editing inherits all local restrictions on video and image references.
		mode = "omni_ref"
	} else {
		in.RecastMode = "" // only a checked edit has one
	}
	if mode == "" {
		mode = core.GenerationMode(in.Kind, m.Modes, counts, len(in.Assets))
	}
	// References on a video always go through 全能参考 when the model can take
	// them that way, even if an older client or a template asked for 图生视频
	// or 首尾帧.
	if in.Kind == "video" && (mode == "i2v" || mode == "keyframe") && len(in.Assets) > 0 &&
		(len(m.Modes) == 0 || slices.Contains(m.Modes, "omni_ref")) && validateModelReferences(m, "omni_ref", counts, nil) == nil {
		mode = "omni_ref"
	}
	if in.Kind != "chat" && len(m.Modes) > 0 && !slices.Contains(m.Modes, mode) && !(edit && slices.Contains(m.Modes, core.VideoEdit)) {
		return fmt.Errorf("此模型不支持当前参考素材的生成方式")
	}
	if (mode == "i2v" && (counts["image"] != 1 || len(in.Assets) != 1)) || (mode == "keyframe" && (counts["image"] != 2 || len(in.Assets) != 2)) || (slices.Contains([]string{"i2i", "omni_ref"}, mode) && len(in.Assets) == 0) {
		return fmt.Errorf("参考图片数量与生成方式不匹配")
	}
	if slices.Contains([]string{"t2i", "t2v"}, mode) && len(in.Assets) > 0 {
		return fmt.Errorf("纯文本生成不接受参考素材，请切换生成方式")
	}
	if in.Kind == "video" && mode == "omni_ref" && counts["audio"] > 0 {
		lengths := []float64{}
		for _, r := range references {
			if r.kind == "audio" {
				lengths = append(lengths, r.asset.Duration)
			}
		}
		if err := audioLengthsError(m, lengths); err != nil {
			return err
		}
	}
	if in.Kind == "video" && counts["video"] > 0 {
		if err := a.checkReferenceLengths(ctx, m, *in); err != nil {
			return err
		}
		position := 0
		for i := range references {
			if references[i].kind != "video" {
				continue
			}
			position++
			if err := a.validateReferenceVideoAspect(ctx, references[i].row, &references[i].asset, position); err != nil {
				return err
			}
		}
	}
	// Video total duration is known before per-file byte limits are checked.
	for i := range references {
		if references[i].kind != "video" {
			continue
		}
		size, err := a.referenceAssetSize(ctx, references[i].row, &references[i].asset, "video")
		if err != nil {
			return err
		}
		if size > 0 {
			sizes["video"] = append(sizes["video"], size)
		}
	}
	var schema relay.Schema
	if err := validateModelReferences(m, mode, counts, sizes); err != nil {
		return err
	}
	_ = json.Unmarshal(m.ParamsSchema, &schema)
	if mode == "i2i" && counts["image"] < schema.EditImages.Min {
		return fmt.Errorf("参考图片少于模型要求的最小数量")
	}
	// The relay's declared counts apply only where 模型管理 sets none: a
	// count set there is the limit (validateModelReferences, as the
	// mini-program is told by publicReferenceRules). 方舟's own limit for a
	// direct model always applies.
	if in.Kind == "image" && (m.Settings.MaxRefImages == 0 || core.ArkDirect(m.Key)) && schema.EditImages.Max > 0 && len(in.Assets) > schema.EditImages.Max {
		return fmt.Errorf("参考图片超过模型数量限制")
	}
	if supported := schema.ResolutionByMode[mode]; m.Kind != "image" && m.Kind != "video" && len(m.Settings.Resolutions) == 0 && len(supported) > 0 && !slices.Contains(supported, in.Resolution) {
		return fmt.Errorf("此生成方式不支持所选分辨率")
	}
	for typ, count := range counts {
		if limit, ok := schema.RefLimit(typ); mode == "omni_ref" && ok && count > limit && m.Settings.RefLimits["omniRef."+typ+"Count"] == 0 {
			return fmt.Errorf("参考素材超过模型数量限制")
		}
	}
	if in.TemplateID != "" {
		r, e := a.Store.Get(ctx, "templates", in.TemplateID)
		if e != nil {
			return fmt.Errorf("模板不存在")
		}
		var t core.Template
		_ = json.Unmarshal(r.Data, &t)
		if t.Kind != "video" || !t.Published || t.Deleted || t.Kind != in.Kind || !t.AcceptsModel(m) {
			return fmt.Errorf("模板或关联模型已变化，请重新打开模板")
		}
		if counts["image"] < t.RequiredImages {
			return fmt.Errorf("请上传模板要求的图片")
		}
	}
	in.Mode = mode
	if edit {
		in.Mode = core.VideoEdit
	}
	return core.AlignAgentKeyframes(in)
}

// lengthError says the lengths the model is configured with (模型管理), not
// the most 豆播 allows.
func lengthError(lengths []int) error {
	if len(lengths) == 0 {
		return fmt.Errorf("该模型暂未开放可选的视频时长，请换一个模型")
	}
	return fmt.Errorf("该模型支持的视频时长为 %s 秒，请重新选择", core.LengthRuns(lengths))
}
