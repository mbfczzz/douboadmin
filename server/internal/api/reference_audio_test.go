package api

import (
	"bytes"
	"encoding/json"
	"math"
	"strings"
	"testing"

	"doubo/server/internal/core"
)

// A recording (an MP3 of frames, no ID3 tag) uploads as audio, its length
// read; reference audio is held to the model's lengths (火山方舟 Seedance:
// 2.0 2–15 s each and in all, 2.5 up to 30 s; 模型配置 can set its own),
// the limits sent to the mini-program with its rules.
func TestReferenceAudioKeepsToTheModelsLengths(t *testing.T) {
	a, token, _ := setup(t)
	a.Objects = &countingObjects{}
	frame := make([]byte, 417)
	copy(frame, []byte{0xff, 0xfb, 0x90, 0x64})
	w := uploadRequest(a, token, "录音.mp3", bytes.Repeat(frame, 230)) // ≈ 6 s
	var row struct {
		Data struct {
			Type     string
			Duration float64
		}
	}
	if w := uploadRequest(a, token, "x.bin", append([]byte{0xff, 0xfb, 0x90, 0x64}, make([]byte, 600)...)); w.Code != 400 {
		t.Fatal("a lone frame header uploaded as audio", w.Code, w.Body.String())
	}
	if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &row) != nil || row.Data.Type != "audio/mpeg" || math.Abs(row.Data.Duration-6.008) > 0.01 {
		t.Fatal(w.Code, w.Body.String())
	}
	two := core.Model{Name: "Seedance 2.0", Key: "seedance-2-0"}
	five := core.Model{Name: "Seedance 2.5", Key: "seedance-2-5"}
	for _, c := range []struct {
		m       core.Model
		lengths []float64
		want    string
	}{
		{two, []float64{6, 9}, ""},
		{two, []float64{15.25}, ""}, // a recording stopped at 15 s, measured with the encoder's padding
		{two, []float64{15.4}, "最长只能参考 15 秒"},
		{two, []float64{1.96}, "只有 1.9 秒"},
		{core.Model{Name: "Seedance", Key: "arkvideo:doubao-seedance-2-5-260628"}, []float64{25}, ""},
		{two, []float64{0, 20}, "最长只能参考 15 秒"},
		{two, []float64{1.5}, "至少 2 秒"},
		{two, []float64{8, 8}, "加起来不能超过 15 秒"},
		{five, []float64{20, 10}, ""},
		{five, []float64{20, 11}, "加起来不能超过 30 秒"},
		{core.Model{Name: "x", Settings: core.ModelSettings{RefLimits: map[string]float64{"omniRef.audioSeconds": 10}}}, []float64{11}, "最长只能参考 10 秒"},
	} {
		err := audioLengthsError(c.m, c.lengths)
		if (c.want == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), c.want)) {
			t.Fatal(c.m.Name, c.lengths, err)
		}
	}
	m := core.Model{Kind: "video", Modes: []string{"omni_ref"}, ReferenceTypes: []string{"audio", "image"}, Name: "Seedance 2.5"}
	rules := publicReferenceRules(m)
	if r := rules["omni_ref"]["audio"]; r.MaxSeconds != 30 || r.MinSeconds != 2 {
		t.Fatal(rules)
	}
	for n, ok := range map[float64]bool{20: true, 61: false, 2.5: false} {
		s := core.ModelSettings{RefLimits: map[string]float64{"omniRef.audioSeconds": n}}
		if (s.Validate(m) == nil) != ok {
			t.Fatal("audio length setting", n)
		}
	}
}
