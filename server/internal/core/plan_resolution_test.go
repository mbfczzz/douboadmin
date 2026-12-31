package core

import (
	"strings"
	"testing"
)

// 1080p costs more: only who asks for it gets it.
func TestAPlanIsDearerOnlyWhenAsked(t *testing.T) {
	reply := func(kind, resolution string) string {
		return "好。\n```plan\n" + string(Data(map[string]any{"kind": kind, "prompt": "海边。", "resolution": resolution})) + "\n```"
	}
	for _, c := range []struct {
		m                AgentMemory
		q, kind, in, out string
	}{
		{q: "做一条咖啡的视频，口播要清晰", kind: "video", in: "1080p", out: "720p"},
		{q: "做一条咖啡的视频", kind: "video", in: "4K", out: "720p"},
		{q: "做一条咖啡的视频", kind: "video", in: "480p", out: "480p"},
		{q: "做一条咖啡的视频，要高清", kind: "video", in: "1080p", out: "1080p"},
		{q: "做一条咖啡的视频，1080P", kind: "video", in: "1080p", out: "1080p"},
		{q: "画面再清晰一点", kind: "video", in: "1080p", out: "1080p"},
		{q: "再来一版", kind: "video", in: "1080p", out: "1080p", m: AgentMemory{Confirmed: MemoryWork{JobID: "a", Kind: "video", Resolution: "1080p"}}},
		{q: "再来一版", kind: "video", in: "1080p", out: "1080p", m: AgentMemory{Brief: "做一条高清的视频"}},
		{q: "做一张海报", kind: "image", in: "2K", out: "2K"},
	} {
		if got := c.m.UsualResolution(c.q, reply(c.kind, c.in)); !strings.Contains(got, `"resolution":"`+c.out+`"`) {
			t.Errorf("%s (%s %s): %s", c.q, c.kind, c.in, got)
		}
	}
}
