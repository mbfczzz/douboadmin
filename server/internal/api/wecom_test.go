package api

import (
	"doubo/server/internal/settings"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type wecomRobot struct{ bodies []string }

func (r *wecomRobot) Do(req *http.Request) (*http.Response, error) {
	raw, _ := io.ReadAll(req.Body)
	r.bodies = append(r.bodies, string(raw))
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"errcode":0,"errmsg":"ok"}`))}, nil
}

// 企业微信通知 is saved like any group but applies without a restart; its
// test message goes to the robot as saved, and is kept with the notices.
func TestWecomSettingsApplyLiveAndSendATest(t *testing.T) {
	a, admin, user := integrationAdmin(t)
	robot := &wecomRobot{}
	a.WecomHTTP = robot
	if w := call(a, "POST", "/api/admin/integrations/alerts/test", admin, "", nil); w.Code != 400 || !strings.Contains(w.Body.String(), "Webhook") {
		t.Fatal("tested without a robot", w.Code, w.Body.String())
	}
	bad := settings.Update{Values: settings.Values{"ALERT_WEBHOOK_URL": "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=k", "ALERT_BALANCE_WARN": "100", "ALERT_BALANCE_CRITICAL": "500"}}
	if w := call(a, "PUT", "/api/admin/integrations/alerts", admin, "", bad); w.Code != 400 || !strings.Contains(w.Body.String(), "严重线不能高于提醒线") {
		t.Fatal(w.Code, w.Body.String())
	}
	good := settings.Update{Values: settings.Values{"ALERT_WEBHOOK_URL": "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=k", "ALERT_BALANCE_WARN": "20000", "ALERT_MENTION_MOBILES": "13800000000"}}
	w := call(a, "PUT", "/api/admin/integrations/alerts", admin, "", good)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var out struct {
		Groups []struct {
			ID             string `json:"id"`
			Name           string `json:"name"`
			PendingRestart bool   `json:"pendingRestart"`
		} `json:"groups"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	for _, g := range out.Groups {
		if g.ID == "alerts" && (g.PendingRestart || g.Name != "企业微信通知") {
			t.Fatalf("%+v", g)
		}
	}
	if call(a, "POST", "/api/admin/integrations/alerts/test", user, "", nil).Code != 403 {
		t.Fatal("a user sent a test")
	}
	if w = call(a, "POST", "/api/admin/integrations/alerts/test", admin, "", nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if len(robot.bodies) != 2 || !strings.Contains(robot.bodies[0], "企业微信通知测试") || !strings.Contains(robot.bodies[1], "13800000000") {
		t.Fatal(robot.bodies)
	}
	if w = call(a, "GET", "/api/admin/wecom-notices?page=1", admin, "", nil); w.Code != 200 || !strings.Contains(w.Body.String(), `"status":"sent"`) {
		t.Fatal(w.Code, w.Body.String())
	}
}
