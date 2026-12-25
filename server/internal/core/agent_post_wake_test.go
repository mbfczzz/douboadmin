package core

import "testing"

// The moves are asked for in many ways: each has to wake 后期, and be told of
// its rules, or the Agent answers that it can only generate.
func TestTheMovesWakeThePost(t *testing.T) {
	for _, q := range []string{
		"倒放一下", "做个倒放", "来个镜像效果", "视频转正一下", "画面向左转90度", "把冷场的地方剪掉", "把这个视频倒着放", "做个镜像", "左右翻转一下", "画面左右颠倒了，翻过来", "旋转90度", "视频拍歪了，转正", "向左转90度",
		"加个转场", "两段之间用叠化", "用滑动转场拼起来", "片头淡入片尾淡出", "结尾渐隐", "开头渐显", "节奏紧凑一点", "把气口剪掉",
		"把停顿都去掉", "中间冷场太久了", "降噪", "有电流声，去掉", "底噪太大", "加个花字：限时5折", "把卖点打在画面上", "加上价格文字",
		"第3秒加文字“新品上市”", "加一句引导语：点击下方链接",
		"看完这条视频，帮我精修成可以直接发布的成片", "精修一下", "帮我包装一下", "看完这条视频，把重点用几处花字打在画面上",
	} {
		if !AsksPost(q) || !PostOnly(q) {
			t.Errorf("%s: asks %v, only %v", q, AsksPost(q), PostOnly(q))
		}
		if (PostTools{Tight: true, Clean: true}).MoveRules(q) == "" {
			t.Errorf("%s: its rules are not told", q)
		}
	}
	for _, q := range []string{
		"生成一条女孩在镜子前旋转跳舞的视频", "帮我写一个节奏紧凑的脚本", "做一张带价格的海报", "生成一条奶茶广告，突出卖点", "写一段产品卖点文案",
		"主角转身向左走", "做一个滑动滑板的视频", "产品的卖点有哪些", "人物在花丛中旋转", "产品包装好看一点", "精修图片", "镜头旋转180度环绕人物",
		"讲一个实习生转正的故事", "做一个镜像世界的短片", "主持人冷场的搞笑段子", "写一段打价格战的剧情", "她向左转90度看向窗外", "拍一条花字风格的广告",
	} {
		if PostOnly(q) {
			t.Errorf("%s: taken for 后期", q)
		}
	}
}
