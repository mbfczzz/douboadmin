package provider

import (
	"strings"
	"testing"
)

func TestRemakeKeepsReferenceOnFollowup(t *testing.T) {
	s := story(t)
	original := s.turn("复刻@视频2，动作跟随原片", "source")
	first := markedPlan(t.Context(), s, original, memoryPlan("参考@视频2，舞者抬手。"))
	s.save(original, first)
	system := func(q string) string {
		body := map[string]any{"messages": []any{map[string]string{"role": "user", "content": q}}}
		if err := chatHistory(t.Context(), s, s.turn(q), body, nil); err != nil {
			t.Fatal(err)
		}
		return body["messages"].([]any)[0].(map[string]string)["content"]
	}
	if !strings.Contains(system("继续，只改一下结尾"), "【本轮参考复刻】") {
		t.Fatal("reference mode lost in instructions")
	}
	for _, prompt := range []string{"编辑@视频2。舞者抬手。", "舞者抬手。"} {
		got := markedPlan(t.Context(), s, s.turn("继续，只改一下结尾"), memoryPlan(prompt))
		if !strings.Contains(got, "参考@视频2") || strings.Contains(got, "编辑@视频") || strings.Contains(got, `"editVideo"`) {
			t.Errorf("lost reference on followup: %s", got)
		}
	}
	for _, q := range []string{"继续，编辑原片", "继续，二创改编", "继续，做一张海报", "只用文字分镜，不带原片"} {
		if strings.Contains(system(q), "【本轮参考复刻】") {
			t.Errorf("wrongly inherited the previous mode for %q", q)
		}
	}
}

func TestAgentRoleBindingOnRevision(t *testing.T) {
	for _, confirmed := range []bool{false, true} {
		s := story(t)
		s.save(s.turn("主角用@图片2，背景用@图片1", "actor", "oldpic"), memoryPlan("主角参考@图片2，背景参考@图片1。"))
		if confirmed {
			gen := s.turn("主角用@图片1，背景用@图片2。", "actor", "oldpic")
			gen.Input.Kind, gen.Input.Purpose = "video", ""
			s.save(gen, "asset:done")
		}
		swapped := memoryPlan("主角用@图片1，背景用@图片2。")
		for _, q := range []string{"只改时长为10秒", "继续，把比例换成16:9", "继续，换个开头，其他保持不变"} {
			got := markedPlan(t.Context(), s, s.turn(q), swapped)
			if confirmed || strings.Contains(q, "开头") {
				if strings.Contains(got, "```plan") {
					t.Errorf("confirmed=%v %s accepted reversed roles: %s", confirmed, q, got)
				}
			} else if !strings.Contains(got, "主角参考@图片2，背景参考@图片1") || !strings.Contains(got, `"ratio":"16:9"`) && !strings.Contains(got, `"duration":10`) {
				t.Errorf("%s: a setting is put on the plan at hand, not refused: %s", q, got)
			}
		}
		for _, q := range []string{"继续，把主角和背景互换", "主角用@图片1，背景用@图片2", "新作品，按另一个创意来"} {
			if got := markedPlan(t.Context(), s, s.turn(q), swapped); !strings.Contains(got, "```plan") {
				t.Errorf("blocked explicit change %s: %s", q, got)
			}
		}
	}
}

func TestAgentPreviewRolesAgreeWithSubmittedPrompt(t *testing.T) {
	s := story(t)
	j := s.turn("主角用@图片2，背景用@图片1", "actor", "oldpic")
	for _, tc := range []struct {
		scene, asset string
		valid        bool
	}{
		{"主角参考@图片1走近镜头", "图片1", false},
		{"主角参考@图片2走近镜头", "图片2", true},
		{"先拍空镜，背景参考@图片1", "图片1", true},
		{"主角走近镜头", "图片1", true},
	} {
		raw := "```plan\n" + `{"kind":"video","prompt":"主角用@图片2，背景用@图片1。镜头1：从远处走来。","shots":[{"scene":"` + tc.scene + `","asset":"` + tc.asset + `"}]}` + "\n```"
		got := markedPlan(t.Context(), s, j, raw)
		if strings.Contains(got, "```plan") != tc.valid {
			t.Errorf("%s: %s", tc.scene, got)
		}
	}
}

func TestAgentAnalysisOnlyVideoStaysOutOfFollowup(t *testing.T) {
	for _, q := range []string{"@视频2仅供分析，主角用@图片2。", "参考@视频2仅用于分析，主角用@图片2。", "用@视频2只用于理解，主角用@图片2。"} {
		t.Run(q, func(t *testing.T) {
			s := story(t)
			first := s.turn(q, "source", "actor")
			reply := markedPlan(t.Context(), s, first, memoryPlan("主角是@图片2。"))
			if !strings.Contains(reply, "```plan") {
				t.Fatal(reply)
			}
			s.save(first, reply)
			for _, p := range []string{"主角是@图片2。", "参考@视频2，主角是@图片2。"} {
				got := markedPlan(t.Context(), s, s.turn("继续，调整结尾"), memoryPlan(p))
				if strings.Contains(got, "```plan") && strings.Contains(got, "@视频2") {
					t.Errorf("reintroduced analysis clip: %s", got)
				}
				if !strings.Contains(p, "@视频2") && !strings.Contains(got, "```plan") {
					t.Error("lost valid card", got)
				}
			}
			if got := markedPlan(t.Context(), s, s.turn("继续修改，恢复原视频"), memoryPlan("主角是@图片2。")); !strings.Contains(got, "@视频2") {
				t.Error("explicit restoration failed", got)
			}
		})
	}
}

func TestAgentSwitchReferenceClip(t *testing.T) {
	s := story(t)
	s.save(s.turn("用@视频1做参考", "old"), memoryPlan("编辑@视频1。"))
	for _, question := range []string{"继续复刻，不用@视频1，改用@视频2", "继续修改，不用@视频1，改用@视频2", "把@视频1换成@视频2，其他不变"} {
		got := markedPlan(t.Context(), s, s.turn(question), memoryPlan("编辑@视频2。"))
		if !strings.Contains(got, "```plan") || !strings.Contains(got, "@视频2") {
			t.Errorf("%s: %s", question, got)
		}
		wrong := markedPlan(t.Context(), s, s.turn(question), memoryPlan("编辑@视频1。"))
		if strings.Contains(wrong, "```plan") {
			t.Error("accepted old source", wrong)
		}
	}
}

func TestConfirmedShortImageLabelReturnsToProjectNumber(t *testing.T) {
	s := story(t)
	gen := s.turn("主角用@图１。", "actor")
	gen.Input.Kind, gen.Input.Purpose = "video", ""
	s.save(gen, "asset:done")
	q := s.turn("按上次确认的版本，只改开头")
	got := markedPlan(t.Context(), s, q, memoryPlan("窗边近景。"))
	if !strings.Contains(got, "@图片2") || strings.Contains(got, "@图片1") {
		t.Fatal(got)
	}
}
