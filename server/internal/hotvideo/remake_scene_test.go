package hotvideo

import (
	"doubo/server/internal/core"
	"doubo/server/internal/vision"
	"strings"
	"testing"
)

// Remakes without a person swap take the Agent's rows too: the source
// sentence first, the constraints next, the shots last; the request goes
// under the row it speaks to, in place of that row's default.
func TestSceneRemakeFollowsTheAgentRows(t *testing.T) {
	b := remakeFixture()
	product := []Swap{{Name: "口红", Picture: 1}}
	order := func(text string, rows ...string) {
		t.Helper()
		at := 0
		for _, row := range rows {
			i := strings.Index(text[at:], row)
			if i < 0 {
				t.Fatal(row, text)
			}
			at += i
		}
	}
	plain := RemakePrompt(b, Original{Duration: 9}, 9, 2000, 0, nil)
	order(plain, "参考@视频1的画面结构", "\n【约束】"+core.SteadyFrame, "\n【风格】影视混剪，暖色调。", "\n【动作】分镜：\n0–3秒：")
	swap := RemakePrompt(b, Original{Duration: 9}, 9, 2000, 1, product)
	order(swap, "参考@视频1，生成一条 9 秒的视频", "\n【约束】"+core.FullTimeline, "\n【修改】仅将@视频1中的口红替换为@图片1中的商品", "\n【环境】保留原视频的场景与环境", "\n【风格】画面质感与@视频1一致", "\n【动作】分镜：")
	asked := RemakePrompt(b, Original{Duration: 9, Request: "背景换成海边，改成黑白色调，男主角保持原样，女生表情更开心，静音，移除字幕"}, 9, 2000, 1, product)
	order(asked, "\n【约束】", "男主角保持原样。", "\n【修改】仅将@视频1中的口红替换为@图片1中的商品；其他人物、商品和场景保持@视频1的样子。女生表情更开心。",
		"\n【环境】背景换成海边。", "\n【风格】改成黑白色调。", "\n【声音】静音。", "\n【动作】分镜：", "\n"+core.RemoveCaptionLine)
	if strings.Contains(asked, "保留原视频的场景") || strings.Contains(asked, "画面质感与@视频1一致") || strings.Contains(asked, "台词按下面分镜") || !strings.HasSuffix(asked, core.RemoveCaptionLine) {
		t.Fatal(asked)
	}
	// A short limit keeps the compact head, the request and the caption line.
	short := RemakePrompt(b, Original{Duration: 9, Request: "女生表情更开心，移除字幕"}, 9, 300, 1, product)
	if runes(short) > 300 || !strings.HasPrefix(short, "参考@视频1的镜头顺序、运镜、构图与节奏复刻9秒") || !strings.Contains(short, "补充要求：女生表情更开心。") || !strings.HasSuffix(short, core.RemoveCaptionLine) {
		t.Fatal(runes(short), short)
	}
}

// A person swap from a request: the people not swapped are kept, the
// request's directions take their rows, in both modes.
func TestPersonRemakeTakesTheRequest(t *testing.T) {
	b := remakeFixture()
	swaps := []Swap{{Name: "眼镜女生", Picture: 1}}
	request := "复刻@视频1，把女主换成@图片1，背景换成海边，保留原声"
	ref := RemakePrompt(b, Original{Duration: 9, Request: request}, 9, 2000, 1, swaps)
	edit, err := EditPromptFor(b, 1, 2000, swaps, request)
	for _, s := range []string{ref, edit} {
		if err != nil || !strings.Contains(s, "男主角、女生保持原样。") || !strings.Contains(s, "被替换角色不能出现原脸") || strings.Count(s, "背景换成海边") != 1 ||
			!strings.Contains(s, "\n【声音】保留原声。") || strings.Contains(s, "女主换成") || strings.Contains(s, "@视频1中的原人物") {
			t.Fatal(s, err)
		}
	}
	if !strings.Contains(ref, "\n【修改】背景换成海边。") || !strings.HasPrefix(edit, "编辑@视频1，") {
		t.Fatal(ref, edit)
	}
}

func TestPersonRemakeOmitsSourceSpeech(t *testing.T) {
	b := remakeFixture()
	b.Shots = b.Shots[:1]
	b.Shots[0].Speech = "终身铭记"
	for _, limit := range []int{2000, 220} {
		got := RemakePrompt(b, Original{}, 3, limit, 1, []Swap{{Name: "眼镜女生", Picture: 1}})
		if !strings.Contains(got, "@图片1") || strings.Contains(got, "【声音】") || strings.Contains(got, "终身铭记") {
			t.Fatal(limit, got)
		}
	}
}

