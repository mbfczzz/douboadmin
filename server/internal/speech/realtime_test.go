package speech

import (
	"context"
	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestJoinTranscripts(t *testing.T) {
	if got := joinTranscripts([]string{"你好，", "世界。"}); got != "你好，世界。" {
		t.Fatal(got)
	}
	if got := joinTranscripts([]string{"hello", "world"}); got != "hello world" {
		t.Fatal(got)
	}
}

func TestRealtimeRequiresClosedSession(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.CloseNow()
		var event map[string]any
		if err = wsjson.Read(r.Context(), conn, &event); err != nil {
			t.Error(err)
			return
		}
		_ = wsjson.Write(r.Context(), conn, map[string]string{"type": "session.created"})
		for {
			if err = wsjson.Read(r.Context(), conn, &event); err != nil {
				t.Error(err)
				return
			}
			if event["type"] == "session.close" {
				_ = wsjson.Write(r.Context(), conn, map[string]string{"type": "conversation.item.input_audio_transcription.completed", "transcript": "不能提前采用"})
				_ = conn.Close(websocket.StatusNormalClosure, "missing session.closed")
				return
			}
		}
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	client := Client{Key: "key", RealtimeURL: "ws" + strings.TrimPrefix(server.URL, "http")}
	text, err := client.Realtime(ctx, "request", []byte("mp3 bytes"), .01)
	if err == nil || text != "" || !strings.Contains(err.Error(), "提前结束") {
		t.Fatal(text, err)
	}
}
