package core

import (
	"strings"
	"testing"
)

func TestLightPlanUsesOnlyTheChosenKey(t *testing.T) {
	for _, tc := range []struct{ q, p, old, want, avoid string }{
		{"拍15秒口播，用右侧冷白窗光", "女生在窗前抬头。", "左侧暖光", "右侧冷白窗光", "左侧暖光"},
		{"不要暖光，改用右后方硬光", "男生抬头。", "柔和自然", "右后方硬光", "鼻影短而软"},
		{"主光从右侧来，背景有暖色灯光", "男生走到画面左侧。", "自然", "主光从右侧", "左侧"},
		{"固定机位，白天拍口播", "门上挂着灯笼，女孩走进院子。", "", "侧向天光", "夜色"},
		{"夜晚拍口播", "女生倚在窗边，旁边亮着台灯。", "", "台灯", "散射光"},
		{"拍客房介绍", "客房内的门缓缓打开，前方是大厅。", "", "门缝", "人物"},
		{"拍一段香水广告", "雾滴从透明瓶的喷头喷出。", "", "雾滴", "液体落下"},
		{"只留剪影", "女主迎着光走过。", "", "轮廓", "眼窝"},
		{"中景拍人物", "男主说：“不要用右侧冷光。”", "", "鼻影", "右侧冷光"},
	} {
		_, fields := composed(t, tc.q, tc.p, map[string]any{"light": tc.old})
		light, _ := fields["light"].(string)
		if !strings.Contains(light, tc.want) || strings.Contains(light, tc.avoid) {
			t.Error(tc.q, light)
		}
	}
	for _, q := range []string{"左侧的演员走到右侧", "右边是观众，左边有一辆车", "太阳光泽", "不要右侧冷光", "第一镜用左侧暖光，末镜改成右侧冷光", "背景暖光，远处冷光", "一边暖光一边冷光"} {
		if k := keyOf(q); k != "" {
			t.Error("ambiguous key", q, k)
		}
	}
}

func TestColorIntentIsNotAnObjectColor(t *testing.T) {
	for _, tc := range []struct {
		q    string
		mono bool
	}{
		{"一部纯黑白电影", true}, {"黑白画面", true}, {"不要黑白片", false},
		{"穿黑白相间的上衣", false}, {"全片蓝色单色调", false}, {"她说：“我喜欢黑白电影。”", false},
	} {
		_, fields := composed(t, tc.q, "女孩缓缓抬头。", map[string]any{"color": "保留自然肤色，强调暖色。"})
		if strings.Contains(fields["color"].(string), "灰阶") != tc.mono {
			t.Error(tc.q, fields["color"])
		}
	}
}

func TestMotionRequestsHaveOnePath(t *testing.T) {
	const p = "女孩站在窗边，慢慢回头。"
	for _, tc := range []struct{ q, old, want, avoid string }{
		{"从左向右缓慢横移，人物口播", "自然流畅", "从左向右缓慢横移", "推"},
		{"用低机位缓慢环绕拍摄，一镜到底", "平稳", "低机位，缓慢环绕", "靠近"},
		{"只要横移，不要推镜", "慢推", "横移", "推"},
		{"一镜到底，跟拍", "固定机位", "保持跟随距离", "机位固定"},
		{"从头到尾只用固定机位", "快速推镜", "固定机位", "推镜"},
		{"俯拍，不能晃动", "", "俯拍", "眼平"},
		{"15秒固定机位拍摄，画面有层次", "", "固定机位", "顺势缓推"},
		{"不推不拉，只能横移", "", "横移", "固定"},
	} {
		_, fields := composed(t, tc.q, p, map[string]any{"camera": tc.old})
		v, _ := fields["camera"].(string)
		if !strings.Contains(v, tc.want) || strings.Contains(v, tc.avoid) {
			t.Error(tc.q, v)
		}
	}
	for _, q := range []string{"先固定机位再横移", "第一镜横移，最后回到原处", "不要缓慢横移", "先横移，再推近", "手持一只杯子走过", "把礼物推近镜头"} {
		if v := globalMove(q); v != "" {
			t.Error(q, v)
		}
	}
}

func TestContinuousConversationKeepsTheSameSide(t *testing.T) {
	got, _ := composed(t, "一镜到底，两人短剧", "两人坐在窗边交谈。", nil)
	if !strings.Contains(got, "视线") || containsAny(got, "切", "反打", "换角度", "转场", "第二镜") {
		t.Error(got)
	}
}

func TestVisualStudyDependsOnWhatIsVisible(t *testing.T) {
	for _, tc := range []struct{ q, p, want, avoid string }{
		{"拍一条鲜果带货视频", "整颗橙子摆在桌上，拍清果皮纹路。", "表皮", "果肉"},
		{"拍一条香水广告", "手指按下喷头，雾滴从透明瓶口喷出。", "雾滴", "按下后发生变化"},
		{"拍摄汽车广告", "轿车沿公路驶过，车身映出天空。", "同速跟拍", "缓推"},
		{"让小朋友学骑自行车", "男孩在旁边扶着自行车前轮。", "眼窝", "车漆"},
		{"介绍面霜", "手指把面霜轻轻抹开，膏体逐渐延展。", "由厚到薄", "美白"},
		{"跑鞋宣传片", "低头系好鞋带，跑鞋落地。", "鞋底受力", "眼窝"},
		{"微笑再明显一点", "人物原声口播，手边有一块面包。", "眼窝", "食物"},
		{"给杯子拍一条视频", "女孩捧着杯子抬眼。", "眼平", "茶汤"},
	} {
		got, _ := composed(t, tc.q, tc.p, nil)
		if !strings.Contains(got, tc.want) || strings.Contains(got, tc.avoid) {
			t.Error(tc.q, got)
		}
	}
}

