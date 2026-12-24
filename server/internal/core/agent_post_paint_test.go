package core

import "testing"

// Colours and a logo are 后期 of a video that is named or was just made; of a
// picture, of a thing in the picture or of what is yet to come they are not.
func TestColoursAndALogoAreOfAVideo(t *testing.T) {
	for _, q := range []string{"视频太暗了，调亮一点", "把刚才那条视频的色调调暖一点", "给视频加个logo", "把图片1当logo放到视频右上角", "第2段画面有点灰，颜色更鲜艳一点", "这条变成黑白的",
		"把这张图片当水印加到视频左下角", "成片加个滤镜", "把我的店名放在视频角落"} {
		if !AsksPaint(q, false) || !PostOnly(q) {
			t.Error("not 后期:", q)
		}
	}
	for _, q := range []string{"太暗了", "亮一点", "再亮一点", "加个logo", "把图片1的logo加到右上角", "加上我的店名", "偏黄了", "logo放大一点", "logo换到左上角", "加点复古滤镜", "@图片2 当logo放在角落"} {
		if AsksPaint(q, false) || !AsksPaint(q, true) {
			t.Error("only right after a video:", q)
		}
	}
	for _, q := range []string{"海报太暗了", "把图片1调亮一点", "这张图亮一点", "把瓶子上的logo换成图片1", "背景暗一点", "衣服颜色更鲜艳一点", "后面的色调冷一点", "下一段画面亮一点", "提示词里加上色调", "给海报加上logo", "做一条带logo的奶茶广告",
		"把女主换成图片1，画面亮一点", "你好", "去掉水印", "封面加上店名"} {
		if AsksPaint(q, true) {
			t.Error("taken for a video's:", q)
		}
	}
	for q, want := range map[string]bool{"加字幕，再把图片1当logo放右上角": true, "画面调亮，配个轻音乐": true, "把图片1的logo加上，女主换成图片2": false, "视频里的人换成图片1，色调暖一点": false} {
		if PostOnly(q) != want {
			t.Error(q, !want)
		}
	}
}

func TestWhichVideoIsPainted(t *testing.T) {
	r := testReel(allTools)
	r.Pictures = map[string]string{"图片1": "mark"}
	for _, tc := range []struct {
		q     string
		files []string
		last  bool
		want  bool
	}{
		{"调亮一点", nil, true, true}, {"调亮一点", nil, false, false}, {"把视频调亮一点", nil, false, true}, {"调亮一点", []string{"own"}, false, true},
		{"调亮一点", []string{"mark"}, true, false}, {"加个logo", []string{"mark"}, true, true}, {"你好", nil, true, false},
	} {
		if got := r.Paints(JobInput{Prompt: tc.q, Assets: tc.files}, tc.last); got != tc.want {
			t.Error(tc.q, tc.files, got)
		}
	}
	if r.About = "成片1"; !r.Paints(JobInput{Prompt: "调亮一点"}, false) {
		t.Error("the one the user tapped")
	}
	video, picture, chat := Job{Input: JobInput{Kind: "video"}}, Job{Input: JobInput{Kind: "image"}}, Job{Input: JobInput{Kind: "chat"}, Result: "画面偏暗。"}
	planned, post := chat, chat
	planned.ID, planned.Result = "c", "```plan\n{\"kind\":\"image\",\"prompt\":\"一张海报\"}\n```"
	post.Result = "```plan\n{\"kind\":\"post\",\"speed\":2}\n```"
	done := Job{Input: postInput(PostEdit{Clips: []PostClip{{}}}, "a")}
	failed, judged := video, chat
	failed.Status, judged.Input.Prompt = "failed", "刚才那条视频怎么样"
	for name, tc := range map[string]struct {
		jobs []Job
		want bool
	}{
		"made": {[]Job{video}, true}, "talked of since": {[]Job{chat, video, picture}, true}, "a picture": {[]Job{picture, video}, false},
		"a picture is planned": {[]Job{planned, video}, false}, "后期 is planned": {[]Job{post, picture}, true}, "后期 done": {[]Job{done}, true}, "nothing yet": {[]Job{chat}, false}, "failed": {[]Job{failed, planned, video}, false}, "judged since": {[]Job{judged, planned, video}, true},
	} {
		if r.VideoLast(tc.jobs) != tc.want {
			t.Error(name)
		}
	}
}
