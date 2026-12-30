package main

import (
	"bufio"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

// With CBZMANAGER_TEST_MAIN the test program is the real one, so that the
// tests can start it as a user would.
func TestMain(m *testing.M) {
	if os.Getenv("CBZMANAGER_TEST_MAIN") != "" {
		main()
		return
	}
	os.Exit(m.Run())
}

func program(t *testing.T, data string, args ...string) *exec.Cmd {
	t.Helper()
	c := exec.CommandContext(t.Context(), os.Args[0], args...)
	c.Env = append(os.Environ(), "CBZMANAGER_TEST_MAIN=1", "CBZMANAGER_DATA="+data, "CBZMANAGER_PASSWORD=", "HOME="+t.TempDir())
	return c
}

func TestProgram(t *testing.T) {
	data, dir := t.TempDir(), filepath.Join(t.TempDir(), "S")
	series(t, dir, 1)
	for _, c := range []struct {
		code int
		want string
		args []string
	}{
		{0, "cbzmanager " + version, []string{"--version"}},
		{0, "Exit codes:", []string{"--help"}},
		{0, "-library", []string{"help"}},
		{0, "Valid: 1  Invalid: 0  Total: 1", []string{"validate", dir}},
		{2, "unknown command 'frob'", []string{"frob"}},
		{2, "flag provided but not defined: -frob", []string{"-frob"}},
		{2, "Usage:", []string{"-listen", ":0", "surplus"}},
		{1, "address", []string{"-listen", "nonsense"}},
	} {
		run := program(t, data, c.args...)
		out, _ := run.CombinedOutput()
		if code := run.ProcessState.ExitCode(); code != c.code || !strings.Contains(string(out), c.want) {
			t.Errorf("%v: %d\n%s", c.args, code, out)
		}
	}
	if _, err := os.Stat(filepath.Join(data, "index.db")); err != nil {
		t.Error("the data folder was not used:", err)
	}
}

// server starts the program and waits until it listens.
func server(t *testing.T, data string, args ...string) (c *exec.Cmd, address, log string) {
	t.Helper()
	c = program(t, data, append([]string{"-listen", "127.0.0.1:0"}, args...)...)
	pipe, err := c.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	lines := bufio.NewScanner(pipe)
	for lines.Scan() {
		log += lines.Text() + "\n"
		if _, a, ok := strings.Cut(lines.Text(), "listening on "); ok {
			go func() {
				for lines.Scan() { // keep reading, or the program would block
				}
			}()
			return c, a, log
		}
	}
	t.Fatalf("it did not start:\n%s", log)
	return nil, "", ""
}

func TestStartAndStop(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no SIGTERM")
	}
	data, root := t.TempDir(), t.TempDir()
	series(t, filepath.Join(root, "S"), 2)
	c, address, log := server(t, data, "-library", root)
	m := regexp.MustCompile(`password \(shown only now\): (\S+)`).FindStringSubmatch(log)
	if m == nil {
		t.Fatalf("no password: %s", log)
	}
	login := func(address string) (string, int) {
		w, err := http.Post(address+"/api/login", "application/json", strings.NewReader(`{"password":"`+m[1]+`"}`))
		if err != nil {
			t.Fatal(err)
		}
		w.Body.Close()
		cookie, _, _ := strings.Cut(w.Header.Get("Set-Cookie"), ";")
		return cookie, w.StatusCode
	}
	cookie, code := login(address)
	if code != 204 {
		t.Fatalf("login: %d", code)
	}
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(20 * time.Millisecond) { // it scans by itself
		r, _ := http.NewRequest("GET", address+"/api/library", nil)
		r.Header.Set("Cookie", cookie)
		w, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		line, _ := bufio.NewReader(w.Body).ReadString('\n')
		w.Body.Close()
		if strings.Contains(line, `"chapters":2`) {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("the library was not read: %s", line)
		}
	}
	second := program(t, data, "-listen", "127.0.0.1:0")
	if out, err := second.CombinedOutput(); err == nil || !strings.Contains(string(out), "another cbzmanager is using") {
		t.Errorf("two servers on one data folder: %s", out)
	}
	stop := func(c *exec.Cmd) {
		t.Helper()
		c.Process.Signal(syscall.SIGTERM)
		if err := c.Wait(); err != nil {
			t.Errorf("stopping: %v", err)
		}
	}
	stop(c)
	c, address, log = server(t, data) // the library and the password are remembered
	if strings.Contains(log, "password") {
		t.Errorf("a new password: %s", log)
	}
	if _, code := login(address); code != 204 {
		t.Errorf("login after a restart: %d", code)
	}
	stop(c)
}
