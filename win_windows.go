package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32            = syscall.NewLazyDLL("user32.dll")
	shell32           = syscall.NewLazyDLL("shell32.dll")
	pFileOperation    = shell32.NewProc("SHFileOperationW")
	pKnownFolder      = shell32.NewProc("SHGetKnownFolderPath")
	pFreeTaskMem      = syscall.NewLazyDLL("ole32.dll").NewProc("CoTaskMemFree")
	kernel32          = syscall.NewLazyDLL("kernel32.dll")
	pRegisterHotKey   = user32.NewProc("RegisterHotKey")
	pUnregisterHotKey = user32.NewProc("UnregisterHotKey")
	pPostThread       = user32.NewProc("PostThreadMessageW")
	pPeekMessage      = user32.NewProc("PeekMessageW")
	pKeyState         = user32.NewProc("GetAsyncKeyState")
	pGetMessage       = user32.NewProc("GetMessageW")
	pOpenClipboard    = user32.NewProc("OpenClipboard")
	pCloseClipboard   = user32.NewProc("CloseClipboard")
	pGetClipboardData = user32.NewProc("GetClipboardData")
	pFindWindow       = user32.NewProc("FindWindowW")
	pFindNext         = user32.NewProc("FindWindowExW")
	pSetWindowPos     = user32.NewProc("SetWindowPos")
	pSetForeground    = user32.NewProc("SetForegroundWindow")
	pForeground       = user32.NewProc("GetForegroundWindow")
	pWindowText       = user32.NewProc("GetWindowTextW")
	pKey              = user32.NewProc("keybd_event")
	pClipboardCount   = user32.NewProc("GetClipboardSequenceNumber")
	pWindowRect       = user32.NewProc("GetWindowRect")
	pPostMessage      = user32.NewProc("PostMessageW")
	pGetLong          = user32.NewProc("GetWindowLongW")
	pSetLong          = user32.NewProc("SetWindowLongW")
	pLayered          = user32.NewProc("SetLayeredWindowAttributes")
	pShowWindow       = user32.NewProc("ShowWindow")
	pShowSoon         = user32.NewProc("ShowWindowAsync")
	pVisible          = user32.NewProc("IsWindowVisible")
	pIconic           = user32.NewProc("IsIconic")
	pRedraw           = user32.NewProc("RedrawWindow")
	pThreadID         = kernel32.NewProc("GetCurrentThreadId")
	pGlobalLock       = kernel32.NewProc("GlobalLock")
	pGlobalUnlock     = kernel32.NewProc("GlobalUnlock")
	pGlobalSize       = kernel32.NewProc("GlobalSize")
	pMoveMemory       = kernel32.NewProc("RtlMoveMemory")
)

type winMsg struct {
	hwnd           uintptr
	message        uint32
	wParam, lParam uintptr
	time           uint32
	x, y           int32
	private        uint32
}

// newKey asks the thread that owns the keys to change one, because Windows ties them to that thread.
type newKey struct {
	job  int
	key  string
	done chan bool
}

var (
	keyThread uintptr
	newKeys   = make(chan newKey, 1)
)

const (
	spare      = 8      // a job's key has one of two ids, so the old key stays until the new one works
	changeKeys = 0x8001 // our own messages
	holdKeys   = 0x8003
)

func holdKey(id int, key string) bool {
	mods, code, _ := parseKey(key)
	if onMouse(code) { // Windows has no hotkeys for the mouse, so watchMouse looks at the button
		mouseMu.Lock()
		defer mouseMu.Unlock()
		mouseKeys[id] = [2]int{mods, code}
		mouseOnce.Do(func() { go watchMouse() })
		return true
	}
	ok, _, _ := pRegisterHotKey.Call(0, uintptr(id), uintptr(0x4000|mods), uintptr(code)) // 0x4000: holding the key down doesn't repeat it
	return ok != 0
}

func dropKey(id int) {
	pUnregisterHotKey.Call(0, uintptr(id))
	mouseMu.Lock()
	defer mouseMu.Unlock()
	delete(mouseKeys, id)
}

