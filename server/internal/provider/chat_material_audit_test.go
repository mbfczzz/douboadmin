package provider

import (
	"context"
	"doubo/server/internal/core"
	"strings"
	"testing"
)

func TestMaterialAuditCatchesReversedAndMissingRoles(t *testing.T) {
	for _, tc := range []struct {
		q, p string
		ok   bool
	}{
		{"拍个双人短剧，女主角用@图片1，男主角用@图片2", "女主参考@图片2，男主参考@图片1。", false},
		{"图1是女主，图2是产品", "女主用@图片2，商品用@图片1。", false},
		{"用第一张图做首帧，第二张图做尾帧", "首帧用@图片2，尾帧用@图片1。", false},
		{"图片1作为背景，图片2作主角", "主角使用@图片1，背景参考@图片2。", false},
		{"动作参考@视频2，运镜参考@视频1", "动作参考@视频1，运镜参考@视频2。", false},
		{"男主用@图片1，女主用@图片2", "男主使用@图片1。女主用@图片2。男主参考@图片2。", false},
		{"模特用@图片1，服装用@图片2", "模特用@图片2，服装用@图片1。", false},
		{"女主用@图片1，配乐用@音频1", "女主用@图片1，音色用@音频1，背景音乐用@图片1。", false},
		{"图片1用作商品，图片2不用", "商品用@图片1，背景用@图片2。", true}, // without the one refused
		{"把两张照片做成海报", "人物剪影置于@图片0前。", false},
		{"做视频", "主角用@图片67。", false},
		{"图1是女主，图2是产品", "女主用@图片1，产品用@图片2。", true},
		{"请用两张照片做视频", "图案中有图片2张，场景以@图片1、@图片2为准。", true},
		{"女主用@图片1，服装用@图片2", "女主用@图片1，女主穿@图片2里的衣服。", true},
		{"女主用@图片1，商品用@图片2", "女主用@图片1，商品用@图片2。旁白：“女主参考@图片2。”", true},
		{"女主用@图片1，背景用@图片2", "女主用@图片1，背景用@图片2。", true},
	} {
		s := story(t)
		got := markedPlan(t.Context(), s, s.turn(tc.q), memoryPlan(tc.p))
		if strings.Contains(got, "```plan") != tc.ok {
			t.Errorf("%s → %s", tc.q, got)
		}
	}
}

func TestMaterialAuditOnlyExplicitRolesOverridePictureNotes(t *testing.T) {
	seen := map[string]pictureNote{
		"图片1": {Kind: "人物照", Note: "室内女模特，白色毛衣"},
		"图片2": {Kind: "商品图", Note: "玻璃杯装香薰蜡烛"},
	}
	for _, tc := range []struct {
		q, p string
		bad  bool
	}{
		{"女主举着@图片2中的产品", "@图片2中的人物穿过大厅。", true},
		{"女主拿起@图片2的商品", "女主使用@图片2。", true},
		{"@图片1不是商品图", "商品用@图片1。", true},
		{"@图片1的女生手拿@图片2商品", "@图片1中的商品摆在桌上。", true},
		{"主角是图片1中的女孩", "@图片1中的女生介绍@图片2中的产品。", false},
		{"按我说的拍", "@图片1中的女生说：“@图片2中的人物穿过大厅。”", false},
		{"用图片1的衣服", "服装外观以@图片1为准。", false},
		{"图片2是女主照片", "女主使用@图片2。", false},
		{"@图片1是商品图", "@图片1中的商品摆在桌上。", false},
	} {
		got := pictureMisuse(memoryPlan(tc.p), tc.q, seen)
		if (got != "") != tc.bad {
			t.Errorf("%s / %s: %s", tc.q, tc.p, got)
		}
	}
}

func materialNote(t *testing.T, s *projectStory, id, kind, note string) {
	t.Helper()
	if _, err := s.Put(t.Context(), "picture_notes", core.Record{ID: id, Owner: "u", Data: core.Data(pictureNote{Kind: kind, Status: "done", Note: note})}, 0); err != nil {
		t.Fatal(err)
	}
}

