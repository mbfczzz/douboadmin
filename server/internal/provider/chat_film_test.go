package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/vision"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
)

// drama is a project of a client that can follow a long drama, with one
// video model of 5–30 s; cut lists the videos a picture was taken of, seen
// those watched whole, which show what is in reads.
type drama struct {
	*projectStory
	cut, seen []string
	reads     map[string]vision.Reading
}

func filmProjectOf(t *testing.T) *drama {
	d := &drama{projectStory: story(t), reads: map[string]vision.Reading{}}
	d.put("models", "v", "", core.Model{Name: "Seedance", Kind: "video", Published: true, Available: true, Durations: []int{5, 10, 15, 30},
		Resolutions: []string{"720p"}, Modes: []string{"t2v", "omni_ref"}, ReferenceTypes: []string{"image"}})
	FrameOf = func(ctx context.Context, owner, video string, at float64) (string, error) {
		d.cut = append(d.cut, video)
		if row, err := d.Get(ctx, "assets", video); err != nil || row.Owner != owner {
			return "", core.ErrNotFound
		}
		id := core.FrameID(video, at)
		d.put("assets", id, owner, map[string]any{"type": "image/jpeg", "frameOf": video, "frameAt": at, "width": 1080, "height": 1920})
		return id, nil
	}
	var busy sync.Mutex
	ReadVideo = func(ctx context.Context, owner, video string, known bool, onWatch func()) (vision.Reading, error) {
		busy.Lock()
		defer busy.Unlock()
		r, ok := d.reads[video]
		if !ok || known && !slices.Contains(d.seen, video) {
			return r, errVideoUnwatched
		}
		if !slices.Contains(d.seen, video) {
			d.seen = append(d.seen, video)
			onWatch()
		}
		return r, nil
	}
	t.Cleanup(func() { FrameOf, ReadVideo = nil, nil })
	return d
}

func (d *drama) put(table, id, owner string, data any) {
	d.t.Helper()
	if _, err := d.Get(d.t.Context(), table, id); err == nil {
		return
	}
	if _, err := d.Put(d.t.Context(), table, core.Record{ID: id, Owner: owner, Data: core.Data(data)}, 0); err != nil {
		d.t.Fatal(err)
	}
}

func (d *drama) ask(q string, assets ...string) core.Job {
	j := d.turn(q, assets...)
	j.Input.AgentTurn = &core.AgentTurn{Film: true}
	return j
}

// make generates a part (0: a plain video) as the user confirmed it.
func (d *drama) make(part int, prompt string) string {
	j := d.turn(prompt)
	j.Input.Kind, j.Input.Purpose, j.Input.Part, j.Input.Duration, j.Input.Ratio, j.Input.Resolution = "video", "", part, 30, "9:16", "720p"
	return d.finish(j, 30)
}

// post works a video over, as its plan was confirmed.
func (d *drama) post(edit core.PostEdit, seconds float64, videos ...string) string {
	j := d.turn("后期")
	j.Input.Kind, j.Input.Purpose, j.Input.Assets, j.Input.Mix = "mix", "", videos, &core.MixInput{Style: core.PostStyle, Post: &edit}
	return d.finish(j, seconds)
}

func (d *drama) finish(j core.Job, seconds float64) string {
	d.save(j, "asset:"+core.ResultID(j.ID))
	d.put("assets", core.ResultID(j.ID), "u", map[string]any{"type": "video/mp4", "duration": seconds})
	return core.ResultID(j.ID)
}

func filmPlan(fields map[string]any) string {
	for key, value := range map[string]any{"kind": "video", "title": "雨夜", "duration": 30, "ratio": "9:16", "resolution": "720p"} {
		if fields[key] == nil {
			fields[key] = value
		}
	}
	return "好的。\n```plan\n" + string(core.Data(fields)) + "\n```"
}

var rainFilm = map[string]any{"title": "雨夜来电", "cast": []any{map[string]any{"name": "林晚", "look": "短发，米色风衣"}},
	"parts": []any{map[string]any{"title": "雨夜", "seconds": 30, "story": "林晚接到陌生来电"}, map[string]any{"title": "追赶", "seconds": 30, "story": "她冲进雨里"}, map[string]any{"title": "真相", "seconds": 30, "story": "电话那头是父亲"}}}

