package api

import (
	"bytes"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/mixrender"
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// drawnVideo is a three second video of the user's, made of FFmpeg sources.
func drawnVideo(t *testing.T, a *Server, id string, filter string) {
	t.Helper()
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not installed")
	}
	a.MixTools = mixrender.Tools{FFmpeg: ffmpeg}
	full := filepath.Join(a.Config.MediaDir, "uploads/user-a/"+id+".mp4")
	_ = os.MkdirAll(filepath.Dir(full), 0o755)
	if out, err := exec.Command(ffmpeg, "-nostdin", "-loglevel", "error", "-f", "lavfi", "-i", filter,
		"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", full).CombinedOutput(); err != nil {
		t.Skip("cannot make a fixture video: ", string(out))
	}
	frameVideo(t, a, id, "user-a", nil)
}

func tail(t *testing.T, a *Server, video string) (media.Asset, []byte) {
	t.Helper()
	id, err := a.FrameOf(t.Context(), "user-a", video, 0)
	if err != nil || id != core.TailID(video) {
		t.Fatal(video, id, err)
	}
	row, err := a.Store.Get(t.Context(), "assets", id)
	var asset media.Asset
	if err != nil || row.Owner != "user-a" || json.Unmarshal(row.Data, &asset) != nil {
		t.Fatal(err, row)
	}
	data, err := os.ReadFile(filepath.Join(a.Config.MediaDir, asset.Key))
	if err != nil {
		t.Fatal(err)
	}
	return asset, data
}

// However often a drama goes on from a video, its last picture is cut and
// kept once.
func TestAPartsLastPictureIsKeptOnce(t *testing.T) {
	a, _, _ := setup(t)
	drawnVideo(t, a, "v", "testsrc=size=360x640:rate=10:duration=3")
	kept, first := tail(t, a, "v")
	if kept.Type != "image/jpeg" || kept.Width != 360 || kept.Height != 640 || kept.FrameOf != "v" || kept.FrameAt != 3 || kept.ImageDigest == "" {
		t.Fatalf("%+v", kept)
	}
	end, _ := a.MixTools.LastStill(t.Context(), filepath.Join(a.Config.MediaDir, "uploads/user-a/v.mp4"), filepath.Join(t.TempDir(), "a.jpg"), 0, true)
	if !bytes.Equal(first, end) {
		t.Fatal("not the last picture")
	}
	a.MixTools = mixrender.Tools{} // nothing is cut again
	if again, data := tail(t, a, "v"); again.Key != kept.Key || !bytes.Equal(data, first) {
		t.Fatal("cut twice", again)
	}
}

// Another second of it is a picture of its own, and a black one is none.
func TestAPartCanStartFromAnotherSecond(t *testing.T) {
	a, _, _ := setup(t)
	drawnVideo(t, a, "v", "testsrc=size=360x640:rate=10:duration=3,fade=t=out:st=2:d=0.4")
	id, err := a.FrameOf(t.Context(), "user-a", "v", 1.2)
	if err != nil || id != core.FrameID("v", 1.2) || id == core.TailID("v") {
		t.Fatal(id, err)
	}
	row, _ := a.Store.Get(t.Context(), "assets", id)
	var kept media.Asset
	if json.Unmarshal(row.Data, &kept) != nil || kept.FrameOf != "v" || kept.FrameAt != 1.2 || !strings.Contains(string(row.Data), "视频第 1.2 秒.jpg") {
		t.Fatalf("%+v", kept)
	}
	if again, err := a.FrameOf(t.Context(), "user-a", "v", 1.2); again != id || err != nil {
		t.Fatal(again, err)
	}
	if id, err = a.FrameOf(t.Context(), "user-a", "v", 2.45); err == nil || id != "" {
		t.Fatal("the next part would start from black", id)
	}
}

