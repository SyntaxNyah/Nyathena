package settings

import (
	"os"
	"path/filepath"
	"testing"
)

// TestNewIPIDModcallLogLimitDefaults pins the documented defaults for the
// new-IPID modcall log limit: on, 10-hour age threshold, 1-hour buffer.
func TestNewIPIDModcallLogLimitDefaults(t *testing.T) {
	conf := DefaultConfig()
	if !conf.NewIPIDModcallLogLimit {
		t.Error("NewIPIDModcallLogLimit default = false, want true (the limit is on by default)")
	}
	if conf.NewIPIDModcallMinAgeHours != 10 {
		t.Errorf("NewIPIDModcallMinAgeHours default = %d, want 10", conf.NewIPIDModcallMinAgeHours)
	}
	if conf.NewIPIDModcallBufferHours != 1 {
		t.Errorf("NewIPIDModcallBufferHours default = %d, want 1", conf.NewIPIDModcallBufferHours)
	}
}

// TestNewIPIDModcallLogLimitConfigKeys decodes the three settings from a
// [Server] table so a renamed TOML tag cannot silently fall back to the
// defaults.
func TestNewIPIDModcallLogLimitConfigKeys(t *testing.T) {
	dir := t.TempDir()
	previous := ConfigPath
	ConfigPath = dir
	t.Cleanup(func() { ConfigPath = previous })

	doc := "[Server]\n" +
		"new_ipid_modcall_log_limit = false\n" +
		"new_ipid_modcall_min_age_hours = 3\n" +
		"new_ipid_modcall_buffer_hours = 2\n"
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}

	conf := DefaultConfig()
	if err := conf.Load(); err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if conf.NewIPIDModcallLogLimit {
		t.Error("NewIPIDModcallLogLimit = true after loading false")
	}
	if conf.NewIPIDModcallMinAgeHours != 3 {
		t.Errorf("NewIPIDModcallMinAgeHours = %d, want 3", conf.NewIPIDModcallMinAgeHours)
	}
	if conf.NewIPIDModcallBufferHours != 2 {
		t.Errorf("NewIPIDModcallBufferHours = %d, want 2", conf.NewIPIDModcallBufferHours)
	}
}
