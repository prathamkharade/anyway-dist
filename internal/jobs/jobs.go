// Package jobs is a durable background job queue stored in Postgres
// (SELECT … FOR UPDATE SKIP LOCKED). It replaces Redis/RabbitMQ for most apps:
// one less service to pay for, back up and secure. Payloads are encrypted
// because they may contain personal data (e.g. an email address).
//
//	q.Register("email.send", func(ctx context.Context, p json.RawMessage) error {...})
//	q.Enqueue(ctx, "email.send", payload)            // run ASAP
//	q.EnqueueAt(ctx, "report.build", payload, when)  // run later
//
// Handlers must be idempotent: a job may run more than once after a crash.
package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"app/internal/security"
)

type Handler func(ctx context.Context, payload json.RawMessage) error

type Queue struct {
	pool     *pgxpool.Pool
	keys     *security.Keyring
	log      *slog.Logger
	mu       sync.RWMutex
	handlers map[string]Handler
	inline   map[string]bool
	periodic []periodic
	wake     chan struct{} // buffered(1): "there may be a new job"
	maxIdle  time.Duration
}

type periodic struct {
	every time.Duration
	fn    func(ctx context.Context) error
	name  string
}

func New(pool *pgxpool.Pool, keys *security.Keyring, log *slog.Logger) *Queue {
	return &Queue{pool: pool, keys: keys, log: log, handlers: map[string]Handler{},
		wake: make(chan struct{}, 1), maxIdle: 5 * time.Second}
}

// SetMaxIdle sets the longest an idle worker sleeps before checking the table again.
// The short default finds jobs added by another process. When web and worker share one
// process, Enqueue wakes the worker directly, so a long value is safe – and needed for
// Neon to scale to zero (every query restarts its 5-minute idle timer). Call before Run.
func (q *Queue) SetMaxIdle(d time.Duration) { q.maxIdle = d }

// Wake makes an idle worker check for jobs now. Enqueue does this itself; call it
// after committing a transaction that used EnqueueTx.
func (q *Queue) Wake() {
	select {
	case q.wake <- struct{}{}:
	default: // a wake-up is already pending
	}
}

func (q *Queue) Register(kind string, h Handler) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.handlers[kind] = h
}

// Every registers an in-process periodic task (cleanup, retention…). With
// several workers each runs it; tasks must therefore be idempotent.
func (q *Queue) Every(name string, d time.Duration, fn func(ctx context.Context) error) {
	q.periodic = append(q.periodic, periodic{every: d, fn: fn, name: name})
}

func (q *Queue) Enqueue(ctx context.Context, kind string, payload any) error {
	return q.EnqueueAt(ctx, kind, payload, time.Now())
}

func (q *Queue) EnqueueAt(ctx context.Context, kind string, payload any, at time.Time) error {
	if q.runInline(ctx, kind, payload, at) {
		return nil
	}
	if err := q.EnqueueTx(ctx, q.pool, kind, payload, at); err != nil {
		return err
	}
	q.Wake()
	return nil
}

// RunInline makes Enqueue run these job kinds immediately, inside the caller's request, and
// only queue them when that fails (the worker then retries). For serverless hosting (Cloud Run
// with request-based billing), where background goroutines get no CPU between requests –
// an OTP SMS must not wait for the next visitor.
func (q *Queue) RunInline(kinds ...string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.inline == nil {
		q.inline = map[string]bool{}
	}
	for _, k := range kinds {
		q.inline[k] = true
	}
}

func (q *Queue) runInline(ctx context.Context, kind string, payload any, at time.Time) bool {
	q.mu.Lock()
	h, ok := q.handlers[kind]
	ok = ok && q.inline[kind]
	q.mu.Unlock()
	if !ok || at.After(time.Now()) {
		return false
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if err := h(ctx, b); err != nil {
		q.log.Warn("inline job failed, queued for retry", "kind", kind, "err", err)
		return false
	}
	return true
}

// Execer is implemented by *pgxpool.Pool and pgx.Tx, so jobs can be enqueued
// inside the same transaction as the data change that triggers them.
type Execer interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
}

// EnqueueTx enqueues using the given pool or transaction. Call Wake after the commit:
// before it, the worker cannot see the job yet.
func (q *Queue) EnqueueTx(ctx context.Context, db Execer, kind string, payload any, at time.Time) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	enc, err := q.keys.Encrypt(string(b), "jobs.payload")
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, "INSERT INTO jobs (kind, payload, run_at) VALUES ($1, $2, $3)", kind, enc, at)
	return err
}

// Run processes jobs until ctx is cancelled. concurrency goroutines poll the
// table when woken, when a job falls due, and at least every maxIdle.
func (q *Queue) Run(ctx context.Context, concurrency int) {
	if concurrency < 1 {
		concurrency = 1
	}
	var wg sync.WaitGroup
	for i := 0; i < concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			q.loop(ctx)
		}()
	}
	for _, p := range q.periodic {
		wg.Add(1)
		go func(p periodic) {
			defer wg.Done()
			t := time.NewTicker(p.every)
			defer t.Stop()
			for {
				if err := p.fn(ctx); err != nil && ctx.Err() == nil {
					q.log.Error("periodic task failed", "task", p.name, "err", err)
				}
				select {
				case <-ctx.Done():
					return
				case <-t.C:
				}
			}
		}(p)
	}
	q.log.Info("job worker started", "concurrency", concurrency)
	wg.Wait()
}

