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
	Skill    string    `json:"skill"`
	Assets   []string  `json:"assets"` // numbered per type in order: 图片1…, 视频1…, 音频1…
	Deleted  bool      `json:"deleted,omitempty"`
	ActiveAt time.Time `json:"activeAt"` // last new job, for ordering
	// Summary condenses the turns up to SummaryUntil, so long conversations
	// are remembered without resending them (provider.summarize).
	Summary      string `json:"summary,omitempty"`
	SummaryUntil int64  `json:"summaryUntil,omitempty"` // UnixNano of the last turn summarized
}

const MaxAgentAssets = 60 // every message can attach more

// AgentSkill is what a project sets out to make. The instruction steers the
// chat model; every skill ends a reply with the same ```plan contract so the
// mini-program can show it as a card and generate from it.
type AgentSkill struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Hint        string   `json:"hint"`
	Icon        string   `json:"icon"`
	Kind        string   `json:"kind"` // what the plan generates: video or image
	Starter     string   `json:"starter"`
	Examples    []string `json:"examples"`  // what to say first, in an empty project
	FollowUps   []string `json:"followUps"` // quick revisions under the newest reply
	Instruction string   `json:"-"`
}

var AgentSkills = []AgentSkill{
	{ID: "product", Name: "商品带货视频", Hint: "上传商品图，生成带剧情的种草视频", Icon: "shop", Kind: "video",
		Starter:     "帮我做一条 15 秒的商品种草视频，突出",
		Instruction: "技能：商品带货视频。需要至少 1 张商品图，没有就先请用户上传。结构：前 3 秒用痛点或反差抓人，中段展示商品外观、使用过程和卖点，结尾给出行动引导。商品外观必须与 @图片 中一致。"},
	{ID: "store", Name: "探店视频", Hint: "门头、环境、菜品照片编排成探店短片", Icon: "location", Kind: "video",
		Starter:     "帮我做一条探店视频，店名和特色是",
		Instruction: "技能：探店视频。需要门头、环境或菜品照片，按顺序编排到镜头里（门头开场→环境→招牌菜特写→人物体验→结尾地址或优惠引导）。每个镜头尽量对应一张素材。"},
	{ID: "image", Name: "图片创作", Hint: "海报、主图、场景图，可带参考图", Icon: "image", Kind: "image",
		Starter:     "帮我做一张",
		Instruction: "技能：图片创作。方案 kind 为 image，不需要 shots 和 duration；prompt 写清主体、场景、光线、构图、风格和画面文字。有参考图时说明保留参考图中的哪些要素。"},
	{ID: "general", Name: "自由创作", Hint: "说说想法，一起策划视频或图片", Icon: "chat", Kind: "video",
		Starter:     "",
		Instruction: "技能：自由创作。根据用户想法判断做视频还是图片。"},
}

func AgentSkillByID(id string) (AgentSkill, bool) {
	for _, s := range AgentSkills {
		if s.ID == id {
			return s, true
		}
	}
	return AgentSkill{}, false
}

// agentContract's 20000 is MaxPlanPromptChars.
const agentContract = "你是豆播的创作助手，帮助用户把想法变成可以直接生成的视频或图片。\n" +
	"需要出方案时，先用一两句话回应用户，再在回复最后给出创作方案。方案放在一个 ```plan 代码块里，只含一个 JSON 对象：\n" +
	`{"kind":"video 或 image","title":"不超过 16 字","duration":视频秒数,"ratio":"9:16、16:9、1:1、3:4 或 4:3","resolution":"视频 480p、720p 或 1080p，图片 1K、2K 或 4K","prompt":"直接交给生成模型的完整画面描述，用 @图片1、@视频1 引用本项目素材","shots":[{"time":"0-3秒","scene":"画面与动作","asset":"使用的素材，如 图片1，没有则留空","line":"口播或字幕，没有则留空"}]}` + "\n" +
	"规则：视频默认 15 秒、9:16、720p，图片默认 2K，用户指定了清晰度、比例或时长就照用户的写；shots 按时间覆盖整条视频，3–6 个；duration 必须等于时间轴的总秒数（最后一段到 18 秒就写 18），改时长时 duration、shots 和 prompt 里的时间轴一起改；prompt 一般写 800 字左右，按时间顺序写清每个镜头；用户要求更长、更细时按要求写，视频和图片方案的 prompt 都最长 20000 字。" +
	"要用到本项目素材时（例如以用户的照片为人物、以商品图为商品），prompt 里必须写出 @图片1、@视频1 这样带 @ 的引用：只有被引用的素材会交给生成模型，没写就等于没给参考图。" +
	"音频素材写作 @音频1：你听不到它的内容，只按名字和时长引用，不要编造里面说了什么或是什么曲子；它只能用于视频方案，作为配乐、口播或音色的参考（按用户说的用途写进 prompt，例如「背景音乐使用 @音频1」），只有能参考音频的视频模型能用，每段和合计时长都不能超过模型的上限；用户要用音频而没有模型能参考音频，或音频超过所有模型的上限时，直接告诉用户。图片方案不要引用音频。" +
	"素材编号是它在本项目里的编号（看附带素材的说明和本项目素材列表），不是这条消息里的第几张；用户这条消息附带的图片、视频或音频，除非用户说不用，方案都要引用它们（音频按用户说的用途引用，只用于视频方案）。用户说的编号在本项目里不存在时，先问清楚是哪一个，不要猜。" +
	"整条回复只写一个方案代码块，JSON 必须合法（双引号、无注释、无多余逗号）；JSON 的字符串里引用台词、名称时用中文引号“”或「」，不要用英文双引号 \"，换行写 \\n。" +
	"只有用户想要做视频或图片、或要求修改方案时才输出方案；用户只是提问、请你分析素材或闲聊时，直接简洁回答，不输出方案代码块。" +
	"用户要求修改时只改被要求的部分，其余保持上一版不变，并输出完整的新方案。" +
	"已有方案后，用户补充的要求（例如不要字幕、不要水印、口播发音准确、人物保持一致）也算修改：把要求写进新方案的 prompt，输出完整的新方案；不要只回复「好的，我会确保……」这类承诺，你不负责后续生成，要求只有写进方案才会生效。缺少必需信息或素材时先追问，这一轮不输出方案。不要编造素材里没有的商品外观或品牌。"

// AgentSystemPrompt is the system message for a project's chat turns.
// counts is how many of each material type the project has, by "image" /
// "video" / "audio"; seconds the length of each video (视频1 first; 0 not
// known) and audio the length of each audio, so a plan can say a reference
// is too long before 确认生成 refuses it.
func AgentSystemPrompt(skill AgentSkill, counts map[string]int, seconds []float64, audio ...float64) string {
	b := strings.Builder{}
	b.WriteString(agentContract)
	b.WriteString(agentRemakeRules)
	b.WriteString(agentFacePlanRules)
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
	return b.String()
}
