//go:build !windows

package main

import (
	"errors"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

func startHotkeys([]string, func(int)) []string { return []string{"Hotkeys work only on Windows."} }
func readClipboard() (string, error)            { return "", nil }
func setHotkey(int, string) bool                { return true }
func systemName() string                        { return runtime.GOOS }
func focusWindow()                              {}
func setOnTop(bool) bool                        { return false }
func openWindow(url, _ string) error            { return exec.Command("xdg-open", url).Start() }

func openBrowser(string) error { return nil }

func windowReady() bool { return true }

func sizeWindow(mini, large bool) {}

func recycle(path string) error { return os.Remove(path) }

func showWindow(bool) {}

func windowGone() {}

func copyFromGame(*error) bool { return false }

func busyElsewhere() bool { return false }

func frontTitle() string { return "" }

func closeWindow() (place [4]int32, closed bool) { return }

func placeWindow([4]int32) {}

func documentsFolder() (string, error) {
	home, err := os.UserHomeDir()
	return filepath.Join(home, "Documents"), err
}

func setGlass(int, bool) {}

func showCard(*mouseCard, bool, bool) {}

func hideCard() bool { return false }

func keyHeld(string) bool { return false }

func pauseKeys(bool) {}

func gamePicture() (image.Image, error) { return nil, errors.New("this works only on Windows") }
