package core

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

const (
	DefaultVideoTimeoutMinutes  = 40
	ArkTimeoutMinutes           = 60
	MaxVideoTimeoutMinutes      = 1440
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
		return DefaultVideoTimeoutMinutes * time.Minute
	default:
		return 0
	}
}

// JobTimeLimitFor keeps the official Volcengine Ark video route aligned with
// its upstream minimum execution window. Ark only accepts
// execution_expires_after >= 3600 and cannot cancel a running task, so timing
// it out locally before that could refund a job that Ark still bills.
func JobTimeLimitFor(in JobInput) time.Duration {
	if in.Kind == "image" && in.Purpose == TemplateCoverPurpose {
		return 2 * time.Hour
	}
	if in.Kind == "video" || in.Kind == "mix" {
		n := in.VideoTimeoutMinutes
		if n < 1 || n > MaxVideoTimeoutMinutes {
			n = DefaultVideoTimeoutMinutes
		}
		if in.Kind == "video" && IsArkVideoModelID(in.Model) {
			n = max(n, ArkTimeoutMinutes)
		}
		return time.Duration(n) * time.Minute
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

func TimeoutFor(in JobInput) *JobTimeout {
	return &JobTimeout{Kind: in.Kind, Model: in.Model, Purpose: in.Purpose, Minutes: in.VideoTimeoutMinutes}
}

type JobTimeout struct {
	Minutes int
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
	if e.Kind == "video" || e.Kind == "mix" {
		minutes := int(JobTimeLimitFor(JobInput{Kind: e.Kind, Model: e.Model, VideoTimeoutMinutes: e.Minutes}) / time.Minute)
		prefix := ""
		if e.Kind == "video" && IsArkVideoModelID(e.Model) {
			if minutes == ArkTimeoutMinutes {
				return arkVideoTimeoutMessage
			}
			prefix = "火山方舟官方"
		}
		return fmt.Sprintf("%s视频任务超过 %d 分钟仍未返回可用结果，已超时失败", prefix, minutes)
	}
	return videoTimeoutMessage
}

var customVideoTimeout = regexp.MustCompile(`^(火山方舟官方)?视频任务超过 [1-9][0-9]{0,3} 分钟仍未返回可用结果，已超时失败`)

// IsJobTimeoutMessage also recognizes the one-hour message written by older
// deployments, so reading historical failed jobs never rewrites it as an
// unknown system error.
func IsJobTimeoutMessage(message string) bool {
	for _, prefix := range []string{imageTimeoutMessage, templateCoverTimeoutMessage, videoTimeoutMessage, arkVideoTimeoutMessage, legacy30VideoTimeout, legacyVideoTimeoutMessage} {
		if strings.HasPrefix(message, prefix) {
			return true
		}
	}
	return customVideoTimeout.MatchString(message)
}
