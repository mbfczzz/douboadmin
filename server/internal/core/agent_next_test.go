package core

import "testing"

// A button fills the draft with words; it sends no file. What says one has
// been sent, or sends one, is not offered: tapped, it would leave the user
// and the Agent talking of a photo that is not there.
func TestNextStepsNeverSayAFileWasSent(t *testing.T) {
	for reply, want := range map[string]string{
		"要换哪位？请点「图片」上传她的正脸照。\n接下来：换穿搭女生，这是她的照片｜照片已上传，出方案｜先不换人，按原片做": "要换哪位？请点「图片」上传她的正脸照。\n接下来：先不换人，按原片做",
		"没有收到照片。\n\n接下来：我再传一次正脸照｜已经上传了｜发你了":                         "没有收到照片。",
		"方案如下。\n**接下来：** 上传一张产品图｜换个风格再写｜时长改成 10 秒":                  "方案如下。\n**接下来：** 换个风格再写｜时长改成 10 秒",
		"需要一段参考视频。\n- 接下来：视频传好了|不用视频，直接写|怎么上传视频":                    "需要一段参考视频。\n- 接下来：不用视频，直接写｜怎么上传视频",
		"好的。\n接下来：按这个提示词生成一条｜换成我的产品再写一版｜提示词再简洁些":                    "好的。\n接下来：按这个提示词生成一条｜换成我的产品再写一版｜提示词再简洁些",
		"好的。\n接下来：不上传照片，先看方案｜发布到抖音要注意什么｜传统风格再来一版｜把刚才那条发给我看看":        "好的。\n接下来：不上传照片，先看方案｜发布到抖音要注意什么｜传统风格再来一版｜把刚才那条发给我看看",
		"接下来：照片已上传\n这一行不在最后，是正文。":                                   "接下来：照片已上传\n这一行不在最后，是正文。",
		"没有这一行的回复。": "没有这一行的回复。",
		"图片1 是她的照片，已收到。\n接下来：用图片1换掉女主｜再加一张全身照会更准": "图片1 是她的照片，已收到。\n接下来：用图片1换掉女主｜再加一张全身照会更准",
	} {
		if got := HonestNext(reply); got != want {
			t.Errorf("%q\n got %q\nwant %q", reply, got, want)
		}
	}
}
