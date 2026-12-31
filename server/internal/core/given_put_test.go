package core

import (
	"fmt"
	"strings"
	"testing"
)

// spokenIn is who says what in the shots of a prompt.
func spokenIn(prompt string) string {
	var out []string
	for _, m := range mouths(prompt) {
		if !m.blank {
			out = append(out, fmt.Sprintf("%d%s：%s", m.shot+1, m.by, m.words))
		}
	}
	return strings.Join(out, "|")
}

// A plan says the lines that the user gave: all of them, in their words, by
// whom they are.
func TestThePlanSaysTheGivenLines(t *testing.T) {
	const open, end = "@图片1为女主，长发，米色风衣；男人穿深色夹克。\n", "\n【约束】女主长相以@图片1为准。"
	const talk = "图一是出境人物女主，\n男:“运气能改吗？”\n女主:“能啊。”\n男:“怎么改？”\n女主:“早睡。”\n以上台词，一个字都不要改，给我出一个剧情反转的镜头"
	const right = "1男人：运气能改吗？|2女主：能啊。|3男人：怎么改？|4女主：早睡。"
	const echo = "男:“运气能改吗？”\n女主:“早睡。”\n男:“早睡？”\n女主:“对，好运气都是早睡攒下来的。”\n以上台词，一个字都不要改，出一个有反转的视频"
	const mono = "过去这一年啊，就当自己去跑了一场马拉松。跑完了，喝口水，接着走。\n这是图一出境人物的台词，不要改，第二个是配角，在旁边配合"
	const whole = "过去这一年啊，就当自己去跑了一场马拉松。"
	for _, tc := range []struct{ name, message, shots, want, also string }{
		{"as they are", talk, "镜头1：街边长椅，男人转头问：“运气能改吗？”\n镜头2：女主笑着看他，说：“能啊。”\n镜头3：男人追问：“怎么改？”\n镜头4：女主合上书，说：“早睡。”", right, ""},
		{"polished", talk, "镜头1：街边长椅，男人转头问：“运气真的能改变吗？”\n镜头2：女主笑着看他，说：“能啊。”\n镜头3：男人追问：“那到底怎么改？”\n镜头4：女主合上书，说：“早点睡觉。”", right, ""},
		{"one left out", talk, "镜头1：街边长椅，男人转头问：“运气能改吗？”\n镜头2：女主笑着看他，说：“能啊。”\n镜头3：男人愣住。\n镜头4：女主合上书，说：“早睡。”", right, "男人愣住。男人开口说：“怎么改？”（嘴部可见，口型同步）"},
		{"one only told of", talk, "镜头1：街边长椅，男人转头问出第一句。\n镜头2：女主笑着看他，说：“能啊。”\n镜头3：男人追问：“怎么改？”\n镜头4：女主合上书，说：“早睡。”", right, "男人转头问：“运气能改吗？”"},
		{"others added", talk, "镜头1：街边长椅，男人转头问：“运气能改吗？”\n镜头2：女主笑着看他，说：“能啊。”\n镜头3：男人追问：“怎么改？”\n镜头4：女主合上书，说：“早睡。”\n镜头5：女主看向镜头，说：“这几句一个字都不能改。”\n镜头6：男人笑着说：“记得关注。”",
			right, "镜头5：女主看向镜头。\n镜头6：男人笑着。"},
		{"by the other one", talk, "镜头1：街边长椅，女主转头问：“运气能改吗？”\n镜头2：男人笑着说：“能啊。”\n镜头3：女主追问：“怎么改？”\n镜头4：男人合上书，说：“早睡。”", right, ""},
		{"shared with the one beside", mono, "镜头1：跑道边，配角递来水瓶，说：“" + whole + "”\n镜头2：主角接过水，说：“跑完了，喝口水，接着走。”\n镜头3：配角笑着说：“走，我陪你。”",
			"1主角：" + whole + "|2主角：跑完了，喝口水，接着走。", "配角递来水瓶，主角说：“"},
		{"nothing of them told", strings.Replace(mono, "图一出境人物的台词，不要改，", "台词，不要改，由男主说出来，", 1), "镜头1：跑道边，女主递来水瓶，问：“还跑得动吗？”男主接过水，说：“跑得动，再来一圈。”\n镜头2：男主擦汗，说：“人生就是这样。”",
			"1男主：" + whole + "|2男主：跑完了，喝口水，接着走。", "女主递来水瓶。"},
		{"a slip of the user's put right", "人要有放下白能力，不计较才是真本事！\n这是图一人物的台词，不要改", "镜头1：她合上书，抬眼说：“人要有放下的能力，不计较才是真本事！”", "1她：人要有放下的能力，不计较才是真本事！", ""},
		{"an answer beside them", "过去这一年啊，就当自己去跑了一场马拉松。跑完了，喝口水，接着走。\n以上是主角的台词", "镜头1：跑道边，主角说：“" + whole + "”\n镜头2：主角接过水，说：“跑完了，喝口水，接着走。”\n镜头3：配角笑着说：“走，我陪你。”",
			"1主角：" + whole + "|2主角：跑完了，喝口水，接着走。|3配角：走，我陪你。", ""},
		{"an answer in the words of another line", echo, "镜头1：街边长椅，男人转头问：“运气能改吗？”\n镜头2：女主合上书，说：“早睡。”\n镜头3：男人愣住，放下手机。\n镜头4：女主点头，说：“对，好运气都是早睡攒下来的。”",
			"1男人：运气能改吗？|2女主：早睡。|3男人：早睡？|4女主：对，好运气都是早睡攒下来的。", ""},
		{"short answers told otherwise", echo, "镜头1：街边长椅，男人转头问：“运气能改吗？”\n镜头2：女主合上书，说：“早点睡。”\n镜头3：男人愣住，问：“就早睡？”\n镜头4：女主点头，说：“对，好运全是早睡攒下来的。”",
			"1男人：运气能改吗？|2女主：早睡。|3男人：早睡？|4女主：对，好运气都是早睡攒下来的。", ""},
		{"a voice over them", "旁白：这家店开了三十年。\n店主：趁热吃。\n以上是台词", "镜头1：清晨的面馆，蒸汽升起。旁白：“这家店开了三十年。”\n镜头2：店主端碗上桌，说：“趁热吃。”", "1旁白：这家店开了三十年。|2店主：趁热吃。", ""},
	} {
		got := PrepareAgentVideoPlan(dialogueCard(open+tc.shots+end), tc.message, map[string]bool{"图片1": true})
		if prompt := dialoguePlan(t, got).Prompt; spokenIn(prompt) != tc.want || !strings.Contains(prompt, tc.also) {
			t.Errorf("%s: %q\nin %s", tc.name, spokenIn(prompt), prompt)
		}
		if again := PrepareAgentVideoPlan(got, tc.message, map[string]bool{"图片1": true}); again != got {
			t.Errorf("%s: changed the second time: %s", tc.name, dialoguePlan(t, again).Prompt)
		}
	}
}

