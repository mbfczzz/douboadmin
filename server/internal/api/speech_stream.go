package api

import (
	"context"
	"doubo/server/internal/core"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

const voiceStreamPath = "/api/speech/stream"

var voiceOrigins = []string{"servicewechat.com", "appservice.wx.com"}

func (a *Server) streamVoice(w http.ResponseWriter, r *http.Request) {
	// This endpoint only accepts the mini-program's explicit session header.
	if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
		fail(w, 401, "请先登录")
		return
	}
	if !a.voiceReady() {
		fail(w, 503, "语音输入暂不可用，请先打字")
		return
	}
	user := identity(r).ID
	if !a.allowAll(w, r, "说话太频繁了，请稍后再试", limit{"voice:" + user, 20}) {
		return
	}
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: voiceOrigins})
	if err != nil {
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(16 << 10)
	ctx, cancel := context.WithTimeout(r.Context(), 80*time.Second)
	defer cancel()
	n := 0
	text, err := a.Speech.StreamMP3(ctx, core.NewID(), func(ctx context.Context) ([]byte, error) {
		kind, data, err := conn.Read(ctx)
		if err != nil {
			return nil, err
		}
		if kind == websocket.MessageText && string(data) == "finish" && n > 0 {
			return nil, io.EOF
		}
		n += len(data)
		if kind != websocket.MessageBinary || len(data) == 0 || n > 512<<10 {
			return nil, errors.New("录音分片无效")
		}
		return data, nil
	})
	if err != nil {
		if status := websocket.CloseStatus(err); status == websocket.StatusNormalClosure || status == websocket.StatusGoingAway {
			return
		}
		slog.Warn("voice stream", "user", user, "error", err)
		write, done := context.WithTimeout(r.Context(), time.Second)
		defer done()
		_ = wsjson.Write(write, conn, map[string]string{"error": "没有识别成功，请再说一次"})
		return
	}
	_ = wsjson.Write(ctx, conn, map[string]string{"text": text})
}
