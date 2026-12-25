package provider

import (
	"strings"
	"testing"
)

// After a swap the talk is of it, whatever the model's plan forgets.

func only(change string) string { return planned("编辑@视频2，" + change + "。") }

const (
	herPhoto = "【主体】将@视频2中的女主主体替换为@图片2中的人物。人脸必须优先替换，不能只换衣服。"
	newPhoto = "【主体】将@视频2中的女主主体替换为@图片1中的人物。人脸必须优先替换，不能只换衣服。"
)

func TestASwapIsKeptWhenThePlanForgetsIt(t *testing.T) {
	inWords := "把视频中的人物替换为@图片2中的人物，"
	for q, change := range map[string]string{"背景换到海边": "把背景换到海边", "节奏快一点": "节奏快一点", "让她戴上墨镜": "女主戴上墨镜", "去掉水印": "去掉画面里的水印", "重新出方案": "其他不变"} {
		for _, reply := range []string{only(change), only(inWords + change)} {
			got := swapPlanned(t).swapped(q, reply)
			if !strings.Contains(got, herPhoto) || !strings.Contains(got, `"editMode":true`) || strings.Contains(got, "接下来") {
				t.Errorf("%q: %s", q, got)
			}
		}
	}
	if got := swapPlanned(t).swapped("背景换到海边", only("把背景换到海边")); !strings.Contains(got, "背景换到海边。") {
		t.Error("without the change", got)
	}
	// Nobody is put in against the user's word.
	for _, q := range []string{"不换人了，把背景换到海边", "只换背景", "人物还是原来的，背景换到海边"} {
		if got := swapPlanned(t).swapped(q, only("把背景换到海边")); strings.Contains(got, "【主体】") || !planBlock.MatchString(got) {
			t.Errorf("%q: %s", q, got)
		}
	}
	// Nor into a video of its own.
	if got := swapPlanned(t).swapped("做一条咖啡店的宣传视频", planned("镜头1：咖啡师在拉花。")); strings.Contains(got, "【主体】") {
		t.Error(got)
	}
}

func TestANewPhotoTakesThePlaceOfTheLast(t *testing.T) {
	last, now := swapAnswer, strings.ReplaceAll(swapAnswer, "图片2", "图片1")
	for _, q := range []string{"参考图换成这张", "用这张", "换成这张", "换成她", "这张更清楚", "用这张照片", "人物用这张", "女主用这张", "人物换成她", "把人物图换成这张", "重新传了一张，用这个", "女主换成@图片1", "按刚才说的，就用这张图"} {
		for _, reply := range []string{last, now, only("把视频中的人物替换为@图片1中的人物")} {
			got := swapPlanned(t).swapped(q, reply, "oldpic")
			if !strings.Contains(got, newPhoto) || strings.Contains(got, "@图片2") || strings.Contains(got, "没有写进方案") || strings.Contains(got, "接下来") {
				t.Errorf("%q: %s", q, got)
			}
		}
	}
	// One of the project, only named.
	if got := swapPlanned(t).swapped("人物换成@图片1", last); !strings.Contains(got, newPhoto) || strings.Contains(got, "@图片2") {
		t.Error(got)
	}
	// For something else it is no photo of hers.
	for _, q := range []string{"背景换成这张", "给女主穿这件衣服", "手里拿着这个包"} {
		if got := swapPlanned(t).swapped(q, last, "oldpic"); !strings.Contains(got, herPhoto) || !strings.Contains(got, "@图片1") {
			t.Errorf("%q: %s", q, got)
		}
	}
}

func TestANewPictureForAPlan(t *testing.T) {
	last := milkTea(teaPrompt)
	for _, q := range []string{"参考图换成这张", "用这张图", "换成这张"} {
		for _, reply := range []string{last, strings.ReplaceAll(last, "图片1", "图片2")} {
			d := teaPlanned(t)
			got := markedPlan(t.Context(), d, projectTurn(t.Context(), d, d.reelAsk(q, "actor"), true), reply)
			if !planBlock.MatchString(got) || !strings.Contains(got, "@图片2 的奶茶") || strings.Contains(got, "@图片1") || strings.Contains(got, "没有写进方案") {
				t.Errorf("%q: %s", q, got)
			}
		}
	}
}

// What a message brings and the plan has no use for is told, not found out.
func TestWhatAPlanLeavesOutIsTold(t *testing.T) {
	for _, x := range []struct {
		q, file, reply, note string
	}{
		{"结尾加上这个logo", "actor", milkTea(teaPrompt), "你这次附带的图片2没有写进方案"},
		{"配上这段音乐", "music", milkTea(teaPrompt), "你这次附带的音频1没有写进方案"},
		{"结尾加上这个logo", "actor", milkTea(teaPrompt + "结尾出现@图片2的标志。"), ""},
		{"节奏快一点", "", milkTea(teaPrompt), ""},
	} {
		d, assets := teaPlanned(t), []string{}
		if x.file != "" {
			assets = append(assets, x.file)
		}
		got := markedPlan(t.Context(), d, projectTurn(t.Context(), d, d.reelAsk(x.q, assets...), true), x.reply)
		if !planBlock.MatchString(got) || strings.Contains(got, "没有写进方案") != (x.note != "") || !strings.Contains(got, x.note) {
			t.Errorf("%q: %s", x.q, got)
		}
	}
}
