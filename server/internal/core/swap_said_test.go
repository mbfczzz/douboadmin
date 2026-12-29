package core

import (
	"fmt"
	"strings"
	"testing"
)

// A swap that somebody typed by hand names whom it takes out of the video, in
// whatever way it is said. One video and two photos go with each.
func TestSwapSaidReadsWhomTheUserMeans(t *testing.T) {
	for _, line := range strings.Split(strings.TrimSpace(`
把视频1里的女主换成图片1的人|女主
把视频里的人换成图片1|主角
将视频中的人物替换成图片中的人物|主角
将@视频1 中的主体替换为@图片1 这张图|主角
视频1里左边的女生换成图片1，右边的男生换成图片2|左边的女生 右边的男生
视频1中间的女生换成图片1|中间的女生
把视频1里穿黑衣服的女生换成图片1里的女生|穿黑衣服的女生
后面那个女生换成图片1|后面那个女生
把【黑衣女生（黑色上衣，长发）】换成@图片1中的人物，外观以图片为准|黑衣女生
女主和男主分别换成图片1和图片2|女主 男主
1. 女主换成图片1\n2. 背景换成图片2\n3. 去掉字幕|女主
【修改】主讲人替换为图片1里的女士|主讲人
“把视频1里的人换成图片1里的人，其余保持不变”。动作都来自原片|主角
除将女主角替换为图片1的人物外，其余不变|女主角
编辑15秒视频：将视频里的女主角换成图片1 ，视频里的男主角换成图片2 ，场景保持不变。|女主角 男主角
帮我把视频里的老板娘换成图1|老板娘
把视频一里的女主换成图片一里的人|女主
女主换成第一张图片里的人|女主
女主换成照片里的人|女主
把她换成图片1|女主
把他换成@图片1里的人|男主
把视频里的人换成我|主角
视频里的女的换成图片1|女生
把视频1的模特P成图片1的模特|模特
视频1里的人改成图片1|主角
女主的长相用图片1的|女主
女主换成图片1的脸、发型与身形|女主
人和衣服都换成图片1|主角
老人整人替换为图片1的脸和气质|老人
女主完整替换为图片1中的人物|女主
把片中女主换成图片1|女主
只将女主的脸部和发型替换为图片1中女主的样子|女主
人物外观替换为图片1中的人物|主角
仅脸部替换为参考图人物，其余照原片|主角
男老师替换为图片1中的人物——短发，戴眼镜|男老师
替换：把【跑步男子（头戴帽子）】换成图片1中的人物|跑步男子
把道士换成图片1，把红发少年换成图片2|道士 红发少年
把小美换成图片1的女生|小美
人物换成图片1其他都不变|主角
把女的换成图片1男的换成图片2|女生 男生
女主换成图片1 男主换成图片2|女主 男主
女主换成图片1、男主换成图片2|女主 男主
人物换成图片1、动作不变、镜头不变|主角
女主不变 男主换成图片1|男主
不要换衣服 人物换成图片1|主角
人物换成图片1。把视频1里的女主换成图片1的人|女主
把视频1里的女主换成图片1的女生：素材分工如下|女主
女主换成图片1这个女的，衣服不要变|女主
换成图片1的女孩 动作神态不变|主角
女主保留，男主换成图片1|男主
只换男主，换成图片1，女主别动|男主
把两个人都换掉，女主用图片1，男主用图片2|女主 男主
换人：图片1|主角
换脸：图片1|主角
视频1换脸成图片1|主角
图片1换脸视频1|主角
给视频1里的女主换脸，用图片1|女主
视频1女孩换脸图片1|女孩
把视频1女主的脸换成图片1的脸|女主
把视频里的脸换成我的脸|主角
替换视频1中的人物为图片1|主角
用图片1的人替换视频1里的女主|女主
图片1的人代替视频1中的女主|女主
图片1替换女主，图片2替换男主|女主 男主
把图片1的脸换到女主脸上|女主
把图片1的人换到视频1里|主角
用我的脸替换视频里的脸|主角
我想用图片1的形象出镜，替换掉视频1里的人|主角`), "\n") {
		said, want, _ := strings.Cut(line, "|")
		who, of := SwapSaid(strings.ReplaceAll(said, `\n`, "\n"), 1, 2)
		if got := strings.Join(who, " "); got != want || of != 1 {
			t.Errorf("%s: %q of video %d, not %q", said, got, of, want)
		}
	}
}

