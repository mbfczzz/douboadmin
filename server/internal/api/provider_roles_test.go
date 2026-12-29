package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"doubo/server/internal/core"
)

type roleCenter struct {
	Role     string
	Members  int
	Owner    bool
	Codes    map[string]shareView
	Children []childView
}

func centerOf(t *testing.T, a *Server, token string) (roleCenter, string) {
	t.Helper()
	var v roleCenter
	w := call(a, "GET", "/api/provider", token, "", nil)
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &v) != nil {
		t.Fatal(w.Code, w.Body.String())
	}
	return v, w.Body.String()
}

func codeKinds(v roleCenter) []string {
	return slices.Sorted(maps.Keys(v.Codes))
}

// A 分公司 shows 会员, S1 and S2 codes; an S1 会员 and S2; an S2 only 会员.
// Each sees the providers right below it, never upward.
func TestProviderCenterFollowsRole(t *testing.T) {
	a, _, _ := activationFixture(t)
	admin := adminLoginToken(t, a, "admin", "Tt661ea2")
	branch := createProvider(t, a, admin, "center-branch", "root", "江苏分公司", "branch", nil)
	chief, lead, boss := appUser(t, a, "chief", "老陈", "13900000021"), appUser(t, a, "lead", "小李", "13900000022"), appUser(t, a, "boss", "小王", "13900000023")
	fan := appUser(t, a, "fan", "小张", "13900000024")
	appUser(t, a, "waiting", "小赵", "13900000025")
	bindOwner(t, a, branch, "chief")
	view, _ := centerOf(t, a, chief)
	if view.Role != "branch" || view.Owner || !slices.Equal(codeKinds(view), []string{"member", "s1", "s2"}) || len(view.Children) != 0 {
		t.Fatal("分公司 center", view)
	}
	// The 分公司's own S1 code, scanned in the mini-program, makes an S1.
	if status, body := joinHTTP(a, lead, view.Codes["s1"].Code); status != 200 || !strings.Contains(body, `"status":"review"`) {
		t.Fatal(status, body)
	}
	approve(t, a, "lead")
	s1, _ := a.Partners.OwnedPartner(t.Context(), "lead")
	s1View, _ := centerOf(t, a, lead)
	if s1View.Role != "s1" || !s1View.Owner || !slices.Equal(codeKinds(s1View), []string{"member", "s2"}) {
		t.Fatal("S1 center", s1View)
	}
	joinHTTP(a, boss, s1View.Codes["s2"].Code)
	approve(t, a, "boss")
	joinHTTP(a, fan, s1View.Codes["member"].Code)
	approve(t, a, "fan")
	scan(t, a, "waiting", s1View.Codes["member"].Code)
	// Only active, direct members are visible. Caller-supplied scopes are ignored.
	path := "/api/provider/members?page=1&partnerId=" + s1
	for _, tc := range []struct {
		token string
		total int
	}{{lead, 1}, {chief, 0}, {boss, 0}} {
		w := call(a, "GET", path, tc.token, "", nil)
		var list struct {
			Items []directMember
			Total int
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &list) != nil || list.Total != tc.total || len(list.Items) != tc.total ||
			strings.Count(w.Body.String(), "13900000024") != tc.total || strings.Contains(w.Body.String(), "13900000025") || strings.Contains(w.Body.String(), "fan") {
			t.Fatal(w.Code, w.Body.String())
		}
		if tc.total == 1 {
			m := list.Items[0]
			if m.Name != "小张" || m.Phone != "13900000024" || m.Date == "" || m.ID == "" {
				t.Fatal(m)
			}
		}
	}
	if w := call(a, "GET", path, fan, "", nil); w.Code != 403 {
		t.Fatal(w.Code)
	}
	if w := call(a, "GET", "/api/provider/members?page=0", lead, "", nil); w.Code != 400 {
		t.Fatal(w.Code)
	}
	// Only opened 会员 count.
	s1View, _ = centerOf(t, a, lead)
	if s1View.Members != 1 || len(s1View.Children) != 1 || s1View.Children[0].Name != "小王" || s1View.Children[0].Role != "s2" || !s1View.Children[0].Scanned {
		t.Fatal("S1 members and children", s1View)
	}
	view, _ = centerOf(t, a, chief)
	if len(view.Children) != 1 || view.Children[0].ID != s1 || view.Children[0].Members != 1 || view.Children[0].Status != "active" {
		t.Fatal("分公司 children", view.Children)
	}
	s2View, body := centerOf(t, a, boss)
	if s2View.Role != "s2" || !slices.Equal(codeKinds(s2View), []string{"member"}) || strings.Contains(body, `"children"`) || strings.Contains(body, "小李") || strings.Contains(body, "江苏分公司") {
		t.Fatal("S2 saw upward or got invites", body)
	}
	if w := call(a, "GET", "/api/provider", fan, "", nil); w.Code != 403 {
		t.Fatal("a member opened the provider center", w.Code)
	}
	// A stale profile with a reassigned number is still counted, without the phone.
	if _, err := a.Store.Put(t.Context(), "phone_owners", core.Record{ID: "13900000024", Data: core.Data(phoneOwner{User: "new-holder"})}, 0); err != nil {
		t.Fatal(err)
	}
	if w := call(a, "GET", path, lead, "", nil); w.Code != 200 || strings.Contains(w.Body.String(), "13900000024") || !strings.Contains(w.Body.String(), "小张") || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
		t.Fatal(w.Code, w.Body.String())
	}
	// A former provider retains its owner record for restoration, not access.
	identityOf := "/api/admin/users/lead/business-identity"
	var now struct{ Version int64 }
	if w := call(a, "GET", identityOf, admin, "", nil); w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &now) != nil {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := call(a, "PUT", identityOf, admin, "", map[string]any{"version": now.Version, "kind": "member", "parentId": branch}); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	for _, path := range []string{path, "/api/provider", "/api/provider/children?page=1"} {
		if w := call(a, "GET", path, lead, "", nil); w.Code != 403 || strings.Contains(w.Body.String(), "ACTIVATION_REQUIRED") {
			t.Fatal(path, w.Code, w.Body.String())
		}
	}
	// As the 合伙人 they are now, they are open in every page and create on.
	if w := call(a, "GET", "/api/access", lead, "", nil); w.Code != 200 || !strings.Contains(w.Body.String(), `"active":true`) {
		t.Fatal(w.Code, w.Body.String())
	}
	in := core.JobInput{Kind: "image", Model: "demo-image", Prompt: "test", Resolution: "1K", Ratio: "1:1", Assets: []string{}}
	if w := call(a, "POST", "/api/jobs", lead, "former-provider-job", in); w.Code != 202 {
		t.Fatal("a former provider cannot create as a member", w.Code, w.Body.String())
	}
}

