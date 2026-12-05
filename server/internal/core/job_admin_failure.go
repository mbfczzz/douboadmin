package core

import "time"

// JobAdminFailures holds, by job id, the jobs an administrator failed
// (生成任务 → 主动失败). Its own record, never written by a worker, so the
// reason the owner reads in 生成详情 cannot be overwritten by a late step.
const JobAdminFailures = "job_admin_failures"

// JobAdminFailure: why, by whom and when; Reason is shown to the owner as written.
type JobAdminFailure struct {
	Reason string    `json:"reason"`
	Actor  string    `json:"actor"`
	At     time.Time `json:"at"`
}
