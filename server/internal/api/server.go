package api

import (
	"context"
	"doubo/server/internal/analytics"
	"doubo/server/internal/arkvideo"
	"doubo/server/internal/audit"
	"doubo/server/internal/billing"
	"doubo/server/internal/core"
	"doubo/server/internal/hotvideo"
	"doubo/server/internal/media"
	"doubo/server/internal/mixrender"
	"doubo/server/internal/partners"
	"doubo/server/internal/payments"
	"doubo/server/internal/relay"
	"doubo/server/internal/settings"
	"doubo/server/internal/speech"
	"doubo/server/internal/store"
	"doubo/server/internal/virtualpay"
	"doubo/server/internal/vision"
	"doubo/server/internal/wechat"
	"doubo/server/internal/wecom"
	"io"
	"net/http"
)

type Config struct {
	// Nil retains the legacy automatic policy for embedded callers.
	SMSVerificationEnabled *bool
	PaymentChannel         string
	RequireActivation      bool
	Production             bool
	DemoLogin              bool
	Storage                string
	AdminUser              string
	AdminPassword          string
	MediaDir               string
	WebOrigin              string
	WeChatCodeVersion      string
	WeChatAppID            string
	WeChatSecret           string
	RelayURL               string
	RelayKey               string
	PublicBaseURL          string
	CompletionTemplateID   string
	CompletionReady        bool
}
type Objects interface {
	Put(context.Context, string, io.Reader, string) error
	URL(context.Context, string) (string, error)
}

// directURL is a stored file for the server's own download: OSS itself,
// never the CDN users are sent to.
func (a *Server) directURL(ctx context.Context, key string) (string, error) {
	if d, ok := a.Objects.(interface {
		DirectURL(context.Context, string) (string, error)
	}); ok {
		return d.DirectURL(ctx, key)
	}
	return a.Objects.URL(ctx, key)
}

type Server struct {
	Integrations *settings.Manager
	Partners     *partners.Service
	Activity     *analytics.Recorder
	Visits       *analytics.Visits
	Hot          *hotvideo.Service
	Vision       *vision.Client // 一键复刻's video breakdown (hot_breakdown.go)
	// ArkVideo generates the fixed Seedance models at 火山方舟 (worker side);
	// the API checks it is set up before taking a job for them.
	ArkVideo *arkvideo.Client
	// MixTools render AI混剪 on this server (FFmpeg); not Ready when absent.
	MixTools    mixrender.Tools
	MixMusic    bool // at least one licensed background track on this deployment
	MixMusicDir string
	boardSlots  chan struct{}
	boardLimit  visitLimit
	// Speech hears the videos' words for AI混剪 语音转文字; nil or no key: off.
	Speech *speech.Client
	// VoiceInputOff hides 按住说话 though Speech is set up (SPEECH_VOICE_INPUT
	// not "on": 流式语音识别2.0 is opened in the console apart).
	VoiceInputOff bool
	// errorRules caches 错误归档 for failure views (error_rules.go).
	errorRules errorRules
	featured   featuredLists // 优秀作品's list, kept a minute (featured_cache.go)
	editors    remakeEditors
	ChatReady  bool              // a DeepSeek or 豆包 API Key is set (服务接入配置 → 对话模型)
	Director   settings.Director // who gets the Agent's loop (agent_director.go)
	// Ask is one text question to that chat model (AI混剪's AI 改写文案).
	Ask func(ctx context.Context, system, user string) (string, error)
	// AskModel is the chat model Ask calls (its price: AI混剪's planning).
	AskModel  func(ctx context.Context) (core.Model, error)
	Billing   *billing.Service
	Pay       *payments.Client
	Virtual   *virtualpay.Service
	Objects   Objects
	Relay     *relay.Client
	Media     *media.Service
	WeChat    *wechat.Client
	WecomHTTP wecom.HTTPDoer // 企业微信通知's robot calls (nil: the default client)
	SMS       SMSSender
	Store     store.Store
	Sessions  *Sessions
	Config    Config
	Mux       *http.ServeMux
	// Audit queues operation logs; nil when the store cannot keep them.
	Audit           *audit.Writer
	statsCache      auditStatsCache
	visitLimit      visitLimit
	clickLimit      visitLimit // 功能使用 taps (clicksPerMinute)
	rewriteLimit    visitLimit // AI 改写文案 per user (rewritesPerMinute)
	transcriptLimit visitLimit
	transcriptSlots chan struct{}
	frameLimit      visitLimit
	stillLimit      visitLimit // 截帧 (video_frame.go)
	frameSlots      chan struct{}
}
type ctxKey int

const identityKey ctxKey = 0

func New(s store.Store, sessions *Sessions, c Config) *Server {
	a := &Server{Store: s, Sessions: sessions, Config: c, Mux: http.NewServeMux(), WeChat: wechat.New(c.WeChatAppID, c.WeChatSecret)}
	a.Relay = relay.New(c.RelayURL, c.RelayKey)
	a.Billing = &billing.Service{Store: s, RequireActivation: c.RequireActivation, BeforePayment: a.paymentAdmission}
	a.Partners = &partners.Service{Store: s}
	a.Activity = &analytics.Recorder{Store: s}
	a.Visits = &analytics.Visits{Store: s}
	a.clickLimit.max = clicksPerMinute
	a.rewriteLimit.max = rewritesPerMinute
	a.boardSlots = make(chan struct{}, 2)
	a.boardLimit.max = 4
	a.transcriptLimit.max = 40 // includes three-second status polls
	a.transcriptSlots = make(chan struct{}, 2)
	a.frameLimit.max = 20
	a.stillLimit.max = framesPerMinute
	a.frameSlots = make(chan struct{}, 2)
	if logs, ok := s.(store.AuditLogs); ok {
		a.Audit = audit.NewWriter(logs, a.auditName)
		a.Relay.Observe = a.modelLog
	}
	a.routes()
	return a
}
