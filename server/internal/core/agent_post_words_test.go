package core

import (
	"strings"
	"testing"
)

// What people say of a video that is there: its sound, a stretch of it by the
// second, words on its picture, how it plays.
func TestEverydayWordsForPost(t *testing.T) {
	for _, q := range strings.Split("把音量调大一点|音量小一点|把视频音量调到50%|视频音量太小了|把背景音去掉|背景音太大了|背景音小一点|把音乐去掉|音乐太大声了|把歌换掉|换首歌|把视频里的声音关掉|把视频静音|"+
		"把中间的停顿去掉|把第5秒到第8秒去掉|删掉第5秒到第8秒|从第5秒开始|保留前10秒|保留第3秒到第8秒|只要前10秒|去掉最后2秒|删掉开头|把开头删了|把第2个镜头去掉|删掉第3段|缩短到10秒|把视频缩短一点|"+
		"把视频拼起来|把这几条接在一起|把这两段合一起|按顺序连起来|合并视频|加个转场|片尾加二维码|加速1.5倍|快进|慢一点播放|改成9:16|裁成方形|把视频倒放|"+
		"加logo|右上角加个文字|右上角一直显示店名|加几个字|写上「夏日特惠」|加上文字「夏日特惠」|视频上加几个字|中间打上“限时优惠”|调亮一点|画面太暗了|"+
		"读出来|用女声读|声音换成男声|字幕往下一点|把原视频的英文翻译成中文|配中文|转成中文配音|英文版|做个英文版", "|") {
		if !AsksPost(q) && !AsksPaint(q, true) || !PostOnly(q) {
			t.Error("not 后期:", q)
		}
	}
	for _, q := range strings.Split("第3段不要出现猫|她在纸上写上「对不起」|从第3秒开始下雨|第2段的路人去掉帽子|镜头旋转|手机屏幕上显示父亲来电|让歌手换件衣服|三合一咖啡|把提示词缩短到200字|她写了几个字|从第8秒接着拍|用第8秒的画面当首帧", "|") {
		if AsksPost(q) {
			t.Error("后期:", q)
		}
	}
	for _, q := range strings.Split("做一张海报，加上文字「夏日特惠」|生成一张英文版的海报|海报上加几个字|做一条英文版的奶茶广告视频|去掉女主的帽子", "|") {
		if PostOnly(q) {
			t.Error("took for 后期 alone:", q)
		}
	}
}

// What the buttons of the mini-program say for the user (pages/agent/post.ts)
// is read as the button means it.
func TestTheWordsOfTheButtons(t *testing.T) {
	const cover = "给这条视频做一张封面，挑最好看的画面，加上标题"
	for q, want := range map[string]string{
		"接着第2段往下拍": "on", "接着这条视频往下拍": "on", "把刚才这张图做成视频": "picture", cover: "cover",
		"看完这条视频，写一段贴合画面的旁白，配音并加上字幕": "post see", "把这条视频剪短一点，去掉拖沓、停顿和重复的地方": "post see", "把这个项目里的视频按顺序拼成完整一部": "post",
	} {
		got := []string{}
		for _, is := range []struct {
			yes  bool
			name string
		}{{GoesOn(q, true), "on"}, {UsesMade(q).Picture == madeNamed, "picture"}, {AsksCover(q), "cover"}, {PostOnly(q), "post"}, {q != cover && AsksToSee(q), "see"}} {
			if is.yes {
				got = append(got, is.name)
			}
		}
		if at, other := MovesCover(q); strings.Join(got, " ") != want || at > 0 || other || FilmSeconds(q) > 0 {
			t.Errorf("%s: %v, want %s", q, got, want)
		}
	}
}
