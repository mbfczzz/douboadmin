package core

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSkillMethodSelection(t *testing.T) {
	for _, skill := range AgentSkills {
		notes := AgentDirection([]string{skill.ID}, "按我的素材写")
		if skillMethods[skill.ID] == "" || !strings.Contains(notes, skillMethods[skill.ID]) {
			t.Errorf("missing method for %s", skill.ID)
		}
		if craftChecks[skill.ID] == "" || !strings.Contains(notes, craftChecks[skill.ID]) {
			t.Errorf("missing review for %s", skill.ID)
		}
		for other, method := range skillMethods {
			if other != skill.ID && !(skill.ID == "optimize" && other == "general") && (strings.Contains(notes, method) || strings.Contains(notes, craftChecks[other])) {
				t.Errorf("unexpected %s in %s", other, skill.ID)
			}
		}
	}
	for _, tc := range []struct{ skill, brief, want, avoid string }{
		{"optimize", "手冲咖啡店的探店视频", "环境线索", "转台转"},
		{"optimize", "给耳机写一段品牌TVC", "定格", "夹住同一块"},
		{"optimize", "拿一张商品主图做耳机带货视频", "购买前的一个具体疑问", "投影落点"},
		{"optimize", "把一张图做成广告片", "视觉线索", "静态图片"},
		{"optimize", "用美团外卖箱开箱带货", "开封原声", "剧情转折"},
		{"general", "写商品主图提示词", "投影落点", "产品定格"},
		{"knowledge", "美拉德穿搭为什么显高级", "只改变一个变量", "产品定格"},
		{"product", "拍一条衬衫带货视频", "衣摆才回落", "汤汁挂壁"},
		{"review", "火锅店探店视频，检查这段稿子", "原声", "购买前的一个具体疑问"},
		{"remake", "把女主换成我，保留原片", "遮挡或转身", "开封原声"},
		{"talk", "咖啡广告怎么讲，一镜到底", "不写切镜", "产品定格"},
		{"optimize", "用两张照片做首尾帧", "共同的空间参照", "开封原声"},
		{"general", "跟着节拍做一条视频", "相对节奏", "开封原声"},
	} {
		got := AgentDirection([]string{tc.skill}, tc.brief)
		if !strings.Contains(got, tc.want) || strings.Contains(got, tc.avoid) {
			t.Errorf("%s %s: %s", tc.skill, tc.brief, got)
		}
	}
}

func TestDraftIntentDoesNotOverrideExplicitCreation(t *testing.T) {
	for _, tc := range []struct {
		id, question string
		text         bool
	}{
		{"optimize", "一个女孩在海边，画面高级", true},
		{"optimize", "原稿：生成一条复刻视频，把女主换成我", true},
		{"review", "把视频里的女主换成我", true},
		{"general", "帮我写一段 9:16 的视频提示词", true},
		{"general", "生成一段商品广告提示词", true},
		{"optimize", "把女主换成图片2，只要改写，不要出方案", true},
		{"general", "生成视频，按照下面提示词：雨水从屋檐落下", false},
		{"general", "只给我提示词：编辑原片，替换人脸", true},
		{"remake", "复刻视频，只优化女主的发型", false},
		{"optimize", "优化提示词，再出方案", false},
		{"optimize", "按这个提示词生成一条", false},
		{"optimize", "请根据这个提示词做一条穿搭短视频", false},
		{"review", "按建议修改上一版方案", false},
		{"knowledge", "请做一条视频，提示词写详细一点", false},
	} {
		got := AgentTextOnly(AgentSkillQuestion([]string{tc.id}, tc.question))
		if got != tc.text {
			t.Errorf("%s: %q, text only = %v", tc.id, tc.question, got)
		}
	}
}

func TestNumberedScenesUseSpecificPreviewAndPreserveEverythingElse(t *testing.T) {
	body := `{"kind":"video","title":"开盖","prompt":"@图片1 只绑定杯子。镜头一：展示产品。镜头3：杯盖打开后停稳。","shots":[{"scene":"右手握杯，拇指搭住开关。"},{"scene":"拇指向下压，卡扣发出一声轻响。","asset":"图片2"},{"scene":"结束"}]}`
	raw := "```plan\n" + body + "\n```"
	reply := PrepareAgentVideoPlan(raw, "不要字幕", map[string]bool{"图片1": true, "图片2": true})
	var plan map[string]any
	parts := planFence.FindStringSubmatch(reply)
	if parts == nil || json.Unmarshal([]byte(parts[2]), &plan) != nil {
		t.Fatal(reply)
	}
	prompt := plan["prompt"].(string)
	if !strings.HasPrefix(prompt, noSubtitlePrefix) || !strings.Contains(prompt, "镜头一：右手握杯") ||
		!strings.Contains(prompt, "镜头2：拇指向下压，卡扣发出一声轻响。\n镜头3") ||
		strings.Contains(prompt, "图片2") || plan["title"] != "开盖" {
		t.Fatal(reply)
	}
	if next := PrepareAgentVideoPlan(reply, "不要字幕", nil); next != reply {
		t.Fatal("repeated completion changed the plan", next)
	}
}

func TestDoNotMergeAmbiguousScenes(t *testing.T) {
	for _, body := range []string{
		`{"kind":"image","prompt":"镜头1：开场","shots":[{"scene":"雨滴落下。"}]}`,
		`{"kind":"video","prompt":"镜头1：开场","shots":[{"scene":"@图片3的人物入画。"}]}`,
		`{"kind":"video","prompt":"镜头1：她按下开关。","shots":[{"scene":"换个角度。"}]}`,
		`{"kind":"video","prompt":"一镜到底。镜头1：开场","shots":[{"scene":"切到远景。"}]}`,
		`{"kind":"video","prompt":"镜头1：开场","shots":[{"scene":"0-3秒：切到远景。"}]}`,
		`{"kind":"video","prompt":"镜头1：开场","shots":[{"scene":"添加字幕。"}]}`,
		`{"kind":"video","prompt":"镜头2：结束。镜头1：开场","shots":[{"scene":"开灯。"},{"scene":"关灯。"}]}`,
	} {
		reply := "```plan\n" + body + "\n```"
		if got := PrepareAgentVideoPlan(reply, "保持风格", nil); got != reply {
			t.Errorf("unsafe merge: %s", got)
		}
	}
}
