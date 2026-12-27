package main

import (
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/apptest"
)

// The tests run inside the app, on a desktop that only exists in memory.
func TestMain(m *testing.M) { os.Exit(apptest.Run(m)) }

// serving returns the port where h answers.
func serving(t *testing.T, h http.Handler) int {
	t.Helper()
	server := httptest.NewServer(h)
	t.Cleanup(server.Close)
	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatal(err)
	}
	return port
}

func TestWindowShowsThePage(t *testing.T) {
	apptest.Reset()
	started := false
	w := &window{port: 9000, start: func(func()) error { started = true; return nil }}
	win := w.open()
	defer win.Close()
	if err := w.fill(win); err != nil {
		t.Fatal(err)
	}
	if got := win.Page().URL(); !started || got != "http://127.0.0.1:9000/" {
		t.Errorf("started: %v, page: %q", started, got)
	}
	if got := apptest.Dialogs(); len(got) != 0 {
		t.Errorf("unexpected dialogs: %+v", got)
	}
}

func TestWindowExplainsAFailedDownload(t *testing.T) {
	until := time.Date(2026, 12, 26, 14, 5, 0, 0, time.Local)
	for name, c := range map[string]struct {
		err  error
		want string
	}{
		"too soon": {&noCourses{&tooSoon{until}}, "14:05"},
		"offline":  {&noCourses{errors.New("no such host")}, "過 10 分鐘"},
	} {
		t.Run(name, func(t *testing.T) {
			apptest.Reset()
			w := &window{port: 9000, start: func(waiting func()) error { waiting(); return c.err }}
			win := w.open()
			defer win.Close()
			if err := w.fill(win); !errors.Is(err, c.err) {
				t.Errorf("got %v", err)
			}
			got := apptest.Dialogs()
			if len(got) != 1 || got[0].Message == nil || !strings.Contains(got[0].Message.Detail, c.want) {
				t.Fatalf("dialogs: %+v", got)
			}
			if u := win.Page().URL(); strings.HasPrefix(u, "http") {
				t.Errorf("the page %s was opened without any courses", u)
			}
		})
	}
}

func TestStartMeetsTheRunningPlanner(t *testing.T) {
	home := t.TempDir()
	for _, name := range []string{"XDG_CONFIG_HOME", "HOME", "AppData"} {
		t.Setenv(name, home)
	}
	dir, err := ownDir()
	if err != nil {
		t.Fatal(err)
	}
	s := testStore(t)
	s.plans.dir = dir
	running := []int{serving(t, s.handler())}
	var other *otherSemester
	if err := start("1151", running, nowhere); !errors.As(err, &other) || other.semester != "1152" {
		t.Errorf("another semester: got %v", err)
	}
	for _, semester := range []string{"", "1152"} {
		if err := start(semester, running, nowhere); err != nil {
			t.Errorf("the same courses, asked for as %q: got %v", semester, err)
		}
	}
	// None of them was the planner, so the lock has to be free.
	lock, err := lockFiles(dir)
	if err != nil {
		t.Fatal(err)
	}
	lock.Close()
}

// Without a GTK that mygo can use, one of the desktop's own programs shows the error.
func TestFailuresAreShownWithoutGTK(t *testing.T) {
	err := &noPort{[]int{8765}, errors.New("port 8765: address in use")}
	for _, only := range []string{"zenity", "kdialog", "notify-send"} {
		command := plainly(func(name string) (string, error) {
			if name != only {
				return "", exec.ErrNotFound
			}
			return "/usr/bin/" + name, nil
		}, err)
		if command == nil || filepath.Base(command.Path) != only || !strings.Contains(strings.Join(command.Args, " "), "8765") {
			t.Errorf("%s: got %v", only, command)
		}
	}
	if command := plainly(func(string) (string, error) { return "", exec.ErrNotFound }, err); command != nil {
		t.Errorf("without any of them: got %v", command)
	}
}

// WebKitGTK ends the program if it is refused its sandbox, so only a refusal counts, and not a bwrap that is elsewhere.
func TestRefusedSandbox(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("there is no sandbox to start")
	}
	refuses := filepath.Join(t.TempDir(), "bwrap")
	if err := os.WriteFile(refuses, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if sandboxStarts(refuses) {
		t.Error("a refusal was not noticed")
	}
	if !sandboxStarts(filepath.Join(t.TempDir(), "missing")) {
		t.Error("took a missing bwrap for a refusal")
	}
	t.Setenv("WEBKIT_DISABLE_SANDBOX_THIS_IS_DANGEROUS", "1")
	if !sandboxStarts(refuses) {
		t.Error("the user has turned the sandbox off, so it does not matter")
	}
}

