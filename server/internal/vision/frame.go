package vision

import (
	"context"
	"encoding/json"
	"math"
	"strings"
)

// AI混剪 asks two things of a picture or a video's frame: what it shows (a
// picture's one "shot", scored and matched to the script like a video's)
// and where its subject is (to keep it in frame when the cut's shape
// crops the material).

const sceneAsk = "这张图片将用于短视频剪辑。用一句话描述画面：主体、场景、动作或用途，以及画面是否清楚。不写真实姓名，不超过 40 字，只输出描述本身。"

const focusAsk = `这张图片要裁切成另一种宽高比。找出画面里最重要的主体（有人时是主要人物的脸，没有人时是主要商品或物体），只输出一个 JSON 对象，不要其他文字：{"x":0.5,"y":0.4}。x 是主体中心从左（0）到右（1）的位置，y 是从上（0）到下（1）的位置；没有明确主体时输出 {"x":0.5,"y":0.5}。`

// Scene is what a picture shows, in a sentence.
func (c *Client) Scene(ctx context.Context, imageURL string) (string, error) {
	text, err := c.Picture(ctx, imageURL, sceneAsk, 200)
	return clip(strings.Trim(text, "。.\"“”"), 80), err
}

// Focus is where the picture's subject is, 0–1 from the left and the top
// (0.5, 0.5 when the answer cannot be read).
func (c *Client) Focus(ctx context.Context, imageURL string) (x, y float64, err error) {
	text, err := c.Picture(ctx, imageURL, focusAsk, 100)
	if err != nil {
		return 0.5, 0.5, err
	}
	from, to := strings.Index(text, "{"), strings.LastIndex(text, "}")
	var at struct{ X, Y *float64 }
	if from < 0 || to <= from || json.Unmarshal([]byte(text[from:to+1]), &at) != nil || at.X == nil || at.Y == nil {
		return 0.5, 0.5, nil
	}
	unit := func(v float64) float64 {
		if math.IsNaN(v) {
			return 0.5
		}
		return math.Max(0, math.Min(1, v))
	}
	return unit(*at.X), unit(*at.Y), nil
}