func TestFullRemakeUsesVideoAudio(t *testing.T) {
	b := remakeFixture()
	for _, swaps := range [][]Swap{nil, {{Name: "口红", Picture: 1}}, {{Name: "眼镜女生", Picture: 1}}} {
		for _, limit := range []int{420, 2000} {
			prompt := RemakePrompt(b, Original{Request: "完整复刻"}, 9, limit, len(swaps), swaps)
			if !strings.Contains(prompt, core.RemakeOriginalAudio) || containsAny(prompt, "【声音】", "把好运打包", "眼镜女生要开心") {
				t.Fatal(prompt)
			}
			prompt = RemakePrompt(b, Original{Request: "完整复刻，台词改成“欢迎”"}, 9, limit, len(swaps), swaps)
			if !strings.Contains(prompt, "欢迎") || containsAny(prompt, core.RemakeOriginalAudio, "把好运打包", "眼镜女生要开心") {
				t.Fatal(prompt)
			}
		}
	}
}

// Other music leaves what is said, and another tone the words.
func TestRemakeKeepsTheRestOfTheSound(t *testing.T) {
	b := remakeFixture()
	all := []string{core.RemakeOriginalAudio, "人声和台词沿用原片。", "台词沿用原片。"}
	for request, want := range map[string]string{
		"背景换成海边": all[0], "音乐换成轻快的": all[1], "女主说话温柔一点": all[2], "只要背景音乐": "", "女主说：“你好”": "", "不要旁白": "",
	} {
		for _, swaps := range [][]Swap{nil, {{Name: "口红", Picture: 1}}, {{Name: "眼镜女生", Picture: 1}}} {
			prompt := strings.NewReplacer("声音和台词沿用", "1", "人声和台词沿用", "2", "台词沿用", "3").Replace(RemakePrompt(b, Original{Request: request}, 9, 2000, len(swaps), swaps))
			for i, kept := range all {
				if (kept == want) != strings.Contains(prompt, string(rune('1'+i))+"原片。") {
					t.Errorf("%s: want %q\n%s", request, want, prompt)
				}
			}
		}
	}
}

// A place never brings back who or what is replaced: their name, or the
// clothes and hair in it.
func TestPlacesLeaveOutWhatIsReplaced(t *testing.T) {
	b := &vision.Breakdown{Subjects: []vision.Subject{{Name: "大衣女生", Kind: "person"}, {Name: "口红", Kind: "product"}}}
	for _, scene := range []string{"【挂着【米色风衣】的衣帽间】，全景", "白裙女生站在海边，中景", "放着【口红】的梳妆台，特写", "服装店，全景", "大衣女生在走廊，中景", "客厅，近景"} {
		b.Shots = append(b.Shots, vision.Shot{Scene: scene})
	}
	for want, replaced := range map[string][]string{
		"（服装店、客厅）":          {"大衣女生", "口红"},
		"（放着口红的梳妆台、服装店、客厅）": {"大衣女生"},
	} {
		if got := placesOf(b, replaced...); got != want {
			t.Errorf("%v: %s, want %s", replaced, got, want)
		}
	}
	if got := placesOf(b); !strings.Contains(got, "挂着米色风衣的衣帽间") { // nobody is replaced
		t.Error(got)
	}
}

// The breakdown calls her "大衣女生", the user "女主": what they keep of her
// look holds, and what they say of the others stays theirs.
func TestRemakeRequestFindsItsPerson(t *testing.T) {
	b := &vision.Breakdown{Shots: []vision.Shot{{Scene: "客厅，中景", Action: "说话"}}}
	for _, name := range []string{"大衣女生", "眼镜男生", "口罩女生"} {
		b.Subjects = append(b.Subjects, vision.Subject{Name: name, Kind: "person"})
	}
	her, him := Swap{Name: "大衣女生", Picture: 1}, Swap{Name: "眼镜男生", Picture: 2}
	for _, tc := range []struct {
		request string
		swaps   []Swap
		has     []string
	}{
		{"女主的衣服不变", []Swap{her}, []string{"保留原片服装，不得融合原脸。"}},
		{"女主的衣服不变", []Swap{her, him}, []string{"大衣女生保留原片服装，其余造型按各自人物图"}},
		{"她的头发不变，男生只换脸", []Swap{her, him}, []string{"大衣女生保留原片发型，眼镜男生保留原片发型、身形、服装，"}},
		{"口罩女生的衣服不变", []Swap{her}, []string{"、整套穿着和配饰全部换成", "口罩女生的衣服不变"}},
		{"口罩女生换上西装", []Swap{her, him}, []string{"、整套穿着和配饰全部换成", "口罩女生换上西装"}},
	} {
		edit, err := EditPromptFor(b, len(tc.swaps), 2000, tc.swaps, tc.request)
		ref := RemakePrompt(b, Original{Duration: 3, Request: tc.request}, 3, 2000, len(tc.swaps), tc.swaps)
		for _, got := range []string{ref, edit} {
			for _, want := range tc.has {
				if err != nil || !strings.Contains(got, want) {
					t.Errorf("%s: no %s\n%s\n%v", tc.request, want, got, err)
				}
			}
		}
	}
}
