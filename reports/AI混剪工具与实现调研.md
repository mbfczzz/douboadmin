# 让豆播混剪从"拼接"走向"看懂素材"

**结论先行**：市面上的 AI 混剪大致分三类。第一类是字节系和阿里云把"素材 + 文案 → 多条成片"做成入口或 API，代表是剪映、巨量即创和阿里云 IMS 的 `SubmitBatchMediaProducingJob`。第二类是海外切片工具，把长视频切成短片段，代表有 Opus Clip、Vizard、Klap、Submagic。第三类是脚本成片工具，用文案配素材库，代表有 Pictory、InVideo、CapCut。几类产品的共同底座是同一条流水线：镜头切分 → 逐镜头理解打标 → 带时间戳的 ASR/TTS → LLM 写分镜并为每句匹配素材 → 卡点 → 时间轴渲染。豆播第一版只做了最后一步"时间轴渲染"，前面的规划步骤都没做：它不知道画面里有什么，字幕按字数比例铺满整条视频，配音和字幕各走各的时间，也没有节拍和高光。好在差距的大头不需要自研大模型就能补上。阿里云 IMS 普通剪辑 1080P 只要 **0.06 元/分钟** ([IMS 视频剪辑计费](https://help.aliyun.com/zh/ims/video-clip))。"规划"部分在 Go 里只是几百行算术和一次 LLM 调用，开源项目 MoneyPrinterTurbo、FireRed-OpenStoryline、NarratoAI 都给出了可以照抄思路的算法（MIT/Apache）。真正的成本门槛是 IMS 的智能能力（ASR、标签、节奏检测）要买**标准版订阅，2925 元/月** ([IMS 计费概述](https://help.aliyun.com/zh/ims/billing-overview))。最大的外部风险是抖音 2026-03 公告明确治理"相同或相似素材在多个账号重复发布" ([澎湃](https://m.thepaper.cn/newsDetail_forward_32767365))，所以批量混剪应当定位为"单账号 / 投流 A/B 版本"，而不是"矩阵号去重"。建议分四个阶段：先修时间对齐和素材去重（零新增云成本），再用直连视觉模型做画面理解和分镜匹配，然后按需开通 IMS 标准版做 ASR 和卡点，最后谨慎开放批量。

## 国内入口被字节锁住，阿里云 IMS 是唯一可调用的批量 API

国内能核实的主力产品分两端。面向创作者和商家的一端由字节系主导。剪映在 2026-09-20 的发布会上不再主推单一的"一键成片"按钮，转向 Agent 形态：专业版推出"剪映Hub"（无限画布加多轨编辑器，可以从一句话、参考视频或文档开始写脚本，再调用即梦、小云雀生成素材）；"剪映助手"和移动端的"小映"可以代做素材整理、口播删减、字幕纠错和包装，并推荐音乐和转场；"营销专家"根据商品图提炼卖点生成营销素材 ([新华网](https://www.news.cn/tech/20260921/6742f6c1f32f41d4918105bc686fe907/c.html))。剪映 SVIP 官方价为 **758 元/年，连续包年 599 元，单月 79 元** ([IT之家](https://www.ithome.com/0/962/031.htm))，2026-09 又推出合并 AI 积分和 SVIP 的"AI Ultra 会员"，价格未公布 ([新华网](https://www.news.cn/tech/20260921/6742f6c1f32f41d4918105bc686fe907/c.html))。巨量引擎的即创面向巨量广告和千川的投放商家。它的"一键成片"按通用电商、生活服务、短剧三类行业出片，填商品名或商品链接就能自动抓取卖点，示例约 **1 分钟生成 5 条短视频** ([头条教程，资料始于 2023 年，时效存疑](https://www.toutiao.com/zixun/7533377616053651494))。

面向开发者的一端，本次唯一核实到能由第三方后端调用的批量混剪 API 是阿里云 IMS。官方对"批量混剪"的定义是：用少量音视频素材和一段口播的不同组合，生成多条不同的成片 ([阿里云 音视频剪辑合成](https://help.aliyun.com/zh/ims/use-cases/audio-and-video-editing-and-synthesis))。对应的 `SubmitBatchMediaProducingJob` 接收素材组 `MediaGroupArray`、标题 `TitleArray`、口播 `SpeechTextArray`，输出 `Count` 条成片，多个模板时随机选用，支持 `ClientToken` 幂等和回调 ([SubmitBatchMediaProducingJob](https://help.aliyun.com/zh/ims/developer-reference/api-ice-2020-11-09-submitbatchmediaproducingjob))。这套参数结构本身就是行业做法的标准写法："文案分句 → 每句对应一个镜头组 → 组内随机取素材 → 配音加字幕 → 套模板出 N 条"。剪映和即创的能力被锁在自家 App 和投放平台里，豆播无法对接。

海外工具的分工更细。切片类（Opus Clip、Vizard、Klap、Submagic、Munch）的核心是高光打分、9:16 主体追踪重构图、逐词动画字幕和自动 B-roll。Opus 的 ClipAnything 逐帧分析视觉、音频和情绪，识别物体、场景、动作和画面文字，再给每个场景打"爆款潜力"分，并支持用自然语言描述想要的片段 ([Opus 帮助中心](https://help.opus.pro/docs/article/9947095-clip-anything))。脚本成片类（Pictory、InVideo、CapCut）逐句匹配素材库或 AI 生成画面，评测普遍认为产出的是"草稿而非成片" ([fluxnote](https://fluxnote.io/guides/capcut-ai-video-generator-review))。2026 年的共同趋势是两点：加 Agent 二次编辑（Vizard Agent、Submagic Iris、InVideo Agent Two、CapCut Edit Pilot），以及开放 API 和 MCP。

| 产品 | 类型 | 核心能力 | 定价（2026-12） | 目标用户 |
|---|---|---|---|---|
| 剪映 / 小映 | App + Agent | 脚本、素材生成、口播删减、字幕纠错、营销成片 | SVIP 758 元/年（[IT之家](https://www.ithome.com/0/962/031.htm)） | 创作者、中小商家 |
| 巨量即创 | 网页平台 | 行业一键成片、AI 脚本 | 未找到官方价格 | 抖音投放商家 |
| 阿里云 IMS | API | 批量一键成片、Timeline 合成、ASR/TTS/标签 | 剪辑 0.06 元/分钟起；智能能力需订阅（[计费](https://help.aliyun.com/zh/ims/billing-overview)） | 开发者 |
| Opus Clip | 切片 | 爆款分、ClipAnything、重构图、B-roll | $15 / $29 每月，Pro 含 API（[定价](https://www.opus.pro/pricing)） | 播客、营销团队 |
| Klap | 切片 | 爆款分、主讲人重构图，按片段计费 | $29–$189 每月；API 每输入 $0.44、每短片 $0.32（[定价](https://klap.app/pricing)） | 创作者、代理商 |
| Submagic | 字幕 + 切片 | 动画字幕、去静音、Iris 编辑 | $12–$41 每月（年付）；API $0.23→$0.10/分钟（[定价](https://www.submagic.co/pricing)） | 短视频创作者 |
| Pictory | 脚本成片 | 文案/URL 转视频，Storyblocks/Getty 素材 | $14.50–$99.50 每月（[定价](https://pictory.ai/pricing)） | 营销、培训 |
| InVideo AI | 脚本 + 生成 | 编排 Seedance 等外部模型、Agent Two | $20–$150 每席每月（[定价](https://invideo.io/pricing)） | 不露脸频道、团队 |

用户反馈里有两点对豆播直接有用。第一，最大的抱怨集中在计费：长视频很快耗光额度、credits 过期、重新生成也扣费 ([blitzcutai，作者为竞品](https://blitzcutai.com/blog/best-ai-clipping-tools))。豆播现在的做法（按目标时长预扣、按实际秒数结算、失败全退）在口碑上已经站在有利位置。第二，"爆款分"排序与实际表现不总是一致，只能作为分拣信号，不能当效果保证 ([vidpal](https://www.vidpal.ai/blog/opus-clip-review))。豆播如果做精彩度，应该定位成"先看哪段"的排序，不要包装成预测分数。卡点在海外官方定价页里都没有作为卖点出现，说明它更像抖音式模板剪辑的需求，不是切片工具的付费点。

## 七个技术环节，云和开源各自覆盖了哪些

技术上，AI 混剪的"智能"全部发生在渲染之前，产物只是一份"片段 + 源区间 In/Out + 时间轴区间 TimelineIn/Out"的列表。所有开源项目的规划结果都能一一映射到 IMS Timeline 的 `VideoTrackClip{MediaURL, In, Out, TimelineIn, TimelineOut}`、带 `LoopMode` 的 BGM 音频轨，以及引用 SRT 文件的字幕轨 ([IMS Timeline 配置说明](https://help.aliyun.com/zh/ims/developer-reference/timeline-configuration-description))。所以豆播不需要 Python 或 MoviePy 运行时，只需要在 Go 里移植"规划算法"。

**镜头切分**有两个成熟选择。PySceneDetect（BSD-3）基于 OpenCV，CPU 就能跑。它的 AdaptiveDetector 在 BBC 数据集上 F1 为 91.59，但检测渐变（fade）的 F1 只有 **23.96** ([PySceneDetect benchmark](https://raw.githubusercontent.com/Breakthrough/PySceneDetect/main/benchmark/README.md))。TransNetV2 是深度网络，在第三方自有视频上的准确率为 87%，PySceneDetect 为 65.5% ([CineTrans 论文](https://arxiv.org/pdf/2508.11484))，但上游 2023 年后已停更。以上数据的数据集和口径不同，不能直接排名。豆播用户上传的多是手机拍的产品空镜和口播，以硬切为主，PySceneDetect 就够用。不过 1–10 个素材每个只有十几秒时，很多素材本身就是一个镜头，镜头切分的优先级其实低于画面理解。

**画面理解打标**有三条路。IMS 的 `SubmitSmarttagJob` 支持 ASR、OCR 和 NLP 摘要与章节，但只在北京、上海、杭州可用，默认并发 2 ([SubmitSmarttagJob](https://help.aliyun.com/zh/ims/developer-reference/api-ice-2020-11-09-submitsmarttagjob))，而且需要标准版订阅。腾讯云 MPS 的视频标签 0.04 元/分钟，视频理解大模型 1.5 元/分钟或按 token 计费 ([腾讯云 MPS 计费](https://cloud.tencent.com/document/product/862/36180))，缺点是素材要跨云传输。第三条路是抽帧后交给多模态 LLM 生成 caption，FireRed-OpenStoryline 和 NarratoAI 都这么做（NarratoAI 支持 Qwen-VL） ([NarratoAI](https://github.com/linyqh/NarratoAI))。豆播的 AGENTS.md 允许用直连的 DeepSeek / 火山方舟对话模型做"素材理解"，所以第三条路既合规，成本也最低。它的已知短板是 VLM 只懂单帧景物，不懂剧情和角色 ([NarratoAI #161](https://github.com/linyqh/NarratoAI/issues/161))。对商品和生活素材这不算问题，对影视解说则是硬伤。

**ASR、TTS 与字幕对齐**是豆播差距最明显、也最容易补的一环。最稳的做法是用 TTS 返回的字级或词级时间戳直接生成字幕：阿里云语音的 `enable_subtitle=true` 会返回带起止毫秒的 `subtitles` 数组，但只有部分发音人支持，短文本 RESTful 接口不返回时间戳 ([阿里云 TTS 时间戳](https://help.aliyun.com/zh/isi/developer-reference/timestamp-feature))。MoneyPrinterTurbo 用 edge-tts 的 `WordBoundary` 和 Azure 的 `synthesis_word_boundary` 回调生成字幕。对于**不返回时间戳**的 TTS，它的兜底方案和豆播现在一样，都是"按句子长度比例分配总时长"，区别是它分配的是**配音总时长**，不是整条视频的时长 ([voice.py](https://github.com/harry0703/MoneyPrinterTurbo/blob/main/app/services/voice.py))。另一种兜底是对生成的配音再跑一次 ASR，然后用 MPT 的 `_align` 做贪心合并：逐行比较归一化 Levenshtein 相似度，相似度变大就继续合并后续 cue，这样字幕文字仍然等于原文案 ([subtitle.py](https://github.com/harry0703/MoneyPrinterTurbo/blob/main/app/services/subtitle.py))。ASR 的托管价格是 IMS 0.0417 元/分钟 ([IMS 智能任务计费](https://help.aliyun.com/zh/ims/smart-tasks))、腾讯 MPS 0.03 元/分钟 ([MPS](https://cloud.tencent.com/document/product/862/36180))。自托管可以用 FunASR Paraformer-zh，标注为"ASR + timestamps"，代码 MIT，权重许可需另查 ([FunASR](https://github.com/modelscope/FunASR))。

**LLM 分镜与素材匹配**有两种范式。"文案驱动检索"的代表是 MoneyPrinterTurbo：LLM 为整篇文案生成按叙事顺序排列的搜索词，要求"earlier terms must describe earlier visual moments" ([llm.py](https://github.com/harry0703/MoneyPrinterTurbo/blob/main/app/services/llm.py))。"视觉驱动文案"的代表是 OpenStoryline：先分镜，再由 VLM 描述每个镜头，最后让 LLM 按描述分组、写文案 ([group_clips.py](https://github.com/FireRedTeam/FireRed-OpenStoryline/blob/main/src/open_storyline/nodes/core_nodes/group_clips.py))。豆播的素材是用户自己的 1–10 段，数量少、内容确定，更适合后一种，或者两者结合：先给每段素材打 caption，再让 LLM 输出"每句文案 → 素材 ID + 源区间"的 JSON。NarratoAI 的 prompt 规则值得直接借鉴：所需秒数按"字数 / 5"估算，误差 ±0.5s；同一素材的时间段不得重叠；第一段必须是钩子 ([script_matching.py](https://github.com/linyqh/NarratoAI/blob/main/app/services/prompts/film_tv_narration/script_matching.py))。渲染时再用 TTS 的实际时长覆盖估算值 ([clip_video.py](https://github.com/linyqh/NarratoAI/blob/main/app/services/clip_video.py))。LLM 输出的时间戳经常格式错误（NarratoAI #42），必须强校验、强修复 ([#42](https://github.com/linyqh/NarratoAI/issues/42))。豆播仓库里已有的 `plan_repair` 思路正好适用。

**精彩度打分**没有找到任何公开的工程化模型。Opus 的分数定义是"互动可能性"，不是播放量预测 ([autoposting.ai](https://autoposting.ai/blog/opus-clip-review))。可落地的做法是启发式组合：auto-editor 用音量阈值 0.04 和运动阈值给每个时刻打标签 ([auto-editor](https://github.com/WyattBlue/auto-editor))；ai-montage-agent 用运动、时长、表情、运镜、音频五个维度打分 ([ai-montage-agent](https://github.com/zhangzhanglaila/ai-montage-agent))。豆播可以让 VLM 在打 caption 时顺带给出 1–5 分的"画面信息量 / 清晰度"评分，再结合素材时长，就足以决定"自然剪辑"该保留哪一段，而不是现在的按比例缩短。

**卡点**的参考实现在 OpenStoryline 里。它用 `librosa.beat.beat_track` 算 BPM，在打击乐分量上取局部归一化后强度靠前的"重拍"；分配时长时，先按源时长权重分配，再把每段结尾吸附到最近的节拍，误差结转给下一段 ([select_bgm.py](https://github.com/FireRedTeam/FireRed-OpenStoryline/blob/main/src/open_storyline/nodes/core_nodes/select_bgm.py)、[plan_timeline.py](https://github.com/FireRedTeam/FireRed-OpenStoryline/blob/main/src/open_storyline/nodes/core_nodes/plan_timeline.py))。"吸附 + 结转"是几十行纯算术，Go 可以直接实现。难点在节拍从哪里来：IMS 节奏检测 0.1 元/分钟 ([IMS 智能生产计费](https://help.aliyun.com/zh/ims/intelligent-production-billing))，但需要订阅；librosa 只能在 Python 里跑。OpenStoryline 的做法是把节拍预先存进 BGM 库的元数据。这对"平台曲库"很合适，对"用户自传音乐"就需要在线检测。

**批量混剪去重**的核心不是像素微调，而是结构差异。阿里云的最佳实践是：素材越多越好（40 个素材的重复度明显低于 20 个）；每条成片从素材池随机选 7–8 段并随机排序；再叠加随机转场、滤镜、Crop、Flip、变速、字幕样式和配音音色。文章同时提醒，效果叠加过多会损害主体内容 ([阿里云 批量混剪去重策略](https://developer.aliyun.com/article/1246743))。MPT 的 `_prioritize_unique_source_clips` 会先让每个源文件只出一段最长切片，并按跨任务的使用次数排序，避免同一素材在开头和中间反复出现 ([video.py](https://github.com/harry0703/MoneyPrinterTurbo/blob/main/app/services/video.py))。平台判重据称会比对关键帧、音频波形、字幕文本和结构，不只看 MD5，但这些说法主要来自厂商软文，真实算法没有公开 ([B站评测](https://www.bilibili.com/read/cv49905158))。

**渲染合成**继续用 IMS 最划算。按输出短边计价：480P 0.015、720P 0.03、1080P 0.06 元/分钟，每条成片不足 1 分钟按 1 分钟算，失败不扣费 ([IMS 视频剪辑计费](https://help.aliyun.com/zh/ims/video-clip))。"高燃混剪"托管方案为 2 元/分钟，而且按输入加输出的总时长计费 ([IMS 一键成片计费](https://help.aliyun.com/zh/ims/one-key-into-a-piece))，比自建规划加普通剪辑贵一到两个数量级。所以"智能"放在 Go 侧、渲染交给 IMS 普通剪辑是成本最优解。海外的 Shotstack（$0.30/分钟起）不适合内地合规场景 ([wireflow](https://www.wireflow.ai/blog/shotstack-pricing))。

| 环节 | 阿里云 IMS（需订阅档） | 腾讯云 MPS | 开源 / 自建 |
|---|---|---|---|
| 剪辑渲染 | 1080P 0.06 元/分钟（无订阅门槛） | — | FFmpeg / MoviePy，自管算力 |
| ASR 字幕 | 0.0417 元/分钟（标准版） | 0.03 元/分钟 | FunASR、faster-whisper、WhisperX |
| 标签 / 理解 | SmartTag（标准版，单价未抓取） | 标签 0.04、大模型 1.5 元/分钟 | 抽帧 + 直连 VLM |
| 节奏 / 副歌 | 各 0.1 元/分钟（标准版） | — | librosa（Python） |
| 拆条 / 高光 | 基础分镜拆条（标准版） | 拆条 0.04、集锦 0.28–1.78 元/分钟 | PySceneDetect、TransNetV2 |
| 批量一键成片 | 脚本化按剪辑价；高燃 2 元/分钟 | — | 自建 N 份 Timeline |

IMS 的订阅门槛需要单独说明：入门版 150 元/月只开放脚本化自动成片；智能字幕、智能配音、智能标签、智能生产（含节奏检测）、高燃混剪都要**标准版 2925 元/月**；按量计费不支持设置消费上限 ([IMS 计费概述](https://help.aliyun.com/zh/ims/billing-overview))。对还没有规模的豆播来说，这 2925 元/月是一笔固定成本，必须用成片量摊薄才划算。

## 开源项目给的是算法，不是可以直接嵌入的组件

值得精读的开源项目只有四个，许可证都允许商用参考。**MoneyPrinterTurbo**（148k★，MIT，2026-12 仍在活跃发布）是"主题 → 文案 → 素材检索 → TTS → 字幕 → 拼接"的完整工程，渲染已经抽象成 `RenderBackend` 协议 ([MoneyPrinterTurbo](https://github.com/harry0703/MoneyPrinterTurbo)、[render_backend.py](https://github.com/harry0703/MoneyPrinterTurbo/blob/main/app/services/render_backend.py))。**FireRed-OpenStoryline**（3.8k★，Apache-2.0，小红书 FireRed 团队 2026-02 开源）是节点式剪辑 Agent，节点依次为 `split_shots → understand_clips → group_clips → generate_script → select_bgm → plan_timeline → render_video`，每个节点声明前置依赖，由 LangChain 通过 MCP 调用，整套流程还能存成"Skill"，换素材后批量复刻风格 ([OpenStoryline](https://github.com/FireRedTeam/FireRed-OpenStoryline))。**NarratoAI**（12k★，MIT）做影视和短剧解说，prompt 拆成剧情分析、解说文案、脚本匹配、脚本修复几套，可以导出剪映草稿 ([NarratoAI](https://github.com/linyqh/NarratoAI))。**pyJianYingDraft**（5.2k★，Apache-2.0）生成时间轴草稿、不在本地渲染，思路和 IMS Timeline 最接近 ([pyJianYingDraft](https://github.com/GuanYixuan/pyJianYingDraft))。基础组件方面，PySceneDetect（BSD-3）、FunASR（代码 MIT）、faster-whisper（MIT）、WhisperX（BSD-2）、auto-editor（Unlicense）、CosyVoice（Apache-2.0）都可以放心参考 ([PySceneDetect](https://github.com/Breakthrough/PySceneDetect)、[FunASR](https://github.com/modelscope/FunASR)、[whisperX](https://github.com/m-bain/whisperX)、[auto-editor](https://github.com/WyattBlue/auto-editor))。

中文"批量混剪"类项目在许可证上普遍不友好，只能看思路，不能抄代码：MoneyPrinterPlus 是 GPL-3.0 且已停更约 21 个月，short-video-factory 是 AGPL-3.0，JJYB 是禁止商用的个人许可 ([MoneyPrinterPlus](https://github.com/ddean2009/MoneyPrinterPlus)、[short-video-factory](https://github.com/YILS-LIN/short-video-factory)、[JJYB LICENSE](https://github.com/jianjieyiban/JJYB_AI_VideoAutoCut/blob/main/LICENSE))。edge-tts 主体是 LGPLv3，依赖微软的非官方在线接口 ([edge-tts LICENSE](https://github.com/rany2/edge-tts/blob/master/LICENSE))，也和"配音走中转站 tts"的项目规定冲突，只能借鉴它"词边界 → 字幕"的数据结构。所有开源项目都是 Python 加本地 MoviePy/FFmpeg 渲染，**没有一个直接输出 IMS Timeline**。这些项目里最多的 issue 是环境和依赖问题，比如 MoviePy 2.x 的破坏性升级 ([MPT #535](https://github.com/harry0703/MoneyPrinterTurbo/issues/535))，而豆播用云端渲染正好绕开了这一类问题。

对豆播最值得移植的五个技巧是：①TTS 时长驱动字幕和画面，ASR 只作兜底；②ASR 结果与原文案用贪心相似度对齐，保证字幕等于文案；③"字数 / 语速估算 → TTS 实际时长覆盖"的两阶段时长规划；④节拍吸附加误差结转；⑤每个源素材先取一段、按跨任务使用次数排序的去重策略。另外，OpenStoryline 用固定随机种子保证规划可复现 ([plan_timeline.py](https://github.com/FireRedTeam/FireRed-OpenStoryline/blob/main/src/open_storyline/nodes/core_nodes/plan_timeline.py))，这和豆播"任务可重试、幂等"的要求天然契合：种子取任务 ID，重试时生成同一份 Timeline。

## 豆播第一版：渲染到位，规划全缺

把豆播第一版放到这条流水线上对照，差距很清楚。根据仓库里的 `docs/ai-mix.md`，第一版按上传顺序拼接 1–10 个素材，提供三种风格（自然剪辑按比例缩短、快节奏 2 秒轮流、电影色调 6 秒段加 0.6 秒淡入淡出和 m7 滤镜），配音由中转站 tts 从头朗读、超出成片的部分截掉，字幕"按字数比例铺满整条视频"。最后这一点有一个具体缺陷：**字幕的时间基准是视频长度，不是配音长度**。30 秒的成片配 12 秒的口播，字幕会在后 18 秒里继续"念"早已读完的句子；口播比成片长时，字幕又会比声音快。这是第一版里性价比最高的修复点，因为配音音频在 Worker 里已经单独生成并保存（`<任务>-tts` 执行记录），它的时长可以直接拿来用。

| 能力 | 市面常见做法 | 豆播第一版 | 差距 |
|---|---|---|---|
| 素材顺序 / 选段 | LLM 按文案或画面编排，选高光段 | 用户顺序，按比例缩短 | 不知道画面内容，选段靠算术 |
| 画面理解 | VLM caption / 标签 / 向量 | 无 | 大 |
| 字幕对齐 | TTS 词级时间戳或 ASR 对齐 | 按字数比例铺满整条视频 | 大，且声画字可能错位 |
| 配音与画面 | 按每句 TTS 时长分配镜头 | 配音从头读，超出截断 | 中 |
| 口播素材处理 | ASR 去静音、口癖、废片 | 无语音识别 | 大（口播用户刚需） |
| 卡点 | 节拍吸附转场 | 无 | 中（抖音模板向需求） |
| 精彩度 | 打分排序 | 无 | 中 |
| 竖屏重构图 | 主体追踪裁切 | 居中铺满裁切 | 中（IMS 横转竖 0.4 元/分钟） |
| 批量 | N 条随机组合 + 去重 | 单条 | 有意不做也合理 |
| 二次编辑 | Agent 对话修改 | 无 | 中 |
| 计费体验 | 常被抱怨额度过期、重生成扣费 | 预扣、按实际秒数结算、失败全退 | 豆播占优 |

## 四个阶段，从零成本修复到谨慎开放批量

下面的成本按豆播现状估算。IMS 剪辑按每条成片向上取整到 1 分钟计费，所以 60 秒以内的 1080P 成片渲染成本固定 0.06 元。开发难度是基于现有 Go Worker 和 `ims` 包结构的粗估，未经评审。

| 阶段 | 做什么 | 依赖服务 | 预估新增成本 | 开发难度 | 主要风险 |
|---|---|---|---|---|---|
| P1 对齐与去重 | 字幕和镜头以配音实际时长为基准；按句分配字幕；规划用任务 ID 作随机种子；同一素材不重复使用 | 现有 IMS 剪辑 + 中转站 tts | 约 0 | 低，约 1 周 | 中转站 tts 很可能不返回时间戳，句内仍是估算 |
| P2 看懂素材 | 抽帧 → 直连火山方舟视觉模型生成 caption 和质量分 → LLM 输出"句子 → 素材 + 区间"JSON → 校验修复 → Timeline；"自然剪辑"改为选最佳段 | 方舟 / DeepSeek 对话模型，IMS 剪辑 | 每条成片约几分钱的 token 费（未核实单价） | 中，2–3 周 | VLM 幻觉、时间戳越界，需要强校验；抽帧方式待定 |
| P3 听懂与卡点 | 口播素材 ASR（去静音、口癖）；字幕改用 ASR 对齐到文案；平台曲库预存节拍，或在线检测用户音乐的节奏；节拍吸附 | IMS 标准版（ASR 0.0417、节奏 0.1 元/分钟）或自托管 FunASR / librosa 侧车 | IMS 标准版 2925 元/月固定费 + 按量 | 中高，3–4 周 | 订阅固定成本需要成片量摊薄；自托管则违背"Go 标准库优先" |
| P4 谨慎批量 | 一次出 2–5 个版本供用户挑选或投流 A/B；成片抽帧 pHash 互相比较，过于相似的版本不出 | 自建 N 份 Timeline + IMS 剪辑 | 每条 0.03–0.06 元 × N | 中，2 周 | 平台对多账号重复发布的治理；不宣传"去重 / 矩阵" |

**第一阶段：零新增云成本修复时间对齐。**配音生成后读出音频实际时长 T（Worker 已有这份音频），字幕按句子字数比例在 [0, T] 内分配，而不是铺满整条视频。这正是 MoneyPrinterTurbo 对无时间戳 TTS 的处理方式 ([voice.py](https://github.com/harry0703/MoneyPrinterTurbo/blob/main/app/services/voice.py))。进一步可以让每句配音的区间决定对应镜头的 TimelineIn/Out，把声、画、字放在同一条时间基准上。同时把 MPT 的"每个源先取一段"策略和固定随机种子加进快节奏风格，避免同一素材连续出现，也保证重试时成片一致。这个阶段只改 `server/internal/ims` 的规划代码，不引入任何依赖。剩下的风险是：如果中转站 tts 不返回时间戳，句内仍是估算。需要先确认中转站是否有能返回字级时间戳的音色。如果有，可以直接按阿里云 `subtitles` 数组的结构生成 SRT ([阿里云 TTS 时间戳](https://help.aliyun.com/zh/isi/developer-reference/timestamp-feature))。

**第二阶段：用直连视觉模型"看懂"用户素材。**这是缩小和市面差距最关键的一步，而且完全符合项目规定：素材理解可以用直连对话模型，合成仍走 `/api/jobs` 和 IMS。流程是：每个视频按固定间隔抽若干帧，交给火山方舟的视觉模型，输出 caption、主体、景别和 1–5 分质量分；再由 LLM 结合文案输出结构化分镜 JSON；然后按 NarratoAI 的规则校验和修复（区间不越界、同源不重叠、总时长匹配配音）；最后生成 Timeline。镜头切分先不做，因为用户素材短，必要时以后再用 PySceneDetect 侧车或 IMS 分镜拆条补上。理解结果应以"素材哈希"为键缓存，同一素材的多次混剪只分析一次。风险在于 VLM 幻觉和 LLM 时间戳格式错误 ([NarratoAI #42](https://github.com/linyqh/NarratoAI/issues/42))，必须用确定性代码兜底。在规划失败时回退到第一版的顺序拼接，保证任务不会因为"智能"部分出错而失败。

**第三阶段：按需开通 IMS 标准版，补上语音和节拍。**口播类素材是商家的刚需，ASR 能带来去静音、去口癖、按原话出字幕三项能力，OpenStoryline 在 2026-03 也加了 ASR 口播粗剪 ([OpenStoryline](https://github.com/FireRedTeam/FireRed-OpenStoryline))。卡点方面，建议先做"平台曲库 + 预存节拍"，节拍可以离线算好入库，运行时只做 Go 里的吸附和结转；用户自传的音乐再调用 IMS 节奏检测。开通的判断标准很简单：标准版 2925 元/月，ASR 每分钟只要 0.0417 元，所以固定费才是成本的大头 ([IMS 计费概述](https://help.aliyun.com/zh/ims/billing-overview))。月成片量少时，固定费摊到每条上会远高于渲染费。替代方案是在 Worker 旁挂一个 FunASR 和 librosa 的 Python 侧车，这样没有订阅费，但要自管 GPU/CPU，也偏离"Go 优先标准库、倾向云服务"的约定。建议等 P2 上线、混剪用量有数据后再决定。

**第四阶段：批量只做"版本挑选"，不做"矩阵去重"。**抖音 2026-03 的公告治理四类行为，其中包括"相同或相似素材在多个账号重复发布"，以及外站素材只做特效、转场、配乐、文字等"简单加工"后发布 ([澎湃](https://m.thepaper.cn/newsDetail_forward_32767365))。公告原文针对短剧、没有写具体罚则，但措辞是通用的。阿里云自己的文档也承认"平台有去重机制，相同内容的营销视频会被屏蔽" ([云端短视频批量混剪解决方案](https://developer.aliyun.com/article/1488649))。因此豆播的批量应定位为"一次出 2–5 个版本，用户挑一条发布，或者用于投流 A/B"。产品文案不出现"去重""矩阵""防查重"，也不提供镜像、抽帧、改 MD5 这类规避手段。服务端可以对同一批成片抽关键帧算 pHash，相似度过高的版本不交付，这个阈值目前没有公开研究支撑，需要自行标定。这样做既保证了每个版本确实不同，也避免把豆播推向平台规则的灰区。技术上，自建 N 份 Timeline 走普通剪辑，比 `SubmitBatchMediaProducingJob` 的高燃方案便宜得多；按成片秒数计费的现有模式可以直接沿用。

## 调研没有覆盖或没有核实的部分

以下内容本次没有拿到可靠的一手来源，决策前需要补充。

**国内产品**：腾讯智影、火山引擎智能创作、即梦、闪剪、秒剪、一帧秒创、来画、鬼手剪辑、筷子科技的功能和价格都没有核实（官网超时或只有营销软文）。剪映"营销成片 / 智能混剪 / 图文成片"在 2026 年的现状没有核实。即创的定价和 2026 年现状只有 2023 年起的教程。

**平台规则**：巨量千川的相似素材审核规则、视频号和快手对批量混剪的规则、各平台判重的实际算法与阈值都没有找到官方原文。"同一设备超过 3 个账号"之类的说法只见于自媒体。

**云服务细节**：IMS 智能标签、结构化分析、分镜拆条的单价；`SubmitBatchMediaProducingJob` 的 `Count` 上限，以及批量任务中输入时长是否重复计费；`SubmitASRJob`、`SubmitSceneBatchEditingJob` 的参数；火山引擎的 TTS 时间戳、录音文件识别字段和任何托管混剪 API。

**模型与价格**：火山方舟 / 豆包视觉模型、Qwen-VL 的 token 单价，所以第二阶段"几分钱一条"只是量级推断。FunASR 预训练权重的商用许可条款。

**海外**：Vizard 付费档价格（页面渲染异常）、Veed 和 Munch 的价格、Pictory 和 Opus 的 API 单价、任何厂商的模型架构披露。用户口碑多为竞品作者的二手转述。

**豆播自身**：中转站 tts 是否返回字级时间戳，这一点直接决定 P1 能做到多精确，需要查中转站文档或实测。所有开发工期均为粗估。FFmpeg 与 IMS 的渲染耗时对比、开源项目的成片质量都没有实测。

## 结论

这次调研最重要的发现是：AI 混剪的"智能"和"渲染"可以干净地拆开，而豆播已经把更难运维的那一半交给了 IMS。市面产品之间的差异主要在渲染之前的那份片段列表：谁来决定用哪段、多长、配哪句话、落在哪个节拍上。这份列表是 JSON，可以用 Go 生成、校验、缓存，也可以在规划失败时安全回退。所以豆播追赶的路径不是"接一个更贵的托管混剪方案"，而是"用直连对话模型加确定性算法自己写规划器"。这样成本最低，也最符合项目规定。

第二个值得调整的认识是：批量去重在 2026 年已经从卖点变成了风险点。海外工具的竞争焦点是选段质量、字幕和二次编辑，国内平台在收紧多账号重复发布。豆播更有前途的方向是把单条成片做得"声画字对齐、选段有理由"，再用少量版本支持挑选和 A/B，而不是追求一次出几十条。第一阶段的时间对齐修复几乎不花钱，却能消除第一版最容易被用户察觉的瑕疵，应当最先做。
