package core

import (
	"strings"
	"testing"
)

// A script that nothing announces begins the way one speaks to those who watch.
func TestAScriptIsKnownByItsHail(t *testing.T) {
	const tail = "瞧…这就是地道的高山云雾茶，雪水冲泡，满口生香。家乡好茶，越品越有滋味。"
	const alone = "姐妹们，换季别再乱擦脸了！这款洗脸巾加厚珍珠纹，干湿两用不掉毛，一抽一张干干净净，全家老小都能用，喜欢的点小黄车带回家。"
	for q, want := range map[string]string{
		"两位美女提着篮子采茶，然后回到茶桌品茶，" + tail: tail, alone: alone, "做一条开业视频，\n家人们，我们家的火锅店今天开业啦，全场八折，快来尝尝": "家人们，我们家的火锅店今天开业啦，全场八折，快来尝尝",
		"把视频里的开头改成，哇，咱们县城还有这么大的茶园啊":                    "哇，咱们县城还有这么大的茶园啊",
		"家人们，刚才出锅的酱牛肉，热乎乎的，一斤只要三十八，今天下单还送一份卤汁，赶紧来店里尝尝": "家人们，刚才出锅的酱牛肉，热乎乎的，一斤只要三十八，今天下单还送一份卤汁，赶紧来店里尝尝",
		alone + "\n把视频里的女主换成图片1，说上面这段":                 alone,
		// said to us, or on the film
		"大家好，我想让视频里的女主换成图片1，背景换成海边，整体要高级一点，你帮我弄一下": "", "你好，刚才那个视频背景不对，重新做一个，要在厨房里面拍，人物也要年轻一点的那种感觉": "",
		"大家好，我是做茶叶生意的，想了解一下你们这个软件怎么收费的呢": "", "哇，太好看了，就这样生成吧": "", "哇，太漂亮了，这个效果我很喜欢，非常棒": "", "你好，我要做一个4分钟的视频分30秒一段来完成": "",
		"做一条直播的视频，家人们，氛围要热闹一些，灯光要亮一点": "", "姐妹们，帮我看看": "", "这个视频我来回看了三遍，哇，真的太厉害了，我朋友都说好看": "",
	} {
		got := ""
		for _, line := range ReadLines(q).Lines {
			got += line.Words
		}
		if got != want {
			t.Errorf("%s\n  got %q", q, got)
		}
	}
	if got := AsGiven("回到茶桌品茶，镜头推近，" + tail); got != "回到茶桌品茶，镜头推近，台词：“"+tail+"”" {
		t.Error(got)
	}
	if got := ReadLines(strings.Repeat("【声音】语速中等偏慢，像厂长面对面说话。\n", 40) + "\n大家好，我是老王，做辣椒酱做了十几年。"); len(got.Lines) != 0 {
		t.Error("a whole document is told by its rows:", got.Lines)
	}
}

// A line that a plan only begins, behind another one, is told whole there, and the
// card shows all of it.
func TestALineBegunBehindAnotherIsToldWhole(t *testing.T) {
	const q = "两位美女采茶，然后回到茶桌品茶，瞧…这就是地道的高山云雾茶，雪水冲泡，满口生香。家乡好茶，鲜爽耐泡，越品越有滋味。"
	const prompt = "镜头1：黄裙女士在茶垄边开口说：“瞧，这就是地道的高山云雾茶。”\n镜头2：紫裙女士端起茶杯，看向镜头说：“雪水冲泡，满口生香，家乡好茶。”"
	reply := "好的。\n```plan\n" + string(Data(map[string]any{"kind": "video", "duration": 15, "prompt": prompt, "shots": []any{
		map[string]any{"time": "0-7秒", "scene": "黄裙女士在茶垄边", "line": "瞧，这就是地道的高山云雾茶。", "onCamera": "黄裙女士"}, map[string]any{"time": "7-15秒", "scene": "紫裙女士端起茶杯", "line": "雪水冲泡，满口生香，家乡好茶。", "onCamera": "紫裙女士"},
	}})) + "\n```"
	w := planWork(Job{ID: "a", Result: PrepareAgentVideoPlan(reply, q, nil)})
	const whole = "雪水冲泡，满口生香。家乡好茶，鲜爽耐泡，越品越有滋味。"
	if !strings.Contains(w.Prompt, "看向镜头说：“"+whole+"”") || strings.Count(w.Prompt, "家乡好茶") != 1 || !strings.Contains(w.Prompt, "“瞧，这就是地道的高山云雾茶。”") {
		t.Error(w.Prompt)
	}
	if len(w.Rows) != 2 || w.Rows[1].Line != whole || w.Rows[0].Line != "瞧，这就是地道的高山云雾茶。" {
		t.Error(w.Rows)
	}
}
