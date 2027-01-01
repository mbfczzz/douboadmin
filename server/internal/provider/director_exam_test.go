package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"doubo/server/internal/core"
	"doubo/server/internal/llm"
	"doubo/server/internal/store"
	"doubo/server/internal/vision"
)

// The Agent's exam: whole talks, as users have them, with a real chat model
// behind the real code. It costs money and is left out of ordinary test runs.
//
//	AGENT_EXAM_KEY=… go test ./internal/provider -run TestAgentExam -v -timeout 60m
//
// AGENT_EXAM_URL (https://api.deepseek.com), AGENT_EXAM_MODEL (deepseek-flash),
// AGENT_EXAM_THINK (low, high or none), AGENT_EXAM_READ=off for plans that the
// model does not read over, AGENT_EXAM_JUDGE (the model), AGENT_EXAM_ONLY
// (ids), AGENT_EXAM_OLD=1 for the way before package director, AGENT_EXAM_PASS
// (the share that has to pass, 0.85). See docs/agent-director.md.
//
// A fault that a user met becomes a case in testdata/agent_exam.json, with a
// text of our own. Cases are never answered by a rule for their wording.

type examCase struct {
	ID        string   `json:"id"`
	Materials []string `json:"materials"` // 图片1|人物照|what it shows, 视频1|seconds|what it shows, 音频1|seconds
	Skill     string   `json:"skill"`     // the one that the project is opened with
	Turns     []string `json:"turns"`
	Expect    expected `json:"expect"`
}

func examSetting(name, otherwise string) string {
	if v := os.Getenv("AGENT_EXAM_" + name); v != "" {
		return v
	}
	return otherwise
}

func TestAgentExam(t *testing.T) {
	key := os.Getenv("AGENT_EXAM_KEY")
	if key == "" {
		t.Skip("AGENT_EXAM_KEY is not set")
	}
	var cases []examCase
	raw, err := os.ReadFile("testdata/agent_exam.json")
	if err == nil {
		err = json.Unmarshal(raw, &cases)
	}
	if err != nil {
		t.Fatal(err)
	}
	FrameOf = examFrame
	t.Cleanup(func() { FrameOf = nil })
	client := &llm.Client{BaseURL: examSetting("URL", "https://api.deepseek.com"), Key: key}
	model, only := examSetting("MODEL", "deepseek-flash"), strings.Fields(strings.ReplaceAll(os.Getenv("AGENT_EXAM_ONLY"), ",", " "))
	cases = slices.DeleteFunc(cases, func(c examCase) bool { return len(only) > 0 && !slices.Contains(only, c.ID) })
	var mu sync.Mutex
	var wg sync.WaitGroup
	slots, passed := make(chan struct{}, 6), 0
	for _, c := range cases {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			replies, err := c.sit(t, client, model)
			faults := []string{fmt.Sprint(err)}
			if err == nil {
				faults = append(c.count(replies), c.judge(t.Context(), client, examSetting("JUDGE", model), replies)...)
			}
			mu.Lock()
			defer mu.Unlock()
			if len(faults) == 0 {
				passed++
				return
			}
			t.Logf("✗ %s\n  - %s\n  最后一轮：%s", c.ID, strings.Join(faults, "\n  - "), clipRunes(replies[len(replies)-1], 1500))
		}()
	}
	wg.Wait()
	need, _ := strconv.ParseFloat(examSetting("PASS", "0.85"), 64)
	t.Logf("%d of %d passed", passed, len(cases))
	if float64(passed) < need*float64(len(cases)) {
		t.Errorf("fewer than %.0f%%: not to be released", need*100)
	}
}

type examProject struct{}

// examFrame is a picture cut from a video of the project that the talk is in.
func examFrame(ctx context.Context, owner, video string, at float64) (string, error) {
	d, ok := ctx.Value(examProject{}).(*drama)
	if !ok {
		return "", core.ErrNotFound
	}
	id := core.FrameID(video, at)
	d.put("assets", id, owner, map[string]any{"type": "image/jpeg", "frameOf": video, "frameAt": at, "width": 720, "height": 1280})
	return id, nil
}