// begin has the outline and the first part's plan written, and confirmed.
func (d *drama) begin() string {
	d.t.Helper()
	j := d.ask("做一个90秒的短剧")
	answer := markedPlan(d.t.Context(), d, filmTurn(d.t.Context(), d, j, true), filmPlan(map[string]any{"prompt": "雨夜，林晚站在路灯下接电话。", "film": rainFilm}))
	if !strings.Contains(answer, `"part":1`) || !strings.Contains(answer, `"title":"雨夜来电"`) {
		d.t.Fatal(answer)
	}
	d.save(j, answer)
	return d.make(1, "雨夜，林晚站在路灯下接电话。")
}

func (d *drama) labels() map[string]string {
	session, err := loadSession(d.t.Context(), d, d.turn(""))
	if err != nil {
		d.t.Fatal(err)
	}
	return projectMaterials(d.t.Context(), d, d.turn(""), session.AgentSession).names
}

func (d *drama) system(j core.Job) string {
	body := map[string]any{"messages": []any{map[string]any{"role": "user", "content": j.Input.Prompt}}}
	if err := chatHistory(d.t.Context(), d, j, body, nil); err != nil {
		d.t.Fatal(err)
	}
	return body["messages"].([]any)[0].(map[string]string)["content"]
}

func TestALongDramaIsPlannedPartByPart(t *testing.T) {
	d := filmProjectOf(t)
	j := filmTurn(t.Context(), d, d.ask("帮我做一个3分钟的短剧，婆媳和好"), true)
	if s := filmStep(j); s == nil || s.Part != 1 || !slices.Equal(s.Lengths, []int{5, 10, 15, 30}) || len(d.cut) > 0 {
		t.Fatalf("%+v %v", s, d.cut)
	}
	system := d.system(j)
	if !strings.Contains(system, "【连续剧情】") || !strings.Contains(system, "每段时长只能用 5、10、15、30 秒") || strings.Contains(system, "用最接近的一个") {
		t.Fatal(system)
	}
	if note := d.request(j); !strings.Contains(note, "约 180 秒") {
		t.Fatal(note)
	}
	// One that a single video holds is planned as ever.
	for _, q := range []string{"做一个30秒的短剧", "你好", "帮我写个3分钟短剧的标题"} {
		if j = filmTurn(t.Context(), d, d.ask(q), true); filmStep(j) != nil || strings.Contains(d.system(j), "【连续剧情】") {
			t.Fatal(q)
		}
	}
	if !strings.Contains(d.system(j), "用最接近的一个") {
		t.Fatal("the lengths' advice is gone")
	}
}

// The user only says 接着拍: the end of the part before joins the project and
// the next part starts from it.
func TestTheNextPartGoesOnByItself(t *testing.T) {
	d := filmProjectOf(t)
	video := d.begin()
	asked := d.ask("接着拍下一段")
	j := filmTurn(t.Context(), d, asked, true)
	s := filmStep(j)
	if s == nil || s.Part != 2 || s.Before != core.FilmMade || s.Frame != "图片3" || s.Picture != core.TailID(video) || !s.Seen || !slices.Equal(d.cut, []string{video}) {
		t.Fatalf("%+v %v", s, d.cut)
	}
	if d.labels()[s.Picture] != "图片3" || len(j.Input.Assets) != 0 || !slices.Equal(filmShown(j).Input.Assets, []string{s.Picture}) || len(asked.Input.Assets) != 0 || filmStep(asked) != nil {
		t.Fatal(d.labels(), j.Input.Assets)
	}
	if note, row, err := keptPicture(t.Context(), d, "u", s.Picture); err != nil || row.Version != 1 || note.Status != "done" || note.Note != "第1段视频的最后一帧" {
		t.Fatal(note, err)
	}
	note := d.request(j)
	for _, want := range []string{"片名\"雨夜来电\"，共 3 段", "1. 雨夜 30 秒（已生成）", "2. 追赶 30 秒：她冲进雨里", "本轮是第 2 段", "就是 @图片3", "图已附在本条里", "人物：林晚，短发，米色风衣"} {
		if !strings.Contains(note, want) {
			t.Errorf("missing %s: %s", want, note)
		}
	}
	answer := markedPlan(t.Context(), d, j, filmPlan(map[string]any{"title": "追赶", "prompt": "林晚冲进雨里，撑伞的人回头。"}))
	for _, want := range []string{"【衔接】以@图片3为首帧", `"part":2`, `"from":"` + video + `"`, `"title":"真相"`} {
		if !strings.Contains(answer, want) {
			t.Errorf("missing %s: %s", want, answer)
		}
	}
	// Asked again, the same picture is used: the project does not fill up.
	d.save(asked, answer)
	if s = filmStep(filmTurn(t.Context(), d, d.ask("台词改短一点"), true)); s.Part != 2 || s.Frame != "图片3" || len(d.labels()) != 6 {
		t.Fatalf("%+v %v", s, d.labels())
	}
	// Then the third goes on from the second.
	second := d.make(2, "林晚冲进雨里，撑伞的人回头。")
	if s = filmStep(filmTurn(t.Context(), d, d.ask("继续"), false)); s.Part != 3 || s.Frame != "图片4" || s.From != second || s.Seen || !slices.Equal(s.Tails, []string{"图片3", "图片4"}) {
		t.Fatalf("%+v", s)
	}
}

