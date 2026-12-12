package hotvideo

import (
	"doubo/server/internal/vision"
	"fmt"
	"strings"
	"testing"
)

func remakeFixture() *vision.Breakdown {
	return &vision.Breakdown{
		Subjects: []vision.Subject{
			{Name: "男主角", Kind: "person"},
			{Name: "眼镜女生", Kind: "person"},
			{Name: "女生", Kind: "person"},
			{Name: "口红", Kind: "product"},
		},
		Hook:  "男主角指向镜头说出台词。",
		Style: "影视混剪，暖色调。",
		Shots: []vision.Shot{
			{Start: 0, End: 3, Scene: "投影幕布前", Action: "男主角抬手指向前方", Camera: "中近景", Speech: "把好运打包给我女儿"},
			{Start: 3, End: 6, Scene: "夜晚户外", Action: "男主角看着眼镜女生，眼镜女生微笑", Camera: "近景", Speech: "眼镜女生要开心"},
			{Start: 6, End: 9, Scene: "餐厅", Action: "女生拿起口红", Camera: "特写"},
		},
	}
}

// A swap edits @视频1: what changes first (the chosen subjects, each face
// pinned), everything else kept as the original has it; then the person's
// identity (the original named, never described), clothes, taking over the
// actions, props, footing, light. No shot is told again: only where the
// replaced ones appear and the lines said, at the original's times.
func TestRemakeEditsTheOriginalForSwaps(t *testing.T) {
	b := remakeFixture()
	b.Subjects[1].Look = "黑色长直发、灰色蕾丝领大衣" // the original's: never written
	got := RemakePrompt(b, Original{Title: "祝福", Duration: 9}, 9, 20000, 2,
		[]Swap{{Name: "女生", Picture: 2}, {Name: "眼镜女生", Picture: 1, Look: "圆脸，黑色长波浪卷发，下巴有一颗小痣。"}})
	if !strings.HasPrefix(got, "编辑@视频1：仅将@视频1中的女生替换为@图片2中的人物（脸部必须和@图片2完全一样），将@视频1中的眼镜女生替换为@图片1中的人物（脸部必须和@图片1完全一样）；其余人物、商品、动作与动作顺序、机位与运镜、构图、画面比例、节奏、场景和光线都保持原片不变") {
		t.Fatal(got)
	}
	for _, want := range []string{
		"场景与环境（投影幕布前、夜晚户外、餐厅）、背景布局、透视关系与光线方向跟随原片。",
		"【人脸参考】@图片2中的人物在每次出镜时的脸型、五官和面部轮廓均以@图片2为准，侧脸、转头和表情变化时保持一致。@图片1中的人物在每次出镜时",
		"脸部必须和@图片1完全一样（圆脸，黑色长波浪卷发，下巴有一颗小痣），这是最重要的要求：以@图片1的脸为唯一标准",
		"不参考@视频1中眼镜女生的脸，不把两张脸融合", "全片每个镜头都是同一个人，不串回@视频1中的眼镜女生。",
		"服装采用@图片1中的穿着，全程同一套", "@图片1中的人物接替眼镜女生的全部动作",
		"手中的物品作为独立真实道具保留", "双脚准确接触地面", "无白边、光晕或生硬抠图感",
		"画面质感与@视频1一致（影视混剪，暖色调），", "人物台词按下面列出的原话，不新增其他口播、对白或字幕。",
		"\n替换对象出现的时间与原台词（时间按原片）：\n0–3秒：台词“把好运打包给我女儿”\n3–6秒：出镜 @图片1中的人物；台词“眼镜女生要开心”\n6–9秒：出镜 @图片2中的人物\n（全片要求：",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in\n%s", want, got)
		}
	}
	for _, banned := range []string{"参考@视频1，生成", "分镜：", "男主角抬手指向前方", "保持原样", "。。", "。，", "复刻", "同款", "蕾丝领"} {
		if strings.Contains(got, banned) {
			t.Fatalf("%q in\n%s", banned, got)
		}
	}
}

