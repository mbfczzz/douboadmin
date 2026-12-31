package core

import (
	"strings"
	"testing"
)

// "无花字" among the looks of a plan is no request to take the captions out.
func TestAPlansOwnLooksAskForNoCaptionRow(t *testing.T) {
	const looks = "【约束】画面干净，无花字、无水印，真实皮肤质感。\n镜头1：女主走进店里。"
	if captionsIn(looks) != 0 || strings.Contains(videoPrompt(looks, "节奏快一点"), noSubtitlePrefix) {
		t.Error("read as the user's wish")
	}
	in := JobInput{Kind: "video", Prompt: looks}
	if PrepareVideoPrompt(&in); in.Prompt != looks {
		t.Error("changed when sent:", in.Prompt)
	}
	if got := videoPrompt(looks, "画面不要花字"); !strings.HasPrefix(got, noSubtitlePrefix) { // the user's own words
		t.Error("their wish is lost:", got)
	}
	for text, want := range map[string]int{"全片不出现字幕": -1, "画面不出现任何文字": -1, "保留字幕": 1, "无花字": 0} {
		if got := captionsIn(text); got != want {
			t.Errorf("%s: %d, want %d", text, got, want)
		}
	}
}

func TestHowThePictureIsToBeMadeIsAWish(t *testing.T) {
	for line, want := range map[string]bool{
		"皮肤要有真实质感": true, "用iPhone原相机拍的那种感觉": true, "画面清晰": true, "画质要高清": true, "光线再柔和一点": true, "不要有AI感": true, "动作要自然连贯": true,
		"画质太差了": false, "画面质感不变": false, "色调换成冷色": false, "这个画质怎么调": false, "背景音乐质感好一点": false, "把图片1的光线改一下": false, "口播：这款面料质感特别好": false,
	} {
		if got := qualityWish(line); got != want {
			t.Errorf("%s: %v", line, got)
		}
	}
}

// One scene of the plan is asked for as a video of its own.
func TestOneSceneOfThePlan(t *testing.T) {
	m := AgentMemory{Brief: "孙大夫坐诊的宣传片，要有把脉、输液和抓药，最后是药房门头", Draft: MemoryWork{JobID: "d", Kind: "video", Duration: 45, Title: "一上午的诊室",
		Prompt: "镜头1（0-15秒）：孙大夫坐诊，给女病号把脉。\n镜头2（15-30秒）：输液大厅坐满病号，护士来回走动。\n镜头3（30-45秒）：药房抓药，称重包好。"}}
	for q, want := range map[string]bool{
		"把孙大夫给女病号把脉的视频生成出来": true, "只要输液大厅这一段": true, "药房抓药那段单独生成一条": true, "先生成第二个镜头": true, "单独做镜头3吧": true,
		"把这个视频生成出来": false, "把整条的视频生成出来": false, "第二个镜头太长了": false, "把背景换成海边的视频": false, "只要女主跳舞这一段": false,
	} {
		if got := m.wantsScene(q); got != want {
			t.Errorf("%s: %v", q, got)
		}
	}
	m.Draft.Part = 2
	if m.asksPart("只要输液大厅这一段") {
		t.Error("a part of a drama has scenes of its own")
	}
}

// What the rules of one part say of it alone does not go on to the next.
func TestARuleForOnePartEndsWithIt(t *testing.T) {
	for row, want := range map[string]string{
		"【约束】全片冷色调；本段不出现人物；人物长相不变。": "【约束】全片冷色调；人物长相不变。",
		"【约束】这一段只有环境声，不说话。":         "【约束】",
		"【约束】全片冷色调，人物长相不变。":         "【约束】全片冷色调，人物长相不变。",
	} {
		if got := ofNoPart(row); got != want {
			t.Errorf("%s: %s, want %s", row, got, want)
		}
	}
}

// A line that stands in the prompt without quotes, as its row has it, is said once.
func TestALineWithoutQuotesIsPutInThem(t *testing.T) {
	plan := facePlan{Shots: []planShot{{Line: "你还来真的。"}, {Line: "走吧，回家。"}, {Line: "嗯"}}}
	got := quotesPut(plan, "镜头1：她盯着他说完：你还来真的。\n镜头2：他说：“走吧，回家。”\n镜头3：她点头，嗯了一声。")
	if got != "镜头1：她盯着他说完：“你还来真的。”\n镜头2：他说：“走吧，回家。”\n镜头3：她点头，嗯了一声。" {
		t.Error(got)
	}
	const seen = "镜头1：桌上摆着你还来真的。"
	if got := quotesPut(plan, seen); got != seen {
		t.Error("what is seen is no line:", got)
	}
}

func TestWhatIsWornComesOff(t *testing.T) {
	for q, want := range map[string]string{
		"不要戴帽子": "帽子", "把帽子去掉": "帽子", "工人不要戴安全帽": "安全帽", "去掉她的围巾": "围巾", "女主不要戴眼镜": "眼镜", "都别戴帽子，穿白衬衫": "帽子",
		"他戴着帽子走进来": "", "帽子特别花": "", "为什么戴帽子": "", "不要把帽子去掉": "", "换一条红围巾": "",
	} {
		if got := strings.Join(thingsOff(q), "、"); got != want {
			t.Errorf("%s: %q, want %q", q, got, want)
		}
	}
	if got := withoutThings("【约束】女主穿白衬衫，头戴草编帽子，手里拿着花。", thingsOff("不要戴帽子")); got != "【约束】女主穿白衬衫，手里拿着花。" {
		t.Error(got)
	}
}