func TestAPartNotMadeYetHasNoEnd(t *testing.T) {
	d := filmProjectOf(t)
	j := d.ask("做一个90秒的短剧")
	d.save(j, markedPlan(t.Context(), d, filmTurn(t.Context(), d, j, true), filmPlan(map[string]any{"prompt": "雨夜，林晚接电话。", "film": rainFilm})))
	if note := d.request(filmTurn(t.Context(), d, d.ask("接着拍下一段"), true)); !strings.Contains(note, "方案还没生成") {
		t.Fatal(note)
	}
	video := d.turn("雨夜，林晚接电话。")
	video.Input.Kind, video.Input.Purpose, video.Input.Part = "video", "", 1
	if _, err := d.CreateJob(t.Context(), video); err != nil {
		t.Fatal(err)
	}
	if note := d.request(filmTurn(t.Context(), d, d.ask("接着拍下一段"), true)); !strings.Contains(note, "还在生成") {
		t.Fatal(note)
	}
	c, err := d.Claim(t.Context())
	if err == nil {
		err = d.Finish(t.Context(), c, "", "生成失败")
	}
	if err != nil {
		t.Fatal(err)
	}
	if s := filmStep(filmTurn(t.Context(), d, d.ask("接着拍第二段"), true)); s.Part != 2 || s.Before != core.FilmDraft && s.Before != core.FilmMissing || len(d.cut) > 0 {
		t.Fatalf("%+v %v", s, d.cut)
	}
}

// When the picture cannot be had, the part is still written and says so.
func TestALastFrameThatCannotBeHad(t *testing.T) {
	d := filmProjectOf(t)
	d.begin()
	cut := FrameOf
	FrameOf = func(context.Context, string, string, float64) (string, error) { return "", errors.New("no picture") }
	j := filmTurn(t.Context(), d, d.ask("接着拍"), true)
	if s := filmStep(j); s.Before != core.FilmMade || s.Frame != "" || s.Seen || len(filmShown(j).Input.Assets) > 0 {
		t.Fatalf("%+v", s)
	}
	if answer := markedPlan(t.Context(), d, j, filmPlan(map[string]any{"prompt": "林晚冲进雨里。", "part": 2})); !strings.Contains(answer, "要接的画面这次没取到") || strings.Contains(answer, "首帧") || strings.Contains(answer, `"from"`) {
		t.Fatal(answer)
	}
	// So with a project that takes no more materials.
	FrameOf = cut
	row, _ := d.Get(t.Context(), "agent_sessions", "proj")
	for len(d.session.Assets) < core.MaxAgentAssets {
		id := core.NewID()
		d.put("assets", id, "u", map[string]any{"type": "image/png"})
		d.session.Assets = append(d.session.Assets, id)
	}
	row.Data = core.Data(d.session)
	if _, err := d.Put(t.Context(), "agent_sessions", row, row.Version); err != nil {
		t.Fatal(err)
	}
	if s := filmStep(filmTurn(t.Context(), d, d.ask("接着拍"), true)); s == nil || s.Frame != "" {
		t.Fatalf("%+v", s)
	}
}
