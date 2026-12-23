package core

import (
	"strings"
	"testing"
)

// "1:1复刻" is a true copy, not a square film.
func TestExactCopyIsNoFrame(t *testing.T) {
	for want, list := range map[string]string{
		"9:16": "1:1复刻这个视频|1：1还原原片|其他1:1还原|动作跟原片1:1|完全1:1|1:1照着拍|按原片1:1来|1:1的还原动作",
		"1:1":  "改成1:1|比例1:1|画幅1：1|1:1的视频|做成1:1|按1:1出图|1:1方形|比例1:1，动作1:1还原",
		"16:9": "1:1还原，比例16:9|横屏，动作1:1还原",
	} {
		for _, q := range strings.Split(list, "|") {
			s := MemorySpec{Ratio: "9:16"}
			if s.adjust(q); s.Ratio != want {
				t.Errorf("%s: %s, want %s", q, s.Ratio, want)
			}
		}
	}
}

// The card has fields for the length, the frame and the sharpness. Among the
// changes of a prompt they would contradict the next ones, and an edit.
func TestSettingsStayOutOfThePrompt(t *testing.T) {
	everyday(t, "a setting", setsOnly,
		"改成10秒|时长10秒|时长改为10秒|10秒左右就行|还是15秒吧|改成竖屏|横屏|改成9:16|比例9：16|清晰度1080P|改成4K|短一点|视频短一点|时长缩短|缩短到 10 秒|加长到 15 秒|改成竖版 9:16|做成15秒的视频|控制在15秒以内|不要竖屏|改成一分钟|画面改成竖屏",
		"前3秒放慢|第5秒女主转身|3秒后转身|每个镜头3秒|停5秒|10秒的时候转身|头发长一点|动作慢一点|画质清晰一点|1:1还原|背景换成海边|时长不变|时长不要超过15秒|竖屏构图居中|镜头拉长一点|台词短一点|改一下|把杯子换掉|一条狗跑过去|三秒转场")
	for _, turns := range []string{"改成10秒|改成15秒", "改成竖屏|改成横屏", "时长10秒，女主戴墨镜|时长15秒"} {
		m := seenPeople()
		turnPlan(t, &m, "女主换成@图片1"+editMark, shortPlan, "", people("女主1")...)
		for _, q := range strings.Split(turns, "|") {
			ref, edit := turnPlan(t, &m, q+editMark, shortPlan, q, people("女主1")...)
			for _, text := range []string{ref, edit} {
				if containsAny(text, "10秒", "15秒", "屏") || strings.Contains(turns, "墨镜") != strings.Contains(text, "女主戴墨镜") {
					t.Error(q, text)
				}
			}
		}
	}
}
