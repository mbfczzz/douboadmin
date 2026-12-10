package speech

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
)

// FlashResource is 豆包语音's 录音文件识别极速版 (one request, the text in the
// reply, no queue): what voice input in the mini-program needs. It takes
// the same API Key; the resource must be opened in the console.
const FlashResource = "volc.bigasr.auc_turbo"

// Flash transcribes a short recording (MP3, WAV or OGG Opus bytes) sent
// with the request as id; "" when nothing was said. The audio is not kept.
func (c *Client) Flash(ctx context.Context, id string, audio []byte, format string) (string, error) {
	body := map[string]any{
		"user":    map[string]any{"uid": "doubo"},
		"audio":   map[string]any{"data": base64.StdEncoding.EncodeToString(audio), "format": format},
		"request": map[string]any{"model_name": "bigmodel", "enable_itn": true, "enable_punc": true},
	}
	flash := *c
	flash.Resource = FlashResource
	code, msg, data, err := flash.call(ctx, "/recognize/flash", id, body, true)
	if err != nil {
		return "", err
	}
	switch code {
	case "20000003": // silence
		return "", nil
	case "20000000":
	default:
		return "", fmt.Errorf("语音识别失败：%s %s", code, msg)
	}
	var reply struct {
		Result struct {
			Text string `json:"text"`
		} `json:"result"`
	}
	if err := json.Unmarshal(data, &reply); err != nil {
		return "", fmt.Errorf("语音识别结果无法解析")
	}
	return strings.TrimSpace(reply.Result.Text), nil
}
