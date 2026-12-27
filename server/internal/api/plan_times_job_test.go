package api

import (
	"doubo/server/internal/core"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
)

// A plan is confirmed through the very calls the mini-program makes. The job
// holds the text that its model gets: with the seconds of the shots where the
// model goes by them and the film is as long as they say, else each shot by
// its number alone; the four rows either way. Sent again, it is the same job.
func TestAPlansSecondsGoToTheModelsThatReadThem(t *testing.T) {
	a, user, m := estimateFixture(t)
	const rows = "\n【光线】逆光，落日在她身后。\n【运镜】镜头1远景跟拍；镜头2中近景固定。"
	const told = "海边木栈道，傍晚。\n镜头1（00—04秒）：她从远处走近。\n镜头2（04—10秒）：她停在栏杆边，回头笑。" + rows
	const bare = "海边木栈道，傍晚。\n镜头1：她从远处走近。\n镜头2：她停在栏杆边，回头笑。" + rows
	if _, err := a.Store.Put(t.Context(), "agent_sessions", core.Record{ID: "project", Owner: "user-a", Data: core.Data(core.AgentSession{Title: "海边"})}, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Billing.Adjust(t.Context(), "user-a", "credit", "admin", "test", 1000000); err != nil {
		t.Fatal(err)
	}
	for i, c := range []struct {
		name, key, session string
		seconds            int
		want               string
	}{
		{"HappyWan 特价1", "happywan", "project", 10, told},
		{"Sd 2.5 特价1", "seedance-2.5-S1", "project", 10, told},
		{"Sd 2.0 fast 特价2", "seedance-2.0-fast-S10", "project", 10, bare},
		{"Sd 2.0 特价2", "seedance-2.0-S10", "project", 10, bare},
		{"HappyWan 特价1", "happywan", "project", 5, bare},           // another length than they say
		{"Sd 2.0 fast 特价2", "seedance-2.0-fast-S10", "", 10, told}, // typed on the create page, in no project: the user's own
	} {
		m.ID, m.Key, m.Name, m.Kind, m.Modes = "video-"+c.key, c.key, c.name, "video", []string{"t2v"}
		m.Qualities, m.Durations, m.Resolutions = nil, []int{5, 10}, []string{"720p"}
		m.Settings.PriceMatrix = map[string]map[string]float64{"5s": {"720p": 5}, "10s": {"720p": 10}}
		row, _ := a.Store.Get(t.Context(), "models", m.ID)
		if _, err := a.Store.Put(t.Context(), "models", core.Record{ID: m.ID, Data: core.Data(m)}, row.Version); err != nil {
			t.Fatal(err)
		}
		in := core.JobInput{Kind: "video", Model: m.ID, SessionID: c.session, Prompt: told, Resolution: "720p", Ratio: "1:1", Duration: c.seconds}
		if w := call(a, "POST", "/api/jobs/quote", user, "", in); w.Code != 200 {
			t.Fatal(c.name, w.Code, w.Body.String())
		}
		cost, key := int64(c.seconds*100), "plan-times-"+strconv.Itoa(i)
		in.ExpectedCostUnits = &cost
		w := call(a, "POST", "/api/jobs", user, key, in)
		var made core.Job
		if _ = json.Unmarshal(w.Body.Bytes(), &made); w.Code != 202 || made.ID == "" {
			t.Fatal(c.name, w.Code, w.Body.String())
		}
		stored, err := a.Store.Job(t.Context(), made.ID)
		if err != nil || !strings.HasSuffix(stored.Input.Prompt, c.want) || strings.Contains(stored.Input.Prompt, "秒）") != strings.Contains(c.want, "秒）") {
			t.Errorf("%s, %d seconds: %v\n%s", c.name, c.seconds, err, stored.Input.Prompt)
		}
		if again := call(a, "POST", "/api/jobs", user, key, in); again.Code != 200 || !strings.Contains(again.Body.String(), made.ID) {
			t.Errorf("%s, sent again: %d %s", c.name, again.Code, again.Body.String())
		}
	}
}
