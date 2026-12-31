package main

import (
	"bytes"
	"debug/macho"
	"encoding/binary"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// build compiles a small program for macOS with the release's flags and
// returns its bytes, as the Go linker writes them.
func build(t *testing.T, arch string) []byte {
	t.Helper()
	dir := t.TempDir()
	src := "package main\n\nimport \"fmt\"\n\nvar data = []int{1, 2, 3}\n\nfunc main() { fmt.Println(data) }\n"
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/m\n\ngo 1.22\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "m")
	cmd := exec.Command("go", "build", "-trimpath", "-o", out, ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=darwin", "GOARCH="+arch, "GOFLAGS=")
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, b)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func clone(b []byte) []byte { return append([]byte(nil), b...) }

// sectionOffset is the file offset of a section, read with debug/macho so the
// test does not share the code under test.
func sectionOffset(t *testing.T, path []byte, seg, sect string) int {
	t.Helper()
	f, err := macho.NewFile(bytes.NewReader(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range f.Sections {
		if s.Seg == seg && s.Name == sect {
			return int(s.Offset)
		}
	}
	t.Fatalf("no section %s,%s", seg, sect)
	return 0
}

// linkeditVmsize is the offset of __LINKEDIT's vmsize field, found with
// debug/macho.
func linkeditVmsize(t *testing.T, data []byte) int {
	t.Helper()
	f, err := macho.NewFile(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	off := 32
	for _, l := range f.Loads {
		raw := l.Raw()
		if s, ok := l.(*macho.Segment); ok && s.Name == "__LINKEDIT" {
			if got := binary.LittleEndian.Uint64(data[off+32:]); got != s.Memsz {
				t.Fatalf("vmsize at %d is %d; debug/macho says %d", off+32, got, s.Memsz)
			}
			return off + 32
		}
		off += len(raw)
	}
	t.Fatal("no __LINKEDIT")
	return 0
}

func TestSameBuild(t *testing.T) {
	for _, arch := range []string{"arm64", "amd64"} {
		t.Run(arch, func(t *testing.T) {
			a := build(t, arch)
			b := build(t, arch)
			// Two builds: identical (pair b of the diagnosis, signatures removed
			// or not, is identical bytes).
			if err := compare(a, b); err != nil {
				t.Errorf("two builds: %v", err)
			}
			// Pair c: one of them with another __LINKEDIT vmsize, as a
			// signature removed from a copy codesign signed leaves it.
			c := clone(b)
			v := linkeditVmsize(t, c)
			binary.LittleEndian.PutUint64(c[v:], binary.LittleEndian.Uint64(c[v:])+0x10000)
			if err := compare(a, c); err != nil {
				t.Errorf("only the __LINKEDIT vmsize differs: %v", err)
			}

			for _, tc := range []struct {
				name string
				off  func([]byte) int
			}{
				{"a byte of __TEXT", func(d []byte) int { return sectionOffset(t, d, "__TEXT", "__text") + 100 }},
				{"a byte of __DATA", func(d []byte) int { return sectionOffset(t, d, "__DATA", "__data") }},
				{"ncmds", func([]byte) int { return 16 }},
				{"sizeofcmds", func([]byte) int { return 20 }},
				{"the byte after __LINKEDIT's vmsize", func(d []byte) int { return linkeditVmsize(t, d) + 8 }},
				{"the byte before __LINKEDIT's vmsize", func(d []byte) int { return linkeditVmsize(t, d) - 1 }},
				{"the last byte of the file", func(d []byte) int { return len(d) - 1 }},
			} {
				d := clone(c)
				d[tc.off(d)] ^= 0x01
				if err := compare(a, d); err == nil {
					t.Errorf("%s changed: compared as the same build", tc.name)
				}
			}
			// __LINKEDIT's filesize (it is the last segment).
			d := clone(c)
			binary.LittleEndian.PutUint64(d[v+16:], binary.LittleEndian.Uint64(d[v+16:])+1)
			if err := compare(a, d); err == nil || !strings.Contains(err.Error(), "filesize of __LINKEDIT") {
				t.Errorf("filesize of __LINKEDIT changed: %v", err)
			}
			if err := compare(a, append(clone(a), 0)); err == nil || !strings.Contains(err.Error(), "file size") {
				t.Errorf("one byte longer: %v", err)
			}
		})
	}
}

func TestNotMachO64(t *testing.T) {
	a := build(t, "arm64")
	m32 := clone(a)
	binary.LittleEndian.PutUint32(m32, 0xFEEDFACE) // 32-bit Mach-O
	for name, b := range map[string][]byte{
		"32-bit Mach-O": m32,
		"ELF":           append([]byte{0x7f, 'E', 'L', 'F'}, a[4:]...),
		"empty":         nil,
		"short":         a[:16],
	} {
		if err := compare(a, b); !errors.Is(err, errNotMachO) {
			t.Errorf("%s as B: %v; want not a 64-bit Mach-O file", name, err)
		}
		if err := compare(b, a); !errors.Is(err, errNotMachO) {
			t.Errorf("%s as A: %v; want not a 64-bit Mach-O file", name, err)
		}
	}
	// Load commands that claim more than the file holds.
	bad := clone(a)
	binary.LittleEndian.PutUint32(bad[20:], uint32(len(a)))
	if err := compare(a, bad); !errors.Is(err, errNotMachO) {
		t.Errorf("sizeofcmds past the end: %v", err)
	}
}

// On a Mac, the real thing: the pairs b and c of the diagnosis, with
// codesign.
func TestRealSignaturesRemoved(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("codesign is only on macOS")
	}
	for _, arch := range []string{"arm64", "amd64"} {
		t.Run(arch, func(t *testing.T) {
			dir := t.TempDir()
			write := func(name string, b []byte) string {
				p := filepath.Join(dir, name)
				if err := os.WriteFile(p, b, 0o700); err != nil {
					t.Fatal(err)
				}
				return p
			}
			codesign := func(args ...string) {
				if b, err := exec.Command("codesign", args...).CombinedOutput(); err != nil {
					t.Fatalf("codesign %v: %v\n%s", args, err, b)
				}
			}
			a, b := write("A", build(t, arch)), write("B", build(t, arch))
			c := write("C", build(t, arch))
			for _, p := range []string{a, b} {
				if exec.Command("codesign", "--display", p).Run() == nil {
					codesign("--remove-signature", p)
				}
			}
			codesign("--force", "--options", "runtime", "--sign", "-", c)
			codesign("--remove-signature", c)
			read := func(p string) []byte {
				d, err := os.ReadFile(p)
				if err != nil {
					t.Fatal(err)
				}
				return d
			}
			if err := compare(read(a), read(b)); err != nil {
				t.Errorf("b. A removed against B removed: %v", err)
			}
			if err := compare(read(c), read(b)); err != nil {
				t.Errorf("c. signed ad hoc then removed against B removed: %v", err)
			}
		})
	}
}
