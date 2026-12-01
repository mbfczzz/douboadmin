package settings

import "regexp"

// The CDN in front of OSS (OSS_CDN_DOMAIN, OSS_CDN_AUTH_KEY): a bare host
// name, and a URL 鉴权 key as 阿里云 CDN takes it (letters and digits).
var (
	cdnDomainPattern = regexp.MustCompile(`^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,}$`)
	cdnKeyPattern    = regexp.MustCompile(`^[A-Za-z0-9]{6,128}$`)
)

func cdnProblem(v Values) error {
	domain, key := v["OSS_CDN_DOMAIN"], v["OSS_CDN_AUTH_KEY"]
	switch {
	case domain == "" && key == "":
		return nil
	case domain == "" || key == "":
		return invalid("OSS_CDN_DOMAIN", "CDN 加速域名和 URL 鉴权主 KEY 需同时填写，或同时留空")
	case len(domain) > 253 || !cdnDomainPattern.MatchString(domain):
		return invalid("OSS_CDN_DOMAIN", "请填写 cdn.mbygkj.com 这样的域名，不带 https:// 和路径")
	case !cdnKeyPattern.MatchString(key):
		return invalid("OSS_CDN_AUTH_KEY", "URL 鉴权主 KEY 应为 6–128 位字母或数字")
	}
	return nil
}
