package provider

import (
	"doubo/server/internal/billing"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"strings"
	"testing"
)

// 复刻模式 in the Agent: while a 原片复刻 model can edit the project's video,
// a turn that names it is told what it is; asked for, the plan is one of
// 编辑模式 made that way, led by where to confirm it and how long it takes;
// asked about, it is answered in words. No other turn hears of it, and with
// no such model the same words do what they did before.
func TestTheAgentMakesARecastWhereItIsNamed(t *testing.T) {
	s, ctx := store.NewMemory(), t.Context()
	addReferenceModel(t, s)
	for id, kind := range map[string]string{"p1": "image/jpeg", "v1": "video/mp4"} {
		_, _ = s.Put(ctx, "assets", core.Record{ID: id, Owner: "u", Data: core.Data(map[string]string{"type": kind})}, 0)
	}
	session := core.AgentSession{Skill: "general", Skills: []string{"general"}, Assets: []string{"p1", "v1"}}
	_, _ = s.Put(ctx, "agent_sessions", core.Record{ID: "proj", Owner: "u", Data: core.Data(session)}, 0)
	ways := []string{core.RecastSwap, core.RecastMotion}
	both := []core.RecastModel{{Name: "原片复刻", Ways: ways, From: 4, To: 30, Fits: true}, {Name: "原片复刻 Lite", Ways: ways, From: 4, To: 15, Fits: true}}
	turn := func(prompt string, recasts []core.RecastModel) core.Job {
		t := &core.AgentTurn{Skills: []string{"general"}, Recasts: recasts, Editors: []string{"HappyWan 编辑", "原片复刻"}, EditVideos: []string{"视频1"}}
		return core.NewJob("u", core.NewID(), core.JobInput{Kind: "chat", SessionID: "proj", Prompt: prompt, AgentTurn: t})
	}
	recastTip := core.RecastTip(`"recast":"object_swap"`, both, false)
	if !strings.Contains(recastTip, "确认模型是「原片复刻」或「原片复刻 Lite」再生成") {
		t.Fatal(recastTip)
	}
	const note, edits, whole, asks, remake = "【复刻模式】可用的编辑模型里有原片复刻：原片复刻（物体替换、动作迁移、原片 4–30 秒）；原片复刻 Lite（物体替换、动作迁移、原片 4–15 秒）。", "【本轮编辑模式】", "【本轮整人替换】", "【本轮复刻模式】", "【本轮参考复刻】"
	plan := "```plan\n" + `{"kind":"video","prompt":"女主走进咖啡店，转身微笑。","editVideo":"@视频1","recast":"creative_recast","faceReplacement":{"videoMode":"motion","faces":[{"role":"女主","image":"图片1"}]}}` + "\n```"
	for _, c := range []struct {
		prompt       string
		recasts      []core.RecastModel
		has, without []string // of the system prompt
		way          string   // of the plan
		tip          string   // that leads the reply
	}{
		{"用复刻模式把视频里的女主换成图片1的人", both, []string{note, edits}, []string{whole, asks, remake}, core.RecastSwap, recastTip},
		{"动作迁移：让图片1的人照着视频里女主的动作跳", both, []string{note, edits}, []string{whole, asks, remake}, core.RecastMotion, recastTip},
		{"把视频里的女主换成图片1的人", both, []string{whole}, []string{note, asks}, "", core.ReferenceTip}, // not named: as any swap
		{"用复刻模式把视频里的女主换成图片1的人", nil, []string{whole}, []string{note, asks}, "", core.ReferenceTip},
		{"不用复刻模式，编辑原片把女主换成图片1的人", both, nil, []string{note, asks}, "", ""},
	} {
		j := turn(c.prompt, c.recasts)
		system, _ := sessionSystem(ctx, s, j, session)
		for _, want := range c.has {
			if !strings.Contains(system, want) {
				t.Errorf("%q: not told %s", c.prompt, want)
			}
		}
		for _, not := range c.without {
			if strings.Contains(system, not) {
				t.Errorf("%q: told %s", c.prompt, not)
			}
		}
		got := markedPlan(ctx, s, j, "好的。\n"+plan)
		if strings.Contains(got, "creative_recast") || strings.Contains(got, `"recast":"`+c.way+`"`) != (c.way != "") || c.way == "" && strings.Contains(got, `"recast"`) {
			t.Errorf("%q: the plan's way: %s", c.prompt, got)
		}
		if c.tip != "" && strings.Count(got, c.tip) != 1 || c.tip != recastTip && strings.Contains(got, recastTip) || c.way != "" && strings.Contains(got, core.ReferenceTip) {
			t.Errorf("%q: led by: %s", c.prompt, got)
		}
		if c.way != "" && (!strings.Contains(got, `"editMode":true`) || !strings.Contains(got, `"editPrompt":"编辑@视频1`)) {
			t.Errorf("%q: not a plan of 编辑模式: %s", c.prompt, got)
		}
	}
	// Asked about, it is answered: told what it is, and not to write a plan of another kind.
	for _, q := range []string{"复刻模式是什么，怎么用", "复刻模式和参考模式有什么区别", "复刻模式要等多久"} {
		if system, _ := sessionSystem(ctx, s, turn(q, both), session); !strings.Contains(system, note) || !strings.Contains(system, asks) || strings.Contains(system, remake) || strings.Contains(system, edits) {
			t.Errorf("%q: %v %v", q, strings.Contains(system, note), strings.Contains(system, asks))
		}
	}
	for _, q := range []string{"做一条奶茶广告", "复刻这条视频", "一键复刻是什么"} {
		if system, _ := sessionSystem(ctx, s, turn(q, both), session); strings.Contains(system, note) || strings.Contains(system, asks) {
			t.Errorf("%q hears of 复刻模式", q)
		}
	}
	if system, _ := sessionSystem(ctx, s, turn("复刻模式是什么，怎么用", nil), session); strings.Contains(system, "【复刻模式】") || strings.Contains(system, asks) {
		t.Error("told of it where no such model is there")
	}
	// A mini-program with 复刻模式 as a way of its own: told that its card opens on it.
	own := turn("用复刻模式把视频里的女主换成图片1的人", both)
	own.Input.AgentTurn.RecastOwn = true
	if system, _ := sessionSystem(ctx, s, own, session); !strings.Contains(system, "方案卡会自动选好「复刻模式」") || strings.Contains(system, "「编辑模式」里确认模型") {
		t.Error("a card with 复刻模式 is not told of it")
	}
	if got := markedPlan(ctx, s, own, "好的。\n"+plan); !strings.Contains(got, "方案卡已选好「复刻模式」") || strings.Contains(got, recastTip) || !strings.Contains(got, `"recast":"object_swap"`) {
		t.Error(got)
	}
	// No video of the project is one for it yet (none uploaded, or too long): still told what it is, and to say what is missing.
	idle := []core.RecastModel{{Name: "原片复刻", Ways: ways, From: 4, To: 30}}
	for _, q := range []string{"复刻模式怎么用", "用复刻模式把视频里的女主换成图片1的人"} {
		j := turn(q, idle)
		j.Input.AgentTurn.Editors, j.Input.AgentTurn.EditVideos = nil, nil
		system, _ := sessionSystem(ctx, s, j, session)
		if !strings.Contains(system, "原片复刻（物体替换、动作迁移、原片 4–30 秒）") || !strings.Contains(system, asks) || strings.Contains(system, edits) || strings.Contains(system, remake) ||
			strings.Contains(system, "【本轮人物替换】") {
			t.Errorf("%q with no video for it: %v %v", q, strings.Contains(system, asks), strings.Contains(system, edits))
		}
	}
	// A reply that already leads with it is not led again.
	said := markedPlan(ctx, s, turn("用复刻模式把视频里的女主换成图片1的人", both), recastTip+"\n\n好的。\n"+plan)
	if strings.Count(said, recastTip) != 1 || !strings.Contains(said, `"recast":"object_swap"`) {
		t.Error(said)
	}
	// No picture goes with it: asked for one, no card.
	bare := "```plan\n" + `{"kind":"video","prompt":"编辑@视频1。把杯子换成红色","editVideo":"@视频1"}` + "\n```"
	if got := markedPlan(ctx, s, turn("用复刻模式把视频里的杯子换成红色", both), bare); strings.Contains(got, "```plan") || !strings.Contains(got, "必须带一张参考图") {
		t.Error(got)
	}
}

