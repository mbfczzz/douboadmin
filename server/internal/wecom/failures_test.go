package wecom

import (
	"context"
	"doubo/server/internal/core"
	"strings"
	"testing"
	"time"
)

func TestAFailureIsSentInFullThenMergedAndSummed(t *testing.T) {
	n, s, r, now := fixture(t)
	ctx := context.Background()
	_ = n.ScanFailures(ctx, cfg) // starts from now
	_, _ = s.Put(ctx, "users", core.Record{ID: "u1", Data: core.Data(map[string]string{"name": "王小明", "nickname": "小明", "phone": "13812345678"})}, 0)
	_, _ = s.Put(ctx, "users", core.Record{ID: "u2", Data: core.Data(map[string]string{"nickname": "Lily", "phone": "13900001111"})}, 0)
	_, _ = s.Put(ctx, "models", core.Record{ID: "m1", Data: core.Data(map[string]string{"name": "Sd 2.5 flash 特价1", "key": "seedance-2.5-flash"})}, 0)
	limit := execution{Error: "请求参数不符合模型要求，请检查后重试。", ErrorCause: "参考image数量超过模型限制", ErrorCode: 5003, ErrorType: "invalid_input", UpstreamCode: "InvalidParameter"}
	*now = now.Add(time.Second)
	j := fail(t, s, "u1", "m1", "video", limit, *now)
	if err := n.ScanFailures(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	n.SendPending(ctx, cfg)
	texts := r.texts()
	if len(texts) != 1 {
		t.Fatal(texts)
	}
	for _, want := range []string{"生成失败 · Sd 2.5 flash 特价1", "王小明 13812345678", "模型标识：seedance-2.5-flash",
		"视频 · 720p · 9:16 · 10 秒", "提示词（参考素材 2 个）：", "任务号：" + j.ID, "用时：",
		"错误码：5003 invalid_input（上游 InvalidParameter）", "上游原文：参考image数量超过模型限制", "竖屏 9:16 的探店视频"} {
		if !strings.Contains(texts[0], want) {
			t.Fatalf("missing %q in\n%s", want, texts[0])
		}
	}
	// Two more of the same (another user, other numbers in the text) are
	// merged; nothing more goes until the window ends.
	*now = now.Add(time.Minute)
	fail(t, s, "u2", "m1", "video", execution{Error: limit.Error, ErrorCause: "参考image数量超过模型限制（9）", ErrorCode: 5003}, *now)
	fail(t, s, "u1", "m1", "video", limit, *now)
	_ = n.ScanFailures(ctx, cfg)
	n.SendPending(ctx, cfg)
	if len(r.texts()) != 1 {
		t.Fatal("a merged failure was sent on its own", r.texts())
	}
	// A rescan reads nothing twice.
	_ = n.ScanFailures(ctx, cfg)
	*now = now.Add(31 * time.Minute)
	_ = n.ScanFailures(ctx, cfg)
	n.SendPending(ctx, cfg)
	texts = r.texts()
	if len(texts) != 2 || !strings.Contains(texts[1], "生成失败汇总 · Sd 2.5 flash 特价1") || !strings.Contains(texts[1], "同一原因又失败：2 次") || !strings.Contains(texts[1], "涉及用户：2 位") ||
		!strings.Contains(texts[1], "Lily 13900001111") || !strings.Contains(texts[1], "王小明 13812345678") {
		t.Fatal(texts)
	}
	// A different error of the same model is its own kind: sent at once.
	fail(t, s, "u1", "m1", "video", execution{Error: "生成超时", ErrorCode: 5007}, *now)
	_ = n.ScanFailures(ctx, cfg)
	n.SendPending(ctx, cfg)
	if len(r.texts()) != 3 {
		t.Fatal(r.texts())
	}
}

func TestUserCausedFailuresAndImportsStayQuietByDefault(t *testing.T) {
	n, s, r, now := fixture(t)
	ctx := context.Background()
	_ = n.ScanFailures(ctx, cfg)
	*now = now.Add(time.Second)
	fail(t, s, "u1", "m1", "image", execution{Error: "内容未通过安全审核", ErrorCode: 5002}, *now)
	fail(t, s, "u1", "m1", "chat", execution{Error: "已停止回复"}, *now)
	fail(t, s, "u1", "m1", "import", execution{Error: "链接解析失败"}, *now)
	_ = n.ScanFailures(ctx, cfg)
	n.SendPending(ctx, cfg)
	if len(r.texts()) != 0 {
		t.Fatal(r.texts())
	}
	// With 也通知用户原因的报错 (and phones masked) they are sent; imports never.
	loud := cfg
	loud.UserFailures, loud.MaskPhone = true, true
	_, _ = s.Put(ctx, "users", core.Record{ID: "u9", Data: core.Data(map[string]string{"name": "张三", "phone": "13812345678"})}, 0)
	*now = now.Add(time.Second)
	fail(t, s, "u9", "m2", "image", execution{Error: "内容未通过安全审核", ErrorCode: 5002}, *now)
	_ = n.ScanFailures(ctx, loud)
	n.SendPending(ctx, loud)
	if texts := r.texts(); len(texts) != 1 || !strings.Contains(texts[0], "张三 138****5678") {
		t.Fatal(texts)
	}
}

func TestTheRelayRunningDryIsUrgentAndMentions(t *testing.T) {
	n, s, r, now := fixture(t)
	ctx := context.Background()
	_ = n.ScanFailures(ctx, cfg)
	*now = now.Add(time.Second)
	fail(t, s, "u1", "m1", "video", execution{Error: "上游生成渠道额度不足，请联系管理员。", ErrorCode: 5201}, *now)
	_ = n.ScanFailures(ctx, cfg)
	n.SendPending(ctx, cfg)
	if len(r.got) != 2 || !strings.Contains(r.texts()[0], "严重") {
		t.Fatal(r.got)
	}
	mention := r.got[1]["text"].(map[string]any)["mentioned_mobile_list"].([]any)
	if len(mention) != 1 || mention[0] != "13800000000" {
		t.Fatal(r.got[1])
	}
}

// After a long pause (the robot was off) only the last hour is read; a
// first start reads nothing from before it.
func TestAPauseReadsOnlyTheLastHour(t *testing.T) {
	n, s, r, now := fixture(t)
	ctx := context.Background()
	fail(t, s, "u1", "m1", "image", execution{Error: "上线前的失败", ErrorCode: 5001}, *now)
	*now = now.Add(time.Second)
	_ = n.ScanFailures(ctx, cfg)
	n.SendPending(ctx, cfg)
	if len(r.got) != 0 {
		t.Fatal("a failure from before the first start was sent", r.texts())
	}
	*now = now.Add(5 * time.Hour) // the robot was off; real failures are timestamped by the store
	_ = n.ScanFailures(ctx, cfg)
	var c cursor
	_, _ = n.state(ctx, "wecom_state", "failures", &c)
	if got := now.Sub(c.At); got > time.Hour+time.Second {
		t.Fatal("read further back than an hour", got)
	}
}
