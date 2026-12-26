package core

import (
	"strings"
	"testing"
)

func TestAdaptiveDelivery(t *testing.T) {
	for _, tc := range []struct {
		id, q string
		words bool
	}{
		{"adfilm", "这版开头怎么拍？", true},
		{"product", "先给三个卖点，不要生成", true},
		{"hook", "只给我一个开头，不要解释", true},
		{"variants", "先说思路，暂时不改", true},
		{"review", "先分析一下问题，再出方案", false},
		{"optimize", "按刚才的做一条视频", false},
		{"optimize", "生成吧", false},
		{"remake", "为什么只换了衣服，脸没变？", true},
		{"remake", "分析这条视频，先别生成", true},
		// the user will say when
		{"general", "我先给你大纲 我说生成你再生成", true},
		{"general", "我先给你大纲 我说生成你在生成", true},
		{"general", "等我说开始你再做", true},
		{"general", "先聊聊思路，不着急出方案", true},
		{"general", "我发完素材再说，你先等一下", true},
		{"general", "你先别急，我一条一条发给你", true},
		{"general", "下面我分几次发大纲，发完我说生成", true},
		{"general", "第一段：她走进咖啡店。\n第二段：坐下点单。\n先别急着生成，等我发完", true},
		{"general", "大纲发完了，生成吧", false},
		{"general", "不急，先做一条咖啡广告视频", false},
		{"general", "等我说完再生成，现在先做一张海报", false},
		{"general", "台词是“你先等一下”，做一条视频", false},
		{"general", "按台词做一条视频。\n老板：锅里的汤刚刚好。\n客人：不着急，你慢慢弄", false}, // a line to be said
		{"general", "做一条咖啡店的视频\n老板说：等我忙完这阵再说", false},
		// said of the film, not to the Agent
		{"general", "做一条视频，节奏不急不慢，画面温馨", false},
		{"general", "做一条视频，男主说完再说下一句台词", false},
		{"general", "做一条视频，女主别急着走，回头看一眼", false},
		{"general", "做一条视频，女主说等我想想再回答你", false},
		{"general", "做一条视频，老板让客人先等一下", false},
		{"general", "做一条口播，告诉大家别着急下单", false},
		{"general", "把女主换成@图片1，她不急不躁地走进店里", false},
		{"general", "先等一下，我还没说完", true},
		{"general", "你先别急，等我把图片发完", true},
		{"general", "先别急着出方案，我再想想", true},
		{"talk", "做一条视频，台词是「你觉得哪个好？」", false},
		{"knowledge", "做一条科普视频，讲讲为什么天空是蓝色的", false},
		{"adfilm", "给我做一条咖啡广告，不要生成字幕", false},
		{"review", "写一段视频提示词：拍一个人走进店里", true},
		{"general", "先帮我写一版分镜脚本，不要出方案", true},
		{"copy", "给我一句文案", true},
		{"optimize", "能不能做一条产品视频", false},
		{"optimize", "直接生成一条视频提示词", true},
		{"adfilm", "不要生成视频，改做一张主图", false},
		{"adfilm", "为什么只换衣服没换脸，先别改", true},
		{"poster", "帮我写一句海报标题", true},
		// a film that keeps or changes its words is no request for words
		{"remake", "把女主换成@图片1，只需要换人，台词不变", false},
		{"remake", "只要换人，结尾不变", false},
		{"remake", "给我把女主换成@图片1，台词改成“你好”", false},
		{"remake", "只需要把台词改成“你好”", false},
		{"remake", "只要改开头，其他不变", false},
		{"remake", "把女主换成@图片1，字幕不要做，背景换成海边", false},
		{"remake", "把女主换成@图片1，给我加一段开场白“大家好”", false},
		{"remake", "把女主换成@图片1，给我改一下台词", false},
		{"remake", "视频里的人换成了@图片1，只给我改过的文案", true},
		{"remake", "视频里的人换成了@图片1，给我改写后的文案", true},
		{"remake", "把女主换成@图片1，给我写一段新的台词", true},
		{"remake", "把女主换成@图片1，写字楼当背景，结尾淡出", false},
		{"remake", "把女主换成@图片1，先别做", true},
		{"copy", "先给我三个，标题要短一点", true},
		{"copy", "给我把文案改成三个版本", true},
	} {
		if got := AgentTextOnly(AgentSkillQuestion([]string{tc.id}, tc.q)); got != tc.words {
			t.Errorf("%s %q expected text=%t", tc.id, tc.q, tc.words)
		}
	}
}

func TestPerTurnFormatDoesNotChangePinnedSkill(t *testing.T) {
	for _, tc := range []struct{ id, question, kind string }{
		{"adfilm", "先不做视频了，改成一张商品海报", "image"},
		{"drama", "把刚才那一幕做成视频封面", "image"},
		{"poster", "用这张主图做一条带货视频", "video"},
		{"portrait", "把这张写真做成短视频", "video"},
		{"adfilm", "用这张海报做成视频", "video"},
		{"portrait", "用视频里的女生做一张职业写真", "image"},
	} {
		original := []string{tc.id}
		pins, hint := TurnSkill(original, tc.question)
		got, _ := AgentSkillByID(pins[0])
		if original[0] != tc.id || got.Kind != tc.kind {
			t.Error(tc, got.ID, hint)
		}
	}
}

func TestCreativeSettingsFollowLatestCorrection(t *testing.T) {
	for _, tc := range []struct {
		q    string
		want MemorySpec
	}{
		{"不要15秒了，改成8秒，横屏改为竖屏，720p改为1080p", MemorySpec{8, "9:16", "1080p"}},
		{"改成8秒，不要15秒", MemorySpec{8, "16:9", "720p"}},
		{"视频短一点，画幅和清晰度保持", MemorySpec{0, "16:9", "720p"}},
		{"时长你定，比例你定，分辨率你定", MemorySpec{}},
		{"开头短一点，最后2秒定格", MemorySpec{15, "16:9", "720p"}},
		{"把前3秒换成手部特写，总时长10秒", MemorySpec{10, "16:9", "720p"}},
		{"其他不动，只把横屏改成竖屏", MemorySpec{15, "9:16", "720p"}},
	} {
		s := MemorySpec{15, "16:9", "720p"}
		s.adjust(tc.q)
		if s != tc.want {
			t.Errorf("%s got %#v want %#v", tc.q, s, tc.want)
		}
	}
}

func TestSofterPreferenceAllowsModelChoice(t *testing.T) {
	m := draftMemory()
	got := revisedMemoryPlan(m, "时长你定，短一点", `{"kind":"video","duration":6,"prompt":"雨后开门。"}`)
	if !strings.Contains(got, `"duration":6`) {
		t.Fatal(got)
	}
	m.Brief = "15秒干猫粮广告"
	style := m.DirectionFor([]string{"optimize"}, "只改第二镜，保持其他内容", nil)
	for _, cue := range []string{"颗粒纹理", "【广告创意】", "对照原稿"} {
		if !strings.Contains(style, cue) {
			t.Error("missing", cue)
		}
	}
}
