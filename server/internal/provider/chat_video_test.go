package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/vision"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const watched = `{"choices":[{"message":{"content":"{\"summary\":\"女生在窗边拍写真\",\"hook\":\"逆光回眸\",\"structure\":\"开场→换装→收尾\",\"style\":\"日系柔光\",\"subjects\":[{\"name\":\"女生\",\"kind\":\"person\",\"look\":\"白裙长发\"}],\"shots\":[{\"start\":0,\"end\":3,\"scene\":\"窗边\",\"action\":\"【女生】回头微笑\",\"speech\":\"\",\"caption\":\"夏日写真\"}]}"}}]}`

// A named video is watched once by 视频理解 and told to the chat model as text.
func TestNamedVideosAreWatchedAndRemembered(t *testing.T) {
	s, p, j, bodies := directFixture(t, `{"choices":[{"message":{"content":"这是一条日系写真"}}],"usage":{"prompt_tokens":10,"completion_tokens":5}}`, 200)
	watches := 0
	eye := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(raw), `"video_url"`) {
			t.Error("the video was not sent to 视频理解")
		}
		watches++
		_, _ = io.WriteString(w, watched)
	}))
	defer eye.Close()
	p.Vision = &vision.Client{BaseURL: eye.URL, Key: "k", Model: "seed-vision"}
	_, _ = s.Put(t.Context(), "assets", core.Record{ID: "v1", Owner: "u", Data: core.Data(map[string]any{"type": "video/mp4", "size": 1 << 20})}, 0)
	p.Assets = func(context.Context, core.Job) ([]core.Reference, error) {
		return []core.Reference{{URL: "https://x/v.mp4", Type: "video"}}, nil
	}
	j.Input.Assets = []string{"v1"}
	if text, err := p.Generate(t.Context(), j); err != nil || text != "这是一条日系写真" {
		t.Fatal(text, err)
	}
	raw, _ := json.Marshal((*bodies)[0]["messages"])
	if !strings.Contains(string(raw), "由视频理解模型观看后整理") || !strings.Contains(string(raw), "逆光回眸") || strings.Contains(string(raw), "video_url") {
		t.Fatal(string(raw))
	}
	// Asked again: the note is reused, the video is not watched again.
	note := p.videoNote(t.Context(), j, "v1", "https://x/v.mp4")
	if watches != 1 || !strings.Contains(note, "女生在窗边拍写真") {
		t.Fatal(watches, note)
	}
	// Looks once per subject, on-screen words as such, no 【】 marks.
	for _, want := range []string{"人物与商品：女生（白裙长发）", "窗边，女生回头微笑（画面文字：夏日写真）"} {
		if !strings.Contains(note, want) || strings.Contains(note, "【女生】") {
			t.Fatal(want, note)
		}
	}
}

// Without 视频理解 the model is told it cannot see the video (no pretending).
func TestUnwatchableVideosAreSaidSo(t *testing.T) {
	_, p, j, _ := directFixture(t, `{}`, 200)
	if note := p.videoNote(t.Context(), j, "v1", "https://x/v.mp4"); !strings.Contains(note, "暂时看不到这个视频的画面") {
		t.Fatal(note)
	}
}

// Attached pictures are named as the project numbers them, so a plan's
// @图片3 means the right picture.
func TestAttachedPicturesAreNamedAsInTheProject(t *testing.T) {
	s, p, j, bodies := directFixture(t, `{"choices":[{"message":{"content":"好"}}]}`, 200)
	for _, id := range []string{"a", "b", "c"} {
		_, _ = s.Put(t.Context(), "assets", core.Record{ID: id, Owner: "u", Data: core.Data(map[string]any{"type": "image/png"})}, 0)
	}
	_, _ = s.Put(t.Context(), "agent_sessions", core.Record{ID: "proj", Owner: "u", Data: core.Data(core.AgentSession{Skill: "general", Assets: []string{"a", "b", "c"}})}, 0)
	row, _ := s.Get(t.Context(), "models", "ds")
	var m core.Model
	_ = json.Unmarshal(row.Data, &m)
	m.ReferenceTypes = []string{"image"}
	_, _ = s.Put(t.Context(), "models", core.Record{ID: "ds", Data: core.Data(m)}, row.Version)
	j.Input.SessionID, j.Input.Assets = "proj", []string{"c"}
	if _, err := p.Generate(t.Context(), j); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal((*bodies)[0]["messages"])
	if !strings.Contains(string(raw), "这条消息附带的素材依次是：图片3") {
		t.Fatal(string(raw))
	}
}

// Even a stale model row that claims direct-video support uses one cached
// 视频理解 call; the full video never reaches the Agent chat call.
func TestVideosNeverGoStraightToChatModels(t *testing.T) {
	s, p, j, bodies := directFixture(t, `{"choices":[{"message":{"content":"一条写真"}}],"usage":{"prompt_tokens":9000,"completion_tokens":5}}`, 200)
	watches := 0
	eye := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		watches++
		_, _ = io.WriteString(w, watched)
	}))
	defer eye.Close()
	p.Vision = &vision.Client{BaseURL: eye.URL, Key: "k", Model: "seed-vision"}
	row, _ := s.Get(t.Context(), "models", "ds")
	var m core.Model
	_ = json.Unmarshal(row.Data, &m)
	m.ReferenceTypes = []string{"image", "video"}
	_, _ = s.Put(t.Context(), "models", core.Record{ID: "ds", Data: core.Data(m)}, row.Version)
	_, _ = s.Put(t.Context(), "assets", core.Record{ID: "v1", Owner: "u", Data: core.Data(map[string]any{"type": "video/mp4"})}, 0)
	_, _ = s.Put(t.Context(), "agent_sessions", core.Record{ID: "proj", Owner: "u", Data: core.Data(core.AgentSession{Skill: "general", Assets: []string{"v1"}})}, 0)
	p.Assets = func(context.Context, core.Job) ([]core.Reference, error) {
		return []core.Reference{{URL: "https://x/v.mp4", Type: "video"}}, nil
	}
	j.Input.Assets, j.Input.SessionID = []string{"v1"}, "proj"
	if text, err := p.Generate(t.Context(), j); err != nil || text != "一条写真" {
		t.Fatal(text, err)
	}
	raw, _ := json.Marshal((*bodies)[0]["messages"])
	if strings.Contains(string(raw), `"video_url"`) || !strings.Contains(string(raw), "由视频理解模型观看后整理") || watches != 1 {
		t.Fatal(watches, string(raw))
	}
	_ = p.videoNote(t.Context(), j, "v1", "https://x/v.mp4")
	if watches != 1 {
		t.Fatal("cached video was watched again", watches)
	}
}

func TestConcurrentVideoNotesCallVisionOnce(t *testing.T) {
	s, p, first, _ := directFixture(t, `{}`, 200)
	var calls atomic.Int32
	entered, release := make(chan struct{}, 1), make(chan struct{})
	eye := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		select {
		case entered <- struct{}{}:
		default:
		}
		<-release
		_, _ = io.WriteString(w, watched)
	}))
	defer eye.Close()
	p.Vision = &vision.Client{BaseURL: eye.URL, Key: "k", Model: "seed-vision"}
	_, _ = s.Put(t.Context(), "assets", core.Record{ID: "v1", Owner: "u", Data: core.Data(map[string]any{"type": "video/mp4"})}, 0)
	second := first
	second.ID = core.NewID()
	var group sync.WaitGroup
	results := make([]string, 2)
	for i, job := range []core.Job{first, second} {
		group.Go(func() { results[i] = p.videoNote(t.Context(), job, "v1", "https://x/v.mp4") })
	}
	select {
	case <-entered:
	case <-time.After(time.Second):
		close(release)
		group.Wait()
		t.Fatal("video understanding was not called", results)
	}
	time.Sleep(100 * time.Millisecond)
	if calls.Load() != 1 {
		t.Fatal("duplicate concurrent video analysis", calls.Load())
	}
	close(release)
	group.Wait()
	if calls.Load() != 1 || !strings.Contains(results[0], "逆光回眸") || !strings.Contains(results[1], "逆光回眸") {
		t.Fatal(calls.Load(), results)
	}
}

func TestFailedVideoNoteHasCooldown(t *testing.T) {
	_, p, j, _ := directFixture(t, `{}`, 200)
	var calls atomic.Int32
	eye := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer eye.Close()
	p.Vision = &vision.Client{BaseURL: eye.URL, Key: "k", Model: "seed-vision"}
	for range 2 {
		if note := p.videoNote(t.Context(), j, "v1", "https://x/v.mp4"); !strings.Contains(note, "稍后再试") {
			t.Fatal(note)
		}
	}
	if calls.Load() != 1 {
		t.Fatal("failed analysis retried inside cooldown", calls.Load())
	}
}

// A video that cannot be read keeps nobody from having it edited. An editor's
// answer is a prompt, and says nothing of it; there are no words to extract.
func TestAVideoThatCannotBeReadIsStillEdited(t *testing.T) {
	_, p, j, bodies := directFixture(t, `{"choices":[{"message":{"content":"这次暂时没能读取@视频1的画面，请稍后再试。\n\n以下待视频可读取后再补入：\n\n【主体】将@视频1中的店员主体替换为@图片1中的人物。\n【声音】店员说：“请稍后再试。”\n\n本段为未完成稿，不能据此直接生成。"}}]}`, 200)
	p.Assets = func(context.Context, core.Job) ([]core.Reference, error) {
		return []core.Reference{{URL: "https://x/v.mp4", Type: "video"}}, nil
	}
	j.Input.Assets = []string{"v1"}
	if note := p.videoNote(t.Context(), j, "v1", "https://x/v.mp4"); !strings.Contains(note, "照常按用户说的出方案") || !strings.Contains(note, "告诉用户暂时无法查看视频") {
		t.Error(note)
	}
	j.Input.Purpose, j.Input.Prompt = "prompt-optimize", "改写\n类型：视频，时长 15 秒。\n原提示词：\n将@视频1中的店员主体替换为@图片1中的人物。"
	got, err := p.Generate(t.Context(), j)
	if err != nil || got != "【主体】将@视频1中的店员主体替换为@图片1中的人物。\n【声音】店员说：“请稍后再试。”" {
		t.Error(got, err)
	}
	raw, _ := json.Marshal((*bodies)[0]["messages"])
	if !strings.Contains(string(raw), "照样写完") || strings.Contains(string(raw), "告诉用户") {
		t.Error(string(raw))
	}
	j.ID, j.Input.Purpose = "words", "extract-video"
	if got, err := p.Generate(t.Context(), j); err == nil || !strings.Contains(err.Error(), "视频没能读取") || len(*bodies) != 1 {
		t.Error(got, err, len(*bodies))
	}
}

// A note written before notes had a status is reused, not watched again.
func TestLegacyVideoNoteIsReused(t *testing.T) {
	s, p, j, _ := directFixture(t, `{}`, 200)
	var calls atomic.Int32
	eye := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1) }))
	defer eye.Close()
	p.Vision = &vision.Client{BaseURL: eye.URL, Key: "k", Model: "seed-vision"}
	legacy := map[string]any{"model": "seed-vision", "note": "旧的观看记录", "at": time.Now().UTC()}
	_, _ = s.Put(t.Context(), "video_notes", core.Record{ID: "v1", Owner: "u", Data: core.Data(legacy)}, 0)
	if note := p.videoNote(t.Context(), j, "v1", "https://x/v.mp4"); !strings.Contains(note, "旧的观看记录") || calls.Load() != 0 {
		t.Fatal(note, calls.Load())
	}
}

// The note tells the chat model each shot's camera work (拆解反推 writes it
// into the reversed prompt; remakes keep it).
func TestVideoNoteKeepsTheCamera(t *testing.T) {
	note := noteOf(vision.Breakdown{Summary: "s", Shots: []vision.Shot{{Start: 0, End: 3, Scene: "厨房", Action: "切菜", Camera: "特写缓推"}}})
	if !strings.Contains(note, "0–3秒 厨房，切菜（运镜：特写缓推）") {
		t.Fatal(note)
	}
}
