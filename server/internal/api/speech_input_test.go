package api

import (
	"bytes"
	"doubo/server/internal/speech"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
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

// 语音输入: a recording becomes text by 极速版 recognition (its resource,
// the audio inline); not MP3, too long or not configured is refused, a
// failure is said without the supplier's words.
func TestVoiceInputTranscribes(t *testing.T) {
	a, one, _ := setup(t)
	if w := voiceRequest(t, a, one, mp3Frames(40)); w.Code != 503 {
		t.Fatal("not configured", w.Code)
	}
	var resource, sent string
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resource = r.Header.Get("X-Api-Resource-Id") + " " + strings.TrimPrefix(r.URL.Path, "/fail")
		b := new(bytes.Buffer)
		_, _ = b.ReadFrom(r.Body)
		sent = b.String()
		if strings.HasPrefix(r.URL.Path, "/fail") {
			w.Header().Set("X-Api-Status-Code", "45000001")
			w.Header().Set("X-Api-Message", "internal supplier detail")
			return
		}
		w.Header().Set("X-Api-Status-Code", "20000000")
		_, _ = w.Write([]byte(`{"result":{"text":" 帮我做一条探店视频。 "}}`))
	}))
	defer fake.Close()
	a.Speech = &speech.Client{Key: "k", BaseURL: fake.URL}
	w := voiceRequest(t, a, one, mp3Frames(40))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"text":"帮我做一条探店视频。"`) {
		t.Fatal(w.Code, w.Body.String())
	}
	if resource != speech.FlashResource+" /recognize/flash" || !strings.Contains(sent, `"data":"`) {
		t.Fatal(resource, sent[:min(len(sent), 120)])
	}
	if w := voiceRequest(t, a, one, []byte("not audio at all")); w.Code != 400 {
		t.Fatal("not an MP3", w.Code)
	}
	id3 := append([]byte{'I', 'D', '3', 3, 0, 0, 0, 0, 0, 10}, make([]byte, 10)...)
	if w := voiceRequest(t, a, one, append(append([]byte{}, id3...), mp3Frames(40)...)); w.Code != 200 {
		t.Fatal("a tagged MP3", w.Code, w.Body.String())
	}
	if w := voiceRequest(t, a, one, append(append([]byte{}, id3...), []byte("anything else")...)); w.Code != 400 {
		t.Fatal("ID3 then no frames is not an MP3", w.Code)
	}
	a.VoiceInputOff = true // its 极速版 not opened: not offered
	if w := voiceRequest(t, a, one, mp3Frames(40)); w.Code != 503 {
		t.Fatal("switched off", w.Code)
	}
	a.VoiceInputOff = false
	if w := voiceRequest(t, a, one, mp3Frames(70*39)); w.Code != 400 {
		t.Fatal("over a minute", w.Code, w.Body.String())
	}
	a.Speech.BaseURL = fake.URL + "/fail"
	if w := voiceRequest(t, a, one, mp3Frames(40)); w.Code != 502 || strings.Contains(w.Body.String(), "supplier") {
		t.Fatal(w.Code, w.Body.String())
	}
}