func TestCameraCuesPreserveSpeechAndProhibitions(t *testing.T) {
	const p = "女孩站在窗前，镜头缓慢推近她的眼睛。她举起相机，把镜头对准街道，轻声说：“镜头推近她的眼睛。”不要让镜头跟到街对面。"
	got, _ := composed(t, "固定机位拍她的动作", p, nil)
	for _, want := range []string{"焦点落在她的眼睛", "把镜头对准街道", "镜头推近她的眼睛。", "不要让镜头跟到街对面。"} {
		if !strings.Contains(got, want) {
			t.Error(want, got)
		}
	}
}

func TestPhotographyRespectsRestrictedFraming(t *testing.T) {
	for _, tc := range []struct{ q, p, want string }{
		{"只拍背影", "女孩在海边向前走。", "肩线"},
		{"全程纯剪影", "女孩望着远方。", "轮廓"},
		{"只拍手做陶艺", "老师傅用手捏住陶泥的边缘。", "指尖"},
	} {
		got, _ := composed(t, tc.q, tc.p, nil)
		if !strings.Contains(got, tc.want) || containsAny(got, "眼窝", "眼睛", "眼神", "脸部", "鼻影", "嘴部") {
			t.Error(tc.q, got)
		}
	}
}

func TestCreativePassKeepsAuthoredLanguageAndNarrowEdits(t *testing.T) {
	const p = "镜头1：女生在门口抬头。\n镜头2：男生看向街角。"
	raw := timedReply(map[string]any{"kind": "video", "prompt": p, "duration": 15})
	for _, q := range []string{"只改镜头2的台词", "请给我英文版提示词", "提示词只用英语", "提示词原样保留", "别改提示词，只看一下"} {
		if got := (AgentMemory{}).DesignPlan(raw, JobInput{Prompt: q}, nil, nil); got != raw {
			t.Error(q, got)
		}
	}
	_, fields := composed(t, "用英文对话，提示词用中文写", p, map[string]any{"light": "自然光"})
	if fields["light"] != "自然光" || fields["camera"] == nil {
		t.Fatal(fields)
	}
	_, fields = composed(t, "沿用原图的光线和色调，运镜自然些", p, nil)
	if fields["light"] != nil || fields["color"] != nil || fields["camera"] == nil {
		t.Error(fields)
	}
}

func TestCameraOnlyUsesSubjectsAlreadyInThatShot(t *testing.T) {
	for _, tc := range []struct{ q, p, first, next, avoid string }{
		{"绘本推荐短片", "镜头1、女孩走进书房，坐到凳子上。\n镜头2、她扶正绘本的封面。", "落座", "封面", "书"},
		{"拍一条香水广告", "镜头1、女孩站到窗边。\n镜头2、手指按下香水玻璃瓶的喷头，细小雾滴散开。", "眼睛", "雾滴", "反光"},
		{"厨房里的亲子短剧", "镜头1、母亲揭开锅盖。\n镜头2、两人抬眼对视。", "锅沿", "视线", "两人"},
	} {
		_, fields := composed(t, tc.q, tc.p, nil)
		cam, _ := fields["camera"].(string)
		first, second, ok := strings.Cut(cam, "镜头2")
		if !ok || !strings.Contains(first, tc.first) || strings.Contains(first, tc.avoid) || !strings.Contains(second, tc.next) {
			t.Error(tc.q, cam)
		}
	}
	for _, tc := range []struct{ q, p, want, avoid string }{
		{"制作单人短剧", "男人独自在沙发上等电话。", "近眼", "两人"},
		{"清晨古城，固定镜头", "古镇清晨，阳光擦过砖墙。", "纹理", "横移"},
		{"俯拍咖啡广告，开头隐去全貌", "镜头1、咖啡倒入杯中，液面泛起涟漪。\n镜头2、镜头拉远，露出整只杯子。", "俯拍", "侧面近景"},
	} {
		got, fields := composed(t, tc.q, tc.p, nil)
		if !strings.Contains(got, tc.want) || strings.Contains(got, tc.avoid) {
			t.Error(tc.q, fields["camera"], got)
		}
	}
}

func TestPhotographyNeverIntroducesExcludedObjects(t *testing.T) {
	for _, tc := range []struct{ q, p, want, avoid string }{
		{"只拍完整鲜果", "拍整颗橙子。禁止切开露出果肉，不能出现人物。", "表皮", "果肉"},
		{"只拍建筑，不要台灯", "古城的砖墙。禁止出现人物、灯笼。", "纹理", "灯笼"},
		{"拍摄书籍", "店员把一本书放在台面上，不翻开书页。", "书名", "翻起"},
		{"真实自然", "男生看向镜头。\n【禁止项】食物、书名、玻璃杯", "眼神", "书"},
		{"一镜到底", "机位固定，男孩站在屋檐下，不要推镜。", "固定机位", "缓慢靠近"},
	} {
		got, _ := composed(t, tc.q, tc.p, nil)
		_, added, _ := strings.Cut(got, "【光线】")
		if strings.Contains(added, tc.avoid) || !strings.Contains(added, tc.want) {
			t.Error(tc.q, got)
		}
	}
}
