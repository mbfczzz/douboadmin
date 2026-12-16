package api

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/provider"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// AI 改写文案: offered once a chat model is set up; the user's text and
// the cut's length go to it, its lines come back clean (never the model's
// own error), at most rewritesPerMinute a minute.
func TestTheScriptIsRewrittenForTheCut(t *testing.T) {
	a, user := mixFixture(t, true)
	body := map[string]any{"script": "新店开业 第二杯半价", "duration": 15}
	if w := call(a, "POST", "/api/mix/rewrite", user, "", body); w.Code != 400 || !strings.Contains(w.Body.String(), "暂不可用") {
		t.Fatal("offered without a chat model", w.Code, w.Body.String())
	}
	var asked string
	answer, failed := "```\n“新店开业啦！\n第二杯半价，快来尝鲜。”\n```", error(nil)
	a.ChatReady, a.Ask = true, func(_ context.Context, system, q string) (string, error) {
		asked = q
		return answer, failed
	}
	var cfg struct{ Rewrite bool }
	if _ = json.Unmarshal(call(a, "GET", "/api/mix/config", "", "", nil).Body.Bytes(), &cfg); !cfg.Rewrite {
		t.Fatal("not offered")
	}
	// AI混剪 closed (下架 in 模型管理): no 改写 either.
	off, offUser := mixFixture(t, false)
	off.ChatReady, off.Ask = true, a.Ask
	if w := call(off, "POST", "/api/mix/rewrite", offUser, "", body); w.Code != 400 || !strings.Contains(w.Body.String(), "暂不可用") || asked != "" {
		t.Fatal("rewritten while AI混剪 is closed", w.Code, w.Body.String())
	}
	_ = json.Unmarshal(call(off, "GET", "/api/mix/config", "", "", nil).Body.Bytes(), &cfg)
	if cfg.Rewrite {
		t.Fatal("offered while AI混剪 is closed")
	}
	if w := call(a, "POST", "/api/mix/rewrite", user, "", map[string]any{"script": " "}); w.Code != 400 || !strings.Contains(w.Body.String(), "先写下") {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := call(a, "POST", "/api/mix/rewrite", user, "", map[string]any{"script": strings.Repeat("字", core.MixScriptLimit+1)}); w.Code != 400 || !strings.Contains(w.Body.String(), "最多") || asked != "" {
		t.Fatal("an overlong script sent to the model", w.Code, w.Body.String())
	}
	w := call(a, "POST", "/api/mix/rewrite", user, "", body)
	var out struct{ Script string }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil || out.Script != "新店开业啦！\n第二杯半价，快来尝鲜。" {
		t.Fatal(w.Code, w.Body.String())
	}
	if !strings.Contains(asked, "15 秒") || !strings.Contains(asked, "60 字") || !strings.Contains(asked, "第二杯半价") {
		t.Fatal(asked)
	}
	failed = errors.New("deepseek: 401 invalid api key sk-***")
	if w := call(a, "POST", "/api/mix/rewrite", user, "", body); w.Code != 502 || strings.Contains(w.Body.String(), "deepseek") {
		t.Fatal("the model's error shown", w.Code, w.Body.String())
	}
	failed = provider.ErrAskTruncated // cut at the reply cap: not half a script
	if w := call(a, "POST", "/api/mix/rewrite", user, "", body); w.Code != 502 {
		t.Fatal("a cut script given back", w.Code, w.Body.String())
	}
	failed = nil
	for range rewritesPerMinute - 1 {
		w = call(a, "POST", "/api/mix/rewrite", user, "", body)
	}
	if w.Code != 429 {
		t.Fatal("not limited", w.Code)
	}
}
