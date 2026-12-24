package core

import (
	"strings"
	"testing"
)

func TestWhatAMessageUsesOfTheWorksMadeHere(t *testing.T) {
	last, named, none := madeLast, madeNamed, madeWord(0)
	for _, c := range []struct {
		picture, video madeWord
		said           string
	}{
		{named, none, "用刚才的图做成视频|刚才生成的那张图片动起来|把刚生成的海报改成蓝色背景|上一张图里的女孩换成微笑|你画的那张图做首帧|刚才的女主角定妆照拿来做视频|用刚做好的封面拍一条视频|画好的那张图给我配个文案"},
		{last, none, "让它动起来|把这张图做成视频|这张做成一段视频|图里的人笑一笑|照这张再来一张|背景换成海边|去掉左上角的字|这张怎么样|让她转过身来|拿这张当首帧|字再大一点|颜色深一些|用刚才生成的人物做个30秒的剧情|就用这个人物拍短剧|让这个女孩跳舞|再生成一张这个人物的侧面照|再来一张她的特写|改成竖屏|标题换成雨夜归人|加几个字：夏日特惠|写上「夏日特惠」|右上角加个文字|头发剪短一点，换成黑色"},
		{none, named, "刚才生成的视频里，把女主换成@图片1|把刚才那条视频里的女主换成图片1的人|上一条视频的背景换成海边|刚拍好的片子里把杯子换成@图片2|复刻刚才那条视频，换成@图片1的人|参考刚才那条视频的运镜，拍@图片1这瓶水"},
		{none, last, "把女主换成@图片1|视频里的人换成@图片1|这条视频复刻一遍，换成@图片2的人"},
		{named, named, "把刚才那条视频里的女主换成刚才那张图里的人"},
		{none, none, "你好|3分钟短剧：婆媳从误会到和好|拍一条奶茶视频|重新生成一条|再来一张|换一张|接着拍|接着刚才的视频往下拍|给刚才的视频加字幕|刚才那条视频剪短一点|把第2段和第3段拼起来|分析一下刚才那条视频|" +
			"背景音乐换成钢琴|把音乐换成轻快一点的|旁白换成女声|字幕大一点|把第2段的字幕去掉|第2段换成晚上|接着拍，换成晚上|视频改成竖屏|换成第8秒的画面|换个画面试试|" +
			"用刚才上传的图片做视频|我刚才发的那张照片做头像|参考@图片1做一张海报|不要用刚才的图|刚才的方案里女主换成短发，出方案|优化一下刚才的提示词|给我写个朋友圈文案|帮我写三个标题|文案改成口语一点的"},
	} {
		for _, q := range strings.Split(c.said, "|") {
			if use := UsesMade(q); use.Picture != c.picture || use.Video != c.video {
				t.Errorf("%s: %+v, want picture %d, video %d", q, use, c.picture, c.video)
			}
		}
	}
	if use := UsesMade("刚才那组图用第二张做视频"); use.Nth != 2 || use.Picture != named {
		t.Error(use)
	}
	for q, want := range map[string]madeWord{"第2张": madeSet, "换第2张": madeSet, "用第二张": madeSet, "想换第3张图": madeSet, "第2张图更好，用它": last, "第2个镜头慢一点": none, "第2张重新画": none, "图片1里的第2张": none, "用我上传的第2张": none} {
		if use := UsesMade(q); use.Picture != want {
			t.Error(q, use)
		}
	}
}

func TestTheWorkAMessageUses(t *testing.T) {
	work := func(id, kind, status string) Job {
		return Job{ID: id, Status: status, Result: "asset:" + ResultID(id), Input: JobInput{Kind: kind}}
	}
	said := func(result string, assets ...string) Job {
		return Job{ID: "c", Status: "succeeded", Result: result, Input: JobInput{Kind: "chat", Assets: assets}}
	}
	plan := "```plan\n{\"kind\":\"video\",\"prompt\":\"海边\"}\n```"
	image, video := work("i", "image", "succeeded"), work("v", "video", "succeeded")
	set := image
	set.Result = PackResults([]string{"asset:a", "asset:b", "asset:c"})
	post := work("p", "mix", "succeeded")
	post.Input.Mix = &MixInput{Post: &PostEdit{Clips: []PostClip{{}}}}
	part := video
	part.Input.Part = 2
	i, v, p := ResultID("i"), ResultID("v"), ResultID("p")
	for name, c := range map[string]struct {
		use            MadeUse
		jobs           []Job // the newest first
		kinds          map[string]string
		picture, video string
	}{
		"the picture just made":               {MadeUse{Picture: madeLast}, []Job{image, video}, nil, i, ""},
		"asked about meanwhile":               {MadeUse{Picture: madeLast}, []Job{said("好看", i), image}, map[string]string{i: "image"}, i, ""},
		"another was sent since":              {MadeUse{Picture: madeLast}, []Job{said("收到", "own"), image}, map[string]string{"own": "image"}, "", ""},
		"planned since":                       {MadeUse{Picture: madeLast}, []Job{said(plan), image}, nil, "", ""},
		"named, whatever came since":          {MadeUse{Picture: madeNamed}, []Job{said(plan), video, image}, nil, i, ""},
		"the second of a set":                 {MadeUse{Picture: madeLast, Nth: 2}, []Job{set}, nil, "b", ""},
		"past the end of a set":               {MadeUse{Picture: madeLast, Nth: 9}, []Job{set}, nil, "c", ""},
		"another of the set, planned since":   {MadeUse{Picture: madeSet, Nth: 2}, []Job{said(plan), set}, nil, "b", ""},
		"by another word":                     {MadeUse{Picture: madeLast, Nth: 3}, []Job{video, said(plan), set}, nil, "c", ""},
		"there was no set":                    {MadeUse{Picture: madeSet, Nth: 2}, []Job{image, set}, nil, "", ""},
		"none that far":                       {MadeUse{Picture: madeSet, Nth: 4}, []Job{set}, nil, "", ""},
		"others were sent since":              {MadeUse{Picture: madeSet, Nth: 2}, []Job{said("收到", "own"), set}, map[string]string{"own": "image"}, "", ""},
		"still being made":                    {MadeUse{Picture: madeLast}, []Job{work("n", "image", "running"), image}, nil, "", ""},
		"a failed one":                        {MadeUse{Picture: madeLast}, []Job{work("n", "image", "failed"), image}, nil, i, ""},
		"the video just made":                 {MadeUse{Video: madeLast}, []Job{video}, nil, "", v},
		"the same one worked over":            {MadeUse{Video: madeLast}, []Job{post, video}, nil, "", p},
		"made here before, not sent":          {MadeUse{Video: madeLast}, []Job{post, video}, map[string]string{v: "video"}, "", p},
		"the user's own is the one to change": {MadeUse{Video: madeLast}, []Job{video}, map[string]string{"own": "video"}, "", ""},
		"unless the one made is named":        {MadeUse{Video: madeNamed}, []Job{video}, map[string]string{"own": "video"}, "", v},
		"a part of a drama is planned again":  {MadeUse{Video: madeNamed, Picture: madeNamed}, []Job{part, image}, nil, i, ""},
	} {
		if picture, video, _ := c.use.Of(c.jobs, c.kinds); picture != c.picture || video != c.video {
			t.Errorf("%s: %q, %q", name, picture, video)
		}
	}
}
