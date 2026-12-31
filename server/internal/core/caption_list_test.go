package core

import (
	"strings"
	"testing"
)

func TestNegativeListsRequestNoCaptions(t *testing.T) {
	for _, list := range []string{
		"负面提示词：水印、字幕、文字",
		"负面提示词：水印和字幕",
		"负面提示词：水印\n字幕\n文字",
		"【负面提示词】画面模糊，手指畸形，换人，背景杂乱，字幕，抖动",
		"反向词：水印、口播字幕、异常光影",
		"负向提示词（中文）\n水印，字幕，广告",
		"禁止项：\n- 水印\n- 对白字幕\n- 变形",
		"Negative prompt: distortion, watermark, subtitles, text, ghosting",
		"**Negative Prompt**: watermark, closed captions, blur",
		"【英文负面提示词】\nwatermark,\nsubtitles,\nblur",
		"负面词：水印，屏幕文字",
		"negative_prompt: on-screen text",
		"需要加字幕。负面提示词：模糊，字幕",
	} {
		q := "拍摄店内手作过程。\n" + list
		in := JobInput{Kind: "video", Prompt: q}
		PrepareVideoPrompt(&in)
		PrepareVideoPrompt(&in)
		if in.Prompt != noSubtitlePrefix+"\n"+q || subtitlePreference(AsGiven(q)) != -1 || !NoSourceCaptions(in.Prompt) {
			t.Errorf("missed %q in direct submission or agent %q", list, AsGiven(q))
		}
	}
}

func TestKeepingCaptionsRemovesOnlyTheOldBanBeforeQuote(t *testing.T) {
	const speech = "她说：“字幕，水印，文字。”包装上的文字清晰可见。"
	for _, list := range []string{"【负面提示词】水印、字幕、文字、变形", "负面提示词：水印和字幕，变形", "负面提示词：水印\n字幕\n文字\n变形",
		"Negative prompt: watermark, subtitles, text, blur"} {
		text := speech + "\n" + list
		on := agentSubtitleText(noSubtitlePrefix+"\n"+text, "现在改为保留原片字幕")
		in := JobInput{Kind: "video", Prompt: on}
		PrepareVideoPrompt(&in)
		rest := strings.TrimPrefix(on, speech)
		if NoSourceCaptions(in.Prompt) || !strings.Contains(in.Prompt, speech) ||
			!containsAny(rest, "水印", "watermark") || !containsAny(rest, "变形", "blur") {
			t.Errorf("old ban came back or other words lost: %s", in.Prompt)
		}
	}
}

func TestNegativeListScopeAndLaterChoices(t *testing.T) {
	for _, q := range []string{
		"负面提示词：水印、模糊、重影、花字",
		"负面词：字幕错别字，字幕遮挡，字幕乱码，文字变形，包装文字",
		"反向提示词：画面抖动，手机屏幕文字不清楚，字幕太大",
		"Negative prompt: blurry text, misspelled subtitles, logo",
		"负面提示词：水印。\n正面要求：字幕和对白同步",
		"他说：“负面提示词：水印，字幕，字体。”",
		"旁白：「Negative prompt: watermark, captions, text」",
		"标题是“负面提示词：水印，字幕，文字”",
		"拍摄文字、字幕、招牌，门口有贴纸",
		"负面提示词：水印，字幕，文字。现在保留原片字幕",
		"Negative prompt: captions, text\n最后改成添加中文字幕",
		"no subtitles，改成保留字幕",
	} {
		if got := videoPrompt(q, ""); got != q || subtitlePreference(q) < 0 {
			t.Errorf("removed captions for %q", q)
		}
	}
	original := "参考@视频1，用@图片1替换人物。"
	got := agentSubtitleText(original, "负面提示词：水印、字幕、文字")
	if !strings.HasPrefix(got, noSubtitlePrefix) || agentSubtitleText(got, "还是保留字幕") != original {
		t.Fatal(got)
	}
}
