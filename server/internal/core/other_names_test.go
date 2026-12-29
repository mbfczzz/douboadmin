package core

import (
	"strings"
	"testing"
)

// Names of people that no list has, and things that are no one's name.
func TestTellsPeopleFromThings(t *testing.T) {
	for _, name := range strings.Fields("少爷 丫鬟 丞相 霸总 学霸 带货主播 小明 李雷 翠花 小花 UP主 阿强 店小二 掌门 山贼 小偷 神仙 女鬼 贵妃 王爷 侍卫 船长 老头 初恋 白富美 奥特曼 小海 江山 小云 将军") {
		if whoever(name) == "" && whom(name) == "" {
			t.Errorf("%s is someone", name)
		}
	}
	for _, name := range strings.Fields("台词 旁白 文案 对话 歌词 配音 音色 店名 名字 品牌 价格 日期 地址 剧情 故事 结局 开头 主题 内容 视角 时长 海报 招牌 广告牌 相框 壁画 贴纸 名片 抱枕 手机壳 屏幕 封面 标语 口号 字幕 水印 " +
		"视频1 视频1中 @视频1里面 原视频里 画面中 特效 头部 全身 皮肤 发色 眼睛 手机 奶茶 面霜 蛋糕 耳机 房子 车子 小狗 猫咪 餐厅 咖啡馆 街道 天空 地板 沙发 窗帘 商品 包装 款式 颜色 图案 风格 季节 天气 大门 一束花") {
		if whoever(name) != "" || whom(name) != "" {
			t.Errorf("%s is no one", name)
		}
	}
}

// By such a name someone is swapped when their photo, or a person, takes
// their place, on the next turns too.
func TestPeopleByAnyName(t *testing.T) {
	castTurns(t, `
男主1|把霸总换成@图片1|霸总1 / 男主1|戴墨镜|霸总1|戴墨镜 / 男主1|霸总换成@图片1，背景换成海边|霸总1|背景换成海边
男主1|用@图片1替换少爷|少爷1
男主1|把丫鬟换掉，换成@图片1|丫鬟1
男主1|把将军换成@图片1，将军戴墨镜|将军1|将军戴墨镜
男主1 女主2|把霸总换成@图片1，小白换成@图片2|霸总1 小白2
男主1|把霸总换成我|霸总1
男主1|把霸总换成我儿子，背景换成海边|霸总1|背景换成海边
男主1|把霸总换成我刚发的那张图|霸总1
男主1|把霸总换成照片里的人就行|霸总1
男主1|把霸总换成这位老师|霸总1`)
}

// The photo is for the one it is named with, and for nobody who only goes too,
// nor for a word of time.
func TestThePhotoStaysWithItsOwn(t *testing.T) {
	const hers = "将@视频1中的女主主体替换为@图片1中的人物。"
	for _, q := range []string{"店员也换掉", "老板换掉"} { // whoever has the photo in a clause is the one it is for
		if got := aSwap(AgentMemory{}, "把女主换成@图片1，"+q, ""); !strings.Contains(got, hers) {
			t.Errorf("%q: %s", q, got)
		}
	}
	if got := aSwap(AgentMemory{}, "把女主换成@图片1，不是女主，把老板娘换掉", ""); !strings.Contains(got, "将@视频1中的老板娘主体替换为@图片1中的人物。") {
		t.Error("taken back:", got)
	}
	names := map[string]string{"v": "视频1", "p": "图片1"}
	for _, q := range []string{"路人也换掉", "其他人也都换掉", "旁边的人也换掉", "周围的人也换掉", "背景里的人也换掉", "男主也换掉", "服务员也换掉", "把老板也换掉", "小孩也换掉", "另一个女生也换掉"} {
		if got := aSwap(AgentMemory{}, "把女主换成@图片1，"+q, ""); !strings.Contains(got, hers) {
			t.Errorf("%q: %s", q, got)
		}
		var m AgentMemory // …and asked for afterwards
		m.Observe(Job{ID: "a", Input: JobInput{Kind: "chat", Purpose: "agent", Prompt: "把女主换成@图片1", Assets: []string{"v", "p"}}, Result: aSwap(m, "把女主换成@图片1", "")}, names)
		if got := aSwap(m, q, ""); !strings.Contains(got, hers) {
			t.Errorf("then %q: %s", q, got)
		}
	}
	castTurns(t, `
女主1|从头到尾都换成@图片1的人|女主1
女主1|全程都换成@图片1的人|女主1
女主1|每一秒都换成@图片1的人|女主1
女主1|前后都换成@图片1的人|女主1
女主1|一直到最后都换成@图片1的人|女主1
女主1|全片换成@图片1|女主1
女主1|把人换成@图片1，左边的女生换掉|左边的女生1
女主1|把前面领舞换成@图片1|前面领舞1
女主1|后面小伙子换成@图片1|后面小伙子1
女主1|把后面第二个换成@图片1|后面第二个1
女主1|把博主换掉，换成@图片1|博主1`)
}

// Whatever else becomes "我…" or "这个…", or gets the photo as well, is a wish
// of its own: nobody goes by the name of a shop.
func TestThingsAreNoOnesName(t *testing.T) {
	var rows []string
	for _, wish := range strings.Split("店名改成我家小店|剧情改成她被老板骂|结局改成她赢了|故事改成他们重逢|价格改成这个数|标语改成我爱中国|口味换成她喜欢的|背景换成我家|让女主变成这个表情|女主改成我喜欢的风格|"+
		"把奖状换成@图片1|奖状换成我的照片|海报也换成@图片1", "|") {
		rows = append(rows, "女主1|女主换成@图片1|女主1 / 女主1|"+wish+"|女主1|"+wish)
	}
	castTurns(t, strings.Join(rows, "\n"))
	castTurns(t, "女主1|女主换成@图片1，招牌换成@图片2|女主1|招牌换成@图片2")
	for _, q := range []string{"把@视频1中的主体替换为@图片1", "将 @视频1 中的主体替换为 @图片1 这张图", "把视频里的整个人换成@图片1", "把视频1的人换成@图片1", "把视频1换成@图片1"} {
		castTurns(t, "女主1|"+q+"|女主1")
	}
	nextLines(t, "女主说：“你好”", `
台词改成我爱你 /  / 女主说：“我爱你”
台词改成我来了 / 女主说：“我来了” / 女主说：“我来了”
台词改成这个真的太好吃了 /  / 女主说：“这个真的太好吃了”`)
}
