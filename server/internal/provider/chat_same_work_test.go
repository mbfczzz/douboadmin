package provider

import (
	"strings"
	"testing"
)

// The Agent goes on with what was talked of, however few words that takes.

// sees: a turn is shown something said before it.
func (d *drama) sees(q, said string, assets ...string) bool {
	j := projectTurn(d.t.Context(), d, d.reelAsk(q, assets...), true)
	body := map[string]any{"messages": []any{map[string]any{"role": "user", "content": j.Input.Prompt}}}
	if err := chatHistory(d.t.Context(), d, j, body, nil); err != nil {
		d.t.Fatal(err)
	}
	for _, m := range body["messages"].([]any)[1:] {
		if m, ok := m.(map[string]string); ok && strings.Contains(m["content"], said) {
			return true
		}
	}
	return false
}

func milkTea(prompt string) string {
	return "好的。\n" + strings.Replace(memoryPlan(prompt), "猫吃粮", "奶茶广告", 1)
}

const teaPrompt = "@图片1 的奶茶在木桌上，镜头缓缓推近，店员微笑递出。"

func teaPlanned(t *testing.T) *drama {
	d := filmProjectOf(t)
	d.save(d.reelAsk("给茶小姐做一条奶茶广告，竖屏，不要字幕", "oldpic"), milkTea(teaPrompt))
	return d
}

func TestAPhotoAskedForGoesOnWithTheTalk(t *testing.T) {
	for _, q := range []string{"用这张", "这张", "这是我", "好了", "传好了", "照片来了", "就是她", "人物用这张", "这个可以吗", "换成她", "这张图片是主讲人", "分析这张图片", "看看这张行不行", "门店照片", "这是我们店", "用这个产品", "用这张图做一条视频", "帮我用这张照片做一条滑雪视频", "设计一张海报", ""} {
		d := filmProjectOf(t)
		d.save(d.reelAsk("我是做美业运营的，想给茶小姐门店做一条宣传视频"), "可以的。请上传一张主讲人的正脸照，我马上出方案。")
		if !d.sees(q, "茶小姐", "actor") {
			t.Errorf("%q forgot what the photo was for", q)
		}
	}
}

func TestARevisionInAnyWordsRemembersTheTalk(t *testing.T) {
	d := teaPlanned(t)
	for _, q := range []string{"台词短一点", "太长了", "节奏快一点", "背景换到海边", "加一句台词：欢迎光临", "字幕大一点", "再活泼一些", "声音温柔点", "人物年轻一些", "镜头拉远", "不要这么广告", "换成480p", "10秒就行", "结尾加上地址", "可以", "出方案"} {
		if !d.sees(q, "茶小姐") {
			t.Errorf("%q forgot the work it is about", q)
		}
	}
	for _, q := range []string{"重新开始", "换个主题", "忘掉之前的，做一条滑雪视频"} {
		if d.sees(q, "茶小姐") {
			t.Errorf("%q is of another work", q)
		}
	}
}

func TestAPictureForThePlanAtHand(t *testing.T) {
	for _, q := range []string{"手机上显示这个活动套餐", "加上这个logo", "用这个杯子", "人物换成她", "背景用这张", "这张图片是主讲人", "参考这张图的色调", "结尾放这张", "把这个产品放桌上", "这个也加进去", "用这张图重新做一版"} {
		d := teaPlanned(t)
		answer := markedPlan(t.Context(), d, d.reelAsk(q, "actor"), milkTea("@图片1 的奶茶在木桌上，旁边是@图片2，镜头缓缓推近，店员微笑递出。"))
		if !planBlock.MatchString(answer) || !strings.Contains(answer, "@图片1") || !strings.Contains(answer, "@图片2") || !strings.Contains(answer, "【画面文字限制】") {
			t.Errorf("%q: %s", q, answer)
		}
		if !d.sees(q, "茶小姐", "actor") {
			t.Errorf("%q forgot the work it is about", q)
		}
	}
	// A work of its own uses what it brings, not the last one's picture.
	d := teaPlanned(t)
	answer := markedPlan(t.Context(), d, d.reelAsk("用这张图做一条咖啡广告", "actor"), milkTea("@图片1 的奶茶旁边是@图片2。"))
	if planBlock.MatchString(answer) || !strings.Contains(answer, "接下来：只用@图片2，重新出方案｜两张图都用上") || d.sees("用这张图做一条咖啡广告", "茶小姐", "actor") {
		t.Error(answer)
	}
}

func TestAVideoForThePlanAtHand(t *testing.T) {
	for q, goesOn := range map[string]bool{"参考这个视频的运镜": true, "节奏按这个视频来": true, "用这个视频做开头": true, "分析这个视频": true, "复刻这个视频": false, "把这个视频的女主换成图片2": false} {
		if d := teaPlanned(t); d.sees(q, "茶小姐", "source") != goesOn {
			t.Errorf("%q: goes on %v", q, !goesOn)
		}
	}
	d := teaPlanned(t)
	answer := markedPlan(t.Context(), d, d.reelAsk("运镜改成这个视频的", "source"), milkTea("参考@视频2的运镜，"+teaPrompt))
	if !planBlock.MatchString(answer) || !strings.Contains(answer, "@视频2") {
		t.Error(answer)
	}
}

// A picture the model left out of a revision is put back, unless the user
// takes something out.
func TestARevisionKeepsItsPictures(t *testing.T) {
	bare := milkTea("奶茶在木桌上，镜头缓缓推近，店员微笑递出，节奏更快。")
	for _, q := range []string{"节奏快一点", "继续，台词短一点", "改成10秒"} {
		if answer := markedPlan(t.Context(), teaPlanned(t), teaPlanned(t).reelAsk(q), bare); !strings.Contains(answer, "@图片1") {
			t.Errorf("%q: %s", q, answer)
		}
	}
	if answer := markedPlan(t.Context(), teaPlanned(t), teaPlanned(t).reelAsk("把产品去掉，只拍店员"), bare); strings.Contains(answer, "@图片1") || !planBlock.MatchString(answer) {
		t.Error(answer)
	}
}