// Whatever only sounds like it is no swap of a person: a thing, a look, a
// place, somebody's words, a wish against it, or a story with a change in it.
func TestSwapSaidLeavesWhatIsNoSwapOfAPerson(t *testing.T) {
	for _, said := range strings.Split(strings.TrimSpace(`
把女主的衣服换成图片1的衣服
背景换成图片1，人物不变
把产品换成图片1
把女主手里的包换成图片1
主播讲解的换成图片1
女主换成红色裙子
女主换个姿势
把女主换成一个老奶奶
把视频里的狗换成图片1的猫
把视频里的机器人换成图片1
不要把衣服、人物换成图片1
女主用图片1，参考视频1的运镜
将卡通小狮子替换为图片2中的主体
把女主的声音换成男声
不要把女主换成图片1
不换人，衣服换成图片1
全片不换人
【禁止】字幕、水印；换脸
为什么女主没有换成图片1
女主换成图片1，只换衣服
把女主换到图片1里
女主换上图片1
女主：图片1，男主：图片2，参考视频1的节奏
图片1是女主，参考视频1的运镜
主播使用图片1
把图片1里的人换成图片2的人
把图片1里的人换成视频1里的女主
把视频1换成图片1的风格
把视频1换成图片1
镜头切换到图片1的女生
女主说：“把他换成图片1里的人”
把字幕换成“图片1的人”
女主把手机换成图片1
参考视频1的运镜，图片1的女生换好衣服走向男主
图片1的人物换装后拥抱女主
图片1的女孩代替妈妈照顾弟弟
女主摇身一变，变成图片1的公主
图片1中的人物不要出现，换一个人物
参考视频1，全程只用图片1中这一位人物
图片1的人在喝茶，替换后人物的位置不变
把小狮子卡通形象换成图片1的女生
所有人换成图片1
Replace the woman in video 1 with image 1`), "\n") {
		if who, of := SwapSaid(said, 1, 2); who != nil || of != 0 {
			t.Errorf("%s: %q of video %d", said, who, of)
		}
	}
}

// Of several videos it has to say which, and the photo has to be there.
func TestSwapSaidTellsOfWhichVideo(t *testing.T) {
	for _, c := range []struct {
		said           string
		videos, photos int
		want           string
	}{
		{"把视频2里的女主换成图片1，参考视频1的运镜", 2, 1, "[女主] 2"}, {"参考@视频2，把女主换成图片1", 2, 1, "[女主] 2"},
		{"把女主换成图片1", 2, 1, "[] 0"}, {"参考视频1和视频2，把女主换成图片1", 2, 1, "[] 0"}, {"把视频3里的女主换成图片1", 2, 1, "[] 0"},
		{"把视频1里的女主换成图片1，把视频2里的男主换成图片2", 2, 2, "[女主] 1"}, {"把视频3里的女主换成图片1", 1, 1, "[女主] 1"},
		{"把女主换成图片3", 1, 2, "[] 0"}, {"把女主换成图片1，男主换成图片2", 1, 1, "[女主] 1"}, {"把女主换成图片1", 1, 0, "[] 0"}, {"把女主换成我", 1, 0, "[] 0"}, {"把女主换成图片1", 0, 1, "[] 0"},
	} {
		if who, of := SwapSaid(c.said, c.videos, c.photos); fmt.Sprint(who, of) != c.want {
			t.Errorf("%s with %d and %d: %v %d, not %s", c.said, c.videos, c.photos, who, of, c.want)
		}
	}
}

// Every way to lead into it, to name them and to put it, with one another:
// people are read, and things are not.
func TestSwapSaidInEveryCombination(t *testing.T) {
	leads := strings.Split("|把|请将|帮我把|参考视频1，把|编辑@视频1：将|动作和镜头不变，把|我想把|只把|需求：|1. 把", "|")
	places := strings.Split("|视频里的|视频1里的|@视频1中的|原片里的|原视频里面的|视频1的", "|")
	people := map[string]string{"女主": "女主", "男主角": "男主角", "人": "主角", "人物": "主角", "黑衣女生": "黑衣女生", "穿白衬衫的男士": "穿白衬衫的男士", "左边的女孩": "左边的女孩", "主播": "主播", "老板娘": "老板娘", "模特": "模特", "老人": "老人", "跳舞的女孩": "跳舞的女孩", "说话的人": "说话的人"}
	things := strings.Fields("衣服 背景 产品 狗 手机 字幕 声音 logo 裙子 发型 帽子 包装 场景 动作 表情 风格 画面 片尾 标题 女主的衣服 男主的帽子 主播的背景 人物动作 老板娘手里的包 店员的工服 人物旁边的花")
	verbs := strings.Fields("换成 替换为 换为 全部换成 都换成 改成 变成 更换为 整个人换成 主体替换为 的脸换成")
	photos := strings.Fields("图片1 @图片1 图1 图片1这张照片 图片1的人 @图片1中的人物 图片1里的女生 图片1中的模特 图片1的脸")
	tails := []string{"", "，其他不变", "。动作、镜头和场景都来自原片", "，背景换成海边", "\n台词：“大家好”"}
	n := 0
	try := func(what, want string, verbs, photos []string) {
		for i, lead := range leads {
			for j, place := range places {
				if n++; (i+j)%3 != n%3 {
					continue
				}
				said := lead + place + what + verbs[(i*3+j)%len(verbs)] + photos[(i+j*2+n)%len(photos)] + tails[(i+j)%len(tails)]
				if who, _ := SwapSaid(said, 1, 1); strings.Join(who, " ") != want {
					t.Errorf("%s: %q, not %q", said, who, want)
				}
			}
		}
	}
	for who, want := range people {
		for range 5 {
			try(who, want, verbs, photos)
		}
	}
	for _, thing := range things {
		for range 3 {
			try(thing, "", verbs[:8], photos[:4])
		}
	}
}
