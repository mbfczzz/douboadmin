package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"encoding/json"
	"math"
	"path/filepath"
	"strings"
	"testing"
)

// 音乐小一点, said of a 后期 that is done: the same music, 旁白 and effects are
// laid over the same video again. None is made, or paid for, once more.
func TestAChangedPostUsesItsSoundsAgain(t *testing.T) {
	d := filmProjectOf(t)
	video := d.make(0, "一只猫在窗台上看雨。")
	first := d.turn("后期")
	in := postJob(core.PostEdit{Clips: []core.PostClip{{}}, Effects: "雨声", Narration: "猫在等人"}, 30, video)
	in.Mix.AIMusic, in.Mix.MusicNote, in.Mix.TTSModel, in.Voice, in.SessionID = true, "舒缓的钢琴", "tts", "沉稳男声", first.Input.SessionID
	first.Input = in
	for id, sound := range map[string]string{first.ID + "-music": "asset:m", first.ID + "-effects-0": "asset:e", first.ID + "-tts": "asset:r"} {
		d.put("executions", id, "", Execution{Phase: "succeeded", Result: sound, SoundSeconds: 30})
	}
	for _, id := range []string{"seed", "tts"} {
		d.put("models", id, "", core.Model{ID: id, Key: map[string]string{"seed": "seed-audio-1.5", "tts": "tts-1"}[id], Kind: "audio", Published: true, Available: true, Points: 1})
	}
	d.finish(first, 30)
	if price, err := MixVoiceUnits(t.Context(), d, in); err != nil || price == 0 {
		t.Fatal(price, err)
	}
	ask := func(q, plan string) (core.JobInput, string) {
		j := reelTurn(t.Context(), d, d.reelAsk(q))
		if r := reelOf(j); r == nil || !r.Told || !strings.Contains(d.request(j), `做法 {"effects":"雨声"`) {
			t.Fatalf("%s: %+v", q, r)
		}
		answer := markedPlan(t.Context(), d, j, "好。\n```plan\n"+plan+"\n```")
		d.save(j, answer)
		return planInput(t, answer), answer
	}
	again, answer := ask("音乐小一点", `{"kind":"post","base":"成片2","music":{"volume":12}}`)
	if made := again.Post().Made; len(made) != 3 || made["music"] != "asset:m" || made["effects-0"] != "asset:e" || made["reading"] != "asset:r" || again.Mix.MusicVolume != 0.12 || again.Assets[0] != video {
		t.Fatal(answer)
	}
	if price, err := MixVoiceUnits(t.Context(), d, again); err != nil || price != 0 {
		t.Error("paid for twice", price, err)
	}
	// Done again from that one, they are still the first one's.
	second := d.turn("后期")
	again.SessionID = second.Input.SessionID
	second.Input = again
	d.finish(second, 30)
	third, answer := ask("再亮一点，音乐换成吉他", `{"kind":"post","base":"成片3","look":"调亮","music":{"note":"轻快的吉他"}}`)
	if made := third.Post().Made; len(made) != 2 || made["music"] != "" || made["reading"] != "asset:r" || third.Post().Look[0] != "bright" {
		t.Error(answer)
	}
}

func planInput(t *testing.T, answer string) core.JobInput {
	t.Helper()
	_, text, _ := strings.Cut(answer, `"input":`)
	var in core.JobInput
	if err := json.NewDecoder(strings.NewReader(text)).Decode(&in); err != nil {
		t.Fatal(answer, err)
	}
	return in
}

