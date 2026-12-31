package core

import (
	"strings"
	"testing"
)

// Who is seen speaking and who is only heard is told by shot, and read by shot:
// "其余镜头为画外音" had every line of a plan spoken over it, or none.
func TestShotsToldByNumberKeepTheirVoices(t *testing.T) {
	for text, want := range map[string]string{
		"人物为唯一出镜说话人，镜头1、2、5为其对镜出镜同期口型，其余镜头为画外音。各镜台词逐句一致":  "11001",
		"镜头2、3为其对镜出镜同期口型；镜头1、4为画外音；镜头5为店员对镜同期":            "01101",
		"镜头2为画外音不对口型，镜头1与镜头3为现场对白且口型同步":                   "101..",
		"镜头1、镜头2由男主本人开口，镜头3由画外男声低缓念出":                     "110..",
		"其中只有第三镜是你本人出镜对口型，其余四镜是你的画外音":                     "00100",
		"讲解除第4镜为老板现场开口外，其余各镜为画外音":                         "00010",
		"分镜1为女声画外音旁白，老板不开口；分镜3和分镜4为老板现场同期声":               "0.11.",
		"镜头1至3为画外音，镜头4-5由店长出镜说":                           "00011",
		"第一镜由店长开口，后面四镜用女声旁白":                              "10000",
		"前两镜由她开口说，最后一个镜头用旁白":                              "11..0",
		"镜头1（00—03秒）：店长出镜介绍。镜头2：画外音继续。其余保持不变":             ".....",
		"镜头1：她开口说：“你好。”镜头2：特写，旁白：“再见。”":                   ".....",
		"回到镜头1的机位，她收起手机，旁白响起。与镜头1、2一致，旁白继续。镜头2。镜头3，她转身出镜": ".....",
		"两句对白只在镜头2和镜头4由猫张嘴逐字口型说出，其余镜头无人说话":                ".1.1.",
		"所有台词由她本人现场说出，禁止任何画外音、旁白、第三方解说。第二人称旁白":            ".....",
		"其他镜头都用旁白": ".....", "": ".....", "镜头1": ".....",
	} {
		voices, got := shotVoices(text, 5), ""
		for n := 1; n <= 5; n++ {
			seen, told := voices[n]
			got += map[bool]string{true: map[bool]string{true: "1", false: "0"}[seen], false: "."}[told]
		}
		if got != want {
			t.Errorf("%s\n got %s want %s", text, got, want)
		}
	}
}

func TestALineIsSpokenAsItsShotIsTold(t *testing.T) {
	plan := facePlan{Kind: "video", Shots: []planShot{
		{Time: "0-3秒", Scene: "店长站在柜前看镜头", Line: "手机快没电的时候，找一台柜子就行。"},
		{Time: "3-6秒", Scene: "手机屏幕近景", Line: "页面里写着租借五分钟内免费。"},
		{Time: "6-9秒", Scene: "店长挥手", Line: "用完还回这台就好。"},
	}}
	plan.Prompt = "实拍短片，店长是唯一出镜的人。\n镜头1：中景，店长站在柜前看镜头。\n镜头2：手机屏幕近景，页面滑动，店长的手指停在按钮上。\n镜头3：中景，店长挥手。\n口播与声源：镜头1、3为店长出镜同期口型，其余镜头为画外音。"
	got := sayRows(plan, plan.Prompt, "", nil)
	for _, want := range []string{"店长在画面中开口说：“手机快没电", "旁白：“页面里写着", "店长在画面中开口说：“用完还回"} {
		if !strings.Contains(strings.ReplaceAll(got, "店长开口说：", "店长在画面中开口说："), want) {
			t.Errorf("no %s in\n%s", want, got)
		}
	}
}
