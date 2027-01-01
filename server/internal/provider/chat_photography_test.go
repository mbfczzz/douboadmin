package provider

import (
	"doubo/server/internal/core"
	"encoding/json"
	"strings"
	"testing"
)

func TestNewShotDesignSurvivesTheSavedPlan(t *testing.T) {
	const q = "用@图片2的店员拍15秒推荐绘本的视频。全程右侧冷白窗光，固定机位。"
	const pr = "【约束】@图片2只指定店员。\n镜头1、店员扶正绘本封面，开口问：“看见那颗星星了吗？”\n镜头2、固定近景，店员翻开绘本，镜头跟到指尖落下的位置。"
	answer := filmPlan(map[string]any{"duration": 15, "prompt": pr, "light": "左侧暖光", "color": "高级感", "camera": "缓慢推镜"})
	for _, turn := range []*core.AgentTurn{nil, {Plain: true}, {Card: true, Skills: []string{"product"}}} {
		s := story(t)
		j := s.turn(q, "actor")
		j.Input.AgentTurn = turn
		videoModel(t, s, "broad", 2000)
		got := markedPlan(t.Context(), s, j, answer)
		prompt := savedPrompt(t, got)
		for _, part := range []string{"@图片2", "看见那颗星星了吗？", "镜头1（00—", "15秒）", "【光线】", "右侧冷白窗光", "【色彩】", "【运镜】", "固定机位", "书名"} {
			if strings.Count(prompt, part) != 1 {
				t.Errorf("missing or repeated %q in %s", part, prompt)
			}
		}
		for _, part := range []string{"@图片1", "@视频", "左侧暖光", "镜头跟到", "缓慢推镜", "【衔接】"} {
			if strings.Contains(prompt, part) {
				t.Error(part, prompt)
			}
		}
		s.save(j, got)
		next := s.turn("只改台词为“你看见月亮了吗？”，其他不变")
		next.Input.AgentTurn = turn
		draft := filmPlan(map[string]any{"duration": 15, "prompt": strings.ReplaceAll(pr, "看见那颗星星了吗？", "你看见月亮了吗？"), "light": "改用直射的顶光", "color": "蓝绿色为主", "camera": "镜头向前推近"})
		saved := markedPlan(t.Context(), s, next, draft)
		if updated := savedPrompt(t, saved); !strings.Contains(updated, "你看见月亮了吗？") || !strings.Contains(updated, "右侧冷白窗光") ||
			strings.Contains(updated, "直射的顶光") || strings.Contains(updated, "蓝绿色") || strings.Contains(updated, "向前推近") {
			t.Errorf("reply lost the chosen look: %s", updated)
		}
	}
}

func TestCreativePromptInRequestAndCompatibleModelRoom(t *testing.T) {
	const q = "给一个右侧冷白窗光下的玻璃瓶喷雾拍一条15秒香水广告。"
	const pr = "拍一段喷雾广告。手压下喷头，雾滴从玻璃瓶口喷出。"
	s := story(t)
	j := s.turn(q)
	j.Input.AgentTurn = &core.AgentTurn{Card: true, Skills: []string{"adfilm"}}
	system, _ := sessionSystem(t.Context(), s, j, s.session)
	for _, want := range []string{"【拍摄取舍】", "【广告创意】", "雾滴", "【时间与三行】", "停稳"} {
		if !strings.Contains(system, want) {
			t.Error(want)
		}
	}
	answer := filmPlan(map[string]any{"duration": 15, "prompt": pr})
	videoModel(t, s, "normal", 2000)
	videoModel(t, s, "limited", len([]rune(pr))+10)
	if got := savedPrompt(t, markedPlan(t.Context(), s, j, answer)); got != pr {
		t.Fatal(got)
	}
	videoModel(t, s, "limited", len([]rune(pr))-1)
	saved := markedPlan(t.Context(), s, j, answer)
	got := savedPrompt(t, saved)
	for _, want := range []string{"【光线】", "雾滴穿过亮区", "【色彩】", "【运镜】", "喷出的瞬间"} {
		if !strings.Contains(got, want) {
			t.Error(want, got)
		}
	}
	var p struct{ Prompt, Camera, Light, Color string }
	if err := json.Unmarshal([]byte(planBlock.FindStringSubmatch(core.WithoutTimes(saved))[2]), &p); err != nil || p.Prompt != pr || p.Camera == "" || p.Light == "" || p.Color == "" {
		t.Error(err, p)
	}
}

func TestNewCameraUsesTheUsersExistingClock(t *testing.T) {
	s := story(t)
	videoModel(t, s, "available", 2000)
	j := s.turn("拍12秒的短片。\n【0～4 秒】推开房门。\n【4～12 秒】走进大厅。")
	raw := filmPlan(map[string]any{"duration": 12, "prompt": "镜头1、客房的门被推开。\n镜头2、镜头跟拍男生走进大厅。"})
	got := savedPrompt(t, markedPlan(t.Context(), s, j, raw))
	for _, part := range []string{"镜头1（00—04秒）", "镜头2（04—12秒）", "【光线】", "【色彩】", "【运镜】", "跟拍男生"} {
		if strings.Count(got, part) != 1 {
			t.Error(part, got)
		}
	}
}
