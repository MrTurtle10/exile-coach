package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTidyWindow(t *testing.T) {
	dir := t.TempDir()
	profile := filepath.Join(dir, "window")
	put := func(name string, size int64) {
		p := filepath.Join(profile, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(p), 0o700)
		if os.WriteFile(p, nil, 0o600) != nil || os.Truncate(p, size) != nil {
			t.Fatal("couldn't write", name)
		}
	}
	has := func(name string) bool {
		_, err := os.Stat(filepath.Join(profile, filepath.FromSlash(name)))
		return err == nil
	}
	os.WriteFile(filepath.Join(dir, "state.json"), []byte("{}"), 0o600)
	put("Local State", 10)
	put("Default/Preferences", 10)
	put("Default/Cache/data_1", 1000)
	put("Edge Wallet/1.0/wallet.js", 1000)
	tidyWindow(profile)
	if !has("Default/Cache/data_1") || !has("Edge Wallet") {
		t.Error("a small folder must stay as it is")
	}

	put("component_crx_cache/big", windowLimit)
	put("lockfile", 0)
	if browserGone(profile, 0) {
		t.Error("the browser still uses the folder")
	}
	os.Remove(filepath.Join(profile, "lockfile"))
	tidyWindow(profile)
	for _, name := range []string{"Default/Cache", "Edge Wallet", "component_crx_cache"} {
		if has(name) {
			t.Error(name, "should be gone")
		}
	}
	if !has("Local State") || !has("Default/Preferences") {
		t.Error("the window forgets its place")
	}
	for i := 0; ; i++ {
		left, _ := filepath.Glob(filepath.Join(dir, oldWindow+"*"))
		if len(left) == 0 {
			break
		}
		if i == 100 {
			t.Fatal("still there:", left)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if _, err := os.Stat(filepath.Join(dir, "state.json")); err != nil {
		t.Error("the player's own data is gone")
	}
}
