package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/mixrender"
	"doubo/server/internal/speech"
	"doubo/server/internal/store"
	"doubo/server/internal/vision"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// postTestRenderer keeps how a 后期 job was put together.
type postTestRenderer struct {
	soundTestRenderer
	post   mixrender.Post
	quiet  string                  // the video without a sound
	band   [2]float64              // where subtitles were looked for
	found  string                  // …and in which file
	shown  []core.SubtitleRemoval  // the lines its pictures show coming and going, where the model saw none
	other  bool                    // the video before the subtitles is another picture
	pauses map[string][][2]float64 // the pauses in each file's sound
	broken error
}

func (r *postTestRenderer) SamePicture(context.Context, string, string) bool { return !r.other }
func (r *postTestRenderer) Quiet(_ context.Context, path string) ([][2]float64, error) {
	return r.pauses[filepath.Base(path)], nil
}

func (r *postTestRenderer) Audible(_ context.Context, path string) bool {
	return r.quiet == "" || filepath.Base(path) != r.quiet
}
func (r *postTestRenderer) FindSubtitles(_ context.Context, src string, top, foot float64) ([]core.SubtitleRemoval, error) {
	if r.band, r.found = [2]float64{top, foot}, filepath.Base(src); foot <= top { // no place named: only what the pictures themselves show
		return r.shown, nil
	}
	return []core.SubtitleRemoval{{X: 5, Y: int(top), Width: 90, Height: int(foot - top)}}, nil
}
func (r *postTestRenderer) Post(_ context.Context, p mixrender.Post, _ string) (float64, error) {
	r.post, r.renders = p, r.renders+1
	return 10, r.broken
}

func postJob(p core.PostEdit, seconds int, assets ...string) core.JobInput {
	return core.JobInput{Kind: "mix", Model: core.MixModelID, Duration: seconds, Assets: assets,
		Mix: &core.MixInput{Style: core.PostStyle, SoundModel: "seed", MusicVolume: 0.3, Post: &p}}
}

func postFixture(t *testing.T, eye string) (*Mix, *store.Memory, *postTestRenderer, *fakeSpeech) {
	f, s, r := &fakeSpeech{}, store.NewMemory(), &postTestRenderer{soundTestRenderer: soundTestRenderer{fakeRenderer: fakeRenderer{voice: 6}}}
	srv := httptest.NewServer(http.HandlerFunc(f.serve))
	see := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(eye)) }))
	t.Cleanup(srv.Close)
	t.Cleanup(see.Close)
	return &Mix{Renderer: r, Store: s, Media: &fakeMixMedia{}, Speech: &speech.Client{Key: "k", BaseURL: srv.URL},
		Vision: &vision.Client{BaseURL: see.URL, Key: "k", Model: "eye"}}, s, r, f
}

// Everything at once: what is made is asked for together, waited for without
// a render slot, then laid over the clips as they were asked for.
func TestAPostJobMakesItsSoundsThenOneVideo(t *testing.T) {
	p, s, r, f := postFixture(t, "")
	in := postJob(core.PostEdit{Clips: []core.PostClip{{Asset: 1}, {Asset: 0, From: 8, To: 18}}, Joint: core.PostFade, Voice: "vocal",
		Effects: "雨声和脚步声", Narration: "很久以前。", Subtitles: &core.PostSubtitles{Position: "top"}}, 20, "v", "w")
	in.Mix.AIMusic, in.Mix.MusicNote, in.Voice, r.quiet = true, "轻快的钢琴", "低沉的男声", "w"
	turns, ready := map[string]core.JobInput{}, false
	p.Narrate = func(_ context.Context, turn core.Job) (string, error) {
		part := strings.TrimPrefix(turn.ID, strings.SplitN(turn.ID, "-", 2)[0]+"-")
		turns[part] = turn.Input
		if !ready {
			return "", ErrPending
		}
		return "asset:voice", nil
	}
	j := claimMix(t, s, in)
	if _, err := p.Generate(t.Context(), j); !errors.Is(err, ErrPending) || r.renders != 0 {
		t.Fatal(err)
	}
	if len(turns) != 5 || turns["separate-1"].Mode != "" || turns["separate-0"].Mode != core.SoundSeparate || !slices.Equal(turns["separate-0"].Assets, []string{"v"}) ||
		!strings.Contains(turns["effects-1"].Prompt, "雨声和脚步声") || !strings.Contains(turns["music"].Prompt, "轻快的钢琴") || !strings.Contains(turns["music"].Prompt, "旁白下面") ||
		!strings.Contains(turns["reading"].Prompt, "低沉的男声") || !strings.Contains(turns["reading"].Prompt, "“很久以前。”") {
		t.Fatalf("%+v", turns)
	}
	ready = true
	var result string
	err := ErrPending
	for range 4 {
		if result, err = p.Generate(t.Context(), j); !errors.Is(err, ErrPending) {
			break
		}
	}
	if err != nil || result == "" || r.renders != 1 {
		t.Fatal(result, err, r.renders)
	}
	got := r.post
	if len(got.Clips) != 2 || filepath.Base(got.Clips[0].Path) != "w" || got.Clips[0].Sound != "" || got.Clips[1].Sound == "" || got.Clips[0].Effects == "" ||
		got.Clips[1].From != 8 || got.Clips[1].To != 18 || got.Joint != core.PostFade || got.Music == "" || got.MusicVolume != 0.3 || got.Narration == "" || got.Track.Position != "top" {
		t.Fatalf("%+v", got)
	}
	// The recogniser hears "欢迎光临" at 9–10 s of everything: in v that is
	// a second into its clip, in w and after the 旁白 it is where it was.
	if len(got.Captions) == 0 || f.submits != 3 {
		t.Fatalf("%+v submits %d", got.Captions, f.submits)
	}
	for _, c := range got.Captions {
		if c.Text != "欢迎光临" {
			t.Errorf("%+v", c)
		}
	}
}

