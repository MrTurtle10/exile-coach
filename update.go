package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Release describes a newer version that was saved next to the app, in update.json.
type Release struct {
	Version, File, SHA256 string
	Notes                 []string
}

var versionedExe = regexp.MustCompile(`^ExileCoach-(\d+(?:\.\d+)+)\.exe$`)

func newer(a, b string) bool {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < max(len(x), len(y)); i++ {
		n, m := 0, 0
		if i < len(x) {
			n, _ = strconv.Atoi(x[i])
		}
		if i < len(y) {
			m, _ = strconv.Atoi(y[i])
		}
		if n != m {
			return n > m
		}
	}
	return false
}

func appFolder() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Dir(exe)
}

// findUpdate returns a newer version once its file is complete: the checksum must match.
func findUpdate(dir string) *Release {
	raw, err := os.ReadFile(filepath.Join(dir, "update.json"))
	r := &Release{}
	if dir == "" || err != nil || json.Unmarshal(raw, r) != nil || !newer(r.Version, version) {
		return nil
	}
	if m := versionedExe.FindStringSubmatch(r.File); m == nil || m[1] != r.Version {
		return nil
	}
	b, err := os.ReadFile(filepath.Join(dir, r.File))
	if err != nil {
		return nil
	}
	if sum := sha256.Sum256(b); !strings.EqualFold(hex.EncodeToString(sum[:]), r.SHA256) {
		return nil
	}
	return r
}

// startUpdate runs the new version. It asks this copy to close, then closes this window and opens its own.
func startUpdate(dir, dataDir string, windowOpen bool) error {
	r := findUpdate(dir) // check again just before running it
	if r == nil {
		return errors.New("the update is missing or damaged. This version still works")
	}
	args := []string{"-data", dataDir}
	if windowOpen {
		args = append(args, "-no-window")
	}
	c := exec.Command(filepath.Join(dir, r.File), args...)
	c.Dir = dir
	if c.Start() != nil {
		return fmt.Errorf("Windows wouldn't start the update. Open %s in the app's folder yourself", r.File)
	}
	return nil
}

// oldVersions lists this app's older files in its own folder, and nothing else.
func oldVersions(dir, self string) (old []string) {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if e.IsDir() || strings.EqualFold(e.Name(), self) {
			continue
		}
		m := versionedExe.FindStringSubmatch(e.Name())
		if m != nil && newer(version, m[1]) || m == nil && strings.EqualFold(e.Name(), "ExileCoach.exe") && versionedExe.MatchString(self) {
			old = append(old, filepath.Join(dir, e.Name()))
		}
	}
	return
}

// settle runs once this version has worked for a while. Older versions go to the Recycle Bin,
// and this one takes the plain name, so a shortcut keeps working.
func settle() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	dir, self := filepath.Dir(exe), filepath.Base(exe)
	if !versionedExe.MatchString(self) {
		return
	}
	for _, f := range oldVersions(dir, self) {
		if recycle(f) != nil {
			return // still in use: try again next time
		}
	}
	plain := filepath.Join(dir, "ExileCoach.exe")
	if _, err := os.Stat(plain); os.IsNotExist(err) {
		os.Rename(exe, plain) // Windows allows this while the app runs
	}
}

// watchUpdates looks for a new version every few seconds, and settles in once the window has been open for a while.
func (a *App) watchUpdates() {
	dir, settled, last := appFolder(), false, ""
	for started := time.Now(); ; time.Sleep(5 * time.Second) {
		a.mu.Lock()
		open := len(a.clients) > 0
		a.mu.Unlock()
		if !settled && open && time.Since(started) > 20*time.Second {
			settled = true
			settle()
		}
		a.mu.Lock()
		if n := len(a.S.Held); n > 0 {
			if a.heldState(); len(a.S.Held) < n { // the player copied the file over
				a.filtersAt = time.Time{}
				a.save()
				a.push()
			}
		}
		if !a.lowered.IsZero() && (len(a.S.Held) == 0 || time.Since(a.lowered) > 2*time.Minute) {
			a.lowered = time.Time{}
			setOnTop(a.S.OnTop)
		}
		a.mu.Unlock()
		st, err := os.Stat(filepath.Join(dir, "update.json"))
		if err != nil {
			continue
		}
		if key := st.ModTime().String(); key != last {
			r := findUpdate(dir)
			if r != nil || time.Since(st.ModTime()) > time.Minute {
				last = key // until then the new file may still be arriving
			}
			a.mu.Lock()
			if r != nil {
				a.update = r
				a.push()
			}
			a.mu.Unlock()
		}
	}
}
