package installer

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	s, err := OpenStore(filepath.Join(t.TempDir(), "setup.json"))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func job(id string, inDocker bool, run func() error) Job {
	return Job{ID: id, Name: id, InDocker: inDocker, Installed: func() bool { return false }, Run: run}
}

func start(t *testing.T, ctx context.Context, store *Store, jobs ...Job) <-chan Event {
	t.Helper()
	events, err := Start(ctx, jobs, store)
	if err != nil {
		t.Fatal(err)
	}
	return events
}

// drain reads until the channel closes and returns the last status per job
func drain(events <-chan Event) map[string]Status {
	last := map[string]Status{}
	for e := range events {
		last[e.ID] = e.Status
	}
	return last
}

func ok() error { return nil }

func TestPackagesRunOneAtATimeAndDockerFirst(t *testing.T) {
	var active, most atomic.Int32
	var mu sync.Mutex
	var order []string
	run := func(id string) func() error {
		return func() error {
			most.Store(max(most.Load(), active.Add(1)))
			time.Sleep(2 * time.Millisecond)
			active.Add(-1)
			mu.Lock()
			order = append(order, id)
			mu.Unlock()
			return nil
		}
	}
	drain(start(t, t.Context(), newStore(t),
		job("node", false, run("node")),
		job("go", false, run("go")),
		job(DockerID, false, run(DockerID)),
	))
	if most.Load() != 1 {
		t.Errorf("%d package jobs ran together, want 1", most.Load())
	}
	if want := []string{DockerID, "node", "go"}; !slices.Equal(order, want) {
		t.Errorf("order = %v, want %v", order, want)
	}
}

func TestContainersWaitForDockerThenRunTogether(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var dockerDone atomic.Bool
		pull := func() error {
			if !dockerDone.Load() {
				t.Error("container started before docker was ready")
			}
			time.Sleep(time.Second)
			return nil
		}
		begin := time.Now()
		drain(start(t, t.Context(), newStore(t),
			job("postgres", true, pull),
			job("redis", true, pull),
			job("mongodb", true, pull),
			job(DockerID, false, func() error {
				time.Sleep(time.Second)
				dockerDone.Store(true)
				return nil
			}),
		))
		// one second for docker, one second for all three pulls
		if took := time.Since(begin); took != 2*time.Second {
			t.Errorf("took %v, want 2s", took)
		}
	})
}

func TestOneFailureDoesNotStopTheRest(t *testing.T) {
	store := newStore(t)
	got := drain(start(t, t.Context(), store,
		job("node", false, func() error { return errors.New("no network") }),
		job("go", false, ok),
		job("redis", true, ok),
	))
	if got["node"] != Failed || got["go"] != Done || got["redis"] != Done {
		t.Errorf("got %v", got)
	}
	if left := store.Unfinished(); len(left) != 1 || left["node"].Status != Failed {
		t.Errorf("unfinished = %v, want only node", left)
	}
}

func TestStopFinishesCurrentJobAndKeepsTheRest(t *testing.T) {
	store := newStore(t)
	ctx, cancel := context.WithCancel(t.Context())
	finished := false
	got := drain(start(t, ctx, store,
		job("node", false, func() error {
			cancel() // the user presses Ctrl+C in the middle
			finished = true
			return nil
		}),
		job("go", false, func() error { t.Error("go must not start"); return nil }),
	))
	if !finished || got["node"] != Done {
		t.Errorf("node = %v, want done", got["node"])
	}

	// a new process reads the same file
	reopened, err := OpenStore(store.path)
	if err != nil {
		t.Fatal(err)
	}
	if left := reopened.Unfinished(); len(left) != 1 || left["go"].Status != Pending {
		t.Errorf("unfinished = %v, want only go", left)
	}
}

func TestWorkersNeverBlockWhenNobodyReads(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		events := start(t, t.Context(), newStore(t),
			job("node", false, ok), job("go", false, ok), job("redis", true, ok))
		synctest.Wait()
		if len(events) != 6 {
			t.Errorf("%d events waiting, want 6", len(events))
		}
	})
}

func TestInstalledToolIsSkipped(t *testing.T) {
	j := job("git", false, func() error { t.Error("must not run"); return nil })
	j.Installed = func() bool { return true }
	if got := drain(start(t, t.Context(), newStore(t), j)); got["git"] != Skipped {
		t.Errorf("got %v, want skipped", got["git"])
	}
}

func TestCutOffInstallRunsAgainEvenIfBinaryExists(t *testing.T) {
	store := newStore(t)
	// uma was killed after the package was there but before the setup steps
	if err := os.WriteFile(store.path, []byte(`{"docker":{"status":"running"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := OpenStore(store.path)
	if err != nil {
		t.Fatal(err)
	}
	ran := false
	j := job(DockerID, false, func() error { ran = true; return nil })
	j.Installed = func() bool { return true }

	// stopping before it starts must not forget that it was cut off
	stopped, cancel := context.WithCancel(t.Context())
	cancel()
	drain(start(t, stopped, store, j))
	if ran {
		t.Fatal("ran although the setup was stopped")
	}

	drain(start(t, t.Context(), store, j))
	if !ran {
		t.Error("cut off install was skipped")
	}
}
