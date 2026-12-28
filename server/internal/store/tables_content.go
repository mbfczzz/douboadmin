package store

// Catalog, generation jobs and media.
func init() {
	register(
		Table{Name: "models", Comment: "生成模型目录；id = 上游模型 id", Cols: []Col{
			{Field: "id", Kind: Key, Name: "model_id"}, c("key", Short), c("name", Short), c("kind", Key), c("icon", Text),
			c("published", Bool), c("available", Bool), c("deleted", Bool), c("sort", Int),
			c("points", Float), c("creditCost", Float), c("recentJobs", Int), c("syncedAt", Short),
			c("referenceTypes", JSON), c("resolutions", JSON), c("ratios", JSON), c("durations", JSON),
			c("qualities", JSON), c("modes", JSON), c("operations", JSON), c("resolutionByMode", JSON),
			c("referenceRules", JSON), c("paramsSchema", JSON), c("priceModifiers", JSON), c("settings", JSON),
		}},
		Table{Name: "templates", Comment: "创作模板", Cols: []Col{
			c("title", Short), c("category", Short), c("kind", Key), c("family", Key), c("model", Key),
			c("mode", Key), c("resolution", Key), c("ratio", Key), c("duration", Int), c("quality", Key),
			c("cover", Text), c("coverAssetId", Key), c("preview", Text), c("prompt", Text), c("description", Text),
			c("requiredImages", Int), c("published", Bool), c("deleted", Bool), c("sort", Int),
			c("imageSlots", JSON), c("selectableModels", JSON), c("inputHint", Text),
		}},
		Table{Name: "template_category_order", Comment: "创作模板分类标签顺序；id = global", Cols: []Col{
			c("items", JSON),
		}},
		Table{Name: "outfits", Comment: "AI试衣服装库", Cols: []Col{
			c("title", Short), c("category", Key), c("description", Text), c("imageAssetId", Key),
			c("imageKey", Text), c("imageType", Short), c("imageSize", Int),
			c("published", Bool), c("deleted", Bool), c("sort", Int), c("seedJob", Key), c("seedError", Text),
		}},
		Table{Name: "user_outfits", Comment: "用户自己的试衣服装（上传或 AI 生成）", Owner: "用户", Cols: []Col{
			c("title", Short), c("assetId", Key), c("jobId", Key), c("source", Key), c("status", Key),
			c("error", Text), c("deleted", Bool),
		}},
		Table{Name: "assets", Comment: "上传文件与生成结果文件", Owner: "上传者或任务所属用户", Cols: []Col{
			c("name", Short), c("url", Text), c("key", Text), c("type", Short), c("size", Int),
			c("sourceUrl", Text), c("sourceVideoId", Key), c("duration", Float), c("width", Int), c("height", Int), c("looks", JSON),
			c("secCheck", Key), c("secReason", Short), c("coverAt", Float), c("imageDigest", Key),
			c("frameOf", Key), c("frameAt", Float),
		}},
		Table{Name: "content_checks", Comment: "微信内容安全的异步检测；id = trace_id", Owner: "提交内容的用户", Cols: []Col{
			c("target", Key), c("targetId", Key), c("kind", Key), c("status", Key), c("suggest", Key), c("label", Int),
		}},
		Table{Name: "executions", Comment: "生成任务在上游的执行状态；id = 任务 id", Cols: []Col{
			c("phase", Key), c("modelKey", Short), c("taskId", Short), c("startedAt", Time),
			c("estimatedCostMicros", Int), c("result", Long), c("error", Text), c("errorCause", Text), c("note", Text),
			c("errorCode", Int), c("errorType", Key), c("errorAction", Text), c("upstreamCode", Short), c("upstreamType", Short), c("errorRetryable", Bool), c("errorEditable", Bool),
			c("inputTokens", Int), c("outputTokens", Int), c("cachedTokens", Int), c("partial", Long),
			c("images", Int), c("inputImages", Int), c("mixShots", JSON), c("mixWords", JSON), c("mixPicks", JSON), c("mixFocus", JSON), c("mixAskUnits", Int), c("mixCharges", JSON), c("soundSeconds", Float),
		}},
		Table{Name: "video_notes", Comment: "对话中视频的观看结果（视频理解模型整理）；id = 素材 id", Owner: "用户", Cols: []Col{
			c("model", Short), c("status", Key), c("note", Long), c("shots", JSON), c("error", Text), c("startedAt", Time), c("at", Time),
		}},
		Table{Name: "picture_notes", Comment: "Agent 项目图片看图所得（视频理解模型判断人物照、商品图等）；id = 素材 id", Owner: "用户", Cols: []Col{
			c("model", Short), c("status", Key), c("kind", Key), c("note", Text), c("at", Time),
		}},
		Table{Name: "speech_notes", Comment: "AI混剪「语音转文字」：视频里说的话（火山语音识别）；id = 素材 id", Owner: "用户", Cols: []Col{
			c("status", Key), c("taskId", Short), c("lines", JSON), c("error", Text), c("submittedAt", Time), c("at", Time),
		}},
		Table{Name: "mix_batch_cuts", Comment: "批量混剪计划去重，按用户、批次和实际画面取摘要", Owner: "用户", Cols: []Col{
			c("jobId", Key),
		}},
		Table{Name: "mix_libraries", Comment: "AI混剪素材库：同一主题的素材、每段秒数和整理过的碎片；id = 素材库 id", Owner: "用户", Cols: []Col{
			c("title", Short), c("piece", Float), c("files", JSON), c("slices", Int), c("deleted", Bool), c("activeAt", Time),
		}},
		Table{Name: "mix_usage", Comment: "AI混剪跨任务去重：用户的每个视频素材在以往混剪中用过的片段；id = 用户与素材的摘要", Owner: "用户", Cols: []Col{
			c("uses", JSON),
		}},
		Table{Name: "error_rules", Comment: "错误归档：上游失败原文中的片段 → 给用户看的提示", Cols: []Col{
			c("contains", Text), c("message", Short), c("action", Short), c("deleted", Bool),
		}},
		Table{Name: "chat_stops", Comment: "用户要求停止的对话回复；id = 任务 id", Owner: "用户", Cols: []Col{
			c("at", Time),
		}},
		Table{Name: "template_cover_jobs", Comment: "批量生成模板封面的任务；id = 模板 id", Cols: []Col{
			c("jobId", Key), c("model", Short), c("error", Text),
		}},
		Table{Name: "job_admin_failures", Comment: "后台主动失败的生成任务：用户在生成详情看到的原因；id = 任务 id", Cols: []Col{
			c("reason", Text), c("actor", Short), c("at", Time),
		}},
		Table{Name: "job_progress", Comment: "生成任务当前阶段说明；id = 任务 id", Owner: "用户", Cols: []Col{
			c("stage", Short),
		}},
		Table{Name: "job_billing", Comment: "生成任务计费（预留/结算/退回）；id = 任务 id", Owner: "用户", Cols: []Col{
			c("units", Int), c("state", Key), c("estimatedCostMicros", Int),
			c("usedUnits", Int), c("reservedUnits", Int), c("inputTokens", Int), c("outputTokens", Int),
			c("cachedTokens", Int), c("peak", Bool), c("videoTokens", Int), c("images", Int), c("inputImages", Int),
		}},
		Table{Name: "work_meta", Comment: "作品标题与删除标记；id = 任务 id", Owner: "用户", Cols: []Col{
			c("featured", Bool), c("featuredAt", Time),
			c("title", Short), c("deleted", Bool), c("deletedAt", Time), c("blocked", Bool), c("blockReason", Short),
		}},
		Table{Name: "shares", Comment: "作品分享链接；id = 分享令牌", Owner: "用户", Cols: []Col{
			c("jobId", Key), c("title", Short), c("showPrompt", Bool), c("expiresAt", Time),
		}},
		Table{Name: "hot_videos", Comment: "抖音视频信息；id = 视频 id", Cols: []Col{
			{Field: "id", Kind: Key, Name: "video_id"}, c("title", Text), c("text", Text), c("author", Short),
			c("cover", Text), c("url", Text), c("sourceUrl", Text), c("likes", Int), c("views", Int),
			c("comments", Int), c("publishedAt", Time), c("duration", Float), c("imagePost", Bool), c("cachedAt", Time),
		}},
		Table{Name: "hot_breakdowns", Comment: "一键复刻的视频拆解结果；id = 模型与抖音视频 ID 的摘要", Cols: []Col{
			c("videoId", Key), c("model", Short), c("status", Key), c("result", JSON), c("error", Text),
			c("startedAt", Time), c("finishedAt", Time),
		}},
		Table{Name: "hot_links", Comment: "抖音分享链接解析缓存；id = 摘要(链接)", Cols: []Col{
			c("videoId", Key), c("cachedAt", Time),
		}},
		Table{Name: "hot_cache", Comment: "抖音搜索结果与热词缓存；id = 查询摘要", Cols: []Col{
			c("items", JSON), c("words", JSON), c("cursor", Int), c("hasMore", Bool), c("searchId", Text),
			c("backtrace", Text), c("sortScope", Key), c("cached", Bool), c("fetchedAt", Time),
		}},
	)
}
