package provider

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"doubo/server/internal/core"
)

// shown are the parts that the last call of a turn was sent: words, and "[图]" for
// each picture.
func shown(s *scripted) string {
	out := ""
	for _, m := range s.asked[len(s.asked)-1]["messages"].([]any) {
		parts, ok := m.(map[string]any)["content"].([]any)
		if !ok {
			continue
		}
		for _, one := range parts {
			if part := one.(map[string]any); part["type"] == "text" {
				out += fmt.Sprint(part["text"])
			} else {
				out += "[图]"
			}
		}
	}
	return out
}

// Each picture stands behind its name, in whatever order they were picked; one
// sent before is shown again where the user speaks of it.
func TestPicturesAreShownByName(t *testing.T) {
	d := directedOf(t, "好。", "她穿着靴子。", "好。")
	names, ids := d.labels(), map[string]string{}
	for id, name := range names {
		ids[name] = id
	}
	d.chat.Assets = func(_ context.Context, j core.Job) (refs []core.Reference, err error) {
		for range j.Input.Assets {
			refs = append(refs, core.Reference{Type: "image", URL: "https://files.test/1.jpg"})
		}
		return refs, nil
	}
	d.say("左边是姐姐，右边是妹妹", ids["图片2"], ids["图片1"])
	if got := shown(d.model); !strings.HasSuffix(got, "图片2：[图]图片1：[图]") {
		t.Fatal(got)
	}
	d.say("我刚发的图你没看，她穿的是靴子")
	if got := shown(d.model); strings.Count(got, "[图]") != 2 || !strings.Contains(got, "图片1：[图]") {
		t.Fatal(got)
	}
	d.say("改成横屏")
	if got := shown(d.model); got != "" {
		t.Fatal(got)
	}
}

// A call that was cut off is not kept, and the model is told so: else it puts
// right what nobody has, and that is laid over the plan before.
func TestACallCutOffIsAskedForAgain(t *testing.T) {
	d := kites(t, `cut make_plan {"asks":["卖瓜"],"kind":"video","title":"卖瓜","shots":[{"seconds":5,"picture":"老板拍西`, `edit_plan {"shots":[{"no":1,"picture":"老板拍西瓜。"}],"reply":"老板在瓜摊吆喝。"}`, strings.Replace(kite, "放风筝", "卖瓜", 1))
	if got := d.say("换一条新的：老板在瓜摊吆喝"); !strings.Contains(got, `"title":"卖瓜"`) || strings.Contains(got, "老板拍西瓜") {
		t.Fatal(got)
	}
	told := string(core.Data(d.model.asked[2]["messages"]))
	if !strings.Contains(told, "被截断了") || !strings.Contains(told, "这次交的没有记下") || strings.Contains(told, "已经记下") {
		t.Fatal(told)
	}
	if told = lastAsked(d.model); !strings.Contains(told, "刚才那份新方案没有收到") {
		t.Fatal(told)
	}
}

// Of a video that could not be watched the model is told why, and what can be
// done all the same.
func TestAVideoNobodyCouldWatchIsToldSo(t *testing.T) {
	d := directedOf(t, "好。")
	d.chat.Assets = func(context.Context, core.Job) ([]core.Reference, error) {
		return []core.Reference{{Type: "video", URL: "https://files.test/1.mp4"}}, nil
	}
	for id, name := range d.labels() {
		if name == "视频1" {
			d.say("拆解一下这条视频", id)
		}
	}
	if state := lastAsked(d.model); !strings.Contains(state, "- 视频1（这条消息发来的）：时长未知。暂时看不到这个视频的画面") {
		t.Fatal(state)
	}
}

// Plans that the model writes as text are calls too, each with an id of its own:
// DeepSeek refuses a talk in which two are the same.
func TestPlansWrittenAsTextHaveIDs(t *testing.T) {
	as := func(call string) string {
		return "```json\n" + strings.TrimPrefix(call, "make_plan ") + "\n```"
	}
	wrong := strings.Replace(madeRight, "图片1", "图片9", 1)
	d := directedOf(t, as(wrong), as(wrong), madeRight)
	if got := d.say("女孩用图1，15秒放风筝", "oldpic"); !hasPlan(got) {
		t.Fatal(got)
	}
	ids := map[string]bool{}
	for _, m := range d.model.asked[2]["messages"].([]any) {
		calls, _ := m.(map[string]any)["tool_calls"].([]any)
		for _, c := range calls {
			id := fmt.Sprint(c.(map[string]any)["id"])
			if ids[id] {
				t.Fatal("twice", id)
			}
			ids[id] = true
		}
	}
	if len(ids) != 2 {
		t.Fatal(ids)
	}
}