func TestRemakePromptWithoutSwaps(t *testing.T) {
	b := remakeFixture()
	if got := RemakePrompt(b, Original{Duration: 9}, 9, 2000, 0, nil); !strings.HasPrefix(got, "参考@视频1的画面结构、镜头运动和节奏，复刻一条 9 秒的同款视频。") || !strings.Contains(got, "男主角抬手") {
		t.Fatal("nothing replaced: a remake from the reference, the shots told:", got)
	}
	// Pictures with no subject named: an edit too, the lines kept, no shot told.
	if got := RemakePrompt(b, Original{Duration: 9}, 9, 2000, 2, nil); !strings.HasPrefix(got, "编辑@视频1：把片中的商品或人物换成@图片1、@图片2中的商品或人物") ||
		!strings.Contains(got, "不作为开场画面") || !strings.Contains(got, "0–3秒：台词“把好运打包给我女儿”") || strings.Contains(got, "男主角抬手") {
		t.Fatal(got)
	}
	if got := RemakePrompt(nil, Original{Title: "开箱", Text: " 黄皮也能涂 "}, 5, 2000, 0, nil); !strings.HasSuffix(got, "视频主题：开箱\n原视频文案：黄皮也能涂") {
		t.Fatal(got)
	}
	// A product swap is pinned as a 商品 (no face); a limit too small even
	// for the opening keeps the opening.
	got := RemakePrompt(b, Original{Duration: 9}, 9, 20000, 1, []Swap{{Name: "口红", Picture: 1}})
	if !strings.Contains(got, "仅将@视频1中的口红替换为@图片1中的商品") || !strings.Contains(got, "商品严格匹配@图片1：") || strings.Contains(got, "脸部必须和") || strings.Contains(got, "【人脸参考】") ||
		strings.Contains(got, "双脚") || !strings.Contains(got, "遮挡顺序") {
		t.Fatal(got)
	}
	if got := RemakePrompt(b, Original{Duration: 9}, 9, 300, 1, []Swap{{Name: "口红", Picture: 1}}); runes(got) != 300 || !strings.HasPrefix(got, "编辑@视频1：仅将") {
		t.Fatal(got)
	}
	// Made shorter than the original (the clip is its opening): that part,
	// and only what happens in it.
	got = RemakePrompt(b, Original{Duration: 30}, 5, 20000, 1, []Swap{{Name: "眼镜女生", Picture: 1}})
	if !strings.HasPrefix(got, "编辑@视频1（原片前 5 秒）：") || !strings.Contains(got, "3–5秒：出镜 @图片1中的人物") || strings.Contains(got, "6–") {
		t.Fatal(got)
	}
}

// A longer original is squeezed into the generated length, shots that land
// in the same seconds merging.
func TestRemakePromptSqueezesTheShots(t *testing.T) {
	got := RemakePrompt(remakeFixture(), Original{Duration: 9}, 3, 2000, 0, nil)
	if !strings.Contains(got, "\n0–1秒：") || !strings.Contains(got, "\n1–2秒：") || !strings.Contains(got, "\n2–3秒：") {
		t.Fatal(got)
	}
}

// Without replacements every shot of the original keeps its seconds; over
// the limit the descriptions shrink evenly, the lines stay whole and no
// mention is cut.
func TestRemakePromptFitsEveryShotUnderTheLimit(t *testing.T) {
	b := &vision.Breakdown{Subjects: []vision.Subject{{Name: "女生", Kind: "person"}}}
	for i := range 12 {
		b.Shots = append(b.Shots, vision.Shot{Start: float64(i * 2), End: float64(i*2 + 2),
			Scene: strings.Repeat("场景描写", 8), Action: "女生" + strings.Repeat("做动作", 10), Camera: "近景", Speech: fmt.Sprintf("第%d句", i)})
	}
	whole := RemakePrompt(b, Original{Duration: 24}, 24, 0, 0, nil)
	if !strings.Contains(whole, "\n22–24秒：") || strings.Count(whole, "秒：") != 12 {
		t.Fatal("a shot left out:", whole)
	}
	limit := runes(whole) - 300
	got := RemakePrompt(b, Original{Duration: 24}, 24, limit, 0, nil)
	if runes(got) > limit || !strings.Contains(got, "\n22–24秒：") || !strings.Contains(got, "台词“第11句”") {
		t.Fatal(runes(got), got)
	}
	if clause("看着@图片1中的人物", 5, true) != "看着" || clause("看着@图片1中的人物笑", 10, true) != "看着@图片1中的人物" ||
		clause("深色西装、格纹领带，白衬衫", 9, false) != "深色西装" || clause("近景，固定镜头", 1, false) != "" || clause("夜晚户外长椅", 5, false) != "" {
		t.Fatal(clause("看着@图片1中的人物", 5, true), clause("深色西装、格纹领带，白衬衫", 9, false))
	}
}

