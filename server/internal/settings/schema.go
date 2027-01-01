// Package settings stores operator-managed integration credentials separately from public business rules.
package settings

import "doubo/server/internal/wecom"

type Field struct {
	Key     string   `json:"key"`
	Label   string   `json:"label"`
	Kind    string   `json:"kind"`
	Hint    string   `json:"hint,omitempty"`
	Default string   `json:"-"`
	Options []Option `json:"options,omitempty"`
	Columns []Column `json:"columns,omitempty"`
	Limit   int      `json:"limit,omitempty"`
}

type Column struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Max     int    `json:"max"`
	Pattern string `json:"pattern,omitempty"`
	Scale   int    `json:"scale,omitempty"`
}
type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}
type Group struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Hint   string  `json:"hint"`
	Fields []Field `json:"fields"`
}

var definitions = []Group{
	{ID: "wechat", Name: "微信登录", Hint: "AppID 必须与小程序项目一致。更换小程序时需同时填写对应的 AppSecret，并重新编译小程序。", Fields: []Field{
		{Key: "WECHAT_APP_ID", Label: "小程序 AppID", Kind: "text"},
		{Key: "WECHAT_APP_SECRET", Label: "小程序密钥 AppSecret", Kind: "secret"},
	}},
	{ID: "relay", Name: "视频站点配置", Hint: "填写当前模型服务的地址和密钥。更换供应商前应先完成在途生成任务。", Fields: []Field{
		{Key: "RELAY_BASE_URL", Label: "API 基础地址", Kind: "url", Default: "https://relay.tcmzhan.com", Hint: "例如 https://relay.tcmzhan.com，不追加 /v1/models。"},
		{Key: "RELAY_API_KEY", Label: "API Key", Kind: "secret"},
	}},
	{ID: "sms", Name: "短信验证码", Hint: "小程序用户注册时验证手机号，使用阿里云短信服务。模板须包含 ${code} 变量；RAM 账号需授予短信发送权限。保存后重启服务生效。", Fields: []Field{
		{Key: "SMS_VERIFICATION_ENABLED", Label: "开启短信验证", Kind: "bool", Hint: "关闭后仅填写姓名和手机号，不发送或校验验证码；开启后必须完成短信验证。保存后重启服务生效。"},
		{Key: "SMS_ACCESS_KEY_ID", Label: "AccessKey ID", Kind: "secret"},
		{Key: "SMS_ACCESS_KEY_SECRET", Label: "AccessKey Secret", Kind: "secret"},
		{Key: "SMS_SIGN_NAME", Label: "短信签名", Kind: "text", Hint: "与阿里云短信控制台审核通过的签名一致。"},
		{Key: "SMS_TEMPLATE_CODE", Label: "验证码模板 CODE", Kind: "text", Hint: "例如 SMS_123456789。"},
	}},
	{ID: "oss", Name: "阿里云 OSS", Hint: "API 和 Worker 需使用同一个存储配置。更换地域或存储桶前，需要迁移已有媒体文件。", Fields: []Field{
		{Key: "OSS_REGION", Label: "地域 Region", Kind: "text", Hint: "填写 cn-shanghai 这样的地域 ID，不填写 oss-cn-shanghai.aliyuncs.com 或 HTTPS 地址。"},
		{Key: "OSS_BUCKET", Label: "存储桶 Bucket", Kind: "text"},
		{Key: "OSS_ACCESS_KEY_ID", Label: "AccessKey ID", Kind: "secret"},
		{Key: "OSS_ACCESS_KEY_SECRET", Label: "AccessKey Secret", Kind: "secret"},
		{Key: "OSS_CDN_DOMAIN", Label: "CDN 加速域名", Kind: "text", Hint: "选填。正式环境 cdn.mbygkj.com，测试环境 test.cdn.mbygkj.com，不带 https://。该域名须在阿里云 CDN 开启「OSS 私有 Bucket 回源」和「URL 鉴权 A 方式（有效时长 3600 秒）」。填写前先在微信公众平台把该域名加入 downloadFile 合法域名，否则小程序（包括线上旧版）保存到相册会失败。填写后作品、素材、缩略图和封面从 CDN 加载；给模型和内容审核的链接仍直连 OSS。留空则全部直连 OSS。保存后重启服务生效。"},
		{Key: "OSS_CDN_AUTH_KEY", Label: "CDN URL 鉴权主 KEY", Kind: "secret", Hint: "与 CDN「访问控制 → URL 鉴权」的主 KEY 一致，和 CDN 加速域名同时填写。"},
	}},
	{ID: "virtual", Name: "微信虚拟支付", Hint: "管理支付接入及积分商品；暂停新充值可关闭虚拟支付通道，保存后重启服务。商品 ID 和单价须与微信后台已发布商品一致。", Fields: []Field{
		{Key: "PAYMENT_CHANNEL", Label: "支付通道", Kind: "select", Default: "wechat_jsapi", Options: []Option{{"wechat_virtual", "微信虚拟支付"}, {"wechat_jsapi", "普通微信支付（凭证由服务器配置）"}}},
		{Key: "WECHAT_VIRTUAL_ENABLED", Label: "加载虚拟支付通道", Kind: "bool", Default: "false"},
		{Key: "WECHAT_VIRTUAL_ENV", Label: "微信支付环境", Kind: "select", Default: "1", Options: []Option{{"0", "现网（真实付款）"}, {"1", "沙箱"}}},
		{Key: "WECHAT_VIRTUAL_OFFER_ID", Label: "支付应用 OfferID", Kind: "text"},
		{Key: "WECHAT_VIRTUAL_APP_KEY", Label: "现网 AppKey", Kind: "secret"},
		{Key: "WECHAT_VIRTUAL_SANDBOX_APP_KEY", Label: "沙箱 AppKey", Kind: "secret", Hint: "生产环境必须清空。"},
		{Key: "WECHAT_VIRTUAL_TOKEN", Label: "消息推送 Token", Kind: "secret"},
		{Key: "WECHAT_VIRTUAL_ENCODING_AES_KEY", Label: "消息加密 EncodingAESKey", Kind: "secret", Hint: "43位，与微信后台消息推送配置一致，使用安全模式。"},
		{Key: "WECHAT_VIRTUAL_PRODUCTS", Label: "积分套餐", Kind: "products", Default: "[]", Limit: 100, Columns: []Column{
			{Key: "id", Label: "商品 ID", Max: 128},
			{Key: "name", Label: "套餐名称", Max: 80},
			{Key: "amountFen", Label: "售价（元）", Max: 12, Pattern: `[0-9]+(\.[0-9]{1,2})?`, Scale: 100},
			{Key: "pointsUnits", Label: "到账积分", Max: 18, Pattern: `[0-9]+(\.[0-9]{1,2})?`, Scale: 100},
		}},
		{Key: "WECHAT_VIRTUAL_CUSTOM_PRODUCT_ID", Label: "自定义金额基础商品", Kind: "product", Hint: "留空只开放套餐购买；选择后按商品单价换算购买份数。"},
		{Key: "WECHAT_VIRTUAL_IOS_ALLOWED", Label: "允许 iPhone 充值", Kind: "bool", Default: "false", Hint: "微信后台开通 IAP 并验收后启用。"},
	}},
	{ID: "hot", Name: "第三方资源配置", Hint: "热门视频搜索、视频详情与分享链接解析等资源服务，使用 TikHub 接口。可设置接口地址、API Key、视频来源、关键词与缓存时长。保存后重启 API 和 Worker 生效。", Fields: []Field{
		{Key: "TIKHUB_BASE_URL", Label: "TikHub API 地址", Kind: "url", Default: "https://api.tikhub.io"},
		{Key: "TIKHUB_API_KEY", Label: "TikHub API Key", Kind: "secret"},
		{Key: "HOT_FEED_SOURCE", Label: "创作页视频来源", Kind: "select", Default: "search", Options: []Option{{"billboard", "抖音视频热榜（按标签筛选，「热门」为整个榜单）"}, {"search", "关键词搜索"}}, Hint: "保存后重启服务生效。"},
		{Key: "HOT_FEED_KEYWORDS", Label: "创作页关键词", Kind: "text", Default: DefaultFeedKeywords, Hint: "创作页视频流的标签，按顺序显示，第一个默认选中；视频来源为热榜时按标签筛选近 7 天视频热榜（「热门」为整个榜单）；为关键词搜索时按标签搜索抖音视频。用逗号或顿号分隔，最多 12 个、每个不超过 20 字。保存后重启服务生效。"},
		{Key: "HOT_CACHE_FEED_MINUTES", Label: "创作页视频流缓存（分钟）", Kind: "text", Default: "1440", Hint: "所有人共用的创作页视频，到期前 1 分钟后台自动刷新。5–1440，保存后重启服务生效。"},
		{Key: "HOT_CACHE_SEARCH_MINUTES", Label: "搜索结果缓存（分钟）", Kind: "text", Default: "5", Hint: "同一关键词、排序和页码在这段时间内不再请求 TikHub。1–1440，保存后重启服务生效。"},
		{Key: "HOT_CACHE_WORDS_MINUTES", Label: "热门搜索词缓存（分钟）", Kind: "text", Default: "10", Hint: "热门视频页的抖音热词。1–1440，保存后重启服务生效。"},
		{Key: "HOT_CACHE_VIDEO_MINUTES", Label: "视频详情与链接解析缓存（分钟）", Kind: "text", Default: "30", Hint: "视频详情页和粘贴链接读取的视频；播放地址会过期，建议不超过 120。导入素材和一键复刻取原视频时总是实时读取。1–720，保存后重启服务生效。"},
	}},
	{ID: "vision", Name: "视频理解", Hint: "一键复刻用它看懂原视频（钩子、分镜、卖点）。默认火山方舟豆包视觉模型，也可填写兼容 OpenAI 接口并支持视频输入的服务。未填写 API Key 时复刻只参考视频文案。保存后重启服务生效。", Fields: []Field{
		{Key: "VISION_BASE_URL", Label: "API 基础地址", Kind: "url", Default: "https://ark.cn-beijing.volces.com/api/v3"},
		{Key: "VISION_API_KEY", Label: "API Key", Kind: "secret"},
		{Key: "VISION_MODEL", Label: "模型 ID", Kind: "text", Default: "doubao-seed-2-1-lite-260915", Hint: "须填支持视频理解的豆包 Seed 模型或 ep- 接入点；不能填 Seedance / Seedream / multi- 生成接入点。未开通或无权限时自动改用「对话模型」里的豆包。"},
		{Key: "SWAP_FACE_COVER", Label: "换人时遮住原片五官", Kind: "select", Default: "off", Options: []Option{{"off", "关闭"}, {"ref", "只用于参考模式"}, {"all", "参考模式和编辑模式"}}, Hint: "针对「衣服换了、脸没换」：提交前由本站服务器处理一份副本再发给模型，用户的原视频不变。把要换掉的人的脸虚化，看不出长相，留住眼神和口型；去掉原片开头一闪而过的封面图；把人物照的发型写进提示词，并自动裁一张大头照一起给模型。遮谁由视频理解看截图认，遮完再看一遍有没有漏的，费用由平台承担（一条不到 2 分钱）。Agent、一键复刻和用户在创作里自己写的「把女主换成图片1的人」都适用，其他人不动。找不到脸、认不出人或处理失败时照原来的方式提交。不用于原片复刻和火山方舟官方模型。保存后重启服务生效。"},
	}},
	{ID: "chat", Name: "对话模型", Hint: "创作助手（Agent）和「AI写剧本」直接调用 DeepSeek、豆包（火山方舟）。填写的每个模型会出现在「模型管理」里，按输入、输出 token 计费，单价在模型的生成能力里设置。保存后重启服务生效。", Fields: []Field{
		{Key: "CHAT_DEEPSEEK_BASE_URL", Label: "DeepSeek API 地址", Kind: "url", Default: "https://api.deepseek.com"},
		{Key: "CHAT_DEEPSEEK_API_KEY", Label: "DeepSeek API Key", Kind: "secret"},
		{Key: "CHAT_DEEPSEEK_MODELS", Label: "DeepSeek 模型", Kind: "text", Default: DefaultDeepSeekModels, Hint: "模型 ID，多个用逗号分隔，例如 deepseek-flash、deepseek-v4-pro。deepseek-flash 能识别图片，deepseek-v4-pro 不能。"},
		{Key: "CHAT_ARK_BASE_URL", Label: "火山方舟 API 地址", Kind: "url", Default: "https://ark.cn-beijing.volces.com/api/v3"},
		{Key: "CHAT_ARK_API_KEY", Label: "火山方舟 API Key", Kind: "secret", Hint: "留空时使用「视频理解」的 API Key。"},
		{Key: "CHAT_ARK_MODELS", Label: "豆包模型", Kind: "text", Default: DefaultArkChatModels, Hint: "只能填豆包 Seed 对话模型 ID 或 ep- 接入点，多个用逗号分隔；不能填 Seedance / Seedream / multi- 生成接入点。"},
		{Key: "AGENT_DIRECTOR", Label: "新版智能体", Kind: "select", Default: "off", Options: []Option{{"off", "关闭"}, {"some", "只对下面填写的用户开启"}, {"all", "对所有人开启"}}, Hint: "由模型自己理解需求、交方案，服务器只核对台词原文、时长和素材编号，不对就让模型自己改。关闭时和以前完全一样。只用于新版小程序的 Agent 对话；连续剧第 2 段起和成片后期仍走原来的流程。保存后重启服务生效。"},
		{Key: "AGENT_DIRECTOR_USERS", Label: "开启新版智能体的用户", Kind: "text", Hint: "选「只对下面填写的用户开启」时生效，填用户登录的手机号或用户 ID，多个用逗号分隔。保存后重启服务生效。"},
		{Key: "AGENT_DIRECTOR_THINK", Label: "新版智能体先思考再回答", Kind: "select", Default: "low", Options: []Option{{"off", "不思考，最快"}, {"low", "简单思考"}, {"high", "深入思考，最慢"}}, Hint: "想得越多理解越准，回复也越慢；思考的字数按输出计费，计入用户这次对话的积分。豆包填的是 ep- 接入点时，以方舟控制台的设置为准，这里不起作用。保存后重启服务生效。"},
		{Key: "AGENT_DIRECTOR_READ", Label: "新版智能体交稿前通读一遍", Kind: "select", Default: "on", Options: []Option{{"on", "通读"}, {"off", "不通读，更快"}}, Hint: "方案写好后，让模型对着用户的话自己再看一遍，改掉漏做的要求和前后打架的地方。每次出方案多等几秒、多用一点积分；只改时长、比例、标题时不通读。保存后重启服务生效。"},
	}},
	{ID: "seedance", Name: "火山方舟官方生成", Hint: "模型管理里固定的 Seedance 2.0 / 2.0 Fast / 2.0 Mini / 2.5 / 2.5 Flash 视频模型和 Seedream 5.5 图片模型直接调用火山方舟官方接口，均为后付费：提交时按最高额预扣，完成后按实际用量结算（视频按视频 token，图片按生成张数、每张参考图另计），默认官方价（1 元 = 10 积分），不随中转站同步变化。只用于创作提交的任务；需单独填写火山方舟 API Key（方舟控制台需开通对应模型）。保存后重启服务生效。", Fields: []Field{
		{Key: "ARK_VIDEO_BASE_URL", Label: "API 地址", Kind: "url", Default: "https://ark.cn-beijing.volces.com/api/v3"},
		{Key: "ARK_VIDEO_API_KEY", Label: "火山方舟 API Key", Kind: "secret", Hint: "独立于「对话模型」「视频理解」的 Key。"},
	}},
	{ID: "speech", Name: "火山语音识别", Hint: "AI混剪的「语音转文字」用录音文件识别2.0；Agent「按住说话」另用流式语音识别2.0。两项使用同一个豆包语音 API Key，但需分别在「开通管理」开通；Key 与火山方舟不同。混剪识别需要 OSS，按住说话只返回文字且不保存录音。留空则两项都不提供，保存后重启服务生效。", Fields: []Field{
		{Key: "SPEECH_API_KEY", Label: "API Key", Kind: "secret"},
		{Key: "SPEECH_RESOURCE_ID", Label: "资源 ID", Kind: "text", Default: "volc.seedasr.auc", Hint: "录音文件识别 2.0 标准版为 volc.seedasr.auc；1.0 为 volc.bigasr.auc。"},
		{Key: "SPEECH_VOICE_INPUT", Label: "Agent 按住说话", Kind: "select", Default: "off", Options: []Option{{"on", "开启"}, {"off", "关闭"}}, Hint: "小程序 Agent 输入框的语音输入，用同一个 Key 调「流式语音识别2.0」（小时版 volc.seedasr.sauc.duration）。需先在开通管理里开通流式语音识别2.0，再选开启；关闭时按钮不显示。录音只用于转文字，不保存。保存后重启服务生效。"},
	}},
	{ID: "notifications", Name: "完成订阅通知", Hint: "需先配置微信登录，并在微信后台取得订阅消息模板。", Fields: []Field{
		{Key: "WECHAT_COMPLETION_TEMPLATE_ID", Label: "订阅模板 ID", Kind: "text"},
		{Key: "WECHAT_COMPLETION_FIELDS", Label: "模板字段映射", Kind: "mapping", Default: "{}", Hint: "例如 thing1 对应 {{title}}；字段名以微信模板为准。", Limit: 30, Columns: []Column{
			{Key: "name", Label: "微信字段名", Max: 40, Pattern: `[A-Za-z][A-Za-z0-9_]{0,39}`},
			{Key: "content", Label: "字段内容", Max: 2000},
		}},
	}},
	{ID: "site", Name: "站点地址", Hint: "这里的地址设置不会修改 Nginx、证书或小程序代码。发布小程序前仍需配置 HTTPS 合法域名。", Fields: []Field{
		{Key: "PUBLIC_BASE_URL", Label: "公网访问地址", Kind: "url", Hint: "分享链接和企业微信通知卡片的跳转使用此地址；虚拟支付回调路径为 /api/payments/virtual/notify。"},
		{Key: "WEB_ORIGIN", Label: "允许的后台来源", Kind: "origins", Default: "http://localhost:5174,http://127.0.0.1:5174", Hint: "包含协议和端口，多个地址用英文逗号分隔；清空后仅允许同源访问。"},
	}},
	{ID: "alerts", Name: "企业微信通知", Hint: "算力余额、生成报错、开通申请、充值到账和运行告警发到一个企业微信群：在群里添加机器人，把它的 Webhook 地址填到这里。同类报错会合并，余额只在跨过提醒线、严重线和恢复时通知。保存后约 1 分钟内生效，无需重启。填写了「公网访问地址」时以卡片发送，点卡片打开后台对应页面。发送记录在「运行监控 → 企业微信通知」。", Fields: []Field{
		{Key: "ALERT_WEBHOOK_URL", Label: "群机器人 Webhook 地址", Kind: "secret", Hint: "形如 https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=…；留空则不发送。"},
		{Key: "ALERT_BALANCE_WARN", Label: "算力余额提醒线（积分）", Kind: "text", Default: wecom.DefaultBalanceWarn, Hint: "中转站余额低于此值时提醒；填 0 关闭。"},
		{Key: "ALERT_BALANCE_CRITICAL", Label: "算力余额严重线（积分）", Kind: "text", Default: wecom.DefaultBalanceCritical, Hint: "低于此值时按严重通知；填 0 关闭。"},
		{Key: "ALERT_BALANCE_REMIND_HOURS", Label: "余额偏低时重复提醒间隔（小时）", Kind: "text", Default: wecom.DefaultRemindHours, Hint: "1–168。余额一直偏低时，每隔这么久再提醒一次。"},
		{Key: "ALERT_FAILURES", Label: "通知生成报错", Kind: "bool", Default: "true", Hint: "图片、视频、Agent 等生成失败时通知，含用户姓名、手机号、模型、时间和原因。"},
		{Key: "ALERT_USER_FAILURES", Label: "也通知用户原因的报错", Kind: "bool", Default: "false", Hint: "内容未通过审核、用户主动停止、上传的素材不符合要求等，默认不通知。"},
		{Key: "ALERT_FAILURE_WINDOW_MINUTES", Label: "同类报错合并时长（分钟）", Kind: "text", Default: wecom.DefaultWindowMinutes, Hint: "1–1440。同一模型的同一种报错，第一次立即通知，之后这段时间内合并成一条汇总。"},
		{Key: "ALERT_REGISTRATIONS", Label: "通知开通申请", Kind: "bool", Default: "true", Hint: "用户扫码登记或普通注册、等待审核开通时通知，含姓名、手机号、申请身份、服务商和登记时间。"},
		{Key: "ALERT_PAYMENTS", Label: "通知充值到账", Kind: "bool", Default: "true", Hint: "用户充值支付成功时通知，含金额、到账积分、支付方式和订单号。"},
		{Key: "ALERT_MASK_PHONE", Label: "手机号打码", Kind: "bool", Default: "false", Hint: "开启后显示为 138****5678。"},
		{Key: "ALERT_MENTION_LEVEL", Label: "哪些通知 @ 人", Kind: "select", Default: "critical", Options: []Option{{"critical", "仅严重通知（余额低于严重线、中转站额度不足、运行告警）"}, {"warn", "严重和提醒（另含余额低于提醒线、生成报错及汇总、开通申请）"}, {"all", "全部通知（另含余额恢复、充值到账）"}}},
		{Key: "ALERT_MENTION_USERS", Label: "@ 的企业微信账号", Kind: "text", Hint: "选填，填成员的企业微信账号（UserID，在通讯录成员详情里查看）；填「所有人」则 @ 全群。多个用逗号分隔。"},
		{Key: "ALERT_MENTION_MOBILES", Label: "@ 的手机号", Kind: "text", Hint: "选填，须是群成员在企业微信绑定的手机号；多个用逗号分隔。可与账号同时填写。"},
	}},
}

func group(id string) (Group, bool) {
	for _, g := range definitions {
		if g.ID == id {
			return g, true
		}
	}
	return Group{}, false
}

func defaults(g Group) Values {
	v := Values{}
	for _, f := range g.Fields {
		v[f.Key] = f.Default
	}
	return v
}
