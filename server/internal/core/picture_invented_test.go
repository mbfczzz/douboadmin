package core

import (
	"strings"
	"testing"
)

const inventedPlan = "孩子听懂了还是错，这条就从考场那一下拍起，人物用 @图片1，节奏放慢一点。\n\n```plan\n" +
	`{"kind":"video","title":"错不二犯","duration":15,"ratio":"9:16","resolution":"720p","prompt":"【约束】孩子的长相以@图片1为准，全片不换装。\n【主体】孩子（@图片1）：小学四年级男孩，圆脸短发，蓝色校服外套；老师：三十多岁，扎低马尾。\n镜头1：教室里，@图片1中的孩子点头听课，随后低头写题。\n镜头2：考场上，孩子停下笔，老师说：“这道题上回讲过。”","shots":[{"time":"0-8秒","scene":"教室里，孩子（@图片1）点头听课","asset":"图片1","line":""},{"time":"8-15秒","scene":"考场上，孩子停下笔","asset":"","line":"这道题上回讲过。"}]}` +
	"\n```\n\n接下来：按这个生成"

// The project had no picture and nobody spoke of one, yet the plan named 图片1:
// the user got "项目里没有图片1" in place of a card.
func TestAPlanDoesWithoutAnInventedPicture(t *testing.T) {
	got := (AgentMemory{}).WithoutInvented(inventedPlan, "孩子题目听懂了，下次照样错，帮我写个剧本", nil)
	if strings.Contains(got, "图片1") {
		t.Fatalf("still named: %s", got)
	}
	for _, want := range []string{"【约束】全片不换装。", "【主体】孩子：小学四年级男孩，圆脸短发", "教室里，孩子点头听课，随后低头写题", "老师说：“这道题上回讲过。”", "这条就从考场那一下拍起，节奏放慢一点。", "接下来：按这个生成", `"asset":""`} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in %s", want, got)
		}
	}
	if checked := (AgentMemory{}).CheckPlanSources(got, JobInput{Prompt: "帮我写个剧本"}, nil, ""); checked != got {
		t.Error("held back:", checked)
	}
}

// A picture that the user means is asked for, in words that say what to do.
func TestAPictureTheUserMeansIsAskedFor(t *testing.T) {
	none := map[string]bool{"视频1": true}
	for _, q := range []string{"使用上传图片中的人物出镜，15秒餐饮探店", "参考上传的糕点铺门头照片", "按图1的人物来做", "用我发的照片做一条口播", "这张图做成视频"} {
		got := (AgentMemory{}).WithoutInvented(inventedPlan, q, none)
		if got != inventedPlan {
			t.Errorf("%s: taken out", q)
		}
		if reason := (AgentMemory{}).CheckPlanSources(got, JobInput{Prompt: q}, none, ""); reason != noPictureYet {
			t.Errorf("%s: %s", q, reason)
		} else if next := WayOn(reason, q, nil, nil, true); !strings.HasSuffix(next, "接下来：上传一张参考图｜不用图片，直接出方案") {
			t.Error(next)
		}
	}
	for _, q := range []string{"不用图片，直接出方案", "拍一段在图书馆看地图的戏", "他在朋友圈发了一条消息"} {
		if got := (AgentMemory{}).WithoutInvented(inventedPlan, q, none); strings.Contains(got, "图片1") {
			t.Errorf("%s: held back", q)
		}
	}
	// said before, and still meant
	told := AgentMemory{Brief: "用我发的照片做一条口播"}
	if got := told.WithoutInvented(inventedPlan, "语速慢一点", none); got != inventedPlan {
		t.Error("the photo they spoke of is forgotten")
	}
}

// Where there are pictures, one more is out only if each of them has its use.
func TestOnePictureTooMany(t *testing.T) {
	plan := "好的。\n```plan\n" + `{"kind":"video","duration":15,"prompt":"【主体】机器人（@图片1）和鼓掌的人（@图片2），会议室（@图片3）。\n镜头1：@图片1中的机器人在会议桌上跳舞，@图片2中的人一起鼓掌。","shots":[]}` + "\n```"
	two := map[string]bool{"图片1": true, "图片2": true}
	if got := (AgentMemory{}).WithoutInvented(plan, "我想让图一机器人在会议桌上跳舞，图二人物一起鼓掌", two); strings.Contains(got, "图片3") || !strings.Contains(got, "机器人（@图片1）和鼓掌的人（@图片2），会议室。") {
		t.Error(got)
	}
	for name, c := range map[string]struct {
		q    string
		have map[string]bool
	}{
		"one of theirs is not used":  {"图一机器人跳舞", map[string]bool{"图片1": true, "图片2": true, "图片4": true}},
		"they name that one":         {"图三当会议室", two},
		"they count more than there": {"这三张都用上", two},
	} {
		if got := (AgentMemory{}).WithoutInvented(plan, c.q, c.have); got != plan {
			t.Errorf("%s: %s", name, got)
		}
	}
}

func TestAClauseWithoutItsPicture(t *testing.T) {
	for clause, want := range map[string]string{
		"女主的五官和发型以@图片1为准":           "",
		"【约束】脸部与@图片1保持一致":           "【约束】",
		"主播使用 @图片1 中的成年男性形象":        "主播为成年男性形象",
		"穿着@图片1 里的白色连衣裙走进来":         "穿着白色连衣裙走进来",
		"参考@图片1的人物长相、黑色长直发":         "黑色长直发",
		"画面主体严格以@图片1中的财神形象为参考：红金配色": "画面主体：红金配色",
		"女主和@图片2中的男人握手":             "女主和男人握手",
		"镜头由@图片2的窗户缓慢推近":            "镜头由窗户缓慢推近",
		"@图片1是女主":                   "",
		"@图片1":                      "",
		"他的长相依照 @图片1 和 @图片2 中的男子":   "",
	} {
		if got := withoutIt(clause); got != want {
			t.Errorf("%s: %q, want %q", clause, got, want)
		}
	}
}
