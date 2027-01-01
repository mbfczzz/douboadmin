package core

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestPhotographyMethodFollowsTheJob(t *testing.T) {
	for _, tc := range []struct {
		skill, brief, include, exclude string
	}{
		{"general", "电商卖橙子，给一条爆款口播视频", "果皮用掠射光", "眼平近景建立交流"},
		{"general", "短剧，妈妈在厨房对孩子说：“你还看广告？该睡啦。”", "两人轴线", "【广告创意】"},
		{"general", "带货口播，演示在厨房读绘本", "封面正对读者", "耳机"},
		{"product", "我要卖一套绘本，人物穿衬衫站在窗前", "书名", "别全程拍脸"},
		{"general", "不要广告，做咖啡制作教程，有口播", "单变量对照", "【广告创意】"},
		{"general", "一条城市文旅宣传片，沿园林游览", "沿真实动线", "功能参数"},
		{"general", "一段雨夜街角的口播", "画内可信的亮处", "白天"},
		{"general", "固定机位拍一场晚餐对话短剧", "机位、焦距和画框都不动", "一次极轻靠近"},
		{"optimize", "写一镜到底的视频提示词，手工开箱", "主体距离", "另切特写来"},
		{"general", "给照片做张商品海报", "单幅", "【拍摄取舍】"},
		{"remake", "原视频镜头不变，替换衣服", "只提取可确认", "【拍摄取舍】"},
		{"remix", "延长原视频，接下去走", "接点前的动作", "【拍摄取舍】"},
		{"copy", "给这段口播写标题", "标题", "【拍摄取舍】"},
		{"review", "帮我看看为什么这张商品主图显得太平", "投影落点", "【拍摄取舍】"},
		{"general", "手工编织短片，台词：“今晚有耳机广告。”", "【拍摄取舍】", "操作后的可见反馈"},
		{"general", "一段晒太阳的生活记录。\n负面提示词：广告，开箱，口播", "拍摄者", "【广告创意】"},
	} {
		s := AgentDirection([]string{tc.skill}, tc.brief)
		if !strings.Contains(s, tc.include) || strings.Contains(s, tc.exclude) {
			t.Errorf("%s %s: want %q, avoid %q\n%s", tc.skill, tc.brief, tc.include, tc.exclude, s)
		}
	}
}

func TestOpticsFollowUpUsesOnlyTheActiveBrief(t *testing.T) {
	history := []Job{{Input: JobInput{Prompt: "拍一部西瓜的带货视频，按一镜到底拍摄，样品编号TRIAL-792"}}}
	for _, q := range []string{"这版运镜太普通了", "灯光没层次", "换个角度看看"} {
		got := AgentDirection(nil, q, history...)
		if !strings.Contains(got, "真实接触") || !strings.Contains(got, "连续") || strings.Contains(got, "TRIAL-792") {
			t.Error(q, got)
		}
	}
	for _, q := range []string{"改拍一条书籍种草视频", "换个主题，拍温暖的母女短剧", "改拍酒店宣传片"} {
		got := AgentDirection(nil, q, history...)
		if containsAny(got, "西瓜", "果皮", "连续可走", "TRIAL-792") {
			t.Error(q, got)
		}
	}
}

func TestMediumAfterReferenceAndAfterScript(t *testing.T) {
	for _, tc := range []struct {
		pin, last, ask, kind string
	}{
		{"image", "image", "音频2原声口播", "video"},
		{"image", "video", "只改灯光，其他不动", "video"},
		{"image", "video", "男生说：“来一张海报吧。”其余照旧。", "video"},
		{"image", "image", "口播稿先给我看看", "image"},
		{"image", "image", "故事是父子和好。\n爸爸：快回来吃饭！\n儿子：来了！\n做一个35秒的短视频。", "video"},
		{"image", "video", "只做海报，不拍口播", "image"},
		{"product", "video", "演员用第二张图片，一起唱歌要出字幕", "video"},
		{"product", "video", "演员换成第二张图片，一起唱歌，想出字幕", "video"},
		{"talk", "video", "做一张前面那段视频的封面", "image"},
	} {
		m := AgentMemory{Draft: MemoryWork{JobID: "old", Kind: tc.last, Prompt: "门口的人抬头。"}}
		pins := []string{tc.pin}
		next, _ := m.CreativeSkill(pins, AsGiven(tc.ask))
		s, _ := AgentSkillByID(next[0])
		if !slices.Equal(pins, []string{tc.pin}) || s.Kind != tc.kind && !(s.ID == "general" && tc.kind == "video") {
			t.Error(tc.ask, pins, next, s.Kind)
		}
	}
}

func TestLayeredSkillBudget(t *testing.T) {
	for _, skill := range AgentSkills {
		for _, q := range []string{
			"做一条15秒的商品种草口播，卖水果，近景透光",
			"这版太普通了，给橘猫吃干猫粮广告大片做创意，跟着节拍拍一镜到底，首尾帧我给",
			"参考图1的男生，用图2的书做剧情带货，镜头不要乱",
			"雨夜，老街，反打时继续保留街灯的光线",
		} {
			n := utf8.RuneCountInString(AgentDirection([]string{skill.ID}, q))
			if n > 1600 {
				t.Errorf("%s %d %s", skill.ID, n, q)
			}
		}
	}
}