// A short cry of others is no line of the user's told once more.
func TestACryLikeALineStays(t *testing.T) {
	const prompt = "镜头1：雪地里，一名观众举着手机喊：“瞧，快看，还有这么飒的摩托车，快拍！”\n镜头2：摩托车驶过，路边观众齐声喊：“快拍快拍！”"
	if got := fitLines(prompt, "所有分镜都要口播", Given{Lines: []GivenLine{{Words: "瞧，快看，还有这么飒的摩托车，快拍"}}}); got != prompt {
		t.Error(got)
	}
}

// The rows of the card and a list of the lines go with what is said.
func TestRowsFollowTheGivenLines(t *testing.T) {
	const message = "真正的好日子是：\n敢睡，敢吃，敢笑\n日子是自己的！\n这些词一个都不要变，由男主说出来，女主只是配合！"
	visual := "@图片1为男主，@图片2为女主。\n镜头1：男主站在桌边说：“真正的好日子就是：敢睡，敢吃，敢笑。”\n镜头2：男主拍拍桌子说：“日子都是自己的！”\n镜头3：男主挂好木牌，说：“这些词一个都不能变。”女主点头。" +
		"\n【约束】全部由男主说出，台词包括“真正的好日子就是：敢睡，敢吃，敢笑。”“日子都是自己的！”“这些词一个都不能变。”；画面干净。"
	rows := []map[string]any{{"scene": "男主站在桌边", "line": "真正的好日子就是：敢睡，敢吃，敢笑。"}, {"scene": "男主拍拍桌子", "line": "日子都是自己的！"}, {"scene": "男主挂好木牌", "line": "这些词一个都不能变。"}}
	p := dialoguePlan(t, PrepareAgentVideoPlan(dialogueCard(visual, rows...), message, map[string]bool{"图片1": true, "图片2": true}))
	for i, want := range []string{"真正的好日子是：敢睡，敢吃，敢笑", "日子是自己的！", ""} {
		if p.Shots[i].Line != want || !strings.Contains(p.Prompt, want) {
			t.Errorf("row %d: %q", i+1, p.Shots[i].Line)
		}
	}
	if !strings.Contains(p.Prompt, "台词包括“真正的好日子是：敢睡，敢吃，敢笑”“日子是自己的！”；画面干净。") || !strings.Contains(p.Prompt, "镜头3：男主挂好木牌。女主点头。") {
		t.Error(p.Prompt)
	}
}