func TestMaterialAuditUnderstandsUnexpectedProp(t *testing.T) {
	s := story(t)
	materialNote(t, s, "oldpic", "人物照", "年轻女性，白色毛衣")
	raw := memoryPlan("桌面摆放@图片1香薰蜡烛。")
	job := s.turn("拍个香薰广告", "oldpic")
	calls := 0
	got := finishAgentPlan(t.Context(), s, job, raw, func(_ context.Context, system, input string) (string, error) {
		calls++
		if !strings.Contains(input, "人物照") || !strings.Contains(input, "图片1") || !strings.Contains(system, "conflict") {
			t.Fatal(input)
		}
		return `{"conflict":{"kind":"material","asset":"图片1","fragment":"@图片1香薰蜡烛","use":"香薰蜡烛"}}`, nil
	})
	if calls != 1 || strings.Contains(got, "```") || !strings.Contains(got, "图片1") || !strings.Contains(got, "香薰蜡烛") {
		t.Fatal(calls, got)
	}
}

func TestMaterialAuditRespectsAttachmentOrderAndCounts(t *testing.T) {
	for _, tc := range []struct {
		q, p string
		ok   bool
	}{
		{"用第一张照片做首帧，第二张图做尾帧", "首帧用@图片2，尾帧用@图片1。", true},
		{"用第一张照片做首帧，第二张图做尾帧", "首帧用@图片1，尾帧用@图片2。", false},
		{"图片1作为女主，图片2作为商品", "@图片2为商品，女主用@图片1。", true},
		{"只用图片2，图片1仅供分析", "人物外观来自@图片2。", true},
		{"用这两张图做对比视频", "角色外观参考@图片2。", false},
		{"两张照片选一张就行", "角色外观参考@图片2。", true},
		{"女主：@图片2，商品：@图片1", "画面中心只有@图片1的商品。", false},
		{"拍广告", "首帧使用@音频1。", false},
		{"拍广告", "配乐使用@图片1。", false},
		{"拍广告", "女主使用@图片2中的衣服。", true},
		{"用@图片2中的女生拍广告，不用@图片1", "女主使用@图片2。", true},
		{"用@图片2中的女生拍广告，不用@图片1", "女主使用@图片2。桌上放着@图片1。", true}, // without the one refused
	} {
		s := story(t)
		got := markedPlan(t.Context(), s, s.turn(tc.q, "actor", "oldpic"), memoryPlan(tc.p))
		if strings.Contains(got, "```plan") != tc.ok {
			t.Errorf("%s → %s", tc.q, got)
		}
	}
}

// A plan against what the user asks is put right, not asked about: the user
// said it already ("你要的是「让她空手进门」，这版却写了…。按哪个来？").
func TestReviewPutsThePlanRightAndNeverAsksBack(t *testing.T) {
	s := story(t)
	job := s.turn("拍一段短剧，务必让她空手进门。")
	raw := memoryPlan("她提着手提箱走进门。男子摘下帽子。")
	run := func(a string) string {
		return finishAgentPlan(t.Context(), s, job, raw, func(_ context.Context, _, _ string) (string, error) { return a, nil })
	}
	if got := run(`{"fixes":[{"before":"提着手提箱走进门","after":"空着手走进门"}]}`); !strings.Contains(got, `"prompt":"她空着手走进门。男子摘下帽子。"`) {
		t.Error(got)
	}
	for _, asks := range []string{
		`{"conflict":{"kind":"request","evidence":"让她空手进门","fragment":"她提着手提箱走进门"}}`,
		`{"conflict":{"kind":"request","fragment":"她提着手提箱走进门"}}`,
		`{"fixes":[{"before":"帽子","after":"围巾"}],"conflict":{"kind":"material","asset":"图片1","fragment":"男子摘下帽子","use":"帽子"}}`,
	} {
		if got := run(asks); got != raw {
			t.Errorf("%s: %s", asks, got)
		}
	}
	if strings.Contains(core.PlanReviewGuide, `"request"`) || !strings.Contains(core.PlanReviewGuide, "不提问") {
		t.Error(core.PlanReviewGuide)
	}
}

