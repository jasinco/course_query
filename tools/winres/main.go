// Winres writes what Windows reads from the program itself into rsrc_windows_*.syso, which go build links: the icon, the
// version, and a manifest.
//
//	go run ./tools/winres -version v0.5.0
//
// mygo build would make its own, for a program that only has a window. This one is also used in a terminal. Windows
// closes the prompt's line at once behind a program for windows, so it has to be one for the console, and then Windows
// opens a console beside the window when it starts from the desktop. The manifest asks it not to (consoleAllocationPolicy,
// from Windows 11 24H2 on; console_windows.go closes it on older ones).
package main

import (
	"bytes"
	_ "embed"
	"errors"
	"flag"
	"image/png"
	"log"
	"os"
	"path/filepath"

	"github.com/tc-hib/winres"
	"github.com/tc-hib/winres/version"
)

//go:embed app.manifest
var manifest []byte

const (
	// Windows and mygo look for the program's icon and manifest under this number.
	first = winres.ID(1)
	// The language of the program's name: Chinese (Traditional, Taiwan).
	taiwan = 0x0404
)

func main() {
	log.SetFlags(0)
	release := flag.String("version", "v0.0.0", "of the program, such as v0.5.0")
	icon := flag.String("icon", "assets/icon.png", "a square PNG")
	dir := flag.String("o", ".", "the folder of the main package")
	flag.Parse()
	for name, arch := range map[string]winres.Arch{"amd64": winres.ArchAMD64, "arm64": winres.ArchARM64} {
		b, err := resources(*icon, *release, arch)
		if err == nil {
			err = os.WriteFile(filepath.Join(*dir, "rsrc_windows_"+name+".syso"), b, 0o644)
		}
		if err != nil {
			log.Fatal(err)
		}
	}
}

func resources(icon, release string, arch winres.Arch) ([]byte, error) {
	f, err := os.Open(icon)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	picture, err := png.Decode(f)
	if err != nil {
		return nil, err
	}
	// The sizes of the title bar, the taskbar and the desktop at 100% to 200%.
	sizes, err := winres.NewIconFromResizedImage(picture, []int{256, 128, 64, 48, 40, 32, 24, 20, 16})
	if err != nil {
		return nil, err
	}
	var about version.Info
	about.SetFileVersion(release)
	about.SetProductVersion(release)
	var all winres.ResourceSet
	err = errors.Join(
		about.Set(taiwan, version.ProductName, "臺科大課程查詢"),
		about.Set(taiwan, version.FileDescription, "臺科大課程查詢"), // what the Task Manager and the taskbar show
		about.Set(taiwan, version.OriginalFilename, "course-query.exe"),
		about.Set(taiwan, version.LegalCopyright, "© 2026 Jasinco, MIT License"),
		all.SetIcon(first, sizes),
		all.Set(winres.RT_MANIFEST, first, 0x0409, manifest),
	)
	if err != nil {
		return nil, err
	}
	all.SetVersionInfo(about)
	var b bytes.Buffer
	err = all.WriteObject(&b, arch)
	return b.Bytes(), err
}
