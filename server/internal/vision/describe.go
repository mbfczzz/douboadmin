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

// A remake swaps a person in @视频1 for the one in a picture. Named only as
// "@图片1中的人物" next to a full video of someone else, a video model draws
// the original again; the text must say who the new person is. So each
// picture is described once: a person's face and hair (not clothes, pose or
// background), a product's look.
const describePerson = "这张图片中人物的脸将替换进一段视频，视频里的脸必须和图片完全一样。用一句话描述这张脸，让视频模型画出同一个人：脸型与下颌线、眉形、眼型（单双眼皮）、鼻子、嘴唇、肤色、年龄感、发型与发色，以及痣、斑点、酒窝、眼镜、耳饰等明显特征和它们的位置。不描述衣服、姿势、背景和表情，不写真实姓名，不超过 80 字，只输出描述本身。"

// Use a separate asset cache key so old face-only descriptions are never
// reused for a full replacement. A separate garment still uses describePerson.
const WholePerson = "whole_person"

const describeWholePerson = "整个人将替换进视频，视频里的脸必须和图片完全一样。用一句话描述同一个人的脸型、五官、肤色、发型发色、身形比例、整套服装的款式颜色和材质、鞋履与配饰。只写图中清晰可见的特征，不推测画外身体或衣物，不写姓名、姿势、表情或背景。限95字，只输出描述。"

const describeProduct = "这张图片中的商品将替换进一段视频。只用一句话描述它的外观：品类、颜色、材质、形状、图案和上面的文字。不描述背景，不超过 60 字，只输出描述本身。"

// Describe reads the selected person, face or product for a remake.
func (c *Client) Describe(ctx context.Context, imageURL, kind string) (string, error) {
	ask := describeProduct
	if kind == WholePerson {
		ask = describeWholePerson
	} else if kind == "person" {
		ask = describePerson
	}
	text, err := c.Picture(ctx, imageURL, ask, 300)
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
