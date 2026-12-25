package core

import (
	"encoding/json"
	"slices"
	"testing"
)

// 原片复刻 is told by what the relay's card says it takes; the word it is
// sent with is the one asked for, the one its prompt asks for, or the one
// that replaces a subject. Its prompt names the pictures, never the source.
func TestARecastIsSentWithItsWord(t *testing.T) {
	both, creative := []string{RecastSwap, RecastMotion}, []string{RecastCreative}
	for name, c := range map[string]struct {
		asked, prompt string
		modes         []string
		want          string
		ok            bool
	}{
		"a subject replaced":         {"", "编辑@视频1。将@视频1中的女主主体替换为@图片1中的人物。", both, RecastSwap, true},
		"a motion carried over":      {"", "让@图片1里的角色照着@视频1的动作跳一遍", both, RecastMotion, true},
		"…said by its name":          {"", "动作迁移：@图片1的人物", both, RecastMotion, true},
		"asked for outright":         {RecastMotion, "把杯子换成@图片1", both, RecastMotion, true},
		"the creative card":          {"", "照着@视频1的动作重拍", creative, RecastCreative, true},
		"not what the card has":      {RecastCreative, "", both, RecastCreative, false},
		"a card of another kind":     {"", "编辑@视频1", nil, "", true},
		"…asked for a word it lacks": {RecastSwap, "", nil, "", false},
	} {
		if got, ok := RecastModeFor(c.asked, c.prompt, c.modes); got != c.want && ok || ok != c.ok {
			t.Errorf("%s: %q %v", name, got, ok)
		}
	}
	// A subject replaced is no motion carried over, whatever it says of the motion that stays.
	for _, prompt := range []string{"编辑@视频1。【主体】将@视频1中的女主主体替换为@图片1中的人物。【动作】替换后的人物接替原角色的动作、走位和表情节奏。",
		"编辑@视频1。把学校操场上的女生换成@图片1，其余画面、动作、光线和时长不变。", "编辑@视频1。照着原片的节奏，把杯子换成@图片2。"} {
		if got, _ := RecastModeFor("", prompt, both); got != RecastSwap {
			t.Errorf("%q is sent as %s", prompt, got)
		}
	}
	// Named as a way of making a video: what is only to be done, or is said of words, names none.
	for q, want := range map[string]string{"用复刻模式做": RecastSwap, "原片复刻一下": RecastSwap, "动作迁移到图片1": RecastMotion, "把图片1的动作迁移动作过去": RecastMotion,
		"创意改写这条视频": RecastCreative, "用创意改写模式": RecastCreative, "物体替换": RecastSwap, "用物体替换，把包换成图片2": RecastSwap, "用 Recast 模型": RecastSwap,
		"一键复刻这条视频": "", "参考复刻": "", "把女主换成图片1": "", "把视频里的物体替换成图片2": "", "物体替换为图片2": "", "创意改写一下": "", "创意改写这条视频的文案": "", "把这段台词创意改写": ""} {
		if got := recastWay(q); got != want || AsksRecast(q) != (want != "") {
			t.Errorf("%q names %q", q, got)
		}
	}
	cards := []RecastModel{{Name: "原片复刻", Ways: both, From: 4, To: 30, Fits: true}, {Name: "原片复刻 创意改写", Ways: creative, Fits: true}}
	if note := RecastNote(cards, false); !containsAny(note, "原片复刻（物体替换、动作迁移、原片 4–30 秒）；原片复刻 创意改写（创意改写）。") || !containsAny(note, "「编辑模式」里确认模型") ||
		!containsAny(note, "必须带参考图") || !containsAny(note, "不出方案") || !containsAny(note, "写明「动作迁移」") || RecastNote(nil, false) != "" {
		t.Error(note)
	}
	// A mini-program with 复刻模式 as a way of its own is told of that, not of picking a model under 编辑模式.
	if note := RecastNote(cards, true); !containsAny(note, "方案卡会自动选好「复刻模式」") || !containsAny(note, "「创作」页顶部的「复刻模式」") || containsAny(note, "「编辑模式」里确认模型") {
		t.Error(note)
	}
	if tip := RecastTip(`{"recast":"object_swap"}`, cards, true); !containsAny(tip, "方案卡已选好「复刻模式」") || containsAny(tip, "编辑模式") || !containsAny(tip, "十几到四十分钟") {
		t.Error(tip)
	}
	// The reply of a plan made that way names the models that take it; any other reply has no such lead.
	if tip := RecastTip(`{"editMode":true,"recast":"creative_recast"}`, cards, false); !containsAny(tip, "确认模型是「原片复刻 创意改写」再生成") || !containsAny(tip, "十几到四十分钟") {
		t.Error(tip)
	}
	if RecastTip(`{"editMode":true}`, cards, false) != "" || RecastTip(`{"editMode":true}`, cards, true) != "" || !containsAny(RecastTip(`{"recast":"object_swap"}`, nil, false), "确认模型是原片复刻再生成") {
		t.Error("the lead of another reply, or of one whose models are gone")
	}
	// As an Agent turn knows a model: its ways and how long an original it takes; no other model is one.
	listed := Model{Kind: "video", Name: "原片复刻 Lite", Durations: []int{4, 5, 15}, ParamsSchema: json.RawMessage(`{"modes":["video_edit"],"recast_modes":["object_swap","motion_transfer"]}`)}
	if r, ok := RecastModelOf(listed); !ok || r.Name != "原片复刻 Lite" || !slices.Equal(r.Ways, both) || r.From != 4 || r.To != 15 || r.Fits {
		t.Error(r, ok)
	}
	if _, ok := RecastModelOf(Model{Kind: "video", Name: "HappyWan 编辑", Durations: []int{4, 45}}); ok {
		t.Error("another edit model is one")
	}
	for prompt, want := range map[string]string{
		"编辑@视频1。【主体】将@视频1中的女主主体替换为@图片1中的人物。":      "编辑原片。【主体】将原片中的女主主体替换为@图片1中的人物。",
		"把＠视频 2里的杯子换成@图片2":                        "把原片里的杯子换成@图片2",
		"  只换@图片1的衣服  ":                           "只换@图片1的衣服",
		"把@Video1 里的人换成@图片1，照 {{ video 1 }} 的动作":  "把原片 里的人换成@图片1，照 原片 的动作", // however a pasted prompt writes it
		"@video_file_1 的杯子换成@图片2，发到 a@video1.com": "原片 的杯子换成@图片2，发到 a@video1.com",
	} {
		if got := RecastPrompt(prompt); got != want {
			t.Errorf("%q is sent as %q", prompt, got)
		}
	}
	card := Model{Kind: "video", ParamsSchema: json.RawMessage(`{"modes":["video_edit"],"recast_modes":["object_swap","motion_transfer"]}`)}
	if !slices.Equal(card.RecastModes(), both) || (Model{Kind: "video", ParamsSchema: json.RawMessage(`{"modes":["video_edit"]}`)}).RecastModes() != nil ||
		(Model{Kind: "image", ParamsSchema: card.ParamsSchema}).RecastModes() != nil || (Model{Kind: "video"}).RecastModes() != nil {
		t.Error("told by the card's own list")
	}
	// Its original may be as long as the card lists (not the 15 s of other cards), unless the operator says.
	card.Durations = []int{4, 5, 6, 30}
	lite := Model{Kind: "video", ParamsSchema: card.ParamsSchema, Durations: []int{4, 15}}
	set := card
	set.Settings.RefLimits = map[string]float64{"omniRef.videoSeconds": 20}
	if RefVideoSeconds(card) != 30 || RefVideoSeconds(lite) != 15 || RefVideoSeconds(set) != 20 || RefVideoSeconds(Model{Kind: "video", Durations: []int{4, 30}}) != 15 {
		t.Error("how long an original it takes:", RefVideoSeconds(card), RefVideoSeconds(lite), RefVideoSeconds(set))
	}
}
