package core

import (
	"regexp"
	"strings"
)

// 视频转白模: the people of a video become plain white mannequins on a clean
// backdrop, their motion and the camera kept, to serve as a clean motion
// reference. It is an ordinary edit of the video (编辑模式) with a prompt of
// ours, made on the 创作 page's 「视频转白模」; no photo goes with it. In the
// Agent a turn that asks for it is answered in words that lead there, told
// of it only on such a turn, and is never read as swapping a person for a
// photo. A 白模 video used as the original of a swap is a swap like any other.

// WhiteModelPrompt is that edit's prompt (the mini-program's preset holds the
// same words: pages/create/white-model.ts).
const WhiteModelPrompt = "把视频中的所有人物替换成纯白色的人体模型（白模），动作和镜头保持原样。\n" +
	"【主体】每个人物都换成白模：光头，面部平整、没有五官细节，没有头发、服装花纹和配饰，全身统一的哑光白色，体型和身高比例跟随原人物。人数不变，一人对应一个白模，不增加、不减少、不合并。人物手里拿的物品换成同样形状的白色简模。\n" +
	"【场景】背景换成干净的浅灰白色无缝背景，地面只保留人物脚下柔和的接触阴影，不保留原来的环境和杂物。\n" +
	"【动作】每个白模完整继承原人物的动作、走位、节奏和停顿：肢体角度、手部动作、相互接触、前后遮挡和相对位置都与原视频一致，不改编、不简化、不新增动作。\n" +
	"【构图与运镜】镜头运动、景别、构图、人物在画面中的大小和位置与原视频一致，不加切镜，不新增特写。\n" +
	"【材质与光影】柔和均匀的影棚光，白模表面为哑光石膏质感，轮廓清晰，不过曝。\n" +
	"【声音与画面上的字】全程静音；原视频里叠加的字和水印都不保留，画面上没有字。\n" +
	"【约束】画面中只出现白模和浅色背景，不出现真人的皮肤、五官、头发和原来的服装，画面上没有字和水印。"

const whiteModel = `(?:白[模膜]|素模)`

var (
	// 转成白模, 做成白模视频, 转白模, 生成一段白模, 白模化: made into one.
	toWhite = regexp.MustCompile(`(?:转|变|换|改|替换|处理|做|弄)(?:成|为|作)[^` + clauseEnd + `]{0,8}?` + whiteModel +
		`|(?:转|变)` + whiteModel + `|(?:做|弄|生成|制作|出|来)(?:一?[个段条版])?` + whiteModel + `|` + whiteModel + `化`)
	// 不要变成白模, 不继承白模的光头: said of what a film must not show.
	notWhite = regexp.MustCompile(`(?:不要|不能|不用|不想|不可|不许|不继承|别|禁止|避免|防止|消除|去掉)[^` + clauseEnd + `]{0,10}?` + whiteModel)
	// 白模里的人换成图片1, 把白模替换为真人: one that is the original of a swap.
	fromWhite = regexp.MustCompile(whiteModel + `[^` + clauseEnd + `]{0,12}?(?:换成|换为|替换成|替换为|改成|改为|换掉)`)
	// 白模是什么, 有没有白模功能: asked about.
	whiteAbout = regexp.MustCompile(`什么是` + whiteModel + `|` + whiteModel + `(?:视频|功能)?(?:是什么|是啥|什么意思|啥意思|干嘛的|有什么用|怎么[做弄用])|(?:有没有|支持|能不能做|[能可]以?做)[^` + clauseEnd + `]{0,4}?` + whiteModel)
)

// toWhiteModel: this clause asks to turn the video's people into a 白模.
func toWhiteModel(clause string) bool {
	return toWhite.MatchString(clause) && !fromWhite.MatchString(clause) && !notWhite.MatchString(clause)
}

// WhiteModelAsk: the message asks to make a video a 白模, or what that is,
// and names no picture to swap a person for.
func WhiteModelAsk(text string) bool {
	text = instructions(unmarked(text))
	if !strings.Contains(text, "白模") && !strings.Contains(text, "白膜") && !strings.Contains(text, "素模") {
		return false
	}
	asks := false
	for _, part := range clauses(text) {
		if fromWhite.MatchString(part) {
			return false
		}
		asks = asks || toWhiteModel(part) || whiteAbout.MatchString(part) && !notWhite.MatchString(part)
	}
	return asks && len(pictureRefs(text)) == 0 && !replacesWithMaterial(text)
}

// WhiteModelGuide is what such a turn is told. page: the mini-program has
// 「视频转白模」 on its 创作 page; an older one is given the prompt to paste
// into 编辑模式.
func WhiteModelGuide(page bool) string {
	how := "打开「创作」页的「视频创作 → 编辑模式」，上传这段视频，把下面这段提示词原样粘贴进去，核对模型和积分后生成。提示词放在普通代码块里给用户，上一行单独写「白模提示词」，一字不改：\n" + WhiteModelPrompt + "\n"
	if page {
		how = "在「创作」页点「视频转白模」，上传这段视频（提示词已经写好），核对模型和积分后生成。"
	}
	return "\n【本轮视频转白模】用户提到把视频转成白模：视频里的人物换成纯白色、没有五官的人体模型，背景换成干净的浅色，动作、走位和镜头不变，常用来当干净的动作参考。" +
		"本轮只用文字回答，不出方案，不索要人物照片（转白模不需要照片）。问它是什么、有什么用时先简短回答。告诉用户怎么做：" + how +
		"按所选的编辑模型扣积分，时长跟随原片；视频要是 MP4，长度在模型支持的范围内。" +
		"做好的白模在「我的作品」里：回到这里把它和人物图一起发来，说「用这段白模视频做动作参考，把人换成图片里的人」，就能接着出换人的方案。不承诺效果，不编造价格和模型名。"
}
