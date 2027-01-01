package provider

import (
	"doubo/server/internal/core"
	"encoding/json"
	"strings"
	"testing"
)

const dawnSchedule = "用视频1作风格参考，图片1用于人物。\n镜头一｜窗边（0～6秒）\n镜头二｜手表（6～12秒）\n镜头三｜出门（12～18秒）\n镜头四｜小桥（18～24秒）"
const dawnPrompt = "参考@视频1的场景与光线，@图片1为男生。\n镜头1、他拉开窗帘。\n镜头2、他抬起手腕看表。\n镜头3、他推开房门。\n镜头4、他走过小桥。"

func timedProject(t *testing.T, long bool) *projectStory {
	t.Helper()
	s := story(t)
	ctx := t.Context()
	old, err := s.Get(ctx, "assets", "old")
	if err != nil {
		t.Fatal(err)
	}
	old.Data = core.Data(map[string]any{"type": "video/mp4", "duration": 20, "width": 720, "height": 1280})
	if _, err = s.Put(ctx, "assets", old, old.Version); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		id      string
		cap     int
		lengths []int
	}{
		{"short", 25, []int{6, 12, 15}}, {"long", 15, []int{6, 12, 15, 24, 30}},
	} {
		if long {
			tc.cap = 25
		}
		row := core.Model{ID: tc.id, Name: tc.id, Key: "fake-" + tc.id, Kind: "video", Available: true, Published: true, Modes: []string{"omni_ref", "t2v"}, Durations: tc.lengths, Resolutions: []string{"720p"}, Ratios: []string{"9:16"}, ReferenceTypes: []string{"video", "image"}}
		row.Settings.RefLimits = map[string]float64{"omniRef.videoSeconds": float64(tc.cap)}
		if _, err = s.Put(ctx, "models", core.Record{ID: tc.id, Data: core.Data(row)}, 0); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func storyCard(t *testing.T, reply string) (int, []int, string) {
	t.Helper()
	var p struct {
		Duration int
		Prompt   string
		Film     core.Film
	}
	at := planBlock.FindStringSubmatch(reply)
	if len(at) < 3 || json.Unmarshal([]byte(at[2]), &p) != nil {
		t.Fatal(reply)
	}
	var lengths []int
	for _, part := range p.Film.Parts {
		lengths = append(lengths, part.Seconds)
	}
	return p.Duration, lengths, p.Prompt
}

func TestVisualSampleAcrossScheduleAndFurtherEdits(t *testing.T) {
	for _, long := range []bool{true, false} {
		s := timedProject(t, long)
		j := s.turn(dawnSchedule, "old", "oldpic")
		j.Input.AgentTurn = &core.AgentTurn{Film: true, Card: true, Skills: []string{"drama"}}
		answer := filmPlan(map[string]any{"prompt": dawnPrompt, "duration": 20})
		ctx := t.Context()
		got := markedPlan(ctx, s, filmTurn(ctx, s, j, false), answer)
		duration, parts, prompt := storyCard(t, got)
		if !strings.Contains(prompt, "@图片1") || !strings.Contains(prompt, "@视频1") {
			t.Error(got)
		}
		if long {
			if duration != 24 || len(parts) != 0 || !strings.Contains(got, "18-24秒") {
				t.Error(got)
			}
		} else if duration != 12 || len(parts) != 2 || parts[0]+parts[1] != 24 || strings.Contains(prompt, "小桥") || !strings.Contains(got, "小桥") {
			t.Error(got)
		}
		s.save(j, got)
		next := s.turn("不要按参考片的20秒来做，沿用原脚本时间")
		next.Input.AgentTurn = j.Input.AgentTurn
		revised := markedPlan(ctx, s, filmTurn(ctx, s, next, false), strings.Replace(answer, "好的。", "整条只有20秒。", 1))
		n, sections, pr := storyCard(t, revised)
		if duration != n || len(sections) != len(parts) || strings.Contains(revised, "整条只有20秒") || !strings.Contains(pr, "@视频1") {
			t.Error(revised)
		}
		if !long && strings.Contains(pr, "小桥") {
			t.Errorf("later scenes in part 1: %s", pr)
		}
	}
}

func TestDraftSplitRestoresVisualSampleOnlyWhenAlreadyBound(t *testing.T) {
	for _, q := range []string{"把视频分成两段拍", "把视频分成两段拍，不再使用视频1"} {
		s := timedProject(t, false)
		s.save(s.turn("出一条短片"), filmPlan(map[string]any{"duration": 24, "prompt": dawnPrompt}))
		j := s.turn(q)
		j.Input.AgentTurn = &core.AgentTurn{Film: true, Card: true}
		step := filmTurn(t.Context(), s, j, false)
		v := filmStep(step)
		if v == nil || v.Part != 1 {
			t.Fatal(q, v)
		}
		answer := filmPlan(map[string]any{"duration": 24, "part": 1, "prompt": "@图片1的男生拉开窗帘。", "film": core.Film{Title: "早晨", Parts: []core.FilmPart{{Title: "室内", Seconds: 24, Story: "他抬起手腕看表。"}, {Title: "室外", Seconds: 24, Story: "走过小桥。"}}}})
		got := markedPlan(t.Context(), s, step, answer)
		n, parts, prompt := storyCard(t, got)
		if n != 12 || len(parts) != 2 || parts[0]+parts[1] != 24 || strings.Contains(prompt, "@视频1") == strings.Contains(q, "不再使用") {
			t.Error(q, got)
		}
	}
}
