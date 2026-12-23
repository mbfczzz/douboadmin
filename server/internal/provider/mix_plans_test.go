package provider

import (
	"context"
	"doubo/server/internal/core"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// One cut with a line too long, one outside its shot and one unknown shot:
// the plan is made of what can be used instead of being refused whole.
const flawedPlan = `{"voice":9,"roles":[1,2,3,4],"cuts":[
{"asset":1,"shot":1,"seconds":3,"score":9,"text":"这一句文案实在是写得太长太长了，根本放不进三秒钟的镜头里面去"},
{"asset":1,"shot":99,"seconds":3,"score":9,"text":"没有这个镜头"},
{"asset":1,"shot":2,"seconds":60,"score":8,"text":"端上来了"},
{"asset":2,"shot":1,"seconds":0.4,"score":8,"text":"就在这儿"}]}`

func TestOneBadCutDoesNotLoseTheWholePlan(t *testing.T) {
	p, _, _, j := filmFixture(t)
	asked := 0
	p.Ask = func(_ context.Context, _, prompt string) (string, error) {
		if asked++; asked == 2 && !strings.Contains(prompt, "镜头编号越界") {
			t.Error("the second request does not say what was wrong", prompt)
		}
		return flawedPlan, nil
	}
	options, _, err := p.Preview(t.Context(), j, 1, nil)
	if err != nil || len(options) != 1 || asked != 2 {
		t.Fatal(err, options, asked)
	}
	b := options[0].Board
	if len(b.Scenes) != 3 || b.Scenes[0].Role != 1 || b.Scenes[1].Role != 3 || b.Scenes[2].Role != 4 || b.Scenes[2].Seconds != 1 {
		t.Fatalf("%+v", b.Scenes)
	}
}

func TestNoPlanSaysWhy(t *testing.T) {
	p, _, _, j := filmFixture(t)
	reason := func(ctx context.Context, want string) {
		t.Helper()
		if _, _, err := p.Preview(ctx, j, 1, nil); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
	p.Ask = func(context.Context, string, string) (string, error) { return "", errors.New("upstream secret") }
	reason(t.Context(), "AI 暂时没有回应")
	p.Ask = func(context.Context, string, string) (string, error) { return "不会", nil }
	reason(t.Context(), "没有排出可用的方案")
	late, cancel := context.WithCancel(t.Context())
	p.Ask = func(context.Context, string, string) (string, error) { cancel(); return "", late.Err() }
	reason(late, "没来得及看完")
}

func planTask(t *testing.T) (*Mix, func() core.JobBilling, core.Job) {
	t.Helper()
	p, s, _, film := filmFixture(t)
	in := film.Input
	mix := *in.Mix
	mix.Plans = &core.MixPlanRequest{Count: 1}
	in.Kind, in.Purpose, in.Mix = "import", core.MixPlanPurpose, &mix
	j := claimMix(t, s, in)
	return p, func() core.JobBilling {
		row, err := s.Get(t.Context(), "job_billing", j.ID)
		var bill core.JobBilling
		if err != nil || json.Unmarshal(row.Data, &bill) != nil {
			t.Fatal(err)
		}
		return bill
	}, j
}

// A 看方案 task keeps its plans and is paid by its calls; without a plan
// every point comes back and the task says why.
func TestPlansAreMadeInTheQueueAndPaidByUse(t *testing.T) {
	for _, works := range []bool{true, false} {
		p, bill, j := planTask(t)
		p.Ask = func(ctx context.Context, _, _ string) (string, error) {
			if !works {
				return "", errors.New("upstream secret")
			}
			AskTallyOf(ctx).Add(3)
			return directorExample, nil
		}
		_, err := Router{Mix: p}.Generate(t.Context(), j)
		failure := ""
		if err != nil {
			failure = err.Error()
		}
		if (err == nil) != works || strings.Contains(failure, "secret") {
			t.Fatal(works, err)
		}
		if err := p.Store.Finish(t.Context(), j, "", failure); err != nil {
			t.Fatal(err)
		}
		if b := bill(); works && (b.State != "charged" || b.Units != 3) || !works && b.State != "released" {
			t.Fatalf("%v %+v", works, b)
		}
		if !works {
			continue
		}
		row, _ := p.Store.Get(t.Context(), "executions", j.ID)
		var e Execution
		var plans MixPlans
		if json.Unmarshal(row.Data, &e) != nil || json.Unmarshal(e.MixPicks, &plans) != nil || len(plans.Versions) != 1 {
			t.Fatal("plans not kept", e.Phase)
		}
	}
}

// Only a task's own work counts against its time, never its wait in line.
func TestALongQueueDoesNotFailAPlan(t *testing.T) {
	p, _, j := planTask(t)
	p.Ask = func(context.Context, string, string) (string, error) { return directorExample, nil }
	j.CreatedAt = j.CreatedAt.Add(-3 * planWait)
	if _, err := p.PlanBoards(t.Context(), j); err != nil {
		t.Fatal(err)
	}
}
