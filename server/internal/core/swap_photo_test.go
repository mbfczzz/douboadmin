package core

import (
	"fmt"
	"strings"
	"testing"
)

func TestHairComesFromThePhotoUnlessTheUserWantsAnother(t *testing.T) {
	const lead = "参考@视频1的镜头顺序复刻成片。\n【主体】将@视频1中的女主主体替换为@图片1中的人物。人脸必须优先替换，不能只换衣服。\n【约束】"
	for prompt, want := range map[string][2]bool{ // whether it does, and whether what it looks like is told
		lead + "脸型、眉眼、鼻唇、肤色、发型、身形全部换成人物图里的样子。":                  {true, false},
		lead + "脸型、眉眼、鼻唇、肤色、发型、身形、整套穿着和配饰全部换成各自人物图里的样子。":        {true, false},
		lead + "脸型、眉眼、鼻唇、肤色、发型、身形全部换成人物图里的样子（黑色长直发，白色毛衣）。":      {true, true},
		lead + "脸型、眉眼、鼻唇、肤色、身形全部换成人物图里的样子。保留原片发型。":              {false, false},
		lead + "脸型、眉眼、鼻唇、肤色、身形全部换成人物图里的样子。\n【修改】发型改成短发，全部换成新的。": {false, false},
		"把视频1里的女主换成图片1的人":        {true, false},
		"把视频1里的女主换成图片1的人，发型不变":   {false, false},
		"把视频1里的女主换成图片1的人，头发染成红色": {false, false},
		"把视频1里的长发女生换成图片1的人，动作一样": {true, false}, // it is her name
	} {
		if hair, told := HairFromPhoto(prompt, []string{"女主"}), TellsLook(prompt); hair != want[0] || told != want[1] {
			t.Errorf("%v %v: %s", hair, told, prompt)
		}
	}
	// What our own template writes is read so.
	for _, x := range []struct {
		keep bool
		look string
		want string
	}{{false, "", "true false"}, {true, "", "false false"}, {false, "年轻女性，发型：黑色长直发，穿着：白色毛衣", "true true"}} {
		e := EditInstructions{Source: "视频1", KeepHair: x.keep}
		e.AddPerson("女主", "图片1")
		e.SetLook("图片1", x.look)
		prompt, err := e.PersonPrompt(true, 2000)
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprint(HairFromPhoto(prompt, []string{"女主"}), TellsLook(prompt)); got != x.want {
			t.Errorf("%+v: %s\n%s", x, got, prompt)
		}
	}
}

func TestAPictureThatWasForgotten(t *testing.T) {
	for prompt, want := range map[string]bool{
		"把视频1里的女主换成图片1的人":               false,
		"把视频1里的女主换成@图片1的人，背景用@图片 2":     true,
		"把视频1里的女主换成图片1的人，背景换成图２的海边":     true,
		"女主换成图片一的人，衣服穿图片三的，时长10秒，视频2不用": true,
		"时长12秒，视频3的动作，第2个镜头换成图1的人":      false,
		"把视频1里的女主换成图片1的人，背景用第二张图":       true,
		"把视频1里的女主换成图片1的人，衣服用第2张照片的":     true,
		"把视频1里的女主换成图片1的人，背景用照片2":        true,
		"把视频1里的女主换成图片1的人，保持构图9:16，出图4K": false,
		"女主换成第一张图片里的人，截图3秒处的动作，构图三分法":   false,
	} {
		if NamesMissingPicture(prompt, 1) != want {
			t.Error(prompt)
		}
	}
	if NamesMissingPicture("女主换成图片2，男主换成图片1", 2) {
		t.Error("both are there")
	}
}