func (q *Queue) loop(ctx context.Context) {
	runLoop(ctx, q.wake, q.maxIdle, q.runOne, q.nextDue, q.log)
}

// runLoop drains all due jobs, then sleeps until the next one is due, a wake-up
// arrives or maxIdle passes – whichever is first. No queries run while it sleeps.
func runLoop(ctx context.Context, wake <-chan struct{}, maxIdle time.Duration,
	runOne func(context.Context) (bool, error), nextDue func(context.Context) (time.Duration, bool, error), log *slog.Logger) {
	const minIdle = time.Second // due but not claimable (another worker has it): don't spin
	retry := minIdle
	for ctx.Err() == nil {
		worked, err := runOne(ctx)
		if worked && err == nil {
			retry = minIdle
			continue
		}
		idle := maxIdle
		if err == nil {
			var due time.Duration
			var ok bool
			if due, ok, err = nextDue(ctx); ok {
				idle = min(max(due, minIdle), maxIdle)
			}
		}
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Error("job poll failed", "err", err)
			idle = retry
			retry = min(retry*2, time.Minute)
		} else {
			retry = minIdle
		}
		t := time.NewTimer(idle + rand.N(250*time.Millisecond))
		select {
		case <-ctx.Done():
		case <-wake:
		case <-t.C:
		}
		t.Stop()
	}
}

// nextDue returns how long until the next unfinished job can be claimed (a later
// run_at, a retry, or the expiring lease of a crashed worker). ok is false when there is none.
func (q *Queue) nextDue(ctx context.Context) (d time.Duration, ok bool, err error) {
	var secs *float64
	err = q.pool.QueryRow(ctx, `
		SELECT extract(epoch FROM min(greatest(run_at, locked_until)) - now())::float8
		FROM jobs WHERE done_at IS NULL AND attempts < max_attempts`).Scan(&secs)
	if err != nil || secs == nil {
		return 0, false, err
	}
	// clamp before converting: a far-future job must not overflow Duration
	return time.Duration(min(max(*secs, 0), 86400) * float64(time.Second)), true, nil
}

// runOne claims one due job by leasing it (locked_until), runs it outside the
// claiming transaction, then records the outcome.
func (q *Queue) runOne(ctx context.Context) (bool, error) {
	var (
		id      int64
		kind    string
		payload []byte
		attempt int
		max     int
	)
	err := q.pool.QueryRow(ctx, `
		UPDATE jobs SET attempts = attempts + 1, locked_until = now() + interval '15 minutes'
		WHERE id = (
			SELECT id FROM jobs
			WHERE done_at IS NULL AND run_at <= now() AND attempts < max_attempts
			  AND (locked_until IS NULL OR locked_until < now())
			ORDER BY run_at
			FOR UPDATE SKIP LOCKED
			LIMIT 1)
		RETURNING id, kind, payload, attempts, max_attempts`).Scan(&id, &kind, &payload, &attempt, &max)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	q.Wake() // one wake-up may stand for several jobs: let another idle worker look too

	q.mu.RLock()
	h := q.handlers[kind]
	q.mu.RUnlock()

	runErr := func() (err error) {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("panic: %v", r)
			}
		}()
		if h == nil {
			return fmt.Errorf("no handler for job kind %q", kind)
		}
		plain, err := q.keys.Decrypt(payload, "jobs.payload")
		if err != nil {
			return err
		}
		return h(ctx, json.RawMessage(plain))
	}()

	if runErr == nil {
		// Wipe the payload once done: no PII lingers in the queue.
		_, err = q.pool.Exec(ctx, "UPDATE jobs SET done_at = now(), locked_until = NULL, payload = '\\x'::bytea, last_error = NULL WHERE id = $1", id)
		return true, err
	}
	// exponential backoff: 30s, 1m, 2m, 4m … capped at 6h
	delay := time.Duration(math.Min(float64(30*time.Second)*math.Pow(2, float64(attempt-1)), float64(6*time.Hour)))
	q.log.Warn("job failed", "id", id, "kind", kind, "attempt", attempt, "max", max, "err", runErr)
	_, err = q.pool.Exec(ctx, "UPDATE jobs SET run_at = now() + make_interval(secs => $2), locked_until = NULL, last_error = $3 WHERE id = $1",
		id, delay.Seconds(), truncate(runErr.Error(), 2000))
	return true, err
}

// Purge deletes finished jobs older than days (called by the retention task).
func (q *Queue) Purge(ctx context.Context, days int) (int64, error) {
	tag, err := q.pool.Exec(ctx, "DELETE FROM jobs WHERE done_at < now() - make_interval(days => $1)", days)
	return tag.RowsAffected(), err
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
