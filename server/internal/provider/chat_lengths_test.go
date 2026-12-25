package provider

import (
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"strings"
	"testing"
)

// The Agent is told the lengths the published video models make, as runs.
func TestAgentKnowsTheVideoLengths(t *testing.T) {
	s := store.NewMemory()
	put := func(id string, m core.Model) {
		_, _ = s.Put(t.Context(), "models", core.Record{ID: id, Data: core.Data(m)}, 0)
	}
	put("editor", core.Model{Kind: "video", Published: true, Available: true, Durations: []int{45},
		Modes: []string{"t2v", core.VideoEdit}, Settings: core.ModelSettings{Modes: []string{core.VideoEdit}}})
	if videoLengths(videoModels(t.Context(), s)) != "" {
		t.Fatal("no video model, nothing to say")
	}
	put("a", core.Model{Kind: "video", Published: true, Available: true, Durations: []int{4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}})
	put("b", core.Model{Kind: "video", Published: true, Available: true, Durations: []int{10, 30, 60}})
	put("c", core.Model{Kind: "video", Published: true, Available: true, Durations: []int{20, 21}})
	put("off", core.Model{Kind: "video", Published: false, Available: true, Durations: []int{25}})
	put("pic", core.Model{Kind: "image", Published: true, Available: true, Durations: []int{2}})
	got := videoLengths(videoModels(t.Context(), s))
	if !strings.Contains(got, "（秒）：4–15、20、21、30、60。") {
		t.Fatal(got)
	}
	if lengthRuns([]int{5}) != "5" || lengthRuns([]int{3, 1, 2}) != "1–3" {
		t.Fatal(lengthRuns([]int{3, 1, 2}))
	}
}

// The Agent is told each video model as it is: lengths, resolutions, what
// it references and how long a reference video may be; and each project
// video's length, so a plan fits one model and a too-long video is said first.
func TestAgentKnowsEachModelsLimits(t *testing.T) {
	s := store.NewMemory()
	put := func(id string, m core.Model) {
		_, _ = s.Put(t.Context(), "models", core.Record{ID: id, Data: core.Data(m)}, 0)
	}
	if got := referenceLengths(videoModels(t.Context(), s)); got != "" {
		t.Fatal("no video model, nothing to say", got)
	}
	put("pics-only", core.Model{Name: "Wan", Sort: 5, Kind: "video", Published: true, Available: true, Modes: []string{"omni_ref"}, ReferenceTypes: []string{"image"}})
	if got := referenceLengths(videoModels(t.Context(), s)); !strings.Contains(got, "- Wan：可参考图片") || !strings.Contains(got, "没有能参考视频的模型") {
		t.Fatal(got)
	}
	refs := func(name string, sort int, lengths []int, settings core.ModelSettings) core.Model {
		return core.Model{Name: name, Sort: sort, Kind: "video", Published: true, Available: true, Durations: lengths, Resolutions: []string{"480p", "720p"}, Modes: []string{"t2v", "omni_ref"}, ReferenceTypes: []string{"image", "video"}, Settings: settings}
	}
	put("a", refs("Seedance 2.5", 1, []int{4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 30}, core.ModelSettings{}))
	put("b", refs("Seedance 2.0", 2, []int{4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}, core.ModelSettings{}))
	put("c", refs("Kling", 3, []int{5, 10}, core.ModelSettings{RefLimits: map[string]float64{"omniRef.videoSeconds": 10}}))
	put("off", refs("Veo", 4, []int{8}, core.ModelSettings{OmniReferences: map[string]bool{"video": false}}))
	put("i2v", core.Model{Name: "Hailuo", Sort: 6, Kind: "video", Published: true, Available: true, Durations: []int{6}, Modes: []string{"i2v"}})
	put("no-modes", core.Model{Name: "Vidu", Sort: 8, Kind: "video", Published: true, Available: true, Durations: []int{8}, ReferenceTypes: []string{"image", "video"}})
	ark := refs("Seedance 2.0 官方", 7, []int{4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}, core.ModelSettings{})
	ark.Key = "arkvideo:doubao-seedance-2-0-260128"
	put("ark", ark)
	got := referenceLengths(videoModels(t.Context(), s))
	for _, want := range []string{
		"- Seedance 2.5：4–15、30 秒；480p、720p；可参考图片、视频（每个最长 30 秒）\n- Seedance 2.0：4–15 秒；480p、720p；可参考图片、视频（每个最长 15 秒）\n- Kling：5、10 秒；480p、720p；可参考图片、视频（每个最长 10 秒）\n- Veo：8 秒；480p、720p；可参考图片\n- Wan：可参考图片\n- Hailuo：6 秒；只能用图片作首帧或首尾帧",
		"- Seedance 2.0 官方：4–15 秒；480p、720p；可参考图片、视频（合计最长 15 秒）",
		"- Vidu：8 秒；只能文生视频",
		"不要在回复里罗列", "由同一个模型做到", "按所有参考视频加起来的时长算", "只有能参考这么长视频的模型可用",
		// Too long a video is cut here, to the longest any model takes; the user is not sent away to cut it.
		"超过所有模型的上限（现在最长 30 秒）", "不要让用户自己剪了重新上传", "「把它剪到 30 秒以内」", "没有【后期】才请用户剪短后重新上传", "不说「第3段」",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in\n%s", want, got)
		}
	}
	prompt := core.AgentSystemPrompt(core.AgentSkills[0], map[string]int{"image": 1, "video": 2}, []float64{33.81, 0})
	if !strings.Contains(prompt, "本项目素材：图片1、视频1（33.9 秒）、视频2。") {
		t.Fatal(prompt)
	}
}

