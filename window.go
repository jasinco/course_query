package main

import (
	_ "embed"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	_ "github.com/egoist/mygo/locales/zh-Hant"
)

//go:embed assets/icon.png
var icon []byte

const title = "臺科大課程查詢"

// The page's own colours, light and dark, so that the window does not flash before the page is drawn.
const ground = "light-dark(#b4b8a9, #1c1f19)"

// waiting is what the window shows during the first download.
const waiting = `<!DOCTYPE html><html lang="zh-Hant-TW"><meta charset="utf-8"><title>臺科大課程查詢</title>
<style>:root{color-scheme:light dark}body{margin:0;height:100vh;display:grid;place-content:center;text-align:center;gap:.5rem;
background:light-dark(#b4b8a9,#1c1f19);color:light-dark(#2f342c,#dfe3d3);font:1rem/1.7 system-ui,"Noto Sans TC","PingFang TC","Microsoft JhengHei",sans-serif}
h1{margin:0;font-size:1.5rem}p{margin:0}</style>
<h1>正在下載課程資料</h1><p>第一次開啟大約需要 20 秒，請先不要關閉視窗。</p>`

// window is the planner's own window. It shows the same page as a browser would, from the same address, so the API and
// the commands work beside it.
type window struct {
	dir      string // of the files that the planner uses
	port     int
	borrowed bool // the page comes from a planner that runs elsewhere, and goes on without this window
	// start makes the page available, and calls waiting first if that takes a while. nil if a planner already runs.
	start func(waiting func()) error
}

// noDisplay reports whether there is no desktop to show anything on.
func noDisplay() bool {
	return runtime.GOOS == "linux" && os.Getenv("WAYLAND_DISPLAY") == "" && os.Getenv("DISPLAY") == ""
}

// noWindow says why no window can be shown on this computer, or "" if one can.
func noWindow() string {
	if noDisplay() {
		return "There is no display"
	}
	// Both take a moment, so they go side by side.
	sandbox := make(chan bool, 1)
	go func() { sandbox <- runtime.GOOS != "linux" || sandboxStarts("/usr/bin/bwrap") }()
	if !mygo.WebViewAvailable() {
		switch runtime.GOOS {
		case "linux":
			return "WebKitGTK 6.0 is not installed"
		case "windows":
			return "The WebView2 Runtime is not installed"
		}
		return "This system cannot show a page in a window"
	}
	if !<-sandbox {
		return "This system does not let WebKitGTK start its sandbox"
	}
	return ""
}

// sandboxStarts tries what WebKitGTK does before it shows a page. Where that is refused, WebKitGTK ends the whole program.
// Ubuntu refuses it since 24.04 to programs without an AppArmor profile, which only the .deb brings (tools/deb).
func sandboxStarts(bwrap string) bool {
	if os.Getenv("WEBKIT_DISABLE_SANDBOX_THIS_IS_DANGEROUS") == "1" {
		return true
	}
	var refused *exec.ExitError
	return !errors.As(exec.Command(bwrap, "--ro-bind", "/", "/", "--proc", "/proc", "--dev", "/dev", "--unshare-all", "true").Run(), &refused)
}

// useCard lets WebKitGTK draw on the graphics card. By default mygo keeps it off, and a large window then shows only 12
// to 21 frames a second. macOS and Windows always use the card. It has to run before show.
func useCard() {
	mygo.App.SetDMABUFRenderer(mygo.DMABUFRendererOn)
	// mygo turns off OpenGL, which WebKitGTK needs, unless a renderer is named.
	if os.Getenv("GSK_RENDERER") == "" {
		os.Setenv("GSK_RENDERER", rendererFor("/"))
	}
}

// rendererFor picks what GTK puts the window together with, on the computer whose files are under root. It is Vulkan, as
// mygo would have it, except with NVIDIA's own driver: Vulkan cannot take the pages that WebKitGTK draws there, so GTK
// copies each frame through the processor, which is as slow as not using the card. OpenGL takes them as they are.
func rendererFor(root string) string {
	if _, err := os.Stat(filepath.Join(root, "sys/module/nvidia")); err == nil {
		return "gl"
	}
	return "vulkan"
}

// nvidiaSince is the oldest series of NVIDIA's own driver that the window was tried with. Older ones are known for windows
// that stay blank or do not open at all.
const nvidiaSince = 620

