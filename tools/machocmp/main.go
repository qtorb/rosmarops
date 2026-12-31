// Command machocmp checks that two macOS binaries, both with their code
// signatures already removed (codesign --remove-signature), are the same
// build: byte for byte identical except the vmsize field (8 bytes) of the
// LC_SEGMENT_64 load command of __LINKEDIT.
//
// That one field is the only thing removing a signature does not put back:
// codesign restores the file size and the filesize of __LINKEDIT, but leaves
// the vmsize that whoever signed last wrote (the Go linker in a build, codesign
// in a signed copy), and the two differ with the size of the signature. So a
// published, signed Mac binary and a rebuild of it differ there and nowhere
// else. Any other difference fails: a byte of code or data, a load command, a
// segment's filesize, the number or size of the load commands, the file size.
//
// The __LINKEDIT command is found by reading the load commands, never by a
// fixed offset. Only 64-bit little-endian Mach-O files (arm64 and x86-64) are
// accepted. It only reads the two files. Standard library only.
//
// Usage, from the repository root, on files whose signatures were removed:
//
//	go run ./tools/machocmp <file A> <file B>
//
// It exits 0 when they are the same build, 1 when they are not, and 2 when a
// file cannot be read or is not a 64-bit Mach-O file.
package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
)

const (
	magic64       = 0xFEEDFACF
	headerSize    = 32
	lcSegment64   = 0x19
	segCmdMinSize = 72
	// The vmsize field of a segment_command_64: after cmd, cmdsize (4 bytes
	// each), segname (16) and vmaddr (8).
	vmsizeOffset = 32
	vmsizeLen    = 8
)

// errNotMachO is a file that is not a 64-bit little-endian Mach-O file.
var errNotMachO = errors.New("not a 64-bit Mach-O file")

// segment is one LC_SEGMENT_64 load command.
type segment struct {
	name     string
	cmdOff   int // offset of the load command in the file
	filesize uint64
}

// image is what the comparison reads from one file.
type image struct {
	data       []byte
	ncmds      uint32
	sizeofcmds uint32
	segments   []segment
}

func parse(data []byte) (*image, error) {
	if len(data) < headerSize || binary.LittleEndian.Uint32(data) != magic64 {
		return nil, errNotMachO
	}
	im := &image{
		data:       data,
		ncmds:      binary.LittleEndian.Uint32(data[16:]),
		sizeofcmds: binary.LittleEndian.Uint32(data[20:]),
	}
	end := headerSize + int(im.sizeofcmds)
	if int(im.sizeofcmds) < 0 || end > len(data) {
		return nil, fmt.Errorf("%w: the load commands run past the end of the file", errNotMachO)
	}
	off := headerSize
	for i := uint32(0); i < im.ncmds; i++ {
		if off+8 > end {
			return nil, fmt.Errorf("%w: load command %d runs past the load commands", errNotMachO, i)
		}
		cmd := binary.LittleEndian.Uint32(data[off:])
		size := int(binary.LittleEndian.Uint32(data[off+4:]))
		if size < 8 || off+size > end {
			return nil, fmt.Errorf("%w: load command %d has size %d", errNotMachO, i, size)
		}
		if cmd == lcSegment64 {
			if size < segCmdMinSize {
				return nil, fmt.Errorf("%w: segment command %d has size %d", errNotMachO, i, size)
			}
			im.segments = append(im.segments, segment{
				name:     string(bytes.TrimRight(data[off+8:off+24], "\x00")),
				cmdOff:   off,
				filesize: binary.LittleEndian.Uint64(data[off+48:]),
			})
		}
		off += size
	}
	return im, nil
}

// linkedit is the offset of the vmsize field of the __LINKEDIT command.
func (im *image) linkedit() (int, error) {
	at := -1
	for _, s := range im.segments {
		if s.name == "__LINKEDIT" {
			if at >= 0 {
				return 0, errors.New("more than one __LINKEDIT segment")
			}
			at = s.cmdOff + vmsizeOffset
		}
	}
	if at < 0 {
		return 0, errors.New("no __LINKEDIT segment")
	}
	return at, nil
}

// compare returns nil when a and b are the same build under the rule above,
// and otherwise what differs. A file that is not a 64-bit Mach-O file is
// errNotMachO.
func compare(a, b []byte) error {
	ia, err := parse(a)
	if err != nil {
		return fmt.Errorf("file A: %w", err)
	}
	ib, err := parse(b)
	if err != nil {
		return fmt.Errorf("file B: %w", err)
	}
	if len(a) != len(b) {
		return fmt.Errorf("file size: A %d bytes, B %d bytes", len(a), len(b))
	}
	if ia.ncmds != ib.ncmds {
		return fmt.Errorf("ncmds: A %d, B %d", ia.ncmds, ib.ncmds)
	}
	if ia.sizeofcmds != ib.sizeofcmds {
		return fmt.Errorf("sizeofcmds: A %d, B %d", ia.sizeofcmds, ib.sizeofcmds)
	}
	if len(ia.segments) != len(ib.segments) {
		return fmt.Errorf("segments: A %d, B %d", len(ia.segments), len(ib.segments))
	}
	for i, sa := range ia.segments {
		sb := ib.segments[i]
		if sa.name != sb.name || sa.cmdOff != sb.cmdOff {
			return fmt.Errorf("segment %d: A %s at %d, B %s at %d", i, sa.name, sa.cmdOff, sb.name, sb.cmdOff)
		}
		if sa.filesize != sb.filesize {
			return fmt.Errorf("filesize of %s: A %d, B %d", sa.name, sa.filesize, sb.filesize)
		}
	}
	la, err := ia.linkedit()
	if err != nil {
		return fmt.Errorf("file A: %w", err)
	}
	lb, err := ib.linkedit()
	if err != nil {
		return fmt.Errorf("file B: %w", err)
	}
	if la != lb {
		return fmt.Errorf("__LINKEDIT vmsize: A at %d, B at %d", la, lb)
	}
	for i := range a {
		if i >= la && i < la+vmsizeLen {
			continue
		}
		if a[i] != b[i] {
			return fmt.Errorf("first difference at offset %d (%s)", i, ia.where(i))
		}
	}
	return nil
}

// where names the part of the file an offset falls in, for the message.
func (im *image) where(off int) string {
	if off < headerSize {
		return "Mach-O header"
	}
	if off < headerSize+int(im.sizeofcmds) {
		return "load commands"
	}
	for _, s := range im.segments {
		fileoff := int(binary.LittleEndian.Uint64(im.data[s.cmdOff+40:]))
		if off >= fileoff && uint64(off-fileoff) < s.filesize {
			return "segment " + s.name
		}
	}
	return "outside every segment"
}

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: machocmp <file A> <file B>")
		os.Exit(2)
	}
	a, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	b, err := os.ReadFile(os.Args[2])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if err := compare(a, b); err != nil {
		fmt.Printf("%s and %s are not the same build: %v\n", os.Args[1], os.Args[2], err)
		if errors.Is(err, errNotMachO) {
			os.Exit(2)
		}
		os.Exit(1)
	}
	fmt.Printf("%s and %s are the same build (identical except the vmsize of __LINKEDIT)\n", os.Args[1], os.Args[2])
}
