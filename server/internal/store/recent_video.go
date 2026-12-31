package store

import (
	"bytes"
	"doubo/server/internal/core"
	"encoding/json"
	"time"
)

// Allow intentional variations, and another take after a short pause.
const videoSubmitWindow = 30 * time.Second

// Compare validated inputs, including project, part, model settings and
// ordered files. A new price approval is not a different request.
func videoRequest(in core.JobInput) []byte {
	in.ExpectedCostUnits = nil
	if len(in.Assets) == 0 {
		in.Assets = nil
	}
	return core.Data(in)
}

func (t *memoryTransaction) RecentVideo(user string, in core.JobInput) (bool, error) {
	since := time.Now().Add(-videoSubmitWindow)
	want := videoRequest(in)
	for _, j := range t.jobs {
		if j.UserID == user && j.Input.Kind == "video" && j.CreatedAt.After(since) &&
			(j.Status == "queued" || j.Status == "running") && bytes.Equal(videoRequest(j.Input), want) {
			return true, nil
		}
	}
	return false, nil
}

func (t *mysqlTransaction) RecentVideo(user string, in core.JobInput) (bool, error) {
	// user_jobs(user_id,created_at) bounds the scan. Use the same clock as
	// INSERT, and decode the JSON since MySQL changes its representation.
	rows, err := t.tx.QueryContext(t.ctx, `SELECT input FROM jobs
		WHERE user_id=? AND created_at>UTC_TIMESTAMP(6)-INTERVAL ? SECOND
		AND status IN ('queued','running') AND input->>'$.kind'='video'`, user, int(videoSubmitWindow.Seconds()))
	if err != nil {
		return false, err
	}
	defer rows.Close()
	want := videoRequest(in)
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return false, err
		}
		var old core.JobInput
		if err := json.Unmarshal(raw, &old); err != nil {
			return false, err
		}
		if bytes.Equal(videoRequest(old), want) {
			return true, nil
		}
	}
	return false, rows.Err()
}
