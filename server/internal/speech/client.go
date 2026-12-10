// Package speech transcribes the speech in a user's video for AI混剪 with
// 火山引擎 豆包语音's file recognition (录音文件识别 2.0, standard: submit,
// then query; it queues). It is understanding, not generation (AGENTS.md).
package speech

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

const (
	DefaultBaseURL  = "https://openspeech.bytedance.com/api/v3/auc/bigmodel"
	DefaultResource = "volc.seedasr.auc"
)

// Client calls the API with a 豆包语音 API Key (控制台 → API Key 管理).
type Client struct {
	Key, BaseURL, Resource, RealtimeURL string
	HTTP                                *http.Client
}

func (c *Client) Ready() bool { return c != nil && c.Key != "" }

// Word is one character or word and when it is said, in seconds.
type Word struct {
	Text  string  `json:"text"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
}

// Line is one utterance: its text (punctuated) and its words.
type Line struct {
	Text       string
	Start, End float64
	Words      []Word
}

// State of a task: queued (ask again later), done (Lines, none for silence)
// or failed (Error says why).
type State struct {
	Queued bool
	Lines  []Line
	Error  string
}

// Submit sends the audio (an https URL: m4a, aac, mp3 or wav) as task id.
func (c *Client) Submit(ctx context.Context, id, url, format string) error {
	body := map[string]any{
		"audio":   map[string]any{"url": url, "format": format},
		"request": map[string]any{"model_name": "bigmodel", "enable_itn": true, "enable_punc": true, "show_utterances": true},
	}
	code, msg, _, err := c.call(ctx, "/submit", id, body, true)
	if err != nil {
		return err
	}
	if code != "20000000" {
		return fmt.Errorf("语音识别提交失败：%s %s", code, msg)
	}
	return nil
}

// Query reads task id.
func (c *Client) Query(ctx context.Context, id string) (State, error) {
	code, msg, data, err := c.call(ctx, "/query", id, map[string]any{}, false)
	if err != nil {
		return State{}, err
	}
	switch code {
	case "20000001", "20000002": // processing, queued
		return State{Queued: true}, nil
	case "20000003": // silence: nothing said
		return State{}, nil
	case "20000000":
	default:
		return State{Error: code + " " + msg}, nil
	}
	var reply struct {
		Result struct {
			Utterances []struct {
				Text      string `json:"text"`
				StartTime int    `json:"start_time"`
				EndTime   int    `json:"end_time"`
				Words     []struct {
					Text      string `json:"text"`
					StartTime int    `json:"start_time"`
					EndTime   int    `json:"end_time"`
				} `json:"words"`
			} `json:"utterances"`
		} `json:"result"`
	}
	if err := json.Unmarshal(data, &reply); err != nil {
		return State{Error: "语音识别结果无法解析"}, nil
	}
	s := State{Lines: []Line{}}
	for _, u := range reply.Result.Utterances {
		line := Line{Text: u.Text, Start: ms(u.StartTime), End: ms(u.EndTime)}
		for _, w := range u.Words {
			if w.EndTime > w.StartTime && w.Text != "" {
				line.Words = append(line.Words, Word{Text: w.Text, Start: ms(w.StartTime), End: ms(w.EndTime)})
			}
		}
		if len(line.Words) > 0 {
			s.Lines = append(s.Lines, line)
		}
	}
	return s, nil
}

func ms(v int) float64 { return float64(v) / 1000 }

// call posts body; the API answers in headers (X-Api-Status-Code, X-Api-Message).
func (c *Client) call(ctx context.Context, path, id string, body any, submit bool) (string, string, []byte, error) {
	base, resource := c.BaseURL, c.Resource
	if base == "" {
		base = DefaultBaseURL
	}
	if resource == "" {
		resource = DefaultResource
	}
	raw, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+path, bytes.NewReader(raw))
	if err != nil {
		return "", "", nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Api-Key", c.Key)
	req.Header.Set("X-Api-Resource-Id", resource)
	req.Header.Set("X-Api-Request-Id", id)
	if submit {
		req.Header.Set("X-Api-Sequence", "-1")
	}
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	res, err := client.Do(req)
	if err != nil {
		return "", "", nil, err
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	code := res.Header.Get("X-Api-Status-Code")
	if code == "" {
		return "", "", nil, fmt.Errorf("语音识别 HTTP %d", res.StatusCode)
	}
	return code, res.Header.Get("X-Api-Message"), data, nil
}
