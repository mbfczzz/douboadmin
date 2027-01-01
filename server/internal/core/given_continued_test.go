package core

import (
	"strings"
	"testing"
)

const visitCopy = "学生：天黑以后能看到星星吗？\n老师：当然可以，跟我来。\n几位同学一起：我们也想看！\n\n老师：先把望远镜转到北边。\n\n回去以后把这段视频放给同桌看看。\n以上是台词，拍一条多镜头短片，30秒。"
const visitStaging = "开场是学生们排队上楼。\n镜头转到屋顶，才是之前的对白。\n最后大家挥手，画面定格。"

func TestCollectiveVoiceAndLastParagraphBelongToTheScript(t *testing.T) {
	g := ReadLines(visitCopy)
	if len(g.Lines) != 5 || g.Lines[2].By != "几位同学一起" || g.Lines[2].Words != "我们也想看！" ||
		g.Lines[4].By != "老师" || g.Lines[4].Words != "回去以后把这段视频放给同桌看看。" || !g.dialogueScript() {
		t.Fatalf("%+v", g)
	}
	text := AsGiven(visitCopy)
	for _, l := range g.Lines {
		if strings.Count(text, l.Words) != 1 {
			t.Error(l, text)
		}
	}
	for _, extra := range []string{"最后大家挥手，画面定格。", "镜头推近老师的侧脸。", "字幕不要太大", "制作一条短视频", "开场要有冲击力", "旁白保持克制", "转身离开"} {
		raw := "学生：我能跟着去吗？\n老师：好呀！\n\n" + extra + "\n以上是台词，请拍视频。"
		if heard := ReadLines(raw); strings.Contains(heard.inOne(), extra) {
			t.Error(extra, heard)
		}
	}
}
func TestStagingThatPointsBackIsNotNewDialogue(t *testing.T) {
	for _, q := range []string{visitStaging, "镜头一转，再回到上面的对话\n最后人群一起鼓掌。", "先是夜空，接着才是原来的对白。最后老师关灯。"} {
		if g := ReadLines(q); len(g.Lines) > 0 || !useEarlierLines(q) {
			t.Error(q, g)
		}
	}
	for _, q := range []string{"他说：“镜头一转，才是上面的对话。”", "再用上面的话，加上旁白：我们今晚继续。", "镜头一转，上面的对话改成这样：\n男：我来晚了。\n女：没关系。", "不要保留上面的台词"} {
		if useEarlierLines(q) {
			t.Error(q)
		}
	}
}
func TestStagedRevisionKeepsEverySpeakerInTheirOwnShot(t *testing.T) {
	g := ReadLines(visitCopy)
	p := facePlan{Kind: "video", Duration: Data(30), Prompt: "镜头1：大家喊：“最后大家挥手，画面定格。”（嘴部可见，口型同步），望向前方。\n镜头2：学生抬头。\n镜头3：老师示意。\n镜头4：几位同学点头。\n镜头5：老师转身指向北边。\n镜头6：老师收起三脚架。"}
	for i, by := range []string{"", "学生", "老师", "几位同学一起", "老师", "老师"} {
		row := planShot{Scene: "天台", OnCamera: Data(by)}
		if i == 0 {
			row.Line = "最后大家挥手，画面定格。"
		}
		p.Shots = append(p.Shots, row)
	}
	m := AgentMemory{Given: g, Draft: MemoryWork{Kind: "video", JobID: "copy", Prompt: counterScript("等我一下。")}}
	got, _, corrected := m.spoken(p, visitStaging)
	if strings.Contains(got, "“最后大家挥手") || corrected[0] != "" {
		t.Fatal(got, corrected)
	}
	bounds := shotBodies(got)
	if len(bounds) != 6 {
		t.Fatal(bounds, got)
	}
	for i, l := range g.Lines {
		b := bounds[i+1]
		if strings.Count(got, l.Words) != 1 || !strings.Contains(got[b[0]:b[1]], l.Words) || corrected[i+1] != l.Words {
			t.Fatalf("line %d lost: %s %v", i, got, corrected)
		}
	}
	m.keepLines(visitStaging, got, m.Draft.Prompt)
	if len(m.Given.Lines) != 5 {
		t.Error(m.Given)
	}
	p.Shots[2].OnCamera = Data("旁白")
	before := p.Prompt
	placePreviousDialogue(&p, g, visitStaging)
	if p.Prompt != before {
		t.Error("overrode explicit voiceover")
	}
}

func TestEarlierDialogueCanBorrowTimeButNeverBeShortened(t *testing.T) {
	m := AgentMemory{Draft: MemoryWork{JobID: "d", Kind: "video", Duration: 10}, Given: ReadLines(visitCopy)}
	raw := timedPitch(finalPitch)
	for _, q := range []string{visitStaging, "我发给你的台词呢？", "你怎么把台词弄丢了？"} {
		after := m.PacePlan(raw, JobInput{Prompt: q})
		p, _, _ := lastFilmPlan(after)
		if p.Shots[2].Time == "8-10秒" || memoryTimeline(p) != 10 || p.Shots[2].Line != finalPitch || strings.Count(p.Prompt, finalPitch) != 1 {
			t.Error(q, after)
		}
	}
	for _, q := range []string{visitStaging + "\n每个镜头时间不变", "镜头转到之前的对白，时间轴固定", "我之前给你的台词呢，其他不变"} {
		if after := m.PacePlan(raw, JobInput{Prompt: q}); after != raw {
			t.Error(q)
		}
	}
}

func TestRestoredSpeechFollowsExistingTimeLabel(t *testing.T) {
	const ask = "开头是树影，镜头切到刚才的对话，最后天暗下来。"
	g := Given{All: true, Lines: []GivenLine{{"学生", "星星亮了吗？"}, {"老师", "可以开始看了。"}}}
	p := facePlan{Prompt: "镜头1（0-4秒）：树影掠过。\n镜头2（4-7秒）：学生抬起头。\n镜头3（7-12秒）：老师伸手。"}
	for _, name := range []string{"", "学生", "老师"} {
		p.Shots = append(p.Shots, planShot{OnCamera: Data(name)})
	}
	placePreviousDialogue(&p, g, ask)
	if len(shotHeads(p.Prompt)) != 3 || !strings.Contains(p.Prompt, "镜头2（4-7秒）：学生开口说") || !strings.Contains(p.Prompt, "镜头3（7-12秒）：老师开口说") {
		t.Fatal(p.Prompt)
	}
	for i, v := range mouths(p.Prompt) {
		if v.shot != i+1 {
			t.Fatal(i, v)
		}
	}
}
