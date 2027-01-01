package core

import (
	"strings"
	"testing"
)

func TestLockedCameraIsConsistentInPromptAndPreview(t *testing.T) {
	for _, tc := range []struct{ q, move, avoid string }{
		{"固定镜头，不要推拉", "镜头从走廊缓慢推进到女孩面前。", "推进到"},
		{"摄影机全程固定", "摄影机绕女孩半圈，逐渐靠近。", "绕女孩"},
		{"不要移动镜头", "镜头缓慢推近女孩的眼睛。", "推近女孩"},
		{"镜头别动，手动", "镜头慢慢横移。", "横移"},
		{"只要静止画面，不要推拉摇移", "镜头向左轻轻平移。", "平移"},
		{"锁定机位", "镜头从中景慢慢推成特写。", "推成特写"},
		{"固定俯拍", "镜头后拉。", "后拉"},
	} {
		const hold = "女孩把风筝推近镜头。"
		const line = "镜头向左轻轻平移。"
		const scene = "@图片1中的女孩在操场上拉紧手里的风筝线，等风慢慢停下来。" + hold
		for _, body := range []string{scene, scene + tc.move} {
			got, m := composed(t, tc.q, body, map[string]any{
				"camera": tc.move, "shots": []map[string]any{
					{"time": "0-15秒", "scene": hold + tc.move, "line": line, "asset": "@图片1", "extra": true},
				},
			})
			shot := m["shots"].([]any)[0].(map[string]any)
			if containsAny(got, tc.avoid) || !strings.Contains(got, "固定") || !strings.Contains(got, hold) ||
				strings.Contains(shot["scene"].(string), tc.avoid) || shot["line"] != line || shot["asset"] != "@图片1" || shot["extra"] != true {
				t.Error(tc.q, got, shot)
			}
		}
	}
	for _, q := range []string{"取消锁定机位", "不要固定俯拍", "先固定机位，随后跟拍人物", "开头镜头别动，第二镜缓慢推近", "不要静止画面"} {
		if fixedView(q) {
			t.Error(q)
		}
	}
}

func TestRestrictedViewInLightingAndFocus(t *testing.T) {
	for _, tc := range []struct{ q, p, term string }{
		{"不露脸，只拍鞋子", "女孩沿着长廊走过去。", "鞋面"},
		{"只拍手里的商品，不拍人脸", "女孩举起商品包装。", "商品"},
		{"只露双手", "女孩低头做手工。", "指尖"},
		{"演员走上台，全程不露脸", "女孩在台上转身，抬头。", "轮廓"},
		{"女孩在窗前，只要轮廓剪影", "女孩缓缓抬头。", "轮廓"},
		{"只拍背影", "女孩在路边停住。", "肩线"},
	} {
		for _, stale := range []map[string]any{nil, {"camera": "镜头推到人物近眼。", "light": "眼窝保留眼神光。", "color": "脸部保留自然肤色。"}} {
			got, _ := composed(t, tc.q, tc.p, stale)
			if !strings.Contains(got, tc.term) || containsAny(got, "眼窝", "鼻影", "眼睛", "近眼", "嘴部", "眼神", "双眼", "脸部") {
				t.Errorf("%s %s", tc.q, got)
			}
		}
	}
	for _, q := range []string{"不要只拍手", "不要纯剪影", "不是只要背影", "别只拍鞋子", "最后一镜只拍背影", "第一镜不露脸，第二镜要特写", "只拍手机", "只拍手表", "只拍手工制作", "不露怯", "不要遮脸", "不要让脸变形", "角色说：“我不露脸。”"} {
		if v := restrictedFrame(visualFacts(q)); v != "" {
			t.Error(q, v)
		}
	}
}
func TestUnreadablePageIsNotARequestToRemoveCaptionsOnly(t *testing.T) {
	const p = "她从一旁拿起一本书，翻开书页。"
	for _, q := range []string{"不要出现任何文字", "全程只拍纸张纹理，禁止出现可读的文字", "画面里不能有字"} {
		got, _ := composed(t, q, p, map[string]any{"camera": "书名最清楚。", "light": "光线避开字面。"})
		if !strings.Contains(got, "纸") || containsAny(got, "字面", "书名", "文字最清楚") {
			t.Error(q, got)
		}
	}
	for _, q := range []string{"不要加字幕", "不要出现字幕", "别加画面字幕和水印", "画面不要出现电话号码，保留书名", "她说：“不要出现任何文字。”"} {
		got, _ := composed(t, q, p, nil)
		if !strings.Contains(got, "书名") {
			t.Error(q, got)
		}
	}
}
