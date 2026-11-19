package base

import (
	"os"
	"testing"
)

func TestParseBytes(t *testing.T) {
	for in, want := range map[string]int64{"128mb": 128 << 20, "1gb": 1 << 30, "64m": 64 << 20, "500000": 500000, " 48MB ": 48 << 20, "junk": 0} {
		if got := parseBytes(in); got != want {
			t.Errorf("parseBytes(%q) = %d, want %d", in, got, want)
		}
	}
}

// LOW_MEMORY fills in defaults but never overrides what the env sets.
func TestLowMemoryProfile(t *testing.T) {
	t.Setenv("LOW_MEMORY", "true")
	t.Setenv("CRAWL_CONCURRENCY", "2")
	for k := range lowMemoryDefaults {
		if k != "CRAWL_CONCURRENCY" {
			t.Setenv(k, "") // registers cleanup; empty counts as unset
		}
	}
	t.Setenv("GOMEMLIMIT", "")
	ApplyMemoryProfile()
	if v := os.Getenv("CRAWL_CONCURRENCY"); v != "2" {
		t.Fatalf("CRAWL_CONCURRENCY = %q, the env's value must win", v)
	}
	if EnvBool("CATALOG_MEMINDEX", true) || EnvBool("CRAWL_ON_START", true) {
		t.Fatal("low-memory defaults not applied")
	}
	if MemoryLimit() > 640<<20 {
		t.Fatalf("heap target %d, want <= 640MiB", MemoryLimit())
	}
}

// Unset, everything is at its leanest: crawling off, lean profile on.
func TestLeanByDefault(t *testing.T) {
	t.Setenv("CRAWL_ENABLED", "")
	t.Setenv("LOW_MEMORY", "")
	if CrawlEnabled() || !LowMemory() {
		t.Fatalf("defaults: crawl=%v lowMemory=%v, want false/true", CrawlEnabled(), LowMemory())
	}
	t.Setenv("CRAWL_ENABLED", "true")
	t.Setenv("LOW_MEMORY", "false")
	if !CrawlEnabled() || LowMemory() {
		t.Fatal("env must open things up")
	}
}