// An edit lists every appearance and line; over the limit the last lines go
// first, the opening, the face binding and the closing requirement stay whole.
func TestRemakeEditFitsTheLimit(t *testing.T) {
	b := &vision.Breakdown{Subjects: []vision.Subject{{Name: "女生", Kind: "person"}}}
	for i := range 12 {
		b.Shots = append(b.Shots, vision.Shot{Start: float64(i * 2), End: float64(i*2 + 2), Action: "女生" + strings.Repeat("做动作", 10), Speech: fmt.Sprintf("第%d句", i)})
	}
	one := []Swap{{Name: "女生", Picture: 1}}
	whole := RemakePrompt(b, Original{Duration: 24}, 24, 0, 1, one)
	if strings.Count(whole, "秒：出镜 @图片1中的人物；台词“第") != 12 || !strings.Contains(whole, "\n22–24秒：出镜 @图片1中的人物；台词“第11句”") {
		t.Fatal(whole)
	}
	limit := runes(whole) - 60
	got := RemakePrompt(b, Original{Duration: 24}, 24, limit, 1, one)
	if runes(got) > limit || !strings.Contains(got, "【人脸参考】") || !strings.Contains(got, "0–2秒：出镜") || strings.Contains(got, "22–24秒") || !strings.HasSuffix(got, "人物和商品。）") {
		t.Fatal(runes(got), got)
	}
}

// Who appears: a swapped name inside a kept subject's longer name does not
// count, nor a one-character name across other words; v3 shots count only
// their marks (【女生】), never plain words with the same characters.
func TestRemakeEditFindsOnlyTheReplacedSubjects(t *testing.T) {
	b := &vision.Breakdown{
		Subjects: []vision.Subject{{Name: "男主角", Kind: "person"}, {Name: "主角", Kind: "person"}, {Name: "她", Kind: "person"}},
		Shots:    []vision.Shot{{Start: 0, End: 3, Action: "男主角看向主角，她的女儿在旁边"}, {Start: 3, End: 5, Action: "男主角挥手"}},
	}
	got := RemakePrompt(b, Original{Duration: 5}, 5, 2000, 2, []Swap{{Name: "主角", Picture: 1}, {Name: "她", Picture: 2}})
	if !strings.Contains(got, "\n0–3秒：出镜 @图片1中的人物\n") || strings.Contains(got, "3–5秒") {
		t.Fatal(got)
	}
	marked := &vision.Breakdown{
		Subjects: []vision.Subject{{Name: "女生", Kind: "person"}, {Name: "男主角", Kind: "person"}},
		Shots: []vision.Shot{
			{Start: 0, End: 3, Scene: "女生宿舍", Action: "【女生】走向【男主角】，女生们在笑", Speech: "女生宿舍到了"},
			{Start: 3, End: 5, Action: "女生们在笑，【男主角】点头"},
		},
	}
	got = RemakePrompt(marked, Original{Duration: 5}, 5, 2000, 1, []Swap{{Name: "女生", Picture: 1}})
	if !strings.Contains(got, "0–3秒：出镜 @图片1中的人物；台词“女生宿舍到了”") || strings.Contains(got, "3–5秒") || strings.Contains(got, "【女生】") || strings.Contains(got, "【男主角】") {
		t.Fatal(got)
	}
	if !Unknown(b, []Swap{{Name: "配角", Picture: 1}}) || Unknown(b, []Swap{{Name: "主角", Picture: 1}}) || !Unknown(nil, []Swap{{Name: "主角", Picture: 1}}) || Unknown(nil, nil) {
		t.Fatal("unknown swaps")
	}
}

// The shots' own span sets the scale: a rounded or missing length neither
// piles the shots into the last seconds nor leaves the end without them.
func TestRemakePromptScalesByTheShots(t *testing.T) {
	b := &vision.Breakdown{}
	for i := range 6 {
		b.Shots = append(b.Shots, vision.Shot{Start: float64(i * 5), End: float64(i*5 + 5), Action: fmt.Sprintf("动作%d", i)})
	}
	for _, length := range []float64{10, 60, 0} {
		got := RemakePrompt(b, Original{Duration: length}, 12, 0, 0, nil)
		if strings.Count(got, "秒：") != 6 || !strings.Contains(got, "\n10–12秒：动作5") {
			t.Fatal(length, got)
		}
	}
	short := &vision.Breakdown{Shots: []vision.Shot{{Start: 0, End: 1.5, Action: "a"}, {Start: 1.5, End: 3, Action: "b"}}}
	if got := RemakePrompt(short, Original{Duration: 3}, 5, 0, 0, nil); !strings.HasSuffix(got, "\n3–5秒：b") {
		t.Fatal(got)
	}
}

// Words only shown on screen are not voiced; with no breakdown the video
// itself leads, and an upload's placeholder title is no theme.
func TestRemakePromptLeavesCaptionsAndPlaceholderTitlesOut(t *testing.T) {
	b := &vision.Breakdown{Shots: []vision.Shot{{Start: 0, End: 3, Action: "开箱", Speech: "终于到了", Caption: "双十一必买"}}}
	if got := RemakePrompt(b, Original{Duration: 3}, 3, 2000, 0, nil); !strings.HasSuffix(got, "0–3秒：开箱，台词“终于到了”") || strings.Contains(got, "双十一必买") {
		t.Fatal(got)
	}
	got := RemakePrompt(nil, Original{Title: UploadTitle}, 5, 2000, 0, nil)
	if !strings.HasSuffix(got, "画面内容、人物动作和场景以@视频1为准，按它的镜头顺序复刻。") || strings.Contains(got, "视频主题") {
		t.Fatal(got)
	}
}

