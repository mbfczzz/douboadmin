package main

import (
	"context"
	"doubo/server/internal/api"
	"doubo/server/internal/settings"
	"testing"
)

// A Webhook kept from before saving checked for a 企业微信 robot is never
// sent to in production; a robot's is, and anything goes in development.
func TestProductionNoticesGoOnlyToAWeComRobot(t *testing.T) {
	robot := "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=k"
	for _, c := range []struct {
		production bool
		url, want  string
	}{
		{true, "https://hooks.example.com/alert", ""},
		{true, robot, robot},
		{false, "https://hooks.example.com/alert", "https://hooks.example.com/alert"},
	} {
		app := &api.Server{Config: api.Config{Production: c.production}}
		n := noticeSender(app, settings.Values{"ALERT_WEBHOOK_URL": c.url}, "node")
		if cfg, err := n.Load(context.Background()); err != nil || cfg.Webhook != c.want {
			t.Fatal(c.url, cfg.Webhook, err)
		}
	}
}
