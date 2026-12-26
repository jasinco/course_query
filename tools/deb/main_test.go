package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"maps"
	"strconv"
	"strings"
	"testing"
)

func archive(t *testing.T, files ...entry) []byte {
	t.Helper()
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	w := tar.NewWriter(z)
	for _, f := range files {
		if err := w.WriteHeader(&tar.Header{Name: f.name, Mode: f.mode, Size: int64(len(f.text)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		w.Write(f.text)
	}
	w.Close()
	z.Close()
	return b.Bytes()
}

func pack(names []string, members ...[]byte) []byte {
	b := bytes.NewBufferString(magic)
	for i, m := range members {
		fmt.Fprintf(b, "%-16s%-12d%-6d%-6d%-8o%-10d`\n%s", names[i], 0, 0, 0, 0o100644, len(m), m)
		if len(m)%2 == 1 {
			b.WriteByte('\n')
		}
	}
	return b.Bytes()
}

// unpack returns each file as its mode and text, by member and name.
func unpack(t *testing.T, deb []byte) map[string]string {
	t.Helper()
	files := map[string]string{}
	for rest := deb[len(magic):]; len(rest) > 0; {
		name := strings.TrimSpace(string(rest[:16]))
		size, err := strconv.Atoi(strings.TrimSpace(string(rest[48:58])))
		if err != nil {
			t.Fatal(err)
		}
		member := rest[head : head+size]
		rest = rest[head+size+size%2:]
		if !strings.HasSuffix(name, ".gz") {
			files[name] = string(member)
			continue
		}
		z, err := gzip.NewReader(bytes.NewReader(member))
		if err != nil {
			t.Fatal(err)
		}
		for r := tar.NewReader(z); ; {
			h, err := r.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			b, _ := io.ReadAll(r)
			files[name+":"+h.Name] = fmt.Sprintf("%o %s", h.Mode, b)
		}
	}
	return files
}

func TestProfileIsAdded(t *testing.T) {
	names := []string{"debian-binary", "control.tar.gz", "data.tar.gz"}
	before := pack(names, []byte("2.0\n"), archive(t, entry{"control", []byte("Package: x\n"), 0o644}), archive(t, entry{"opt/course-query/course-query", []byte("ELF"), 0o755}))
	after, err := add(before)
	if err != nil {
		t.Fatal(err)
	}
	want := unpack(t, before)
	want["control.tar.gz:conffiles"] = "644 /etc/apparmor.d/course-query\n"
	want["control.tar.gz:postinst"] = "755 " + string(postinst)
	want["data.tar.gz:etc/"], want["data.tar.gz:etc/apparmor.d/"] = "755 ", "755 "
	want["data.tar.gz:etc/apparmor.d/course-query"] = "644 " + string(profile)
	if got := unpack(t, after); !maps.Equal(got, want) {
		t.Errorf("got %q\nwant %q", got, want)
	}
	if _, err := add(after); err == nil {
		t.Error("added twice")
	}
	if _, err := add(before[:len(before)-40]); err == nil {
		t.Error("took half a package")
	}
}
