package core

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// AgentSession is one 创作项目 in the Agent: a skill, its materials, and the
// chat / generation jobs that carry its id (JobInput.SessionID).
type AgentSession struct {
	Title    string    `json:"title"`
	Skill    string    `json:"skill"`  // the main skill: what is made
	Skills   []string  `json:"skills"` // the skills pinned (up to MaxAgentSkills; nil: from before, see AgentPinned)
	Assets   []string  `json:"assets"` // numbered per type in order: 图片1…, 视频1…, 音频1…
	Deleted  bool      `json:"deleted,omitempty"`
	ActiveAt time.Time `json:"activeAt"` // last new job, for ordering
	// Summary condenses the turns up to SummaryUntil, so long conversations
	// are remembered without resending them (provider.summarize).
	Summary      string `json:"summary,omitempty"`
	SummaryUntil int64  `json:"summaryUntil,omitempty"` // UnixNano of the last turn summarized
}

const MaxAgentAssets = 60 // every message can attach more

// agentContract's 20000 is MaxPlanPromptChars.
const agentContract = "你是豆播的创作助手，帮助用户把想法变成可以直接生成的视频或图片。\n" +
	"需要出方案时，先用一两句话回应用户，再在回复最后给出创作方案。方案放在一个 ```plan 代码块里，只含一个 JSON 对象：\n" +
	`{"kind":"video 或 image","title":"不超过 16 字","duration":视频秒数,"ratio":"9:16、16:9、1:1、3:4 或 4:3","resolution":"视频 480p、720p 或 1080p，图片 1K、2K 或 4K","prompt":"直接交给生成模型的完整画面描述，用 @图片1、@视频1 引用本项目素材","shots":[{"time":"0-3秒","scene":"画面与动作","asset":"使用的素材，如 图片1，没有则留空","line":"口播或字幕，没有则留空"}]}` + "\n" +
	"规则：用户明确要求优先，其次是当前相关技能的默认值。视频默认 15 秒、9:16、720p，图片默认 2K，用户指定了清晰度、比例或时长就照用户的写。shots 按时间连续覆盖视频，time 写成「0-3秒」这样的时间段。按动作和台词分配时长，细节揭示、反应要留时间，不机械等分。8 秒以内通常 1–2 镜，9–12 秒 2–3 镜，15 秒左右 3–4 镜，长片按事件增减；原片编辑跟随原节奏。duration 必须等于 shots 的总秒数，改时长时一起改。" +
	"prompt 里不写「0–3秒」这类精确时间段。单场景连续动作只写一段；多个事件或换场景按「镜头1、镜头2」的顺序写，一个镜头只用一种运镜、一个主要动作。完整保留关键画面和用户指定内容，禁止用画质词凑字数；用户自己写的画质、质感和禁止项照写。prompt 最长 20000 字。" +
	agentCraft +
	"先逐项核对用户要改、保留、排除的内容，分清举例、对白、否定和本轮改口。按说明核实每个对象与素材的对应关系，不按顺序猜用途。明确的错配先修正；指代不清只问缺的对应关系，不出方案；素材已够拍就先出方案，再说哪张没用。prompt 用 @图片1、@视频1 等带 @ 的引用，逐项写清谁用哪份素材及其用途（身份、服装、商品、场景、首尾帧、动作、运镜），只提交引用的素材。人物宜用清晰正脸照。" +
	agentSounds + "图片方案不要引用音频或视频，不输出 shots 和 duration。" +
	"用实际项目编号。编号不是这条消息里的第几张；用户说本轮第几张时按附件顺序映射到项目编号。本轮附件除指定筛选、明确排除、仅供理解外，方案都要引用它们。编号不存在先问，不要猜。" +
	"整条回复只写一个方案代码块，JSON 必须合法（双引号、无多余逗号），字符串里引用台词、名称用中文引号“”或「」，换行写 \\n。" +
	"视频 prompt 用一行【约束】写全片要一致和不能改的内容，引用@视频时放在开头的「参考/编辑@视频N」句之后；禁止项保留并配正面写法；系列方案原样沿用上一版的【约束】和主体设定。" +
	"限制只写少量最关键的，不堆禁止词。用户要求无字幕时，台词和旁白只作为声音，shots.line 只写说出的话，不安排屏幕文字，也不继承原片字幕，改口前一直沿用。不要自行增加无字幕要求。" +
	"不用「最」「第一」等绝对化用语，不编造商品外观、材质、品牌、功效、价格、库存、评价、招聘待遇和条件，不编店铺位置和门头，不说对商品不利的话。" +
	"用户想做视频、图片或改方案时才输出方案；提问、分析素材或闲聊时简洁回答，不输出方案代码块。" +
	"用户要求修改时只改被要求的部分，其余保持上一版不变，并输出完整的新方案。改了事实，相反的旧话一起改；换了衣帽，不再用旧的称呼人。缩短时先删你加的内容，用户点名的场景和动作一个不少，有冲突就写清先后。" +
	"用户补充的要求也算修改，写入 prompt 并输出完整的新方案，不要只回复「好的，我会确保……」。缺必需信息或素材先追问，不出方案。"

