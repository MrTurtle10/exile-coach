package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// Edge and Chrome fill the window's folder with things this app never shows: a wallet, shopping, translation, caches.
// It grew past 500 MB on a real PC.
const (
	windowLimit = 100 << 20 // under this it stays, because the browser starts faster with its caches
	oldWindow   = "window-old-"
)

// windowKeeps is what the browser needs to open the window where it was. All else it makes again.
var windowKeeps = map[string][]string{
	".":       {"Default", "Local State", "First Run", "Last Version"},
	"Default": {"Preferences", "Secure Preferences"},
}

// tidyWindow clears what the browser piled up in the window's folder, once it's too much. Call it before the window
// opens. Moving is quick, and the deleting happens in the background.
func tidyWindow(profile string) {
	old := filepath.Join(filepath.Dir(profile), oldWindow)
	if folderSize(profile) > windowLimit && browserGone(profile, 3*time.Second) {
		if trash, err := os.MkdirTemp(filepath.Dir(profile), oldWindow+"*"); err == nil {
			for _, sub := range []string{".", "Default"} {
				entries, _ := os.ReadDir(filepath.Join(profile, sub))
				for _, e := range entries {
					if !slices.Contains(windowKeeps[sub], e.Name()) {
						os.Rename(filepath.Join(profile, sub, e.Name()), filepath.Join(trash, sub+"-"+e.Name())) // what's in use stays
					}
				}
			}
		}
	}
	left, _ := filepath.Glob(old + "*") // also what an earlier start didn't finish
	go func() {
		for _, folder := range left {
			os.RemoveAll(folder)
		}
	}()
}

// browserGone waits for a browser that still closes. It holds this file for as long as it uses the folder.
func browserGone(profile string, wait time.Duration) bool {
	for end := time.Now().Add(wait); ; time.Sleep(100 * time.Millisecond) {
		if _, err := os.Lstat(filepath.Join(profile, "lockfile")); os.IsNotExist(err) {
			return true
		}
		if time.Now().After(end) {
			return false
		}
	}
}

func folderSize(folder string) (total int64) {
	filepath.WalkDir(folder, func(_ string, e fs.DirEntry, err error) error {
		if err == nil && !e.IsDir() {
			if info, err := e.Info(); err == nil {
				total += info.Size()
			}
		}
		return nil
	})
	return
}
