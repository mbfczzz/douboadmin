package provider

import (
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"strings"
	"testing"
)

func TestAdaptiveSkillOnWire(t *testing.T) {
	ctx := t.Context()
	for _, tc := range []struct{ skill, question, want, avoid string }{
		{"adfilm", "现在只做一张猫粮主图", "缩略图中也要清晰", "【广告创意】"},
		{"poster", "用这张主图拍一条猫粮广告片", "宠物食品的主角是食物", "技能：主图套图。"},
		{"talk", "只给我一句开场白，不要解释", "【本轮仅回复文字】", "【引导用户】"},
		{"optimize", "能不能做一条产品视频", "购买前的一个具体疑问", "【本轮仅回复文字】"},
		{"adfilm", "只改第一个镜头，其他不动", "这是局部修改", "【本轮仅回复文字】"},
		{"remake", "为什么这版没有换脸？", "本轮是咨询", "【本轮人物替换】"},
		{"variants", "选第二个，按这版做一条", "沿用用户选中那一项", "【本轮仅回复文字】"},
	} {
		t.Run(tc.skill+tc.question, func(t *testing.T) {
			session := core.AgentSession{Skill: "general", Skills: []string{tc.skill}}
			s := store.NewMemory()
			defer s.Close()
			_, err := s.Put(ctx, "agent_sessions", core.Record{ID: "s", Owner: "u", Data: core.Data(session)}, 0)
			if err != nil {
				t.Fatal(err)
			}
			job := core.NewJob("u", "test", core.JobInput{Kind: "chat", Purpose: "agent", SessionID: "s", Prompt: tc.question})
			system, _ := sessionSystem(ctx, s, job, session)
			if !strings.Contains(system, tc.want) || strings.Contains(system, tc.avoid) {
				t.Errorf("want %q (found %t) avoid %q (found %t)", tc.want, strings.Contains(system, tc.want), tc.avoid, strings.Contains(system, tc.avoid))
			}
			if strings.Contains(system, "【本轮仅回复文字】") {
				if got := markedPlan(ctx, s, job, memoryPlan("答复")); strings.Contains(got, "```plan") {
					t.Error(got)
				}
			}
			next, _ := sessionSystem(ctx, s, core.Job{UserID: "u", Input: core.JobInput{Prompt: "按我的素材写"}}, session)
			chosen, _ := core.AgentSkillByID(tc.skill)
			if !strings.Contains(next, chosen.Instruction) {
				t.Fatal("next turn lost user's selection")
			}
		})
	}
}

func TestAdviceDoesNotBecomeConfirmedChange(t *testing.T) {
	s := story(t)
	s.save(s.turn("拍15秒的干猫粮广告，9:16，720p", "actor"), memoryPlan("@图片2的猫在吃干粮"))
	s.save(s.turn("你觉得横屏4K怎么样，先别改"), "可以考虑。")
	titles := s.turn("只给我三个标题")
	titles.Input.AgentTurn = &core.AgentTurn{Skills: []string{"optimize"}}
	s.save(titles, strings.Repeat("一段只用于发布的长标题", 8))
	s.save(s.turn("我想知道重新开始会怎样？"), "可以另开项目。")
	job := s.turn("只改结尾，其他不变")
	system := history(t, s, job, nil)[0].(map[string]string)["content"]
	for _, cue := range []string{"颗粒纹理", "【广告创意】", "局部修改"} {
		if !strings.Contains(system, cue) {
			t.Error("lost context", cue)
		}
	}
	got := markedPlan(t.Context(), s, job, memoryPlan("猫走到窗边"))
	for _, cue := range []string{`"ratio":"9:16"`, `"resolution":"720p"`, "@图片2"} {
		if !strings.Contains(got, cue) {
			t.Error(got)
		}
	}
}
