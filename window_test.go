package main

import (
	"encoding/xml"
	"errors"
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

func portOf(t *testing.T, h http.Handler) int {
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
	w := &window{port: 9000, start: func() error { started = true; return nil }}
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
			w := &window{port: 9000, slow: true, start: func() error { return c.err }}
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

func TestRunningPlannerIsRecognised(t *testing.T) {
	planner := portOf(t, testStore(t).handler())
	if got := running(planner); got != "1152" {
		t.Errorf("a planner: got %q", got)
	}
	if got := running(portOf(t, http.NotFoundHandler())); got != "" {
		t.Errorf("another program: got %q", got)
	}
	// Its window or tab would show other courses than the user asked for.
	var other *otherSemester
	if _, err := take(planner, "1151", inBrowser); !errors.As(err, &other) || other.semester != "1152" {
		t.Errorf("another semester: got %v", err)
	}
	for _, wanted := range []string{"", "1152"} {
		if listener, err := take(planner, wanted, inBrowser); listener != nil || err != nil {
			t.Errorf("the same courses, asked for as %q: got %v, %v", wanted, listener, err)
		}
	}
	var taken *portTaken
	if _, err := take(planner, "", nowhere); !errors.As(err, &taken) {
		t.Errorf("a second server: got %v", err)
	}
	if _, err := take(portOf(t, http.NotFoundHandler()), "", inBrowser); !errors.As(err, &taken) {
		t.Errorf("a port that another program has: got %v", err)
	}
}

// Without a GTK that mygo can use, one of the desktop's own programs shows the error.
func TestFailuresAreShownWithoutGTK(t *testing.T) {
	err := &portTaken{8765, errors.New("address in use")}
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
		"a port in use":    {&portTaken{8765, errors.New("address in use")}, "8765", "-port 9000"},
		"another semester": {&otherSemester{"1152", "1151", 8765}, "1152", "-semester 1151"},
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
	for name, c := range map[string]struct {
		drivers []string
		nvidia  bool
		env     map[string]string
		want    bool
	}{
		"Intel":             {[]string{"i915"}, false, nil, true},
		"AMD and Intel":     {[]string{"amdgpu", "xe"}, false, nil, true},
		"another card":      {[]string{"nouveau"}, false, nil, true},
		"NVIDIA":            {[]string{"nvidia"}, true, nil, false},
		"NVIDIA beside it":  {[]string{"i915"}, true, nil, false},
		"a virtual machine": {[]string{"virtio-pci"}, false, nil, false},
		"no card":           {nil, false, nil, false},
		"started again":     {[]string{"i915"}, false, map[string]string{"GSK_RENDERER": "vulkan"}, true},
		"the user's choice": {[]string{"i915"}, false, map[string]string{"GSK_RENDERER": "cairo"}, false},
	} {
		root := t.TempDir()
		for i, driver := range c.drivers {
			card := filepath.Join(root, "sys/class/drm", "renderD"+strconv.Itoa(128+i), "device")
			if err := errors.Join(os.MkdirAll(card, 0o755), os.Symlink("../../../../bus/pci/drivers/"+driver, filepath.Join(card, "driver"))); err != nil {
				t.Fatal(err)
			}
		}
		if c.nvidia {
			if err := os.MkdirAll(filepath.Join(root, "sys/module/nvidia"), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		if got := cardWorks(root, func(name string) string { return c.env[name] }); got != c.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
}
