package api

import (
	"doubo/server/internal/core"
	"doubo/server/internal/speech"
	"doubo/server/internal/vision"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
)

func postInput(edit func(*core.JobInput)) core.JobInput {
	in := core.JobInput{Kind: "mix", Model: core.MixModelID, Assets: []string{"clip"},
		Mix: &core.MixInput{Style: core.PostStyle, Post: &core.PostEdit{Clips: []core.PostClip{{}}}}}
	edit(&in)
	return in
}

// 后期 says what it does and costs, however it was asked: the models are
// chosen here, and nothing is taken that cannot be done.
func TestAPostJobIsCheckedPricedAndKeptInItsProject(t *testing.T) {
	a, user := mixFixture(t, true)
	quote := func(in core.JobInput) (int, int64, string) {
		w := call(a, "POST", "/api/jobs/quote", user, "", in)
		var q struct{ Units int64 }
		_ = json.Unmarshal(w.Body.Bytes(), &q)
		return w.Code, q.Units, w.Body.String()
	}
	subtitles := postInput(func(in *core.JobInput) { in.Mix.Post.Subtitles = &core.PostSubtitles{} })
	everything := postInput(func(in *core.JobInput) {
		p := in.Mix.Post
		p.Effects, p.Narration, p.Voice, in.Voice, in.Ratio = "雨声", "很久以前", "vocal", "低沉的男声", "16:9"
		in.Mix.AIMusic, in.Mix.MusicNote = true, "钢琴"
	})
	erase := postInput(func(in *core.JobInput) { in.Mix.Post.Erase = true })
	for name, in := range map[string]core.JobInput{"subtitles": subtitles, "everything": everything, "erase": erase} {
		if code, _, body := quote(in); code != 400 || strings.Contains(body, "seed") {
			t.Error("taken with nothing to make it:", name, code, body)
		}
	}
	if code, units, body := quote(postInput(func(in *core.JobInput) { in.Mix.Post.Speed = 1.5 })); code != 200 || units != 0 {
		t.Error("cutting is free", code, units, body)
	}
	putSound(t, a, 3)
	a.Speech, a.MixTools.CanErase = &speech.Client{Key: "k"}, true
	a.Vision = &vision.Client{BaseURL: "http://eye.test", Key: "k", Model: "eye"}
	if got := call(a, "GET", "/api/mix/config", user, "", nil).Body.String(); !strings.Contains(got, `"post":{"erase":true,"hear":true,"dub":true,"translate":true,"separate":true,"voices":["温柔女声","沉稳男声"],"readMost":500}`) {
		t.Fatal(got)
	}
	if code, units, body := quote(subtitles); code != 200 || units != 0 {
		t.Error("subtitles are free", code, units, body)
	}
	// 12.5 s watched at 0.24 and separated at 0.02, 16 s of music at 0.05, a 配音 of 5 points.
	code, units, body := quote(everything)
	if code != 200 || units != 300+30+80+500 {
		t.Fatal(code, units, body)
	}
	session := core.AgentSession{Title: "雨夜"}
	if _, err := a.Store.Put(t.Context(), "agent_sessions", core.Record{ID: "p1", Owner: "user-a", Data: core.Data(session)}, 0); err != nil {
		t.Fatal(err)
	}
	everything.SessionID, everything.ExpectedCostUnits, everything.Mix.SoundModel = "p1", &units, "mine"
	w := call(a, "POST", "/api/jobs", user, "post-key-1", everything)
	var j core.Job
	if json.Unmarshal(w.Body.Bytes(), &j) != nil || w.Code != 202 || j.Input.SessionID != "p1" || j.Input.Duration != 13 || j.Input.Mix.SoundModel != "seed" ||
		j.Input.Mix.TTSModel != "tts" || j.Input.Voice != "沉稳男声" || j.Input.Mix.MusicVolume != 0.3 || j.Input.Prompt != "改成 16:9，只留人声，配音效，配乐，旁白" {
		t.Fatal(w.Code, w.Body.String())
	}
	if again := call(a, "POST", "/api/jobs", user, "post-key-1", everything); again.Code != 200 || !strings.Contains(again.Body.String(), j.ID) {
		t.Fatal("submitted twice", again.Code)
	}
}

