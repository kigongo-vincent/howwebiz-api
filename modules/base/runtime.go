package base

import (
	"log/slog"
	"os"
	"runtime/debug"
	"runtime/metrics"
	"strconv"
	"strings"
)

// Defaults are the leanest setup (a small host shared with other
// containers); the env opens things up when there is more room.

// CrawlEnabled is the master switch for crawling (CRAWL_ENABLED, default
// false). Off, no source crawls: not at boot, not on the daily schedule,
// not to resume an interrupted run, not on a manual POST. Interrupted runs
// keep their saved cursors and resume once it is on. The API keeps
// serving what is already stored.
func CrawlEnabled() bool { return EnvBool("CRAWL_ENABLED", false) }

// LowMemory: the lean profile (LOW_MEMORY, default true; see
// ApplyMemoryProfile). LOW_MEMORY=false restores the roomy defaults.
func LowMemory() bool { return EnvBool("LOW_MEMORY", true) }

// lowMemoryDefaults: what the lean profile changes. Each is only a
// default: a value set in the environment still wins.
var lowMemoryDefaults = map[string]string{
	"CATALOG_MEMINDEX":       "false", // ~100-200MB at 700k songs; search uses the database index instead
	"CRAWL_CONCURRENCY":      "1",     // one crawl at a time across all sources
	"CRAWL_DETAIL_WORKERS":   "2",
	"HTTP_CACHE_WARM":        "false",
	"DB_MAX_CONNS":           "4",
	"DB_API_MAX_CONNS":       "4",
	"CRAWL_ON_START":         "false", // crawls wait for the schedule or a manual POST
	"CATALOG_INDEX_INTERVAL": "10m",
}

// ApplyMemoryProfile fills in the LOW_MEMORY defaults (call first thing
// in main, before anything reads the environment), then sets the Go heap
// target (SetMemoryLimit).
func ApplyMemoryProfile() {
	if LowMemory() {
		var applied []string
		for k, v := range lowMemoryDefaults {
			if strings.TrimSpace(os.Getenv(k)) == "" {
				_ = os.Setenv(k, v)
				applied = append(applied, k+"="+v)
			}
		}
		slog.Info("memory: LOW_MEMORY profile", "defaults", applied)
	}
	SetMemoryLimit()
}

// SetMemoryLimit sets the soft heap target the GC works to stay under.
// GOMEMLIMIT, when set, is used as is (the Go runtime reads it). Otherwise
// it is derived from the container's memory limit (cgroup), less what
// Redis may take in the same container, so a container capped at 512m
// gets a smaller heap than one capped at 1g. Without a cgroup limit:
// 640MiB, or 320MiB with LOW_MEMORY.
func SetMemoryLimit() {
	if os.Getenv("GOMEMLIMIT") != "" {
		slog.Info("memory: heap target from GOMEMLIMIT", "limit", mib(debug.SetMemoryLimit(-1)))
		return
	}
	limit := int64(640 << 20)
	if LowMemory() {
		limit = 320 << 20
	}
	source := "default"
	if cg := cgroupMemoryLimit(); cg > 0 {
		redis := int64(0)
		if EnvBool("REDIS_ENABLED", true) && strings.HasPrefix(Env("REDIS_ADDR", "127.0.0.1"), "127.0.0.1") {
			redis = parseBytes(Env("REDIS_MAXMEMORY", "128mb")) + 16<<20 // + Redis's own overhead
		}
		// 70% of what's left: goroutine stacks, the HTTP server's buffers
		// and the GC's own headroom live outside the heap target.
		limit = min(limit*2, max(64<<20, (cg-redis)*7/10))
		source = "container"
	}
	debug.SetMemoryLimit(limit)
	slog.Info("memory: heap target", "limit", mib(limit), "from", source)
}

// MemoryLimit is the current heap target in bytes.
func MemoryLimit() int64 { return debug.SetMemoryLimit(-1) }

// LiveHeap is the heap still in use after the last GC, in bytes.
func LiveHeap() uint64 {
	s := []metrics.Sample{{Name: "/gc/heap/live:bytes"}}
	metrics.Read(s)
	if s[0].Value.Kind() != metrics.KindUint64 {
		return 0
	}
	return s[0].Value.Uint64()
}

// cgroupMemoryLimit reads the container's memory cap (cgroup v2, then
// v1); 0 when there is none.
func cgroupMemoryLimit() int64 {
	for _, p := range []string{"/sys/fs/cgroup/memory.max", "/sys/fs/cgroup/memory/memory.limit_in_bytes"} {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		n, err := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
		if err != nil || n <= 0 || n >= 1<<50 { // "max" or v1's "unlimited" sentinel
			return 0
		}
		return n
	}
	return 0
}

// parseBytes reads Redis-style sizes: 128mb, 1gb, 64m, 500000.
func parseBytes(s string) int64 {
	s = strings.ToLower(strings.TrimSpace(s))
	mult := int64(1)
	for _, u := range []struct {
		suf string
		m   int64
	}{{"gb", 1 << 30}, {"mb", 1 << 20}, {"kb", 1 << 10}, {"g", 1 << 30}, {"m", 1 << 20}, {"k", 1 << 10}, {"b", 1}} {
		if rest, ok := strings.CutSuffix(s, u.suf); ok {
			s, mult = rest, u.m
			break
		}
	}
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil {
		return 0
	}
	return n * mult
}

func mib(n int64) string { return strconv.FormatInt(n>>20, 10) + "MiB" }
