package api

import (
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/relay"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

// A 原片复刻 card is one more model of 编辑模式: offered for the source it
// can edit, taken with at least one picture, and sent with the recast_mode
// its words ask for. Its job is given the three hours it may take.
func TestARecastCardEditsWithAPictureAndItsMode(t *testing.T) {
	a, user, _ := setup(t)
	ctx := t.Context()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method+" "+r.URL.Path != "GET /managed/v1/models" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(400)
			return
		}
		_, _ = w.Write([]byte(`{"data":[
			{"id":"video-recast","modality":"video","params_schema":{"video_edit":true,"modes":["video_edit"],"recast_modes":["object_swap","motion_transfer"],
			 "resolution":["480p","720p","1080p"],"duration":["4s","30s"],"ref_limits":{"image":30,"video":1,"audio":0,"total":31}}},
			{"id":"happywan-edit","modality":"video","params_schema":{"video_edit":true,"modes":["video_edit"],"duration":["4s","45s"]}}
		]}`))
	}))
	defer upstream.Close()
	a.Relay = relay.New(upstream.URL+"/managed", "key")
	objects := &linkedObjects{link: "https://cdn.test"}
	a.Objects = objects
	a.Media = &media.Service{Store: a.Store, Objects: objects}
	put := func(table, id string, value any) {
		t.Helper()
		if _, err := a.Store.Put(ctx, table, core.Record{ID: id, Owner: "user-a", Data: core.Data(value)}, 0); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := a.Billing.Adjust(ctx, "user-a", "recast-credit", "admin", "test", 100000); err != nil {
		t.Fatal(err)
	}
	on := true
	for key, schema := range map[string]string{"video-recast": `{"modes":["video_edit"],"recast_modes":["object_swap","motion_transfer"]}`, "happywan-edit": `{"modes":["video_edit"]}`} {
		put("models", "local-"+key, core.Model{ID: "local-" + key, Name: map[string]string{"video-recast": "原片复刻", "happywan-edit": "happywan 编辑模式"}[key], Key: key, Kind: "video",
			Published: true, Available: true, ReferenceTypes: []string{"video", "image"}, Modes: []string{"video_edit"}, Durations: []int{9, 10}, Resolutions: []string{"720p"},
			ParamsSchema: json.RawMessage(schema), Settings: core.ModelSettings{RemakeVideoEdit: &on, PriceMatrix: map[string]map[string]float64{"10s": {"720p": 60}, "9s": {"720p": 54}}}})
	}
	put("assets", "source", media.Asset{Type: "video/mp4", Key: "source.mp4", Duration: 9.02, Width: 720, Height: 1280, Size: 2048})
	put("assets", "girl", media.Asset{Type: "image/jpeg", Key: "girl.jpg", Width: 720, Height: 720, Size: 1024})
	if _, err := a.Store.CreateJob(ctx, core.NewJob("user-a", "prepare-source", core.JobInput{Kind: "import", Purpose: "remake", Duration: 9})); err != nil {
		t.Fatal(err)
	}
	j, err := a.Store.Claim(ctx)
	if err != nil || a.Store.Finish(ctx, j, "asset:source", "") != nil {
		t.Fatal(err)
	}
	// (To a mini-program that edits: one before that is shown no card that only edits.)
	options := catalogGET(a, "/api/remake/"+j.ID+"/edit-options", user, caps107+","+capabilityAgentEdit).Body.String()
	if old := call(a, "GET", "/api/remake/"+j.ID+"/edit-options", user, "", nil).Body.String(); !strings.Contains(old, `"models":{}`) {
		t.Error("offered to a mini-program that cannot edit:", old)
	}
	for _, want := range []string{`"local-video-recast":9`, `"local-happywan-edit":9`, `"recastModes":{"local-video-recast":["object_swap","motion_transfer"]}`} {
		if !strings.Contains(options, want) {
			t.Fatalf("no %s in %s", want, options)
		}
	}
	// The mini-program is told which models are 原片复刻 (it lists them under 复刻模式), by their ways.
	shown := catalogGET(a, "/api/config", user, caps107+","+capabilityAgentEdit).Body.String()
	if !strings.Contains(shown, `"recastModes":["object_swap","motion_transfer"]`) || strings.Count(shown, `"recastModes"`) != 1 {
		t.Error("the config's models:", strings.Count(shown, `"recastModes"`))
	}
	edit := func(model, prompt, mode string, assets ...string) (int, string, core.JobInput) {
		t.Helper()
		in := core.JobInput{Kind: "video", Feature: "remake", Model: model, Mode: "video_edit", SourceID: j.ID, Duration: 10, Resolution: "720p",
			Assets: append([]string{"source"}, assets...), Prompt: prompt, RecastMode: mode}
		w := call(a, "POST", "/api/jobs/quote", user, "", in)
		var q struct{ Units int64 }
		if _ = json.Unmarshal(w.Body.Bytes(), &q); w.Code != 200 {
			return w.Code, w.Body.String(), in
		}
		in.ExpectedCostUnits = &q.Units
		w = call(a, "POST", "/api/jobs", user, core.NewID(), in)
		var made core.Job
		_ = json.Unmarshal(w.Body.Bytes(), &made)
		return w.Code, w.Body.String(), made.Input
	}
	swap := "编辑@视频1。【主体】将@视频1中的女主主体替换为@图片1中的人物。人脸必须优先替换，不能只换衣服。"
	if code, body, _ := edit("local-video-recast", "编辑@视频1。把字幕去掉。", ""); code != 400 || !strings.Contains(body, "「原片复刻」要有一张参考图才能做") {
		t.Error("taken without a picture:", code, body)
	}
	var motionJob string
	for name, c := range map[string]struct{ prompt, asked, mode string }{
		"a subject replaced":    {swap, "", core.RecastSwap},
		"a motion carried over": {"编辑@视频1。让@图片1里的角色照着@视频1的动作跳一遍。", "", core.RecastMotion},
		"asked for outright":    {swap, core.RecastMotion, core.RecastMotion},
	} {
		code, body, in := edit("local-video-recast", c.prompt, c.asked, "girl")
		if code != 202 || in.RecastMode != c.mode || in.VideoTimeoutMinutes != core.RecastMinutes || in.Prompt != c.prompt {
			t.Errorf("%s: %d %s", name, code, body)
		}
		if c.asked == core.RecastMotion {
			motionJob = body
		}
	}
	if code, body, _ := edit("local-video-recast", swap, core.RecastCreative, "girl"); code != 400 || !strings.Contains(body, "不支持这种复刻方式") {
		t.Error("a mode the card has not:", code, body)
	}
	// Sent again with its key (a retry), it is the same job; with another way, another request.
	again := core.JobInput{Kind: "video", Feature: "remake", Model: "local-video-recast", Mode: "video_edit", SourceID: j.ID, Duration: 10, Resolution: "720p",
		Assets: []string{"source", "girl"}, Prompt: swap, RecastMode: core.RecastMotion}
	var q struct{ Units int64 }
	_ = json.Unmarshal(call(a, "POST", "/api/jobs/quote", user, "", again).Body.Bytes(), &q)
	again.ExpectedCostUnits = &q.Units
	checkPendingThenFail(t, a, user, motionJob, again)
	var first, second core.Job
	one, two := call(a, "POST", "/api/jobs", user, "recast-retry-1", again), call(a, "POST", "/api/jobs", user, "recast-retry-1", again)
	_, _ = json.Unmarshal(one.Body.Bytes(), &first), json.Unmarshal(two.Body.Bytes(), &second)
	if one.Code != 202 || two.Code != 200 || first.ID == "" || first.ID != second.ID || second.Input.RecastMode != core.RecastMotion {
		t.Error("a retry is not the same job:", one.Code, two.Code, two.Body.String())
	}
	again.RecastMode = core.RecastSwap
	if other := call(a, "POST", "/api/jobs", user, "recast-retry-1", again); other.Code == 200 || other.Code == 202 {
		t.Error("another way under the same key was taken:", other.Code, other.Body.String())
	}
	// An Agent project with that video: its turn knows which of its edit models are 原片复刻 (core.RecastNote).
	names, videos, recasts := a.agentEditors(ctx, "user-a", core.AgentSession{Assets: []string{"girl", "source"}})
	if len(names) != 2 || len(videos) != 1 || videos[0] != "视频1" || len(recasts) != 1 || recasts[0].Name != "原片复刻" || len(recasts[0].Ways) != 2 || recasts[0].Ways[1] != core.RecastMotion ||
		!recasts[0].Fits || recasts[0].From != 9 || recasts[0].To != 10 || !slices.Equal(recasts[0].Videos, []string{"视频1"}) {
		t.Error(names, videos, recasts)
	}
	// Which of the project's videos it takes is told by their numbers there.
	put("assets", "sound", media.Asset{Type: "audio/mpeg", Key: "sound.mp3", Duration: 10, Size: 2048})
	put("assets", "second", media.Asset{Type: "video/mp4", Key: "second.mp4", Duration: 9.4, Width: 720, Height: 1280, Size: 2048})
	put("assets", "late", media.Asset{Type: "video/mp4", Key: "late.mp4", Duration: 40, Width: 720, Height: 1280, Size: 2048})
	if _, videos, recasts = a.agentEditors(ctx, "user-a", core.AgentSession{Assets: []string{"late", "girl", "source", "sound", "second"}}); len(recasts) != 1 || !slices.Equal(recasts[0].Videos, []string{"视频2", "视频3"}) {
		t.Error(videos, recasts)
	}
	// Told apart as the relay's list was read last: one shorter than it takes, or a card that is off there, is none
	// to be recommended, though it is offered as before.
	put("assets", "brief", media.Asset{Type: "video/mp4", Key: "brief.mp4", Duration: 8.3, Width: 720, Height: 1280, Size: 2048})
	taken := func() []core.RecastModel {
		_, _, recasts := a.agentEditors(ctx, "user-a", core.AgentSession{Assets: []string{"girl", "source", "brief"}})
		return recasts
	}
	if got := taken(); len(got) != 1 || !got[0].Fits || !slices.Equal(got[0].Videos, []string{"视频1", "视频2"}) {
		t.Error("by the list:", got)
	}
	live := a.editors.cards
	a.editors.cards = nil // not read yet: by the lengths of its own settings
	if got := taken(); !got[0].Fits || !slices.Equal(got[0].Videos, []string{"视频1"}) {
		t.Error("before it was read:", got)
	}
	a.editors.cards = map[string]*relay.VideoEditor{"happywan-edit": live["happywan-edit"]}
	if got := taken(); !got[0].Fits || len(got[0].Videos) != 0 {
		t.Error("off at the relay:", got)
	}
	a.editors.until = time.Now().Add(-10 * time.Minute) // too long ago to tell
	if got := taken(); !slices.Equal(got[0].Videos, []string{"视频1"}) {
		t.Error("read long ago:", got)
	}
	a.editors.cards, a.editors.until = live, time.Now().Add(time.Minute)
	// With no video for it (none in the project, or one too long), the turn still knows the model is there, to say how it is used.
	put("assets", "long", media.Asset{Type: "video/mp4", Key: "long.mp4", Duration: 40, Width: 720, Height: 1280, Size: 2048})
	for _, assets := range [][]string{{"girl"}, {"girl", "long"}} {
		names, videos, recasts = a.agentEditors(ctx, "user-a", core.AgentSession{Assets: assets})
		if names != nil || videos != nil || len(recasts) != 1 || recasts[0].Name != "原片复刻" || recasts[0].Fits {
			t.Error(assets, names, videos, recasts)
		}
	}
	// Any other edit card is as it was: no picture needed, no mode sent, its usual time.
	if code, body, in := edit("local-happywan-edit", "编辑@视频1。把字幕去掉。", core.RecastSwap); code != 202 || in.RecastMode != "" || in.VideoTimeoutMinutes != 0 {
		t.Error("another edit card:", code, body)
	}
}

