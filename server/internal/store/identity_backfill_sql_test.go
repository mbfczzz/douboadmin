package store

import (
	"os"
	"testing"
)

// This test uses one pinned connection and ONLY connection-local temporary
// tables. It does not call Migrate or modify any persistent business tables.
func TestMySQLPhoneBackfillSQL(t *testing.T) {
	dsn := os.Getenv("MYSQL_TEST_DSN")
	if dsn == "" {
		t.Skip("MYSQL_TEST_DSN required for SQL regression")
	}
	m, e := NewMySQL(dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer m.Close()
	conn, e := m.db.Conn(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	defer conn.Close()
	statements := []string{
		"CREATE TEMPORARY TABLE users (id VARCHAR(64) PRIMARY KEY, phone VARCHAR(64), archived BOOLEAN, version BIGINT)",
		"CREATE TEMPORARY TABLE phone_owners (id VARCHAR(64) PRIMARY KEY,owner_id VARCHAR(64),version BIGINT,`user` VARCHAR(64))",
		"INSERT INTO users VALUES ('existing','13900000001',0,99),('new','13900000002',0,88),('archived','13900000003',1,77),('empty','',0,66)",
		"INSERT INTO users VALUES ('released','13900000004',0,50),('unassigned','13900000005',0,42)",
		"INSERT INTO phone_owners VALUES ('13900000001','',7,'existing'),('13900000004','',12,''),('13900000005','',8,NULL)",
	}
	for _, q := range statements {
		if _, e = conn.ExecContext(t.Context(), q); e != nil {
			t.Fatal(e)
		}
	}
	// Only a real assignment changes a reservation's version. A second
	// deployment must leave valid bindings and their optimistic locks intact.
	for attempt := 0; attempt < 2; attempt++ {
		if _, e = conn.ExecContext(t.Context(), userPhoneOwnersBackfill); e != nil {
			t.Fatal(e)
		}
		var total int
		if e = conn.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM phone_owners").Scan(&total); e != nil || total != 4 {
			t.Fatal("unexpected rows", total, e)
		}
		for phone, want := range map[string]int{"13900000001": 7, "13900000002": 1, "13900000004": 13, "13900000005": 9} {
			var version int
			const read = "SELECT p.version FROM phone_owners p JOIN users u ON u.phone = p.id AND p.`user` = u.id WHERE p.id=?"
			if e = conn.QueryRowContext(t.Context(), read, phone).Scan(&version); e != nil || version != want {
				t.Fatal("wrong target version", version, want, e)
			}
		}
	}
}
