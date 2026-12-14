package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDefaultsAndRoundTrip(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := st.Get(); got.Port != DefaultPort || got.ReattachMinutes != 5 || len(got.Recent) != 0 {
		t.Fatalf("defaults %+v", got)
	}
	now := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	a := filepath.Join(dir, "a", "A.exe")
	b := filepath.Join(dir, "b", "B.exe")
	if err := st.AddRecent(a, "A.exe", now); err != nil {
		t.Fatal(err)
	}
	if err := st.AddRecent(b, "B.exe", now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := st.AddRecent(a, "A.exe", now.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := st.Update(func(s *Settings) { s.Port = 9000; s.ReattachMinutes = 3 }); err != nil {
		t.Fatal(err)
	}

	again, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := again.Get()
	if got.Port != 9000 || got.ReattachMinutes != 3 {
		t.Fatalf("reloaded %+v", got)
	}
	if len(got.Recent) != 2 || got.Recent[0].Path != a || got.Recent[1].Path != b {
		t.Fatalf("recent order %+v", got.Recent)
	}
	if err := again.ClearRecent(); err != nil {
		t.Fatal(err)
	}
	if len(again.Get().Recent) != 0 {
		t.Fatal("clear")
	}
}

func TestBrokenFileGivesDefaults(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte("{nope"), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := Open(dir)
	if err == nil {
		t.Fatal("expected a parse error")
	}
	if st.Get().Port != DefaultPort {
		t.Fatal("not defaults")
	}
}
