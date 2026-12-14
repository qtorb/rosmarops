package localscan

import (
	"encoding/binary"
	"net/netip"
	"testing"
)

func forwardRow(dest, mask, hop [4]byte, index, metric uint32) []byte {
	row := make([]byte, 56)
	copy(row[0:], dest[:])
	copy(row[4:], mask[:])
	copy(row[12:], hop[:])
	binary.LittleEndian.PutUint32(row[16:], index)
	binary.LittleEndian.PutUint32(row[36:], metric)
	return row
}

func TestParseForwardTable(t *testing.T) {
	b := binary.LittleEndian.AppendUint32(nil, 3)
	b = append(b, forwardRow([4]byte{192, 168, 1, 0}, [4]byte{255, 255, 255, 0}, [4]byte{}, 7, 1)...)
	b = append(b, forwardRow([4]byte{}, [4]byte{}, [4]byte{10, 0, 0, 1}, 9, 50)...)
	b = append(b, forwardRow([4]byte{}, [4]byte{}, [4]byte{192, 168, 1, 1}, 7, 25)...)
	r, err := parseForwardTable(b)
	if err != nil {
		t.Fatal(err)
	}
	if r.index != 7 || r.gateway != netip.MustParseAddr("192.168.1.1") {
		t.Fatalf("route = %+v", r)
	}
	if _, err := parseForwardTable(b[:4+56]); err == nil {
		t.Fatal("no default route must be an error")
	}
}

func TestParseNetTable(t *testing.T) {
	row := func(index uint32, mac []byte, addr [4]byte, typ uint32) []byte {
		r := make([]byte, 24)
		binary.LittleEndian.PutUint32(r[0:], index)
		binary.LittleEndian.PutUint32(r[4:], uint32(len(mac)))
		copy(r[8:], mac)
		copy(r[16:], addr[:])
		binary.LittleEndian.PutUint32(r[20:], typ)
		return r
	}
	b := binary.LittleEndian.AppendUint32(nil, 3)
	b = append(b, row(7, []byte{0xaa, 0xbb, 0xcc, 0, 0, 1}, [4]byte{192, 168, 1, 1}, 3)...)
	b = append(b, row(7, []byte{0xaa, 0xbb, 0xcc, 0, 0, 2}, [4]byte{192, 168, 1, 2}, 2)...) // invalid
	b = append(b, row(7, []byte{0, 0, 0, 0, 0, 0}, [4]byte{192, 168, 1, 3}, 3)...)
	got := parseNetTable(b)
	if len(got) != 1 || got[0].MAC != "aa:bb:cc:00:00:01" || got[0].index != 7 {
		t.Fatalf("entries = %+v", got)
	}
}