// Where the person of a picture stands is no use of it ("@图片23站在林间石板小
// 路上"), as was asked about in production.
func TestReviewAsksOnlyAboutTheUseOfAPicture(t *testing.T) {
	for _, tc := range []struct {
		prompt, fragment, use string
		asked                 bool
	}{
		{"清晨，@图片1走在林间石板小路上。", "@图片1走在林间石板小路上", "林间石板小路", false},
		{"林间石板小路上，@图片1缓缓走来。", "林间石板小路上，@图片1缓缓走来", "林间石板小路", false},
		{"桌上放着@图片1香薰蜡烛。", "@图片1香薰蜡烛", "香薰蜡烛", true},
		{"香薰蜡烛的外观参考@图片1。", "香薰蜡烛的外观参考@图片1", "香薰蜡烛", true},
	} {
		s := story(t)
		materialNote(t, s, "oldpic", "人物照", "年轻女性，白色毛衣")
		got := finishAgentPlan(t.Context(), s, s.turn("拍个广告", "oldpic"), memoryPlan(tc.prompt), func(context.Context, string, string) (string, error) {
			return string(core.Data(map[string]any{"conflict": map[string]string{"kind": "material", "asset": "图片1", "fragment": tc.fragment, "use": tc.use}})), nil
		})
		if asked := !strings.Contains(got, "```plan"); asked != tc.asked {
			t.Errorf("%s: %s", tc.prompt, got)
		}
	}
}

func TestMaterialAuditDeclinesGuessAboutShownProduct(t *testing.T) {
	for _, tc := range []struct{ note, q string }{
		{"女子手持白色玻璃杯蜡烛", "拍一条香薰广告"},
		{"女子穿毛衣", "@图片1是香薰蜡烛的包装图"},
	} {
		s := story(t)
		materialNote(t, s, "oldpic", "人物照", tc.note)
		raw := memoryPlan("桌上摆着@图片1香薰蜡烛。")
		got := finishAgentPlan(t.Context(), s, s.turn(tc.q), raw, func(context.Context, string, string) (string, error) {
			return `{"conflict":{"kind":"material","asset":"图片1","fragment":"@图片1香薰蜡烛","use":"香薰蜡烛"}}`, nil
		})
		if got != raw {
			t.Fatal(got)
		}
	}
}

func TestMaterialAuditNoConfusionOfLightingPropsAndPeople(t *testing.T) {
	seen := map[string]pictureNote{"图片1": {Status: "done", Kind: "人物照", Note: "女子，背景为旧餐厅"}, "图片2": {Status: "done", Kind: "商品图", Note: "卡其色风衣"}}
	for _, p := range []string{
		"背景外观以@图片1为准。", "女主使用@图片2里的风衣。", "@图片2作为女主的服装参考。", "@图片2是女主的外套。", "背景音乐以@音频1为准。",
	} {
		if issue := pictureMisuse(memoryPlan(p), "生活短剧", seen); issue != "" {
			t.Error(p, issue)
		}
	}
}

func TestMaterialAuditSingleImageEvidenceCannotBeInvented(t *testing.T) {
	s := story(t)
	materialNote(t, s, "oldpic", "人物照", "年轻女性，白色毛衣")
	job := s.turn("做成广告", "oldpic")
	raw := memoryPlan("镜头1：桌上放着@图片1香薰蜡烛。")
	for _, a := range []string{
		`{"conflict":{"kind":"material","asset":"图片2","fragment":"@图片1香薰蜡烛","use":"香薰蜡烛"}}`,
		`{"conflict":{"kind":"material","asset":"图片1","fragment":"@图片1香薰蜡烛","use":"水杯"}}`,
		`{"conflict":{"kind":"material","asset":"图片1","fragment":"@图片1水杯","use":"水杯"}}`,
		`{"fixes":[{"before":"桌上放着","after":"我不该改这张卡"}]}`,
	} {
		got := finishAgentPlan(t.Context(), s, job, raw, func(context.Context, string, string) (string, error) { return a, nil })
		if got != raw {
			t.Fatal(a, got)
		}
	}
}

