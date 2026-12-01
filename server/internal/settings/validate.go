package settings

import (
	"doubo/server/internal/wecom"
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
)

type ValidationError struct {
	Field   string `json:"field"`
	Message string `json:"error"`
}

func (e *ValidationError) Error() string  { return e.Message }
func invalid(field, message string) error { return &ValidationError{field, message} }

var appIDPattern = regexp.MustCompile(`^wx[0-9a-fA-F]{16}$`)
var mappingField = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,39}$`)
var ossRegionPattern = regexp.MustCompile(`^[a-z][a-z0-9]*(?:-[a-z0-9]+)+$`)

func validURL(value string, query bool) bool {
	u, err := url.Parse(value)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" &&
		u.User == nil && u.Fragment == "" && (query || u.RawQuery == "")
}

func validate(g Group, v Values, production bool) error {
	for _, f := range g.Fields {
		value := v[f.Key]
		limit := 4096
		if f.Kind == "products" || f.Kind == "mapping" || f.Kind == "origins" {
			limit = 65536
		}
		if len(value) > limit || strings.ContainsRune(value, '\x00') {
			return invalid(f.Key, f.Label+"内容过长或格式无效")
		}
		if f.Kind == "secret" && strings.ContainsAny(value, "\r\n") {
			return invalid(f.Key, f.Label+"不能包含换行")
		}
		if f.Kind == "bool" && value != "true" && value != "false" {
			return invalid(f.Key, "请选择"+f.Label)
		}
		if f.Kind == "select" {
			ok := false
			for _, choice := range f.Options {
				ok = ok || choice.Value == value
			}
			if !ok {
				return invalid(f.Key, "请选择有效的"+f.Label)
			}
		}
		if f.Kind == "url" && value != "" && !validURL(value, false) {
			return invalid(f.Key, f.Label+"须为不带账号密码、参数或片段的 HTTP/HTTPS 地址")
		}
		if f.Kind == "origins" {
			for _, origin := range strings.Split(value, ",") {
				if origin = strings.TrimSpace(origin); origin != "" {
					u, err := url.Parse(origin)
					if err != nil || !validURL(origin, false) || (u.Path != "" && u.Path != "/") {
						return invalid(f.Key, "后台来源须为协议、主机及可选端口，多个地址用英文逗号分隔")
					}
				}
			}
		}
	}
	if g.ID == "hot" {
		if v["TIKHUB_API_KEY"] != "" && v["TIKHUB_BASE_URL"] == "" {
			return invalid("TIKHUB_BASE_URL", "填写 API Key 时须同时填写 API 地址")
		}
		if _, err := FeedKeywords(v["HOT_FEED_KEYWORDS"]); err != nil {
			return invalid("HOT_FEED_KEYWORDS", err.Error())
		}
		for _, f := range HotCacheFields {
			if _, err := HotCacheMinutes(f, v[f.Key]); err != nil {
				return invalid(f.Key, err.Error())
			}
		}
	}
	if g.ID == "chat" {
		if _, err := ChatModels(v["CHAT_DEEPSEEK_MODELS"]); err != nil {
			return invalid("CHAT_DEEPSEEK_MODELS", err.Error())
		}
		if _, err := ArkChatModels(v["CHAT_ARK_MODELS"]); err != nil {
			return invalid("CHAT_ARK_MODELS", err.Error())
		}
	}
	if g.ID == "vision" && IsMediaGenerationModel(v["VISION_MODEL"]) {
		return invalid("VISION_MODEL", "视频理解不能使用 Seedance、Seedream 或 multi- 生成接入点")
	}
	if g.ID == "wechat" && v["WECHAT_APP_ID"] != "" && !appIDPattern.MatchString(v["WECHAT_APP_ID"]) {
		return invalid("WECHAT_APP_ID", "请填写有效的小程序 AppID")
	}
	if g.ID == "oss" && v["OSS_REGION"] != "" {
		region := v["OSS_REGION"]
		if len(region) > 64 || !ossRegionPattern.MatchString(region) || strings.HasPrefix(region, "oss-") || strings.HasSuffix(region, "-internal") {
			return invalid("OSS_REGION", "地域请填写 cn-shanghai 这样的 Region ID，不能填写 Endpoint、访问域名或内网地址")
		}
	}
	if g.ID == "oss" {
		if err := cdnProblem(v); err != nil {
			return err
		}
	}
	if g.ID == "virtual" {
		cfg, err := v.Virtual()
		if err != nil {
			return err
		}
		if production && (cfg.SandboxAppKey != "" || (cfg.Enabled && cfg.Env != 0)) {
			return invalid("WECHAT_VIRTUAL_ENV", "生产环境仅支持现网，且须清空沙箱 AppKey")
		}
		if cfg.CustomProductID != "" {
			if _, ok := cfg.Product(cfg.CustomProductID); !ok {
				return invalid("WECHAT_VIRTUAL_CUSTOM_PRODUCT_ID", "请从当前积分套餐中重新选择基础商品")
			}
		}
		if err = cfg.Validate(); err != nil {
			return invalid("WECHAT_VIRTUAL_PRODUCTS", err.Error())
		}
	}
	if g.ID == "notifications" && v["WECHAT_COMPLETION_FIELDS"] != "" {
		var fields map[string]string
		if json.Unmarshal([]byte(v["WECHAT_COMPLETION_FIELDS"]), &fields) != nil || fields == nil || len(fields) > 30 {
			return invalid("WECHAT_COMPLETION_FIELDS", "请填写有效的模板字段映射，最多30项")
		}
		for key, value := range fields {
			if !mappingField.MatchString(key) || strings.TrimSpace(value) == "" || len(value) > 2000 {
				return invalid("WECHAT_COMPLETION_FIELDS", "模板字段名或内容无效")
			}
		}
	}
	if g.ID == "alerts" && v["ALERT_WEBHOOK_URL"] != "" && !validURL(v["ALERT_WEBHOOK_URL"], true) {
		return invalid("ALERT_WEBHOOK_URL", "Webhook 地址须为有效的 HTTP/HTTPS URL")
	}
	if g.ID == "alerts" {
		if key, problem := wecom.Validate(v); key != "" {
			return invalid(key, problem)
		}
		if problem := wecom.WebhookProblem(v["ALERT_WEBHOOK_URL"], production); problem != "" {
			return invalid("ALERT_WEBHOOK_URL", problem)
		}
	}
	if g.ID == "sms" {
		if err := validateSMS(v); err != nil {
			return err
		}
	}
	if g.ID == "relay" && v["RELAY_API_KEY"] != "" && v["RELAY_BASE_URL"] == "" {
		return invalid("RELAY_BASE_URL", "填写 API Key 时须同时填写 API 地址")
	}
	return nil
}
