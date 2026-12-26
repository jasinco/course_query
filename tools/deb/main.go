// Deb adds the AppArmor profile to packages for Debian and Ubuntu, because mygo build has no place for other files:
//
//	go run ./tools/deb build/linux-amd64/course-query_0.5.0_amd64.deb
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"strconv"
	"strings"
	"time"
)

//go:embed course-query.apparmor
var profile []byte

//go:embed postinst
var postinst []byte

const place = "etc/apparmor.d/course-query"

func main() {
	log.SetFlags(0)
	for _, path := range os.Args[1:] {
		b, err := os.ReadFile(path)
		if err == nil {
			b, err = add(b)
		}
		if err == nil {
			err = os.WriteFile(path, b, 0o644)
		}
		if err != nil {
			log.Fatalf("%s: %v", path, err)
		}
	}
}

const (
	magic = "!<arch>\n"
	head  = 60 // bytes before each member of the archive
)

// add returns the package with the profile and what loads it. A package is an ar archive of three members, two of which
// are a tar.gz.
func add(deb []byte) ([]byte, error) {
	rest, ok := bytes.CutPrefix(deb, []byte(magic))
	if !ok {
		return nil, errors.New("not a package for Debian")
	}
	out, changed := bytes.NewBufferString(magic), 0
	for len(rest) > 0 {
		if len(rest) < head {
			return nil, io.ErrUnexpectedEOF
		}
		header := string(rest[:head])
		size, err := strconv.Atoi(strings.TrimSpace(header[48:58]))
		if err != nil || size < 0 || len(rest) < head+size {
			return nil, fmt.Errorf("unreadable member %q", header)
		}
		member := rest[head : head+size]
		rest = rest[min(len(rest), head+size+size%2):]
		switch strings.TrimRight(header[:16], "/ ") {
		case "control.tar.gz":
			member, err = extend(member, entry{"conffiles", []byte("/" + place + "\n"), 0o644}, entry{"postinst", postinst, 0o755})
			changed++
		case "data.tar.gz":
			member, err = extend(member, entry{"etc/", nil, 0o755}, entry{"etc/apparmor.d/", nil, 0o755}, entry{place, profile, 0o644})
			changed++
		}
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(out, "%s%-10d%s%s", header[:48], len(member), header[58:], member)
		if len(member)%2 == 1 {
			out.WriteByte('\n')
		}
	}
	if changed != 2 {
		return nil, errors.New("no control.tar.gz and data.tar.gz")
	}
	return out.Bytes(), nil
}

// entry is a file, or a folder if its name ends with a slash.
type entry struct {
	name string
	text []byte
	mode int64
}

// extend adds files to a tar.gz. All files have the same time, that of the last one there.
func extend(archive []byte, more ...entry) ([]byte, error) {
	unzipped, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	zipped := gzip.NewWriter(&b)
	in, out := tar.NewReader(unzipped), tar.NewWriter(zipped)
	prefix, when := "", time.Unix(0, 0)
	for {
		header, err := in.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		for _, e := range more {
			if strings.TrimPrefix(header.Name, "./") == e.name {
				return nil, fmt.Errorf("%s is there already", e.name)
			}
		}
		if strings.HasPrefix(header.Name, "./") {
			prefix = "./"
		}
		when = header.ModTime
		if err := out.WriteHeader(header); err != nil {
			return nil, err
		}
		if _, err := io.Copy(out, in); err != nil {
			return nil, err
		}
	}
	for _, e := range more {
		header := &tar.Header{Name: prefix + e.name, Mode: e.mode, Size: int64(len(e.text)), ModTime: when, Typeflag: tar.TypeReg}
		if strings.HasSuffix(e.name, "/") {
			header.Typeflag = tar.TypeDir
		}
		if err := out.WriteHeader(header); err != nil {
			return nil, err
		}
		if _, err := out.Write(e.text); err != nil {
			return nil, err
		}
	}
	err = errors.Join(out.Close(), zipped.Close())
	return b.Bytes(), err
}
