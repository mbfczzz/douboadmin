# Android App（微信多端应用）

分支 `doubo-app`。Android App 与小程序是**同一套代码**（`miniprogram/`），用微信「多端应用」编译成 APK；后台、接口、数据完全共用，不另建服务。只做 Android，不做 iOS。

## 怎么区分小程序和 App

- `services/platform.ts` 的 `inApp()`：小程序里始终为 false（条件编译保留 `// #if MP` 块；运行时 `wx.getAppBaseInfo().host.env` 不是 `SAAASDK`）。所有 App 专用行为都先判断它，小程序和单元测试不会走到。
- 只能在 App 里出现的接口（如 `wx.previewMedia` 播放视频）放在 `// #if NATIVE … // #endif` 块里，小程序编译时被去掉；`scripts/video-playback.mjs` 只放行这种块里的代码，小程序仍然只能用审核通过的播放插件。

## App 与小程序的差异

| 能力 | 小程序 | Android App |
|---|---|---|
| 登录 | 微信登录、手机号授权、验证码、密码 | 手机验证码、密码（来源记为 `app`，后台已支持，不调 `wx.login`）；授权开通页的主按钮是「手机号登录」，同样先勾协议，打开验证码登录页 |
| 充值、订单继续支付 | 微信虚拟支付 / 微信支付 | 微信 APP 支付（独立渠道 `wechat_app`，见下文「后台」）；后台未配置时提示到小程序充值；小程序里下的未支付订单提示回小程序支付，反之 App 订单在小程序里提示回 App（服务端也拒绝小程序支付 App 订单）；积分两边通用 |
| 授权开通 | 扫邀请二维码为主 | 默认输入邀请码；扫码未识别时自动转到邀请码（服务端报错照常显示） |
| 作品完成通知 | 微信订阅消息 | 回到 App 时，站内消息比上次多就弹窗「有新消息」，可直达消息通知（第一次只记数不弹） |
| 权限被拒后去设置 | `wx.openSetting` | 手机系统的应用权限设置（`wx.openAppAuthorizeSetting`）；不提示「微信隐私保护指引未声明录音」 |
| 分享作品 | 发给微信好友 + 复制短链 | 主按钮为「复制分享链接」（需配置公开域名） |
| 麦克风（按住说话、录音） | 先申请微信 `scope.record` | 录音器启动时由 Android 自己申请权限 |
| 访问统计 | 记为小程序 | 带 `client: "app"`，后台单独统计 |
| 播放视频 | 短视频插件页 | 系统媒体预览（`wx.previewMedia`，需 Media SDK） |
| 从聊天选文件 | `wx.chooseMessageFile` | 从手机选文件 `wx.miniapp.chooseFile`（回调写法），按扩展名过滤；界面文字「聊天里 / 微信文件」相应改为「手机里 / 手机文件」 |
| 头像 | 微信头像选择 | 相册或拍照（压缩后上传） |
| 订阅通知、微信隐私保护指引、发给微信好友、微信客服、小程序备案号 | 有 | 隐藏 |

## 打包步骤（在 Windows / Mac 的微信开发者工具里）

1. 微信开发者平台开通「多端应用」，创建 Android 应用，拿到包名；准备 Android 签名证书（keystore）。
2. 开发者工具打开 `miniprogram/`，切到 `doubo-app` 分支，「升级为多端项目」，生成 `project.miniapp.json`、`app.miniapp.json`（提交到本分支）。
3. 「详情 → 本地设置」**启用条件编译**：`project.config.json` 已设 `"condition": true`，小程序上传时 `#if NATIVE` 块会被去掉。
4. `project.miniapp.json` 的 Android 扩展 SDK 勾选 **Media SDK**（视频播放、录音）、**Network SDK**（语音实时识别用的 WebSocket；Agent 流式回复用 `wx.request` 分块，不支持时退回轮询）；填写相册、相机、麦克风、存储的权限说明。
5. 「构建 → 打包生成 APK」，选签名证书。每周免费构建 50 次，只改小程序代码可用「打包生成 APK（仅小程序）」不计次。
6. 选文件、视频预览只能装到真机测试，模拟器和移动应用助手里不可用。

## 需要在真机上确认的

- **短视频插件**：`app.json` 的 `package-video` 分包声明了小程序插件。App 里不会进入这个页面，但多端文档没写小程序插件是否影响 APK 构建；如果构建报插件错误，再按工具提示处理。
- **接口地址**：`miniprogram/config.ts` 正式环境是 `https://mbygkj.com`；测试环境是 http 地址，App 能否请求非 https 地址未确认，建议测试也用 https。

## 后台

手机验证码、密码登录本来就支持 `source: "app"`。

**App 充值（微信 APP 支付）**：只新增、不改小程序在用的接口。
- App 请求头带能力 `app-pay-v1`（小程序从不发送）。带它时 `/wallet` 返回 `paymentChannel: "wechat_app"`，`POST /orders` 创建 `wechat_app` 渠道订单（不需要 openid），`POST /orders/{id}/pay` 返回 APP 支付参数（`mchId、prepayId、nonceStr、package=Sign=WXPay、timeStamp、sign`），App 用 `wx.miniapp.requestPayment` 拉起微信。
- 支付通知、查单与小程序共用；回调里 appid 是移动应用 AppID 时记为 `wechat_app` 渠道，不比对 openid。
- 服务器环境变量 `WECHAT_PAY_APP_APPID`：开放平台「移动应用」的 AppID，需与商户号绑定（同一商户号、同一 V3 密钥和证书）。不配置时 App 钱包显示「App 内充值暂未开放…」，与之前一致；误填成小程序 AppID 会被忽略。已有 App 订单后不要删除或更换这个变量，否则这些订单的回调和查单会被拒绝。App 订单的退款与小程序微信支付订单走同一退款接口。

已知限制：微信内容安全检测需要用户的小程序 openid，只在 App 登录、从没用过小程序的用户，提交的文字不会经过微信内容安全检测；补这一项需要新增不依赖微信的审核。

## 一致性测试

`scripts/app-parity.test.cjs` 把 `app.json` 里的每个页面分别按小程序和 App 加载，未登录 / 已登录、空表单 / 填好表单四种状态下执行 onLoad、onShow、onReady 和 WXML 绑定的每个交互，比对接口请求、跳转、提示、弹窗和页面数据；只允许上表列出的差异（App 隐藏的按钮不在这里点，由 `scripts/android-app.test.cjs` 单独测）。`PARITY_REPORT=1` 打印每页点了多少交互、发了多少请求。这是逻辑层面的比对；画面和系统能力（选文件、预览视频、录音、相册、扫码、拨号、画布海报、`<editor>` 输入框）仍需在真机上逐项确认。

## 上架前还要处理（不影响逻辑）

- App 里已隐藏小程序备案号；拿到 APP 备案号后再加回设置页。
- 隐私政策已新增「Android App」一节（`server/internal/api/legal.go` 与 `miniprogram/pages/library/legal-documents.ts` 同步，只增不删）；首次启动隐私弹窗需在 `project.miniapp.json` 的 `mini-android.privacy` 中开启并指向隐私政策。
- 系统推送（App 在后台时通知）需接入多端应用的推送插件，目前只做了回到 App 时的站内提醒。
- 分享到微信好友（`wx.miniapp.shareMiniProgramMessage`）需要开放平台绑定和小程序原始 ID，目前只复制链接。
- 外部链接打开 App（`wx.miniapp.registOpenURL`）、App 内版本更新未做。
- 内容安全：只在 App 登录、从没用过小程序的用户没有 openid，文字和图片不经过微信内容安全，需要后台新增不依赖微信的审核。