func TestMaterialAuditAlternativesAndNegativeLists(t *testing.T) {
	for _, tc := range []struct {
		q, p string
		ok   bool
	}{
		{"用@图片1或@图片2都行", "背景用@图片2。", true},
		{"女主用@图片1或者@图片2都可以", "女主用@图片2。", true},
		{"@图片1和@图片2都不要用", "女主用@图片1。", false},
		{"@图片1和@图片2都不要用", "女主用@图片2。", false},
		{"不要把@图片1的背景带进来，人物用@图片1", "主角用@图片1。", true},
		{"配乐用@音频1", "角色音色用@音频1。", false},
		{"女主用@图片1", "背景用@图片1。", false},
		{"女主用@图片1，商品用@图片2", "@图片1中的女主拿起@图片2中的商品。", true},
		{"首帧用@图片1", "尾帧用@图片1。", false},
	} {
		s := story(t)
		got := markedPlan(t.Context(), s, s.turn(tc.q), memoryPlan(tc.p))
		if strings.Contains(got, "```plan") != tc.ok {
			t.Errorf("%s -> %s", tc.q, got)
		}
	}
}

func TestMaterialAuditNoAttachmentThroughSpokenText(t *testing.T) {
	for _, tc := range []struct {
		prompt, line string
		ok           bool
	}{
		{"女主用@图片1。旁白：“看图片2。”", "", false},
		{"女主用@图片1。男主说：“看@图片2。”", "", false},
		{"女主用@图片1。", "看看图片2。", false},
		{"女主用@图片1，背景参考@图片2。台词：“看看图片2。”", "", true},
		{"女主用@图片1。台词：“看图二。”", "", true},
		{"女主用@图片1。【声音】旁白：@音频1。", "", true},
	} {
		s := story(t)
		raw := "```plan\n" + string(core.Data(map[string]any{"kind": "video", "prompt": tc.prompt, "shots": []map[string]string{{"line": tc.line, "scene": "她看向窗户"}}})) + "\n```"
		got := markedPlan(t.Context(), s, s.turn("拍一条视频"), raw)
		if strings.Contains(got, "```plan") != tc.ok {
			t.Errorf("%q %q -> %s", tc.prompt, tc.line, got)
		}
	}
}

func TestMaterialAuditMixedMarkerAndCorrections(t *testing.T) {
	for _, tc := range []struct {
		q, p string
		ok   bool
	}{
		{"@图片1不用，图2做女主", "女主用@图片2。", true},
		{"女主用@图片1，不对，女主改用@图片2", "女主用@图片2。", true},
		{"女主用图1，不对，改用图2", "女主用@图片2。", true},
		{"女主用图1，不对，改用图2，背景用图片1", "女主用@图片2，背景用@图片1。", true},
		{"女主用@图片1，不对，女主改用@图片2", "女主用@图片1。", false},
		{"女主用@图片1，不对，女主改用@图片2", "女主用@图片2，背景参考@图片1。", false},
		{"第一镜背景用@图片1，第二镜背景改用@图片2", "镜头1：背景用@图片1。镜头2：背景用@图片2。", true},
	} {
		s := story(t)
		got := markedPlan(t.Context(), s, s.turn(tc.q), memoryPlan(tc.p))
		if strings.Contains(got, "```plan") != tc.ok {
			t.Errorf("%s: %s", tc.q, got)
		}
	}
}
