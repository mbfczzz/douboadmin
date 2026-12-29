package core

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// 原片复刻 (复刻模式) is how the relay's video-recast cards edit a video: one
// source video and at least one reference picture go in, and what comes out
// has the source's length and frame with its subject replaced
// (object_swap), the picture's character doing what the source shows
// (motion_transfer), or the whole remade after it (creative_recast, a card of
// its own). To 豆播 it is 编辑模式 with one more word in the request: such a
// model is offered wherever a video is edited, and the word is chosen here.
const (
	RecastSwap     = "object_swap"
	RecastMotion   = "motion_transfer"
	RecastCreative = "creative_recast"
	// A source of five seconds takes half an hour, a longer one more; the
	// relay itself waits three hours before it gives one up.
	RecastMinutes     = 180
	RecastPromptChars = 2000
)

var (
	// Said outright, or the picture's own character is to do what the source shows (让@图片1里的角色照着原片跳).
	// 替换后的人物接替原角色的动作 is a subject replaced.
	recastMoves = regexp.MustCompile(`动作迁移|迁移动作|让[^，,。；！？\n]{0,6}图片?\s*[0-9０-９]+[^，,。；！？\n]{0,14}(?:照着|跟着|模仿|学着?|跳|做[^，,。；！？\n]{0,12}(?:动作|舞|姿势))`)
	// The same said without 让, by one who names 复刻模式: 用图片1的人物做视频里的动作.
	recastActs = regexp.MustCompile(`图片?\s*[0-9０-９]+[^，,。；！？\n换替]{0,14}(?:照着|跟着|模仿|学|跳|做)[^，,。；！？\n换替]{0,12}(?:动作|舞|姿势)`)
	// Named as a way of making: 物体替换成@图片2 is only what to do, 创意改写这段文案 is of words.
	recastNamed = regexp.MustCompile(`复刻模式|原片复刻|动作迁移|迁移动作|物体替换(?:模式|[^成为到掉]|$)|(?i:recast)`)
	recastVideo = regexp.MustCompile(`[@＠]\s*视频\s*[0-9０-９]*|(?i:@video_file_[0-9]+|\{\{\s*video\s*[0-9]+\s*\}\})`)
	// @Video1 as a pasted prompt may write it; an address (a@video1.com) is left.
	recastVideoWord = regexp.MustCompile(`(^|[^A-Za-z0-9._%+-])@(?i:video)[0-9]+($|[^A-Za-z0-9_])`)
)

// RecastModes are the recast_mode values a model takes, none for any model
// but those cards (the relay's params_schema.recast_modes).
func (m Model) RecastModes() []string {
	var schema struct {
		Modes []string `json:"recast_modes"`
	}
	if m.Kind != "video" || json.Unmarshal(m.ParamsSchema, &schema) != nil {
		return nil
	}
	return schema.Modes
}

// RecastModeFor is the recast_mode a job is sent with on a card that takes
// these: the one asked for, else what its words ask for (动作迁移), else the
// card's first, which replaces the subject. False: the card has not the one
// asked for.
func RecastModeFor(asked, prompt string, modes []string) (string, bool) {
	switch {
	case len(modes) == 0:
		return "", asked == ""
	case asked != "":
		return asked, slices.Contains(modes, asked)
	case slices.Contains(modes, RecastMotion) && recastMoves.MatchString(prompt):
		return RecastMotion, true
	case slices.Contains(modes, RecastSwap):
		return RecastSwap, true
	}
	return modes[0], true
}

// AsksRecast: 复刻模式 or one of its ways is named.
func AsksRecast(q string) bool { return recastWay(q) != "" }

// recastWay is the way named: 动作迁移 (or the picture's character doing
// what the source shows), 创意改写 (said of a video, not of its words), else the one that replaces a subject. "" when none is.
func recastWay(q string) string {
	named := recastNamed.MatchString(q)
	creative := strings.Contains(q, "创意改写") && (named || strings.Contains(q, "创意改写模式") ||
		containsAny(q, "视频", "原片", "用创意改写") && !containsAny(q, "文案", "台词", "脚本", "标题", "提示词", "字幕", "旁白", "口播"))
	switch {
	case containsAny(q, "动作迁移", "迁移动作"):
		return RecastMotion
	case creative:
		return RecastCreative
	case named && (recastMoves.MatchString(q) || recastActs.MatchString(q)):
		return RecastMotion
	case named:
		return RecastSwap
	}
	return ""
}

