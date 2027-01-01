package core

import (
	"strings"
	"testing"
)

func TestExplicitLightAndCameraOverridesStaleFields(t *testing.T) {
	for _, tc := range []struct{ field, ask, stale, want, avoid string }{
		{"light", "不要暖光", "从左侧照入暖黄色灯光。", "光", "暖"},
		{"light", "雨夜场景，不要暖色灯", "室内用暖色灯光。", "夜", "暖"},
		{"light", "不要逆光，脸别黑", "以强烈的逆光勾出脸部。", "光", "逆光"},
		{"light", "不要硬光", "硬光从上方打在脸上。", "光", "硬光"},
		{"light", "清晨的侧光", "午后的侧光照在肩上。", "清晨", "午后"},
		{"light", "时间改成白天，阳光照进窗户", "深夜的冷月光照亮眉骨。", "窗", "深夜|月光"},
		{"light", "不用台灯，用自然窗光", "床头的台灯是唯一主光。", "窗", "台灯"},
		{"light", "只调整光线，改用右侧窗光", "正面柔光照亮面部。", "右侧窗光", "正面"},
		{"light", "全程不要用顶光，用左侧的自然光", "顶光从上方落在鼻梁。", "左侧", "顶光"},
		{"color", "不要黑白片，要彩色的", "整片黑白，用灰阶分离亮暗。", "色", "黑白|灰阶"},
		{"color", "换成纯黑白影像", "画面以蓝灰色与金黄色为主。", "灰阶", "蓝灰|金黄"},
		{"camera", "不许用推镜，保持定机位", "镜头从远处推到脸上。", "固定", "推到"},
		{"camera", "全程固定机位", "从侧面绕人物一周。", "固定", "绕人物"},
		{"camera", "只要固定的俯拍镜头", "平视近景。", "俯拍", "平视"},
		{"camera", "不要平视，改成俯拍", "镜头平视脸部。", "俯拍", "平视"},
		{"camera", "不要跟拍，固定画面", "从正面一直跟拍。", "固定", "跟拍"},
		{"camera", "全程只许侧移，不要环绕", "跟拍人物，再环绕到后方。", "侧移", "环绕|跟拍"},
		{"camera", "不要手持，跟拍要稳", "手持跟拍，轻微呼吸晃动。", "跟拍", "手持|晃动"},
	} {
		p, fields := composed(t, tc.ask, "女孩站在窗边，抬头望向远方。", map[string]any{tc.field: tc.stale})
		got, _ := fields[tc.field].(string)
		if !strings.Contains(got, tc.want) || containsAny(got, strings.Split(tc.avoid, "|")...) || !strings.Contains(p, got) {
			t.Errorf("%s: %s", tc.ask, p)
		}
	}
}

func TestVisualRestrictionsStayWithTheirShot(t *testing.T) {
	const light = "第一镜靠右侧的窗光交代空间，第二镜暖光照亮桌边。"
	const camera = "第一镜平视跟拍，第二镜停在书桌上方俯拍。"
	const color = "黑白花纹的衣料有细密的起伏，明度比背景高一档。"
	for _, q := range []string{
		"第一镜不要暖光，第二镜保留台灯的暖光",
		"第一镜不要俯拍，第二镜再从上方俯拍",
		"主角说：“全程固定机位，不要暖光，画面改成黑白。”",
		"她穿着黑白花纹的衣服，手持一本书。",
		"整体布光、构图和色彩不变",
	} {
		_, fields := composed(t, q, "镜头1：女孩走到桌前。\n镜头2：她把书放在桌上。", map[string]any{"light": light, "camera": camera, "color": color})
		if fields["camera"] != camera || fields["light"] != light || fields["color"] != color {
			t.Error(q, fields)
		}
	}
}
