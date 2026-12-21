package core

import (
	"testing"
	"time"
)

func TestGenerationTimeoutBoundariesUseCreationTime(t *testing.T) {
	now := time.Now().UTC()
	for _, tt := range []struct {
		kind, model, purpose string
		limit                time.Duration
	}{{"image", "", "", 10 * time.Minute}, {"image", "", TemplateCoverPurpose, 2 * time.Hour}, {"video", "relay-video", "", 40 * time.Minute}, {"mix", "relay-video", "", 40 * time.Minute}, {"video", "arkvideo-doubao-seedance-2-0-260128", "", time.Hour}, {"chat", "", "", 0}, {"audio", "", "", 0}, {"import", "", "", 0}} {
		j := Job{CreatedAt: now, Input: JobInput{Kind: tt.kind, Model: tt.model, Purpose: tt.purpose}}
		if JobTimeLimitFor(j.Input) != tt.limit {
			t.Fatal(tt)
		}
		if tt.limit == 0 {
			if JobExpired(j, now.Add(24*time.Hour)) {
				t.Fatal("unrelated job expired")
			}
			continue
		}
		if JobExpired(j, now.Add(tt.limit-time.Nanosecond)) || !JobExpired(j, now.Add(tt.limit)) {
			t.Fatal("deadline boundary wrong", tt)
		}
		j.UpdatedAt = now.Add(tt.limit)
		if !JobExpired(j, now.Add(tt.limit)) {
			t.Fatal("polling extended deadline")
		}
	}
	if JobExpired(Job{Input: JobInput{Kind: "image"}}, now) {
		t.Fatal("zero creation time expired")
	}
}

func TestTimeoutMessagesMatchTheEffectiveDeadline(t *testing.T) {
	if got := (&JobTimeout{Kind: "image", Purpose: TemplateCoverPurpose}).Error(); got != "批量封面任务超过 2 小时仍未返回可用结果，已超时失败" {
		t.Fatal(got)
	}
	if got := (&JobTimeout{Kind: "video", Model: "relay-video"}).Error(); got != "视频任务超过 40 分钟仍未返回可用结果，已超时失败" {
		t.Fatal(got)
	}
	if got := (&JobTimeout{Kind: "video", Model: "arkvideo-doubao-seedance-2-0-260128"}).Error(); got != "火山方舟官方视频任务超过 1 小时仍未返回可用结果，已超时失败" {
		t.Fatal(got)
	}
}

func TestOfficialArkVideoModelIdentificationIsExact(t *testing.T) {
	for id, want := range map[string]bool{
		"arkvideo-doubao-seedance-2-0-260128": true,
		"arkvideo-":                           false,
		"ARKVIDEO-doubao":                     false,
		"relay-arkvideo-doubao":               false,
		"":                                    false,
	} {
		if got := IsArkVideoModelID(id); got != want {
			t.Fatalf("IsArkVideoModelID(%q) = %v, want %v", id, got, want)
		}
	}
}

func TestTimeoutMessageRecognitionIncludesHistoricalFailures(t *testing.T) {
	for _, message := range []string{
		"图片任务超过 10 分钟仍未返回可用结果，已超时失败",
		"批量封面任务超过 2 小时仍未返回可用结果，已超时失败",
		"视频任务超过 40 分钟仍未返回可用结果，已超时失败",
		"视频任务超过 30 分钟仍未返回可用结果，已超时失败",
		"火山方舟官方视频任务超过 1 小时仍未返回可用结果，已超时失败",
		"视频任务超过 1 小时仍未返回可用结果，已超时失败",
		"视频任务超过 1 小时仍未返回可用结果，已超时失败；补充说明",
	} {
		if !IsJobTimeoutMessage(message) {
			t.Fatal(message)
		}
	}
	if IsJobTimeoutMessage("系统异常，生成失败") {
		t.Fatal("unrelated failure recognized as timeout")
	}
}

func TestCustomModelDeadlines(t *testing.T) {
	for _, tc := range []struct {
		kind, model   string
		minutes, want int
	}{
		{"video", "demo", 1, 1}, {"video", "demo", 75, 75}, {"video", "demo", 1440, 1440}, {"mix", "mix", 25, 25},
		{"video", "arkvideo-test", 90, 90}, {"video", "arkvideo-test", 15, 60}, {"image", "demo", 75, 10},
	} {
		j := Job{CreatedAt: time.Now(), Input: JobInput{Kind: tc.kind, Model: tc.model, VideoTimeoutMinutes: tc.minutes}}
		end := j.CreatedAt.Add(time.Duration(tc.want) * time.Minute)
		if JobExpired(j, end.Add(-time.Nanosecond)) || !JobExpired(j, end) || !IsJobTimeoutMessage(TimeoutFor(j.Input).Error()) {
			t.Fatal(tc)
		}
	}
	for _, tc := range []struct {
		kind, key string
		minutes   int
	}{{"image", "i", 30}, {"video", "v", -1}, {"video", "arkvideo:test", 59}} {
		if (ModelSettings{VideoTimeoutMinutes: &tc.minutes}).Validate(Model{Kind: tc.kind, Key: tc.key}) == nil {
			t.Fatal(tc)
		}
	}
}
