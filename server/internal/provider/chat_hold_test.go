package provider

import (
	"doubo/server/internal/billing"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"doubo/server/internal/vision"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// What a turn is held for covers its system prompt with any skill, leaving
// room for the account note (credits, recent works, a 抖音 account).
func TestTheSystemPromptFitsTheHold(t *testing.T) {
	s, ctx := store.NewMemory(), t.Context()
	const note = 2500
	for i, sk := range slices.Concat(core.AgentSkills, core.AgentSkills) {
		j := core.NewJob("u", core.NewID(), core.JobInput{Kind: "chat", SessionID: "proj", Prompt: "做一条视频", AgentTurn: &core.AgentTurn{Skills: []string{sk.ID}, Card: i < len(core.AgentSkills), Film: true, Post: &core.PostTools{Erase: true, Hear: true, Dub: true, Translate: true, Separate: true}}})
		system, _ := sessionSystem(ctx, s, j, core.AgentSession{Skill: "general", Skills: []string{sk.ID}, Assets: []string{}})
		if n := len([]rune(system)); n+note+pictureNotesMax > billing.ChatSystemChars {
			t.Fatalf("%s: system prompt %d characters, held for %d", sk.ID, n, billing.ChatSystemChars-note)
		} else if sk.ID == "adfilm" {
			t.Log(n+note+pictureNotesMax, "of", billing.ChatSystemChars)
		}
	}
}

// A part of a long drama brings its rules, the outline and the last prompt:
// they take the room of earlier turns, not more than a turn is held for.
func TestAPartOfADramaFitsTheHold(t *testing.T) {
	d := filmProjectOf(t)
	parts := []any{}
	for i := range 12 {
		parts = append(parts, map[string]any{"title": "第" + strconv.Itoa(i+1) + "幕", "seconds": 30, "story": strings.Repeat("林晚推门走进雨里，", 7)})
	}
	film := map[string]any{"title": "雨夜来电", "cast": rainFilm["cast"], "parts": parts}
	prompt := strings.Repeat("林晚沿着湿漉漉的街道往前跑，镜头跟在身后。", 60)
	for part := 1; part <= 7; part++ {
		j := d.ask("接着拍下一段")
		if part == 1 {
			j.Input.Prompt = "做一个6分钟的短剧"
		}
		d.save(j, filmPlan(map[string]any{"prompt": prompt, "part": part, "film": film}))
		made := d.make(part, prompt)
		if part > 4 && part < 7 { // worked over since, in every way
			lines := slices.Repeat([]core.PostLine{{Text: strings.Repeat("你等等我", 5), To: 2}}, 8)
			d.post(core.PostEdit{Clips: []core.PostClip{{From: 1, To: 9}, {From: 12, To: 29}}, Effects: strings.Repeat("雨声和脚步声", 20), Narration: strings.Repeat("那一夜雨很大", 30), Title: "雨夜来电", Look: []string{"bright", "warm"},
				Levels: core.PostLevels{Own: 1.5, Effects: 0.5}, Logo: &core.PostLogo{Text: "豆播剧场"}, Subtitles: &core.PostSubtitles{Lines: lines, Position: "top", Size: "large"}}, 25, made)
		}
	}
	// The part before is seen whole, and 后期 is told of as well.
	shots := []vision.Moment{}
	for range 12 {
		shots = append(shots, vision.Moment{What: strings.Repeat("她跑过积水的街口", 12), Speech: strings.Repeat("你等等我", 30)})
	}
	for i := range 9 {
		page, _ := d.JobPage(t.Context(), core.JobQuery{User: "u", Session: "proj", Kind: "video", Page: 1, Size: 10})
		d.reads[core.ResultID(page.Items[i].ID)] = vision.Reading{Shots: shots, End: vision.Ending{State: strings.Repeat("她站在画面右侧", 28), Scene: strings.Repeat("雨夜街口", 25)}}
	}
	for _, q := range []string{"接着拍下一段", "接着拍下一段，再看看第6段怎么样，加个字幕", "看看每一段有没有问题，拼成完整一部", "看看第6段怎么样，剪掉停顿，加个叠化转场和片尾淡出", "看完第6段，帮我精修成可以直接发布的成片"} {
		for _, sk := range core.AgentSkills {
			j := d.reelAsk(q)
			j.Input.AgentTurn.Skills = []string{sk.ID}
			j = reelTurn(t.Context(), d, filmTurn(t.Context(), d, j, true))
			body := map[string]any{"messages": []any{map[string]any{"role": "user", "content": j.Input.Prompt}}}
			if err := chatHistory(t.Context(), d, j, body, nil); err != nil || filmStep(j) == nil && !reelOf(j).Told {
				t.Fatal(err, filmStep(j))
			}
			total := 0
			for _, m := range body["messages"].([]any) {
				switch m := m.(type) {
				case map[string]string:
					total += len([]rune(m["content"]))
				case map[string]any:
					total += len([]rune(m["content"].(string)))
				}
			}
			if held := billing.ChatSystemChars + historyRunes + 1000; total > held {
				t.Errorf("%s %s: %d characters, held for %d", q, sk.ID, total, held)
			} else if sk.ID == "drama" {
				t.Log(q, total, "of", held)
			}
		}
	}
}
