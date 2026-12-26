package core

import "testing"

func TestAVideoAskedForAgain(t *testing.T) {
	for _, q := range []string{"继续读取", "视频2 再加载一次", "稍后再试一次读取视频2", "重新读一下视频", "再分析一下这个视频", "再看一遍", "重新识别"} {
		if !AsksAgain(q) || !AsksContent(q) {
			t.Error(q)
		}
	}
	for _, q := range []string{"台词呢？", "视频里说了什么", "原视频的内容是什么", "把原话写出来"} {
		if AsksAgain(q) || !AsksContent(q) {
			t.Error(q)
		}
	}
	for _, q := range []string{"再来一次", "背景换成海边", "不要字幕", "时长改成20秒", "重新生成", "女主说：“再看一遍”"} {
		if AsksAgain(q) || q != "女主说：“再看一遍”" && AsksContent(q) {
			t.Error(q)
		}
	}
}

// What a video says or shows is asked for, or needed for what is asked.
func TestWhatAVideoShowsIsAskedFor(t *testing.T) {
	for _, q := range []string{
		// Its words, written out.
		"提取视频文案", "把视频文案发我", "视频里的字幕发我", "扒一下这个视频的文案", "提取文案", "把视频里的话整理出来", "视频的口播给我理出来", "台词输出一下，我看一下", "上边视频口播内容生成一下",
		// What is in it.
		"视频里的人穿什么衣服", "视频里有几个人", "视频用的什么音乐", "视频里的背景是哪里", "这个片子讲了什么", "视频的内容是什么", "分析一下视频", "拆解这个视频", "视频内容分析一下",
		"帮我看看视频", "你看一下这个视频", "视频讲的啥", "视频脚本发我", "点评一下这个视频",
		// Something is to be as it is there.
		"按视频里的台词来", "参考视频的运镜", "跟视频一样的风格", "照视频里的动作来", "照这个视频的节奏剪", "帮我写一个跟视频差不多的文案", "照着视频拍一条", "台词为啥改了，让你用视频里面的台词", "保留原片台词内容",
	} {
		if !AsksContent(q) {
			t.Error("asks for what the video has:", q)
		}
	}
	for _, q := range []string{
		// Of the work that is planned, or of none.
		"视频里加入一点剧情，不要老是出现照镜子的画面", "视频画面再亮一点", "视频镜头多一点", "视频要15秒", "视频做的更精致一些", "口播和视频要同步", "口播多一点",
		"所有的口播都是由视频中的人物说的", "视频分镜都要加入口播", "把我发的照片做成视频", "用这张照片生成视频", "做一条视频内容是卖货的", "生成15秒视频", "文案不要改", "按这个口播文案走", "视频号怎么发", "短视频文案怎么写才吸引人",
		// Videos in general, and other people's.
		"分析一下短视频行业", "视频拍摄技巧分析一下", "参考抖音爆款视频写一个脚本", "帮我分析一下同行的视频", "看看这个视频号怎么样", "根据视频平台的规则写文案", "视频文案给我写一个",
		// A script of the user's own.
		"女 判断一个人听承诺还是看行动？\n男 看行动\n女 说得再好也不算吗？\n男 别听他说了什么，要看他做了什么",
	} {
		if AsksContent(q) {
			t.Error("asks nothing of a video there is:", q)
		}
	}
}

// AsksOfAFile: the user speaks of a video they have, or think to have, sent.
func TestAVideoFileIsSpokenOf(t *testing.T) {
	for _, q := range []string{"分析一下视频", "拆解这个视频", "提取视频文案", "复刻这个视频", "换视频中的脸", "把视频里的人换成图片1", "我发的视频你看了吗", "把原视频的背景换成海边", "这个视频讲了什么",
		"视频讲的啥", "帮我看看视频", "按这个视频再拍一条", "视频里的人穿什么衣服", "我上传的那个视频呢"} {
		if !AsksOfAFile(q) {
			t.Error("of a file:", q)
		}
	}
	for _, q := range []string{
		"做一条咖啡广告视频", "做一条视频内容是卖货的", "帮我做个同款视频", "生成15秒视频", "视频里加入一点剧情", "视频要竖屏", "视频怎么拍好看", "帮我换脸", "台词呢？",
		"复刻这个视频 https://v.douyin.com/x/", "写一个视频脚本", "视频里的人换成图片1的提示词怎么写", "把我上传的图片做成视频", "视频要多少积分", "用我发的照片做一条视频", "照片做成视频",
	} {
		if AsksOfAFile(q) {
			t.Error("of no file:", q)
		}
	}
}
