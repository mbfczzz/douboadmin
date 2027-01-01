package api

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/hotvideo"
	"doubo/server/internal/provider"
	"encoding/json"
	"strings"
)

// What a user (not an administrator) sees of a failed job: only the relay's
// own codes for what the user can act on (content review 5002, copyright
// 5009, a parameter or material the model cannot take 5003 / 5101–5105, a
// model that is out of service 5006 / 5201 or gave nothing in time 5007),
// each in fixed words. Anything else, and any failure without such a code,
// is a system error. Upstream text, codes and operator guidance (task ids,
// idempotency keys, channels) stay in the admin console.

type userFailure struct{ message, action string }

var (
	failSafety    = userFailure{"内容未通过安全审核", "请调整提示词或参考素材后再试。"}
	failCopyright = userFailure{"内容涉及版权限制", "请更换为有权使用的素材后再试。"}
	failSystem    = userFailure{"系统异常，生成失败，请稍后重试", ""}
	failRoute     = userFailure{"当前模型不支持这组参数或素材", "请更换模型或调整规格后再试。"}
	failInput     = userFailure{"当前模型不支持这组参数或素材", "请调整参数或参考素材后再试。"}
	// Told to try later, users sent the same job to a model without credit three and four times over.
	failModel = userFailure{"这个模型暂时用不了", "请换一个模型再试，或过一会儿再来。"}
	failLate  = userFailure{"生成超时，没有出结果", "可以再试一次，或换一个模型。"}
	failMade  = userFailure{failSystem.message, "再试还不行，就换一个模型。"}
	failChat  = userFailure{"回复失败，请稍后重试；多次失败可以换一个对话模型", ""}
)

// Reference material problems the user can fix (relay codes 5101–5104, and 5105 for a picture too large).
var failReference = map[int]userFailure{
	5101: {"参考素材时长超出模型限制", "请缩短参考素材后重新上传。"},
	5102: {"参考素材格式不受支持", "请按模型要求的格式重新上传。"},
	5103: {"参考音视频无法解析", "请重新导出或更换文件后再试。"},
	5104: {"参考图片的宽高比超出限制", "请裁剪或更换图片后再试。"},
	5105: {"这个尺寸超出当前模型的上限", "请把清晰度降一档（如 4K 改成 2K）后再试。"},
}

// Kept as written: our own outcome notes, not upstream detail.
var keptNotes = []string{"生成未完成，积分已退回", hotvideo.NoVideoImagePost, hotvideo.NoVideoMP4}

// action: the guidance shown so far (presentJob marks a missing route there).
func failureFor(code int, action, kind string) userFailure {
	switch code {
	case 5002:
		return failSafety
	case 5009:
		return failCopyright
	case 5003:
		if strings.Contains(action, "更换模型") {
			return failRoute
		}
		return failInput
	}
	if f, ok := failReference[code]; ok {
		return f
	}
	switch {
	case kind == "chat":
		return failChat
	case kind == "mix":
	case code == 5006 || code == 5201:
		return failModel
	case code == 5007:
		return failLate
	case kind == "video" || kind == "image":
		return failMade
	}
	return failSystem
}

// A failed job whose points were not returned automatically: the upstream
// outcome was not confirmed, so an administrator verifies it and returns them
// (后台 → 退回积分). Users are told plainly, in the 提交扣除 / 失败退回 terms they
// know: no 预留 / 冻结 wording (commit a1725b2).
const heldNote = "积分将在平台核实后退回，无需重复提交。"

// publicFailure rewrites a failed job for its owner's eyes; hinted: the
// message is the operator's own (模型配置 → 错误提示), kept as written.
func publicFailure(j *core.Job, hinted bool) {
	publicFailureDetail(j, hinted, "")
}

func publicFailureDetail(j *core.Job, hinted bool, cause string) {
	if j.Status != "failed" {
		return
	}
	defer func() {
		if j.BillingState == "reserved" {
			j.ErrorAction = heldNote
		}
	}()
	if hinted { // keep the operator's wording; guidance by category, not upstream's
		f := failureFor(j.ErrorCode, j.ErrorAction, j.Input.Kind)
		if j.ErrorAction = f.action; j.Input.Kind == "mix" || f == failModel || f == failLate || f == failMade {
			j.ErrorAction = "" // such reasons say what to do (provider.Mix.fail)
		}
		j.ErrorCode, j.ErrorType = 0, ""
		return
	}
	if core.IsJobTimeoutMessage(j.Error) {
		j.ErrorCode, j.ErrorType, j.ErrorAction = 0, "", ""
		return
	}
	for _, note := range keptNotes {
		if strings.HasPrefix(j.Error, note) {
			j.ErrorCode, j.ErrorType, j.ErrorAction = 0, "", ""
			return
		}
	}
	f := failureFor(j.ErrorCode, j.ErrorAction, j.Input.Kind)
	if f == failSafety && (j.Input.Kind == "image" || j.Input.Kind == "video") {
		f = reviewFailure(cause)
	}
	j.Error, j.ErrorAction = f.message, f.action
	j.ErrorCode, j.ErrorType = 0, ""
}

// Only the relay's safety code and an explicit input category together
// can narrow this notice. Never display any part of a provider response.
func reviewFailure(cause string) userFailure {
	f := failSafety
	for _, kind := range []string{"参考图片", "参考视频", "参考音频", "提示词"} {
		if !strings.Contains(cause, kind+"未通过内容安全审核") && !strings.Contains(cause, kind+"未通过安全审核") {
			continue
		}
		if f != failSafety {
			return failSafety
		}
		f = userFailure{kind + "未通过安全审核", "请检查" + kind + "，改用符合要求的内容后再试。"}
	}
	return f
}

// publicMessage is the user's text for a failed job read from the store,
// with the relay code from its execution record.
func (a *Server) publicMessage(ctx context.Context, j core.Job) string {
	if reason, ok := a.adminFailure(ctx, j.ID); ok {
		return reason // 主动失败: the administrator's own words
	}
	j.Status = "failed"
	var cause string
	if row, err := a.Store.Get(ctx, "executions", j.ID); err == nil {
		var e provider.Execution
		if json.Unmarshal(row.Data, &e) == nil {
			j.ErrorCode, j.ErrorAction = e.ErrorCode, e.ErrorAction
			cause = e.ErrorCause
			if rule, ok := a.matchErrorRule(ctx, e.ErrorCause, j.Error); ok && e.ErrorCause != "" {
				return rule.Message // 错误归档 (error_rules.go)
			}
		}
	}
	publicFailureDetail(&j, false, cause)
	return j.Error
}

// isAdmin: administrators keep the full failure detail.
func isAdmin(ctx context.Context) bool {
	actor, ok := ctx.Value(identityKey).(Identity)
	return ok && actor.Role == "admin"
}
