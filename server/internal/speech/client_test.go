package speech

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Submit and query are sent as 豆包语音 expects; the answer in its headers
// becomes queued, done (words in seconds), silence or failed.
func TestSubmitAndQueryFollowTheAPI(t *testing.T) {
	status := "20000001"
	var submitted map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != "key" || r.Header.Get("X-Api-Resource-Id") != "volc.seedasr.auc" || r.Header.Get("X-Api-Request-Id") != "task-1" {
			t.Error("headers", r.Header)
		}
		switch r.URL.Path {
		case "/submit":
			if r.Header.Get("X-Api-Sequence") != "-1" {
				t.Error("sequence")
			}
			_ = json.NewDecoder(r.Body).Decode(&submitted)
			w.Header().Set("X-Api-Status-Code", "20000000")
		case "/query":
			w.Header().Set("X-Api-Status-Code", status)
			w.Header().Set("X-Api-Message", "音频获取失败")
			if status == "20000000" {
				_, _ = w.Write([]byte(`{"audio_info":{"duration":3000},"result":{"text":"欢迎光临。","utterances":[{"text":"欢迎光临。","start_time":480,"end_time":1800,"words":[{"text":"欢","start_time":480,"end_time":700},{"text":"迎","start_time":700,"end_time":900},{"text":"","start_time":900,"end_time":900}]}]}}`))
			}
		}
	}))
	defer srv.Close()
	c := &Client{Key: "key", BaseURL: srv.URL}
	if err := c.Submit(t.Context(), "task-1", "https://oss.test/a.m4a", "m4a"); err != nil {
		t.Fatal(err)
	}
	audio, request := submitted["audio"].(map[string]any), submitted["request"].(map[string]any)
	if audio["url"] != "https://oss.test/a.m4a" || audio["format"] != "m4a" || request["show_utterances"] != true || request["model_name"] != "bigmodel" {
		t.Fatal(submitted)
	}
	if s, err := c.Query(t.Context(), "task-1"); err != nil || !s.Queued {
		t.Fatal(s, err)
	}
	status = "20000000"
	s, err := c.Query(t.Context(), "task-1")
	if err != nil || s.Queued || len(s.Lines) != 1 || len(s.Lines[0].Words) != 2 || s.Lines[0].Words[1].Start != 0.7 || s.Lines[0].Text != "欢迎光临。" {
		t.Fatalf("%+v %v", s, err)
	}
	status = "20000003"
	if s, _ := c.Query(t.Context(), "task-1"); s.Queued || len(s.Lines) != 0 || s.Error != "" {
		t.Fatal("silence", s)
	}
	status = "45000006"
	if s, _ := c.Query(t.Context(), "task-1"); s.Error != "45000006 音频获取失败" {
		t.Fatal(s)
	}
	if (&Client{}).Ready() {
		t.Fatal("ready without a key")
	}
}
