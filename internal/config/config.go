// Package config is PCI's settings file: config.json in
// os.UserConfigDir()/PCI.
package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// DefaultPort is PCI's gRPC port. SNI uses 8191 (gRPC) and 8190 (grpc-web),
// and its README uses 8192 for grpcui, so PCI takes 8193 and both can run.
const DefaultPort = 8193

// DefaultReattachMinutes is how long PCI waits for a closed game to start again.
const DefaultReattachMinutes = 5

// MaxRecent is how many recent processes are kept.
const MaxRecent = 20

// Recent is a process the user attached to before.
type Recent struct {
	Path     string    `json:"path"`
	Name     string    `json:"name"`
	LastUsed time.Time `json:"last_used"`
}

// Settings is the file's contents.
type Settings struct {
	Port            int      `json:"grpc_port"`
	ReattachMinutes int      `json:"reattach_minutes"`
	Recent          []Recent `json:"recent"`
}

// Defaults returns the settings used when there is no file.
func Defaults() Settings {
	return Settings{Port: DefaultPort, ReattachMinutes: DefaultReattachMinutes}
}

// Store is the settings plus where they live. It is safe for concurrent use.
type Store struct {
	mu   sync.Mutex
	path string
	s    Settings
}

// Dir is os.UserConfigDir()/PCI.
func Dir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "PCI"), nil
}

// Open loads dir/config.json. A missing file gives the defaults. A broken
// file also gives the defaults and returns the parse error so it can be
// logged; it is not overwritten until the next Save.
func Open(dir string) (*Store, error) {
	st := &Store{path: filepath.Join(dir, "config.json"), s: Defaults()}
	data, err := os.ReadFile(st.path)
	if errors.Is(err, os.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	var s Settings
	if err := json.Unmarshal(data, &s); err != nil {
		return st, err
	}
	st.s = normalize(s)
	return st, nil
}

func normalize(s Settings) Settings {
	if s.Port <= 0 || s.Port > 65535 {
		s.Port = DefaultPort
	}
	if s.ReattachMinutes < 0 {
		s.ReattachMinutes = DefaultReattachMinutes
	}
	if len(s.Recent) > MaxRecent {
		s.Recent = s.Recent[:MaxRecent]
	}
	return s
}

// Path is the file name.
func (st *Store) Path() string { return st.path }

// Get returns a copy of the settings.
func (st *Store) Get() Settings {
	st.mu.Lock()
	defer st.mu.Unlock()
	s := st.s
	s.Recent = append([]Recent(nil), st.s.Recent...)
	return s
}

// Update changes the settings and saves them.
func (st *Store) Update(fn func(*Settings)) error {
	st.mu.Lock()
	fn(&st.s)
	st.s = normalize(st.s)
	data, err := json.MarshalIndent(st.s, "", "  ")
	path := st.path
	st.mu.Unlock()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// AddRecent moves this executable to the front of the recent list.
func (st *Store) AddRecent(path, name string, now time.Time) error {
	return st.Update(func(s *Settings) {
		kept := []Recent{{Path: path, Name: name, LastUsed: now}}
		for _, r := range s.Recent {
			if !SamePath(r.Path, path) {
				kept = append(kept, r)
			}
		}
		s.Recent = kept
	})
}

// ClearRecent empties the recent list.
func (st *Store) ClearRecent() error {
	return st.Update(func(s *Settings) { s.Recent = nil })
}

// SamePath compares executable paths, ignoring case on Windows and macOS.
func SamePath(a, b string) bool {
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
	}
	return filepath.Clean(a) == filepath.Clean(b)
}