// An approved scanned provider works under its own provider: it creates
// jobs and recharges without a commission on itself.
func TestApprovedOwnerCreatesJobsAndRechargesWithoutCommission(t *testing.T) {
	a, user, _ := activationFixture(t)
	ctx := t.Context()
	invite, _ := a.Partners.Share(ctx, newBranch(t, a, "owner"), "s1", "admin")
	scan(t, a, "user-a", invite.Code)
	in := core.JobInput{Kind: "image", Model: "demo-image", Prompt: "test", Resolution: "1K", Ratio: "1:1", Assets: []string{}}
	if w := call(a, "POST", "/api/jobs", user, "owner-job-pending", in); w.Code != 403 {
		t.Fatal("a pending owner created a job", w.Code, w.Body.String())
	}
	pending := core.NewJob("user-a", "owner-store-pending", in)
	pending.ActivationRequired = true
	if _, e := a.Store.CreateJob(ctx, pending); !errors.Is(e, core.ErrActivationRequired) {
		t.Fatal("store admitted a pending owner", e)
	}
	approve(t, a, "user-a")
	if w := call(a, "POST", "/api/jobs", user, "owner-job", in); w.Code != 202 {
		t.Fatal("an approved owner could not create a job", w.Code, w.Body.String())
	}
	policy := core.DefaultDistributionPolicy()
	policy.Enabled = true
	if _, e := a.Partners.SavePolicy(ctx, policy, 0, "admin"); e != nil {
		t.Fatal(e)
	}
	snapshot, units, e := a.Partners.UserQuote(ctx, "user-a", 10000, 100)
	if e != nil || snapshot != nil || units != 1000000 {
		t.Fatal("owner quote", snapshot, units, e)
	}
	order, e := a.Billing.CreateOrder(ctx, "user-a", "owner-order", 10000, core.DefaultPlatform(), "app", "merchant", "openid")
	if e != nil {
		t.Fatal(e)
	}
	var o core.Order
	if json.Unmarshal(order.Data, &o) != nil || o.Distribution != nil || o.PointsUnits != 1000000 {
		t.Fatal("owner order", string(order.Data))
	}
}