// A video that fades to black ends, for the next part, where there was still
// something to see.
func TestABlackEndingIsReadEarlier(t *testing.T) {
	a, _, _ := setup(t)
	drawnVideo(t, a, "fade", "testsrc=size=360x640:rate=10:duration=3,fade=t=out:st=2:d=0.6")
	if kept, data := tail(t, a, "fade"); kept.FrameAt >= 2.6 || kept.FrameAt <= 0 || blackPicture(data) {
		t.Fatal("the next part would start from black", kept.FrameAt)
	}
	drawnVideo(t, a, "night", "color=black:size=360x640:rate=10:duration=3")
	if kept, _ := tail(t, a, "night"); kept.FrameAt != 3 {
		t.Fatal("a black video still has an end", kept.FrameAt)
	}
	dim := image.NewRGBA(image.Rect(0, 0, 128, 128))
	draw.Draw(dim, dim.Bounds(), image.NewUniform(color.Gray{Y: 8}), image.Point{}, draw.Src)
	draw.Draw(dim, image.Rect(50, 50, 74, 74), image.NewUniform(color.White), image.Point{}, draw.Src)
	var lamp bytes.Buffer
	_ = jpeg.Encode(&lamp, dim, nil)
	if blackPicture(lamp.Bytes()) || blackPicture([]byte("not a picture")) {
		t.Fatal("a lamp in the dark is a picture")
	}
}

func TestALastPictureIsOnlyTakenOfTheUsersVideo(t *testing.T) {
	a, _, _ := setup(t)
	frameVideo(t, a, "theirs", "user-b", nil)
	frameVideo(t, a, "pic", "user-a", map[string]any{"type": "image/png"})
	frameVideo(t, a, "bad", "user-a", map[string]any{"secCheck": "risky"})
	frameVideo(t, a, "mine", "user-a", nil) // no FFmpeg here: nothing can be cut
	frameVideo(t, a, core.TailID("withheld"), "user-a", map[string]any{"type": "image/jpeg", "secCheck": "risky"})
	for _, video := range []string{"theirs", "pic", "bad", "mine", "gone", "withheld"} {
		if id, err := a.FrameOf(t.Context(), "user-a", video, 0); err == nil || id != "" {
			t.Fatal("a picture of", video, id)
		}
		if _, err := a.Store.Get(t.Context(), "assets", core.TailID(video)); err == nil && video != "withheld" {
			t.Fatal("kept a picture of", video)
		}
	}
}

// filmCall is a request of a mini-program that follows long dramas.
func filmCall(a *Server, method, path, token, key string, body any) *httptest.ResponseRecorder {
	b, _ := json.Marshal(body)
	r := httptest.NewRequest(method, path, bytes.NewReader(b))
	r.Header.Set(capabilityHeader, strings.Join([]string{capabilityVisitorBrowse, capabilityVideoTokenPrice, capabilityAgentSkills, capabilityAgentFilm}, ","))
	r.Header.Set("Authorization", "Bearer "+token)
	r.Header.Set("Idempotency-Key", key)
	w := httptest.NewRecorder()
	a.Handler().ServeHTTP(w, r)
	return w
}

// 长剧 is offered to, and dramas are followed for, the mini-programs that can
// show them; an older one keeps the Agent it knows.
func TestDramasAreForMiniProgramsThatFollowThem(t *testing.T) {
	a, one, _ := setup(t)
	chat := core.Model{ID: "chat", Key: "chat-fixture", Name: "对话", Kind: "chat", Published: true, Available: true}
	_, _ = a.Store.Put(t.Context(), "models", core.Record{ID: "chat", Data: core.Data(chat)}, 0)
	id := `"id":"` + core.FilmSkill + `"`
	r := httptest.NewRequest("GET", "/api/agent/skills", nil)
	r.Header.Set(capabilityHeader, capabilityAgentSkills)
	older := httptest.NewRecorder()
	a.Handler().ServeHTTP(older, r)
	if strings.Contains(older.Body.String(), id) || !strings.Contains(filmCall(a, "GET", "/api/agent/skills", one, "", nil).Body.String(), id) {
		t.Fatal("长剧 is listed for the wrong mini-programs")
	}
	var s sessionRow
	w := filmCall(a, "POST", "/api/agent/sessions", one, "", map[string]string{"skill": core.FilmSkill})
	if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &s) != nil || strings.Join(s.Data.Skills, ",") != core.FilmSkill || s.Data.Skill != "general" {
		t.Fatal(w.Code, w.Body.String())
	}
	in := core.JobInput{Kind: "chat", Model: "chat", Prompt: "3分钟短剧", Assets: []string{}, SessionID: s.ID}
	for key, send := range map[string]func(*Server, string, string, string, string, any) *httptest.ResponseRecorder{"older-client-1": call, "newer-client-1": filmCall} {
		var job core.Job
		if w := send(a, "POST", "/api/jobs", one, key, in); w.Code != 202 || json.Unmarshal(w.Body.Bytes(), &job) != nil {
			t.Fatal(key, w.Code, w.Body.String())
		}
		stored, err := a.Store.Job(t.Context(), job.ID)
		if err != nil || stored.Input.AgentTurn == nil || stored.Input.AgentTurn.Film != (key == "newer-client-1") {
			t.Fatal(key, err, stored.Input.AgentTurn)
		}
	}
}

