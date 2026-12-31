package core

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// Our row on captions fits the film that it is sent for, and is never longer.
func TestTheRowOnCaptionsFitsItsFilm(t *testing.T) {
	const keeps, copies, filmed, unread = "保留真实场景及商品包装本身的文字", "参考视频中已有的字幕", "实拍", "招牌电话不可读"
	for body, c := range map[string]struct {
		video bool
		has   []string
		lacks []string
	}{
		"镜头1：她推门进来。": {true, []string{keeps, copies, filmed}, []string{unread}},
		"镜头1：她走进店里。": {false, []string{keeps, filmed}, []string{copies, unread}},
		"镜头1：展厅纵深。\n【约束】不复制任何招牌汉字、电话号码。":  {false, []string{unread, filmed}, []string{keeps, copies}},
		"镜头1：门头招牌清晰可读。\n【约束】不虚构招牌，不出现电话。": {false, []string{"只留招牌和包装文字，电话不可读"}, []string{unread, keeps}},
		"镜头1：门头照原图。\n【约束】不虚构门店招牌和价格。":     {false, []string{keeps}, []string{unread}},
		"美式手绘二维动画风格。\n镜头1：他掀开井盖。":         {false, []string{"全程保持纯净的画面。"}, []string{filmed, copies}},
		"镜头1：她扫桌上的二维码，杯上印着卡通小熊。":          {false, []string{filmed, keeps}, nil},
		"镜头1：展厅。\n【约束】禁止生成任何可读文字。":        {false, []string{unread}, []string{keeps}},
		"镜头1：展厅。画面里没有可读文字，不附带招牌。":         {false, []string{unread}, []string{keeps}},
		"真人实拍，不要动画感，避免3D渲染感。\n镜头1：他掀开井盖。": {false, []string{filmed}, nil},
	} {
		prompt := noSubtitlePrefix + "\n" + body
		refs := []Reference{{Type: "image"}}
		if c.video {
			refs = append(refs, Reference{Type: "video"})
		}
		got := SentPrompt(prompt, refs)
		row, rest, _ := strings.Cut(got, "\n")
		if !strings.HasPrefix(row, "【画面文字限制】全程保持纯净的") || rest != body || utf8.RuneCountInString(got) > utf8.RuneCountInString(prompt) {
			t.Errorf("%s: %s", body, got)
		}
		for _, want := range c.has {
			if !strings.Contains(row, want) {
				t.Errorf("%s: no %s in %s", body, want, row)
			}
		}
		for _, not := range c.lacks {
			if strings.Contains(row, not) {
				t.Errorf("%s: %s in %s", body, not, row)
			}
		}
	}
	if got := SentPrompt("镜头1：海边，不出现招牌。", nil); got != "镜头1：海边，不出现招牌。" {
		t.Error(got)
	}
}

// A list of what is not to be seen makes no drawn film of a filmed one.
func TestWhatAFilmAvoidsIsNotItsStyle(t *testing.T) {
	for text, drawn := range map[string]bool{
		"真人实拍。避免：塑料感、磨皮、卡通感、3D渲染感。": false, "写实质感，不要出现塑料感，卡通风格，3D渲染感。女主走进店里。": false, "无水印、无AI感、无动画感，真实肤质。": false, "禁止磨皮、过曝、动漫风。镜头1：她抬头。": false,
		"皮克斯动画风格，两只小猫。": true, "不要真人，做成动画风格。": true, "全片水墨动画，避免过曝。": true, "避免畸变。整体卡通风格。": true, "3D动画短片，画面明亮": true,
	} {
		if got := isDrawn(text); got != drawn {
			t.Errorf("%s: %v", text, got)
		}
	}
}
