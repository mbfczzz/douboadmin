package director

import (
	"encoding/json"
	"strings"
	"testing"

	"doubo/server/internal/core"
)

type shownCard struct {
	Kind, Title, Ratio, Resolution, Prompt, EditPrompt, EditVideo, Prefer, Recast string
	Duration                                                                      int
	EditMode                                                                      bool
	Shots                                                                         []struct{ Time, Scene, Asset, Line, OnCamera string }
	FaceReplacement                                                               struct {
		VideoMode string
		Faces     []struct{ Role, Image string }
	}
}

func cardOf(t *testing.T, f Facts, p Plan) (shownCard, []string) {
	t.Helper()
	text, notes, err := f.Card(p.Tidy())
	if err != nil {
		t.Fatal(err)
	}
	var c shownCard
	if err = json.Unmarshal([]byte(text), &c); err != nil {
		t.Fatal(err, text)
	}
	return c, notes
}

// Only somebody else put into it: 复刻. With more to change: 参考. Nobody
// replaced: 编辑. That is the owner's rule; no wording of anybody decides it.
func TestTheWayFollowsFromWhatIsChanged(t *testing.T) {
	swap := []Swap{{Who: "长发女主播", To: "图片1"}}
	f := storyFacts()
	for name, c := range map[string]struct {
		o        Original
		captions string
		ways     []string
		want     string
	}{
		"only a person":             {Original{Swaps: swap, Stays: []string{"背景", "动作"}}, "", nil, "recast"},
		"a person, clothes stay":    {Original{Swaps: []Swap{{Who: "长发女主播", To: "图片1", Keep: []string{"outfit"}}}}, "", nil, "recast"},
		"a person and the place":    {Original{Swaps: swap, Changes: []string{"背景换成海边"}}, "", nil, "ref"},
		"a person without captions": {Original{Swaps: swap}, "none", nil, "ref"},
		"a person, no 复刻 for it":    {Original{Swaps: swap}, "", []string{"ref", "edit"}, "ref"},
		"only a thing":              {Original{Changes: []string{"杯子换成@图片2"}}, "", nil, "edit"},
		"named by the user":         {Original{Swaps: swap, Way: "edit"}, "", nil, "edit"},
		"with captions":             {Original{Swaps: swap}, "speech", nil, "ref"},
	} {
		c.o.Video, c.o.Use = "视频1", "change"
		if f.Ways["视频1"] = c.ways; c.ways == nil {
			f.Ways["视频1"] = []string{"recast", "ref", "edit"}
		}
		got, _ := cardOf(t, f, Plan{Kind: "video", Original: &c.o, Captions: c.captions})
		if got.Prefer != c.want || (got.Recast == core.RecastSwap) != (c.want == "recast") || !got.EditMode || got.EditVideo != "@视频1" || got.Duration != 10 || got.Ratio != "16:9" {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// Another frame is for 参考 to make: 复刻 follows the original.
func TestAnotherFrameIsMadeByReference(t *testing.T) {
	for wish, c := range map[string]struct {
		plan Plan
		way  string
	}{
		"nothing but the background": {Plan{}, "edit"},
		"longer":                     {Plan{Duration: 15}, "ref"},
		"the other way round":        {Plan{Ratio: "9:16"}, "ref"},
		"as it is, written out":      {Plan{Duration: 10, Ratio: "16:9"}, "edit"},
	} {
		c.plan.Kind, c.plan.Original = "video", &Original{Video: "视频1", Use: "change", Changes: []string{"背景换成下雪天"}}
		if card, _ := cardOf(t, storyFacts(), c.plan); card.Prefer != c.way {
			t.Errorf("%s: %s", wish, card.Prefer)
		}
	}
	p := Plan{Kind: "video", Ratio: "9:16", Original: &Original{Video: "视频1", Use: "change", Swaps: []Swap{{Who: "长发女主播", To: "图片1"}}, Stays: []string{"5到8秒的招牌"}}}
	if c, _ := cardOf(t, storyFacts(), p); c.Prefer != "ref" || c.Ratio != "9:16" || c.Duration != 10 || !strings.Contains(c.Prompt, "五到八秒的招牌") {
		t.Fatal(c.Prefer, c.Ratio, c.Prompt)
	}
}

// "人还是原来那个女生" after a film that changed her: the prompt says so.
// "剪到15秒", "改成横屏", with something to change besides: the prompt does not have
// the length or the frame stay.
func TestAnotherLengthIsNotSaidToStay(t *testing.T) {
	p := Plan{Kind: "video", Original: &Original{Video: "视频1", Use: "change", Changes: []string{"背景换成海边"}}}
	if c, _ := cardOf(t, storyFacts(), p); !strings.Contains(c.Prompt, "构图与节奏、光线和时长不变") || strings.Contains(c.Prompt, "全片改成") {
		t.Fatal(c.Prompt)
	}
	p.Duration, p.Ratio = 15, "9:16"
	if c, _ := cardOf(t, storyFacts(), p); strings.Contains(c.Prompt, "时长不变") || strings.Contains(c.Prompt, "构图") || !strings.Contains(c.Prompt, "全片改成 15 秒") || c.Prefer != "ref" {
		t.Fatal(c.Prefer, c.Prompt)
	}
}

func TestWhatTheUserWantsToStayIsSaid(t *testing.T) {
	c, _ := cardOf(t, storyFacts(), Plan{Kind: "video", Original: &Original{Video: "视频1", Use: "change", Changes: []string{"口红换成图片1的口红"}, Stays: []string{"女生的脸和发型", "衣服"}}})
	if !strings.Contains(c.Prompt, "和时长不变；女生的脸和发型保持不变，衣服保持不变。") || !strings.Contains(c.Prompt, "口红换成@图片1的口红") || c.Prefer != "edit" {
		t.Fatal(c.Prompt)
	}
}

func TestASwapKeepsTheProductsOwnWording(t *testing.T) {
	c, notes := cardOf(t, storyFacts(), Plan{Kind: "video", Original: &Original{Video: "视频1", Use: "change", Swaps: []Swap{{Who: "长发女主播", To: "图片1"}, {Who: "男嘉宾", To: "图片2"}}, Changes: []string{"背景换成海边日落"}}})
	const subject = "【主体】将@视频1中的长发女主播主体替换为@图片1中的人物；将男嘉宾主体替换为@图片2中的人物。人脸必须优先替换，不能只换衣服。"
	if !strings.Contains(c.Prompt, subject) || !strings.Contains(c.EditPrompt, subject) || !strings.HasPrefix(c.Prompt, "参考@视频1") || !strings.HasPrefix(c.EditPrompt, "编辑@视频1") || !strings.Contains(c.Prompt, "背景换成海边日落") {
		t.Fatal(c.Prompt, "\n", c.EditPrompt)
	}
	if len(c.FaceReplacement.Faces) != 2 || c.FaceReplacement.VideoMode != "motion" || len(notes) != 1 || notes[0] != "人物对应：长发女主播换成图片1，男嘉宾换成图片2。" {
		t.Fatal(c.FaceReplacement, notes)
	}
}

// "去掉原声" is acted on when the job is sent (core.DropsSourceSound), and only
// 参考模式 can do that.
func TestAMutedOriginalIsSentWithoutItsSound(t *testing.T) {
	o := Original{Video: "视频1", Use: "change", Swaps: []Swap{{Who: "长发女主播", To: "图片1"}}, Mute: true}
	sent := func(c shownCard) bool {
		return core.DropsSourceSound(core.JobInput{Kind: "video", SessionID: "p", Mode: "omni_ref", Prompt: c.Prompt})
	}
	if c, _ := cardOf(t, storyFacts(), Plan{Kind: "video", Original: &o}); !sent(c) || c.Prefer != "ref" {
		t.Fatal(c.Prefer, c.Prompt)
	}
	// Other words would not be heard over its own; the user is told what becomes of those.
	o.Mute, o.Lines = false, []Line{{Who: "长发女主播", Text: "今天进店，两件八折。"}}
	if c, notes := cardOf(t, storyFacts(), Plan{Kind: "video", Original: &o}); !sent(c) || c.Prefer != "ref" || len(notes) != 1 || !strings.Contains(notes[0], "去掉原片的全部声音") {
		t.Fatal(c.Prefer, c.Prompt, notes)
	}
	o.Lines = nil
	if c, _ := cardOf(t, storyFacts(), Plan{Kind: "video", Original: &o}); sent(c) {
		t.Fatal(c.Prompt)
	}
}

// A swap that runs longer than its original says what fills the time, which it
// is not taken without.
func TestALongerSwapIsTaken(t *testing.T) {
	for seconds, longer := range map[int]bool{0: false, 15: true} {
		c, _ := cardOf(t, storyFacts(), Plan{Kind: "video", Duration: seconds, Original: &Original{Video: "视频1", Use: "change", Swaps: []Swap{{Who: "长发女主播", To: "图片1"}}}})
		in := core.JobInput{Kind: "video", Mode: "omni_ref", Prompt: c.Prompt, Duration: c.Duration}
		if err := core.CheckSwapDuration(in, 10, []int{10, 15}); err != nil || strings.Contains(c.Prompt, "把动作和停顿放慢") != longer {
			t.Error(seconds, err, c.Prompt)
		}
	}
}

// One of two keeps his hair: the prompt says it of him alone.
func TestEachKeepsWhatIsTheirs(t *testing.T) {
	o := Original{Video: "视频1", Use: "change", Swaps: []Swap{{Who: "蓝衣男士", To: "图片1", Keep: []string{"hair"}}, {Who: "长发女士", To: "图片2"}}}
	c, _ := cardOf(t, storyFacts(), Plan{Kind: "video", Original: &o})
	if !strings.Contains(c.Prompt, "蓝衣男士保留原片发型，其余造型按各自人物图") || strings.Contains(c.Prompt, "长发女士保留") || strings.Contains(c.Prompt, "发型、身形、整套穿着") {
		t.Fatal(c.Prompt)
	}
}

// What is heard does not stand beside "保留原声", nor among what is seen.
func TestTheSoundHasARowOfItsOwn(t *testing.T) {
	c, _ := cardOf(t, storyFacts(), Plan{Kind: "video", Original: &Original{Video: "视频1", Use: "change", Changes: []string{"背景换成海边", "0到3秒天是亮的，3到20秒天黑"}, Sound: "不要背景音乐"}})
	if !strings.Contains(c.Prompt, "【声音】不要背景音乐。") || strings.Contains(c.Prompt, "保留原声") || !strings.Contains(c.Prompt, "【修改】背景换成海边") || !strings.Contains(c.Prompt, "三到二十秒") || c.Duration != 10 {
		t.Fatal(c.Prompt)
	}
}

func TestEveryPartEndsInAStop(t *testing.T) {
	for in, want := range map[string]string{
		"海报上写着“自带板凳”": "海报上写着“自带板凳”。", "他喊了一声“走。”": "他喊了一声“走。”", "天慢慢黑下来，": "天慢慢黑下来。",
		"停住…": "停住…", "门开了！": "门开了！", " 看 @图 1 的碗 ": "看 @图片1 的碗。", "": "", "close-up.": "close-up.",
	} {
		if got := ended(in); got != want {
			t.Errorf("ended(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestAPictureIsOnlyAPicture(t *testing.T) {
	c, _ := cardOf(t, storyFacts(), Plan{Kind: "image", Title: "梅花", Picture: "女孩在梅树下回头，半身。", Cast: []Role{{Name: "女孩", Files: []string{"图片1"}}}, Duration: 10, Shots: storyPlan().Shots})
	if none, _ := cardOf(t, storyFacts(), Plan{Kind: "image", Picture: "雪山。", Captions: "none"}); !strings.Contains(none.Prompt, "不出现任何文字") {
		t.Fatal(none.Prompt)
	}
	if c.Kind != "image" || c.Duration != 0 || c.Shots != nil || strings.Contains(c.Prompt, "镜头") || !strings.Contains(c.Prompt, "@图片1") || c.Resolution != "2K" {
		t.Fatalf("%+v", c)
	}
}