func TestVisualFeedbackRespectsTheRequestedDelivery(t *testing.T) {
	for _, tc := range []struct{ q, want, avoid string }{
		{"只给视频提示词，运镜要高级", "直接复制的视频提示词", "这是对上一版"},
		{"灯光太平了，先别改，怎么拍？", "本轮是咨询", "完整新方案"},
		{"画面要有电影感，镜头要自然", "当前明确要求优先", "这是对上一版"},
		{"运镜还是太普通了", "上一版", "本轮是咨询"},
		{"只改灯光，台词不要动", "局部修改", "选择题"},
		{"只改视频提示词中的服装，其他不动", "局部修改", "把光落在实物"},
		{"只要商品海报的提示词", "指定数量", "视频提示词"},
	} {
		guide := AgentResponseGuide(nil, tc.q)
		if !strings.Contains(guide, tc.want) || strings.Contains(guide, tc.avoid) {
			t.Error(tc.q, guide)
		}
	}
	for _, tc := range []struct{ q, want string }{
		{"光线没层次", "明暗分界"},
		{"运镜太乱", "删掉无动机的推近"},
	} {
		if !strings.Contains(AgentDirection(nil, tc.q), tc.want) {
			t.Error(tc.q)
		}
	}
}

func TestShortRevisionsKeepTheTypeOfPerformance(t *testing.T) {
	for _, tc := range []struct{ before, q, want, avoid string }{
		{"女孩在门边原声口播。", "再自然一点", "眼平近景", "单幅"},
		{"两人对视，反打。", "光再柔和一点", "说话人和听者", "单幅"},
		{"男生在窗边口播。", "改拍一条手工刺绣视频", "工具与接触面", "眼平近景"},
		{"店内两人对视。", "用音频1唱歌出字幕", "尾音", "单幅"},
		{"女生在桌前做口播。", "两人对话，保持安静氛围", "关键一句", "听众最想看清"},
		{"他看向镜头。", "男：钥匙放哪了？\n女：你口袋里。\n男：找到了。", "说话人和听者", "商品卖点"},
		{"女生出镜口播。", "改成春节拜年视频", "被祝福的人", "关键一句"},
		{"女生出镜口播。", "做一张人物写真", "单幅", "拍摄取舍"},
	} {
		m := AgentMemory{Brief: "做一张商品海报", Draft: MemoryWork{JobID: "draft", Kind: "video", Prompt: tc.before + " 编号ZX-98。"}}
		raw := AsGiven(tc.q)
		pins, _ := m.CreativeSkill([]string{"image"}, raw)
		s := m.DirectionFor(pins, raw, nil)
		if !strings.Contains(s, tc.want) || containsAny(s, tc.avoid, "ZX-98") {
			t.Error(tc.q, pins, s)
		}
	}
}

func TestGreetingDoesNotAddASpeaker(t *testing.T) {
	for _, tc := range []struct{ q, want, avoid string }{
		{"画中人物给大家送元旦祝福", "被祝福的人", "一问一答"},
		{"做一条新年无声贺片，不要人物", "保留指定的声音与文字形式", "眼神光"},
		{"过年短片只用旁白，画面里不出现人物", "不擅加人物", "眼平取景"},
		{"新年拜年，不说话，只是看着远方", "留给祝福", "再开口"},
		{"取消祝福，这次只拍手工制作", "工具与接触面", "被祝福的人"},
		{"拍手工刺绣，台词：“新年那天已经过去了。”", "工具与接触面", "留给祝福"},
	} {
		got := AgentDirection(nil, AsGiven(tc.q))
		if !strings.Contains(got, tc.want) || strings.Contains(got, tc.avoid) {
			t.Error(tc.q, got)
		}
	}
}

func TestOnlyNarrationIsNotASpeakingCast(t *testing.T) {
	for _, q := range []string{"只用旁白的元旦贺片", "做一条亲子出游视频，全片只配画外音", "拍一条产品视频，声音仅保留旁白"} {
		s := AgentDirection(nil, q)
		if strings.Contains(s, speechAll) || !strings.Contains(s, "不给人物追加台词") {
			t.Error(q, s)
		}
	}
	for _, q := range []string{"人物说：“我们只要旁白。”", "第一镜只用旁白，其余让人物讲话", "不要只用旁白", "全程使用旁白和对白", "前半段只配画外音", "不要旁白"} {
		if narrationOnly(q) {
			t.Error(q)
		}
	}
}

func TestHandsAndObjectsNamedAfterHands(t *testing.T) {
	for _, q := range []string{"只拍手机屏幕", "只拍手工制作", "只拍手表的表盘", "只拍手提包", "只拍手套的设计"} {
		if handsOnly.MatchString(q) {
			t.Error(q)
		}
	}
	for _, q := range []string{"只拍手，不要脸", "只拍手做陶艺", "仅拍双手", "只露出手指", "只展示手部"} {
		if !handsOnly.MatchString(q) {
			t.Error(q)
		}
	}
}