// The worker lays them, as they are, under what is new.
func TestAPostJobIsMadeWithTheSoundsItWasGiven(t *testing.T) {
	p, s, r, _ := postFixture(t, "")
	p.Media = &madeMedia{}
	asked := []string{}
	p.Narrate = func(_ context.Context, turn core.Job) (string, error) {
		asked = append(asked, turn.ID)
		return "asset:new", nil
	}
	in := postJob(core.PostEdit{Clips: []core.PostClip{{}}, Voice: "backing", Effects: "雨声", Narration: "猫在等人", Look: []string{"bright"}, Levels: core.PostLevels{Own: 1.5},
		Logo: &core.PostLogo{Image: "asset:mark", Position: "top-left"},
		Made: map[string]string{"music": "asset:m", "reading": "asset:r", "separate-0": "asset:s"}}, 10, "v")
	in.Mix.AIMusic, in.Mix.TTSModel = true, "tts"
	j := claimMix(t, s, in)
	if _, err := p.Generate(t.Context(), j); err != nil {
		t.Fatal(err)
	}
	if len(asked) != 1 || asked[0] != j.ID+"-effects-0" {
		t.Error("only what is new is made", asked)
	}
	got, name := r.post, filepath.Base
	if name(got.Music) != "m" || name(got.Narration) != "r" || name(got.Clips[0].Sound) != "s" || name(got.Clips[0].Effects) != "new" || got.Look[0] != "bright" || got.Levels.Own != 1.5 ||
		name(got.Logo.Image) != "mark" || got.Logo.Position != "top-left" || in.Mix.Post.Logo.Image != "asset:mark" {
		t.Errorf("%+v %+v", got, got.Logo)
	}
}

// The sounds a job is priced by are those it is said to have.
func TestTheSoundsOfAPostJobHaveOneName(t *testing.T) {
	videos := []media.MixAsset{{ID: "v", Seconds: 10, Size: 1 << 20}, {ID: "w", Seconds: 10, Size: 1 << 20}}
	for _, edit := range []core.PostEdit{{Effects: "雨声", Narration: "很久以前"}, {Translate: "英语"}, {Voice: "vocal", Effects: "雨声"}, {Voice: "mute", Erase: true}} {
		edit.Clips = []core.PostClip{{}, {Asset: 1}}
		in := postJob(edit, 20, "v", "w")
		in.Mix.AIMusic = true
		names := map[string]bool{}
		for _, part := range edit.SoundParts(2, true) {
			names[part] = true
		}
		sounds := postSounds(in, videos, "")
		for _, s := range sounds {
			if !names[s.part] {
				t.Error("unknown", s.part)
			}
		}
		if len(sounds) != len(names) {
			t.Error(names, sounds)
		}
	}
}

// 调亮一点 right after a video is about it; after a picture it is not.
func TestColoursAreAskedOfTheLastVideo(t *testing.T) {
	d := filmProjectOf(t)
	d.make(0, "一只猫在窗台上看雨。")
	d.save(d.reelAsk("谢谢"), "不客气，画面偏暗的话我可以调亮。")
	if j := reelTurn(t.Context(), d, d.reelAsk("调亮一点")); !postOnly(j) {
		t.Error("the video just talked of")
	}
	poster := d.turn("一张海报")
	poster.Input.Kind, poster.Input.Purpose = "image", ""
	d.save(poster, "asset:poster")
	if j := reelTurn(t.Context(), d, d.reelAsk("调亮一点")); postOnly(j) || strings.Contains(d.system(j), "【后期】") {
		t.Error("the picture just made")
	}
	if j := reelTurn(t.Context(), d, d.reelAsk("把视频调亮一点")); !postOnly(j) {
		t.Error("the video named")
	}
}

// Two sound models: each sound is asked of, and priced by, the one that makes it.
func TestEachSoundIsMadeByItsModel(t *testing.T) {
	p, s, _, _ := postFixture(t, "")
	p.Media = &madeMedia{}
	asked := map[string]string{}
	p.Narrate = func(_ context.Context, turn core.Job) (string, error) {
		asked[turn.ID] = turn.Input.Model
		return "asset:new", nil
	}
	in := postJob(core.PostEdit{Clips: []core.PostClip{{}}, Translate: "英语", Effects: "雨声"}, 10, "v")
	in.Mix.AIMusic, in.Mix.SoundModel, in.Mix.VoicesModel = true, "dub", "voices"
	j := claimMix(t, s, in)
	if _, err := p.Generate(t.Context(), j); err != nil {
		t.Fatal(err)
	}
	for part, model := range map[string]string{"translate-0": "voices", "effects-0": "dub", "music": "dub"} {
		if asked[j.ID+"-"+part] != model {
			t.Error(part, asked)
		}
	}
	for id, price := range map[string]float64{"dub": 1, "voices": 3} {
		m := core.Model{ID: id, Key: "seed-audio-" + id, Kind: "audio", Published: true, Available: true, Points: 1}
		m.Settings.SoundPrices = map[string]float64{core.SoundDub: price, core.SoundDubVideo: price, core.SoundTranslate: price}
		if _, err := s.Put(t.Context(), "models", core.Record{ID: id, Data: core.Data(m)}, 0); err != nil {
			t.Fatal(err)
		}
	}
	list, err := soundCharges(t.Context(), s, in, nil)
	if err != nil || len(list) != 3 {
		t.Fatal(list, err)
	}
	for _, c := range list {
		if want := map[string]float64{"translate-0": 3, "effects-0": 1, "music": 1}[c.Part]; math.Abs(float64(c.Units)-want*c.Seconds*float64(core.PointScale)) > 1 {
			t.Errorf("%+v", c)
		}
	}
}

