package vision

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// Watch has the whole video watched and returns the answer to ask as
// written. When this model cannot be used (not configured, not activated, no
// access) the fallback model watches instead.
func (c *Client) Watch(ctx context.Context, v Video, ask string) (string, error) {
	if !c.own() {
		return c.Fallback.watchVideo(ctx, v, ask)
	}
	text, err := c.watchVideo(ctx, v, ask)
	var refused *refusedError
	if errors.As(err, &refused) && c.Fallback.own() {
		return c.Fallback.watchVideo(ctx, v, ask)
	}
	return text, err
}

// fps is how many frames a second the model watches: 2 so a fast cut's
// short shots are seen (the cost is the platform's, by choice). A video over
// 5 minutes, or of unknown length, keeps 1 so its frames stay within what
// the model can take.
func (v Video) fps() float64 {
	if v.Seconds > 0 && v.Seconds <= 300 {
		return 2
	}
	return 1
}

// watchVideo reads a small video by link and uploads a large one.
func (c *Client) watchVideo(ctx context.Context, v Video, ask string) (string, error) {
	if v.Size > URLLimit {
		return c.watchFile(ctx, v, ask)
	}
	return c.watch(ctx, map[string]any{"url": v.URL, "fps": v.fps()}, ask)
}

// watch asks the model about one video_url item: {url, fps} or {file_id}.
func (c *Client) watch(ctx context.Context, video map[string]any, ask string) (string, error) {
	started := time.Now()
	body := map[string]any{
		"model": c.Model,
		"messages": []any{map[string]any{"role": "user", "content": []any{
			map[string]any{"type": "video_url", "video_url": video},
			map[string]any{"type": "text", "text": ask},
		}}},
		"temperature": 0.2,
		"max_tokens":  8192, // 12 detailed shots can pass 4096, and a cut-off JSON is no breakdown
	}
	if strings.HasPrefix(c.Model, "doubao-seed") { // no deep thinking: a breakdown does not need it
		body["thinking"] = map[string]string{"type": "disabled"}
	}
	raw, _ := json.Marshal(body)
	r, err := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(c.BaseURL, "/")+"/chat/completions", bytes.NewReader(raw))
	if err != nil {
		return "", fmt.Errorf("视频理解接口地址无效")
	}
	r.Header.Set("Authorization", "Bearer "+c.Key)
	r.Header.Set("Content-Type", "application/json")
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: 3 * time.Minute}
	}
	res, err := client.Do(r)
	if err != nil {
		slog.Warn("video understanding call", "model", c.Model, "duration_ms", time.Since(started).Milliseconds(), "error", err.Error())
		return "", fmt.Errorf("视频理解服务连接失败")
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if res.StatusCode != 200 {
		slog.Warn("video understanding call", "model", c.Model, "status", res.StatusCode, "duration_ms", time.Since(started).Milliseconds())
		return "", upstreamError(res.StatusCode, data)
	}
	var reply struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if json.Unmarshal(data, &reply) != nil || len(reply.Choices) == 0 {
		return "", fmt.Errorf("视频理解服务返回格式无效")
	}
	slog.Info("video understanding call", "model", c.Model, "status", res.StatusCode, "duration_ms", time.Since(started).Milliseconds())
	return reply.Choices[0].Message.Content, nil
}
