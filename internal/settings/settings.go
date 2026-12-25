// Package settings keeps typed settings. Only values that differ from the default are stored.
package settings

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sync"
	"time"
)

// Settings is safe for use from several goroutines. Reads come from memory.
type Settings struct {
	db    *sql.DB
	write sync.Mutex // one change at a time, so that listeners see them in order

	mu     sync.RWMutex
	values map[string]any
	listen []func(key string)
}

// Load reads the stored values. One that no longer suits its key falls back to the default instead of stopping the app.
func Load(ctx context.Context, db *sql.DB) (*Settings, error) {
	rows, err := db.QueryContext(ctx, `SELECT key, value_json FROM settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	s := &Settings{db: db, values: map[string]any{}}
	for rows.Next() {
		var key, raw string
		if err := rows.Scan(&key, &raw); err != nil {
			return nil, err
		}
		if k, err := lookup(key); err == nil {
			if v, err := k.parse(json.RawMessage(raw)); err == nil {
				s.values[key] = v
			}
		}
	}
	return s, rows.Err()
}

// OnChange calls f after every change. f must not change settings itself.
func (s *Settings) OnChange(f func(key string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.listen = append(s.listen, f)
}

// All returns every setting with its present value.
func (s *Settings) All() map[string]any {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make(map[string]any, len(keys))
	for name, k := range keys {
		out[name] = k.def
		if v, ok := s.values[name]; ok {
			out[name] = v
		}
	}
	return out
}

// Set checks and stores a value given as JSON.
func (s *Settings) Set(ctx context.Context, key string, raw json.RawMessage) error {
	k, err := lookup(key)
	if err != nil {
		return err
	}
	v, err := k.parse(raw)
	if err != nil {
		return fmt.Errorf("%w: %s", err, key)
	}
	if v == k.def {
		return s.Reset(ctx, key)
	}
	clean, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return s.change(key, v, func() error {
		_, err := s.db.ExecContext(ctx, `INSERT INTO settings (key, value_json, updated_at) VALUES (?, ?, ?)
			ON CONFLICT (key) DO UPDATE SET value_json = excluded.value_json, updated_at = excluded.updated_at`, key, string(clean), time.Now().Unix())
		return err
	})
}

// Reset goes back to the default.
func (s *Settings) Reset(ctx context.Context, key string) error {
	if _, err := lookup(key); err != nil {
		return err
	}
	return s.change(key, nil, func() error {
		_, err := s.db.ExecContext(ctx, `DELETE FROM settings WHERE key = ?`, key)
		return err
	})
}

func (s *Settings) change(key string, v any, store func() error) error {
	s.write.Lock()
	defer s.write.Unlock()
	if err := store(); err != nil {
		return err
	}
	s.mu.Lock()
	if v == nil {
		delete(s.values, key)
	} else {
		s.values[key] = v
	}
	listen := s.listen
	s.mu.Unlock()
	for _, f := range listen {
		f(key)
	}
	return nil
}

// Bool, Int and String read one setting. A wrong key or type is a mistake in the code, so it panics.
func (s *Settings) Bool(key string) bool     { return get[bool](s, key) }
func (s *Settings) Int(key string) int       { return get[int](s, key) }
func (s *Settings) String(key string) string { return get[string](s, key) }

func get[T any](s *Settings, key string) T {
	k, err := lookup(key)
	if err != nil {
		panic(err)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if v, ok := s.values[key]; ok {
		return v.(T)
	}
	return k.def.(T)
}