// madeMedia has every video asked for, 10 s long.
type madeMedia struct{ fakeMixMedia }

func (m *madeMedia) MixAsset(_ context.Context, _, id string, _ ...string) (media.MixAsset, error) {
	return media.MixAsset{ID: strings.TrimPrefix(id, "asset:"), Seconds: 10, Size: 1 << 20}, nil
}

// Music asked for in one tap is written for what the video was made to show,
// also when the video was worked over before.
func TestPostMusicFitsTheVideo(t *testing.T) {
	p, s, _, _ := postFixture(t, "")
	p.Media = &madeMedia{}
	asked := ""
	p.Narrate = func(_ context.Context, turn core.Job) (string, error) {
		asked = turn.Input.Prompt
		return "", ErrPending
	}
	made := claimMix(t, s, core.JobInput{Kind: "video", Assets: []string{}, Prompt: "【约束】不要字幕\n【主体】林晚，短发\n【动作】雨夜里她追着父亲跑\n【风格】冷色电影感"})
	if err := s.Finish(t.Context(), made, "asset:"+core.ResultID(made.ID), ""); err != nil {
		t.Fatal(err)
	}
	titled := claimMix(t, s, postJob(core.PostEdit{Clips: []core.PostClip{{}}, Title: "雨夜"}, 10, core.ResultID(made.ID)))
	if err := s.Finish(t.Context(), titled, "asset:"+core.ResultID(titled.ID), ""); err != nil {
		t.Fatal(err)
	}
	for video, want := range map[string]string{core.ResultID(made.ID): "雨夜里她追着父亲跑 冷色电影感", core.ResultID(titled.ID): "雨夜里她追着父亲跑 冷色电影感", "own": ""} {
		in := postJob(core.PostEdit{Clips: []core.PostClip{{}}}, 10, video)
		in.Mix.AIMusic = true
		if _, err := p.Generate(t.Context(), claimMix(t, s, in)); !errors.Is(err, ErrPending) {
			t.Fatal(err)
		}
		if strings.Contains(asked, "视频内容") != (want != "") || !strings.Contains(asked, want) || strings.Contains(asked, "不要字幕") || strings.Contains(asked, "短发") {
			t.Error(video, asked)
		}
	}
}

func TestPostCaptionsFollowTheCut(t *testing.T) {
	videos := []media.MixAsset{{ID: "a", Seconds: 10}, {ID: "b", Seconds: 10}}
	said := map[int][]TranscriptLine{0: {{"开头，", 0, 2}, {"被剪掉一半以上", 3.8, 6}, {"还在。", 6, 8}}, 1: {{"第二段！", 1, 3}}}
	edit := &core.PostEdit{Clips: []core.PostClip{{Asset: 0, From: 5}, {Asset: 1}}, Speed: 2, Subtitles: &core.PostSubtitles{}}
	got := postCaptions(edit, videos, said, 1)
	if len(got) != 2 || got[0].Text != "还在" || got[0].In != 0.5 || got[0].Out != 1.5 || got[1].Text != "第二段！" || got[1].In != 3 || got[1].Out != 4 {
		t.Fatalf("%+v", got)
	}
	said[voiceKey] = []TranscriptLine{{"旁白", 0, 1.5}} // read a half faster: over the first line only
	if got = postCaptions(edit, videos, said, 1.25); len(got) != 2 || got[0].Text != "旁白" || math.Abs(got[0].Out-1.2) > 1e-9 || got[1].Text != "第二段！" {
		t.Fatalf("%+v", got)
	}
	edit.Subtitles.Lines = []core.PostLine{{Text: "自己写的，", At: 1, To: 2}}
	if got = postCaptions(edit, videos, said, 1); len(got) != 1 || got[0].Text != "自己写的，" {
		t.Fatalf("%+v", got)
	}
	if edit.Subtitles = nil; postCaptions(edit, videos, said, 1) != nil {
		t.Fatal("subtitles no one asked for")
	}
}

