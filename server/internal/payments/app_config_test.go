package payments

import "testing"

// The mini-program's AppID mistaken for the app's leaves APP 支付 off and
// mini-program payments as they were.
func TestTheMiniProgramAppIDIsNeverTheApps(t *testing.T) {
	p, err := New(t.Context(), Config{AppID: "wx-mini", MobileAppID: "wx-mini"})
	if err != nil || p.Config.MobileAppID != "" {
		t.Fatal(p.Config.MobileAppID, err)
	}
	if !p.ownApp("wx-mini") || p.ownApp("") {
		t.Fatal("own app")
	}
}