// The swaps are bound to every shot (a long remake drifts back to @视频1's
// people and products at each cut): at the start and once more at the end;
// a person's picture gives only the face when a product picture gives what
// is worn; no shot is told again ("第十套" of a single item never written).
func TestRemakePromptBindsTheSwapsToEveryShot(t *testing.T) {
	b := &vision.Breakdown{
		Subjects: []vision.Subject{{Name: "卷发女生", Kind: "person"}, {Name: "黑发女生", Kind: "person"}, {Name: "通勤穿搭套装", Kind: "product"}},
		Shots: []vision.Shot{
			{Start: 0, End: 2, Action: "【卷发女生】和【黑发女生】走向镜头，展示第一套【通勤穿搭套装】"},
			{Start: 2, End: 15, Action: "【卷发女生】和【黑发女生】走向镜头，展示第十套【通勤穿搭套装】"},
		},
	}
	swaps := []Swap{{Name: "卷发女生", Picture: 1}, {Name: "黑发女生", Picture: 2}, {Name: "通勤穿搭套装", Picture: 3}}
	got := RemakePrompt(b, Original{Duration: 15}, 15, 20000, 3, swaps)
	for _, want := range []string{
		"脸部必须和@图片1完全一样，这是最重要的要求：", "脸部必须和@图片2完全一样，这是最重要的要求：",
		"（全片要求：@图片1中的人物、@图片2中的人物的脸在每一个镜头都和图片完全一样，",
		"不串回@视频1中的卷发女生", "不串回@视频1中的黑发女生",
		"商品严格匹配@图片3：", "全片每个镜头都是同一款，不换回@视频1中原来的通勤穿搭套装",
		"衣着以@图片3中的商品为准，不要换成@图片1里的衣服；@图片1只负责人物身份",
		"0–2秒：出镜 @图片1中的人物、@图片2中的人物、@图片3中的商品\n2–15秒：出镜 @图片1中的人物、@图片2中的人物、@图片3中的商品",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, "第十套") || !strings.HasSuffix(got, "从第一个镜头到最后一个镜头都与图片保持一致，不随镜头切换变回@视频1中的人物和商品。）") {
		t.Fatal(got)
	}
	// A short limit keeps the whole binding and its ending; the lines go.
	limit := runes(got) - 40
	if short := RemakePrompt(b, Original{Duration: 15}, 15, limit, 3, swaps); runes(short) > limit || !strings.Contains(short, "脸部必须和@图片1完全一样") || !strings.Contains(short, "商品严格匹配") ||
		!strings.HasSuffix(short, "人物和商品。）") || strings.Contains(short, "2–15秒：") {
		t.Fatal(runes(short), short)
	}
	// An independently listed outfit that was not selected stays unchanged.
	if got := RemakePrompt(b, Original{Duration: 15}, 15, 20000, 1, swaps[:1]); !strings.Contains(got, "穿着保持原样") || strings.Contains(got, "商品严格匹配") {
		t.Fatal(got)
	}
	if got := RemakePrompt(b, Original{Duration: 15}, 15, 20000, 0, nil); strings.Contains(got, "严格匹配") || strings.Contains(got, "全片要求") {
		t.Fatal(got)
	}
	if got := RemakePrompt(b, Original{Duration: 15}, 15, 20000, 2, nil); !strings.Contains(got, "换上的人物和商品在全片每一个镜头里都与图片保持一致") {
		t.Fatal(got)
	}
}

// Without a breakdown the binding is said again at the end too; a swapped
// 主体 is listed where it appears, its "第几个" never written.
func TestRemakePromptBindsWithoutABreakdownAndForOtherSubjects(t *testing.T) {
	if got := RemakePrompt(nil, Original{Title: "开箱"}, 5, 20000, 2, nil); !strings.HasSuffix(got, "不随镜头切换变回@视频1中的样子。）") {
		t.Fatal(got)
	}
	b := &vision.Breakdown{Subjects: []vision.Subject{{Name: "花瓶", Kind: "other"}}, Shots: []vision.Shot{{Start: 0, End: 3, Action: "拿起第二个【花瓶】"}}}
	if got := RemakePrompt(b, Original{Duration: 3}, 3, 20000, 1, []Swap{{Name: "花瓶", Picture: 1}}); !strings.Contains(got, "0–3秒：出镜 @图片1中的主体") || strings.Contains(got, "第二个") {
		t.Fatal(got)
	}
}