// cardWorks reports whether WebKitGTK can be trusted with the graphics card of the computer whose files are under root.
// In virtual machines, and with NVIDIA's own driver unless nvidiaWorks, its window can stay blank or not open at all. What
// the user has set for GTK comes first.
func cardWorks(root string, getenv func(string) string) bool {
	// A planner that was started again by another one finds the renderer that the first has set.
	if gsk := getenv("GSK_RENDERER"); gsk != "" && gsk != rendererFor(root) || getenv("GDK_DISABLE") != "" || getenv("GDK_DEBUG") != "" {
		return false
	}
	cards, _ := filepath.Glob(filepath.Join(root, "sys/class/drm/renderD*/device/driver"))
	var drivers []string
	for _, card := range cards {
		driver, err := os.Readlink(card)
		if err != nil {
			return false
		}
		drivers = append(drivers, filepath.Base(driver))
	}
	if _, err := os.Stat(filepath.Join(root, "sys/module/nvidia")); err == nil {
		return nvidiaWorks(root, drivers, getenv)
	}
	return len(drivers) > 0 && !slices.ContainsFunc(drivers, func(driver string) bool {
		return slices.Contains([]string{"nvidia", "virtio-pci", "virtio_gpu", "vmwgfx", "vboxvideo", "vgem", "vkms"}, driver)
	})
}

// nvidiaWorks reports whether NVIDIA's own driver is used the way that the window was tried with: a recent one, under
// Wayland, and without a card of another make, which the page and the window could be split over.
func nvidiaWorks(root string, drivers []string, getenv func(string) string) bool {
	version, _ := os.ReadFile(filepath.Join(root, "sys/module/nvidia/version"))
	series, _, _ := strings.Cut(string(version), ".")
	number, err := strconv.Atoi(series)
	return err == nil && number >= nvidiaSince && getenv("WAYLAND_DISPLAY") != "" &&
		len(drivers) > 0 && !slices.ContainsFunc(drivers, func(driver string) bool { return driver != "nvidia" })
}

// claim reports whether this program may open the window. If one is open already, that one comes to the front instead.
// This is apart from the lock on the files, because the window can also show the page of a planner without one.
func (w *window) claim() bool {
	mygo.App.SetName("course-query")
	return mygo.App.RequestSingleInstanceLock()
}

func introduce() {
	mygo.App.SetVersion(version)
	mygo.App.SetLanguages("zh-Hant")
}

// tell shows what went wrong before there was a window or a page, and returns once the user has read it. A program that was
// started from the desktop has no terminal to say it in. It has to run on the main goroutine, and nothing can be shown
// after it. It returns the same error.
func (p place) tell(err error) error {
	if p == nowhere || noDisplay() {
		return err
	}
	leaveConsole()
	introduce()
	mygo.App.WhenReady(func() {
		go func() {
			explain(nil, err)
			mygo.App.Quit()
		}()
	})
	if failed := mygo.App.Run(); failed != nil {
		log.Print(failed)
		if command := plainly(exec.LookPath, err); command != nil {
			command.Run()
		}
	}
	return err
}

// plainly returns a command that shows an error on a Linux desktop with a GTK that is too old for mygo, or nil if there is
// none.
func plainly(find func(string) (string, error), err error) *exec.Cmd {
	message, detail := remedy(err)
	for _, command := range [][]string{
		{"zenity", "--error", "--no-markup", "--title", title, "--text", message + "\n\n" + detail},
		{"kdialog", "--title", title, "--error", message + "\n\n" + detail},
		{"notify-send", "--urgency", "critical", message, detail},
	} {
		if path, err := find(command[0]); err == nil {
			return exec.Command(path, command[1:]...)
		}
	}
	return nil
}

// explain shows an error over the window, if there is one.
func explain(win *mygo.Window, err error) {
	message, detail := remedy(err)
	mygo.Dialog.Message(mygo.MessageOptions{Parent: win, Type: mygo.MessageError, Title: title,
		Message: message, Detail: detail, Buttons: []string{"關閉"}})
}

// show opens the window and returns once the user has closed it, or once start has failed. It has to run on the main
// goroutine.
func (w *window) show() error {
	introduce()
	mygo.App.SetMenu(w.menu())
	failed := make(chan error, 1)
	mygo.App.WhenReady(func() {
		win := w.open()
		go func() {
			if err := w.fill(win); err != nil {
				failed <- err
				mygo.App.Quit()
			}
		}()
	})
	err := mygo.App.Run()
	select {
	case why := <-failed:
		return errors.Join(err, why)
	default: // closed by the user, perhaps before fill was done
		return err
	}
}

