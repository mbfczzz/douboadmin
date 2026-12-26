package core

import (
	"strings"
	"testing"
)

// 第二个视频 is the second of the list the Agent is shown: the user's own, then
// those made here. A drama's parts are not counted so.
func TestAVideoByItsPlaceInTheList(t *testing.T) {
	r := &Reel{Videos: []ReelVideo{{Name: "视频1", Asset: "own"}, {Name: "成片1", Asset: "m1"}, {Name: "成片2", Asset: "m2"}}}
	for q, want := range map[string]string{
		"第一个视频讲了什么": "视频1", "第二个视频讲了什么": "成片1", "第 3 条视频怎么样": "成片2", "第二个视频和视频1接起来": "视频1 成片1",
		"第四个视频讲了什么": "成片2", "分析一下视频": "成片2", "她说：“第一个视频好看”，你看看": "成片2", // none such, or none told: the newest
	} {
		if got := strings.Join(r.Watched(q, 3), " "); got != want {
			t.Errorf("%s: %q, not %q", q, got, want)
		}
	}
	tapped := &Reel{About: ReelTapped, Videos: append([]ReelVideo{{Name: ReelTapped, Asset: "old"}}, r.Videos...)}
	if got := strings.Join(tapped.Watched("和第一个视频比怎么样", 3), " "); got != "视频1" {
		t.Error("the one tapped is not of the list:", got)
	}
	if got := strings.Join(testReel(allTools).Watched("第一个视频怎么样", 3), " "); got != "成片3" {
		t.Error("a drama's parts are told as 第1段:", got)
	}
}

// The words of a video, and what is in it, take having seen it.
func TestWhatIsInAVideoTakesSeeingIt(t *testing.T) {
	for q, of := range map[string]bool{"提取视频文案": true, "把视频里的字幕发我": true, "视频里的人穿什么衣服": true, "视频用的什么音乐": true, "视频讲的啥": true, "视频脚本发我": true,
		"优化这个视频脚本": false, "视频文案怎么写": false} {
		if got := AsksOfVideo(q) && AsksToSee(q); got != of {
			t.Errorf("%s: %v", q, got)
		}
	}
}

// What came out wrong is seen in the video; what the app did is not, nor what
// is asked of the next one.
func TestAComplaintTakesSeeingTheVideo(t *testing.T) {
	for q, see := range map[string]bool{
		"视频后半段为什么多了一个女性": true, "视频里的人不像我": true, "这个视频的字幕怎么是乱码": true, "生成的视频没有声音": true, "视频里人物没换过来": true,
		"这个视频怎么样": true, "视频里手指多了一根": true, "分析一下视频": true, "视频讲的啥": true, "视频里的人穿什么衣服": true, "成片有没有问题": true,
		"视频为什么生成失败": false, "视频为什么这么贵": false, "视频怎么还没好": false, "视频怎么下载": false, "视频要15秒": false, "视频报错了": false,
		"上边生成视频，不要字幕，只要口播不读错字，不穿帮": false, "生成视频后不带水杯，口播不读错字": false, "这个图片没换过来": false, "台词为啥改了": false,
		"全部一样再生成一遍视频，只把那句改成我为什么没去呢": false, "看看视频提示词有没有问题": false, "再做一条视频，看看效果": false,
		"分析一下短视频行业": false, "看看这个视频号怎么样": false, "帮我分析一下同行的视频": false, "视频拍摄技巧分析一下": false,
	} {
		if got := AsksToLook(q); got != see {
			t.Errorf("%s: %v", q, got)
		}
	}
}
