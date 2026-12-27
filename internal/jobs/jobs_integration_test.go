//go:build integration

package jobs

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"app/internal/database"
	"app/internal/security"
)

// Real Postgres, worker allowed to sleep for an hour: jobs must still run promptly.
func TestQueueWakesWithoutPolling(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx, cancel := context.WithCancel(t.Context())
	log := slog.New(slog.DiscardHandler)
	pool, err := database.Open(ctx, dsn, 5, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := database.Migrate(ctx, pool, log); err != nil {
		t.Fatal(err)
	}
	// A private schema with its own jobs table
	// keeps this worker away from jobs that other test packages create in parallel.
	const schema = "jobs_wake_test"
	if _, err := pool.Exec(ctx, "DROP SCHEMA IF EXISTS "+schema+" CASCADE; CREATE SCHEMA "+schema+
		"; CREATE TABLE "+schema+".jobs (LIKE public.jobs INCLUDING ALL)"); err != nil {
		t.Fatal(err)
	}
	cfg := pool.Config()
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	own, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	keys, err := security.NewKeyring("v1:" + base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if err != nil {
		t.Fatal(err)
	}
	q := New(own, keys, log)
	q.SetMaxIdle(time.Hour)
	ran := make(chan string, 10)
	q.Register("ok", func(_ context.Context, p json.RawMessage) error { ran <- string(p); return nil })
	q.Register("fail", func(context.Context, json.RawMessage) error { return errors.New("boom") })
	stopped := make(chan struct{})
	go func() { q.Run(ctx, 2); close(stopped) }()
	t.Cleanup(func() {
		cancel()
		<-stopped
		own.Close()
		_, _ = pool.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	})
	expect := func(want string) {
		t.Helper()
		select {
		case got := <-ran:
			if got != want {
				t.Fatalf("ran %s, want %s", got, want)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("job %s did not run", want)
		}
	}
	time.Sleep(300 * time.Millisecond) // let the workers go idle

	if err := q.Enqueue(ctx, "ok", 1); err != nil {
		t.Fatal(err)
	}
	expect("1")
	if err := q.EnqueueAt(ctx, "ok", 2, time.Now().Add(2*time.Second)); err != nil {
		t.Fatal(err)
	}
	expect("2")

	tx, err := own.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := q.EnqueueTx(ctx, tx, "ok", 3, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	q.Wake()
	expect("3")

	// a failed job is retried after 30 s: the worker must plan for that, not for maxIdle
	if err := q.Enqueue(ctx, "fail", 4); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		d, ok, err := q.nextDue(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if ok && d > 20*time.Second && d <= 30*time.Second {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("next retry due in %v (ok=%v), want about 30s", d, ok)
		}
	}
}
