package core

import (
	"strings"
	"testing"
)

// Each thing of a list of what is not wanted is told as one: read clause by
// clause, "镜头跳变抖动" was a wish of the user's and went into the prompt.
func TestEachThingNotWantedIsToldSo(t *testing.T) {
	for said, want := range map[string]string{
		"不要出现人脸崩坏，面部前后不一致，肢体畸形，多指，镜头跳变抖动，字幕，水印，模糊，低画质，多余元素，口播读错字、口齿不清。": "不要出现人脸崩坏，不要出现面部前后不一致，不要出现肢体畸形，不要出现多指，不要出现镜头跳变抖动，不要出现字幕，不要出现水印，不要出现模糊，不要出现低画质，不要出现多余元素，口播不要读错字、口齿不清。",
		"禁止穿帮，镜头抖动，字幕，水印":                         "禁止穿帮，不要出现镜头抖动，不要出现字幕，不要出现水印",
		"避免五官扭曲，动作夸张，画面闪烁":                        "避免五官扭曲，不要出现动作夸张，不要出现画面闪烁",
		"女主换成图片1，画面不要变形，手指畸形，背景换成海边":              "女主换成图片1，画面不要变形，不要出现手指畸形，背景换成海边",
		"负面提示词：模糊，变形，多指，水印":                       "负面提示词：不要出现模糊，不要出现变形，不要出现多指，不要出现水印",
		"不要出现：\n1. 人脸崩坏\n2. 镜头抖动\n\n背景换成海边\n镜头抖动": "不要出现：\n1. 不要出现人脸崩坏\n2. 不要出现镜头抖动\n\n背景换成海边\n镜头抖动",
		"不要文字乱码，口播读错字，声音杂音":                       "不要文字乱码，口播不要读错字，声音不要杂音",
	} {
		if got := eachUnwanted(said); got != want || eachUnwanted(got) != got {
			t.Errorf("%s\n got %s\nwant %s", said, got, want)
		}
	}
	// A wish beside such a word stays one, and so does what is told of a result
	// or stands in a line to be said.
	for _, said := range strings.Split("不要变形，表情夸张一点|不要变形，表情夸张|不要字幕，背景模糊，女主换成图片1|不要出现变形，背景虚化|不要穿帮，镜头更抖动，手持感|不要出现字幕，换成中文|不要变形，怎么脸还是扭曲|没有变形，口型不同步|"+
		"不要变形，脸不一致的话重新生成|无穿帮，光影统一，镜头抖动|旁白：不要让孩子变形，口齿不清的孩子|她说：“不要变形，镜头抖动”|不要变形。镜头抖动|面部无畸变，五官不模糊，不糊脸|画面不要抖动，表情自然|不要戴墨镜，动作夸张", "|") {
		if got := eachUnwanted(said); got != said {
			t.Errorf("%s became %s", said, got)
		}
	}
}

// A user's own template, which three of them send with every swap.
func TestATemplateOfFaultsIsNoWishForThem(t *testing.T) {
	const tells = "把视频女主更换为图片一\n身材比例完美，表情自然，无穿帮，口播发音标准准确。\n不要出现人脸崩坏，五官扭曲，画面穿帮，镜头跳变抖动，光影忽明忽暗，字幕，文字，水印，logo，模糊，口播读错字、口齿不清。"
	plan := facePlan{EditVideo: "@视频1", EditNotes: "不要镜头跳变抖动", Prompt: "参考@视频1，女主换成@图片1。"}
	e := agentIdentityInstructions(plan, faceReplacement{Faces: []faceReference{{"女主", "@图片1"}}}, AsGiven(tells), true)
	for _, note := range e.Notes {
		if containsAny(note, "抖动", "忽明忽暗", "读错字", "扭曲") && !strings.Contains(note, "不要") {
			t.Errorf("asked for %q", note)
		}
	}
}

// Such a list that a draft or a model tells without its "不要" is dropped there.
func TestAFaultAloneIsNoNote(t *testing.T) {
	for _, fault := range strings.Split("镜头跳变抖动|光影忽明忽暗|画面穿帮|脸部前后不一致|五官扭曲|多余元素|口型不同步|低画质", "|") {
		if !strayFault(fault) {
			t.Errorf("%s is kept", fault)
		}
	}
	for _, wish := range strings.Split("不要镜头跳变抖动|不要出现低画质|无噪点|玻璃杯掉地上破碎|背景杂乱一点|让画面卡顿一下|变形金刚|空间扭曲特效|动作流畅|杯子上有错别字|手持镜头抖动", "|") {
		if strayFault(wish) {
			t.Errorf("%s is dropped", wish)
		}
	}
	plan := facePlan{EditVideo: "@视频1", EditNotes: "表情自然；镜头跳变抖动", Prompt: "参考@视频1，女主换成@图片1。"}
	e := agentIdentityInstructions(plan, faceReplacement{Faces: []faceReference{{"女主", "@图片1"}}}, "女主换成图片1，15秒视频 画面清晰", false)
	if got := strings.Join(e.Notes, "，"); got != "表情自然，画面清晰" {
		t.Error(got)
	}
}
