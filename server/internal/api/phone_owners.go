package api

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"encoding/json"
	"errors"
	"fmt"
)

// Every nonempty phone is reserved by one user, including profiles awaiting
// verification. Reservation does not prove ownership; verifiedPhone does.
type phoneOwner struct {
	User string `json:"user"`
}

const errPhoneTaken = "该手机号已被其他账号使用"

// Registration and administrative edits use the same ownership test as
// login. This check is read-only. claimPhone rechecks under lock at save.
func (a *Server) phoneTaken(ctx context.Context, phone, user string, forSMS bool) (bool, error) {
	_, o, e := recordOf[phoneOwner](ctx, a.Store, "phone_owners", phone)
	if errors.Is(e, core.ErrNotFound) {
		return false, nil
	}
	if e != nil || o.User == "" || o.User == user {
		return false, e
	}
	row, e := a.Store.Get(ctx, "users", o.User)
	if errors.Is(e, core.ErrNotFound) {
		// An orphaned reservation requires proof of the number before reuse.
		return !forSMS, nil
	}
	if e != nil {
		return false, e
	}
	return holdsPhone(row, phone), nil
}

// claimPhone locks the number's record (creating it if needed) so two
// accounts verifying the same phone at once cannot both win.
func claimPhone(tx store.Transaction, phone, user string) (bool, error) {
	row, e := tx.Lock("phone_owners", core.Record{ID: phone, Data: core.Data(phoneOwner{})})
	if e != nil {
		return false, e
	}
	var o phoneOwner
	if json.Unmarshal(row.Data, &o) != nil {
		return false, fmt.Errorf("手机号记录异常")
	}
	if o.User == user {
		return true, nil
	}
	if active, e := ownerActive(tx, o.User, phone); e != nil || active {
		return false, e
	}
	_, e = tx.Put("phone_owners", core.Record{ID: phone, Data: core.Data(phoneOwner{user})}, row.Version)
	return e == nil, e
}

// ownerActive reports whether a phone_owners entry still names a live
// account that holds this number (as its phone or verified phone). A deleted
// (archived) or missing account, or one whose profile no longer has the
// number, does not hold it even if the release was never recorded (older
// data), so the number can log in or register again. A disabled account that
// still has the number keeps it.
func ownerActive(tx store.Transaction, user, phone string) (bool, error) {
	if user == "" {
		return false, nil
	}
	row, e := tx.Get("users", user)
	if errors.Is(e, core.ErrNotFound) {
		return false, nil
	} else if e != nil {
		return false, e
	}
	return holdsPhone(row, phone), nil
}

func holdsPhone(row core.Record, phone string) bool {
	var profile *struct {
		Archived bool   `json:"archived"`
		Phone    string `json:"phone"`
		Verified string `json:"verifiedPhone"`
	}
	if json.Unmarshal(row.Data, &profile) != nil || profile == nil {
		return true
	}
	return !profile.Archived && (profile.Phone == phone || profile.Verified == phone)
}

// releasePhone frees a number the user no longer holds (new phone, archived).
func releasePhone(tx store.Transaction, phone, user string) error {
	if phone == "" {
		return nil
	}
	row, e := tx.Get("phone_owners", phone)
	if errors.Is(e, core.ErrNotFound) {
		return nil
	} else if e != nil {
		return e
	}
	var o phoneOwner
	if json.Unmarshal(row.Data, &o) != nil || o.User != user {
		return nil
	}
	_, e = tx.Put("phone_owners", core.Record{ID: phone, Data: core.Data(phoneOwner{})}, row.Version)
	return e
}
