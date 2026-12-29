package partners

import (
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"errors"
	"fmt"
	"testing"
)

// A provider whom an administrator makes a 合伙人 goes on creating as one. The
// record of the provider stays for the way back, and opens and blocks nothing:
// it once had every task of theirs refused while all pages showed them as open.
func TestAFormerProviderWorksAsWhatTheyAreNow(t *testing.T) {
	s, ctx, branch, s1, _ := tiers(t)
	addUsers(t, s, ctx, "boss")
	own := invite(t, s, ctx, branch, S1Code, "boss")
	is := func(when string, active bool, status, runs, source string) {
		t.Helper()
		access, e := s.Access(ctx, "boss")
		if e != nil || access.Active != active || access.Status != status {
			t.Errorf("%s: %+v %v", when, access, e)
		}
		if admits(t, s, "boss", when) != active {
			t.Errorf("%s: a new task is not treated as the pages say (active %v)", when, active)
		}
		if id, e := s.OwnedPartner(ctx, "boss"); id != runs || (runs == "") != errors.Is(e, core.ErrNotFound) {
			t.Errorf("%s: runs %q, %v", when, id, e)
		}
		if from, e := s.Source(ctx, "boss"); e != nil || from.Kind != source {
			t.Errorf("%s: shown as %q, %v", when, from.Kind, e)
		}
	}
	is("a provider", true, "provider", own, "owner")
	become(t, s, ctx, "boss", core.RoleMember, branch)
	is("a member", true, "active", "", "member")
	if access, _ := s.Access(ctx, "boss"); access.PartnerID != branch {
		t.Error("a member of", access.PartnerID)
	}
	become(t, s, ctx, "boss", core.RoleMember, s1)
	is("a member elsewhere", true, "active", "", "member")
	become(t, s, ctx, "boss", core.RoleVisitor, "")
	is("a visitor", false, "review", "", "member")
	become(t, s, ctx, "boss", core.RoleMember, core.RootPartner)
	is("a member of the platform", true, "active", "", "member")
	become(t, s, ctx, "boss", core.RoleS1, branch)
	is("the provider again", true, "provider", own, "owner")
	become(t, s, ctx, "boss", core.RoleVisitor, "")
	is("a visitor again", false, "review", "", "member")
}

// Two places tell who may create: Access for the pages, and the store's own
// check inside the transaction of a new task. They answer the same for every
// state that the records can be in.
func TestNewTasksAreAdmittedAsAccessSays(t *testing.T) {
	seen := map[bool]int{}
	for _, overlay := range []string{"", "on", "off"} {
		for _, direct := range []bool{false, true} {
			for _, owner := range []string{"", "unbound", "pending", "active", "visitor"} {
				for _, runs := range []string{"works", "stopped"} {
					for _, member := range []string{"", "pending", "active", "visitor", "disabled", "unbound", "rejected", "provider_disabled"} {
						for _, under := range []string{"works", "stopped", core.RootPartner} {
							st := store.NewMemory()
							s, ctx := &Service{Store: st}, t.Context()
							put := func(ns, id string, v any) {
								if _, e := st.Put(ctx, ns, core.Record{ID: id, Owner: id, Data: core.Data(v)}, 0); e != nil {
									t.Fatal(e)
								}
							}
							put("users", "u", map[string]string{"name": "u"})
							for id, status := range map[string]string{"works": "active", "stopped": "disabled"} {
								put("partners", id, core.Partner{Name: id, Role: core.RoleBranch, ParentID: core.RootPartner, Status: status})
							}
							if overlay != "" {
								put("visitor_identities", "u", core.VisitorIdentity{Enabled: overlay == "on"})
							}
							if direct {
								put("direct_access", "u", core.DirectAccess{})
							}
							if owner == "unbound" {
								put("partner_owners", "u", core.PartnerOwner{})
							} else if owner != "" {
								put("partner_owners", "u", core.PartnerOwner{PartnerID: runs, Status: owner})
							}
							if member != "" {
								put("memberships", "u", core.Membership{PartnerID: under, Status: member})
							}
							access, e := s.Access(ctx, "u")
							if e != nil {
								t.Fatal(e)
							}
							if admits(t, s, "u", "job") != access.Active {
								t.Error(fmt.Sprintf("overlay %q, direct %v, owner %q of one that %s, member %q of %s:", overlay, direct, owner, runs, member, under), "access says", access.Active, access.Status)
							}
							seen[access.Active]++
						}
					}
				}
			}
		}
	}
	if seen[true] < 200 || seen[false] < 200 {
		t.Error("the states are not told apart:", seen)
	}
}
