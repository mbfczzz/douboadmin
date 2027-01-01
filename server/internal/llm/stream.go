package llm

import (
	"bufio"
	"encoding/json"
	"io"
	"strings"
)

// said is what a chunk of a streamed reply adds, or the whole of one.
type said struct {
	Content   string `json:"content"`
	Reasoning loose  `json:"reasoning_content"`
	Sealed    loose  `json:"encrypted_content"`
	Calls     pieces `json:"tool_calls"`
}

// loose is a text that no reply is to fail for: one in another shape is left out.
type loose string

func (l *loose) UnmarshalJSON(b []byte) error {
	var s string
	_ = json.Unmarshal(b, &s)
	*l = loose(s)
	return nil
}

// piece is a part of a call, and pieces those of a chunk, none where they are not
// the list that they should be.
type piece struct {
	Index    int   `json:"index"`
	ID       loose `json:"id"`
	Function struct {
		Name      loose `json:"name"`
		Arguments loose `json:"arguments"`
	} `json:"function"`
}
type pieces []piece

func (p *pieces) UnmarshalJSON(b []byte) error {
	var list []piece
	if json.Unmarshal(b, &list) == nil {
		*p = list
	}
	return nil
}

// chunk is one server-sent event of a streamed reply; the last carries usage.
type chunk struct {
	Choices []struct {
		Delta        said   `json:"delta"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage *Usage          `json:"usage"`
	Error json.RawMessage `json:"error"`
}

// builder puts the pieces of a reply together.
type builder struct {
	text, reasoning, sealed strings.Builder
	calls                   []ToolCall
	arguments               []*strings.Builder // their pieces may come by turns
	broken                  bool               // the provider gave up in the middle
}

// maxCalls is more than any reply of ours needs; an index beyond it is noise.
const maxCalls = 16

func (b *builder) add(s said) {
	b.text.WriteString(s.Content)
	b.reasoning.WriteString(string(s.Reasoning))
	b.sealed.WriteString(string(s.Sealed))
	for _, c := range s.Calls {
		if c.Index < 0 || c.Index >= maxCalls {
			continue
		}
		for len(b.calls) <= c.Index {
			b.calls, b.arguments = append(b.calls, ToolCall{}), append(b.arguments, &strings.Builder{})
		}
		call := &b.calls[c.Index]
		if c.ID != "" {
			call.ID = string(c.ID)
		}
		if name := string(c.Function.Name); name != call.Name { // whole in the first chunk, or in pieces (方舟's guide joins them)
			call.Name += name
		}
		b.arguments[c.Index].WriteString(string(c.Function.Arguments))
	}
}

func (b *builder) reply(u Usage) Reply {
	for i := range b.calls {
		b.calls[i].Arguments = b.arguments[i].String()
	}
	return Reply{Text: b.text.String(), Calls: b.calls, Usage: u, reasoning: b.reasoning.String(), sealed: b.sealed.String(), broken: b.broken}
}

// readStream collects "data: {…}" events until "data: [DONE]".
func readStream(body io.Reader, onText func(string) error, onCall func(string)) (Reply, error) {
	var b builder
	var usage Usage
	truncated := false
	lines := bufio.NewScanner(body)
	lines.Buffer(make([]byte, 64<<10), 1<<20)
	for lines.Scan() {
		data, ok := strings.CutPrefix(lines.Text(), "data:")
		data = strings.TrimSpace(data)
		if !ok || data == "" {
			continue
		}
		if data == "[DONE]" {
			usage.Truncated = truncated
			return b.reply(usage), nil
		}
		var c chunk
		if json.Unmarshal([]byte(data), &c) != nil {
			return Reply{}, &Error{Message: "对话模型返回格式无效"}
		}
		if len(c.Error) > 0 && string(c.Error) != "null" { // failed mid-reply
			return Reply{}, upstream(502, []byte(data))
		}
		if c.Usage != nil {
			usage = *c.Usage
		}
		if len(c.Choices) == 0 {
			continue
		}
		switch c.Choices[0].FinishReason {
		case "length":
			truncated = true
		case "insufficient_system_resource", "aborted":
			b.broken = true
		case "content_filter":
			return Reply{}, &Error{Message: "内容未通过安全审核，请换个说法再试", User: true}
		}
		begun := len(b.calls)
		b.add(c.Choices[0].Delta)
		if onCall != nil && len(b.calls) > begun {
			onCall(b.calls[begun].Name)
		}
		if c.Choices[0].Delta.Content != "" && onText != nil {
			if err := onText(b.text.String()); err != nil {
				return Reply{}, err
			}
		}
	}
	// Ended without [DONE]: the reply was cut off.
	return Reply{}, &Error{Message: "对话模型连接中断，请重新发送", Retry: true, Notice: true}
}

func readWhole(body io.Reader) (Reply, error) {
	data, _ := io.ReadAll(io.LimitReader(body, 4<<20))
	var whole struct {
		Choices []struct {
			Message      said   `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
		Usage *Usage `json:"usage"`
	}
	if json.Unmarshal(data, &whole) != nil || len(whole.Choices) == 0 {
		return Reply{}, &Error{Message: "对话模型返回格式无效"}
	}
	usage := Usage{}
	if whole.Usage != nil {
		usage = *whole.Usage
	}
	usage.Truncated = whole.Choices[0].FinishReason == "length"
	var b builder
	for i := range whole.Choices[0].Message.Calls { // a whole message numbers none of them
		whole.Choices[0].Message.Calls[i].Index = i
	}
	b.add(whole.Choices[0].Message)
	return b.reply(usage), nil
}
