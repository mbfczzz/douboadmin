package core

import (
	"strings"
	"testing"
)

// What takes some time in a message is not how long the film is to be: a pasted
// script of 28 seconds that says "每天10题，5-10分钟完成" became a drama of ten
// minutes, told in fourteen parts.
func TestTheTimeOfSomethingElse(t *testing.T) {
	for q, want := range map[string]int{
		"这款充电宝30分钟充满80%，做个带货视频":              0,
		"每天只有10道题，5分钟左右就能做完，帮我做成视频":          0,
		"孩子拿起来做五分钟到十分钟就做完了，拍成口播":             0,
		"每天5-10分钟完成，艾宾浩斯抗遗忘":                 0,
		"做一个30秒的剧情短片，二十二点五瓦快充，三十分钟充满百分之八十电量": 30,
		"敷15分钟就能见效，拍一条15秒的广告":                15,
		"开车20分钟就到的农家乐，拍一条探店视频":               0,
		"离地铁站5分钟，做个租房视频":                     0,
		"他等了十分钟公交车，拍成短剧":                     0,
		"3分钟后他回来了，拍成视频":                      0,
		"一节课45分钟，孩子听不进去，拍一条口播":               0,
		"不要3分钟，30秒就行":                        30,
		"用 Seedance 2.0 mini 做，时长15秒":        15,
		"时长：{15/30/60秒}，按模板来":                0,
		"每句停约0.45秒，做一条30秒的口播":                30,
		"每10—15分钟提示一次，做个数字人口播":               0,
		"我想要个大概3分钟左右那种有反转的":                  180,
		"做个30秒的视频看看，我想要两分钟的":                 120,
		"先出一个30秒的看看，后面做到3分钟":                 180,
		"一集5分钟":        300,
		"3min的短剧":      180,
		"可以做3分钟吗":      180,
		"做个5分钟的开箱视频":   300,
		"生成3分钟，前面要有悬念": 180,
	} {
		if got := FilmSeconds(q); got != want {
			t.Errorf("%s: %d, want %d", q, got, want)
		}
	}
}

func TestTheLengthOfAScriptIsItsOwnTimeline(t *testing.T) {
	table := "时间\t画面\t旁白\n0-5s\t课堂上，孩子点头听懂；考试时又做错\t题目听懂了，下次照样错\n5-10s\t爷爷陪着写作业，看着题目摇头\t爷爷不会辅导，爸妈顾不上\n" +
		"10-19s\t屏幕弹出时间轴，每天10题，5-10分钟完成\t每天只有10题，轻松不疲惫\n19-28s\t孩子拿着试卷，笑容自信\t坚持巩固，稳步提分，孩子越来越自信"
	steps := "人物：女主，二十五岁，白衬衫，扎低马尾，手里拿着一杯热咖啡，神情有点疲惫；场景：清晨的办公室，窗外有薄雾，桌上堆着文件，电脑屏幕还亮着。\n"
	story := strings.Repeat("外卖员在雨夜救了一个小女孩，后来发现她是失散多年的妹妹，", 5)
	for name, c := range map[string]struct {
		q       string
		seconds int
		film    bool
	}{
		"times in its rows":      {table, 28, false},
		"steps a second apart":   {steps + "0-3秒：推门进来，停约0.75秒\n4-8秒：坐下，喝一口咖啡\n9-15秒：看向窗外，外面等了30分钟的车来了", 15, false},
		"the second part alone":  {steps + "30-35秒：推门进来\n35-48秒：坐下\n48-60秒：看向窗外", 30, false},
		"one minute":             {steps + "0-20秒：推门进来\n20-40秒：坐下\n40-75秒：看向窗外", 75, true},
		"part of a longer one":   {steps + "全程4分钟，这是第一条30秒\n0-10秒：推门进来\n10-30秒：坐下", 240, true},
		"a long story":           {story + "大概三分钟", 180, true},
		"a row of its own above": {"3分钟\n" + story, 180, true},
		"a row of its own below": {story + "\n时间：3分钟", 180, true},
		"beside the frame":       {story + "\n竖屏 9:16 3分钟", 180, true},
		"needs so long":          {story + "\n需要90秒", 90, true},
		"a charger needs it":     {story + "\n充满电只需要30分钟", 0, false},
		"a long story, in all":   {story + "整个下来要三分钟的样子，要有反转", 180, true},
		"what the story tells":   {story + "她在雨里站了三十分钟，手都冻红了", 0, false},
	} {
		if got := FilmSeconds(c.q); got != c.seconds || WantsFilm(c.q, 45) != c.film {
			t.Errorf("%s: %d %v, want %d %v", name, got, WantsFilm(c.q, 45), c.seconds, c.film)
		}
	}
}
