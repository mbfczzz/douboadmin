package provider

import (
	"context"
	"doubo/server/internal/core"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
)

// What is made ready goes to the model, once; the job keeps the prompt that the
// user sees. As long as it is not ready nothing is sent, and it asks again.
func TestTheRelayGetsWhatWasMadeReady(t *testing.T) {
	var sent []map[string]any
	p, j := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		sent = append(sent, body)
		_, _ = w.Write([]byte(`{"id":"task","status":"processing"}`))
	})
	refs := []core.Reference{{URL: "https://photo", Type: "image"}, {URL: "https://clip", Type: "video"}}
	p.Assets = func(context.Context, core.Job) ([]core.Reference, error) { return refs, nil }
	j.Input = core.JobInput{Kind: "video", Model: j.Input.Model, Mode: "omni_ref", Prompt: swapPrompt, Assets: []string{"photo", "clip"}}
	busy := true
	p.Ready = func(_ context.Context, got core.Job, m core.Model, in []core.Reference) (string, []core.Reference, error) {
		if got.ID != j.ID || m.Key == "" || len(in) != 2 {
			t.Error("made ready without the job, its model or its files:", got.ID, m.Key, in)
		}
		if busy {
			return "", nil, ErrPending
		}
		return "ready", []core.Reference{in[0], {URL: "https://copy", Type: "video"}}, nil
	}
	if _, err := p.Generate(t.Context(), j); !errors.Is(err, ErrPending) || len(sent) != 0 {
		t.Fatal("it is not ready, and nothing is to be sent:", err, sent)
	}
	busy = false
	if _, err := p.Generate(t.Context(), j); !errors.Is(err, ErrPending) || len(sent) != 1 {
		t.Fatal(err, sent)
	}
	if videos, _ := sent[0]["video_urls"].([]any); sent[0]["prompt"] != "ready" || len(videos) != 1 || videos[0] != "https://copy" || j.Input.Prompt != swapPrompt {
		t.Error(sent[0], j.Input.Prompt)
	}
}