func TestEachPersonHasTheirPhoto(t *testing.T) {
	const two = "编辑@视频2，主体替换。\n【主体】将@视频2中的女主主体替换为@图片3中的人物；将男主主体替换为@图片1中的人物。人脸必须优先替换，不能只换衣服。"
	people, video := SwappedOut(two)
	if got := fmt.Sprint(people, video, SwapPhotos(two, people, 3), SwapPhotos(two, people, 2)); got != "[女主 男主] 2 [3 1] [0 1]" {
		t.Error(got)
	}
	if got := fmt.Sprint(SwapPhotos(two, []string{"男主", "路人", "女主"}, 3)); got != "[1 0 3]" { // as the user's own words have them
		t.Error(got)
	}
	for photos, want := range map[int]string{1: "[1]", 2: "[0]", 0: "[0]"} {
		if got := fmt.Sprint(SwapPhotos("把视频1里的女主换成图片1的人", []string{"女主"}, photos)); got != want {
			t.Error(photos, got)
		}
	}
	if got := fmt.Sprint(SwapPhotos("把女主换成图片1的人，男主也换掉", []string{"女主", "男主"}, 1)); got != "[0 0]" {
		t.Error(got)
	}
}

func TestTheRowsOfACoveredSwap(t *testing.T) {
	const prompt = "参考@视频1复刻成片。\n【主体】将@视频1中的大衣女士主体替换为@图片1中的人物。人脸必须优先替换，不能只换衣服。\n【约束】画面稳定。\n"
	one := []Newcomer{{Role: "大衣女士", Photo: 1, Head: 2, Look: "短发"}}
	row := NewcomersRow(one, false)
	if row != "【人物图】被替换的人物从第一帧起，每次出镜都是@图片1里的人：短发。@图片2是@图片1里同一个人的大头照，脸型、五官以大头照为准，不是另外的人。" || strings.Contains(row, "大衣") {
		t.Error("what they wore is not to be said again:", row)
	}
	lines := strings.Split(WithNewcomers(prompt, row), "\n")
	if len(lines) != 4 || lines[2] != row || !strings.HasPrefix(lines[1], "【主体】") || lines[3] != "【约束】画面稳定。" {
		t.Error(lines)
	}
	if got := WithNewcomers("把女主换成图片1的人\n", row); got != "把女主换成图片1的人\n"+row {
		t.Error(got)
	}
	for _, none := range [][]Newcomer{nil, {{Role: "女主"}}, {{Role: "女主", Photo: 1}}, {{Role: "女主", Look: "短发"}}} {
		if got := NewcomersRow(none, false); got != "" {
			t.Error(none, got)
		}
	}
	if row := NewcomersRow(one, true); !strings.Contains(row, "大头照，五官以大头照为准") || strings.Contains(row, "脸型") {
		t.Error("they want another shape of it:", row)
	}
	// Others stay in the film: only the one who is replaced is ever spoken of.
	two := NewcomersRow([]Newcomer{{Role: "长发女生", Photo: 1, Look: "短发"}, {Role: "男主", Photo: 2, Look: "寸头"}}, false)
	if two != "【人物图】由@图片1替换的人物从第一帧起，每次出镜都是@图片1里的人：短发；男主从第一帧起，每次出镜都是@图片2里的人：寸头。" {
		t.Error("a name by the old look draws it back:", two)
	}
	if got := WithNewcomers("【主体】\n女主换成图片1的人\n【场景】海边", row); got != "【主体】\n女主换成图片1的人\n【场景】海边\n"+row {
		t.Error("between a heading and what it says:", got)
	}
	hair, face, edit := CoveredFaces(2, true, false), CoveredFaces(2, false, false), CoveredFaces(2, true, true)
	if !strings.HasPrefix(hair, "【遮挡】@视频2中") || !strings.Contains(hair, "头发整体换掉") || strings.ContainsAny(face, "发") || strings.Contains(hair+face+edit, "\n") {
		t.Error(hair, face)
	}
	for _, text := range []string{hair, face, edit} {
		if !strings.Contains(text, "被替换人物每次出镜都是人物图里的人，他们原来的五官") || strings.Contains(text, "每个镜头") || !strings.Contains(text, "除指定修改外，") || strings.Contains(text, "照原片") == (text == edit) {
			t.Error(text)
		}
	}
}
