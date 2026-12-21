package api

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"time"

	"doubo/server/internal/core"
)

func directMemberQuery(partner string, page, size int) core.RecordQuery {
	return core.RecordQuery{Namespace: "memberships", PartnerID: partner, Status: "active", Page: page, Size: size}
}

type directMember struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Phone  string `json:"phone"`
	Date   string `json:"date"`
	Status string `json:"status"`
}

// Resolve the scope from the signed-in user, including for later pages.
func (a *Server) providerMembers(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	access, err := a.Partners.Access(ctx, identity(r).ID)
	if err != nil {
		dbError(w, err)
		return
	}
	id := access.PartnerID
	if !access.Active || access.Status != "provider" || id == "" {
		fail(w, http.StatusForbidden, "仅当前已开通的服务商可查看直属合伙人")
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	page, ok := providerPageNumber(w, r)
	if !ok {
		return
	}
	const size = 20
	rows, err := a.Store.RecordPage(ctx, directMemberQuery(id, page, size))
	if err != nil {
		dbError(w, err)
		return
	}
	items := make([]directMember, 0, len(rows.Items))
	if len(rows.Items) > 0 {
		ids := make([]string, 0, len(rows.Items))
		for _, row := range rows.Items {
			ids = append(ids, row.ID)
		}
		users, err := a.Store.RecordPage(ctx, core.RecordQuery{Namespace: "users", IDs: ids, Page: 1, Size: len(ids)})
		if err != nil {
			dbError(w, err)
			return
		}
		profiles := make(map[string]memberProfile, len(ids))
		var phones []string
		for _, user := range users.Items {
			var u memberProfile
			if err := json.Unmarshal(user.Data, &u); err != nil {
				dbError(w, err)
				return
			}
			profiles[user.ID] = u
			for _, raw := range []string{u.VerifiedPhone, u.Phone} {
				if phone := strings.TrimSpace(raw); mainlandPhone.MatchString(phone) {
					phones = append(phones, phone)
				}
			}
		}
		// A stale profile must not disclose a number reserved by someone else.
		// Older profiles may have no reservation at all.
		owners := make(map[string]string)
		if len(phones) > 0 {
			page, err := a.Store.RecordPage(ctx, core.RecordQuery{Namespace: "phone_owners", IDs: phones, Page: 1, Size: len(phones)})
			if err != nil {
				dbError(w, err)
				return
			}
			for _, record := range page.Items {
				var owner phoneOwner
				if err := json.Unmarshal(record.Data, &owner); err != nil {
					dbError(w, err)
					return
				}
				owners[record.ID] = owner.User
			}
		}
		for _, row := range rows.Items {
			var m core.Membership
			if err := json.Unmarshal(row.Data, &m); err != nil {
				dbError(w, err)
				return
			}
			u, found := profiles[row.ID]
			items = append(items, providerMemberView(id, row, m, u, found, owners))
		}
	}
	reply(w, 200, map[string]any{"items": items, "page": page, "total": rows.Total, "size": size})
}

type memberProfile struct {
	Name, Nickname, Phone, VerifiedPhone string
	Disabled, Archived                   bool
}

var memberNamePhone = regexp.MustCompile(`1[3-9][0-9]{9}`)

func providerMemberView(id string, row core.Record, m core.Membership, u memberProfile, found bool, owners map[string]string) directMember {
	out := directMember{ID: core.Digest(id + ":" + row.ID)[:24], Name: "合伙人", Status: "已开通"}
	joined := m.ActivatedAt
	if joined.IsZero() {
		joined = row.CreatedAt
	}
	if !joined.IsZero() {
		out.Date = joined.In(reportZone).Format(time.DateOnly)
	}
	switch {
	case !found:
		out.Status = "资料缺失"
		return out
	case u.Archived:
		out.Status = "账号已注销"
		return out
	case u.Disabled:
		out.Status = "账号已停用"
	}
	for _, raw := range []string{u.VerifiedPhone, u.Phone} {
		if phone := strings.TrimSpace(raw); mainlandPhone.MatchString(phone) {
			if owner, reserved := owners[phone]; reserved && owner != row.ID {
				continue
			}
			out.Phone = phone
			break
		}
	}
	for _, raw := range []string{u.Name, u.Nickname} {
		name := strings.TrimSpace(raw)
		if name != "" && name != row.ID && !mainlandPhone.MatchString(name) {
			out.Name = memberNamePhone.ReplaceAllStringFunc(name, maskPhone)
			break
		}
	}
	return out
}