// Each model's audio limits reach the Agent (each at least 2 s, all within
// its limit); with no model taking audio, plans are told not to use it.
func TestReferenceLengthsSayAudioLimits(t *testing.T) {
	sd := core.Model{Name: "Seedance 2.0", Kind: "video", Modes: []string{"omni_ref"}, ReferenceTypes: []string{"image", "audio"}}
	if text := referenceLengths([]core.Model{sd}); !strings.Contains(text, "音频（每段至少 2 秒，合计最长 15 秒）") || strings.Contains(text, "没有能参考音频") {
		t.Fatal(text)
	}
	plain := core.Model{Name: "文生", Kind: "video", Modes: []string{"t2v"}}
	if text := referenceLengths([]core.Model{plain}); !strings.Contains(text, "不要引用 @音频") {
		t.Fatal(text)
	}
}

func TestReferenceLengthsSayAudioNeedsOthers(t *testing.T) {
	sd := core.Model{Name: "Seedance 2.0", Key: core.ArkVideoPrefix + "doubao-seedance-2-0-260128", Kind: "video", Modes: []string{"omni_ref"}, ReferenceTypes: []string{"image", "audio"}}
	if text := referenceLengths([]core.Model{sd}); !strings.Contains(text, "合计最长 15 秒，须同时引用图片或视频）") {
		t.Fatal(text)
	}
}

func TestReferenceAdviceChecksModeAndOriginal(t *testing.T) {
	on, off := true, false
	m := core.Model{Kind: "video", Modes: []string{"omni_ref"}, ReferenceTypes: []string{"image", "video"}}
	fits := func(q string) bool {
		return canReferencePerson([]core.Model{m}, []float64{10, 46}, (core.AgentMemory{}).AdviceOriginal(q, "", 2))
	}
	if !fits("@视频1") || fits("@视频2") {
		t.Fatal("wrong source length")
	}
	if m.Durations = []int{5, 8}; fits("@视频1") {
		t.Fatal("made shorter than the original")
	}
	if m.Durations = []int{5, 10}; !fits("@视频1") {
		t.Fatal("as long as the original")
	}
	m.Settings.RemakeVideoEdit = &on
	if fits("@视频1") {
		t.Fatal("dual model in reference advice")
	}
	m.Settings.RemakeVideoEdit = nil
	m.Settings.RemakeReference = &off
	if fits("@视频1") {
		t.Fatal("disabled reference")
	}
}

func TestReferenceAdviceNeedsAnUnambiguousOriginal(t *testing.T) {
	models := []core.Model{{Kind: "video", Modes: []string{"omni_ref"}, ReferenceTypes: []string{"image", "video"}}}
	for _, q := range []string{"脸没换", "@视频1 和 @视频2", "视频2的脸没换", "@视频3"} {
		if canReferencePerson(models, []float64{10, 46}, (core.AgentMemory{}).AdviceOriginal(q, "", 2)) {
			t.Fatalf("incorrect suggestion for %s", q)
		}
	}
	if canReferencePerson(models, []float64{1}, "视频1") {
		t.Fatal("too short")
	}
}