func (w *window) open() *mygo.Window {
	// A window that is larger than the screen has its title bar out of reach.
	screen := mygo.Screen.PrimaryDisplay().WorkArea
	width, height := 1280, 860
	if screen.Width > 0 && screen.Height > 0 {
		width, height = min(width, screen.Width), min(height, screen.Height)
	}
	win := mygo.NewWindow(mygo.WindowOptions{
		Title: title, Width: width, Height: height, MinWidth: 360, MinHeight: 480,
		StateKey: "main", BackgroundColor: ground, AutoHideMenuBar: true,
		// Scrolling follows a screen that is faster than 60 Hz, where the driver of the graphics card tells WebKitGTK of it.
		Page: mygo.PageOptions{ZoomControl: true, HighRefreshRate: true},
	})
	if err := win.SetIcon(icon); err != nil {
		log.Printf("Could not set the icon: %v", err)
	}
	// The page cannot tell where a file went, as a browser's own list of downloads would.
	win.Page().OnDownloadDone(func(d *mygo.Download) {
		if d.Err != nil {
			log.Printf("Could not save %s: %v", d.Path, d.Err)
			return
		}
		log.Printf("Saved %s", d.Path)
		go mygo.Shell.ShowItemInFolder(d.Path)
	})
	mygo.App.OnSecondInstance(func([]string, string) {
		go func() {
			// The planner behind a borrowed page may have stopped. Starting afresh brings one of its own.
			if w.borrowed {
				if port, _ := findPlanner(w.dir, []int{w.port}); port != w.port {
					mygo.App.Relaunch()
					return
				}
			}
			win.Restore()
			win.Focus()
		}()
	})
	return win
}

// fill puts the page in the window, once there is one.
func (w *window) fill(win *mygo.Window) error {
	if w.start != nil {
		if err := w.start(func() { win.Page().LoadHTML(waiting, "") }); err != nil {
			explain(win, err)
			return err
		}
	}
	return win.Page().LoadURL(address(w.port))
}

// remedy says in the user's words what went wrong and what to do about it.
func remedy(err error) (message, detail string) {
	var early *tooSoon
	var none *noPort
	var other *otherSemester
	var no *noCourses
	switch {
	case errors.As(err, &early):
		return "無法下載課程資料", fmt.Sprintf("為了不給學校網站太多負擔，%s 之後才能再試。請到時候重新開啟。", early.until.Local().Format("15:04"))
	case errors.As(err, &no):
		return "無法下載課程資料", fmt.Sprintf("請確認網路連線，過 10 分鐘再重新開啟。\n\n%v", no.err)
	case errors.As(err, &none):
		message = "連接埠都被其他程式佔用"
		if len(none.tried) == 1 {
			message = fmt.Sprintf("連接埠 %d 已被其他程式使用", none.tried[0])
		}
		return message,
			fmt.Sprintf("請關閉佔用的程式再重新開啟，或在終端機用 -port 換一個連接埠，例如 course-query -port 9000。\n\n%v", none.err)
	case errors.As(err, &other):
		return fmt.Sprintf("%s 學期的課程查詢已經在執行", other.semester),
			fmt.Sprintf("同一時間只能開啟一個學期。請先關閉它，再開啟 %s 學期。", other.wanted)
	case errors.Is(err, errSilent):
		return "課程查詢已經在執行，但沒有回應", "它可能還在下載課程資料。請稍等一下再重新開啟。"
	}
	return "無法開啟課程查詢", err.Error()
}

func (w *window) menu() *mygo.Menu {
	return mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		{Label: "檔案", Submenu: []*mygo.MenuItem{
			{Label: "用瀏覽器開啟", Accelerator: "CmdOrCtrl+Shift+O", Click: func(*mygo.MenuItem, *mygo.Window) {
				go func() {
					if err := mygo.Shell.OpenExternal(address(w.port)); err != nil {
						log.Printf("Could not open the browser: %v", err)
					}
				}()
			}},
			mygo.Separator(),
			{Role: mygo.RoleClose},
		}},
		{Role: mygo.RoleEditMenu},
		{Role: mygo.RoleViewMenu},
		{Role: mygo.RoleWindowMenu},
	})
}