var (
	mouseMu   sync.Mutex
	mouseKeys = map[int][2]int{} // id -> the extra keys and the button
	mouseOnce sync.Once
)

func down(code uintptr) bool {
	r, _, _ := pKeyState.Call(code)
	return r&0x8000 != 0
}

// watchMouse turns a press of a side button into the same message a hotkey sends, while the game or the app is in front.
// The game still gets the button, as the app only looks.
func watchMouse() {
	was := map[int]bool{}
	for range time.Tick(20 * time.Millisecond) {
		mouseMu.Lock()
		for id, k := range mouseKeys {
			now := down(uintptr(k[1]))
			if now && !was[id] {
				mods := 0
				for bit, code := range map[int]uintptr{modCtrl: 0x11, modAlt: 0x12, modShift: 0x10} {
					if down(code) {
						mods |= bit
					}
				}
				if t := frontTitle(); mods == k[0] && (t == gameTitle || t == windowTitle) {
					pPostThread.Call(keyThread, 0x0312, uintptr(id), 0)
				}
			}
			was[id] = now
		}
		mouseMu.Unlock()
	}
}

// keyHeld says whether a key is down right now.
func keyHeld(key string) bool {
	_, code, ok := parseKey(key)
	return ok && down(uintptr(code))
}

// pauseKeys gives the keys back to Windows while the player is in another program, or takes them again.
func pauseKeys(on bool) {
	w := uintptr(0)
	if on {
		w = 1
	}
	pPostThread.Call(keyThread, holdKeys, w, 0)
}

// setHotkey gives a job, counted from 1, another key. If it returns false, the old key still works.
func setHotkey(job int, key string) bool {
	c := newKey{job, key, make(chan bool, 1)}
	newKeys <- c
	pPostThread.Call(keyThread, changeKeys, 0, 0)
	return <-c.done
}

// startHotkeys listens for the four keys. Each press runs one action, once.
func startHotkeys(keys []string, on func(int)) []string {
	ready := make(chan []string)
	go func() {
		runtime.LockOSThread()
		keyThread, _, _ = pThreadID.Call()
		var problems []string
		tries, ids, names := 10, map[int]int{}, map[int]string{}
		for i, key := range keys {
			ids[i+1], names[i+1] = i+1, key
			ok := holdKey(i+1, key)
			for ; !ok && tries > 0; tries-- { // an older copy that is still closing may hold the key
				time.Sleep(100 * time.Millisecond)
				ok = holdKey(i+1, key)
			}
			if !ok {
				problems = append(problems, keyTaken(key))
			}
		}
		var m winMsg
		pPeekMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 0) // from here on, the thread can get messages
		ready <- problems
		for {
			r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(r) <= 0 {
				return
			}
			switch m.message {
			case 0x0312:
				on(int(m.wParam) % spare)
			case changeKeys:
				c := <-newKeys
				id := (ids[c.job] + spare) % (2 * spare)
				ok := holdKey(id, c.key)
				if ok {
					dropKey(ids[c.job])
					ids[c.job], names[c.job] = id, c.key
				}
				c.done <- ok
			case holdKeys:
				for job, id := range ids {
					if m.wParam == 1 {
						dropKey(id)
					} else {
						holdKey(id, names[job])
					}
				}
			}
		}
	}()
	return <-ready
}

// systemName asks Windows itself, because the browser says "Windows 10" for every version.
func systemName() string {
	var major, minor, build uint32
	syscall.NewLazyDLL("ntdll.dll").NewProc("RtlGetNtVersionNumbers").Call(uintptr(unsafe.Pointer(&major)), uintptr(unsafe.Pointer(&minor)), uintptr(unsafe.Pointer(&build)))
	return fmt.Sprintf("Windows %d.%d, build %d", major, minor, build&0xFFFF)
}

