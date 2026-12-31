package core

import (
	"strings"
	"testing"
)

func TestStaleCaptionOnlyRemovedFromKeepList(t *testing.T) {
	for note, want := range map[string]string{
		"口播台词与原字幕内容不变": "口播台词不变",
		"原片字幕和台词保持不变":  "台词保持不变",
		"保留场景、声音和字幕":   "保留场景和声音",
		"保留字幕":         "",
		"原字幕不变":        "",
		"字幕保持原样":       "",
		"保留商品包装文字":     "保留商品包装文字",
		"保留发型和服装":      "保留发型和服装",
		"台词：“保留原字幕。”":  "台词：“保留原字幕。”",
		"移除原片叠加字幕":     "移除原片叠加字幕",
	} {
		if got := dropCaptionKeep(note); got != want {
			t.Errorf("%s -> %s expected %s", note, got, want)
		}
	}
}

func TestNoCaptionWinsInBothModes(t *testing.T) {
	ref := faceReplacement{VideoMode: "motion", Faces: []faceReference{{Role: "女主", Image: "@图片1"}}}
	p := facePlan{EditVideo: "@视频1", EditNotes: "台词和原字幕内容不变，服装不变。"}
	for _, off := range []bool{true, false} {
		q := "用 iPhone 手机原相机拍摄风格，画面真实"
		if off {
			q += "，不要有口播字幕"
		}
		e := agentIdentityInstructions(p, ref, q, off)
		for _, reference := range []bool{true, false} {
			prompt, err := e.PersonPrompt(reference, 2000)
			if err != nil || strings.Count(prompt, "原相机") != 1 || !strings.Contains(prompt, "iPhone") || !strings.Contains(prompt, "台词") || strings.Contains(prompt, "原字幕内容不变") == off || strings.Contains(prompt, RemoveCaptionLine) != off {
				t.Error(off, reference, prompt, err)
			}
		}
	}
	for _, q := range []string{"不要用手机原相机", "台词：“我只用手机原相机拍摄。”", "不要用 iPhone 原相机拍摄风格", "用什么相机", "屏幕文字：手机原相机", "把手机换成新款手机"} {
		if got := cameraStyle(q, nil); got != "" {
			t.Error(q, got)
		}
	}
}
func TestExplanationReflectsActualAddress(t *testing.T) {
	raw := filmReply(map[string]any{"kind": "video", "duration": 15, "prompt": "镜头1：店长走来，点头，开口说：“赵总，您请坐。”\n镜头2：顾客入座。",
		"shots": []map[string]string{{"line": "赵总，您请坐。", "onCamera": "店长", "time": "0-15秒", "scene": "店长指向椅子"}}})
	for _, head := range []string{"店长只朝他点头、不称呼头衔。", "店长没有台词。", "店长没有喊职务。"} {
		after := ExplainCard(head + raw)
		if strings.HasPrefix(after, head) || PlanPrompt(after) != PlanPrompt(raw) {
			t.Error(after)
		}
	}
	for _, head := range []string{"主角没有台词。", "店长先不说话。", "如果店长不称呼头衔也可以。", "店长说：“现在不称呼头衔。”", "店长的第一秒不开口。", "店长在对方说话时不说话。", "店长没有台词吗？"} {
		if got := ExplainCard(head + raw); got != head+raw {
			t.Error(head, got)
		}
	}
}

func TestHonestVideoResolution(t *testing.T) {
	models := func() []Model { return []Model{{Resolutions: []string{"480p", "720p", "1080p"}}} }
	video := func(res string) string {
		return filmReply(map[string]any{"kind": "video", "resolution": res, "prompt": "镜头1：雨夜的街景。"})
	}
	for _, res := range []string{"720p", "4K"} {
		v := video(res)
		got := SayResolution("这版按4K生成。"+v, "原相机拍摄，超高清 4K，比例9:16。", models)
		if !strings.Contains(got, "不支持 4K") || !strings.Contains(got, `"resolution":"720p"`) || strings.Contains(got, "按4K生成") || PlanPrompt(got) != PlanPrompt(v) {
			t.Error(got)
		}
	}
	v := video("720p")
	for _, q := range []string{"别用4K", "台词：“4K更清楚。”", "一台4K电视", "原视频是4K，输出720p", "拍一部电影", "字幕里写4K", "型号X4K版", "不要4K，原始分辨率"} {
		if got := SayResolution(v, q, models); got != v {
			t.Errorf("%s -> %s", q, got)
		}
	}
	v = video("1080p")
	if got := SayResolution(v, "我要1080p", models); got != v {
		t.Fatal(got)
	}
}
