package speech

import (
	"context"
	"encoding/base64"
	"fmt"
	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const DefaultRealtimeURL = "wss://openspeech.bytedance.com/api/v3/speech-to-text/realtime"

type realtimeEvent struct {
	Type       string `json:"type"`
	Transcript string `json:"transcript"`
	Error      struct {
		Type    string `json:"type"`
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

type realtimeResult struct {
	text string
	err  error
}

// Realtime turns a complete short MP3 recording into text with the currently
// offered 流式语音识别2.0 service. The provider requires audio to be sent at
// its recorded pace; completed segments are returned only after session.closed.
func (c *Client) Realtime(ctx context.Context, id string, audio []byte, seconds float64) (string, error) {
	endpoint := c.RealtimeURL
	if endpoint == "" {
		endpoint = DefaultRealtimeURL
	}
	conn, response, err := websocket.Dial(ctx, endpoint, &websocket.DialOptions{
		HTTPHeader: http.Header{"X-Api-Key": []string{c.Key}},
	})
	if err != nil {
		if response != nil && response.Body != nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 64<<10))
			_ = response.Body.Close()
		}
		return "", fmt.Errorf("连接流式语音识别失败: %w", err)
	}
	defer conn.CloseNow()
	conn.SetReadLimit(2 << 20)
	created := make(chan struct{})
	result := make(chan realtimeResult, 1)
	go func() {
		text, err := receiveRealtime(ctx, conn, created)
		result <- realtimeResult{text, err}
	}()
	create := map[string]any{
		"type": "session.create",
		"session": map[string]any{
			"id": id, "type": "transcription",
			"audio": map[string]any{"input": map[string]any{
				"format":         map[string]any{"type": "mp3", "rate": 16000},
				"transcription":  map[string]any{"model": "seed-asr-realtime-2.0", "delay": "high"},
				"turn_detection": map[string]any{"type": "server_vad", "silence_duration_ms": 800},
			}},
		},
		"extension": map[string]any{"request": map[string]any{"enable_itn": true, "enable_punc": true}},
	}
	if err = wsjson.Write(ctx, conn, create); err != nil {
		return "", err
	}
	select {
	case <-created:
	case out := <-result:
		return "", out.err
	case <-ctx.Done():
		return "", ctx.Err()
	}
	if err = sendRealtimeAudio(ctx, conn, audio, seconds); err != nil {
		return "", err
	}
	select {
	case out := <-result:
		return out.text, out.err
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func sendRealtimeAudio(ctx context.Context, conn *websocket.Conn, audio []byte, seconds float64) error {
	const step = 100 * time.Millisecond
	parts := max(1, int(seconds*10+.999))
	chunk := max(1, (len(audio)+parts-1)/parts)
	started, index := time.Now(), 0
	for offset := 0; offset < len(audio); offset += chunk {
		if err := waitRealtime(ctx, started.Add(time.Duration(index)*step)); err != nil {
			return err
		}
		end := min(len(audio), offset+chunk)
		event := map[string]any{"type": "input_audio_buffer.append", "audio": base64.StdEncoding.EncodeToString(audio[offset:end])}
		if err := wsjson.Write(ctx, conn, event); err != nil {
			return err
		}
		index++
	}
	if err := waitRealtime(ctx, started.Add(time.Duration(seconds*float64(time.Second)))); err != nil {
		return err
	}
	return wsjson.Write(ctx, conn, map[string]string{"type": "session.close"})
}

func waitRealtime(ctx context.Context, until time.Time) error {
	delay := time.Until(until)
	if delay <= 0 {
		return nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func receiveRealtime(ctx context.Context, conn *websocket.Conn, created chan<- struct{}) (string, error) {
	parts, ready := []string{}, false
	for {
		var event realtimeEvent
		if err := wsjson.Read(ctx, conn, &event); err != nil {
			return "", fmt.Errorf("流式语音识别连接提前结束: %w", err)
		}
		switch event.Type {
		case "session.created":
			if !ready {
				close(created)
				ready = true
			}
		case "conversation.item.input_audio_transcription.completed":
			if text := strings.TrimSpace(event.Transcript); text != "" {
				parts = append(parts, text)
			}
		case "session.closed":
			if !ready {
				return "", fmt.Errorf("流式语音识别未确认会话创建")
			}
			return joinTranscripts(parts), nil
		case "session.failed", "error":
			return "", fmt.Errorf("流式语音识别失败: %s %s", event.Error.Code, event.Error.Message)
		}
	}
}

func joinTranscripts(parts []string) string {
	var out strings.Builder
	for _, part := range parts {
		if out.Len() > 0 {
			before, _ := utf8.DecodeLastRuneInString(out.String())
			after, _ := utf8.DecodeRuneInString(part)
			if unicode.IsLetter(before) && before <= unicode.MaxASCII && unicode.IsLetter(after) && after <= unicode.MaxASCII {
				out.WriteByte(' ')
			}
		}
		out.WriteString(part)
	}
	return strings.TrimSpace(out.String())
}
