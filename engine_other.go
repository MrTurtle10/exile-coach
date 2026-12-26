//go:build !windows

package main

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

// engineCommand uses a Lua from outside, for tests: EC_LUA="python3 luarun.py", which runs the script it gets.
func engineCommand(string) (*exec.Cmd, error) {
	lua := strings.Fields(os.Getenv("EC_LUA"))
	if len(lua) == 0 {
		return nil, errors.New("the damage numbers work only on Windows")
	}
	return exec.Command(lua[0], append(lua[1:], "../engine/main.lua")...), nil
}

// calmDown lets the game go first.
func calmDown(p *os.Process) { syscall.Setpriority(syscall.PRIO_PROCESS, p.Pid, 10) }

func engineMain() {}