const captioned = `{"choices":[{"message":{"content":"{\"shots\":[{\"start\":0,\"end\":20,\"what\":\"说话\"}],\"join\":{\"at\":20,\"clear\":true},\"caption\":{\"top\":78,\"foot\":86}}"}}]}`

func TestAPostJobTakesOffTheSubtitlesItSaw(t *testing.T) {
	p, s, r, _ := postFixture(t, captioned)
	erase := core.PostEdit{Clips: []core.PostClip{{}}, Erase: true}
	if _, err := p.Generate(t.Context(), claimMix(t, s, postJob(erase, 20, "v"))); err != nil || r.band != [2]float64{78, 86} || len(r.post.Clips[0].Erase) != 1 {
		t.Fatal(err, r.band, r.post)
	}
	p, s, r, _ = postFixture(t, strings.Replace(captioned, `\"top\":78,\"foot\":86`, `\"top\":0,\"foot\":0`, 1))
	j := claimMix(t, s, postJob(erase, 20, "v"))
	if _, err := p.Generate(t.Context(), j); err == nil || !strings.Contains(err.Error(), "可以自己框选") || r.renders != 0 || !execution(t, s, j.ID).ErrorEditable {
		t.Fatal(err)
	}
	erase.Speed = 1.5 // with more to do, a video without subtitles is no reason to stop
	if _, err := p.Generate(t.Context(), claimMix(t, s, postJob(erase, 14, "v"))); err != nil || len(r.post.Clips[0].Erase) != 0 {
		t.Fatal(err)
	}
	// The model saw none, but lines of letters come and go in the pictures themselves: those are taken out.
	r.shown = []core.SubtitleRemoval{{X: 10, Y: 80, Width: 80, Height: 7}}
	erase.Speed = 0
	j = claimMix(t, s, postJob(erase, 20, "v"))
	if _, err := p.Generate(t.Context(), j); err != nil || r.band != [2]float64{} || len(r.post.Clips[0].Erase) != 1 || r.post.Clips[0].Erase[0].Y != 80 {
		t.Fatal(err, r.band, r.post.Clips)
	}
	if row, err := s.Get(t.Context(), "job_progress", j.ID); err != nil || strings.Contains(string(row.Data), "没看到字幕") {
		t.Fatal("said to have left them:", string(row.Data), err)
	}
}

// Where the subtitles are is looked for before a sound is paid for: a look
// that fails ends the job for nothing.
func TestAPostJobLooksBeforeItPays(t *testing.T) {
	p, s, _, _ := postFixture(t, "unreadable")
	paid := 0
	p.Narrate = func(context.Context, core.Job) (string, error) { paid++; return "asset:voice", nil }
	j := claimMix(t, s, postJob(core.PostEdit{Clips: []core.PostClip{{}}, Erase: true, Effects: "雨声"}, 20, "v"))
	if _, err := p.Generate(t.Context(), j); err == nil || !strings.Contains(err.Error(), "没看清字幕") || paid != 0 {
		t.Fatal(err, paid)
	}
}