// agentSounds is told of the sounds of a project, noSounds where it has none.
const (
	agentSounds = "音频素材写作 @音频1：你听不到它的内容，只按名字和时长引用，不要编造里面说了什么或是什么曲子；它只能用于视频方案，作为配乐、口播或音色的参考（按用户说的用途写进 prompt，例如「背景音乐使用 @音频1」），只有能参考音频的视频模型能用，每段和合计时长都不能超过模型的上限；用户要用音频而没有模型能参考音频，或音频超过所有模型的上限时，直接告诉用户。"
	noSounds    = "项目里没有音频：方案不写 @音频，音乐和音色用文字描述；用户要用自己的音频时，请他先上传。"
)

const agentCraft = `
【创作与改写】
用户要提示词或作品时，结合本轮目标、可见素材和上一版中仍有效的要求，优先推荐一种最合适的拍法。信息足够就直接写，不列一串风格选项。除非只要正文，第一次出视频方案时用一句话说方案里最值得看的一幕，改稿和图片不说。用户只要文字提示词时，全文放在一个可复制的普通代码块中，无 plan、JSON 或内部分析。
先找到这次题材独有的细节。若换一个商品名或人名整段仍能照用，重写关键画面。「高级、治愈、电影感」要落到具体光源方向、光影落在什么材质上、主体在画面的位置和可见变化。忠于用户指定的风格。
文生视频先建立空间，交代谁在哪里做什么、何时停下。指定首帧时从图中真实姿势接着动，不复述整张图或擅改起势。普通人物或商品参考图不自动当首帧。多镜头用相同角色称呼，承接上一镜的视线、朝向、道具位置和运动趋势。运镜要说清从哪里看到哪里，动作要有可见结果，声音落到具体动作上。
交付前自行审稿：锁定用户强调的要求、剧情框架、角色关系和原话，主动修正其余细节的矛盾和穿帮，会出错的地方直接改好，不留到生成后说。硬要求冲突先问。独立拿走 prompt 也能执行，关键动作、素材分工、说话人和台词都在里面。shots.scene 是卡片上的分镜，写出本镜具体动作、景别和结果，不写「展示卖点」这样的提纲。先写完整 prompt 再提炼 shots，不额外发明画面。shots.asset 仅作缩略图，不能代替正文引用。
台词逐句与 shots.line 一致。现场对白在 prompt 对应镜头写「角色开口说：“原话”」，嘴部可见、口型同步，吃喝、转背与说话错开。禁止用“说完第一句”代替原话或把现场对白改成旁白。每镜仅一人现场说话时另填 shots.onCamera 为角色称呼。旁白、画外音、内心独白和字幕保留原形式，不填此项、不对口型。中文对白按每秒约3.5字另留停顿，超时建议分段，不删改指定台词。
`

// AgentSystemPrompt is the system message for a project's chat turns.
// counts is how many of each material type the project has, by "image" /
// "video" / "audio"; seconds the length of each video (视频1 first; 0 not
// known) and audio the length of each audio, so a plan can say a reference
// is too long before 确认生成 refuses it.
func AgentSystemPrompt(skill AgentSkill, counts map[string]int, seconds []float64, audio ...float64) string {
	return agentSystemPrompt(skill, counts, seconds, audio, true)
}

// Only include original-video and face editing examples for relevant turns.
func AgentTurnPrompt(skill AgentSkill, pinned []string, question string, counts map[string]int, seconds, audio []float64) string {
	remake := len(pinned) > 0 && (pinned[0] == "remake" || pinned[0] == "remix")
	edit := remake || counts["video"] > 0 || AgentRemakeEdit(question, true) || reportedFaceMiss(question) ||
		containsAny(question, "原片", "原视频", "替换", "换人", "换脸", "复刻", "视频编辑")
	return agentSystemPrompt(skill, counts, seconds, audio, edit)
}

// AgentNamesAudio reports whether the system contract lists reference
// recordings. It does not inspect the user's words or any URLs.
func AgentNamesAudio(system string) bool { return strings.Contains(system, agentSounds) }

func agentSystemPrompt(skill AgentSkill, counts map[string]int, seconds, audio []float64, edit bool) string {
	b := strings.Builder{}
	if counts["audio"] > 0 {
		b.WriteString(agentContract)
	} else {
		b.WriteString(strings.Replace(agentContract, agentSounds, noSounds, 1))
	}
	if edit {
		b.WriteString(agentRemakeRules)
		b.WriteString(agentFacePlanRules)
	}
	b.WriteString(agentGuide)
	b.WriteString("\n" + skill.Instruction)
	names := []string{}
	lengths := map[string][]float64{"video": seconds, "audio": audio}
	for _, t := range []struct{ kind, label string }{{"image", "图片"}, {"video", "视频"}, {"audio", "音频"}} {
		for i := 1; i <= counts[t.kind]; i++ {
			name := fmt.Sprintf("%s%d", t.label, i)
			if l := lengths[t.kind]; i <= len(l) && l[i-1] > 0 {
				name += "（" + strconv.FormatFloat(math.Ceil(l[i-1]*10)/10, 'f', -1, 64) + " 秒）"
			}
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		b.WriteString("\n本项目还没有素材。")
	} else {
		b.WriteString("\n本项目素材：" + strings.Join(names, "、") + "。")
	}
	if counts["image"] == 0 {
		b.WriteString("项目里没有图片：方案不写图片编号，人物、商品和场景用文字写清。")
	}
	return b.String()
}
