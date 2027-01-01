package core

import "strings"

// AgentDirectorGuide is what the Agent's loop (package director) is told besides its
// own guide: how the app works, what a turn without a plan ends with, and the
// skill that the user has chosen. post: what the app has on its videos.
func AgentDirectorGuide(skill AgentSkill, post *PostTools) string {
	guide := agentGuide
	if post != nil {
		guide = strings.Replace(guide, AgentToolPages, "", 1) + post.Guide()
	}
	guide += waysTold + byTools.Replace(AgentTakeText+AgentNext(true)) + "选项是用户点一下就发出去的一句话，带不了文件：不写「照片已上传」这类，要他发文件就写「上传…」。"
	if skill.ID != "" && skill.ID != "general" && skill.Instruction != "" {
		guide += "\n【用户选的技能：" + skill.Name + "】按它的拍法来想；里面说到的方案格式、方案代码块和 prompt 写法不适用，一律用工具交方案（延长已有的视频用 hand_over 的 next_part），发布文案写在 reply 里。技能写了默认的比例、时长、清晰度就用它的，先于工具说明里的默认值。用户这次的要求和技能不一致时，以用户为准。\n" + skill.Instruction
	}
	return guide
}

// waysTold are the modes on a card that changes an original, for a user who asks.
const waysTold = "\n- 在原片上换人、改画面的卡片有三种方式，系统先选好最合适的，也能自己切换：复刻模式只换人物、商品或道具，动作、时长、画幅都跟原片，要带参考图，生成慢，十几到四十分钟；" +
	"参考模式照着原片重新拍，能换台词和声音、改时长和横竖屏，细节不会逐帧一样；编辑模式直接在原片上改，声音、时长和画幅都跟原片。结果不满意时，换一种方式再试。"

// byTools says of a plan handed over by a tool what the old way's texts say of
// one written in a block.
var byTools = strings.NewReplacer(
	"出创作方案时不另放代码块。", "交方案时也一样：他还要标题、文案，就写在 reply 里。",
	"没有输出方案代码块的回复，", "没有交方案、直接用文字回答的，",
	"出了方案代码块的回复不写这一行。", "交了方案的，reply 里不写这一行。",
)

// PickedSubjects are the people of an original and their pictures as the app's
// own list writes them into the message, by name; nil for one typed by hand.
func PickedSubjects(message string) map[string]string {
	picked := map[string]string{}
	for _, m := range selectedSubjects(message) {
		if m[1] == "人物" {
			picked[portraitRole(m[2])] = m[3]
		}
	}
	if len(picked) == 0 {
		return nil
	}
	return picked
}

// Stay has these stand among what stays of the original, whatever words they are in.
func (e *EditInstructions) Stay(things []string) { e.stays = things }

// StyleEach has each of the people replaced look otherwise than their picture
// in what is said of them ("保留原片发型", "穿红色唐装", "" for nothing), in the
// product's own words for it.
func (e *EditInstructions) StyleEach(styles []string) {
	all := []string{}
	for i, p := range e.people {
		if i < len(styles) && styles[i] != "" {
			all = append(all, p.Role+styles[i])
		}
	}
	if len(all) > 0 {
		e.castStyle = castStyleStart + strings.Join(all, "，") + castStyleEnd
	}
}

// RunsLonger is the prompt of a swap that is to run longer than its original,
// told how to fill that time (it is not taken without, see CheckSwapDuration).
func RunsLonger(prompt string) string {
	const row = "\n【动作】"
	from := strings.Index(prompt, row)
	if from < 0 || strings.Contains(prompt, slower) {
		return prompt
	}
	end := len(prompt)
	if next := strings.Index(prompt[from+len(row):], "\n"); next >= 0 {
		end = from + len(row) + next
	}
	return prompt[:end] + slower + prompt[end:]
}

// WayMade is the mode (recast, edit or ref) that a video of an original was made
// in, "" for one that was made of none.
func WayMade(in JobInput) string {
	switch {
	case in.Kind != "video" || in.Uploaded() || in.Reworked():
		return ""
	case in.RecastMode != "":
		return RecastWay
	case NormalizeGenerationMode(in.Mode) == VideoEdit:
		return "edit"
	case strings.Contains(in.Prompt, subjectPriority+"将@视频"): // a new film has a row on its people too
		return "ref"
	}
	return ""
}

// BansCaptions: these words of a plan are read as a wish for no captions at all.
func BansCaptions(text string) bool { return captionsIn(text) < 0 }

// NamesSound: a wish names something to be heard (音乐, 台词, 配音).
func NamesSound(text string) bool { return soundNote(text) }
