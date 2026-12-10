package api

import (
	"bytes"
	"doubo/server/internal/speech"
	"encoding/base64"
	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// mp3Frames: n MPEG-1 layer III frames (128 kbps, 44.1 kHz), as a recorder writes.
func mp3Frames(n int) []byte {
	frame := make([]byte, 417)
	copy(frame, []byte{0xff, 0xfb, 0x90, 0x00})
	return bytes.Repeat(frame, n)
}

func voiceRequest(t *testing.T, a *Server, token string, audio []byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, _ := form.CreateFormFile("file", "voice.mp3")
	_, _ = part.Write(audio)
	_ = form.Close()
	r := httptest.NewRequest("POST", "/api/speech/transcribe", &body)
	r.Header.Set("Content-Type", form.FormDataContentType())
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	a.Handler().ServeHTTP(w, r)
	return w
}

type voiceStreamCapture struct {
	sync.Mutex
	key, format, model string
	chunks, bytes      int
}

func voiceStreamServer(t *testing.T, capture *voiceStreamCapture) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.CloseNow()
		var create struct {
			Type    string `json:"type"`
			Session struct {
				Audio struct {
					Input struct {
						Format struct {
							Type string `json:"type"`
						} `json:"format"`
						Transcription struct {
							Model string `json:"model"`
						} `json:"transcription"`
					} `json:"input"`
				} `json:"audio"`
			} `json:"session"`
		}
		if err = wsjson.Read(r.Context(), conn, &create); err != nil {
			t.Error(err)
			return
		}
		capture.Lock()
		capture.key, capture.format, capture.model = r.Header.Get("X-Api-Key"), create.Session.Audio.Input.Format.Type, create.Session.Audio.Input.Transcription.Model
		capture.Unlock()
		if r.URL.Path == "/fail" {
			_ = wsjson.Write(r.Context(), conn, map[string]any{"type": "session.failed", "error": map[string]string{"code": "denied", "message": "internal supplier detail"}})
			return
		}
		_ = wsjson.Write(r.Context(), conn, map[string]string{"type": "session.created"})
		for {
			var event struct {
				Type  string `json:"type"`
				Audio string `json:"audio"`
			}
			if err = wsjson.Read(r.Context(), conn, &event); err != nil {
				t.Error(err)
				return
			}
			if event.Type == "input_audio_buffer.append" {
				data, decodeErr := base64.StdEncoding.DecodeString(event.Audio)
				if decodeErr != nil {
					t.Error(decodeErr)
				}
				capture.Lock()
				capture.chunks++
				capture.bytes += len(data)
				capture.Unlock()
			}
			if event.Type == "session.close" {
				_ = wsjson.Write(r.Context(), conn, map[string]string{"type": "conversation.item.input_audio_transcription.completed", "transcript": "帮我做一条"})
				_ = wsjson.Write(r.Context(), conn, map[string]string{"type": "conversation.item.input_audio_transcription.completed", "transcript": "探店视频。"})
				_ = wsjson.Write(r.Context(), conn, map[string]string{"type": "session.closed"})
				return
			}
		}
	}))
}

// 语音输入 uses 流式语音识别2.0; invalid, oversized, disabled and provider
// failures are refused without exposing supplier details.
func TestVoiceInputTranscribes(t *testing.T) {
	a, one, _ := setup(t)
	if w := voiceRequest(t, a, one, mp3Frames(4)); w.Code != 503 {
		t.Fatal("not configured", w.Code)
	}
	capture := &voiceStreamCapture{}
	fake := voiceStreamServer(t, capture)
	defer fake.Close()
	a.Speech = &speech.Client{Key: "speech-key", RealtimeURL: "ws" + strings.TrimPrefix(fake.URL, "http")}
	audio := mp3Frames(4)
	w := voiceRequest(t, a, one, audio)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"text":"帮我做一条探店视频。"`) {
		t.Fatal(w.Code, w.Body.String())
	}
	capture.Lock()
	key, format, model, chunks, sentBytes := capture.key, capture.format, capture.model, capture.chunks, capture.bytes
	capture.Unlock()
	if key != "speech-key" || format != "mp3" || model != "seed-asr-realtime-2.0" || chunks < 1 || sentBytes != len(audio) {
		t.Fatalf("key=%q format=%q model=%q chunks=%d bytes=%d", key, format, model, chunks, sentBytes)
	}
	if w := voiceRequest(t, a, one, []byte("not audio at all")); w.Code != 400 {
		t.Fatal("not an MP3", w.Code)
	}
	id3 := append([]byte{'I', 'D', '3', 3, 0, 0, 0, 0, 0, 10}, make([]byte, 10)...)
	if w := voiceRequest(t, a, one, append(append([]byte{}, id3...), mp3Frames(4)...)); w.Code != 200 {
		t.Fatal("a tagged MP3", w.Code, w.Body.String())
	}
	if w := voiceRequest(t, a, one, append(append([]byte{}, id3...), []byte("anything else")...)); w.Code != 400 {
		t.Fatal("ID3 then no frames is not an MP3", w.Code)
	}
	a.VoiceInputOff = true
	if w := voiceRequest(t, a, one, mp3Frames(4)); w.Code != 503 {
		t.Fatal("switched off", w.Code)
	}
	a.VoiceInputOff = false
	if w := voiceRequest(t, a, one, mp3Frames(70*39)); w.Code != 400 {
		t.Fatal("over a minute", w.Code, w.Body.String())
	}
	a.Speech.RealtimeURL = "ws" + strings.TrimPrefix(fake.URL, "http") + "/fail"
	if w := voiceRequest(t, a, one, mp3Frames(4)); w.Code != 502 || strings.Contains(w.Body.String(), "supplier") {
		t.Fatal(w.Code, w.Body.String())
	}
}
