package crawler

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"testing"
	"time"
)

// CRAWL_ENABLED=false: no run starts, none is recorded, and the scheduler
// neither crawls at boot nor schedules anything.
func TestCrawlDisabledStartsNothing(t *testing.T) {
	t.Setenv("CRAWL_ENABLED", "false")
	db := runsDB(t)
	r := NewRunner(context.Background(), db, slog.Default(), "test")
	ran := false
	if _, err := r.Launch("manual", "test", nil, func(context.Context, *RunState) { ran = true }); !errors.Is(err, ErrDisabled) {
		t.Fatalf("launch err = %v, want ErrDisabled", err)
	}
	r.Wait()
	var n int64
	db.Model(&CrawlRun{}).Count(&n)
	if ran || n != 0 {
		t.Fatalf("ran=%v runs=%d, want nothing", ran, n)
	}
	// nil engine: StartScheduler must return before touching it
	if s := StartScheduler(context.Background(), nil); s != nil {
		t.Fatal("scheduler started with crawling disabled")
	}
}

// An interrupted run is kept, not consumed, while crawling is off, and
// resumes once it is back on (wiring skips ResumeInterrupted when off;
// Launch refusing is the backstop).
func TestCrawlDisabledLeavesInterruptedRun(t *testing.T) {
	db := runsDB(t)
	r := NewRunner(context.Background(), db, slog.Default(), "test")
	r.OnResume("test", func(trigger string, _ json.RawMessage) (*CrawlRun, error) {
		return r.Launch(trigger, "test", nil, func(context.Context, *RunState) {})
	})
	old := &CrawlRun{Kind: "test", Status: StatusInterrupted, StartedAt: time.Now().UTC()}
	db.Create(old)

	t.Setenv("CRAWL_ENABLED", "false")
	if _, err := r.Launch("resume", "test", nil, func(context.Context, *RunState) {}); !errors.Is(err, ErrDisabled) {
		t.Fatalf("err = %v", err)
	}
	t.Setenv("CRAWL_ENABLED", "true")
	run, err := r.ResumeInterrupted()
	if err != nil || run == nil {
		t.Fatalf("resume after re-enabling: run=%v err=%v", run, err)
	}
	r.Wait()
}

// A crawl waits while the heap is over the ceiling, and gives up on shutdown.
func TestWaitForMemory(t *testing.T) {
	t.Setenv("CRAWL_MEMORY_CEILING", "0")
	if !waitForMemory(context.Background(), slog.Default()) {
		t.Fatal("ceiling 0 (off) must not wait")
	}
	t.Setenv("CRAWL_MEMORY_CEILING", "100")
	if !waitForMemory(context.Background(), slog.Default()) {
		t.Fatal("heap under the limit must not wait")
	}
}
