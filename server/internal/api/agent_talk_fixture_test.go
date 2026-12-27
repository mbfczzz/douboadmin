package api

import (
	"bytes"
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/llm"
	"doubo/server/internal/media"
	"doubo/server/internal/mixrender"
	"doubo/server/internal/provider"
	"doubo/server/internal/vision"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"
)

// agentTalk is a user talking to the Agent: every message goes through the
// API, the chat provider and the store, as in production. Only the models are
// stand-ins: the chat model answers what a test tells it to, and the one that
// watches says of each video what its file is called, and of a picture that it
// shows a person (goods… a product, place… a scene).
type agentTalk struct {
	*madeFixture
	chat    *provider.DirectChat
	caps    string                // the mini-program's capabilities; "": one from before them
	answer  func(q string) string // the chat model's reply to what it was told
	unread  map[string]bool       // videos that cannot be read just now
	system  string                // what the chat model got for the last message:
	told    string                // …its last message, notes and all,
	watched []string              // …the videos watched for it by 视频理解,
	before  string                // the earlier turns it was sent with the last message
	whole   []string              // …and those read whole (made here, or worked on)
	sent    int
}

// releasedApp is the mini-program most users have: skills and 编辑模式, no plan
// cards that send, no dramas, no 后期.
const releasedApp = "visitor-browse-v1,video-token-pricing-v1,image-usage-pricing-v1,agent-audio-v1,agent-skills-v2,agent-subtitles-v1,agent-remove-subtitles-v1,agent-sound-v1,agent-edit-v1"

const newestApp = "visitor-browse-v1,video-token-pricing-v1,image-usage-pricing-v1,agent-audio-v1,agent-skills-v2,agent-subtitles-v1,agent-remove-subtitles-v1,agent-sound-v1,agent-edit-v1,agent-film-v1,agent-post-v1,recast-mode-v1,agent-card-v1"

var talkVideo = regexp.MustCompile(`https://x/([a-z0-9A-Z]+)\.mp4`)

func newTalk(t *testing.T) *agentTalk {
	slog.SetDefault(slog.New(slog.DiscardHandler))
	u := &agentTalk{madeFixture: newMade(t), unread: map[string]bool{}, caps: newestApp}
	text := func(raw json.RawMessage) (s string) {
		var parts []struct{ Type, Text string }
		if json.Unmarshal(raw, &s) != nil && json.Unmarshal(raw, &parts) == nil {
			for _, p := range parts {
				s += p.Text
			}
		}
		return s
	}
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct{ Content json.RawMessage }
		}
		if raw, _ := io.ReadAll(r.Body); json.Unmarshal(raw, &body) != nil || len(body.Messages) == 0 {
			return
		}
		reply := `{}` // to the calls beside the reply: the summary of a long talk, the plan's review
		if system := text(body.Messages[0].Content); strings.HasPrefix(system, "你是豆播的创作助手") {
			u.system, u.told, reply = system, text(body.Messages[len(body.Messages)-1].Content), "好的。"
			u.before = ""
			for _, turn := range body.Messages[1 : len(body.Messages)-1] {
				u.before += text(turn.Content) + "\n"
			}
			if u.answer != nil {
				reply = u.answer(u.told)
			}
		}
		_, _ = w.Write(core.Data(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": reply}, "finish_reason": "stop"}}, "usage": map[string]int{"prompt_tokens": 10, "completion_tokens": 10}}))
	}))
	eye := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		seen := "人物照：一位年轻女性，黑长直发" // a picture, as its file is called
		if strings.Contains(string(raw), "https://x/goods") {
			seen = "商品图：一盒橙色包装的魔芋条"
		} else if strings.Contains(string(raw), "https://x/place") {
			seen = "场景图：傍晚的海边木栈道"
		}
		if m := talkVideo.FindStringSubmatch(string(raw)); m != nil {
			if u.watched = append(u.watched, m[1]); u.unread[m[1]] {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			seen = `{"summary":"` + m[1] + `的概要","shots":[{"start":0,"end":3,"scene":"店里","action":"端碗","speech":"这是` + m[1] + `的台词"}]}`
		}
		_, _ = w.Write(core.Data(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": seen}}}}))
	}))
	t.Cleanup(model.Close)
	t.Cleanup(eye.Close)
	u.chat = &provider.DirectChat{Clients: map[string]*llm.Client{"deepseek": {BaseURL: model.URL, Key: "key"}}, Store: u.a.Store,
		Vision: &vision.Client{BaseURL: eye.URL, Key: "k", Model: "seed-vision"},
		Assets: func(ctx context.Context, j core.Job) (refs []core.Reference, err error) {
			for _, id := range j.Input.Assets {
				kind := u.a.assetKind(ctx, j.UserID, id)
				refs = append(refs, core.Reference{URL: "https://x/" + id + map[string]string{"video": ".mp4", "image": ".jpg", "audio": ".mp3"}[kind], Type: kind})
			}
			return refs, nil
		}}
	note, read := provider.AgentNote, provider.ReadVideo
	provider.AgentNote = u.a.AgentNote
	provider.ReadVideo = func(_ context.Context, _, video string, _ bool, _ func()) (vision.Reading, error) {
		u.whole = append(u.whole, video)
		return vision.Reading{Shots: []vision.Moment{{Start: 0, End: 3, What: "整条看过的" + video}}}, nil
	}
	t.Cleanup(func() { provider.AgentNote, provider.ReadVideo = note, read })
	u.a.MixTools = mixrender.Tools{FFmpeg: "ffmpeg", FFprobe: "ffprobe"} // this server can work on videos (后期)
	if err := mixrender.Ensure(t.Context(), u.a.Store, true); err != nil {
		t.Fatal(err)
	}
	u.put("models", "ds", core.Model{ID: "ds", Key: "deepseek:deepseek-flash", Name: "DeepSeek", Kind: "chat", Published: true, Available: true, ReferenceTypes: []string{"image"}})
	return u
}

