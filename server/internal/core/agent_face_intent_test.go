package core

import "testing"

func TestAgentFaceIntentOnFirstRequest(t *testing.T) {
	for _, tc := range []struct {
		question string
		video    bool
		want     bool
	}{
		{"复刻这个视频，把里面的人换成我上传的照片", false, true},
		{"照这个拍，女主换成 @图片2", true, true},
		{"用我的照片替换掉视频中的女主", false, true},
		{"做一条同款，换一个女主角", false, true},
		{"帮我把脸换成图里的人的脸", false, true},
		{"参考原片的机位和节奏，生成一条同款", true, false},
		{"照原视频复刻，换女主身上的衣服", true, false},
		{"用图片2复刻，女主的衣服换成牛仔衣", true, false},
		{"复刻这个视频，但不要替换视频中的人物", true, false},
		{"保留人物不变，替换女主的发型", true, false},
		{"换一个构图", true, false},
		{"整个人都按 @图片1 来", true, true},
		{"不要整个人都按图片来", true, false},
		{"整个人的动作参考图片", true, false},
		{"整个人都根据参考图片来", false, false},
		{"写个剧本，女主换成老师", false, false},
	} {
		if got := AgentFaceIntent(tc.question, tc.video); got != tc.want {
			t.Errorf("%q (video=%v): got %v, want %v", tc.question, tc.video, got, tc.want)
		}
	}
}
