package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// engineZip is Path of Building 2's own calculator with engine/main.lua, packed by tools/build_engine.py.
//
//go:embed data/engine.zip
var engineZip []byte

// engineFlag makes the app's exe run the calculator instead of the app.
const engineFlag = "-engine"

func isEngine() bool { return len(os.Args) == 2 && os.Args[1] == engineFlag }

// Engine runs the damage calculator in a process of its own, so a crash or a leak there never hurts the app.
// It starts with the first question and stops when nobody asked anything for a while. When the app
// ends in any way, the calculator ends too.
type Engine struct {
	mu        sync.Mutex  // one question at a time
	off       atomic.Bool // the player turned it off, so nothing starts it
	dir       string      // the app's data folder
	run       *engineRun
	last      int // the last question's id
	used      time.Time
	saving    bool      // its answers will be written soon
	failed    time.Time // when it last wouldn't start
	problem   error
	idle      time.Duration
	startWait time.Duration
	command   func(folder string) (*exec.Cmd, error)
	known     *answers
}

// engineRun is one running calculator.
type engineRun struct {
	cmd   *exec.Cmd
	in    io.WriteCloser
	lines chan []byte // what it answers. Closed when it ends
	done  chan bool   // closed once the process is gone
	log   *tail
}

// engineSays is a problem the calculator reported itself, such as an item it can't read.
type engineSays string

func (e engineSays) Error() string { return string(e) }

var errOff = errors.New("the damage calculator is turned off")

var errStopped = errors.New("the damage calculator stopped unexpectedly")

func newEngine(dir string) *Engine {
	return &Engine{dir: dir, idle: 2 * time.Minute, startWait: time.Minute, command: engineCommand}
}

// Ask sends one question, such as {"op": "ping"}, and returns the whole answer. The time to start the calculator
// (some seconds) and to wait for other questions comes on top of wait. Never call it while holding App.mu.
func (e *Engine) Ask(question map[string]any, wait time.Duration) (json.RawMessage, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.off.Load() {
		return nil, errOff
	}
	if e.known == nil {
		e.known = readAnswers(filepath.Join(e.dir, "answers.json.gz"), engineName())
	}
	key := questionKey(question)
	if answer := e.known.get(key); answer != nil {
		return answer, nil
	}
	if err := e.start(); err != nil {
		return nil, err
	}
	answer, err := e.ask(question, wait)
	e.used = time.Now()
	if err == nil && question["op"] != "ping" {
		if e.known.put(key, answer); !e.saving {
			e.saving = true
			time.AfterFunc(5*time.Second, e.save) // together, because answers come in bursts
		}
	}
	return answer, err
}

func (e *Engine) save() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.saving = false
	e.known.save()
}

// Stop ends the calculator after the question it's working on. The next question starts it again.
func (e *Engine) Stop() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.stop()
}

func (e *Engine) stop() {
	if e.known != nil {
		e.known.save()
	}
	if e.run == nil {
		return
	}
	e.run.in.Close() // it ends by itself when nothing more can come
	select {
	case <-e.run.done:
	case <-time.After(2 * time.Second):
		e.run.kill()
	}
	e.run = nil
}

func (e *Engine) start() error {
	if e.run != nil {
		select {
		case <-e.run.done: // it crashed or somebody ended it
			e.run = nil
		default:
			return nil
		}
	}
	if time.Since(e.failed) < time.Minute { // don't make the player wait for the same failure again and again
		return e.problem
	}
	err := e.launch()
	if err != nil {
		e.failed, e.problem = time.Now(), err
	}
	return err
}

func (e *Engine) launch() error {
	folder, err := unpackEngine(e.dir)
	if err != nil {
		return fmt.Errorf("I couldn't unpack the damage calculator: %w", err)
	}
	cmd, err := e.command(folder)
	if err != nil {
		return err
	}
	cmd.Dir = filepath.Join(folder, "src")
	cmd.Env = engineEnv(os.Environ())
	run, err := runEngine(cmd)
	if err != nil {
		return fmt.Errorf("I couldn't start the damage calculator: %w", err)
	}
	e.run, e.used = run, time.Now()
	var said engineSays
	if _, err := e.ask(map[string]any{"op": "ping"}, e.startWait); err != nil && !errors.As(err, &said) {
		return err
	}
	go e.rest(run)
	return nil
}

// engineEnv leaves out settings that would change how Lua or Path of Building starts.
func engineEnv(env []string) (out []string) {
	for _, v := range env {
		name, _, _ := strings.Cut(strings.ToUpper(v), "=")
		if name != "CI" && name != "REGENERATE_MOD_CACHE" && !strings.HasPrefix(name, "LUA_") {
			out = append(out, v)
		}
	}
	return
}

