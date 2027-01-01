package core

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
)

// Short corrections often omit “做” or refer to an image as “一张图”.
// Match the requested deliverable, not the subject to replace in a scene.
var (
	deliveryChoice   = regexp.MustCompile(`(?:^|[，,。；;！!?？\n])\s*(?:请|我|你|帮我|给我|这次|现在|还是|直接|重新|只|仅|再|最后|就|想)*(?:要的是|想要|要|做成|改成|改为|改做|做|拍|生成|出|设计|制作|输出)(?:一?[张条幅个段组套版])?(?:竖屏|横屏|竖版|横版|静态|单张|高清|纯|一张|人物|商品|个人|微信|的|\s)*(视频的?封面|照片|图片|图|头像|封面|海报|写真|短视频|视频|短片|动画)(?:吧|就好|即可|就行|好了|提示词)?(?:$|[，,。；;！!?？\n\s])`)
	movesInPhoto     = regexp.MustCompile(`(?:让|把|使)(?:这张|那张|第[0-9一二三四五六七八九十]张)?(?:图片?|照片)[0-9一二三四五六七八九十]*(?:里|上|中|的|面)*(?:人|人物|他|她|小猫|男生|女生|女孩|男孩|女主|男主|主角)(?:直接|开始|能|来|自己)*(?:开口|走过来|说话|说几句|动起来|唱歌|跳舞)`)
	noMotionDelivery = regexp.MustCompile(`(?:不要|不用|别|不需要|不想|不许|不做|取消)(?:让|再|画面|照片|图片|它|人物|视频|人|有|做|使用)*(?:动起来|一镜到底|对口型|原声配音|音画同步|图生视频|口播视频)`)
	fromVideoCover   = regexp.MustCompile(`^(?:请|帮我|给我)?(?:用|把|拿|根据|基于|参考|从)(?:这条|这段|原)?[@＠]?视频[^，。！？；\n]{0,16}(?:做|制作|设计|生成|出)一?张?(?:视频)?封面$`)
	requiresFilm     = regexp.MustCompile(`镜头|分镜|视频|音频|时长|[0-9一二三四五六七八九十]秒|片头|片尾|转场|切到|切至|落幅|起幅|运镜|对白|旁白|对话|台词|语音|音效|配乐|口播|开口|说话|声画|首帧|尾帧|接着|然后|随后|慢慢|逐渐|渐变为|先.{1,20}再`)
)

func chosenDelivery(text string) string {
	choice := ""
	// A second deliverable ("再给我一张图") is not a correction.
	for _, part := range memoryClause.Split(text, -1) {
		part = strings.TrimSpace(part)
		var medium string
		if g := deliveryChoice.FindStringSubmatch(part); g != nil {
			medium = "image"
			if !strings.Contains(g[1], "封面") && containsAny(g[1], "视频", "动画", "短片") {
				medium = "video"
			}
		} else if fromVideoCover.MatchString(part) {
			medium = "image"
		} else if movesInPhoto.MatchString(part) && !containsAny(part, "不要", "不用", "不让", "不能", "别让", "不想", "海报", "照片里的人物造型") {
			medium = "video"
		}
		if medium != "" {
			if choice != "" && choice != medium && !containsAny(part, "改成", "改做", "改为", "只要", "要的是", "只做") {
				return ""
			}
			choice = medium
		}
	}
	return choice
}

// MatchDelivery checks an explicit change of medium before retrieving the
// previous plan. Only a self-contained still can be recovered from a
// mislabeled video. Never transfer its timing, references or editing mode.
func MatchDelivery(reply string, in JobInput, names map[string]string) string {
	if !strings.Contains(reply, "```") || AgentTextOnly(in.Prompt) {
		return reply
	}
	q := visualFacts(AsGiven(in.Prompt))
	want := chosenDelivery(q)
	if want == "" {
		return reply
	}
	at := lastPlanBlock(reply)
	if at == nil {
		return reply
	}
	var raw map[string]json.RawMessage
	if json.Unmarshal([]byte(reply[at[4]:at[5]]), &raw) != nil {
		return reply
	}
	prompt, _ := readRaw(raw["prompt"]).(string)
	if strings.TrimSpace(prompt) == "" {
		return reply
	}
	kind, _ := readRaw(raw["kind"]).(string)
	picture := slices.Contains([]string{"image", "图片", "picture", "photo"}, strings.ToLower(strings.TrimSpace(kind)))
	if picture && want == "video" {
		return "你要的是视频，这版只写了单幅画面，暂不出生成卡。画面草稿如下。\n" + prompt
	}
	if want != "image" || kind == "image" || kind == "图片" {
		return reply
	}
	// The app defaults to video for any other kind, including a missing
	// value. Validate this fallback before offering a static image.
	raw["kind"] = Data("video")
	var card timedPlan
	if json.Unmarshal(Data(raw), &card) != nil || !card.plain() || len(card.Shots) > 0 || len(raw["film"]) > 0 || len(raw["part"]) > 0 || requiresFilm.MatchString(prompt) ||
		hasTravel(prompt) || len(TurnFiles(in, names, "视频")) != 0 || len(videoMentions(q)) > 0 || fromVideoCover.MatchString(q) {
		return "你要的是图片，这版还带有视频内容，暂不出生成卡。可回复「改成单幅画面」重新出图文方案。"
	}
	fields := map[string]json.RawMessage{"kind": Data("image"), "prompt": Data(prompt)}
	var spec MemorySpec
	spec.adjust(q)
	if spec.Ratio != "" && ParameterValuesAllowed("image", "", spec.Ratio, "", 1) {
		fields["ratio"] = Data(spec.Ratio)
	}
	if spec.Resolution != "" && ParameterValuesAllowed("image", spec.Resolution, "", "", 1) {
		fields["resolution"] = Data(spec.Resolution)
	}
	return reply[:at[4]] + planText(fields) + reply[at[5]:]
}