// A video made long ago is worked over like the newest: its length is known,
// and one tapped that is no longer listed is still the one that is meant.
func TestAnOldVideoIsAtHand(t *testing.T) {
	d := filmProjectOf(t)
	oldest := d.make(0, "最早的一条。")
	second := d.make(0, "第二条。")
	for range 24 {
		d.make(0, "后来的一条。")
	}
	about := func(q, video string) core.Job {
		j := d.reelAsk(q)
		j.Input.About = video
		return reelTurn(t.Context(), d, j)
	}
	j := about("变速1.5倍", oldest)
	if note := d.request(j); !strings.Contains(note, "成片1：按「最早的一条。」生成，30秒") || strings.Contains(note, "成片2：") || !strings.Contains(note, "用户点着成片1说的") {
		t.Fatal(note)
	}
	// Tapped and named by no word of the user's: the plan is for that one, whichever its writer took.
	answer := markedPlan(t.Context(), d, j, "好。\n```plan\n{\"kind\":\"post\",\"clips\":[{\"video\":\"成片2\"}],\"speed\":1.5}\n```")
	if in := planInput(t, answer); in.Assets[0] != oldest {
		t.Error(answer)
	}
	answer = markedPlan(t.Context(), d, reelTurn(t.Context(), d, d.reelAsk("变速1.5倍")), "好。\n```plan\n{\"kind\":\"post\",\"clips\":[{\"video\":\"成片2\"}],\"speed\":1.5}\n```")
	if in := planInput(t, answer); in.Assets[0] != second {
		t.Error("none tapped:", answer)
	}
	for range 80 { // more than one page of them
		d.make(0, "更晚的一条。")
	}
	j = about("变速1.5倍", oldest)
	if r := reelOf(j); r == nil || r.About != core.ReelTapped || !strings.Contains(d.request(j), core.ReelTapped+"：用户点着的那条，30秒") {
		t.Fatalf("%s", d.request(j))
	}
	for _, clips := range []string{"[]", "[{\"video\":\"" + core.ReelTapped + "\"}]"} {
		if in := planInput(t, markedPlan(t.Context(), d, j, "好。\n```plan\n{\"kind\":\"post\",\"clips\":"+clips+",\"speed\":1.5}\n```")); in.Assets[0] != oldest {
			t.Error(clips, in.Assets)
		}
	}
}

// Subtitles that came to nothing were left out, so they can be asked for again.
func TestWhatWasLeftOutCanBeAskedForAgain(t *testing.T) {
	for stage, again := range map[string]bool{notTitled: true, notHeard: true, "": false} {
		d := filmProjectOf(t)
		video := d.make(0, "一只猫在窗台上看雨。")
		first := d.turn("后期")
		in := postJob(core.PostEdit{Clips: []core.PostClip{{}}, Speed: 1.5, Subtitles: &core.PostSubtitles{}}, 10, video)
		in.SessionID = first.Input.SessionID
		first.Input = in
		d.finish(first, 10)
		d.put("job_progress", first.ID, "u", map[string]string{"stage": stage})
		j := reelTurn(t.Context(), d, d.reelAsk("字幕没加上，再加一次"))
		answer := markedPlan(t.Context(), d, j, "好。\n```plan\n{\"kind\":\"post\",\"base\":\"成片2\",\"subtitles\":{\"auto\":true}}\n```")
		if core.HasPostPlan(answer) != again || strings.Contains(answer, "已经是这样处理的") == again || strings.Contains(d.request(j), "加字幕") == again {
			t.Errorf("%q: %s", stage, answer)
		}
	}
}
