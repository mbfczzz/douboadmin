package provider

import (
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"encoding/json"
	"testing"
)

// The supplier's bill of 2026-12-23: 19 seconds of 配乐 ¥0.10, 1 of 转场音效 ¥0.01.
func TestAMixKeepsWhatEachSoundCost(t *testing.T) {
	s := store.NewMemory()
	put := func(table, id string, v any) core.Record {
		row, err := s.Put(t.Context(), table, core.Record{ID: id, Data: core.Data(v)}, 0)
		if err != nil {
			t.Fatal(err)
		}
		return row
	}
	price := map[string]float64{core.SoundDub: 0.1} // twice the supplier's
	put("models", "seed", core.Model{ID: "seed", Key: "seed-audio-1.5", Kind: "audio", Settings: core.ModelSettings{SoundPrices: price}})
	put("models", "tts", core.Model{ID: "tts", Kind: "audio", Points: 2})
	in := core.JobInput{Kind: "mix", Model: core.MixModelID, Duration: 30, Mix: &core.MixInput{Narration: true, TTSModel: "tts", SoundModel: "seed", AIMusic: true, CutSounds: true}}
	j := claimPricedMix(t, s, in, 1000)
	if bill, settled, err := MixBill(t.Context(), s, j, Execution{}); err != nil || settled || len(bill) != 0 {
		t.Fatal(bill, settled, err)
	}
	put("executions", j.ID+"-music", Execution{Result: "asset:m", SoundSeconds: 19})
	put("executions", j.ID+"-cut", Execution{Result: "asset:c"})
	// Not settled (or failed): what was made and its cost, no points.
	bill, settled, err := MixBill(t.Context(), s, j, Execution{})
	if err != nil || settled || len(bill) != 2 || bill[0].CostFen != 10 || bill[0].Units != 0 || !bill[1].AtMost || bill[1].CostFen != 0 {
		t.Fatal(bill, settled, err)
	}
	row, _ := s.Get(t.Context(), "executions", j.ID+"-cut")
	if _, err = s.Put(t.Context(), "executions", core.Record{ID: row.ID, Data: core.Data(Execution{Result: "asset:c", SoundSeconds: 1})}, row.Version); err != nil {
		t.Fatal(err)
	}
	if err = (&Mix{Store: s}).completeMix(t.Context(), j, put("executions", j.ID, Execution{}), Execution{MixAskUnits: 7}, "asset:x"); err != nil {
		t.Fatal(err)
	}
	row, _ = s.Get(t.Context(), "executions", j.ID)
	var e Execution
	if err = json.Unmarshal(row.Data, &e); err != nil {
		t.Fatal(err)
	}
	bill, settled, err = MixBill(t.Context(), s, j, e)
	want := []MixCharge{{Part: "music", Seconds: 19, Units: 190, CostFen: 10}, {Part: "cut", Seconds: 1, Units: 10, CostFen: 1}, {Part: "voice", Times: 1, Units: 200}, {Part: "plan", Units: 7}}
	if err != nil || !settled || string(core.Data(bill)) != string(core.Data(want)) {
		t.Fatal(string(core.Data(bill)), settled, err)
	}
	row, _ = s.Get(t.Context(), "job_billing", j.ID)
	var b core.JobBilling
	if json.Unmarshal(row.Data, &b) != nil || b.UsedUnits == nil || *b.UsedUnits != chargedUnits(want) {
		t.Fatal(string(row.Data))
	}
}
