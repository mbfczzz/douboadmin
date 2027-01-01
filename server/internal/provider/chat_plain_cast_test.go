package provider

import (
	"strings"
	"testing"

	"doubo/server/internal/core"
)

const switchedCast = "【约束】女主为@图片1，男主为@图片2。\n【主体】女主（@图片1）穿黄外套，男主（@图片2）穿蓝衬衫。\n镜头1：女主拉紧风筝线，男主跑向她。"

func TestTwoPortraitsInAnOrdinaryVideoAreNotAnEdit(t *testing.T) {
	raw := filmPlan(map[string]any{"prompt": switchedCast, "duration": 15})
	const brief = "拍一个15秒的短视频，"
	for _, q := range []string{
		"图1是男主，图2是女主", "女主用图片2，男主用图片1", "男主第一张，女主第二张",
		"第一张男主，第二张女主", "图2女主 图1男主", "女主男主分别用图2和1",
		"女主和男主分别参考图2和图1", "图2和图1分别是女主和男主", "男主用第一张，女主用第二张",
		"女主用图2男主用图1", "女主用图2、男主用图1",
	} {
		got := checkedExample(t, filmProjectOf(t), brief+q, raw, "oldpic", "actor")
		seconds, parts, p := storyCard(t, got)
		if seconds != 15 || len(parts) != 0 || !strings.Contains(p, "女主为@图片2，男主为@图片1") ||
			!strings.Contains(p, "女主（@图片2）穿黄外套，男主（@图片1）穿蓝衬衫") || strings.Contains(got, "@视频") || strings.Contains(got, "editVideo") {
			t.Error(q, got)
		}
	}
	for _, q := range []string{"男主用图片1，女主用第三张", "男主和女主分别用图1", "女主用图2，女主又用图1"} {
		if got := checkedExample(t, filmProjectOf(t), brief+q, raw, "oldpic", "actor"); planBlock.MatchString(got) {
			t.Error(q, got)
		}
	}
	inconsistent := filmPlan(map[string]any{"duration": 15, "prompt": "男主使用@图片1，女主使用@图片2。男主参考@图片2。"})
	if got := checkedExample(t, filmProjectOf(t), brief+"男主用@图片1，女主用@图片2", inconsistent, "oldpic", "actor"); planBlock.MatchString(got) {
		t.Error(got)
	}
}

func TestASeriesDoesNotOverrideARequestForASingleFilm(t *testing.T) {
	const short = "女孩握住风筝线。"
	raw := filmPlan(map[string]any{"prompt": short, "duration": 30, "part": 1, "film": core.Film{Title: "起风", Parts: []core.FilmPart{
		{Title: "起风", Seconds: 30}, {Title: "放线", Seconds: 30}, {Title: "收线", Seconds: 30},
	}}})
	for _, q := range []string{
		"整条30秒分2段", "做一个短剧，第一段5秒，第二段10秒，第三段15秒",
		"做一条30秒的片子，分三段：开头、中间、结尾", "总长30秒，分成三段", "全部做成一条30秒的完整片子，不要分集",
		"做两个独立的短片，每个15秒，互不相关", "一条15秒的完整视频，一镜到底", "我要2个15秒视频，不是连续剧",
	} {
		if got := checkedExample(t, filmProjectOf(t), q, raw); planBlock.MatchString(got) {
			t.Error(q, got)
		}
	}
	for _, q := range []string{"分三段，每段30秒", "做个90秒的短剧", "分成三集，每集30秒"} {
		if got := checkedExample(t, filmProjectOf(t), q, raw); !planBlock.MatchString(got) {
			t.Error(q, got)
		}
	}
	plain := filmPlan(map[string]any{"duration": 30, "prompt": short})
	if got := checkedExample(t, filmProjectOf(t), "一条30秒的完整视频，一镜到底", plain); !planBlock.MatchString(got) {
		t.Error(got)
	}
}
