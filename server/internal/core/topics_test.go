package core

import (
	"slices"
	"strings"
	"testing"
)

// What a wish is on may come first with a stop, and "可以的话" says nothing.
func TestTopicsFirst(t *testing.T) {
	for _, row := range strings.Split(strings.TrimSpace(`
男主的话，戴个墨镜 / 男主戴个墨镜
男主的话戴个墨镜，女主呢衣服不变 / 男主戴个墨镜，女主衣服不变
男主的话不用换 / 男主不用换
男主那边不用换了 / 男主不用换了
女主的话，换成@图片1 / 女主换成@图片1
女主的话，改成“再见” / 女主的话改成“再见”
女主的话改短一点，女主的话不变 / 女主的话改短一点，女主的话不变
女主的话换个说法，女主的话保留 / 女主的话换个说法，女主的话保留
背景的话，换成海边，衣服的话不要变 / 背景换成海边，衣服不要变
背景呢换成海边 / 背景换成海边
背景的话，灯光亮一点 / 背景的话，灯光亮一点
旁白的话不要了，音乐嘛，换成欢快的 / 旁白不要了，音乐换成欢快的
图片2的话用在手里 / 图片2用在手里
可以的话加点音乐 / 加点音乐
如果可以的话，背景换成海边 / 背景换成海边
如果可以，背景换成海边 / 背景换成海边
女主穿呢子大衣，外套呢绒材质 / 女主穿呢子大衣，外套呢绒材质
镜头那边的人去掉 / 镜头那边的人去掉
背景换成什么好呢 / 背景换成什么好呢
女主呢 / 女主呢
女主的话再开心一点，产品的话离镜头近一点 / 女主再开心一点，产品离镜头近一点
博主的话改成“再见”，博主的话戴墨镜 / 博主的话改成“再见”，博主戴墨镜
不行的话换一个，太亮的话调暗一点 / 不行的话换一个，太亮的话调暗一点
但是衣服不变，不过背景换成海边 / 衣服不变，背景换成海边
脸不过曝，不过分 / 脸不过曝，不过分
旁白：喜欢的话点个赞 / 旁白：喜欢的话点个赞
旁白：今天的话，带大家看看海边 / 旁白：今天的话，带大家看看海边
戴墨镜。背景的话，换成海边 / 戴墨镜。背景换成海边
旁白：宝宝们，可以的话点个赞 / 旁白：宝宝们，可以的话点个赞
女主说：“可以的话，再来一次” / 女主说：“可以的话，再来一次”
`), "\n") {
		if asked, want, _ := strings.Cut(row, " / "); topical(asked) != want {
			t.Errorf("%s: %s, want %s", asked, topical(asked), want)
		}
	}
}

// By every route the wish is on that one, and nothing else is left of it.
func TestTopicsReachThePrompt(t *testing.T) {
	for route, texts := range swapRoutes(t, "背景的话，换成海边，可以的话镜头慢一点") {
		if route == "released" { // the note goes after the prompt
			continue
		}
		for _, text := range texts {
			if asks := asksFor(text); !slices.Equal(asks, []string{"背景换成海边", "镜头慢一点"}) {
				t.Error(route, asks)
			}
		}
	}
	wishTurns(t, `
女主1 男主2|背景换成海边|男主的话，戴个墨镜|背景换成海边，男主戴个墨镜
女主1 男主2|两个人都戴墨镜|女主的话就不戴了|男主戴墨镜
女主1|背景换成海边|背景的话还是雪山吧|背景换成雪山`)
}
