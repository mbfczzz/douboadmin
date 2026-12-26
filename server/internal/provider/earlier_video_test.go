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
	"testing"
)

// watching is a chat model whose videos are watched by a service that answers so.
func watching(t *testing.T, s *projectStory, answers ...string) (*DirectChat, *int) {
	calls := 0
	eye := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(raw), "video_url") { // the project's pictures are looked at as well
			return
		}
		answer := answers[min(calls, len(answers)-1)]
		if calls++; answer == "" {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write(core.Data(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": answer}}}}))
	}))
	t.Cleanup(eye.Close)
	return &DirectChat{Store: s, Vision: &vision.Client{BaseURL: eye.URL, Key: "k", Model: "seed-vision"}, Assets: func(_ context.Context, j core.Job) (refs []core.Reference, err error) {
		for _, id := range j.Input.Assets {
			refs = append(refs, core.Reference{URL: "https://x/" + id, Type: map[bool]string{true: "video", false: "image"}[id == "old" || id == "source"]})
		}
		return refs, nil
	}}, &calls
}

func told(t *testing.T, p *DirectChat, j core.Job) string {
	t.Helper()
	list, err := p.messages(t.Context(), j, core.Model{ReferenceTypes: []string{"image"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(list[len(list)-1])
	return string(raw)
}

const noodles = `{"summary":"店里卖面","shots":[{"start":0,"end":3,"scene":"面馆","action":"端碗","speech":"招牌面来啦"}]}`

// A video goes with one message; those after it still know what it says.
func TestALaterMessageKnowsTheVideo(t *testing.T) {
	s := story(t)
	p, calls := watching(t, s, noodles)
	first := s.turn("把人换成@图片2", "source")
	if got := told(t, p, first); !strings.Contains(got, "招牌面来啦") {
		t.Fatal(got)
	}
	s.save(first, "好的")
	for q, knows := range map[string]bool{"台词呢？": true, "视频2里说了什么": true, "视频2里的人穿什么衣服": true, "提取视频2的文案": true, "背景换成海边": false, "口播多一点": false, "不要字幕": false,
		"分析一下短视频行业": false, "帮我分析一下同行的视频": false} {
		if got := told(t, p, s.asked(q)); strings.Contains(got, "招牌面来啦") != knows {
			t.Errorf("%s: %s", q, got)
		}
	}
	if *calls != 1 {
		t.Error("watched again", *calls)
	}
	// Of a video made since, nothing is said of the one it was made from.
	made := s.turn("生成")
	made.Input.Kind, made.Input.Purpose = "video", ""
	s.save(made, "asset:x")
	if got := told(t, p, s.asked("台词呢？")); strings.Contains(got, "招牌面来啦") {
		t.Error(got)
	}
}

// "再读一次" has it read, at once; anything else waits as before.
func TestAVideoIsReadAgainWhenAsked(t *testing.T) {
	s := story(t)
	p, calls := watching(t, s, "", noodles)
	first := s.turn("分析这个视频", "source")
	if got := told(t, p, first); !strings.Contains(got, "没能读取视频画面") {
		t.Fatal(got)
	}
	s.save(first, "没能读取")
	if got := told(t, p, s.asked("台词呢？")); !strings.Contains(got, "没能读取视频画面") || *calls != 1 {
		t.Error(*calls, got)
	}
	if got := told(t, p, s.asked("视频2 再加载一次")); !strings.Contains(got, "招牌面来啦") || *calls != 2 {
		t.Error(*calls, got)
	}
}

// An answer that is no list of shots still tells the model of the video.
func TestAnAnswerInOwnWordsIsTold(t *testing.T) {
	s := story(t)
	p, _ := watching(t, s, strings.Repeat("老板端着一碗面走出来，对着镜头招手。", 15))
	if got := told(t, p, s.turn("分析这个视频", "source")); !strings.Contains(got, "老板端着一碗面") {
		t.Error(got)
	}
	p, _ = watching(t, s, "抱歉，看不了这条视频")
	if got := told(t, p, s.turn("分析这个视频", "old")); !strings.Contains(got, "没能读取视频画面") {
		t.Error(got)
	}
}
