package vision

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const describeProduct = "这张图片中的商品将替换进一段视频。只用一句话描述它的外观：品类、颜色、材质、形状、图案和上面的文字。不描述背景，不超过 60 字，只输出描述本身。"

// Person swaps use the picture directly. Only product descriptions are inferred.
func (c *Client) DescribeProduct(ctx context.Context, imageURL string) (string, error) {
	text, err := c.Picture(ctx, imageURL, describeProduct, 300)
	if err != nil {
		return "", err
	}
	return clip(strings.Trim(text, "。.\"“”"), 100), nil
}

// Picture asks one question about one picture (a link, or a data: URL)
// and returns the answer as written. The fallback model answers when this
// one is not set up.
func (c *Client) Picture(ctx context.Context, imageURL, ask string, maxTokens int) (string, error) {
	if !c.own() {
		if c != nil && c.Fallback.own() {
			return c.Fallback.Picture(ctx, imageURL, ask, maxTokens)
		}
		return "", fmt.Errorf("视频理解未配置")
	}
	body := map[string]any{
		"model": c.Model,
		"messages": []any{map[string]any{"role": "user", "content": []any{
			map[string]any{"type": "image_url", "image_url": map[string]string{"url": imageURL}},
			map[string]any{"type": "text", "text": ask},
		}}},
		"temperature": 0.2,
		"max_tokens":  maxTokens,
	}
	if strings.HasPrefix(c.Model, "doubao-seed") {
		body["thinking"] = map[string]string{"type": "disabled"}
	}
	raw, _ := json.Marshal(body)
	r, err := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(c.BaseURL, "/")+"/chat/completions", bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	r.Header.Set("Authorization", "Bearer "+c.Key)
	r.Header.Set("Content-Type", "application/json")
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	res, err := client.Do(r)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode != 200 {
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
		return "", fmt.Errorf("图片描述返回格式无效")
	}
	return strings.TrimSpace(reply.Choices[0].Message.Content), nil
}
