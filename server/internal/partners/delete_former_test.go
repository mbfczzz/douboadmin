package partners

import (
	"doubo/server/internal/core"
	"testing"
)

// A provider takes along who belongs to it now, and nobody who only used to.
func TestDeletingAProviderKeepsWhoLeftIt(t *testing.T) {
	s, ctx, branch, s1, _ := tiers(t)
	other := create(t, s, ctx, core.RootPartner, "别家", core.RoleBranch)
	users := []string{"boss", "owner", "member", "moved", "left", "platform", "waits", "opened"}
	addUsers(t, s, ctx, users...)
	put := func(ns, id string, v any) {
		t.Helper()
		if _, e := s.Store.Put(ctx, ns, core.Record{ID: id, Owner: id, Data: core.Data(v)}, 0); e != nil {
			t.Fatal(e)
		}
	}
	own := invite(t, s, ctx, branch, S1Code, "boss")
	invite(t, s, ctx, branch, S1Code, "owner")
	put("admin_accounts", "login", core.AdminAccount{Username: "boss", Role: "s1", PartnerID: own, UserID: "boss"})
	become(t, s, ctx, "boss", core.RoleMember, other)
	become(t, s, ctx, "member", core.RoleMember, s1)
	become(t, s, ctx, "moved", core.RoleMember, s1)
	become(t, s, ctx, "moved", core.RoleMember, other)
	become(t, s, ctx, "left", core.RoleMember, branch)
	become(t, s, ctx, "left", core.RoleVisitor, "")
	become(t, s, ctx, "platform", core.RoleMember, branch)
	become(t, s, ctx, "platform", core.RoleMember, core.RootPartner)
	put("registrations", "waits", core.Registration{Role: core.RoleVisitor, PartnerID: branch, Status: "pending"})
	put("registrations", "opened", core.Registration{Role: core.RoleVisitor, PartnerID: branch, Status: "pending"})
	put("direct_access", "opened", core.DirectAccess{})
	put("admin_accounts", "super", core.AdminAccount{Username: "super", Role: core.SuperAdminRole})

	plan, e := s.DeleteTree(ctx, branch, "", "", "super", false)
	if e != nil || plan.Users != 3 {
		t.Fatal(plan, e)
	}
	if _, e = s.DeleteTree(ctx, branch, plan.Token, "测试删除", "super", true); e != nil {
		t.Fatal(e)
	}
	gone := map[string]bool{"owner": true, "member": true, "waits": true}
	for _, id := range users {
		_, user, e := get[struct{ Archived, Disabled bool }](reader{ctx, s.Store}, "users", id)
		if e != nil || user.Archived != gone[id] || user.Disabled != gone[id] {
			t.Errorf("%s: %+v %v", id, user, e)
		}
		if gone[id] {
			continue
		}
		access, e := s.Access(ctx, id)
		if e != nil || access.Active != (id != "left") {
			t.Errorf("%s may go on: %+v %v", id, access, e)
		}
	}
	// The provider is no more, so an administrator can make them one elsewhere.
	become(t, s, ctx, "boss", core.RoleS1, other)
	become(t, s, ctx, "left", core.RoleMember, other)
}
