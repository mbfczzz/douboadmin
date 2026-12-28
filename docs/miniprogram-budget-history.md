# 小程序引用源码预算记录

`miniprogram/scripts/package-budget.mjs` 按引用依赖图统计小程序源码（统一 LF 字节数），超过预算则构建失败。预算只为有意的增长上调：每次上调写明原因、实测字节数和「旧 -> 新 KiB」，按时间追加在下面。这不是可以随意贴近的上限；微信最终上传包另在开发者工具里检查。

```text
512 KiB at launch. Raised to 544 KiB in Nov 2026 for intentional growth:
SMS two-step registration (536.8 KB at that commit), then scan
registration with the provider centre, 推广码 and profile identity
(548.3 KB). Not a ceiling to drift up to: the WeChat upload package is
still checked separately in the developer tools.
Reviewed feature increment: awaiting-approval browsing, +139 source bytes
after consolidating response parsing. See docs/miniprogram-browse-budget.md.
Explicit feature allowance: native @ reference selection and preview,
measured +2.6 KiB with no new SDK components. See the feature budget note.
Reviewed UI v4 feature increment: real recent-work previews, responsive SKU
selection, richer order states and editor actions. See docs/miniprogram-ui-v4-budget.md.
Phone authorization login adds a shared grant handler and native entry points;
see docs/wechat-phone-login.md for the measured feature delta.
UI review fixes (video covers, empty states, menu layout): +2,462 bytes,
see docs/miniprogram-ui-review-fixes.md.
Jimeng UI alignment: typography, navigation, upload and payment states.
Closeout estimate: 579,421 bytes; see docs/miniprogram-ui-closeout.md.
Activation entry: segmented invite code (8 cells, auto dash, paste) and a
tappable scan viewfinder (+8,203 bytes); then illustrated empty, logged-out
and waiting states: real template covers (components/showcase) or a quiet
theme icon, with text links:
590,294 bytes in total. The product owner chose visuals over package size;
see docs/miniprogram-invite-code-budget.md. Templates page masonry cards,
text category tabs, scroll loading, a featured (optionally playing) template
and a pinned search/category header: 597,729 bytes. Mix form always shown,
with choice tiles, sliders and a pinned start bar: 600,907 bytes. Create page
parameters in a sheet, an inspiration strip of
template covers and a task-queue link: 604,851 bytes. Create sub-sheets:
upload source tiles, an @ thumbnail picker and an in-page reference viewer
(components/media-viewer) replacing native action sheet/preview, shared source
tiles on the template upload sheet and a darkroom photo-confirm page: 615,495 bytes.
Themed confirm dialog (components/ui-dialog) replacing every native white
wx.showModal, with a native fallback: 622,389 bytes. Agent page: starter
cards, flowing replies with copy/use actions, typing dots and a pill
composer: 625,747 bytes. Then a centred empty state, shot-labelled script
replies, follow-up chips and a failed-reply state: 629,535 bytes. Mine page:
side-by-side header, slim points row, 3-column cover wall: 632,432 bytes.
Then a blurred latest-cover backdrop, letter avatar, unread badge and a
shimmering generating tile: 635,179 bytes. Role card under the points and a
single row of recent covers: 635,748 bytes. Template detail: immersive hero
with chips and favorite, square upload slots, a compact price/pill bar:
637,199 bytes. Then a bottom button that uploads until ready, a 更多同款灵感
strip, a settling cover and a light haptic on favorite: 638,294 bytes.
Sub-pages: result icon actions, favorites cover wall, live queue tiles, text
sort tabs, notice tone icons, segmented purchase switch, quiet sign-out:
645,050 bytes. 我的 sub-pages: centred-avatar profile list, compact order
cards, help accordion with inline feedback, wallet wash, provider glyph:
649,160 bytes. QA pass: live progress stage for queued/running work, pending
payment card, consistent logged-out states: 651,457 bytes. Wallet and
orders detail: price per 100 points, what the balance buys (live quotes),
best-value packages, ledger days and balances, order steps, payment window
and expandable details: 663,974 bytes. More 我的 detail: task progress and
counters, notices by day, settings help/privacy/version, collection counts,
provider stat tiles: 669,493 bytes. Detail pass: grouped thousands in
points, pull-to-refresh, list skeletons, pill pager, long-press unfavorite,
time-only rows under day headings, settings icons: 674,740 bytes. Imagery
from real covers on finance pages (package fans, order thumbnails, balance
fan, "能做什么" tiles) and work thumbnails on notices: 680,985 bytes. Audit sweep: last old-style
buttons and bare empty states replaced: 681,519 bytes.
HTTPS brand loading and OSS QR downloads: measured 684,191 B, no new SDK.
Explicit 1 KiB feature allowance; see docs/oss-image-delivery.md.
Mini-code scene handoff and automatic post-login registration: +2,398 B.
Explicit feature increment, see docs/miniprogram-invite-entry.md.
Share-card rendering and native PNG export reuse one renderer with the web.
Explicit feature allowance, see docs/invite-poster.md.
Device compatibility: button.<class> selectors over WeChat's default 184px
button and disabled colours, own login buttons, no inset/aspect-ratio for
older iOS WebViews: 685,278 bytes. Task queue cards with each task's own
reference image, a create tile and an inspiration strip: 689,235 bytes.
Counters that filter the queue, elapsed time, all-done line: 692,735 bytes.
Combined with the trial invite-code and share-card work above: 701,892 B.
Share card restyled after WeChat's own mini-program code material (white
sheet, round code, scan line, code pill), on the page and the saved
image; finally the plain white card WeChat itself uses: 701,488 B.
Responsiveness: shared /config cache, last-seen page data for instant
paint, list→detail handoff, stable image URLs while polling, model menu
geometry, opt-in debug console: 712,604 B (+11,116). Review fixes (URL
issue times, cached agent/favorites views, quote throttling): 716,720 B.
Layout skeletons instead of full-page spinners, bounded URL table: 719,639 B.
Simulated user journey fixes (price kept while re-quoting, agent bubble
skeleton, neutral loading text): 720,555 B.
Dark page container on every page (no white frame on tab switch): 722,264 B.
Account lifecycle and owner-bound form submission: 725,322 bytes.
Final cross-session guards add 688 bytes, exceeding 708 KiB by 330 bytes.
Reviewed feature allowance and measurements: docs/account-lifecycle.md.
Flat colours instead of decorative cyan-violet gradients; optional
generated photo slots (utils/ui-art.ts, empty until published): 727,568 B.
Codex photographs on upload sources, mix styles, login/activation and the
wallet card, loaded from the API or OSS (media/ui-art, not in the package),
each with a flat fallback: 732,639 B (+5,071). Limit 712 -> 716 KiB for
this reviewed increment; see docs/miniprogram-invite-code-budget.md.
Codex art on 我的 (photo thumbnails for avatar, points, 服务商中心 and the
empty works row; bold glyphs for the six common entries) and the tab bar,
bundled in assets/ (images are not counted here; see the budget note for
their bytes): 734,356 B. Limit 716 -> 720 KiB.
Same principle on every page: empty and signed-out states get bundled
photos, content icons (actions, rows, mix features, upload slots, Agent)
use the generated glyph set; system controls stay TDesign. Dead t-icon
styles removed: 738,465 B. Limit 720 -> 724 KiB.
我的 subpages get a themed backdrop photo (components/page-backdrop,
pictures in media/ui-art via /config): 741,585 B, over the 724 KiB line.
Limit 724 -> 728 KiB for this reviewed increment.
Multi-image results: shared native gallery, per-image/all-image saving and
shared-work previews and cache/lifecycle guards, +7,557 source bytes without new vendors.
Intentional feature allowance 728 -> 736 KiB; see docs/multi-image-results.md.
Visible-page running-task counter: +2,493 source bytes, no new dependencies.
Reviewed 736 -> 740 KiB feature allowance; see docs/create-task-count.md.
Featured works: a native mixed-media gallery and safe preview, +9,016 bytes.
Explicit 740 -> 752 KiB feature allowance; see docs/featured-works.md.
@ 引用图片 popover redesign (count in the heading, labelled rows with a
clear 引用 action, no truncated names): 771,304 B (+1,302 over 770,002).
任务详情 prompt card (length, copy, long prompts fold to five lines):
773,461 B (+2,157). 任务详情 as cards (参考素材 named 图片N like the
prompt's @图片N with tap-to-preview, 生成信息 rows with billing state):
775,505 B (+2,044). Explicit 752 -> 758 KiB allowance for the three.
优秀 as a view of the 模板 tab page (components/featured-works, tab
routing in utils/tab-transition, redirect at the old page) so it opens
like the other tabs: 779,853 B (+3,669). 758 -> 762 KiB.
FlowLight recipe import: explicit image roles/optional slots, model and
resolution selection, ownership/refresh guards. +10,959 source bytes,
780,282 -> 791,241 B, with no new SDK/runtime dependency.
Reviewed feature allowance 762 -> 774 KiB. See docs/flowlight-template-import.md.
Template recipe model/resolution: native white <picker> replaced by the
app's dark bottom sheet (rows + one shared option list), no new component:
791,241 -> 793,140 B (+1,899). 774 -> 776 KiB.
Points confirm dialog details panel (计费方式 / 当前可用 / 确认后剩余) in the
shared ui-dialog, plus template card and round queue button since 776:
794,859 B. 776 -> 778 KiB.
Smoothness pass: cached models on 视频/图片 switch, 优秀 cache + skeleton,
per-view scroll, template search, showcase tap guard, instant task detail
after submit, notifications/share/shared-work/provider/settings keep their
content on return, double-back guards. 802,248 B. 778 -> 784 KiB.
@ mentions for videos, the 已引用 thumbnail row (WXS, no extra setData),
video covers in the reference strip with full-screen play: 805,519 B.
784 -> 787 KiB.
@ references as inline chips (thumbnail + label) in the create box
(keyboard closed) and the task-detail prompt; one shared WXS module:
808,645 B. 787 -> 790 KiB.
Device-safe @ parsing in WXS (string scan, no RegExp) and full-width ＠
from Chinese keyboards: 809,378 B. 790 -> 791 KiB.
The create box becomes a WeChat <editor> (components/prompt-editor) so
@图片N / @视频N show as inline thumbnails while typing; the prompt text is
unchanged (utils/prompt-delta converts both ways): 814,241 B. 791 -> 796 KiB.
登录页“使用其他手机号”改为手机号 + 短信验证码登录（pages/login/sms.ts），
不再用微信身份直接登回原账号: 819,591 B. 796 -> 801 KiB.
SMS form polish: +86 prefix, send-button states, focus on the code field,
login enabled only when complete: 820,546 B. 801 -> 802 KiB.
创作 becomes an entry page (pages/studio: four feature cards, shortcut
tiles, hot-video feed with 做同款) plus the UI-only 一键复刻 page
(pages/remake); its pictures load from OSS (ui-art), not the package:
838,003 B (with the no-video state). 802 -> 819 KiB.
创作 feature grid (Codex icons from OSS): 剧情带货 / 探店视频 / AI证件照 as
editor presets with AI写剧本 (pages/create/feature.ts), 文案提取 from a
Douyin share link (pages/extract), and the interface-first pages for
数字人, 视频唱歌, 图文成片, 漫画推文, 视频去字幕, 视频二创 drawn from one
config (pages/feature); narrow-phone fixes and the 证件照 photo check:
864,618 B. 819 -> 845 KiB.
一键复刻 reads a pasted link, saves the watermark-free original and opens
the editor's 一键复刻 preset (services/hot-import.ts): 869,562 B. 845 -> 850 KiB.
一键复刻 writes a shot-by-shot description from the original (title, caption,
length) with the chat model, and the remake page shows the original's
length with a note past 15 s, closest supported length: 873,459 B. 850 -> 853 KiB.
一键复刻 after Clipcat: the video model's breakdown (services/hot-breakdown.ts),
the user's own product / person pictures (pages/remake/pictures.ts) and a
breakdown-driven brief (pages/create/remake-brief.ts): 881,199 B. 853 -> 861 KiB.
一键复刻 as a queued task: the remake page submits it, the task page shows
its stages and 去复刻 (pages/task-detail/remake.ts): 882,689 B. 861 -> 863 KiB.
生成同款 straight from the task page: model and length picked for the
reference video, description built from the breakdown, one points
confirmation (pages/task-detail/remake.ts): 887,029 B. 863 -> 867 KiB.
剧情带货 / 探店 presets: 热门案例 from the hot feed, a picture entry and 清空
(pages/create/feature-cases.ts): 891,513 B. 867 -> 871 KiB.
Feature pages after the reference screenshots: picture-style cards (OSS
art), text examples, 清空, two-column option tiles and switches; 证件照
sizes: 898,106 B. 871 -> 878 KiB.
Interface-first feature pages do their real part: uploads into the user's
materials with progress and thumbnails, option sheets, and required-input
checks before 即将开放 (pages/feature/actions.ts): 904,380 B. 878 -> 884 KiB.
DeepSeek / 豆包 on the Agent: model chips, the 按量 per-turn price above
the composer (pages/agent/models.ts) and the 按量 confirm wording: 909,645 B.
884 -> 889 KiB.
Agent 创作项目: project bar and sheet, materials, the 创作方案 card and
generation cards, project-scoped history (pages/agent/*, services/agent.ts,
utils/agent-plan.ts): 936,004 B. 889 -> 915 KiB.
Agent review: plan text for 复制, per-skill guidance in an empty project,
keeping signed material links across visits: 937,175 B. 915 -> 916 KiB.
Agent colour pass: skill photos on the project bar, sheet and empty
project, plan covers and shot thumbnails from the project's materials,
highlighted add buttons: 942,173 B. 916 -> 921 KiB.
Agent polish: plan versions with old ones collapsed, the points on
确认生成, per-skill examples and follow-ups, generation status chips,
正在写方案 hint: 947,762 B. 921 -> 926 KiB.
Agent user pass: projects named after their first plan, confirm before
removing a material, several pictures per pick, long-press preview, a
note when the chat model cannot see pictures: 951,470 B. 926 -> 930 KiB.
Agent output handling: ```json and repeated plan blocks, cut-off or
malformed plans flagged with 重新整理, Chinese plan values, Markdown-free
prose, mentions renumbered to the materials sent, richer generation
cards: 955,739 B. 930 -> 934 KiB.
Agent: earlier plans open and can be used (用这一版生成); short screens
fold the materials strip into one line: 958,405 B. 934 -> 937 KiB.
Agent: 新建 back to the skill picker beside 切换, empty project list hint:
959,678 B. 937 -> 938 KiB.
Loading page for slow first loads (components/page-loading) on eight
detail pages and hot video search, slow-network line on list skeletons:
962,454 B. 938 -> 940 KiB.
Loading on the remaining slow waits: 授权开通, 登录, 分享作品, 文案提取,
优秀作品, the Agent picker (with retry; skills listed before sign-in):
964,151 B. 940 -> 942 KiB.
Faster Agent replies: only named pictures are sent, 1.5 s checks while
a reply is coming, waiting seconds shown: 965,950 B. 942 -> 944 KiB.
Raises from 944 KiB on (Agent streaming, 一键复刻, AI试衣, Codex art,
功能使用, feature examples …) are listed one by one, each with its
reason and measured size, in docs/miniprogram-invite-code-budget.md.
Latest: payment safety review — logout keeps the per-user pending lock,
one purchase per session, signed orders are not reported as submitted, a
waiting order is re-checked, server-side expiry (services/payment.ts,
pages/wallet/checkout.ts): 1,120,074 B. 1091 -> 1094 KiB.
Release compliance: public user agreement / privacy policy rendered from
server data, real customer-service and complaint actions, and legal links
on login, activation and settings pages; the mini-program filing number is
shown in settings and legal contacts: 1,127,249 B. 1094 -> 1101 KiB.
Reviewed ordinary-signup path: the activation page exposes the server
switch and a session-safe direct-registration action while preserving
invite priority: 1,128,318 B. 1101 -> 1102 KiB. See
docs/open-signup-budget.md.
Production review routing then removed the legacy automatic trial-debug
gate: trial/review and release use HTTPS production, development stays on
test. Combined size: 1,127,163 B. 1102 -> 1101 KiB.
Privacy review correction: shared unchecked consent control, readable legal
links, and hard guards for WeChat phone, fallback WeChat and SMS login:
1,130,936 B. 1101 -> 1105 KiB. See docs/privacy-consent-budget.md.
Legal review availability: complete service agreement, privacy policy and
support contacts are bundled as an offline fallback, so a transient API
failure cannot render a blank legal page: 1,138,567 B. 1105 -> 1112 KiB.
See docs/legal-offline-budget.md.
Consent alignment: anonymous visit IDs, device platform and feature-click
beacons now stay off until the user enables detailed statistics:
1,138,864 B. 1112 -> 1113 KiB. See docs/privacy-consent-budget.md.
Public shared works add a visible AI-generated label and complaint entry:
after legal pages stop making runtime requests, 1,139,124 B, still within
the reviewed 1113 KiB ceiling.
Visitor admission keeps every page readable while write/paid operations
fail closed on the server: 1,139,269 B, still within 1113 KiB. See
docs/visitor-access.md.
Test experience builds again isolate the HTTP test API and gate their first
requests on automatic trial debugging: 1,140,339 B. 1113 -> 1114 KiB. See
docs/trial-debug.md.
Activation polish groups consent and login in one compact surface, scales
the brand hero and adapts short/narrow phones: 1,141,829 B. 1114 -> 1116 KiB.
Activation UI pass: a small custom consent check and tall-phone spacing:
1,143,104 B. 1116 -> 1117 KiB.
替换 for references: swap a picture in place so @图片N keeps pointing at
it (create page, its viewer and ×, template slots, Agent attachments):
1,149,730 B. 1117 -> 1123 KiB.
Virtual-payment recovery: issued orders no longer show an unusable pay
countdown, and an explicitly confirmed unpaid order can release the local
checkout lock while remaining queryable: 1,151,143 B. 1123 -> 1125 KiB.
Legacy-release capability negotiation keeps visitor browsing and new video
billing models away from clients that cannot render them: 1,152,471 B.
1125 -> 1126 KiB.
生成同款 takes its description and the original's size from the server,
keeps the original's ratio, guards swaps and offers 重新拆解; 优秀作品 keeps
its list after a preview: 1,157,348 B. 1126 -> 1131 KiB.
A breakdown not read for the network offers 重新读取: 1,158,836 B. -> 1132 KiB.
Agent box limit from 模型管理 (1,159,268 B, 1133 KiB); 20,000 limits, bound swaps, 重新拆解, swap looks: 1,162,276 B. -> 1136 KiB.
Agent materials kept right (ordered saves, mentions, model fit, retry): 1,166,272 B. -> 1139 KiB
plan resolution/length/ratio kept or nearest, said and asked: 1,170,192 B. -> 1143 KiB
Agent @ 引用: 1,177,737 B. -> 1151 KiB
approved short-video player, API validation and signed-URL refresh: 1,181,850 B. -> 1155 KiB
时长 asked when the prompt says another length: 1,184,810 B. -> 1158 KiB
shared creation modules in the main package, subpackage preloads, player back bar, nav titles kept clear of the capsule: 1,186,276 B. -> 1159 KiB
账号密码登录 and 设置 › 登录密码, 修改 by SMS code (微信审核): 1,196,937 B. -> 1169 KiB.
every video on the approved plugin's page (微信审核: video-cover, playVideo, player hand-over): 1,200,565 B. -> 1173 KiB.
优秀作品 ten at a time, the next ten on scrolling: 1,202,434 B. -> 1175 KiB.
TEMPORARY 体验版 layout switch in the video player (finding why the plugin's progress bar does not drag; back to 1175 KiB when removed): 1,203,537 B. -> 1176 KiB.
登录页 redone: one centred column mid-screen, the heading names the way in, 其他登录方式 as round icons, the agreement with its links at the foot: 1,205,907 B. -> 1178 KiB.
体验版 layout switch removed (the plugin's progress bar does not drag in any layout; plugin 1.0.0 -> 1.0.1): 1,204,745 B. -> 1177 KiB.
Agent 确认生成 picks the model fitting the plan (its length, then resolution and ratio; a 30-second plan a 30-second model, a shorter one a 15-second model), the card's pick kept to its plan; a reference video longer than a model takes is refused before submit, as the server does: 1,207,093 B. -> 1179 KiB.
Agent 确认生成 says what it makes before it does: model, length, resolution, ratio, the pictures and videos sent (with their lengths) and the model's reference video limit, on the plan card and in the one points dialog (free generations confirm too): 1,210,626 B. -> 1183 KiB.
Agent model choice heeds each model's own limits: resolutions as its 全能参考 mode offers them, the nearest length when none makes the plan's, models under 15 s as the 15-second tier, the Agent's 720p / 2K when a plan names none, why none fits on the card with the project's 视频N (a prompt's length is left to the model): 1,212,385 B. -> 1184 KiB.
Review fixes: 方舟 Seedance's reference videos counted together, 一键复刻's original spared the length check (it is cut), the card's pick kept with its own plan, a late quote never overwriting a newer one, hidden-resolution models ranked by what they send, models listing no lengths last, the confirm dialog scrolling between title and buttons: 1,214,063 B. -> 1186 KiB.
Agent, as a user sees it: 确认生成 on a plan that cannot be made says why in a dialog (not a cut-off toast); the card sums up more than four references ("图片1、图片2、图片3 等 6 张"), the dialog lists them all: 1,214,664 B. -> 1187 KiB.
上滑加载更多 that did nothing: the end of 优秀作品 and of the 模板 list watched (utils/end-watch) so a reach-bottom lost during a load (a filter or category just chosen) still loads, a short list fills on, and the line can be tapped (a failed batch waits for the reader, not a loop): 1,217,165 B. -> 1189 KiB.
Every picture and video confirmed before it is made, free ones too, in one dialog (创作, Agent, 做同款, 生成同款, 重新生成, AI 生成服装): 确认生成视频 / 图片, the points, a 生成参数 panel (model, length, resolution, ratio, quality, references by number with video lengths) and a 积分 panel, notes in amber (services/generation-confirm, model-names; ui-dialog caption, groups, notes above the panels, a footer line kept above the buttons, a compact head, the middle scrolling with a fade only while more follows; videos one per line, pictures four to a line, the balance as before → after; docs/generation-confirm.md): 1,227,501 B. -> 1199 KiB.
确认生成's reference pictures and videos small beside their names (a video's cover with a play mark), a tap showing a picture whole (the row's others to swipe to) or a video in the approved player; ui-dialog's panel styles split out (panels.wxss) under the 300-line limit: 1,231,305 B. -> 1203 KiB.
Review fixes: the 模板 list ends on an empty or repeated page (a template published meanwhile no longer makes it ask on for ever), a failed category never brings the old one's next page, and each view's end is watched again once it is back at its own scroll (back mid-load, or switching 模板 / 优秀); the confirm's fade measured again after the dialog's pop, the model never named by its id, settings a model hides not shown: 1,232,790 B. -> 1205 KiB.
A message too long for a toast (two short lines, the rest cut with "…", e.g. 「…Sd 2.0 fast 特价2 最长只能…」) is read whole in a dialog (utils/ui error → services/dialog tell; never closing a confirm open on the page), <ui-dialog> mounted on the 17 pages that show errors without one, and a reference video longer than the model takes refused before it uploads: 1,234,490 B. -> 1206 KiB.
The Agent composer becomes the thumbnail editor (components/prompt-editor): a picked @图片N / @视频N shows as its picture in the box, the message still plain text; the editor gains `grow` (one line to five, measured from a hidden copy laid out alike, since an <editor> cannot grow with its text), and the composer's focus/caret commands give way to its focus state; one long message read at a time per page (another meanwhile is a toast): 1,236,491 B. -> 1208 KiB.
A 按次 video model (the catalog's perRequest, from the server's own pricing) starts the create editor at its longest length, others at their shortest; a length the user set (the slider, the prompt's, a case, a draft) is kept across models (services/creation/models editorSettings, durationChosen): 1,237,295 B. -> 1209 KiB.
Agent 停止 stuck after a reply: a burst still being typed out when the reply ended marked it as being written again, and the send button stayed 停止 for good (tapping it did nothing); typing now stops once the list has the reply finished, every look rechecks the button, leftover reading/typing ends with nothing being written, and 停止 with nothing being written brings 发送 back: 1,238,143 B. -> 1210 KiB.
AI混剪 opens (rendered on the server): the mix page reads GET /mix/config (lengths, frames, relay 配音 models and voices; /config's mixAvailable stays false for 1.0.3), its slider steps through the lengths on offer, 再编辑 restores a mix job's own choices, and 开始混剪 submits one kind "mix" job through the price confirmation (pages/mix/submit.ts); 语音转文字, AI 改写 and 自动识别镜头 are not offered yet: 1,242,905 B. -> 1214 KiB.
AI混剪 语音转文字: the tile shows where GET /mix/config offers it (火山语音识别 set up), keeps the videos' own sound and excludes AI 配音 (either way round; turning 原声 off turns it off), lets 自动字幕 go without a script (the subtitles are what is said), and goes with the job (mix.transcribe); its mic glyphs are back: 1,243,899 B. -> 1215 KiB.
AI混剪 AI 改写文案: where GET /mix/config offers it (a chat model set up), 「AI 改写 ›」 beside 文案与配音 sends the text and the chosen length to POST /mix/rewrite and puts the spoken lines in its place (pages/mix/rewrite.ts); 撤销 brings back what was written until the next edit, and an edit made while it runs wins; the 自动字幕 note says how the subtitles are timed (what is said / with the 配音 / over the cut): 1,245,870 B. -> 1217 KiB.
AI混剪 批量多版本: where GET /mix/config offers it (maxVariants), 生成数量 1 / 3 / 5 条 under the settings; the price of all versions is confirmed once (confirmBudget count: 生成数量 row, the balance checked for all) and each version goes as its own job with the submission's batch and its place (services/jobs submitBatch; a retry reuses every key), then 任务 opens: 1,248,679 B. -> 1220 KiB.
AI混剪 按文案配画面: the tile shows where GET /mix/config offers it (视频理解 and a chat model set up), goes with the job (mix.arrange), needs the script (按文案配画面需要填写文案) and excludes 语音转文字 either way round; a draft restores it, and a server that no longer offers it turns it off; a batch remembers the versions already sent (a retry or a new price goes on from the rest): 1,249,773 B. -> 1221 KiB.
AI混剪 字幕样式 and 去掉停顿和口癖: with 自动字幕, where GET /mix/config lists captionStyles, a 字幕样式 choice (白字黑边 / 黑底白字 / 黄色大字) goes with the job as mix.captionStyle (an older server gets none); the 去掉停顿和口癖 switch under 语音转文字 (mix.trim): 1,250,993 B. -> 1222 KiB.
One device per account: a session ended by a sign-in on another device (401 SESSION_REPLACED) is cleared like an expired one and says the server's words (账号已在其他设备登录，请重新登录) instead of 登录已过期 (services/errors.ts sessionEnded, requests and uploads; the access check on return says it too): 1,251,699 B. -> 1223 KiB.
AI混剪 review fixes: 开始混剪 waits for AI 改写; 再编辑 of a job without music restores the default volume; the 生成数量 follows a smaller maxVariants; restoring materials resets 上传中 (shared editor helper); newer choices (transcribe, trim, arrange) are sent only when on, so an older server still accepts the job; the mix price reads 按秒 per version; a tap before the config loads says 正在加载 or the load error; the one-device notice is shown once by whichever request learns it (services/session-notice.ts): 1,253,057 B. -> 1224 KiB.
Video lengths past 30 s (a relay model such as HappyWan makes 45 s): the create page offers a model's lengths up to 120 s (server core.MaxVideoSeconds); an Agent plan's length is no longer than the longest the video models are configured with (services/model-names longestVideo, 120 before the config is read), and 生成同款 writes for the model's own length (no longer than that longest when it lists none); the Agent page shows its plans again as soon as the models arrive: 1,254,159 B. -> 1225 KiB.
我的作品 as materials: a picker page (pages/work-picker: the user's finished pictures and videos from GET /works/materials, 全部/图片/视频 tabs, numbered picks up to the room left, 添加 hands them back) opened from 创作's 添加参考 sheet (a 从我的作品选择 row under the tiles), AI混剪's 添加素材 and the Agent's 图片/视频 (WeChat's sheet: 从手机相册选择 / 从我的作品选择); picked works join as uploads would, each checked the same way (utils/work-picker, services/creation/work-references): 1,268,999 B. -> 1240 KiB.
录音 for a reference audio: 创作's 音频 tile offers 录音 or a file; a recorder sheet (components/audio-recorder: MP3, stops itself at what the model still takes, refuses under 2 s, plays back, 重录 / 使用) and the audio length rules (services/creation/references audioLengthError / audioRoom: each 2 s up to the model's limit, all together within it; services/creation/record-reference); the privacy policy names the microphone; review fixes: the 我的作品 picker loads more (and follows a page with few tiles), goes back once, says a failed load-more; the recorder stops on hide or a call, 使用 once, its player destroyed, lengths allowed 0.3 s for an MP3's padding: 1,284,903 B. -> 1255 KiB.
The app's own dark choice sheet (components/choice-sheet, services/choice) instead of WeChat's white action sheet: 音频 asks 录音 (longest and shortest the model allows) or 选择音频文件, AI混剪 and Agent ask 从手机相册选择 or 从我的作品选择, each with an icon and a line under it; a page without the sheet still asks with WeChat's: 1,290,492 B. -> 1261 KiB.
Smoother picker and recorder: the 我的作品 picker keeps each tab's list (switching back shows it at once, no reload) and appends a page more by its new tiles only, a light buzz on a pick; the recorder's bar is one CSS transition over the length allowed and its clock is set once a second (not every 0.1 s), the screen stays on while recording, a light buzz at start and end: 1,291,976 B. -> 1262 KiB.
Lighter lists: the 我的作品 picker asks 12 works a page (a work can hold several pictures), follows a thin page at most 3 times, and a pick sends only the tiles whose number changes (no whole-grid redraw); pictures in 创作's reference strip, AI混剪's materials, the Agent's attachments and @ row, the prompt's inline @图片 and the 确认生成 sheet show the server's scaled cover (640, server signedAsset) instead of the original, lazy-loaded where they scroll: 1,292,652 B. -> 1263 KiB.
UI fixes from a user's look: the 我的作品 picker shows a work whole on a long press (a picture large, a video in the player), says 上滑加载更多 / 已经到底了 under the list as the other lists do, a 9-tile skeleton, its pick number centred; the choice sheet dims a row that cannot be used now (录音 with the audio limit reached; a tap still says why); the recorder sheet does not close on a tap outside while recording: 1,293,549 B. -> 1264 KiB.
Also UI consistency (the choice sheet uses 添加参考's source-row, dark text on the brand colour, 20 px page sides, pressed states). 我的作品 within the model's 后台 limits: 创作 hands the picker what the model still takes of each type (services/creation/references referenceRoom: how many, how large, how long a video, from the same rules referenceError checks, typeLimits) and offers no type it takes no more of; the picker greys works too large or too long (the reason on them, said whole on a tap) and the rest of a type once the model takes no more of it: 1,297,818 B. -> 1268 KiB.
A pick past the model's count says the limit, how many are in and how many more (超过上限：模型最多 16 张图片，已有 4 张，还能选 12 张; the picker is told each type's limit), and 已选 x / y counts no more than the types take together: 1,298,539 B. -> 1269 KiB.
Review fixes for the picker's limits: the reference videos' total (火山方舟 Seedance's own and the 后台「参考视频总时长」, now also checked in 创作 as the server does: referenceError) is handed to the picker as the seconds left; a video longer than that greys (超出总时长) and one that would pass it beside those picked is refused saying the seconds left; a total used up is said without opening; works the page has already (创作, AI混剪, Agent) show 已添加 and cannot be picked twice (their ids handed over as it opens, utils/work-picker takeAdded); each limit read on its own; 59.6 s reads 1:00; a list left while filling goes on and its note loads more on a tap: 1,302,380 B. -> 1272 KiB.
Recording privacy declaration: `app.json` explains `scope.record`; a missing WeChat platform privacy declaration is distinguished from a user denying the microphone and tells the operator what is missing, with synchronous start failures reset safely: 1,303,122 B. -> 1273 KiB.
An audio reference in 创作's strip shows a speaker and its length (utils/mentions.wxs length) instead of a stretched file glyph; a tap opens the 录音 sheet on it (services/creation/record-reference reviewAudio): played with the bar following the playback, 完成 keeps it, 重录 records one in its place within what the model takes beside the other audio; a playback that fails is said, a paused one goes on, the time reads where it is of the whole, heard with an iPhone's mute switch on; 重录 only while the references can change and the model takes audio; 任务详情 plays a reference audio in the same sheet (listening only, a speaker on its tile): 1,308,523 B. -> 1278 KiB.
Audio in Agent projects: an 音频 button (shown while a video model takes reference audio: pages/agent/audio audioLimit) asks 录音 (the recorder sheet, up to the longest any model takes) or a file; audio joins as a picture or video does (materials join), numbered 音频N, a speaker on its tiles, a tap listens (the recorder, listening only), 替换 a file; plans' @音频N are sent renumbered to a model taking audio within its lengths (and not alone where the model needs a picture or video: referenceError withOthers), the card and confirm say the audio and the model's limit, a plan no model can make names the audio as the project does; audio alone asks how to use it; 创作 removes and clears @音频N with its audio; the client says agent-audio-v1: 1,316,955 B. -> 1287 KiB.
按住说话 in the Agent: a microphone toggle beside the input (shown while the server's 豆包语音 is set up: config voiceInput) turns it into a hold bar (components/voice-input: up to a minute, 16 kHz MP3, slide up to cancel, a panel with moving bars, the time and the seconds left); the words come back from POST /speech/transcribe (services/request sendFile, shared with upload) into the input to read before sending; the microphone is shared by the 录音 sheet and voice input (services/microphone); held, the page dims, a brand bubble with an 18-bar wave sits above the bar and a × above it to slide to (positions measured from the bar), red past the line with a buzz, the toggle waits while words are on their way; review fixes: the microphone is asked for before a press records, a stop asked before the recorder started is sent once it starts, a dropped recording's stop is swallowed (a new one waits for it), only the finger holding the bar counts, the cancel line is over the bar where the × is, the minute ending over the × cancels, text put in from elsewhere brings the keyboard back: 1,335,585 B. -> 1305 KiB.
Second review of 按住说话: the microphone is taken back when WeChat never answers a start or stop (3 s), a late stop after an error is no one's; a second finger lifting leaves the recording alone; voice switched off on the server brings the keyboard back; the send button hides while an unseen draft would go; words trimmed by character; the 录音 sheet says 录音还在结束; 45 s for the words to come back: 1,337,043 B. -> 1306 KiB.

Agent 语音输入优化：修复小图标轻点/长按冲突（180ms 防抖区分轻点切模式与直接按住录音，已授权时同步起录）、输入区隐藏保持宽度防多行高度塌陷、WebSocket 提前结束定时器与断线兜底，语音模式隐藏发送键并对齐 40px 胶囊布局。引用源码 LF 归一化估算为 1,341,511 字节（未引入新依赖），预算从 1306 KiB 调整为 1311 KiB。

Agent 复制、编辑和生成共用同一份提示词，保留人物与素材的对应关系。分镜已有的时间段按数字范围识别，只补缺少的台词或素材。LF 归一化引用源码估算从 1,342,432 字节增至 1,342,706 字节，增加 274 字节，预算从 1311 KiB 调整为 1312 KiB。
一键复刻 edits the original when it replaces someone or something: 调整后再生成's brief asks for 编辑@视频1 (what changes, the rest kept, a 【人脸参考】 per person, only where the replaced ones appear and the lines said, no storyboard retold) and the editor's opening draft says the same; a remake replacing nothing stays a remake from the reference; also microphone.ts without ||= (older base libraries): 1,344,028 B. -> 1313 KiB.
Agent skills: a skill row above the composer (the main skill, its assists with ×, 增强) and a 选择技能 sheet (main skills as cards, one chosen; up to three assists as checks), saved to the project (PUT skill / assists) and read every turn; each skill's intro, placeholder, examples and follow-ups come from the server; the 一键复刻 skill reads a pasted Douyin link into the project first (pages/agent/link: /hot/link, the import, its asset) and sends the words left; agent-skills-v2; review fixes: a share text's boilerplate dropped (only the user's words sent), a link read for a project left meanwhile sends nothing, a chat model that cannot take a video is said first, quick skill taps keep every choice (a save brings back only the version; a failure puts back only its own change), a skill's quick revisions merged with the plan's, a project still named after any skill takes its first plan's title: 1,359,076 B. -> 1328 KiB.
Agent skills redesigned: the main skill is the composer's first tool (its colour tile, name, ▾, a divider before 图片/视频/音频), assists as small cyan tags under it with ×; the 技能 sheet shows creation types as two-column cards each with its own gradient tile and a one-line hint, assists as lighter cards that tick, a count of those chosen; the empty page's starters and the project sheet use the same tiles: 1,361,464 B. -> 1330 KiB.
Skills of one kind (as Claude's Skills): no main and assist; a project pins up to three, browsed by category (创作、复刻、图片、提示词、运营、平台), ticked in the sheet with how to use each underneath, the same tips in an empty project; the composer's 技能 shows the pinned tiles stacked, more than one as tags with ×; a reply's 「已使用」 line shows as tags (utils/chat takeUsed); 抖音助手 (account analysis) joins; the sheet tells how to use the skill just pinned: 1,365,971 B. -> 1334 KiB.
```
抖音链接助手 joins (its gradient tile; a bare link is taken apart and its prompt reversed instead of remade); a video in an Agent project (one read from a link too) can be saved to the album: tapping it offers 播放 / 保存到相册 (utils/save-video fetches the asset's address afresh): 1,367,985 B. -> 1336 KiB.
Agent guidance: a reply's closing 「接下来：A｜B｜C」 line (asked of projects that pin skills) shows as buttons under the newest reply, also without a plan (utils/chat takeNext, held back while written); a suggestion tapped after a pasted Douyin link keeps the link: 1,369,325 B. -> 1338 KiB.
Agent skills regrouped by the problem they solve (11 categories from the server's order, 25 skills: 开箱种草、剧情带货、漫画演绎、广告大片、产品展示 join; 拆解反推 and 账号拆解 renamed), each category's name followed by what its skills give (生成视频 / 生成图片 / 回复文字 / 配合其他技能 / 视频或图片), their tones: 1,371,029 B. -> 1340 KiB.
Agent 技能选择改为按类型筛选和分类下拉，分类、技能选项和输入框按技能 ID 共用封面。引用源码估算从 1,371,029 增至 1,372,644 字节，预算从 1340 调整到 1341 KiB。Agent 分包新增的本地合图 skill-frames.jpg 为 80,424 字节，单独检查图片大小，微信最终包以上传报告为准。
Agent 新建页复用技能封面，按最近项目提供快捷入口，按附件和链接提示下一步、填入可编辑草稿，并保护上传和技能保存期间的输入。引用源码估算从 1,372,644 增至 1,385,222 字节，预算从 1341 调整到 1353 KiB。未新增图片或第三方依赖，微信最终上传包另验。
Agent 一键复刻复用已有视频拆解接口，新增多主体选图、原片切换、重试和按项目素材编号生成替换指令。引用源码估算从 1,385,222 增至 1,402,705 字节，预算从 1353 调整到 1370 KiB。未新增图片或第三方依赖，微信最终上传包另验。
Agent 按顺序保存技能并在发送前等待确认，区分账号与作品链接，避免给原片编辑和已按镜头编号的提示词重复追加预览分镜。引用源码估算从 1,402,705 增至 1,404,725 字节，预算从 1370 调整到 1372 KiB。微信最终上传包另验。
Agent 复刻按确认的原片和替换图筛选附件，区分文案、诊断和风格请求，保护切换项目或修改链接后的新草稿。引用源码估算从 1,404,725 增至 1,406,416 字节，预算从 1372 调整到 1374 KiB。未增加依赖和图片，微信最终上传包另验。
Agent 兼容性回归修复了旧 JS 引擎缺少 flatMap 和 matchAll 时的启动与分镜解析，增加了项目草稿隔离、表情字数校验、长提示词解析和小屏附件滚动，复用业务按钮样式。引用源码估算从 1,406,416 增至 1,411,914 字节（增加 5,498 字节），预算从 1374 调整到 1379 KiB。无新增运行时依赖或图片，微信最终上传包另验。
Agent 视频后期新增一键配字幕，复用混剪分包、作品选择、视频播放与积分确认，增加字幕校对、样式预览和再次编辑。引用源码估算从 1,411,914 增至 1,432,970 字节（增加 21,056 字节），预算从 1379 调整到 1400 KiB。无新增依赖或图片，微信最终上传包另验。
Agent 输入框在已有对话和附件时仍显示最近固定的技能用法，并按缺少的素材提示下一步。引用源码估算从 1,432,970 增至 1,434,841 字节（增加 1,871 字节），预算从 1400 调整到 1402 KiB。无新增依赖或图片，微信最终上传包另验。
Agent 视频后期增加六种声音工具，混剪分包共用声音编辑页、台词和音轨校验，支持从视频卡片打开和任务再次编辑。引用源码估算从 1,434,841 增至 1,460,311 字节（增加 25,470 字节），预算从 1402 调整到 1427 KiB。未新增运行时依赖和图片，微信最终上传包另验。
Agent 视频去字幕新增混剪分包编辑页、选帧对比、选框和时段调整，复用视频选择、积分确认及任务详情。引用源码估算从 1,460,311 增至 1,482,130 字节（增加 21,819 字节），预算从 1427 调整到 1448 KiB。未新增依赖和图片，微信最终上传包另验。

一键复刻在任务详情内完成提示词准备、AI 优化报价与确认、手动编辑和视频参数调整。两个入口共用提示词编写模块，删除跳转草稿的旧代码。引用源码估算从 1,478,399 增至 1,496,337 字节（增加 17,938 字节），其中第三方依赖仍为 200,161 字节。源码预算从 1448 调整到 1462 KiB。新增逻辑主要位于任务详情分包，未引入依赖或图片，微信最终包体以上传回执为准。

Agent「一键复刻」复用创作页的原片准备、任务详情和生成确认，移除了重复的主体弹窗、分镜请求及样式。两个入口之间只传原片、候选图片和补充要求。引用源码估算从 1,496,337 降至 1,487,183 字节（减少 9,154 字节），第三方依赖不变，源码预算由 1462 收紧至 1453 KiB。微信最终包体另验。

创作页输入框左下角新增「优化提示词」：和一键复刻任务页的「AI 优化」、AI写剧本一样作为对话任务提交（/api/jobs 报价、确认、扣积分；单独的 purpose 与待确认记录，不带对话历史），优化规则随小程序发送；结果必须保留全部 @素材引用、不能是被截断的回复，否则不替换，改完可「撤销」；优化期间改了提示词或切换了类型，结果回来时先问是否替换；生成和 AI写剧本 先等优化完成；没有上架的对话模型时不显示，一键复刻不显示（pages/create/optimize.ts）。按钮和字数单独一行（44px 点击高度，输入框整体加高 20px）。引用源码估算从 1,487,183 增至 1,496,075 字节（+8,892，其中约 3.5 KB 是优化规则文本），预算 1453 KiB -> 1462 KiB。

Agent 本轮增加按用户与项目恢复草稿、生成前状态核对、报价刷新、旧会话重试、项目改名、可访问性与小屏适配。方案和创作页共用按需展开的提示词及素材对应面板，复用现有媒体预览和组件，未增加图片或第三方依赖。相对已提交基线 1,496,075 字节，引用源码估算增至 1,518,583 字节（增加 22,508 字节，其中本轮界面调整前为 1,497,059 字节）。第三方引用源码仍为 200,161 字节。按实测取整将预算从 1462 KiB 调整到 1483 KiB。微信最终上传包以开发者工具回执为准。

Agent 生成模型选择器将弹层移出会话滚动区，保留方案卡入口。共用组件增加当前项定位、选中标记、长名称换行和失效选项保护。引用源码估算由 1,518,583 增至 1,520,970 字节（增加 2,387 字节）。第三方引用源码仍为 200,161 字节，未引入图片或新依赖。按实测取整，预算从 1483 KiB 调整到 1486 KiB。微信最终上传包大小另行核验。

Agent 从精调页返回时只刷新变化字段，同一方案保留规格和已显示的报价，复用有效期内的作品缩略图。引用源码估算从 1,520,970 增至 1,521,557 字节（增加 587 字节），第三方依赖和 1486 KiB 预算均不变。

Agent 选择素材时防止键盘延迟回调覆盖引用，未点选时阻止发送。共用收键盘逻辑后，引用源码估算从 1,521,557 增至 1,521,612 字节（增加 55 字节）。预算仍为 1486 KiB。

Agent 与创作页共用输入位置的素材选择浮层，空输入框增加 @ 和 / 提示。引用源码估算从 1,521,612 增至 1,521,624 字节，预算和第三方依赖不变。

两页共用引用位置、文件顺序和编号校验。修复小屏滚动、键盘回调和素材列表变更后，引用源码估算为 1,521,599 字节，比上一轮减少 25 字节。预算仍为 1486 KiB。

Agent 的引用浮层改为跟随输入栏，创作页保留光标定位。引用源码估算为 1,521,649 字节，增加 50 字节。第三方依赖和 1486 KiB 预算不变。

精简 Agent 技能，复刻流程直接使用服务端分镜，移除单独的提示词改写与计费入口，并修复访客模板页重复加载。引用源码估算为 1,506,815 字节，比上一轮减少 14,834 字节，其中第三方依赖仍为 200,161 字节。预算保持 1486 KiB，微信最终上传包需另行核验。

补记（d1eaf20、e7f40fc、2c39635、6e6febe 未记录）：一键复刻接入视频编辑（原片与计费校验、编辑模型按后台配置筛选、参数弹窗、草稿保护和重试）、恢复 Agent 首页四张创作卡片、修复项目切换与草稿恢复、参考复刻与视频编辑模型分别配置。引用源码估算从 1,506,815 增至 1,520,372 字节（+13,557），仍在 1486 KiB 内。

三轮检查修复：创作页「AI写剧本」「优化提示词」在页面隐藏时不再丢弃已扣费的结果（回到页面再处理，内容有改动时先问是否替换），写剧本时不能点生成；一键复刻只在后台开启且有可用模型时提供「视频编辑」，编辑能力读取失败时显示服务端原因，手改的复刻提示词离开页面前会确认；Agent 方案正文不再被补上带秒数的分镜，「已使用」「接下来」两行能识别 Markdown 写法，「已使用：无」不再显示成标签；新增 utils/when-shown.ts；创作页估价带上生成模式，和确认价一致。引用源码估算从 1,520,372 增至 1,525,238 字节（+4,866），预算 1486 KiB -> 1490 KiB。

文案提取「音频提取」上线（聊天里的 MP3、WAV 上传后由服务端语音识别转文字，微信文件里的音频也走这条路，pages/extract/audio.ts）；Agent 发起的一键复刻把项目和补充要求随准备任务保存，重新打开任务页时恢复（pages/task-detail/remake-origin.ts）；参考视频不足 2 秒在创作页、Agent 和一键复刻上传时提示；隐私政策补充音频与原声识别的说明；复刻还原时按素材 ID 重新对应补充要求里的编号，长音频识别可接着等结果。引用源码估算从 1,525,238 增至 1,534,600 字节（+9,362），预算 1490 KiB -> 1499 KiB。

本地在 `6e6febe` 上增加账号切换、开通后配置刷新、过期素材地址和任务重试保护后，引用源码估算为 1,521,625 字节。同步 `5477cec` 后，复刻页复用任务详情数据类型和素材编号逻辑。合并后的引用源码估算为 1,534,773 字节，比 `5477cec` 增加 173 字节，其中第三方依赖仍为 200,161 字节。沿用 1499 KiB 预算，微信最终上传包大小待上传回执核实。

AI 混剪新增一键成片、独立创作要求、时长上限及按账号和请求保存的重试编号。混剪、字幕和声音工具复用配置读取、素材选择、历史任务恢复和提交逻辑。引用源码估算为 1,534,698 字节，较 `57d1581` 减少 75 字节，其中第三方依赖仍为 200,161 字节。预算保持 1499 KiB，微信最终上传包大小待上传核实。

失败任务页的一键成片重试复用复刻的报价与页面有效性检查。引用源码估算为 1,534,729 字节，增加 31 字节，第三方依赖仍为 200,161 字节。预算保持 1499 KiB，微信最终上传包大小待上传核实。

一键成片收到提交回执后再次核对页面和草稿，清理重试记录失败时保留已接单结果。引用源码估算为 1,534,914 字节，增加 185 字节。第三方依赖仍为 200,161 字节，预算保持 1499 KiB，微信最终上传包大小待上传核实。

Agent、创作和文案提取复用同一套对话模型选择器，支持在豆包和 DeepSeek 分组内切换型号。引用源码估算为 1,534,815 字节，减少 99 字节，其中第三方依赖仍为 200,161 字节。预算保持 1499 KiB，微信最终上传包大小待上传核实。

模型列表与输入栏同步核价，对话断网重试按账号和型号保留请求编号，提取和写剧本共用提交检查。引用源码估算为 1,534,944 字节，增加 129 字节，其中第三方依赖仍为 200,161 字节。距 1499 KiB 预算剩余 32 字节，微信最终上传包大小待上传核实。

对话重试按项目隔离，兼容旧请求编号，已接单回执与本地缓存清理分开处理。引用源码估算为 1,534,958 字节，增加 14 字节，其中第三方依赖仍为 200,161 字节。距 1499 KiB 预算剩余 18 字节，微信最终上传包大小待上传核实。

对话和一键成片共用提交保护，重试按各自草稿保存编号，恢复时检查配乐。创作页复用已有编辑器类型。引用源码估算为 1,534,618 字节，减少 340 字节，其中第三方依赖仍为 200,161 字节。距 1499 KiB 预算剩余 358 字节，微信最终上传包大小待上传核实。

## 2026-12-17 · AI 混剪分镜与多版本

新增分镜预览、镜头编辑与锁定、场景模板、版本选择、批次去重和断网续交及版本回退保护。页面及批量提交逻辑放在已有的 `pages/mix` 分包，复用素材上传、播放、报价和确认组件，没有增加 SDK、图片或字体。LF 归一化的引用源码由 1,534,618 增至 1,559,316 字节，增量 24,698 字节。应用源码 1,359,155 字节，第三方依赖仍为 200,161 字节。按实测向上取整，源码预算从 1499 调整到 1523 KiB。此数字覆盖引用源码和分包，微信最终上传包大小待上传核实。

## 2026-12-17 · AI 混剪场景模式与版本差异提示

分镜「场景」沿用已有的可换行标签，新增种草分享、服装穿搭、美食探店、质感氛围、快剪卡点五种模式及各自的创作要求；分镜预览返回的版本少于所选数量时，按服务端 `notice` 提示差异不足的原因。没有增加页面、组件、图片或字体。LF 归一化的引用源码估算从 1,559,316 增至 1,559,970 字节（+654），第三方依赖不变。预算 1523 KiB -> 1524 KiB，剩余 606 字节。微信最终上传包大小待上传核实。

## 2026-12-18 · Agent 编辑模式

Agent 识别到替换视频里的人物等需求、且项目视频有模型能原生编辑时，方案走编辑模式（服务端在方案里标 `editMode`，旧方案不受影响）：确认生成优先推荐并默认选中支持编辑的模型（选择器标注说明），按 `video_edit` 提交，时长和画幅跟随原片；换成不支持编辑的模型或旧服务端时照旧参考原片生成并说明原因，方案有人脸替换时提醒可能替换不成功。新增 `pages/agent/edit-mode.ts`（取编辑选项、按模型构造编辑请求），方案卡片和确认弹窗相应说明。没有增加页面、组件、图片或字体。LF 归一化的引用源码估算从 1,559,970 增至 1,568,388 字节（+8,418），第三方依赖不变。预算 1524 KiB -> 1532 KiB，剩余 380 字节。微信最终上传包大小待上传核实。

## 2026-12-18 · Agent 编辑模式复查修复

独立复查后修复：编辑能力读取失败时卡片提示重试、确认生成不再悄悄改用参考生成；服务端拒绝编辑报价时换下一个可编辑模型或回到参考生成并写明原因；按模型自身的参考图规则和参数筛选可编辑模型；清晰度取最接近的可编辑档位并提示变化；卡片报价与提交的模型或方式不一致时先重新核价；同一视频的编辑能力只请求一次；编辑方案卡片标题和快捷修改不再显示时长、画幅。模型选择移到 `pages/agent/plan-pick.ts`。引用源码估算从 1,568,388 增至 1,574,459 字节（+6,071），第三方依赖不变。预算 1532 KiB -> 1538 KiB，剩余 453 字节。微信最终上传包大小待上传核实。

2026-12-18 视频创作编辑模式、Agent 方案卡手动筛选、单原片约束与按实际能力重新报价。LF 引用源码估算从 1,574,885 B 增到 1,582,150 B（+7,265 B），预算 1538 → 1546 KiB，无新依赖。微信最终上传包另验。

2026-12-18 复刻、视频创作和 Agent 的字幕选择，任务详情编辑入口和旧提示词兼容。LF 引用源码估算从 1,582,150 B 增至 1,588,671 B（+6,521 B，含引号内对白保护、模型拒绝后重新核价和编辑模式恢复），预算 1546 → 1552 KiB；复用原编辑器及开关，无新依赖。微信最终上传包另验。

2026-12-18 一键复刻优先视频编辑、切换时复用预览与合并进行中的请求。LF 引用源码估算从 1,588,671 B 增至 1,591,571 B（+2,900 B，含原片变更时能力失效与慢网选择保护），预算 1552 → 1555 KiB，无新增依赖。微信最终上传包另验。

2026-12-18 Agent 分消息编号、按 ID 恢复历史引用、区分本轮与上轮素材并在歧义时阻止发送。LF 引用源码估算从 1,591,571 B 增至 1,600,125 B（+8,554 B，含跨轮重发、引用冲突和发送前文件 ID 复核），预算 1555 → 1563 KiB。无新增依赖，微信上传包另验。

2026-12-19 Agent 方案卡必选生成方式、按模式同步提示词，以及 Agent、精调和一键复刻互斥筛选模型。LF 引用源码估算从上次记录的 1,600,125 B 增至 1,601,246 B（+1,121 B，含精调模式传递和提交前复核，较上次生产配置构建 1,600,389 B 增加 857 B），其中应用 1,401,085 B，引用依赖 200,161 B。复用现有模型选择器，移除混合模型列表逻辑，无新增依赖。预算 1563 → 1564 KiB，微信最终上传包另验。

2026-12-19 安卓视频保存。任务详情和 Agent 共用下载、大小复核、重试和独立 MP4 文件清理逻辑，增加微信实时日志，无新增依赖。LF 引用源码估算从 1,601,246 B 增至 1,605,203 B（+3,957 B），其中应用 1,405,042 B，引用依赖 200,161 B。预算 1564 → 1568 KiB。微信最终上传包另验。

2026-12-21 服务商中心增加直属合伙人列表、分页、重试与刷新保护。复用下级服务商卡片，无新增依赖或图片。LF 引用源码估算从 1,605,203 B 增至 1,608,107 B（+2,904 B），其中应用 1,407,946 B，引用依赖 200,161 B。含角色变动、分页人数变化、账号状态展示与登录失效后清空手机号。预算 1568 → 1571 KiB。微信最终上传包另验。

2026-12-23 AI混剪页改版：素材、混剪风格、要求和一个主按钮为主，其余收进「更多设置」；新增风格选择、一句话改方案的快捷项和对应的服务端能力判断。风格图沿用 ui-art 现有图片，不进代码包，无新增依赖。LF 引用源码估算从 1,608,533 B 增至 1,613,346 B（+4,813 B），其中应用 1,413,185 B，引用依赖 200,161 B。预算 1571 → 1576 KiB。微信最终上传包另验。

2026-12-23 AI混剪页动效与方案预演：新增 `pages/mix/stage` 预览组件，按所选风格的节奏、转场、推近和调色播放示例照片、用户素材或整条方案（含字幕样式和逐镜进度条，读素材时显示扫描状态）；方案页每个镜头显示服务端给的截帧画面，次要操作收进「⋯」；底部显示本次最多扣多少积分。组件放在 `pages/mix` 分包内，示例照片沿用 ui-art（不进代码包），无新增依赖。含自查后的修正：离开屏幕或页面时进度条和画面一起停住、改方案后列表高亮跟随预览、读素材的提示自行轮换、无画面的镜头显示黑底。LF 引用源码估算从 1,613,346 B 增至 1,646,191 B（+32,845 B），其中应用 1,446,030 B，引用依赖 200,161 B。预算 1576 → 1608 KiB。微信最终上传包另验。

2026-12-23 AI混剪改为只按所用模型计费：混剪页按配音模型和对话模型的用量显示本次最多扣多少，多版本只算一次配音，「先看方案」显示看方案最多扣多少。无新增依赖。LF 引用源码估算从 1,646,191 B 增至 1,648,414 B（+2,223 B），其中应用 1,448,253 B，引用依赖 200,161 B。预算 1608 → 1610 KiB。微信最终上传包另验。

2026-12-23 AI混剪看方案进任务队列：新增 `pages/mix/plans.ts`、`plan-open.ts`，任务队列和任务详情认识「混剪方案」任务并可打开方案。无新增页面、组件、图片或依赖。LF 引用源码估算从 1,648,414 B 增至 1,652,986 B（+4,572 B），其中应用 1,452,825 B，引用依赖 200,161 B。预算 1610 → 1615 KiB。微信最终上传包另验。

2026-12-23 视频保存：文件已核对完整时，不再因手机读不出视频信息而拒绝保存；相册拒收暂存文件时换用微信临时文件再试一次。无新增依赖。LF 引用源码估算从 1,652,986 B 增至 1,653,763 B（+777 B），其中应用 1,453,602 B，引用依赖 200,161 B。预算 1615 → 1616 KiB。微信最终上传包另验。

2026-12-23 AI混剪接入中转站声音模型：混剪页新增「AI 配乐」（可写要求）和「转场音效」开关并计入预估积分，视频配音效可选「AI 单个音效」「AI 配全片」，背景音乐可选「AI 生成」，描述可由 AI 看画面代写。新增 `pages/mix/score.ts`，无新增页面、组件、图片或依赖。LF 引用源码估算从 1,653,763 B 增至 1,659,615 B（+5,852 B），其中应用 1,459,454 B，引用依赖 200,161 B。预算 1616 → 1621 KiB。微信最终上传包另验。

2026-12-23 声音模型按中转站正式文档接入：「视频翻译配音」新增「AI 整段翻译」（多 7 种语言），「人声伴奏分离」新增「AI 分离」，均默认不选并标明每次积分；「AI 配全片」可以不写描述。无新增页面、组件、图片或依赖。LF 引用源码估算从 1,659,615 B 增至 1,662,130 B（+2,515 B），其中应用 1,461,969 B，引用依赖 200,161 B。预算 1621 → 1624 KiB。微信最终上传包另验。

2026-12-23 声音模型改为按秒计价：混剪页显示每秒或每次积分，声音工具按所选视频时长算出本次积分。无新增页面、组件、图片或依赖。LF 引用源码估算从 1,662,130 B 增至 1,663,111 B（+981 B），其中应用 1,462,950 B，引用依赖 200,161 B。预算 1624 → 1625 KiB。微信最终上传包另验。

2026-12-23 字幕按时间点编辑、声音与字幕页统一：新增画面取时组件（`pages/mix/frame`）和字幕时间轴（`subtitle-lines.ts`），三个后期工具共用 `tool.wxss`，删去各自重复的选片区、底栏样式。无新增图片或依赖。LF 引用源码估算从 1,663,111 B 增至 1,679,671 B（+16,560 B），其中引用依赖 200,161 B 不变。预算 1625 → 1641 KiB。微信最终上传包另验。

2026-12-23 视频截帧：新增 `pages/mix/still` 页（复用 `mix-frame` 取画面组件和 `tool.wxss`），作品详情和 Agent 视频卡片增加入口。无新增图片或依赖。LF 引用源码估算从 1,679,671 B 增至 1,687,601 B（+7,930 B），其中引用依赖 200,161 B 不变。预算 1641 → 1649 KiB。微信最终上传包另验。

2026-12-24 Agent 长剧、后期和「用做好的作品」：视频卡片新增「接着拍、加字幕、配声音、更多」，后期方案卡列出步骤和积分、一次确认；一键工具由 Agent 和作品详情共用（`services/video-tools.ts`），「更多」含调色。无新增图片或依赖。LF 引用源码估算从 1,687,601 B 增至 1,718,929 B（+31,328 B），其中引用依赖 200,161 B 不变。预算 1649 → 1679 KiB。微信最终上传包另验。

2026-12-24 声音、字幕、截帧复查：字幕预览按成片的规则换行并留在画面内，逐句时间的「开始 / 结束」按钮不再串到别的句；粘贴台词的「排到时间轴」移到底栏；识别、取帧或上传期间可以更换视频和切换方式；选视频显示上传进度，过长的在上传前提示；后期失败写明原因并能重试；320 px 小屏和文字按钮的可点范围。处理步骤的名称由卡片和作品详情共用（`utils/reworked.ts`）。三轮复查后另加：选项面板和确认框刚弹出、或价格刚显示出来的 0.4 秒内不把点击当成「已看到价格」；换视频、让 AI 重写前先问；提交后页面在后台时等回到前台再跳转，不会重复提交；已发出的任务先记在本地，列表读不到也不会发第二次；新小程序遇到旧服务端时隐藏用不了的按钮；作品详情「后期」用自己的加载状态。无新增页面、图片或依赖。LF 引用源码估算从 1,718,929 B 增至 1,747,588 B（+28,659 B，含字幕逐句输入时键盘上方留出位置、光标不再跳动，去掉「设为当前画面」），其中应用 1,547,427 B，引用依赖 200,161 B 不变。预算 1679 → 1707 KiB。微信最终上传包另验。

2026-12-25 改横竖屏默认铺满、去掉声音：成片卡片「更多 → 改横竖屏」带 `crop`（画面铺满新比例、裁掉多出的边），提示语随之改写；「配声音」新增一行「去掉声音」（原来的声音全部去掉，不扣积分）；原片复刻模型在没有参考图时不列入一键复刻的编辑模型、Agent 编辑模式提交前说明；同一项一键操作再点一次时按点的内容判重（服务端会把任务改写成从加字幕前的视频重做，存下来的任务和点的不再一样）。无新增图片或依赖。LF 引用源码估算从 1,747,588 B 增至 1,748,420 B（+832 B），其中引用依赖 200,161 B 不变。预算 1707 → 1708 KiB。微信最终上传包另验。

2026-12-25 复刻模式成为独立的方式（用户要求「加一个复刻模式」）：视频创作顶部多一个「复刻模式」标签（有原片复刻模型时才出现，四个标签在窄屏上收起图标），参数里可选「复刻方式」；Agent 方案卡的生成方式由两个变成「参考模式 / 编辑模式 / 复刻模式」三个，服务端为复刻模式出的方案（带 `recast`）直接打开复刻模式并选好模型，提交时带 `recastMode`，方案卡和确认框说明生成较慢；一键复刻的「复刻方式」多一项「原片复刻」。原片复刻模型只列在复刻模式里，编辑模式不再列它们；共用定义放在 `services/recast.ts` 和 `utils/recast.wxs`。无新增页面、组件、图片或依赖。LF 引用源码估算从 1,748,420 B 增至 1,758,389 B（+9,969 B），其中引用依赖 200,161 B 不变。预算 1708 → 1718 KiB。微信最终上传包另验。

2026-12-25 成片后还能继续做（用户要求「生成完成之后」Agent 还能接着处理）：最新一条成片的卡片多一个「一键精修」；「更多」新增「剪掉停顿、加花字、镜像、旋转、倒放、淡入淡出」，「配声音」新增「降噪」，都用现有选项面板，旧服务端不显示这些行。无新增页面、组件、图片或依赖。LF 引用源码估算从 1,758,389 B 增至 1,761,252 B（+2,863 B），其中引用依赖 200,161 B 不变。预算 1718 → 1720 KiB。微信最终上传包另验。

2026-12-25 Agent 方案卡更省事（用户反馈「ui 和逻辑不智能」）：卡片打开就选好推荐的生成方式并显示价格，换人方案用图片显示「谁 → 换成谁」，长提示词收起；下一步按钮点了直接发送，「上传…」直接打开选图并写好怎么用；价格出来后按钮留在画面内；提示词与素材的编号写法改成一眼能懂。回复下面不再把引号里的话列成「复制」条，要拿走的提示词、标题、文案在原位显示成带名称的卡片。删去「已使用」标签及其样式、三个方式按钮的重复写法和一份重复的提示词状态。无新增页面、组件、图片或依赖。LF 引用源码估算从 1,761,252 B 增至 1,763,827 B（+2,575 B），其中应用 1,563,666 B，引用依赖 200,161 B 不变。预算 1720 → 1723 KiB。微信最终上传包另验。

2026-12-28 AI混剪批量参数（客户要求）：手动混剪新增「单段时长」「画面变化」（随机顺序、转场、滤镜、缩放、翻转）、字幕位置、一次最多 10 条，以及按文案写「标题、话题和团购文案」；沿用现有选项样式和弹窗，旧服务端不显示这些选项。新增一个模块 `pages/mix/vary.ts` 和一段模板，无新增页面、组件、图片或依赖。LF 引用源码估算从 1,763,827 B 增至 1,770,415 B（+6,588 B），其中引用依赖 200,161 B 不变。预算 1723 → 1729 KiB。微信最终上传包另验。

2026-12-28 AI混剪素材库（用户要求「先建素材库，切成碎片，再从碎片合成」）：新增 `pages/mix/libraries`（建库、列表）和 `pages/mix/library`（批量上传、抖音链接、切片、整理）两个页面，混剪页新增「从素材库合成」入口；沿用现有卡片、选项和弹窗样式，旧服务端不显示入口。无新增组件、图片或依赖。LF 引用源码估算从 1,770,415 B 增至 1,804,684 B（+34,269 B），其中应用 1,604,523 B，引用依赖 200,161 B 不变。预算 1729 → 1764 KiB。微信最终上传包另验。
