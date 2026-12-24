package core

import "testing"

// What is asked about, talked of, or said of something else is not the next
// part of a video: nothing is watched or cut for it. What does ask for the
// next part still does, however it is put.
func TestTalkIsNotGoingOn(t *testing.T) {
	for _, q := range []string{
		"接下来讲讲怎么发布", "接着讲一下怎么充值", "继续讲讲这个功能", "接着给我讲讲怎么用", "继续上一个话题", // talk
		"接下来做什么", "接下来拍什么好", "下一步怎么做", "下一个视频做什么内容好", "怎么延长视频", "为什么下一段还没出来", // asking what or how
		"下一个视频还要扣积分吗", "下个视频用什么模型好", "上一条视频的尾帧能下载吗", "这个视频太短了能退款吗", "接着拍下一段要多少积分？", // the app and its points
		"下一个视频我想做美食探店", "下一个视频我要拍一个开箱", "再来一段不一样的", "再加一段话", "继续拍照", "接着做个标题", "接着做个封面，要红色的", // another thing
	} {
		for _, made := range []bool{false, true} {
			if GoesOn(q, made) {
				t.Errorf("%q (just made: %v) was taken for the next part", q, made)
			}
		}
	}
	// Right after a video: what is too short, or to be longer, is the video only when nothing else is named.
	for q, want := range map[string]bool{
		"视频太短了，再长一点": true, "太短了": true, "这条再长一点": true, "时长不够长": false, // 时长 is a setting to change
		"头发再长一点": false, "裙子再长一点": false, "文案太短了": false, "指甲太短了": false, "然后她笑得再开心一点": false, "然后他走得再慢一些": false,
		"接下来女主发现了真相": true, "然后她转身离开": true,
	} {
		if got := GoesOn(q, true); got != want {
			t.Errorf("%q right after a video: goes on %v, want %v", q, got, want)
		}
	}
	for _, q := range []string{
		"接着拍", "能接着拍下一段吗", "可以继续拍第二段吗？", "接着拍，用便宜点的模型", "接着讲后面的故事", "接着讲讲后面的剧情",
		"接着拍图书馆里的一幕", "下一个视频我想拍他们在咖啡馆见面", "再来一段", "下一段", "续拍", "接着拍，她走进图书馆",
	} {
		if !GoesOn(q, true) {
			t.Errorf("%q no longer goes on", q)
		}
	}
}

// A question about the app is answered without watching the video; one about
// what is in the picture is watched, whatever other word it has. Praise asks
// nothing.
func TestTheVideoIsWatchedOnlyForWhatIsInIt(t *testing.T) {
	for q, service := range map[string]bool{
		"视频如何保存": true, "生成的视频在哪里看": true, "视频是不是会过期": true, "这条视频如何删除": true, "视频怎么还没好，是不是卡住了": true,
		"这个视频有没有版权问题": true, "我的视频哪里去了": true, "视频如何下载": true, "第2段怎么下载": true,
		"视频里模型的手有没有变形": false, "视频里下载按钮那里有没有穿帮": false, "看看这条视频有没有问题": false, "帮我检查一下下载的这条视频": false, "这条视频节奏怎么样": false,
	} {
		if got := AsksOfService(q); got != service {
			t.Errorf("%q is of the app: %v, want %v", q, got, service)
		}
	}
	for q, see := range map[string]bool{
		"这个内容不错": false, "视频没问题": false, "挺好的，谢谢": false, "很好看，喜欢": false,
		"不错，哪里还能再改改？": true, "内容讲了什么": true, "看看有没有问题": true, "这条视频节奏怎么样": true, "不错，但结尾有点拖沓，剪短一点": true,
	} {
		if got := AsksToSee(q); got != see {
			t.Errorf("%q takes having watched it: %v, want %v", q, got, see)
		}
	}
}
