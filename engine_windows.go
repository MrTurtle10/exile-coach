package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

// engineCommand starts this same exe again, as the calculator.
func engineCommand(string) (*exec.Cmd, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(exe); err != nil { // settle renamed it while it runs, and Windows still gives the old name
		exe = filepath.Join(filepath.Dir(exe), "ExileCoach.exe")
	}
	cmd := exec.Command(exe, engineFlag)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x4000} // below normal priority: the game goes first
	return cmd, nil
}

func calmDown(*os.Process) {}

// engineMain is the whole life of the calculator's process. Its working folder is src in the unpacked files.
func engineMain() {
	go endWithParent()
	if err := runLua(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// endWithParent covers what a closed stdin can't: the app is gone while a long calculation runs.
func endWithParent() {
	if p, err := os.FindProcess(os.Getppid()); err == nil {
		p.Wait()
	}
	os.Exit(0)
}

// startLua runs main.lua the way a Lua program would, and turns a failure into text with its place in the script.
const startLua = `arg = { [0] = "../engine/main.lua" }
local ok, err = xpcall(assert(loadfile(arg[0])), debug.traceback)
if not ok then error(err, 0) end`

// runLua loads Path of Building's own Lua. All paths the script uses are relative, so no folder name can trip it up.
func runLua() error {
	runtime.LockOSThread() // Lua stays on one thread
	path, err := filepath.Abs("../lua51.dll")
	if err != nil {
		return err
	}
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	// 8: look for the files it needs in its own folder first
	h, _, err := kernel32.NewProc("LoadLibraryExW").Call(uintptr(unsafe.Pointer(name)), 0, 8)
	if h == 0 {
		return fmt.Errorf("lua51.dll didn't load: %w", err)
	}
	dll := &syscall.DLL{Name: path, Handle: syscall.Handle(h)}
	var newState, openLibs, load, call, text *syscall.Proc
	for name, p := range map[string]**syscall.Proc{"luaL_newstate": &newState, "luaL_openlibs": &openLibs,
		"luaL_loadstring": &load, "lua_pcall": &call, "lua_tolstring": &text} {
		if *p, err = dll.FindProc(name); err != nil {
			return err
		}
	}
	l, _, _ := newState.Call()
	if l == 0 {
		return errors.New("Lua didn't start")
	}
	openLibs.Call(l)
	script, _ := syscall.BytePtrFromString(startLua)
	r, _, _ := load.Call(l, uintptr(unsafe.Pointer(script)))
	if int32(r) == 0 {
		r, _, _ = call.Call(l, 0, 0, 0)
	}
	if int32(r) == 0 {
		return nil
	}
	var size uintptr
	p, _, _ := text.Call(l, ^uintptr(0), uintptr(unsafe.Pointer(&size))) // -1: the message on top of the stack
	if p == 0 {
		return errors.New("Lua failed without a message")
	}
	msg := make([]byte, size+1)
	pMoveMemory.Call(uintptr(unsafe.Pointer(&msg[0])), p, size)
	return errors.New(string(msg[:size]))
}
