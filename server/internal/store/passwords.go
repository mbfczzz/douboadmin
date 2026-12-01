package store

import (
	"doubo/server/internal/core"
	"errors"
)

// ClearPassword drops a deleted account's 手机号+密码登录 password
// (user_passwords) with the account; the api's admin deletion and a 服务商
// structure deletion both archive users.
func ClearPassword(tx Transaction, user string) error {
	row, e := tx.Lock("user_passwords", core.Record{ID: user})
	if errors.Is(e, core.ErrNotFound) {
		return nil
	}
	if e != nil {
		return e
	}
	_, e = tx.Put("user_passwords", core.Record{ID: user, Owner: user, Data: core.Data(map[string]string{})}, row.Version)
	return e
}
