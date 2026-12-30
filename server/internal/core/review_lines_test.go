package core

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestDirectionsAreNoLines(t *testing.T) {
	for _, q := range []string{
		"镜头1\n男主推门进来：近景，他笑了\n台词：“我回来了”\n镜头2\n女主抬头：特写，她哭了\n台词：“你还知道回来”",
		"男人走进便利店：中景，跟拍，灯光亮了\n女人抬头看：特写，她笑了", "女主走路姿势：优雅一点，你懂的", "女的配音：温柔一点，你选个好听的吧",
		"女主第一次出场：回眸一笑，惊艳了", "男女对话：你先写一版吧", "女主表现：自然一点吧",
	} {
		for _, l := range GivenLines(q) {
			if strings.HasPrefix(l.By, "男") || strings.HasPrefix(l.By, "女") {
				t.Errorf("%q: %q says %q", q, l.By, l.Words)
			}
		}
	}
	for q, not := range map[string]string{
		"男孩看向妈妈，妈妈说：“吃饭了，快去洗手”\n男孩说：“我马上就来”": "男", "女主转过身，男主说：“别走”": "女", "女主打开门，外卖员说：“你的外卖到了”": "女",
		"女主拿出口红，旁白说：“一抹就显白”": "女", "男主听见女主说：“我怀孕了”": "男", "女主的妈妈说：“你早点回来”": "女", "男主打开信封，里面写着：“我走了，别找我”": "男",
	} {
		for _, l := range GivenLines(q) {
			if strings.HasPrefix(l.By, not) && !strings.Contains(l.Words, "马上就来") {
				t.Errorf("%q: %q says %q", q, l.By, l.Words)
			}
		}
	}
	got := GivenLines("女冷笑一声，一杯酒泼向男的然后说：你还来真的\n男：你干什么\n女啪一个耳光，说，这是你欠我的\n以上是台词")
	if len(got) != 3 || got[0].By != "女" || got[0].Words != "你还来真的" {
		t.Errorf("%q", got)
	}
}

func TestMusicThatIsNotKept(t *testing.T) {
	for q, want := range map[string]bool{"音乐不要原来的": false, "音乐不要跟原片一样": false, "音乐要比原来的更欢快": false, "音乐换成跟原来不一样的": false, "音乐节奏不要变化太快": false, "音乐不能不改": false, "音乐和原来一样吗": false, "歌手要跟原片一样": false, "唱歌的动作照原片": false,
		"音乐舞步节奏按原样不能有任何修改和变化": true, "音乐跟原片一样": true, "背景音乐不要改": true} {
		if got := keepsMusic(clauses(q), "编辑@视频1"); got != want {
			t.Errorf("%q: %v", q, got)
		}
	}
	if keepsMusic([]string{"音乐跟原片一样"}, "配乐用@音频1") {
		t.Error("a sound of the user's plays")
	}
	for _, q := range []string{"感觉更像假人了", "感觉要重新做", "要是表情不自然就重做"} {
		if slices.ContainsFunc(clauses(q), feelWish) {
			t.Errorf("%q is a wish", q)
		}
	}
}

func TestAnswersOnASpokenNumber(t *testing.T) {
	have := map[string]bool{"图片1": true, "图片2": true, "图片3": true, "图片12": true, "音频1": true}
	check := func(q, prompt string) (string, facePlan) {
		reply := "好。\n```plan\n" + string(Data(map[string]any{"kind": "video", "title": "店", "duration": 10, "prompt": prompt, "shots": []any{map[string]any{"scene": "后厨", "asset": "@图片2", "line": "后厨一整排灶"}, nil}})) + "\n```"
		in := JobInput{Kind: "chat", Prompt: q}
		got := (AgentMemory{}).CheckPlanSources((AgentMemory{}).SettleSpoken(reply, in), in, have, "")
		var p facePlan
		if b := planFence.FindStringSubmatch(got); b != nil {
			_ = json.Unmarshal([]byte(b[2]), &p)
		}
		return got, p
	}
	const quoted, plain = "旁白说：“后厨一整排灶（@图片2，真香）”", "镜头1：门头。\n旁白：后厨一整排灶@图片2，真香。"
	for _, prompt := range []string{quoted, plain, "旁白说：“灶@图片2@图片2”", "旁白说：“灶（@图片2）”"} {
		for _, q := range []string{"@图片2当参考素材用", "把@图片2当素材用", "@图片2 作为参考图", "图片2和图片3都当参考素材用", "当参考素材用，时长改成10秒"} {
			got, p := check(q, prompt)
			if strings.Count(p.Prompt, "图片2") != 1 || !strings.Contains(p.Prompt, "【素材补充】@图片2 作为对应镜头的画面参考") || strings.ContainsAny(p.Prompt, "（）") && !strings.Contains(p.Prompt, "（真香）") {
				t.Errorf("%q %q: %s", q, prompt, got)
			}
		}
		for _, q := range []string{spokenAsWords, "只当文字就行", "图片2只当文字", "不当素材", "不当参考素材，只当文字"} {
			got, p := check(q, prompt)
			if p.Prompt == "" || strings.Contains(got, "图片2") {
				t.Errorf("%q %q: %s", q, prompt, got)
			}
		}
	}
	if _, p := check("当参考素材用", "旁白说：“灶@图片12”，@图片1 门头"); !strings.Contains(p.Prompt, "@图片1 门头") || !strings.Contains(p.Prompt, "@图片12 作为") {
		t.Error(p.Prompt)
	}
	long := "旁白说：“灶@图片12”" + strings.Repeat("长", MaxPlanPromptChars-20)
	if _, p := check("当参考素材用", long); len([]rune(p.Prompt)) > MaxPlanPromptChars {
		t.Error("too long to send")
	}
}
