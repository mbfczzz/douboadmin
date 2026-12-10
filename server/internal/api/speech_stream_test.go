package api

import (
	"context"
	"doubo/server/internal/speech"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

func TestVoiceStreamForwardsAudioBeforeFinish(t *testing.T) {
	a, token, _ := setup(t)
	seen := make(chan string, 4)
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.CloseNow()
		var create map[string]any
		if err = wsjson.Read(ctx, conn, &create); err != nil || create["type"] != "session.create" {
			t.Error("create session", err)
			return
		}
		_ = wsjson.Write(ctx, conn, map[string]string{"type": "session.created"})
		for {
			var event map[string]string
			if err = wsjson.Read(ctx, conn, &event); err != nil {
				t.Error(err)
				return
			}
			switch event["type"] {
			case "input_audio_buffer.append":
				audio, err := base64.StdEncoding.DecodeString(event["audio"])
				if err != nil {
					t.Error(err)
					return
				}
				seen <- string(audio)
			case "session.close":
				_ = wsjson.Write(ctx, conn, map[string]string{"type": "conversation.item.input_audio_transcription.partial", "partial_transcript": "临时文字"})
				_ = wsjson.Write(ctx, conn, map[string]string{"type": "conversation.item.input_audio_transcription.completed", "transcript": "最终文字。"})
				_ = wsjson.Write(ctx, conn, map[string]string{"type": "session.closed"})
				return
			}
		}
	}))
	defer provider.Close()
	a.Speech = &speech.Client{Key: "speech-key", RealtimeURL: "ws" + strings.TrimPrefix(provider.URL, "http")}
	api := httptest.NewServer(a.Handler())
	defer api.Close()
	endpoint := "ws" + strings.TrimPrefix(api.URL, "http") + voiceStreamPath
	origin := "https://servicewechat.com"
	for _, check := range []struct {
		token, origin string
		code          int
	}{{"", origin, 401}, {token, "https://other.example", 403}} {
		header := http.Header{"Origin": {check.origin}}
		if check.token != "" {
			header.Set("Authorization", "Bearer "+check.token)
		}
		if _, response, err := websocket.Dial(ctx, endpoint, &websocket.DialOptions{HTTPHeader: header}); err == nil || response == nil || response.StatusCode != check.code {
			t.Fatal("unexpected handshake", check.code, response, err)
		}
	}
	header := http.Header{"Authorization": {"Bearer " + token}, "Origin": {origin}}
	conn, _, err := websocket.Dial(ctx, endpoint, &websocket.DialOptions{HTTPHeader: header})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	for _, chunk := range []string{"first", "last"} {
		if err = conn.Write(ctx, websocket.MessageBinary, []byte(chunk)); err != nil {
			t.Fatal(err)
		}
		select {
		case got := <-seen:
			if got != chunk {
				t.Fatal("wrong audio order", got)
			}
		case <-ctx.Done():
			t.Fatal("audio was held until finish")
		}
	}
	if err = conn.Write(ctx, websocket.MessageText, []byte("finish")); err != nil {
		t.Fatal(err)
	}
	var result map[string]string
	if err = wsjson.Read(ctx, conn, &result); err != nil || result["text"] != "最终文字。" {
		t.Fatal(result, err)
	}
}