// RecastModel is a 原片复刻 model of 编辑模式, as an Agent turn knows it: the
// ways (recast_mode) it takes, how long an original it takes (seconds),
// whether a video of the project is one it can edit, and which are (视频N).
type RecastModel struct {
	Name   string   `json:"name"`
	Ways   []string `json:"ways"`
	From   int      `json:"from,omitempty"`
	To     int      `json:"to,omitempty"`
	Fits   bool     `json:"fits,omitempty"`
	Videos []string `json:"videos,omitempty"`
}

// takes: it can edit this video of the project. A turn from before Videos tells
// only whether there is one that it can.
func (m RecastModel) takes(video string) bool {
	if len(m.Videos) == 0 {
		return m.Fits
	}
	return slices.Contains(m.Videos, strings.TrimPrefix(video, "@"))
}

// RecastModelOf is the model as such a one; false for any other model.
func RecastModelOf(m Model) (RecastModel, bool) {
	ways := m.RecastModes()
	if len(ways) == 0 {
		return RecastModel{}, false
	}
	r := RecastModel{Name: m.Name, Ways: ways}
	if len(m.Durations) > 0 {
		r.From, r.To = slices.Min(m.Durations), min(slices.Max(m.Durations), RefVideoSeconds(m))
	}
	return r, true
}

var recastWords = map[string]string{RecastSwap: "物体替换", RecastMotion: "动作迁移", RecastCreative: "创意改写"}

// recastWith names the models that take a way; fits: only those a video of
// the project can go to.
func recastWith(models []RecastModel, way string, fits bool) (names []string) {
	for _, m := range models {
		if slices.Contains(m.Ways, way) && (m.Fits || !fits) {
			names = append(names, m.Name)
		}
	}
	return names
}

// RecastNote tells the Agent of the 原片复刻 models there are, on a turn that
// names 复刻模式. own: the plan's card has 复刻模式 as a way of its own (and
// opens on it); else such a model is picked under 编辑模式.
func RecastNote(models []RecastModel, own bool) string {
	if len(models) == 0 {
		return ""
	}
	confirm := "并提醒他在方案卡的「编辑模式」里确认模型是它再生成"
	if own {
		confirm = "方案卡会自动选好「复刻模式」，提醒他核对后确认生成（想自己做的，在「创作」页顶部的「复刻模式」，或一键复刻的「原片复刻」）"
	}
	var list []string
	for _, m := range models {
		var facts []string
		for _, way := range m.Ways {
			if word := recastWords[way]; word != "" {
				facts = append(facts, word)
			}
		}
		if m.To > 0 {
			facts = append(facts, fmt.Sprintf("原片 %d–%d 秒", m.From, m.To))
		}
		list = append(list, m.Name+"（"+strings.Join(facts, "、")+"）")
	}
	return "\n【复刻模式】可用的编辑模型里有原片复刻：" + strings.Join(list, "；") + "。传原片和参考图，成片保持原片的时长、画幅和动作；" +
		"物体替换只换人物、商品或道具，动作迁移让图片里的角色做原片的动作，创意改写以原片为蓝本重新创作。" +
		"用户只是问它是什么、怎么用时用这些话回答，不出方案。用户要用时按编辑模式的写法出方案，" + confirm + "；" +
		"要动作迁移时在 prompt 里写明「动作迁移」。必须带参考图，没有先请用户发图；生成慢，要等十几到四十分钟。"
}

// RecastPrompt is a prompt as those cards take it: its pictures by their
// numbers, the source video by no number (the relay refuses @视频1 there,
// however it is written).
func RecastPrompt(prompt string) string {
	prompt = recastVideoWord.ReplaceAllString(prompt, "${1}原片${2}")
	return strings.TrimSpace(recastVideo.ReplaceAllString(prompt, "原片"))
}
