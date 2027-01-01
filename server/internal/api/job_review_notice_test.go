package api

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/provider"
	"strings"
	"testing"
)

func TestReviewNoticeOnlyNamesExplicitlyRejectedInput(t *testing.T) {
	a, _, _ := setup(t)
	ctx := context.WithValue(t.Context(), identityKey, Identity{ID: "u", Role: "user"})
	for _, tc := range []struct{ kind, detail, want string }{
		{"video", "参考图片未通过内容安全审核，请更换图片后重试。", "参考图片未通过安全审核"},
		{"video", "参考视频未通过安全审核", "参考视频未通过安全审核"},
		{"video", "参考音频未通过安全审核", "参考音频未通过安全审核"},
		{"image", "提示词未通过安全审核", "提示词未通过安全审核"},
		{"video", "生成结果未通过内容安全审核，建议换参考图片。", failSafety.message},
		{"video", "提示词未通过安全审核，参考视频未通过安全审核", failSafety.message},
		{"chat", "参考图片未通过内容安全审核", failSafety.message},
	} {
		id := core.NewID()
		cause := "HTTP 400 upstream confidential: " + tc.detail
		row := core.Record{ID: id, Data: core.Data(provider.Execution{Phase: "failed", ErrorCode: 5002, ErrorCause: cause})}
		if _, err := a.Store.Put(ctx, "executions", row, 0); err != nil {
			t.Fatal(err)
		}
		j := core.Job{ID: id, Status: "failed", Error: "internal", UserID: "u", Input: core.JobInput{Kind: tc.kind}}
		if v := a.publicMessage(ctx, j); v != tc.want {
			t.Error(tc.kind, v)
		}
		if tc.kind == "chat" {
			continue
		}
		admin := j
		a.presentJob(ctx, &j)
		if j.Error != tc.want || j.ErrorAction == "" || strings.Contains(string(core.Data(j)), "confidential") {
			t.Error(j.Error, j.ErrorAction)
		}
		a.presentJob(context.WithValue(ctx, identityKey, Identity{Role: "admin"}), &admin)
		if admin.Error != "internal" || admin.ErrorCode != 5002 {
			t.Fatal("lost audit details")
		}
	}
}
func TestReviewNoticeKeepsReservedAndOperatorRules(t *testing.T) {
	for _, code := range []int{0, 5002, 5009, 5102} {
		for _, hint := range []bool{false, true} {
			j := core.Job{Status: "failed", BillingState: "reserved", Input: core.JobInput{Kind: "video"}, Error: "定制说明", ErrorCode: code}
			publicFailureDetail(&j, hint, "参考图片未通过内容安全审核")
			if j.ErrorAction != heldNote || hint && j.Error != "定制说明" || code != 5002 && strings.Contains(j.Error, "未通过安全审核") {
				t.Error(code, hint, j.Error, j.ErrorAction)
			}
		}
	}
}
