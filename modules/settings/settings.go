// Package settings provides DB-backed runtime configuration so the owner can
// update crawl settings through the UI without touching env files or restarting
// the process. Each key falls back to the process environment when no DB value
// is set, so existing .env files keep working as-is.
package settings

import (
	"os"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// AppSetting is one runtime config entry in the database.
type AppSetting struct {
	Key       string    `gorm:"primaryKey;size:120"`
	Value     string    `gorm:"type:text;not null;default:''"`
	UpdatedAt time.Time `gorm:"autoUpdateTime"`
}

func (AppSetting) TableName() string { return "app_settings" }

// KeyMeta describes one configurable key shown in the UI.
type KeyMeta struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Secret bool   `json:"secret"` // mask the value on GET
	Hint   string `json:"hint"`   // short help text
}

// Known is the fixed list of keys the UI can configure.
var Known = []KeyMeta{
	{Key: "CRAWL_ENABLED", Label: "Crawling", Secret: false,
		Hint: "Master switch. true = crawls run on schedule and can be triggered manually; false = no crawls start (interrupted runs resume when re-enabled)."},
	{Key: "CRAWL_PAGES", Label: "Pages per crawl", Secret: false,
		Hint: "How many pages to fetch per target per run (1–500). Lower = faster, less data."},
	{Key: "CRAWL_ON_START", Label: "Crawl on start", Secret: false,
		Hint: "true = run a full crawl when the server boots. false = wait for the schedule."},
	{Key: "LOW_MEMORY", Label: "Low memory mode", Secret: false,
		Hint: "true = lean profile (less RAM, fewer workers). false = standard profile (more throughput)."},
}

// S is the process-wide settings store, initialised by Init.
// It is safe to call S.Get before Init returns: it falls back to os.Getenv.
var S = &Store{cache: map[string]string{}}

// Init connects the store to the database and loads saved values into memory.
// Call this once at startup before serving requests.
func Init(db *gorm.DB) error {
	S.db = db
	return S.reload()
}

// Store is the runtime settings store. Get reads DB first, falls back to the
// process environment, so existing .env files work without any changes.
type Store struct {
	db    *gorm.DB
	mu    sync.RWMutex
	cache map[string]string
}

// New creates a Store, loads all saved settings into memory, and returns it.
func New(db *gorm.DB) (*Store, error) {
	s := &Store{db: db, cache: map[string]string{}}
	return s, s.reload()
}

func (s *Store) reload() error {
	var rows []AppSetting
	if err := s.db.Find(&rows).Error; err != nil {
		return err
	}
	s.mu.Lock()
	for _, r := range rows {
		s.cache[r.Key] = r.Value
	}
	s.mu.Unlock()
	return nil
}

// Get returns the value for key: DB-stored value first (empty string counts as
// "not set"), then os.Getenv fallback.
func (s *Store) Get(key string) string {
	s.mu.RLock()
	v, ok := s.cache[key]
	s.mu.RUnlock()
	if ok && v != "" {
		return v
	}
	return os.Getenv(key)
}

// Set saves a key-value pair to the DB and updates the in-memory cache
// immediately so callers see the new value without a restart.
func (s *Store) Set(key, value string) error {
	row := AppSetting{Key: key, Value: strings.TrimSpace(value)}
	if err := s.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "key"}},
		DoUpdates: clause.AssignmentColumns([]string{"value", "updated_at"}),
	}).Create(&row).Error; err != nil {
		return err
	}
	s.mu.Lock()
	s.cache[key] = row.Value
	s.mu.Unlock()
	return nil
}

// Values returns the current effective value for every known key.
// Secret keys are masked (last 4 chars visible, rest replaced with •).
func (s *Store) Values() []Entry {
	out := make([]Entry, len(Known))
	for i, km := range Known {
		v := s.Get(km.Key)
		display := v
		if km.Secret && len(v) > 4 {
			display = strings.Repeat("•", len(v)-4) + v[len(v)-4:]
		} else if km.Secret && v != "" {
			display = strings.Repeat("•", len(v))
		}
		out[i] = Entry{
			KeyMeta: km,
			Set:     v != "",
			Display: display,
		}
	}
	return out
}

// Entry is one key with its display value returned by the API.
type Entry struct {
	KeyMeta
	Set     bool   `json:"set"`     // whether a value is configured at all
	Display string `json:"display"` // masked for secrets, full for non-secrets
}