func TestProviderMemberPages(t *testing.T) {
	a, _, _ := activationFixture(t)
	admin := adminLoginToken(t, a, "admin", "Tt661ea2")
	branch := createProvider(t, a, admin, "member-pages", "root", "分公司", "branch", nil)
	token := appUser(t, a, "owner", "负责人", "13800000080")
	bindOwner(t, a, branch, "owner")
	view, _ := centerOf(t, a, token)
	wantPhones := map[string]bool{}
	for i := range 21 {
		user := fmt.Sprintf("member-%d", i)
		phone := fmt.Sprintf("138000001%02d", i)
		wantPhones[phone] = true
		appUser(t, a, user, "小王", phone)
		scan(t, a, user, view.Codes["member"].Code)
		approve(t, a, user)
	}
	seen := map[string]bool{}
	for i, count := range []int{20, 1, 0} {
		w := call(a, "GET", fmt.Sprintf("/api/provider/members?page=%d", i+1), token, "", nil)
		var result struct {
			Items       []directMember
			Page, Total int
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Total != 21 || result.Page != i+1 || len(result.Items) != count {
			t.Fatal(w.Code, w.Body.String())
		}
		for _, m := range result.Items {
			if seen[m.ID] || !wantPhones[m.Phone] {
				t.Fatal(m)
			}
			delete(wantPhones, m.Phone)
			seen[m.ID] = true
		}
	}
}

func TestProviderMemberDisplay(t *testing.T) {
	row := core.Record{ID: "private-user", CreatedAt: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)}
	m := core.Membership{ActivatedAt: time.Date(2026, 12, 20, 16, 0, 0, 0, time.UTC)}
	u := memberProfile{Name: "13900000021", Nickname: "小王13900000021", Phone: "13900000021", VerifiedPhone: "13800000022"}
	v := providerMemberView("s1", row, m, u, true, nil)
	if v.Date != "2026-12-21" || v.Status != "已开通" || v.Phone != "13800000022" || v.Name != "小王139****0021" {
		t.Fatal(v)
	}
	owners := map[string]string{"13800000022": "other", "13900000021": row.ID}
	if got := providerMemberView("s1", row, m, u, true, owners); got.Phone != "13900000021" {
		t.Fatal(got)
	}
	owners["13900000021"] = "another"
	if got := providerMemberView("s1", row, m, u, true, owners); got.Phone != "" {
		t.Fatal(got)
	}
	u.Disabled = true
	u.VerifiedPhone = ""
	v = providerMemberView("s1", row, core.Membership{}, u, true, nil)
	if v.Date != "2025-01-01" || v.Phone != "13900000021" || v.Status != "账号已停用" {
		t.Fatal(v)
	}
	u.Archived = true
	for _, found := range []bool{true, false} {
		v = providerMemberView("s1", row, m, u, found, nil)
		if v.Phone != "" || v.Name != "合伙人" || v.Status == "已开通" {
			t.Fatal(v)
		}
	}
}
