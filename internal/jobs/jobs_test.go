package jobs

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// fakeTable stands in for the jobs table and counts queries.
type fakeTable struct {
	mu    sync.Mutex
	due   []time.Time
	polls int
	ran   []time.Time
	err   error
}

func (f *fakeTable) set(err error, due ...time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.err, f.due = err, due
}

func (f *fakeTable) runOne(context.Context) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.polls++
	if f.err != nil {
		return false, f.err
	}
	for i, d := range f.due {
		if !d.After(time.Now()) {
			f.due = append(f.due[:i], f.due[i+1:]...)
			f.ran = append(f.ran, time.Now())
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeTable) nextDue(context.Context) (time.Duration, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.due) == 0 {
		return 0, false, nil
	}
	next := f.due[0]
	for _, d := range f.due {
		if d.Before(next) {
			next = d
		}
	}
	return time.Until(next), true, nil
}

func (f *fakeTable) stats() (polls int, ran []time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.polls, slices.Clone(f.ran)
}

func start(t *testing.T, f *fakeTable, maxIdle time.Duration) *Queue {
	t.Helper()
	q := New(nil, nil, slog.New(slog.DiscardHandler))
	q.SetMaxIdle(maxIdle)
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	go runLoop(ctx, q.wake, q.maxIdle, f.runOne, f.nextDue, q.log)
	synctest.Wait()
	return q
}

func TestIdleWorkerDoesNotPoll(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fakeTable{}
		start(t, f, time.Hour)
		time.Sleep(59 * time.Minute)
		synctest.Wait()
		if polls, _ := f.stats(); polls != 1 {
			t.Fatalf("polls while idle = %d, want only the one at startup", polls)
		}
		time.Sleep(2 * time.Minute)
		synctest.Wait()
		if polls, _ := f.stats(); polls != 2 {
			t.Fatalf("polls after maxIdle = %d, want 2", polls)
		}
	})
}

func TestWakeRunsNewJobsAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fakeTable{}
		q := start(t, f, time.Hour)
		time.Sleep(time.Minute)
		f.set(nil, time.Now(), time.Now())
		q.Wake()
		q.Wake() // must not block
		synctest.Wait()
		if _, ran := f.stats(); len(ran) != 2 {
			t.Fatalf("ran %d jobs, want 2", len(ran))
		}
	})
}

func TestScheduledJobRunsWhenDue(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		at := time.Now().Add(30 * time.Second)
		f := &fakeTable{due: []time.Time{at}}
		start(t, f, time.Hour)
		time.Sleep(31 * time.Second)
		synctest.Wait()
		if _, ran := f.stats(); len(ran) != 1 || ran[0].Before(at) {
			t.Fatalf("ran = %v, want one run at or after %v", ran, at)
		}
	})
}

func TestPollErrorsBackOffAndRecover(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fakeTable{err: errors.New("db down")}
		start(t, f, time.Hour)
		time.Sleep(10 * time.Minute)
		synctest.Wait()
		if polls, _ := f.stats(); polls < 5 || polls > 20 {
			t.Fatalf("polls during outage = %d, want a backed-off 5-20", polls)
		}
		f.set(nil, time.Now())
		time.Sleep(62 * time.Second)
		synctest.Wait()
		if _, ran := f.stats(); len(ran) != 1 {
			t.Fatal("job not run after the database recovered")
		}
	})
}
