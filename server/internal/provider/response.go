package provider

import (
	"doubo/server/internal/relay"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

type Response struct {
	TaskID, Result, Status string
	Pending                bool
	Seconds                float64 // a sound model's result
}

type Rejected struct {
	Message, Details string
	Managed          relay.ManagedError
}

func (e *Rejected) Error() string { return e.Message }

func Parse(raw []byte, kind string) (Response, error) {
	var v struct {
		ID           string          `json:"id"`
		Status       string          `json:"status"`
		Error        json.RawMessage `json:"error"`
		ErrorMessage string          `json:"error_message"`
		OutputURL    string          `json:"output_url"`
		OutputURLs   []string        `json:"output_urls"`
		AudioSeconds float64         `json:"audio_seconds"`
		Data         json.RawMessage `json:"data"`
		Audio        *struct {
			URL string `json:"url"`
		} `json:"audio"`
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if json.Unmarshal(raw, &v) != nil {
		return Response{}, fmt.Errorf("上游响应格式异常，请核实任务状态")
	}
	r := Response{TaskID: v.ID, Status: v.Status, Seconds: v.AudioSeconds}
	state := strings.ToLower(v.Status)
	if (len(v.Error) > 0 && string(v.Error) != "null") || slices.Contains([]string{"failed", "error", "cancelled", "canceled"}, state) {
		// Keep upstream payloads and possible credentials out of user-visible messages.
		managed := relay.ParseManagedError(v.Error)
		message := managed.UserMessage
		if message == "" {
			message = fmt.Sprintf("上游生成失败，请检查素材和模型参数；任务编号 %s", v.ID)
		}
		return r, &Rejected{Message: message, Details: string(v.Error) + " " + v.ErrorMessage, Managed: managed}
	}
	if state != "" && !slices.Contains([]string{"succeeded", "succeed", "completed", "complete", "success", "finished", "done"}, state) {
		r.Pending = true
		return r, nil
	}
	if kind == "chat" {
		if len(v.Choices) > 0 {
			r.Result = strings.TrimSpace(v.Choices[0].Message.Content)
		}
	} else if kind == "image" {
		var err error
		r.Result, err = imageResults(raw)
		if err != nil {
			return r, err
		}
	} else {
		r.Result = v.OutputURL
		if r.Result == "" && v.Audio != nil {
			r.Result = v.Audio.URL
		}
		if len(v.OutputURLs) > 0 {
			r.Result = v.OutputURLs[0]
		}
		var data []struct {
			URL string `json:"url"`
		}
		if json.Unmarshal(v.Data, &data) == nil && len(data) > 0 && data[0].URL != "" {
			r.Result = data[0].URL
		}
		if r.Result == "" {
			r.Result = nestedResult(raw)
		}
		if r.Result != "" && !strings.HasPrefix(r.Result, "data:") && !httpsURL(r.Result) {
			return r, fmt.Errorf("上游结果地址无效")
		}
	}
	if r.Result == "" {
		if state != "" {
			// A finished task with nothing usable must stop, not poll for an hour.
			return r, &Unreadable{Fields: fieldNames(raw)}
		}
		if v.ID != "" {
			r.Pending = true
			return r, nil
		}
		return r, fmt.Errorf("上游未返回生成结果或任务编号")
	}
	return r, nil
}