func TestAPostJobRefusesWhatItCannotDo(t *testing.T) {
	a, user := mixFixture(t, true)
	putSound(t, a, 3)
	row, _ := a.Store.Get(t.Context(), "assets", "clip")
	for id, file := range map[string]map[string]any{
		"short": {"key": "u/s.mp4", "type": "video/mp4", "duration": 2}, "unread": {"key": "u/n.mp4", "type": "video/mp4"},
		"huge": {"key": "u/h.mp4", "type": "video/mp4", "duration": 9, "size": 2 << 30}, "film": {"key": "u/f.mp4", "type": "video/mp4", "duration": 1200},
	} {
		if _, err := a.Store.Put(t.Context(), "assets", core.Record{ID: id, Owner: row.Owner, Data: core.Data(file)}, 0); err != nil {
			t.Fatal(err)
		}
	}
	for want, edit := range map[string]func(*core.JobInput){
		"请选择要做的处理":  func(in *core.JobInput) {},
		"请重新选择":     func(in *core.JobInput) { in.Mix.Style = "clean" },
		"不属于当前用户":   func(in *core.JobInput) { in.Assets = []string{"theirs"} },
		"这里只能处理视频":  func(in *core.JobInput) { in.Assets = []string{"song"} },
		"时长，请重新上传":  func(in *core.JobInput) { in.Assets, in.Mix.Post.Speed = []string{"unread"}, 2 },
		"视频重复":      func(in *core.JobInput) { in.Assets = []string{"clip", "clip"} },
		"超过 1 GB":   func(in *core.JobInput) { in.Assets, in.Mix.Post.Speed = []string{"huge"}, 2 },
		"4 秒到 6 分钟": func(in *core.JobInput) { in.Assets, in.Mix.Post.Translate = []string{"short"}, "英语" },
		"看着画面配音效": func(in *core.JobInput) {
			in.Assets, in.Mix.Post.Effects = []string{"short"}, "按画面里的动作和环境配上声音"
		},
		// A sound claimed to be made already, which is no one's, does not get past this.
		"才能看着画面配音效": func(in *core.JobInput) {
			in.Assets, in.Mix.Post.Effects, in.Mix.Post.Made = []string{"short"}, "按画面里的动作和环境配上声音", map[string]string{"effects-0": "asset:nothing"}
		},
		// Its sounds would be made for its first six minutes: a clip after them would get none, and be paid for.
		"第 1 条视频超过 6 分钟，请先剪短，再配音效": func(in *core.JobInput) {
			in.Assets, in.Mix.Post.Effects, in.Mix.Post.Clips = []string{"film"}, "雨声和关门声", []core.PostClip{{From: 600, To: 630}}
		},
		"画面比例":       func(in *core.JobInput) { in.Ratio = "2:1" },
		"创作项目不存在":    func(in *core.JobInput) { in.SessionID, in.Mix.Post.Speed = "nobody", 2 },
		"背景音乐需要上传音频": func(in *core.JobInput) { in.Mix.Music = "asset:pic" },
		"配乐要求最多":     func(in *core.JobInput) { in.Mix.AIMusic, in.Mix.MusicNote = true, strings.Repeat("长", 101) },
		"自动识别字幕暂不可用": func(in *core.JobInput) { in.Mix.Post.Subtitles = &core.PostSubtitles{} },
		"去字幕暂不可用":    func(in *core.JobInput) { in.Mix.Post.Erase = true },
	} {
		w := call(a, "POST", "/api/jobs/quote", user, "", postInput(edit))
		if w.Code != 400 || !strings.Contains(w.Body.String(), want) {
			t.Error(want, w.Code, w.Body.String())
		}
	}
	// Cutting a long video is fine, and so is music for what comes out; music too low to hear is as loud as usual.
	cut := postInput(func(in *core.JobInput) {
		in.Assets, in.Mix.Post.Clips, in.Mix.AIMusic, in.Mix.MusicVolume = []string{"film"}, []core.PostClip{{From: 600, To: 630}}, true, 0.0001
	})
	var q struct{ Units int64 }
	if w := call(a, "POST", "/api/jobs/quote", user, "", cut); w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &q) != nil || q.Units == 0 {
		t.Fatal(w.Code, w.Body.String())
	}
	cut.ExpectedCostUnits = &q.Units
	var made core.Job
	if w := call(a, "POST", "/api/jobs", user, "post-quiet", cut); w.Code != 202 || json.Unmarshal(w.Body.Bytes(), &made) != nil || made.Input.Mix.MusicVolume != 0.3 || made.Input.Duration != 30 {
		t.Fatal(w.Code, w.Body.String())
	}
	// With the sounds named, no one has to see the video.
	named := postInput(func(in *core.JobInput) { in.Assets, in.Mix.Post.Effects = []string{"short"}, "雨声和关门声" })
	if w := call(a, "POST", "/api/jobs/quote", user, "", named); w.Code != 200 {
		t.Error(w.Body.String())
	}
}

// A finished job is not still at work: only what 后期 had to leave out is told.
func TestAFinishedJobTellsWhatItLeftOut(t *testing.T) {
	a, user := mixFixture(t, true)
	for i, tc := range []struct {
		in          core.JobInput
		stage, told string
	}{
		{postInput(func(in *core.JobInput) { in.Mix.Post.Speed = 2 }), "没听到清楚的说话声，没有加字幕", "没听到清楚的说话声，没有加字幕"},
		{postInput(func(in *core.JobInput) { in.Mix.Post.Speed = 2 }), "正在合成成片…", ""},
		{core.JobInput{Kind: "import", Model: "hot-import", Purpose: "remake"}, "拆解原视频的钩子和分镜", ""},
	} {
		id := "done" + strconv.Itoa(i)
		if _, err := a.Store.CreateJob(t.Context(), core.Job{ID: id, UserID: "user-a", Status: "succeeded", Input: tc.in, Result: "asset:x"}); err != nil {
			t.Fatal(err)
		}
		if _, err := a.Store.Put(t.Context(), "job_progress", core.Record{ID: id, Owner: "user-a", Data: core.Data(map[string]string{"stage": tc.stage})}, 0); err != nil {
			t.Fatal(err)
		}
		var j core.Job
		if w := call(a, "GET", "/api/jobs/"+id, user, "", nil); json.Unmarshal(w.Body.Bytes(), &j) != nil || j.Status != "succeeded" || j.Stage != tc.told {
			t.Errorf("%s: %d %s", tc.stage, w.Code, w.Body.String())
		}
	}
}
