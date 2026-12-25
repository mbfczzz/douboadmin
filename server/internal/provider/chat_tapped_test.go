package provider

import (
	"doubo/server/internal/core"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// 接着拍 on a video's own card goes on from that one, not from the newest.
func TestTheVideoTappedIsTheOneGoneOnFrom(t *testing.T) {
	d := filmProjectOf(t)
	older := d.make(0, "一只猫在窗台上看雨。")
	d.make(0, "猫跳下窗台。")
	j := d.ask("接着这条视频往下拍")
	j.Input.About = older
	if s := filmStep(filmTurn(t.Context(), d, j, true)); s == nil || s.Part != 2 || s.From != older || s.Picture != core.TailID(older) || s.Last.Prompt != "一只猫在窗台上看雨。" {
		t.Fatalf("%+v", s)
	}
}

// Of a drama, the part after it is written, also from a version worked over.
func TestThePartAfterTheOneTapped(t *testing.T) {
	d := filmProjectOf(t)
	first := d.begin()
	j := filmTurn(t.Context(), d, d.ask("接着拍"), true)
	d.save(d.ask("接着拍"), markedPlan(t.Context(), d, j, filmPlan(map[string]any{"title": "追赶", "prompt": "林晚冲进雨里。"})))
	second := d.make(2, "林晚冲进雨里。")
	titled := d.post(core.PostEdit{Clips: []core.PostClip{{}}, Title: "雨夜"}, 30, first)
	for _, x := range []struct {
		about string
		part  int
		from  string
	}{{"", 3, second}, {second, 3, second}, {first, 2, first}, {titled, 2, first}} {
		j := d.ask("接着这条视频往下拍")
		j.Input.About = x.about
		if s := filmStep(filmTurn(t.Context(), d, j, true)); s == nil || s.Part != x.part || s.From != x.from {
			t.Errorf("%q: %+v", x.about, s)
		}
	}
	// What is not about going on is not turned into the next part.
	j = d.ask("这条讲了什么")
	j.Input.About = first
	if s := filmStep(filmTurn(t.Context(), d, j, true)); s != nil && s.Part == 2 {
		t.Errorf("%+v", s)
	}
}

// A tap on 剪短 has that video seen and cut, whichever is the newest.
func TestTheVideoTappedIsTheOneWorkedOver(t *testing.T) {
	d := filmProjectOf(t)
	older := d.make(0, "一只猫在窗台上看雨。")
	newest := d.make(0, "猫跳下窗台。")
	d.reads[older], d.reads[newest] = reading(""), reading("")
	j := d.reelAsk("把这条视频剪短一点，去掉拖沓和重复的地方")
	j.Input.About = older
	j = reelTurn(t.Context(), d, j)
	if note := d.request(j); !slices.Equal(d.seen, []string{older}) || !strings.Contains(note, "用户点着成片1说的这句话") {
		t.Fatal(d.seen, note)
	}
	plan := "剪掉成片1开头的停顿。\n```plan\n{\"kind\":\"post\",\"title\":\"剪短\",\"clips\":[{\"from\":2,\"to\":20}]}\n```"
	if answer := markedPlan(t.Context(), d, j, plan); !strings.HasPrefix(answer, "剪掉这条开头的停顿") || !strings.Contains(answer, `"assets":["`+older+`"]`) {
		t.Fatal(answer)
	}
}

// A video made here that joined the materials (api.attachMade) stays one
// video, by either name, and the Agent is told which one the user means.
func TestAWorkAttachedIsOneVideoByEitherName(t *testing.T) {
	d := filmProjectOf(t)
	video := d.make(0, "一只猫在窗台上看雨。")
	row, _ := d.Get(t.Context(), "agent_sessions", d.turn("").Input.SessionID)
	var s core.AgentSession
	if err := json.Unmarshal(row.Data, &s); err != nil {
		t.Fatal(err)
	}
	s.Assets = append(s.Assets, video)
	row.Data = core.Data(s)
	if _, err := d.Put(t.Context(), "agent_sessions", row, row.Version); err != nil {
		t.Fatal(err)
	}
	name := d.labels()[video]
	j := d.reelAsk("给它配上雨声")
	j.Input.AgentTurn.Made = "用户说的视频就是这个项目里刚生成好的 @" + name + "。"
	j = reelTurn(t.Context(), d, j)
	note := d.request(j)
	if strings.Contains(note, name+"：用户上传") || !strings.Contains(note, "生成，素材里叫 @"+name) || !strings.Contains(note, j.Input.AgentTurn.Made) {
		t.Fatal(note)
	}
	for _, said := range []string{"成片1", "@" + name} {
		if answer := markedPlan(t.Context(), d, j, strings.Replace(postBlock, "成片2", said, 1)); !strings.Contains(answer, `"assets":["`+video+`"]`) {
			t.Error(said, answer)
		}
	}
	// What was said of a picture made here still holds; a swap in a video is a work of its own.
	names, m := map[string]string{"p": "图片9", video: name}, core.AgentMemory{Draft: core.MemoryWork{JobID: "last", Kind: "image", Prompt: "女主站在海边。"}}
	for id, fresh := range map[string]bool{"p": false, video: true} {
		in := core.JobInput{Prompt: "把女主换成微笑", Assets: []string{id}, AgentTurn: &core.AgentTurn{Made: "有"}}
		if m.NewBrief(in, names) != fresh {
			t.Error(names[id], fresh)
		}
	}
}
