package settings

import (
	"errors"
	"testing"
)

func TestOSSRegionIsAnIDRatherThanAnEndpoint(t *testing.T) {
	g, _ := group("oss")
	for _, region := range []string{"", "cn-shanghai", "ap-southeast-1", "cn-north-2-gov-1"} {
		if err := validate(g, Values{"OSS_REGION": region}, false); err != nil {
			t.Fatal("valid or unfinished configuration rejected", region, err)
		}
	}
	for _, region := range []string{"oss-cn-shanghai.aliyuncs.com", "https://oss-cn-shanghai.aliyuncs.com", "oss-cn-shanghai", "cn-shanghai-internal", "上海", "cn_shanghai", "cn-shanghai--invalid"} {
		err := validate(g, Values{"OSS_REGION": region}, false)
		var invalid *ValidationError
		if !errors.As(err, &invalid) || invalid.Field != "OSS_REGION" {
			t.Fatal("invalid OSS configuration has no field-level error", region, err)
		}
	}
}

// The CDN in front of OSS: a bare domain and a key, both or neither.
func TestCDNDomainAndKeyGoTogether(t *testing.T) {
	g, _ := group("oss")
	for _, v := range []Values{{}, {"OSS_CDN_DOMAIN": "cdn.mbygkj.com", "OSS_CDN_AUTH_KEY": "Abc123456789"}, {"OSS_CDN_DOMAIN": "test.cdn.mbygkj.com", "OSS_CDN_AUTH_KEY": "k9k9k9"}} {
		if err := validate(g, v, false); err != nil {
			t.Fatal(v, err)
		}
	}
	for _, c := range []struct {
		field string
		v     Values
	}{
		{"OSS_CDN_DOMAIN", Values{"OSS_CDN_DOMAIN": "cdn.mbygkj.com"}},
		{"OSS_CDN_DOMAIN", Values{"OSS_CDN_AUTH_KEY": "Abc123456789"}},
		{"OSS_CDN_DOMAIN", Values{"OSS_CDN_DOMAIN": "https://cdn.mbygkj.com", "OSS_CDN_AUTH_KEY": "Abc123456789"}},
		{"OSS_CDN_DOMAIN", Values{"OSS_CDN_DOMAIN": "cdn.mbygkj.com/media", "OSS_CDN_AUTH_KEY": "Abc123456789"}},
		{"OSS_CDN_AUTH_KEY", Values{"OSS_CDN_DOMAIN": "cdn.mbygkj.com", "OSS_CDN_AUTH_KEY": "has-dash-key"}},
	} {
		var invalid *ValidationError
		if err := validate(g, c.v, false); !errors.As(err, &invalid) || invalid.Field != c.field {
			t.Fatal(c.v, err)
		}
	}
}