// A generation says which part of the drama it is; nothing else may.
func TestOnlyAProjectsVideoIsAPart(t *testing.T) {
	a, one, _ := setup(t)
	video := core.Model{ID: "video", Key: "video-fixture", Name: "视频", Kind: "video", Published: true, Available: true,
		Resolutions: []string{"720P"}, Ratios: []string{"9:16"}, Durations: []int{15}, Modes: []string{"t2v"}}
	_, _ = a.Store.Put(t.Context(), "models", core.Record{ID: "video", Data: core.Data(video)}, 0)
	var s sessionRow
	_ = json.Unmarshal(filmCall(a, "POST", "/api/agent/sessions", one, "", map[string]string{"skill": core.FilmSkill}).Body.Bytes(), &s)
	part := core.JobInput{Kind: "video", Model: "video", Prompt: "雨夜", Resolution: "720P", Ratio: "9:16", Duration: 15, Assets: []string{}, SessionID: s.ID, Part: 2}
	if w := filmCall(a, "POST", "/api/jobs/quote", one, "", part); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	w := filmCall(a, "POST", "/api/jobs", one, "a-drama-part-2", part)
	var job core.Job
	if w.Code != 202 || json.Unmarshal(w.Body.Bytes(), &job) != nil || job.Input.Part != 2 {
		t.Fatal(w.Code, w.Body.String())
	}
	for name, change := range map[string]func(*core.JobInput){
		"outside a project": func(in *core.JobInput) { in.SessionID = "" },
		"below one":         func(in *core.JobInput) { in.Part = -1 },
		"past the longest":  func(in *core.JobInput) { in.Part = core.MaxFilmParts + 1 },
		"a picture": func(in *core.JobInput) {
			in.Kind, in.Model, in.Resolution, in.Ratio, in.Duration = "image", "demo-image", "1K", "1:1", 0
		},
	} {
		bad := part
		change(&bad)
		for _, path := range []string{"/api/jobs/quote", "/api/jobs"} {
			if w := filmCall(a, "POST", path, one, "a-bad-part-"+strings.ReplaceAll(name, " ", "-"), bad); w.Code != 400 || !strings.Contains(w.Body.String(), "剧情段号") {
				t.Fatal(name, path, w.Code, w.Body.String())
			}
		}
	}
}

// The Agent may add a picture while the page still holds the older list: the
// page is told to read again (409), not that its list is wrong (400).
func TestAnOlderListOfAProjectIsReadAgain(t *testing.T) {
	a, one, _ := setup(t)
	for _, id := range []string{"cast", "tail"} {
		_, _ = a.Store.Put(t.Context(), "assets", core.Record{ID: id, Owner: "user-a", Data: core.Data(map[string]any{"type": "image/png", "key": "k/" + id})}, 0)
	}
	s := core.AgentSession{Skill: "general", Assets: []string{"cast"}}
	before, _ := a.Store.Put(t.Context(), "agent_sessions", core.Record{ID: "film", Owner: "user-a", Data: core.Data(s)}, 0)
	s.Assets = append(s.Assets, "tail")
	now, _ := a.Store.Put(t.Context(), "agent_sessions", core.Record{ID: "film", Owner: "user-a", Data: core.Data(s)}, before.Version)
	_, _ = a.Store.CreateJob(t.Context(), core.NewJob("user-a", "part", core.JobInput{Kind: "video", SessionID: "film", Assets: []string{"tail"}}))
	put := func(version int64, assets ...string) int {
		return filmCall(a, "PUT", "/api/agent/sessions/film", one, "", map[string]any{"version": version, "assets": assets}).Code
	}
	if code := put(before.Version, "cast"); code != 409 {
		t.Fatal("the page would not read the project again", code)
	}
	if code := put(now.Version, "cast"); code != 400 {
		t.Fatal("a used picture was dropped", code)
	}
	if code := put(now.Version, "cast", "tail"); code != 200 {
		t.Fatal(code)
	}
}