// rest stops the calculator when it had nothing to do for a while. It needs 300 MB of memory or more.
func (e *Engine) rest(run *engineRun) {
	t := time.NewTicker(e.idle / 4)
	defer t.Stop()
	for {
		select {
		case <-run.done:
			return
		case <-t.C:
		}
		e.mu.Lock()
		if e.run == run && time.Since(e.used) >= e.idle {
			e.stop()
		}
		e.mu.Unlock()
	}
}

// ask needs a running calculator. One that stays silent or breaks off is ended, and the next question starts a new one.
func (e *Engine) ask(question map[string]any, wait time.Duration) (json.RawMessage, error) {
	run := e.run
	e.last++
	q := maps.Clone(question)
	q["id"] = e.last
	b, err := json.Marshal(q)
	if err != nil {
		return nil, err
	}
	go run.in.Write(append(b, '\n')) // a stuck calculator doesn't read. A failed write shows up as its end below
	late := time.After(wait)
	for {
		select {
		case line, ok := <-run.lines:
			if !ok {
				run.kill()
				e.run = nil
				os.WriteFile(filepath.Join(e.dir, "engine.log"), run.log.b, 0o600) // to find out why
				return nil, errStopped
			}
			var a struct {
				ID    int    `json:"id"`
				Error string `json:"error"`
			}
			if json.Unmarshal(line, &a) != nil || a.ID != e.last {
				continue // something Path of Building printed
			}
			if a.Error != "" {
				return nil, engineSays(a.Error)
			}
			return line, nil
		case <-late:
			run.kill()
			e.run = nil
			return nil, errors.New("the damage calculator took too long")
		}
	}
}

func runEngine(cmd *exec.Cmd) (*engineRun, error) {
	r := &engineRun{cmd: cmd, lines: make(chan []byte, 16), done: make(chan bool), log: &tail{}}
	cmd.Stderr = r.log
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	calmDown(cmd.Process)
	r.in = in
	go func() {
		s := bufio.NewScanner(out)
		s.Buffer(nil, 16<<20)
		for s.Scan() {
			r.lines <- bytes.Clone(s.Bytes())
		}
		cmd.Process.Kill() // an endless line can't be an answer
		cmd.Wait()
		close(r.lines)
		close(r.done)
	}()
	return r, nil
}

func (r *engineRun) kill() {
	r.cmd.Process.Kill()
	for range r.lines { // lets the reader finish
	}
	<-r.done
}

// tail keeps the end of what the calculator writes about itself, to explain a crash. Read b only once the process is gone.
type tail struct{ b []byte }

func (t *tail) Write(p []byte) (int, error) {
	t.b = append(t.b, p...)
	t.b = bytes.Clone(t.b[max(0, len(t.b)-4000):])
	return len(p), nil
}

var engineFolder = regexp.MustCompile(`^engine-[0-9a-f]{12}$`)

// engineName changes with the calculator.
var engineName = sync.OnceValue(func() string {
	sum := sha256.Sum256(engineZip)
	return "engine-" + hex.EncodeToString(sum[:6])
})

// unpackEngine puts the calculator's files in a folder of their own and returns it. It checks every file each time and
// repairs what is missing or damaged, so two copies of the app can do this at once.
func unpackEngine(dir string) (string, error) {
	z, err := zip.NewReader(bytes.NewReader(engineZip), int64(len(engineZip)))
	if err != nil {
		return "", err
	}
	list, err := readZipped(z, "files.txt")
	if err != nil {
		return "", err
	}
	name := engineName()
	folder, err := filepath.Abs(filepath.Join(dir, name))
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(strings.TrimSpace(string(list)), "\n") {
		want, file, _ := strings.Cut(line, " ")
		path := filepath.Join(folder, filepath.FromSlash(file))
		if hasSum(path, want) {
			continue
		}
		b, err := readZipped(z, file)
		if err == nil {
			err = putFile(path, b)
		}
		if err != nil && !hasSum(path, want) { // the other copy of the app may have been faster
			return "", err
		}
	}
	dropOldEngines(dir, name)
	return folder, nil
}

func readZipped(z *zip.Reader, name string) ([]byte, error) {
	f, err := z.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}

func hasSum(path, want string) bool {
	b, err := os.ReadFile(path)
	sum := sha256.Sum256(b)
	return err == nil && hex.EncodeToString(sum[:]) == want
}

// putFile writes next to the file first, so nobody ever sees half of it.
func putFile(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), "new-*")
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err = errors.Join(err, f.Close()); err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err
}

// dropOldEngines removes what other versions of the app unpacked, and nothing else.
func dropOldEngines(dir, current string) {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if !e.IsDir() || e.Name() == current || !engineFolder.MatchString(e.Name()) {
			continue
		}
		old := filepath.Join(dir, e.Name())
		if err := os.Remove(filepath.Join(old, "lua51.dll")); err == nil || os.IsNotExist(err) { // Windows refuses while it's in use
			os.RemoveAll(old)
		}
	}
}
