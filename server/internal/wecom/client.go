package wecom

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

// errUnsure: the request may have reached 企业微信 (no answer in time, the
// connection dropped after sending), so the message may be in the group.
var errUnsure = errors.New("企业微信未及时回复，消息可能已发出，为免重复未再发送")

// HTTPDoer sends the robot's requests (a fake in tests).
type HTTPDoer interface {
	Do(*http.Request) (*http.Response, error)
}

var defaultHTTP HTTPDoer = &http.Client{Timeout: 8 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// The robot takes markdown up to 4096 bytes.
const markdownLimit = 4000

// Send posts one markdown message.
func Send(ctx context.Context, client HTTPDoer, webhook, markdown string) error {
	if client == nil {
		client = defaultHTTP
	}
	return post(ctx, client, webhook, map[string]any{"msgtype": "markdown", "markdown": map[string]string{"content": clip(markdown, markdownLimit)}})
}

// Mention posts a text message @-ing the members (markdown cannot @ by
// mobile or "@all"); nothing when there is nobody.
func Mention(ctx context.Context, client HTTPDoer, webhook string, users, mobiles []string) error {
	if client == nil {
		client = defaultHTTP
	}
	if len(users)+len(mobiles) == 0 {
		return nil
	}
	text := map[string]any{"content": "请及时处理上面的通知"}
	if len(users) > 0 {
		text["mentioned_list"] = users
	}
	if len(mobiles) > 0 {
		text["mentioned_mobile_list"] = mobiles
	}
	return post(ctx, client, webhook, map[string]any{"msgtype": "text", "text": text})
}

func post(ctx context.Context, client HTTPDoer, webhook string, body any) error {
	raw, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, "POST", webhook, bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("Webhook 地址无效")
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil { // never the error itself: its URL holds the robot key
		var dns *net.DNSError
		var op *net.OpError
		if errors.As(err, &dns) || errors.As(err, &op) && op.Op == "dial" {
			return fmt.Errorf("企业微信暂时无法连接") // never reached it: sent again later
		}
		return errUnsure
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	var out struct {
		Code int    `json:"errcode"`
		Msg  string `json:"errmsg"`
	}
	if res.StatusCode != 200 || json.Unmarshal(data, &out) != nil {
		return fmt.Errorf("企业微信返回 HTTP %d", res.StatusCode)
	}
	if out.Code != 0 {
		msg, _, _ := strings.Cut(out.Msg, ",") // the rest is a hint URL
		return &refusal{out.Code, msg}
	}
	return nil
}

// refusal: 企业微信 answered with an error code; the message did not arrive.
type refusal struct {
	code int
	msg  string
}

func (e *refusal) Error() string {
	return fmt.Sprintf("企业微信返回错误 %d：%s", e.code, e.msg)
}

// aboutCard: the message itself was refused, not refused for the robot's
// minute limit (45009), being busy (-1) or the Webhook (93xxx).
func (e *refusal) aboutCard() bool {
	return e.code != -1 && e.code != 45009 && (e.code < 93000 || e.code >= 94000)
}

// clip cuts s to at most n bytes on a character boundary.
func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[:n]
	for !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s + "…"
}