func readClipboard() (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	opened := false
	for i := 0; i < 10 && !opened; i++ {
		r, _, _ := pOpenClipboard.Call(0)
		if opened = r != 0; !opened {
			time.Sleep(20 * time.Millisecond)
		}
	}
	if !opened {
		return "", errors.New("the clipboard is busy. Try again")
	}
	defer pCloseClipboard.Call()
	h, _, _ := pGetClipboardData.Call(13) // Unicode text
	if h == 0 {
		return "", nil
	}
	size, _, _ := pGlobalSize.Call(h)
	p, _, _ := pGlobalLock.Call(h)
	if p == 0 || size < 2 {
		return "", nil
	}
	defer pGlobalUnlock.Call(h)
	buf := make([]uint16, size/2)
	pMoveMemory.Call(uintptr(unsafe.Pointer(&buf[0])), p, uintptr(len(buf)*2))
	return syscall.UTF16ToString(buf), nil
}

func titled(title string) uintptr {
	t, _ := syscall.UTF16PtrFromString(title)
	h, _, _ := pFindWindow.Call(0, uintptr(unsafe.Pointer(t)))
	return h
}

// window finds the app's own window. The class matters: File Explorer uses the folder's name as its
// title, and the app usually lives in a folder called Exile Coach.
func window() uintptr { return windowAfter(0) }

func windowAfter(last uintptr) uintptr {
	class, _ := syscall.UTF16PtrFromString("Chrome_WidgetWin_1") // Edge and Chrome
	title, _ := syscall.UTF16PtrFromString(windowTitle)
	h, _, _ := pFindNext.Call(0, last, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(title)))
	return h
}

// windows finds all of them. There can be two, and none may stay hidden or unclickable.
func windows() (all []uintptr) {
	for h := window(); h != 0 && len(all) < 9; h = windowAfter(h) {
		all = append(all, h)
	}
	return
}

// closeWindow closes the app's window and returns where it was: left, top, right and bottom.
func closeWindow() (place [4]int32, closed bool) {
	h := window()
	if h == 0 {
		return
	}
	pWindowRect.Call(h, uintptr(unsafe.Pointer(&place)))
	for _, h := range windows() {
		pPostMessage.Call(h, 0x0010, 0, 0) // the same as clicking X
	}
	for i := 0; i < 40; i++ {
		time.Sleep(100 * time.Millisecond)
		if window() == 0 {
			time.Sleep(700 * time.Millisecond) // the browser needs a moment to finish closing
			return place, true
		}
	}
	return place, false
}

// placeWindow puts the window back where it was. It leaves a minimized window's odd position alone.
func placeWindow(p [4]int32) {
	if h := window(); h != 0 && p[0] > -30000 && p[2]-p[0] > 100 && p[3]-p[1] > 100 {
		pSetWindowPos.Call(h, 0, uintptr(p[0]), uintptr(p[1]), uintptr(p[2]-p[0]), uintptr(p[3]-p[1]), 0x0014)
	}
}

func focusWindow() {
	if h := window(); h != 0 {
		pShowWindow.Call(h, 9)
		pSetForeground.Call(h)
	}
}

func setOnTop(on bool) bool {
	h := window()
	if h == 0 {
		return false
	}
	after := ^uintptr(0) // topmost
	if !on {
		after = ^uintptr(1)
	}
	r, _, _ := pSetWindowPos.Call(h, after, 0, 0, 0, 0, 0x0013) // keep size, place and focus
	return r != 0
}

// setGlass makes the window see-through, and can let clicks go through it to whatever is behind.
func setGlass(percent int, through bool) {
	for _, h := range windows() {
		glass(h, percent, through)
	}
}

func glass(h uintptr, percent int, through bool) {
	const layered, transparent = 0x80000, 0x20
	index := uintptr(0xFFFFFFEC) // -20, the extended style
	style, _, _ := pGetLong.Call(h, index)
	want := style &^ (layered | transparent)
	if percent < 100 || through {
		want |= layered
	}
	if through {
		want |= transparent
	}
	if want != style {
		pSetLong.Call(h, index, want)
	}
	if want&layered != 0 {
		if ok, _, _ := pLayered.Call(h, 0, uintptr(percent*255/100), 2); ok == 0 { // a layered window without this can't be seen
			want &^= layered | transparent
			pSetLong.Call(h, index, want)
		}
	}
	if style&layered != 0 && want&layered == 0 {
		pRedraw.Call(h, 0, 0, 0x0485) // Windows asks for this, or the window can stay blank
	}
}

