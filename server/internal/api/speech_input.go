package api

import (
	"bytes"
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"io"
	"log/slog"
	"net/http"
	"time"
)

// 语音输入: a short recording held to talk (MP3, up to a minute) is turned
// into text by 豆包流式语音识别2.0, for the user to read and send.
// It is understanding, not generation (AGENTS.md); the audio is not kept.
const (
	voiceMaxBytes   = 2 << 20 // a minute at the mini-program's 48 kbps is about 360 KB
	voiceMaxSeconds = 65
)

// voiceReady: 按住说话 is offered (豆包语音 set up and not switched off).
func (a *Server) voiceReady() bool { return a.Speech.Ready() && !a.VoiceInputOff }

func (a *Server) transcribeVoice(w http.ResponseWriter, r *http.Request) {
	if !a.voiceReady() {
		fail(w, 503, "语音输入暂不可用，请先打字")
		return
	}
	user := identity(r).ID
	if !a.allowAll(w, r, "说话太频繁了，请稍后再试", limit{"voice:" + user, 20}) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, voiceMaxBytes+(64<<10))
	file, _, err := r.FormFile("file")
	if err != nil {
		fail(w, 400, "录音太长或没有收到，请重新说")
		return
	}
	defer file.Close()
	audio, err := io.ReadAll(io.LimitReader(file, voiceMaxBytes+1))
	if err != nil || len(audio) == 0 || len(audio) > voiceMaxBytes {
		fail(w, 400, "录音太长或没有收到，请重新说")
		return
	}
	if frames := media.SkipID3(audio); !media.SniffMP3(frames[:min(len(frames), 4096)]) { // an MP3, tagged or not
		fail(w, 400, "录音格式不支持，请重新说")
		return
	}
	seconds, err := media.AudioDuration(bytes.NewReader(audio), "audio/mpeg")
	if err != nil || seconds <= 0 {
		fail(w, 400, "录音无法读取，请重新说")
		return
	}
	if seconds > voiceMaxSeconds {
		fail(w, 400, "一次最多说 60 秒")
		return
	}
	// The provider requires the recorded pace; leave room for its final result,
	// while staying inside the HTTP server's 90-second write timeout.
	wait := time.Duration(seconds*float64(time.Second)) + 20*time.Second
	wait = min(max(wait, 25*time.Second), 85*time.Second)
	ctx, cancel := context.WithTimeout(r.Context(), wait)
	defer cancel()
	text, err := a.Speech.Realtime(ctx, core.NewID(), audio, seconds)
	if err != nil {
		slog.Warn("voice input", "user", user, "error", err) // the reason stays in the log
		fail(w, 502, "没有识别成功，请再说一次")
		return
	}
	reply(w, 200, map[string]string{"text": text})
}