// sit has the talk, each turn through DirectChat.Generate as a worker runs it.
func (c examCase) sit(t *testing.T, client *llm.Client, model string) ([]string, error) {
	s := &projectStory{t: t, Memory: store.NewMemory(), now: time.Now().Add(-time.Hour)}
	d := &drama{projectStory: s}
	s.session.Skill, s.session.Skills = "general", strings.Fields(c.Skill)
	videos := []string{}
	for i, line := range c.Materials {
		f, id := strings.SplitN(line, "|", 3), fmt.Sprintf("m%d", i+1)
		s.session.Assets = append(s.session.Assets, id)
		seconds, _ := strconv.ParseFloat(f[1], 64)
		switch {
		case strings.HasPrefix(f[0], "图片"):
			d.put("assets", id, "u", map[string]any{"type": "image/jpeg", "width": 1080, "height": 1440})
			d.put("picture_notes", id, "u", pictureNote{Model: "exam", Status: "done", Kind: f[1], Note: f[2]})
		case strings.HasPrefix(f[0], "视频"):
			d.put("assets", id, "u", map[string]any{"type": "video/mp4", "duration": seconds, "width": 720, "height": 1280})
			d.put("video_notes", id, "u", videoNote{Model: "exam", Status: "done", Note: f[2]})
			videos = append(videos, f[0])
		default:
			d.put("assets", id, "u", map[string]any{"type": "audio/mpeg", "duration": seconds})
		}
	}
	d.put("agent_sessions", "proj", "u", s.session)
	lengths := func(from, to int) (out []int) {
		for n := from; n <= to; n++ {
			out = append(out, n)
		}
		return out
	}
	maker := core.Model{Kind: "video", Published: true, Available: true, Modes: []string{"t2v", "omni_ref"}, ReferenceTypes: []string{"image", "video", "audio"},
		Settings: core.ModelSettings{RefLimits: map[string]float64{"omniRef.videoSeconds": 30}}}
	short, long := maker, maker
	short.Name, short.Durations, short.Resolutions = "30 秒模型", lengths(4, 30), []string{"480p", "720p", "1080p"}
	long.Name, long.Durations, long.Resolutions, long.Sort = "60 秒模型", lengths(5, 60), []string{"720p", "1080p"}, 1
	d.put("models", "short", "", short)
	d.put("models", "long", "", long)
	d.put("models", "still", "", core.Model{Name: "图片模型", Kind: "image", Published: true, Available: true, Modes: []string{"t2i", "omni_ref"}, ReferenceTypes: []string{"image"}, Resolutions: []string{"1K", "2K", "4K"}})
	d.put("models", "chat", "", core.Model{ID: "chat", Key: "deepseek:" + model, Name: "对话", Kind: "chat", Published: true, Available: true})
	p := &DirectChat{Store: d, Clients: map[string]*llm.Client{"deepseek": client}, Vision: &vision.Client{BaseURL: "http://127.0.0.1:1", Key: "k", Model: "exam"},
		Assets: func(ctx context.Context, j core.Job) (refs []core.Reference, err error) {
			for _, id := range j.Input.Assets {
				refs = append(refs, core.Reference{Type: assetType(ctx, &DirectChat{Store: d}, id), URL: "https://files.test/" + id})
			}
			return refs, nil
		}}
	thinks := map[string]string{"none": "", "low": "low", "high": "high"}[examSetting("THINK", "low")]
	replies := []string{}
	for i, q := range c.Turns {
		files := []string{}
		if i == 0 {
			files = s.session.Assets
		}
		j := s.turn(q, files...)
		j.Input.Model = "chat"
		j.Input.AgentTurn = &core.AgentTurn{Skills: s.session.Skills, Card: true, Film: true, RecastOwn: true, EditVideos: videos, Director: os.Getenv("AGENT_EXAM_OLD") == "", DirectorThinks: thinks, DirectorReads: os.Getenv("AGENT_EXAM_READ") != "off",
			Post: &core.PostTools{Erase: true, Hear: true, Dub: true}, Recasts: []core.RecastModel{{Name: "原片复刻", Ways: []string{core.RecastSwap}, From: 4, To: 30, Fits: len(videos) > 0, Videos: videos}}}
		if len(videos) > 0 {
			j.Input.AgentTurn.Editors = []string{"编辑模型", "原片复刻"}
		}
		reply, err := p.Generate(context.WithValue(t.Context(), examProject{}, d), j)
		if err != nil {
			return append(replies, ""), fmt.Errorf("turn %d: %w", i+1, err)
		}
		s.save(j, reply)
		replies = append(replies, reply)
	}
	return replies, nil
}
