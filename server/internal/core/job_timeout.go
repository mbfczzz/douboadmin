package core

import (
	"strings"
	"time"
)

const (
	imageTimeoutMessage         = "图片任务超过 10 分钟仍未返回可用结果，已超时失败"
	templateCoverTimeoutMessage = "批量封面任务超过 2 小时仍未返回可用结果，已超时失败"
	videoTimeoutMessage         = "视频任务超过 40 分钟仍未返回可用结果，已超时失败"
	arkVideoTimeoutMessage      = "火山方舟官方视频任务超过 1 小时仍未返回可用结果，已超时失败"
	legacy30VideoTimeout        = "视频任务超过 30 分钟仍未返回可用结果，已超时失败"
	legacyVideoTimeoutMessage   = "视频任务超过 1 小时仍未返回可用结果，已超时失败"
)

const TemplateCoverPurpose = "template_cover"

func JobTimeLimit(kind string) time.Duration {
	switch kind {
	case "image":
		return 10 * time.Minute
	case "video", "mix":
		return 40 * time.Minute
	default:
		return 0
	}
}

// JobTimeLimitFor keeps the official Volcengine Ark video route aligned with
// its upstream minimum execution window. Ark only accepts
// execution_expires_after >= 3600 and cannot cancel a running task, so timing
// it out locally after 30 minutes could refund a job that Ark still bills.
func JobTimeLimitFor(in JobInput) time.Duration {
	if in.Kind == "image" && in.Purpose == TemplateCoverPurpose {
		return 2 * time.Hour
	}
	if in.Kind == "video" && IsArkVideoModelID(in.Model) {
		return time.Hour
	}
	return JobTimeLimit(in.Kind)
}

func JobDeadline(j Job) time.Time {
	limit := JobTimeLimitFor(j.Input)
	if limit == 0 || j.CreatedAt.IsZero() {
		return time.Time{}
	}
	return j.CreatedAt.Add(limit)
}

func JobExpired(j Job, now time.Time) bool {
	deadline := JobDeadline(j)
	return !deadline.IsZero() && !now.Before(deadline)
}

type JobTimeout struct {
	Kind    string
	Model   string
	Purpose string
}

func (e *JobTimeout) Error() string {
	if e.Kind == "image" {
		if e.Purpose == TemplateCoverPurpose {
			return templateCoverTimeoutMessage
		}
		return imageTimeoutMessage
	}
	if e.Kind == "video" && IsArkVideoModelID(e.Model) {
		return arkVideoTimeoutMessage
	}
	return videoTimeoutMessage
}

// IsJobTimeoutMessage also recognizes the one-hour message written by older
// deployments, so reading historical failed jobs never rewrites it as an
// unknown system error.
func IsJobTimeoutMessage(message string) bool {
	for _, prefix := range []string{imageTimeoutMessage, templateCoverTimeoutMessage, videoTimeoutMessage, arkVideoTimeoutMessage, legacy30VideoTimeout, legacyVideoTimeoutMessage} {
		if strings.HasPrefix(message, prefix) {
			return true
		}
	}
	return false
}