// Speaking of 复刻模式 adds little to what a turn sends (its hold is not
// raised for it): the note, and for a question the line that says to answer.
func TestARecastTurnAddsLittle(t *testing.T) {
	s, ctx := store.NewMemory(), t.Context()
	_, _ = s.Put(ctx, "assets", core.Record{ID: "v1", Owner: "u", Data: core.Data(map[string]string{"type": "video/mp4"})}, 0)
	swaps := []string{core.RecastSwap, core.RecastMotion}
	all := []core.RecastModel{{Name: "原片复刻", Ways: swaps, From: 4, To: 30, Fits: true}, {Name: "原片复刻 Lite", Ways: swaps, From: 4, To: 15, Fits: true},
		{Name: "原片复刻 创意改写", Ways: []string{core.RecastCreative}, From: 4, To: 30, Fits: true}}
	for _, sk := range core.AgentSkills {
		for _, q := range []string{"用复刻模式把视频里的女主换成图片1的人", "复刻模式是什么，怎么用"} {
			size := func(recasts []core.RecastModel) int {
				turn := &core.AgentTurn{Skills: []string{sk.ID}, Film: true, Editors: []string{"HappyWan 编辑", "原片复刻", "原片复刻 Lite", "原片复刻 创意改写"}, EditVideos: []string{"视频1"}, Recasts: recasts, RecastOwn: true, // the longer of the two notes
					Post: &core.PostTools{Erase: true, Hear: true, Dub: true, Translate: true, Separate: true}}
				j := core.NewJob("u", core.NewID(), core.JobInput{Kind: "chat", SessionID: "proj", Prompt: q, AgentTurn: turn})
				system, _ := sessionSystem(ctx, s, j, core.AgentSession{Skill: "general", Skills: []string{sk.ID}, Assets: []string{"v1"}})
				if strings.Contains(system, "【复刻模式】") != (recasts != nil) {
					t.Fatalf("%s %q: told of 复刻模式: %v", sk.ID, q, recasts == nil)
				}
				return len([]rune(system))
			}
			if more := size(all) - size(nil); more > 380 {
				t.Errorf("%s %q: %d characters more", sk.ID, q, more)
			} else if sk.ID == "general" {
				t.Log(q, more, "more, of", billing.ChatSystemChars)
			}
		}
	}
}
