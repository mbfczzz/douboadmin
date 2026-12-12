package core

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestCommercialCategoryAndFormat(t *testing.T) {
	cases := []struct {
		skill, prompt, want, avoid string
	}{
		{"adfilm", "参考@图片12，拍一条15秒橘花猫吃猫粮的宣传片", "宠物食品的主角是食物", "表冠"},
		{"adfilm", "给这款干猫粮拍一条广告", "颗粒纹理", "酱汁挂边"},
		{"adfilm", "猫粮广告，主推酥脆口感", "宠物食品", "表冠"},
		{"adfilm", "用猫咪照片拍猫粮广告，产品是湿粮罐头", "湿粮", "颗粒滚动"},
		{"adfilm", "猫砂盆广告", "宠物用品", "咀嚼声"},
		{"adfilm", "给这张照片做条广告", "依据实际可见的参照", "粮食形态"},
		{"adfilm", "让穿衬衫的人在咖啡店拍耳机广告", "操作后的可见反馈", "衣摆才回落"},
		{"adfilm", "拍一条香水广告，用暖光", "雾滴", "试色"},
		{"adfilm", "保温杯广告，不要杜撰参数", "旋盖", "热气证明了"},
		{"adfilm", "酒店宣传片", "真实动线", "产品定价"},
		{"adfilm", "手表广告", "镶嵌边缘", "屏幕"},
		{"adfilm", "做一条新能源车宣传片", "车轮接地", "商品图片"},
		{"adfilm", "手机记账软件宣传片", "不虚构指标", "车轮接地"},
		{"adfilm", "8秒广告，拍口红", "短广告", "15秒通常"},
		{"adfilm", "10s的视频，咖啡", "两到三镜", "短广告"},
		{"adfilm", "做个30秒跑鞋广告", "长广告按事件分段", "15秒通常"},
		{"adfilm", "前2秒要吸引人", "不把局部时间", "短广告"},
		{"adfilm", "猫粮广告，要求一镜到底", "全程一个连续镜头", "3至4镜"},
		{"adfilm", "给猫粮做一张广告图", "静态图片", "【镜头与声场】"},
		{"adfilm", "不要广告感，记录猫咪的日常", "自然反应", "产品定格"},
		{"adfilm", "给猫粮拍广告，不要广告语和字幕", "【广告创意】", "服饰看版型"},
		{"adfilm", "只编辑原片中的商品，保留原片动作", "遮挡或转身", "【广告创意】"},
		{"general", "拍一条猫吃猫粮的视频", "四足支撑", "【广告创意】"},
		{"general", "随手拍一条猫吃猫粮的视频", "四足支撑", "【广告创意】"},
		{"general", "猫粮品牌片", "【广告创意】", "开封原声"},
		{"optimize", "优化猫粮广告提示词", "焦点回到真实商品", "包装上的品牌名"},
		{"remake", "保留原片动作，把猫粮换成另一个品牌", "遮挡或转身", "【广告创意】"},
	}
	for _, c := range cases {
		t.Run(c.prompt, func(t *testing.T) {
			got := AgentDirection([]string{c.skill}, c.prompt)
			if !strings.Contains(got, c.want) || strings.Contains(got, c.avoid) {
				t.Errorf("want %q, avoid %q: %s", c.want, c.avoid, got)
			}
			if utf8.RuneCountInString(got) > 1600 {
				t.Errorf("unbounded directing context: %d", utf8.RuneCountInString(got))
			}
		})
	}
}

func TestCommercialKeepsEditRulesWhenRelevant(t *testing.T) {
	for _, c := range []struct {
		q      string
		videos int
		want   bool
	}{
		{"参考猫照给我一个产品广告", 0, false},
		{"拍一条香水广告", 1, true},
		{"复刻原片，替换产品", 0, true},
		{"脸没换，重来", 0, true},
	} {
		got := AgentTurnPrompt(AgentSkill{}, []string{"adfilm"}, c.q, map[string]int{"video": c.videos}, nil, nil)
		if strings.Contains(got, "faceReplacement") != c.want {
			t.Error(c.q)
		}
	}
}

func TestCommercialRevisionCuesAreScoped(t *testing.T) {
	turns := []Job{
		{Input: JobInput{Prompt: "给黑猫做一条干猫粮广告，秘密测试标记"}},
		{Input: JobInput{Prompt: "改一下结尾"}},
	}
	for _, c := range []struct{ q, want, avoid string }{
		{"这版太普通了", "颗粒纹理", "秘密测试标记"},
		{"改成一镜到底", "颗粒纹理", "3至4镜"},
		{"换个开头，产品换成香水", "喷头", "宠物食品"},
		{"猫粮换成跑鞋", "鞋包", "宠物食品"},
		{"拍一个全新品牌短片", "未明确品类", "宠物食品"},
	} {
		got := AgentDirection([]string{"adfilm"}, c.q, turns...)
		if !strings.Contains(got, c.want) || strings.Contains(got, c.avoid) {
			t.Errorf("%q: %s", c.q, got)
		}
	}
}