// openWindow shows the app in its own small Edge or Chrome window, or in the default browser.
func openWindow(url, profile string) error {
	for _, base := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles"), os.Getenv("LocalAppData")} {
		for _, exe := range []string{`Microsoft\Edge\Application\msedge.exe`, `Google\Chrome\Application\chrome.exe`} {
			p := filepath.Join(base, exe)
			if _, err := os.Stat(p); base != "" && err == nil {
				return exec.Command(p, "--app="+url, "--user-data-dir="+profile, "--window-size=430,820", "--no-first-run",
					"--no-default-browser-check", "--autoplay-policy=no-user-gesture-required",
					// The game needs the memory. This window shows one local page, so it can do without these.
					"--disable-extensions", "--disable-sync", "--disable-background-networking",
					"--disable-component-update", "--disk-cache-size=10485760", // Edge downloaded hundreds of MB of extras
					"--disable-features=CalculateNativeWinOcclusion,SpareRendererForSitePerProcess").Start()
			}
		}
	}
	return openBrowser(url)
}

func openBrowser(url string) error {
	url = strings.NewReplacer(" ", "%20", `"`, "%22").Replace(url) // Go would put quotes around it, and rundll32 keeps those
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

// openFolder shows a folder in Explorer.
func openFolder(dir string) error {
	if _, err := os.Stat(dir); err != nil {
		return errors.New("I can't find the folder " + dir)
	}
	return exec.Command("explorer.exe", dir).Start()
}

// folderGuard reports whether ransomware protection (Controlled folder access) is on. It only reads the setting.
func folderGuard() bool {
	for _, key := range []string{`SOFTWARE\Policies\Microsoft\Windows Defender\Windows Defender Exploit Guard\Controlled Folder Access`,
		`SOFTWARE\Microsoft\Windows Defender\Windows Defender Exploit Guard\Controlled Folder Access`} {
		var h syscall.Handle
		if syscall.RegOpenKeyEx(syscall.HKEY_LOCAL_MACHINE, syscall.StringToUTF16Ptr(key), 0, syscall.KEY_QUERY_VALUE, &h) != nil {
			continue
		}
		var on, kind uint32
		size := uint32(4)
		err := syscall.RegQueryValueEx(h, syscall.StringToUTF16Ptr("EnableControlledFolderAccess"), nil, &kind, (*byte)(unsafe.Pointer(&on)), &size)
		syscall.RegCloseKey(h)
		if err == nil && kind == syscall.REG_DWORD {
			return on == 1
		}
	}
	return false
}

func windowReady() bool { return window() != 0 }

// sizeWindow switches between the small overlay and the full window, and keeps the window where it is.
func sizeWindow(mini, large bool) {
	w, h := 430, 820
	if mini {
		w, h = 360, 230
		if large { // the text is 15% bigger, so the overlay is too
			w, h = 414, 265
		}
	}
	if win := window(); win != 0 {
		pSetWindowPos.Call(win, 0, 0, 0, uintptr(w), uintptr(h), 0x0016) // keep place, order and focus
	}
}

type fileOperation struct {
	hwnd     uintptr
	function uint32
	from, to *uint16
	flags    uint16
	aborted  int32
	mappings uintptr
	title    *uint16
}

// recycle moves one file to the Recycle Bin, so it can be restored.
func recycle(path string) error {
	from, err := syscall.UTF16FromString(path)
	if err != nil {
		return err
	}
	from = append(from, 0)                                          // the list of files ends with two zeros
	op := fileOperation{function: 3, from: &from[0], flags: 0x4454} // delete, allow undo, quiet, but warn if it can't be undone
	if r, _, _ := pFileOperation.Call(uintptr(unsafe.Pointer(&op))); r != 0 || op.aborted != 0 {
		return errors.New("Windows couldn't move the file to the Recycle Bin")
	}
	return nil
}

const gameTitle = "Path of Exile 2"

func frontTitle() string {
	h, _, _ := pForeground.Call()
	buf := make([]uint16, 256)
	pWindowText.Call(h, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf)
}

// busyElsewhere says whether the game is running but the player is in some other program.
func busyElsewhere() bool {
	t := frontTitle()
	return t != "" && t != gameTitle && t != windowTitle && titled(gameTitle) != 0
}

// showWindow shows or hides the app's window without taking the keyboard from the game.
// It doesn't wait for the window, so a busy one can't hold up the keys.
func showWindow(on bool) {
	how := uintptr(0)
	if on {
		how = 4
	}
	for _, h := range windows() {
		pShowSoon.Call(h, how)
	}
}

// minimised says whether the player put the app's window away with its own button.
func minimised() bool {
	h := window()
	r, _, _ := pIconic.Call(h)
	return h != 0 && r != 0
}

// lettingGo waits until Shift, Ctrl, Alt and the Windows key are up. With one of them down, the game would get
// another shortcut than Ctrl+C. Waiting is safer than letting go for the player: it sends nothing.
func lettingGo() bool {
	for i := 0; i < 75; i++ {
		held := false
		for _, k := range []uintptr{0x10, 0x11, 0x12, 0x5B, 0x5C} {
			held = held || down(k)
		}
		if !held {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}

// copyFromGame presses Ctrl+C once for the player, and only while the game is in front. One key press
// in, one action out: that's what the game's rules allow a tool to do.
func copyFromGame(problem *error) bool {
	if frontTitle() == windowTitle && titled(gameTitle) != 0 && !backToGame() {
		*problem = errors.New("click the game once, then press the key again")
		return false
	}
	if frontTitle() != gameTitle {
		return false // use what the player copied before
	}
	if !lettingGo() {
		*problem = errors.New("press the key again, and let go of Ctrl, Alt and Shift right after")
		return false
	}
	if frontTitle() != gameTitle { // it can change while we wait
		return false
	}
	before, _, _ := pClipboardCount.Call()
	const up = 2
	pKey.Call(0x11, 0x1D, 0, 0)
	pKey.Call(0x43, 0x2E, 0, 0)
	time.Sleep(40 * time.Millisecond)
	pKey.Call(0x43, 0x2E, up, 0)
	pKey.Call(0x11, 0x1D, up, 0)
	for i := 0; i < 25; i++ {
		time.Sleep(20 * time.Millisecond)
		if now, _, _ := pClipboardCount.Call(); now != before {
			time.Sleep(20 * time.Millisecond)
			return true
		}
	}
	*problem = errNothing
	return false
}

// backToGame gives the keyboard back to the game after a click in the app's window. The mouse is over the game again by
// then, but the game gets no keys until it's in front.
func backToGame() bool {
	pSetForeground.Call(titled(gameTitle))
	for i := 0; i < 15; i++ {
		time.Sleep(20 * time.Millisecond)
		if frontTitle() == gameTitle {
			time.Sleep(100 * time.Millisecond) // it needs a few frames to notice
			return true
		}
	}
	return false
}

// documentsFolder asks Windows where Documents is, because OneDrive or the player may have moved it.
func documentsFolder() (string, error) {
	id := syscall.GUID{Data1: 0xFDD39AD0, Data2: 0x238F, Data3: 0x46AF, Data4: [8]byte{0xAD, 0xB4, 0x6C, 0x85, 0x48, 0x03, 0x69, 0xC7}}
	var p *uint16
	r, _, _ := pKnownFolder.Call(uintptr(unsafe.Pointer(&id)), 0, 0, uintptr(unsafe.Pointer(&p)))
	defer pFreeTaskMem.Call(uintptr(unsafe.Pointer(p))) // p as it is now, and Windows wants this even after a failure
	if r != 0 || p == nil {
		return "", errors.New("Windows couldn't say where your Documents folder is")
	}
	var path []uint16
	for ; *p != 0; p = (*uint16)(unsafe.Add(unsafe.Pointer(p), 2)) {
		path = append(path, *p)
	}
	return syscall.UTF16ToString(path), nil
}