// Whoever starts the program from the desktop has no terminal, so the dialog has to say all of it.
func TestFailuresAreExplained(t *testing.T) {
	for name, c := range map[string]struct {
		err             error
		message, detail string
	}{
		"no free port":     {fmt.Errorf("%w\nmore", &noPort{ports, errors.New("port 8765: in use")}), "佔用", "8765"},
		"the port wanted":  {&noPort{[]int{9000}, errors.New("port 9000: in use")}, "連接埠 9000", "關閉"},
		"no answer":        {errSilent, "沒有回應", "下載"},
		"another semester": {&otherSemester{"1152", "1151", 8765}, "1152", "1151"},
		"anything else":    {errors.New("disk full"), "無法開啟", "disk full"},
	} {
		if message, detail := remedy(c.err); !strings.Contains(message, c.message) || !strings.Contains(detail, c.detail) {
			t.Errorf("%s: got %q, %q", name, message, detail)
		}
	}
}

// Windows opens a console beside a program for the console, unless the manifest asks it not to.
func TestManifestKeepsTheConsoleAway(t *testing.T) {
	b, err := os.ReadFile("tools/winres/app.manifest")
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Policy string `xml:"application>windowsSettings>consoleAllocationPolicy"`
	}
	if err := xml.Unmarshal(b, &m); err != nil || m.Policy != "detached" {
		t.Errorf("policy %q, %v", m.Policy, err)
	}
}

func TestDrawingOnTheGraphicsCard(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("only Linux has a choice")
	}
	wayland := map[string]string{"WAYLAND_DISPLAY": "wayland-1"}
	for name, c := range map[string]struct {
		drivers  []string
		nvidia   string // the version of NVIDIA's own driver
		env      map[string]string
		want     bool
		renderer string
	}{
		"Intel":                 {[]string{"i915"}, "", nil, true, "vulkan"},
		"AMD and Intel":         {[]string{"amdgpu", "xe"}, "", nil, true, "vulkan"},
		"another card":          {[]string{"nouveau"}, "", nil, true, "vulkan"},
		"NVIDIA":                {[]string{"nvidia"}, "620.85.02\n", wayland, true, "gl"},
		"an old NVIDIA":         {[]string{"nvidia"}, "580.95.05\n", wayland, false, "gl"},
		"NVIDIA under X11":      {[]string{"nvidia"}, "620.85.02\n", nil, false, "gl"},
		"NVIDIA beside it":      {[]string{"i915", "nvidia"}, "620.85.02\n", wayland, false, "gl"},
		"NVIDIA not in use":     {[]string{"i915"}, "620.85.02\n", wayland, false, "gl"},
		"NVIDIA without a node": {nil, "620.85.02\n", wayland, false, "gl"},
		"NVIDIA started again":  {[]string{"nvidia"}, "620.85.02\n", map[string]string{"WAYLAND_DISPLAY": "wayland-1", "GSK_RENDERER": "gl"}, true, "gl"},
		"NVIDIA with Vulkan":    {[]string{"nvidia"}, "620.85.02\n", map[string]string{"WAYLAND_DISPLAY": "wayland-1", "GSK_RENDERER": "vulkan"}, false, "gl"},
		"a virtual machine":     {[]string{"virtio-pci"}, "", nil, false, "vulkan"},
		"no card":               {nil, "", nil, false, "vulkan"},
		"started again":         {[]string{"i915"}, "", map[string]string{"GSK_RENDERER": "vulkan"}, true, "vulkan"},
		"the user's choice":     {[]string{"i915"}, "", map[string]string{"GSK_RENDERER": "cairo"}, false, "vulkan"},
	} {
		root := t.TempDir()
		for i, driver := range c.drivers {
			card := filepath.Join(root, "sys/class/drm", "renderD"+strconv.Itoa(128+i), "device")
			if err := errors.Join(os.MkdirAll(card, 0o755), os.Symlink("../../../../bus/pci/drivers/"+driver, filepath.Join(card, "driver"))); err != nil {
				t.Fatal(err)
			}
		}
		if c.nvidia != "" {
			module := filepath.Join(root, "sys/module/nvidia")
			if err := errors.Join(os.MkdirAll(module, 0o755), os.WriteFile(filepath.Join(module, "version"), []byte(c.nvidia), 0o644)); err != nil {
				t.Fatal(err)
			}
		}
		if got := cardWorks(root, func(name string) string { return c.env[name] }); got != c.want {
			t.Errorf("%s: got %v", name, got)
		}
		if got := rendererFor(root); got != c.renderer {
			t.Errorf("%s: got the renderer %s", name, got)
		}
	}
}
