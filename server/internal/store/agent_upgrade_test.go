package store

import (
	"doubo/server/internal/core"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/go-sql-driver/mysql"
)

// Run on a fresh, dedicated test database. Never drop an existing column
// to simulate the pre-skills schema.
func TestAgentUpgradeFromSingleSkill(t *testing.T) {
	dsn := os.Getenv("MYSQL_AGENT_UPGRADE_DSN")
	if dsn == "" {
		t.Skip("MYSQL_AGENT_UPGRADE_DSN requires an empty _test database")
	}
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil || !strings.HasSuffix(cfg.DBName, "_test") {
		t.Fatal("expected an empty _test database")
	}
	m, err := NewMySQL(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	ctx := t.Context()
	var count int
	if err := m.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE()").Scan(&count); err != nil || count != 0 {
		t.Fatal("database must be empty", err)
	}
	old := Table{Name: "agent_sessions", Owner: "用户", Cols: []Col{
		c("title", Short), c("skill", Key), c("assets", JSON), c("deleted", Bool),
		c("activeAt", Time), c("summary", Long), c("summaryUntil", Int),
	}}
	if _, err = m.db.ExecContext(ctx, old.DDL()); err != nil {
		t.Fatal(err)
	}
	_, err = m.db.ExecContext(ctx, `INSERT INTO agent_sessions
		(id,owner_id,version,title,skill,assets,deleted,active_at,summary,summary_until)
		VALUES ('before','owner',7,'旧项目','store','["pic","clip"]',0,'2026-12-11 12:00:00','保留原声',1789000000000123456)`)
	if err != nil {
		t.Fatal(err)
	}
	read := func(version int64, pins []string) core.Record {
		t.Helper()
		row, err := m.Get(ctx, "agent_sessions", "before")
		var s core.AgentSession
		if err != nil || json.Unmarshal(row.Data, &s) != nil || row.Owner != "owner" || row.Version != version ||
			s.Title != "旧项目" || s.Skill != "store" || s.Summary != "保留原声" || s.SummaryUntil != 1789000000000123456 ||
			s.ActiveAt.IsZero() || !slices.Equal(s.Assets, []string{"pic", "clip"}) ||
			(s.Skills == nil) != (pins == nil) || !slices.Equal(s.Skills, pins) {
			t.Fatalf("failed to preserve v%d project: %s %v", version, row.Data, err)
		}
		return row
	}
	for i := range 2 {
		if err := m.Migrate(ctx); err != nil {
			t.Fatal(i, err)
		}
		read(7, nil)
	}
	// No eager backfill and no synthetic skills on existing sessions.
	if _, err := m.Get(ctx, "agent_memories", "before"); err != core.ErrNotFound {
		t.Fatal("unexpected backfill", err)
	}
	memory := core.AgentMemory{Files: map[string]string{"视频1": "clip"}, Confirmed: core.MemoryWork{Prompt: "编辑@视频1", Duration: 15}}
	rec := core.Record{ID: "before", Owner: "owner", Data: core.Data(map[string]any{"state": memory})}
	if _, err := m.Put(ctx, "agent_memories", rec, 0); err != nil {
		t.Fatal(err)
	}
	for i, pins := range [][]string{{"remake"}, {}} {
		row, err := m.Get(ctx, "agent_sessions", "before")
		var s core.AgentSession
		if err != nil || json.Unmarshal(row.Data, &s) != nil {
			t.Fatal(err)
		}
		s.Skills = pins
		row.Data = core.Data(s)
		if _, err := m.Put(ctx, "agent_sessions", row, row.Version); err != nil {
			t.Fatal(err)
		}
		if err := m.Migrate(ctx); err != nil {
			t.Fatal(err)
		}
		read(int64(i+8), pins)
	}
	saved, err := m.Get(ctx, "agent_memories", "before")
	var got struct{ State core.AgentMemory }
	if err != nil || json.Unmarshal(saved.Data, &got) != nil || saved.Owner != "owner" || saved.Version != 1 ||
		got.State.Files["视频1"] != "clip" || got.State.Confirmed.Prompt != "编辑@视频1" {
		t.Fatal("memory lost on migration", err)
	}
}
