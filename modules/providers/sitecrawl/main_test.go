package sitecrawl_test

import (
	"os"
	"testing"
)

// These tests exercise crawling, which is off by default (CRAWL_ENABLED).
func TestMain(m *testing.M) {
	if os.Getenv("CRAWL_ENABLED") == "" {
		_ = os.Setenv("CRAWL_ENABLED", "true")
	}
	os.Exit(m.Run())
}