// upload adds a file to the project p, as the 「视频」「图片」 buttons do.
func (u *agentTalk) upload(p, id, kind string) string {
	u.t.Helper()
	a := media.Asset{Type: map[string]string{"video": "video/mp4", "image": "image/jpeg"}[kind], Key: id, Size: 1024, Width: 720, Height: 1280}
	if kind == "video" {
		a.Duration = 12
	}
	u.put("assets", id, a)
	row, err := u.a.Store.Get(u.t.Context(), "agent_sessions", p)
	if err != nil {
		u.put("agent_sessions", p, core.AgentSession{Title: p, Skill: "general", Skills: []string{}, Assets: []string{id}})
		return id
	}
	var s core.AgentSession
	_ = json.Unmarshal(row.Data, &s)
	s.Assets = append(s.Assets, id)
	row.Data = core.Data(s)
	if _, err = u.a.Store.Put(u.t.Context(), "agent_sessions", row, row.Version); err != nil {
		u.t.Fatal(err)
	}
	return id
}

// say sends a message with these files and gives the reply the user reads.
func (u *agentTalk) say(p, q string, files ...string) string {
	u.t.Helper()
	u.sent++
	u.system, u.told, u.watched, u.whole = "", "", nil, nil
	b, _ := json.Marshal(core.JobInput{Kind: "chat", Model: "ds", Prompt: q, Assets: append([]string{}, files...), SessionID: p})
	r := httptest.NewRequest("POST", "/api/jobs", bytes.NewReader(b))
	r.Header.Set(capabilityHeader, u.caps)
	r.Header.Set("Authorization", "Bearer "+u.token)
	r.Header.Set("Idempotency-Key", fmt.Sprintf("talk-%s-%06d", p, u.sent))
	w := httptest.NewRecorder()
	u.a.Handler().ServeHTTP(w, r)
	var j core.Job
	if json.Unmarshal(w.Body.Bytes(), &j) != nil || w.Code >= 300 {
		u.t.Fatal(q, w.Code, w.Body.String())
	}
	return u.run(j.ID, func(j core.Job) (string, error) { return u.chat.Generate(u.t.Context(), j) })
}

// run has a queued job done, as a worker does.
func (u *agentTalk) run(id string, do func(core.Job) (string, error)) string {
	u.t.Helper()
	ctx := u.t.Context()
	for {
		j, err := u.a.Store.Claim(ctx)
		if err != nil {
			u.t.Fatal(err)
		}
		if j.ID != id {
			continue
		}
		out, err := do(j)
		if err != nil {
			_ = u.a.Store.Finish(ctx, j, "", err.Error())
			return "[失败] " + err.Error()
		}
		if err = u.a.Store.Finish(ctx, j, out, ""); err != nil {
			u.t.Fatal(err)
		}
		return out
	}
}

// later: the talk goes on about other things for n messages.
func (u *agentTalk) later(p string, n int) {
	u.t.Helper()
	for i := range n {
		u.sent++
		j := core.NewJob("user-a", fmt.Sprintf("%s-later-%d", p, u.sent), core.JobInput{Kind: "chat", Model: "ds", Purpose: "agent", Assets: []string{}, SessionID: p,
			Prompt: []string{"直播怎么做", "抖音几点发好", "粉丝怎么涨", "做饭的灯怎么打", "你能做什么"}[i%5]})
		j.CreatedAt = time.Now()
		if _, err := u.a.Store.CreateJob(u.t.Context(), j); err != nil {
			u.t.Fatal(err)
		}
		u.run(j.ID, func(core.Job) (string, error) { return "可以这样做。", nil })
	}
}

// generated is a video made in the project from a confirmed plan; its file.
func (u *agentTalk) generated(p, prompt string, from ...string) string {
	u.t.Helper()
	u.sent++
	j := core.NewJob("user-a", fmt.Sprintf("%s-made-%d", p, u.sent), core.JobInput{Kind: "video", Model: "editor", Prompt: prompt, Assets: append([]string{}, from...), SessionID: p, Duration: 10, Ratio: "9:16"})
	j.CreatedAt = time.Now()
	if _, err := u.a.Store.CreateJob(u.t.Context(), j); err != nil {
		u.t.Fatal(err)
	}
	id := core.ResultID(j.ID)
	u.put("assets", id, media.Asset{Type: "video/mp4", Key: "results/" + j.ID, Width: 720, Height: 1280, Size: 1024, Duration: 10})
	u.run(j.ID, func(core.Job) (string, error) { return "asset:" + id, nil })
	return id
}

// knows fails unless the chat model was told all of these for the last message
// ("!…": and not this).
func (u *agentTalk) knows(q string, wants ...string) {
	u.t.Helper()
	for _, want := range wants {
		if bar, not := strings.CutPrefix(want, "!"); strings.Contains(u.told+"\n"+u.system, bar) == not {
			u.t.Errorf("「%s」%q: the model was told\n%s", q, want, u.told)
		}
	}
}
