package api

import (
	"doubo/server/internal/core"
	"encoding/json"
	"strings"
	"testing"
)

// A number left on a deleted account (older data whose release was never
// recorded) must log in and register again, and a stale entry whose account
// no longer has the number must not block it. Live and disabled owners keep it.
func TestPhoneLeftOnDeletedAccountCanLogInAgain(t *testing.T) {
	cases := []struct {
		name    string
		profile map[string]any
		freed   bool
	}{
		{"deleted account", map[string]any{"phone": "19554419507", "verifiedPhone": "19554419507", "archived": true, "disabled": true}, true},
		{"account without the number", map[string]any{"phone": "13700000000"}, true},
		{"missing account", nil, true},
		{"live account", map[string]any{"phone": "19554419507", "verifiedPhone": "19554419507"}, false},
		{"disabled account", map[string]any{"phone": "19554419507", "verifiedPhone": "19554419507", "disabled": true}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a, _ := phoneLoginFixture(t)
			if c.profile != nil {
				if _, e := a.Store.Put(t.Context(), "users", core.Record{ID: "old-user", Owner: "old-user", Data: core.Data(c.profile)}, 0); e != nil {
					t.Fatal(e)
				}
			}
			if _, e := a.Store.Put(t.Context(), "phone_owners", core.Record{ID: "19554419507", Data: core.Data(phoneOwner{"old-user"})}, 0); e != nil {
				t.Fatal(e)
			}
			w := call(a, "POST", "/api/auth/phone/login", "", "", loginChallenge(t, a, "19554419507", "app"))
			var got struct{ UserID string }
			_ = json.Unmarshal(w.Body.Bytes(), &got)
			if c.freed && (w.Code != 200 || got.UserID == "" || got.UserID == "old-user") {
				t.Fatal("number still blocked", w.Code, w.Body.String())
			}
			if !c.freed && w.Code == 200 && got.UserID != "old-user" {
				t.Fatal("a held number was taken over", w.Body.String())
			}
		})
	}
}

func TestLegacyPhoneReservationDuringRegistration(t *testing.T) {
	const phone = "13900139042"
	for _, tc := range []struct {
		name                string
		old                 map[string]any
		withSMS, withoutSMS bool
	}{
		{"archived", map[string]any{"archived": true, "disabled": true, "phone": phone, "verifiedPhone": phone}, true, true},
		{"changed", map[string]any{"phone": "13900139043"}, true, true},
		{"missing", nil, true, false},
		{"live", map[string]any{"phone": phone}, false, false},
		{"disabled", map[string]any{"phone": phone, "disabled": true}, false, false},
		{"still verified", map[string]any{"verifiedPhone": phone}, false, false},
	} {
		for _, sms := range []bool{true, false} {
			label, allowed := "/basic", tc.withoutSMS
			if sms {
				label, allowed = "/sms", tc.withSMS
			}
			t.Run(tc.name+label, func(t *testing.T) {
				a, _, _ := setup(t)
				a.Config.RequireActivation = true
				a.Config.SMSVerificationEnabled = &sms
				sender := &fakeSMS{}
				a.SMS = sender
				const oldID = "former"
				ctx := t.Context()
				if tc.old != nil {
					if _, err := a.Store.Put(ctx, "users", core.Record{ID: oldID, Owner: oldID, Data: core.Data(tc.old)}, 0); err != nil {
						t.Fatal(err)
					}
				}
				if _, err := a.Store.Put(ctx, "phone_owners", core.Record{ID: phone, Data: core.Data(phoneOwner{oldID})}, 0); err != nil {
					t.Fatal(err)
				}
				token := newMiniUser(t, a, "applicant")
				body := map[string]string{"name": "新用户", "phone": phone}
				if sms {
					w := call(a, "POST", "/api/access/sms", token, "", map[string]string{"phone": phone})
					if !allowed {
						if w.Code != 400 || !strings.Contains(w.Body.String(), errPhoneTaken) {
							t.Fatal("held number accepted", w.Code)
						}
						return
					}
					if w.Code != 200 || sender.code == "" || sender.phone != phone {
						t.Fatal("code unavailable", w.Code)
					}
					body["code"] = sender.code
					_, o, err := recordOf[phoneOwner](ctx, a.Store, "phone_owners", phone)
					if err != nil || o.User != oldID {
						t.Fatal("code request must not reassign a number")
					}
				}
				w := call(a, "POST", "/api/access/profile", token, "", body)
				_, o, err := recordOf[phoneOwner](ctx, a.Store, "phone_owners", phone)
				if err != nil {
					t.Fatal(err)
				}
				if allowed {
					if w.Code != 200 || o.User != "applicant" {
						t.Fatal("released phone blocked", w.Code, o.User)
					}
					if accessOf(t, a, token).PhoneVerified != sms {
						t.Fatal("verification state mismatched")
					}
				} else if w.Code != 400 || o.User != oldID {
					t.Fatal("held number changed", w.Code, o.User)
				}
				if tc.old != nil {
					row, err := a.Store.Get(ctx, "users", oldID)
					if err != nil || row.Version != 1 {
						t.Fatal("former account was rewritten")
					}
				}
			})
		}
	}
}
