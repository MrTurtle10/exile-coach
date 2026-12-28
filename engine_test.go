package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestEngineChild is not a test. The other tests run it as a small stand-in for the calculator.
func TestEngineChild(t *testing.T) {
	if os.Getenv("EC_CHILD") == "" {
		t.Skip("only for the tests below")
	}
	fmt.Println("Loading main script...") // Path of Building talks too
	for s := bufio.NewScanner(os.Stdin); s.Scan(); {
		var q struct {
			ID int
			Op string
		}
		json.Unmarshal(s.Bytes(), &q)
		switch q.Op {
		case "crash":
			fmt.Fprintln(os.Stderr, "out of memory")
			os.Exit(3)
		case "hang":
			time.Sleep(time.Minute)
		case "flood":
			for {
				fmt.Print("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
			}
		case "bad":
			fmt.Printf("{\"id\":%d,\"error\":\"I don't know that item.\"}\n", q.ID)
		default:
			fmt.Printf("garbage\n{\"id\":%d}\n{\"id\":%d,\"pid\":%d}\n", q.ID-1, q.ID, os.Getpid())
		}
	}
	os.Exit(0)
}

func fakeEngine(t *testing.T) *Engine {
	t.Setenv("EC_CHILD", "1")
	e := newEngine(t.TempDir())
	e.command = func(string) (*exec.Cmd, error) { return exec.Command(os.Args[0], "-test.run=^TestEngineChild$"), nil }
	t.Cleanup(e.Stop)
	return e
}

// pid asks which process answers.
func pid(t *testing.T, e *Engine) int {
	t.Helper()
	b, err := e.Ask(map[string]any{"op": "ping"}, 10*time.Second)
	var a struct{ Pid int }
	if json.Unmarshal(b, &a); err != nil || a.Pid == 0 {
		t.Fatalf("answer %s, error %v", b, err)
	}
	return a.Pid
}

func TestEngineRecovers(t *testing.T) {
	e := fakeEngine(t)
	first := pid(t, e)
	var said engineSays
	if _, err := e.Ask(map[string]any{"op": "bad"}, 10*time.Second); !errors.As(err, &said) || pid(t, e) != first {
		t.Fatalf("a question it can't answer should be reported and nothing more: %v", err)
	}
	for _, op := range []string{"crash", "hang", "flood"} {
		before := pid(t, e)
		if _, err := e.Ask(map[string]any{"op": op}, 2*time.Second); err == nil || errors.As(err, &said) {
			t.Fatalf("%s: error %v", op, err)
		}
		if pid(t, e) == before {
			t.Fatalf("%s: the same process still answers", op)
		}
		if b, _ := os.ReadFile(filepath.Join(e.dir, "engine.log")); op == "crash" && !strings.Contains(string(b), "out of memory") {
			t.Fatalf("the log doesn't say why it stopped: %q", b)
		}
	}
	// More than a pipe holds, to a process that isn't reading.
	if _, err := e.Ask(map[string]any{"op": "hang", "fill": strings.Repeat("x", 1<<20)}, time.Second); err == nil {
		t.Fatal("no error from a stuck process")
	}
	before := pid(t, e)
	e.run.cmd.Process.Kill() // somebody ends it in Task Manager
	<-e.run.done
	if pid(t, e) == before {
		t.Fatal("it didn't start again")
	}
}

func TestEngineRests(t *testing.T) {
	e := fakeEngine(t)
	e.idle = 200 * time.Millisecond
	pid(t, e)
	e.mu.Lock()
	run := e.run
	e.mu.Unlock()
	if run == nil {
		t.Fatal("it stopped at once")
	}
	select {
	case <-run.done:
	case <-time.After(10 * time.Second):
		t.Fatal("it still runs, with nothing to do")
	}
	pid(t, e)
}

func TestEngineWontStart(t *testing.T) {
	e := newEngine(t.TempDir())
	tries := 0
	e.command = func(string) (*exec.Cmd, error) { tries++; return exec.Command(filepath.Join(e.dir, "missing")), nil }
	for range 3 {
		if _, err := e.Ask(map[string]any{"op": "ping"}, time.Second); err == nil {
			t.Fatal("no error")
		}
	}
	if tries != 1 {
		t.Fatalf("tried %d times in a row", tries)
	}
}

func TestUnpackEngine(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Zoë Łukasz 数据")
	for _, d := range []string{"engine-0123456789ab", "engine-mine", "window"} {
		os.MkdirAll(filepath.Join(dir, d), 0o700)
	}
	var wg sync.WaitGroup
	for range 3 { // copies of the app that start together
		wg.Go(func() {
			if _, err := unpackEngine(dir); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	folder, err := unpackEngine(dir)
	if err != nil {
		t.Fatal(err)
	}
	gems, dll := filepath.Join(folder, "src", "Data", "Gems.lua"), filepath.Join(folder, "lua51.dll")
	good, _ := os.ReadFile(gems)
	os.WriteFile(gems, good[:len(good)/2], 0o600)
	os.Remove(dll)
	unpackEngine(dir)
	if b, _ := os.ReadFile(gems); len(b) == 0 || string(b) != string(good) {
		t.Error("a damaged file wasn't repaired")
	}
	if _, err := os.Stat(dll); err != nil {
		t.Error("a missing file didn't come back")
	}
	left, _ := filepath.Glob(filepath.Join(dir, "*"))
	if len(left) != 3 {
		t.Errorf("only the older engine folder should go: %v", left)
	}
	if left, _ := filepath.Glob(filepath.Join(folder, "src", "Data", "new-*")); len(left) != 0 {
		t.Errorf("unfinished files stayed: %v", left)
	}
}

// TestEnginePacked fails when a script changed after tools/build_engine.py ran.
func TestEnginePacked(t *testing.T) {
	folder, err := unpackEngine(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	scripts, _ := filepath.Glob("engine/*.lua")
	for _, f := range scripts {
		now, _ := os.ReadFile(f)
		if packed, _ := os.ReadFile(filepath.Join(folder, f)); string(packed) != string(now) {
			t.Errorf("%s changed: run tools/build_engine.py again", f)
		}
	}
	if len(scripts) == 0 {
		t.Error("no scripts")
	}
}

// TestRealEngine runs the packed calculator. It needs a Lua: EC_LUA="python3 luarun.py".
func TestRealEngine(t *testing.T) {
	if os.Getenv("EC_LUA") == "" {
		t.Skip("set EC_LUA to run the real calculator")
	}
	e := newEngine(t.TempDir())
	defer e.Stop()
	b, err := e.Ask(map[string]any{"op": "ping"}, 20*time.Second)
	if err != nil {
		log, _ := os.ReadFile(filepath.Join(e.dir, "engine.log"))
		t.Fatalf("%v\n%s", err, log)
	}
	t.Logf("%s", b)
}

func TestAnswersKept(t *testing.T) {
	e := fakeEngine(t)
	ask := func(e *Engine, item string) string {
		t.Helper()
		b, err := e.Ask(map[string]any{"op": "swap", "item": item}, 10*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	first, other := ask(e, "ring"), ask(e, "belt")
	if first == other || ask(e, "ring") != first {
		t.Fatal("the same question should give the same answer, and another question another one")
	}
	e.Ask(map[string]any{"op": "bad"}, 10*time.Second)
	if len(e.known.Order) != 2 {
		t.Fatal("only good answers are kept:", e.known.Order)
	}
	e.Stop()
	later := newEngine(e.dir)
	later.command = func(string) (*exec.Cmd, error) { t.Error("it started for a known question"); return nil, errStopped }
	if ask(later, "ring") != first {
		t.Fatal("it forgot the answer")
	}
	path := filepath.Join(e.dir, "answers.json.gz")
	if len(readAnswers(path, "engine-new").Known) != 0 {
		t.Fatal("another calculator may answer differently")
	}
	os.WriteFile(path, []byte("broken"), 0o600)
	s := readAnswers(path, engineName())
	for i := range answersKept + 5 {
		s.put(fmt.Sprint(i), json.RawMessage("{}"))
	}
	if len(s.Known) != answersKept || s.get("4") != nil || s.get("5") == nil {
		t.Fatal("the oldest answers should make room")
	}
	if files, _ := filepath.Glob(filepath.Join(e.dir, "answers-*")); len(files) != 0 {
		t.Fatal("left behind:", files)
	}
}