func TestAPostJobSaysWhatStoppedIt(t *testing.T) {
	for name, tc := range map[string]struct {
		edit core.PostEdit
		stop func(*Mix, *postTestRenderer)
		want string
		code int
	}{
		"silent":       {core.PostEdit{Clips: []core.PostClip{{}}, Translate: "英语"}, func(_ *Mix, r *postTestRenderer) { r.quiet = "v" }, "原视频没有声音", 5103},
		"effects":      {core.PostEdit{Clips: []core.PostClip{{}}, Effects: "雨"}, func(*Mix, *postTestRenderer) {}, "AI 配音效失败", 0},
		"gone":         {core.PostEdit{Clips: []core.PostClip{{}}, Speed: 2}, func(p *Mix, _ *postTestRenderer) { p.Media = &fakeMixMedia{missing: "v"} }, "原视频已删除", 5103},
		"unreadable":   {core.PostEdit{Clips: []core.PostClip{{}}, Speed: 2}, func(_ *Mix, r *postTestRenderer) { r.broken = &mixrender.InputError{Cause: "x"} }, "有视频无法处理", 5103},
		"nothing said": {core.PostEdit{Clips: []core.PostClip{{}}, Subtitles: &core.PostSubtitles{}}, func(p *Mix, r *postTestRenderer) { r.mute = true }, "没有听到清楚的说话声", 5103},
	} {
		p, s, r, _ := postFixture(t, "")
		p.Narrate = func(context.Context, core.Job) (string, error) { return "", errors.New("上游失败") }
		tc.stop(p, r)
		j := claimMix(t, s, postJob(tc.edit, 20, "v"))
		_, err := p.Generate(t.Context(), j)
		e := execution(t, s, j.ID)
		if err == nil || !strings.Contains(err.Error(), tc.want) || e.ErrorCode != tc.code {
			t.Error(name, err)
		}
		if said := map[bool]string{true: ChatNoticeError, false: ChatInputError}[tc.code == 0]; e.ErrorType != said { // shown as written
			t.Error(name, e.ErrorType)
		}
	}
}

// A silent video among them is not sent for 分离, nor paid for.
func TestASilentVideoOfAPostJobIsFree(t *testing.T) {
	p, s, r, _ := postFixture(t, "")
	r.quiet = "w"
	for id, v := range map[string]any{"seed": core.Model{ID: "seed", Key: "seed-audio-1.5", Kind: "audio", Published: true, Available: true}} {
		if _, err := s.Put(t.Context(), "models", core.Record{ID: id, Data: core.Data(v)}, 0); err != nil {
			t.Fatal(err)
		}
	}
	for id, seconds := range map[string]float64{"v": 20, "w": 10} {
		if _, err := s.Put(t.Context(), "assets", core.Record{ID: id, Owner: "u", Data: core.Data(media.Asset{Type: "video/mp4", Duration: seconds, Size: 1 << 20})}, 0); err != nil {
			t.Fatal(err)
		}
	}
	p.Narrate = func(ctx context.Context, turn core.Job) (string, error) {
		_, err := s.Put(ctx, "executions", core.Record{ID: turn.ID, Data: core.Data(Execution{Phase: "succeeded", Result: "asset:voice", SoundSeconds: 20})}, 0)
		return "asset:voice", err
	}
	in := postJob(core.PostEdit{Clips: []core.PostClip{{}, {Asset: 1}}, Voice: "vocal"}, 30, "v", "w")
	if hold, err := MixVoiceUnits(t.Context(), s, in); err != nil || hold != 60 {
		t.Fatal(hold, err)
	}
	j := claimPricedMix(t, s, in, 60)
	if _, err := p.Generate(t.Context(), j); err != nil {
		t.Fatal(err)
	}
	if bill, settled, err := MixBill(t.Context(), s, j, execution(t, s, j.ID)); err != nil || !settled || len(bill) != 1 || bill[0].Part != "separate-0" || bill[0].Units != 40 {
		t.Fatalf("%+v %v %v", bill, settled, err)
	}
}

// What a job could not do of several things is said on its card; the rest is
// made all the same.
func TestAPostJobSaysWhatItLeftOut(t *testing.T) {
	for want, edit := range map[string]core.PostEdit{
		"": {Clips: []core.PostClip{{}}, Speed: 1.5},
		"没听到清楚的说话声，没有加字幕": {Clips: []core.PostClip{{}}, Speed: 1.5, Subtitles: &core.PostSubtitles{}},
		"画面上没看到字幕，没有去字幕":  {Clips: []core.PostClip{{}}, Speed: 1.5, Erase: true},
	} {
		p, s, r, _ := postFixture(t, strings.Replace(captioned, `\"top\":78,\"foot\":86`, `\"top\":0,\"foot\":0`, 1))
		r.mute = true
		j := claimMix(t, s, postJob(edit, 14, "v"))
		if _, err := p.Generate(t.Context(), j); err != nil {
			t.Fatal(want, err)
		}
		row, err := s.Get(t.Context(), "job_progress", j.ID)
		if err != nil || string(row.Data) != string(core.Data(map[string]any{"stage": want})) {
			t.Errorf("%q: %s %v", want, row.Data, err)
		}
	}
}
