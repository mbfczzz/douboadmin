package core

import (
	"strings"
	"testing"
)

// madeSwap is a project whose last work put 图片1 into 视频1, on a card that can
// open on 复刻模式.
func madeSwap(submitted bool) AgentMemory {
	names := map[string]string{"v": "视频1", "p": "图片1"}
	var m AgentMemory
	const q = "把@视频1里的女主换成@图片1"
	m.Observe(Job{ID: "a", Input: JobInput{Kind: "chat", Purpose: "agent", Prompt: q, Assets: []string{"v", "p"}}, Result: aSwap(m, q, "")}, names)
	if submitted {
		m.Observe(Job{ID: "b", Input: JobInput{Kind: "video", Mode: "omni_ref", Prompt: m.Active().Prompt, Assets: []string{"v", "p"}}}, names)
	}
	return m.OnRecasts(swapCards).OnCard(true)
}

// Once more is an edit of the same original, in whatever words. Anything else
// after a work was made may be of a new one, and is read as it always was.
func TestASwapOnceMore(t *testing.T) {
	again := strings.Fields("再来一版 再来一次 重新生成 重新生成一版 重做 重新做一版 重来 重拍 再试一次 重新出方案 按原来的方案重新生成 照着这个方案再生成一次 多生成几个 同样的再来一个 给我再做一个一模一样的 重新换脸 " +
		"不满意，重新生成 不像，重做 脸不像，再来一版 换脸失败了，重新生成 脸没换成功，重新生成一次 效果不好，再做一版 换成480p 换成480p再来一版 用720p再做一个 重新生成，要自然一点 再来一版，动作精细一点 再来一版，其他不变 " +
		"再给我一版 再整一个 你再试一下 重新来过 同一个再出一条 再来一版吧，谢谢 清晰度换成1080p 嗯，重新生成吧 ok再来一版 把这个视频重新生成一遍 再换一遍人 照这个再来 手变形了，再生成一次 " +
		"用复刻模式再来一版 还是复刻吧 换成@图片2 用@图片2再做一版 再用@图片2出一条一样的 同样的视频，换@图片2来")
	other := strings.Fields("让@图片1里的女生在海边跳舞 只用@图片1，做一条海边跳舞的视频 再来一条，这次让她在海边跳舞 再用@图片1做一条，海边跳舞 不参考原片，做一条她在海边跳舞的视频 换个视频，@图片1在海边跳舞 接着拍下一段，她走到海边跑步 " +
		"我想做另一个视频 换下一个视频 再做一条新的 做个封面 生成一张海报 重新做一个封面 截一张封面 换个人再来一版 再来一个人 再来一版，背景换成海边 再来一个男生的 让她穿@图片2的衣服 " +
		"再润色一下 再长一点 横屏再来一版 时长8秒再来一次 换一个视频做 换个视频 再加一个 再加一个镜头 重新上传 做个新视频 开始吧 出来了吗 再来一版，换成夜晚 重新生成一段新的剧情 去掉水印再来一次 剪到5秒再来一版 帮我写个标题 这个视频多长 给我封面图 用图片1拍个广告 再拍一条卖口红的 把声音换成女声再来一版 " +
		"怎么下载 保存到相册 不错，就要这个 谢谢 继续 好的 就这样 有点模糊 去掉水印 调一下颜色 转场自然一点 嘴型对不上 怎么还没好 下一步做什么")
	for want, said := range map[bool][]string{true: again, false: other} {
		for _, q := range said {
			for _, submitted := range []bool{false, true} {
				m := madeSwap(submitted)
				if m.onceMore(m.withoutMiss(q)) != want {
					t.Errorf("%q asks for the swap again: %v", q, !want)
				}
				if m.Wish.opens = false; m.onceMore(q) {
					t.Errorf("%q: any other card is answered as before", q)
				}
			}
			if marked := AgentEditing(madeSwap(true).EditTurn(q, q, []string{"编辑"}, []string{"视频1"}, 1)); want && !marked || marked && !want && !strings.Contains(q, "换") {
				t.Errorf("%q after a work was made is an edit: %v", q, marked)
			}
		}
	}
	if (AgentMemory{}).OnCard(true).onceMore("再来一版") {
		t.Error("there is no swap to make again")
	}
	told := madeSwap(true)
	if told.Wish.Other = true; told.onceMore("再来一版") || !told.onceMore("用复刻模式再来一版") {
		t.Error("in the way that was named")
	}
	told = madeSwap(true)
	if told.WithoutVideo = true; told.onceMore("再来一版") {
		t.Error("the original is not to be used any more")
	}
	told = madeSwap(true) // from the photo and a storyboard, without the original
	if told.Confirmed.Prompt = "【主体】将女主主体替换为@图片1中的人物。人脸必须优先替换，不能只换衣服。\n镜头1，0-4秒女主走进咖啡店。"; len(told.lastCast()) == 0 || told.onceMore("再来一版") {
		t.Error("it has no original to be edited again")
	}
}

// The number that the server puts behind the original goes, for wishes to be as
// it is; the user's own digits stay, and so does the name of another video.
func TestTheNumberBehindTheOriginal(t *testing.T) {
	for q, want := range map[string]string{
		"背景跟原片视频1一样就行": "背景跟原片一样就行", "背景和原视频1一致": "背景和原视频一致", "保留原视频1的声音": "保留原视频的声音", "动作照原视频1": "动作照原视频", "背景用原片视频1，换成480p": "背景用原片，换成480p",
		"原片2个路人去掉": "", "原片1个路人去掉": "", "保留原片100%的动作": "", "原片1号楼的背景换成海边": "", "原视频1分20秒的台词改成你好": "", "保留原片1楼的招牌": "", "原片1比1还原": "", "背景和原视频2一样": "", "原片视频1和视频2都要": "",
	} {
		if want == "" {
			want = q
		}
		if got := unnumbered(q, "@视频1"); got != want {
			t.Errorf("%q: %q", q, got)
		}
	}
	if got := aSwap(AgentMemory{}, "女主换成@图片1，原片2个路人去掉", ""); !strings.Contains(got, "原片2个路人去掉") {
		t.Error(got)
	}
}

// Only a wish to keep the original's sound leaves a swap an edit. The sound can
// go, or be made another, in 参考模式 alone.
func TestTheOriginalsOwnSound(t *testing.T) {
	m := madeSwap(false)
	for _, q := range []string{"要原声", "保留原声", "声音还是原视频的声音", "老板娘说话还是原声", "原声即可", "原声不要动", "声音就用原视频的声音吧"} {
		if m.excludesVideoEdit("把女主换成@图片1，" + q) {
			t.Errorf("%q keeps the sound", q)
		}
	}
	for _, q := range []string{"原声消除", "消掉原声", "屏蔽原声", "原声拿掉", "把原声抹掉", "原声消音", "去原声", "取消原声", "原声弄没", "原声全部清除", "原声我来重新录", "原声小一点", "原声大一点", "原声加速", "原视频的声音拿掉", "不要原声"} {
		if !m.excludesVideoEdit("把女主换成@图片1，" + q) {
			t.Errorf("%q does not keep the sound", q)
		}
	}
}
