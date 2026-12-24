package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/vision"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// A video is watched whole (which the platform pays for) to work on it or to
// say what it shows, not to answer a question about the app.
func TestAQuestionAboutTheAppWatchesNoVideo(t *testing.T) {
	looks := func(q string) int {
		d := filmProjectOf(t)
		first := d.make(0, "一只猫在窗台上看雨。")
		d.reads[first] = reading("")
		d.save(d.reelAsk("你好"), "你好，有什么可以帮你？")
		projectTurn(t.Context(), d, d.reelAsk(q), true)
		return len(d.seen)
	}
	for _, q := range []string{"刚才的积分扣得不对", "这个功能如何使用", "视频如何下载", "生成的视频是不是可以直接发抖音", "视频生成有问题吗？一直在排队", "这个模型如何", "怎么充值", "为什么扣了这么多积分"} {
		if n := looks(q); n != 0 {
			t.Errorf("%s: watched %d", q, n)
		}
	}
	for _, q := range []string{"刚才那条视频怎么样", "这条视频有没有问题", "看看这个视频哪里穿帮了", "视频里女主说了什么", "把这条视频剪到10秒，留最精彩的部分", "帮我检查一下刚生成的视频能不能发抖音"} {
		if n := looks(q); n != 1 {
			t.Errorf("%s: watched %d", q, n)
		}
	}
}

// In a drama the part before is watched whole when the message goes on from
// it, names a part or points at a video. Other talk gets the picture it ends
// on, and what was seen of it before, without another look.
func TestOtherTalkInADramaWatchesNothingNew(t *testing.T) {
	for _, q := range []string{"怎么下载视频", "把女主的名字改成小美", "总共改成4段", "给男主出一张定妆照", "先出人物定妆照", "冲突再强一点", "结尾多留点悬念"} {
		d := filmProjectOf(t)
		first := d.begin()
		d.reads[first] = reading("26.5")
		if filmTurn(t.Context(), d, d.ask(q), true); len(d.seen) != 0 {
			t.Errorf("%s: watched %v", q, d.seen)
		}
	}
	for _, q := range []string{"接着拍", "继续", "拍第2段", "从第20秒接着拍"} {
		d := filmProjectOf(t)
		first := d.begin()
		d.reads[first] = reading("26.5")
		s := filmStep(filmTurn(t.Context(), d, d.ask(q), true))
		if s == nil || s.Part != 2 || len(d.seen) != 1 || s.Watched == "" {
			t.Errorf("%s: %+v, watched %v", q, s, d.seen)
		}
		// Seen once, it is known to whatever is said next.
		if s = filmStep(filmTurn(t.Context(), d, d.ask("冲突再强一点"), true)); s == nil || s.Watched == "" || len(d.seen) != 1 {
			t.Errorf("after %s: %+v, watched %v", q, s, d.seen)
		}
	}
}

// A drama begun from the user's own video (接着这个视频往下拍) has that video
// for its first part: 第1段 is found, and the whole is put together from it.
func TestTheUsersOwnVideoIsAPartOfTheDramaItBegan(t *testing.T) {
	d := filmProjectOf(t)
	row, err := d.Get(t.Context(), "assets", "source")
	if err == nil {
		row.Data = core.Data(map[string]any{"type": "video/mp4", "duration": 20})
		_, err = d.Put(t.Context(), "assets", row, row.Version)
	}
	if err != nil {
		t.Fatal(err)
	}
	asked := d.ask("接着这个视频往下拍", "source")
	j := filmTurn(t.Context(), d, asked, true)
	answer := markedPlan(t.Context(), d, j, filmPlan(map[string]any{"title": "追赶", "prompt": "林晚冲进雨里。", "film": rainFilm}))
	if !strings.Contains(answer, `"part":2`) || !strings.Contains(answer, `"from":"source"`) {
		t.Fatal(answer)
	}
	d.save(asked, answer)
	second := d.make(2, "林晚冲进雨里。")
	whole := projectTurn(t.Context(), d, d.reelAsk("把第1段和第2段拼成一部"), true)
	r := reelOf(whole)
	if r == nil || !slices.ContainsFunc(r.Videos, func(v core.ReelVideo) bool {
		return v.Asset == "source" && v.Part == 1 && v.What == "第1段（用户上传）"
	}) {
		t.Fatalf("%+v", r)
	}
	bound := markedPlan(t.Context(), d, whole, "好，拼起来。\n```plan\n{\"kind\":\"post\",\"title\":\"完整版\",\"clips\":[{\"video\":\"第1段\"},{\"video\":\"第2段\"}]}\n```")
	if !strings.Contains(bound, `"assets":["source","`+second+`"]`) {
		t.Fatal(bound)
	}
	// Another video of the user's, which nothing goes on from, is no part.
	if slices.ContainsFunc(r.Videos, func(v core.ReelVideo) bool { return v.Asset == "old" && v.Part != 0 }) {
		t.Error("a video beside the drama was made a part of it")
	}
}

// A video sent to go on from is watched whole once for that (chat_film_joint.go):
// the chat model is told what was seen then, and it is not watched again as an attachment.
func TestAVideoSentToGoOnFromIsWatchedOnce(t *testing.T) {
	s, p, j, _ := directFixture(t, `{"choices":[{"message":{"content":"好"}}]}`, 200)
	watches := 0
	eye := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		watches++
		_, _ = io.WriteString(w, watched)
	}))
	defer eye.Close()
	p.Vision = &vision.Client{BaseURL: eye.URL, Key: "k", Model: "seed-vision"}
	_, _ = s.Put(t.Context(), "assets", core.Record{ID: "v1", Owner: "u", Data: core.Data(map[string]any{"type": "video/mp4", "size": 1 << 20})}, 0)
	p.Assets = func(context.Context, core.Job) ([]core.Reference, error) {
		return []core.Reference{{URL: "https://x/v.mp4", Type: "video"}}, nil
	}
	m := core.Model{ID: "ds", Key: "deepseek:deepseek-chat", Name: "DeepSeek", Kind: "chat"}
	j.Input.Assets = []string{"v1"}
	j.Input.AgentTurn = &core.AgentTurn{Step: &core.FilmStep{Part: 2, From: "v1", Watched: "0–20秒 林晚跑到桥下"}}
	if _, err := p.messages(t.Context(), j, m, nil); err != nil || watches != 0 {
		t.Fatal("seen whole already:", watches, err)
	}
	j.Input.AgentTurn.Step.Watched = "" // not seen then (no 视频理解 at the time): as any attachment
	if _, err := p.messages(t.Context(), j, m, nil); err != nil || watches != 1 {
		t.Fatal(watches, err)
	}
	j.Input.AgentTurn = nil
	if _, err := p.messages(t.Context(), j, m, nil); err != nil || watches != 1 {
		t.Fatal("kept:", watches, err)
	}
}
