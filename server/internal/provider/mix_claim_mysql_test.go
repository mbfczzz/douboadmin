package provider

import (
	"doubo/server/internal/core"
	"doubo/server/internal/mixplan"
	"doubo/server/internal/store"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/go-sql-driver/mysql"
)

// Claim() polls the whole queue. Keep this separate from other store fixtures.
func TestMixBatchClaimMySQL(t *testing.T) {
	dsn := os.Getenv("MYSQL_MIX_TEST_DSN")
	if dsn == "" {
		t.Skip("MYSQL_MIX_TEST_DSN requires a dedicated empty _test database")
	}
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil || !strings.HasSuffix(cfg.DBName, "_test") {
		t.Fatal("expected a dedicated _test database")
	}
	db, err := store.NewMySQL(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := t.Context()
	if err = db.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err = db.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	user := core.NewID()
	board := &mixplan.Board{Scenes: []mixplan.BoardScene{{Asset: 1, Seconds: 2, Text: "已确认", Locked: true}}}
	var jobs []core.Job
	for i := 0; i < 2; i++ {
		in := core.JobInput{Kind: "mix", Assets: []string{"p"}, Mix: &core.MixInput{Style: core.AutoFilm, Batch: "same", Variant: i, Unique: true, Board: board}}
		j := core.NewJob(user, core.NewID(), in)
		if _, err = db.CreateJob(ctx, j); err != nil {
			t.Fatal(err)
		}
		got, err := db.Claim(ctx)
		if err != nil || got.ID != j.ID || !got.Input.Mix.Unique || got.Input.Mix.Board.Scenes[0] != board.Scenes[0] {
			t.Fatal(err, got)
		}
		jobs = append(jobs, got)
	}
	p := Mix{Store: db}
	done := make(chan error, 2)
	for _, j := range jobs {
		go func() { done <- p.claimCut(ctx, j, "picture") }()
	}
	x, y := <-done, <-done
	if !(x == nil && errors.Is(y, duplicateCut) || y == nil && errors.Is(x, duplicateCut)) {
		t.Fatal(x, y)
	}
	winner, other := jobs[0], jobs[1]
	if errors.Is(p.claimCut(ctx, winner, "picture"), duplicateCut) {
		winner, other = other, winner
	}
	if err = p.claimCut(ctx, winner, "picture"); err != nil {
		t.Fatal("owner retry", err)
	}
	if err = db.Finish(ctx, winner, "", "render failed"); err != nil {
		t.Fatal(err)
	}
	if err = p.claimCut(ctx, other, "picture"); err != nil {
		t.Fatal("reuse after failure", err)
	}
	if err = p.claimCut(ctx, winner, "new picture"); !errors.Is(err, core.ErrConflict) {
		t.Fatal("expired worker", err)
	}
	if err = db.Finish(ctx, other, "asset:cut", ""); err != nil {
		t.Fatal(err)
	}
}