// A 原片复刻 card takes an original as long as it lists (30 s), where any
// other card without the operator's own limit takes 15 s.
func TestARecastCardTakesItsLongOriginal(t *testing.T) {
	lengths := []int{}
	for n := 4; n <= 30; n++ {
		lengths = append(lengths, n)
	}
	card := func(schema string) core.Model {
		return core.Model{Kind: "video", Key: "k", ReferenceTypes: []string{"video", "image"}, Modes: []string{"video_edit"}, Durations: lengths, ParamsSchema: json.RawMessage(schema)}
	}
	long := editSource{id: "v", size: 4 << 20, length: 20.4, seconds: 21}
	if !long.fits(card(`{"modes":["video_edit"],"recast_modes":["object_swap","motion_transfer"]}`)) {
		t.Error("a 20 s original is not offered to 原片复刻")
	}
	if long.fits(card(`{"modes":["video_edit"]}`)) {
		t.Error("another card takes 15 s unless the operator says more")
	}
	if over := (editSource{id: "v", size: 4 << 20, length: 30.6, seconds: 31}); over.fits(card(`{"modes":["video_edit"],"recast_modes":["object_swap"]}`)) {
		t.Error("longer than the card lists")
	}
}

// While the relay cannot say what its cards take, a price is asked for again:
// answered as a refusal, a card went on to the next model, which may be one that
// makes something else.
func TestAQuoteThatCannotBeCheckedIsNoRefusal(t *testing.T) {
	a, user, _ := setup(t)
	away := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(502) }))
	defer away.Close()
	a.Relay, a.Objects = relay.New(away.URL+"/managed", "key"), &linkedObjects{link: "https://cdn.test"}
	a.Media = &media.Service{Store: a.Store, Objects: a.Objects}
	on := true
	for table, rows := range map[string]map[string]any{
		"models": {"recast": core.Model{ID: "recast", Name: "原片复刻", Key: "video-recast", Kind: "video", Published: true, Available: true, ReferenceTypes: []string{"video", "image"}, Modes: []string{"video_edit"},
			Durations: []int{10}, Resolutions: []string{"720p"}, ParamsSchema: json.RawMessage(`{"modes":["video_edit"],"recast_modes":["object_swap"]}`), Settings: core.ModelSettings{RemakeVideoEdit: &on}}},
		"assets": {"clip": media.Asset{Type: "video/mp4", Key: "clip.mp4", Duration: 9.6, Width: 720, Height: 1280, Size: 2048}, "girl": media.Asset{Type: "image/jpeg", Key: "girl.jpg", Width: 720, Height: 720, Size: 1024}},
	} {
		for id, value := range rows {
			if _, err := a.Store.Put(t.Context(), table, core.Record{ID: id, Owner: "user-a", Data: core.Data(value)}, 0); err != nil {
				t.Fatal(err)
			}
		}
	}
	in := core.JobInput{Kind: "video", Feature: "video_edit", Mode: "video_edit", Model: "recast", Duration: 10, Resolution: "720p", Assets: []string{"clip", "girl"}, Prompt: "编辑@视频1，把女主换成@图片1", RecastMode: core.RecastSwap}
	if got := call(a, "POST", "/api/jobs/quote", user, "", in); got.Code != 503 || !strings.Contains(got.Body.String(), "暂时无法核实") {
		t.Error(got.Code, got.Body.String())
	}
	in.Prompt = ""
	if got := call(a, "POST", "/api/jobs/quote", user, "", in); got.Code != 400 {
		t.Error("a refusal is one still:", got.Code, got.Body.String())
	}
}
