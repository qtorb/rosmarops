// Command ouitable turns the IEEE MA-L listing (oui.csv) into the table the
// local network scan embeds to name a device's manufacturer from the first
// three bytes of its hardware address.
//
// It reads only the file given and writes only the table: the person who
// refreshes the table downloads oui.csv from the IEEE themselves, so the
// program never touches the network. The IEEE does not assert copyright in
// the listing or restrict its distribution (see THIRD_PARTY_NOTICES.md).
//
// Usage: go run ./tools/ouitable oui.csv internal/localscan/oui.txt.gz
package main

import (
	"compress/gzip"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strings"
)

var hex6 = regexp.MustCompile(`^[0-9A-F]{6}$`)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: ouitable <oui.csv> <out.txt.gz>")
		os.Exit(2)
	}
	if err := run(os.Args[1], os.Args[2]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(in, out string) error {
	f, err := os.Open(in)
	if err != nil {
		return fmt.Errorf("open listing: %w", err)
	}
	defer f.Close()
	lines, err := table(f)
	if err != nil {
		return err
	}
	o, err := os.Create(out)
	if err != nil {
		return fmt.Errorf("create table: %w", err)
	}
	zw, _ := gzip.NewWriterLevel(o, gzip.BestCompression)
	// gzip.Writer leaves the name and time empty, so the same listing
	// always gives the same bytes.
	for _, l := range lines {
		if _, err := io.WriteString(zw, l); err != nil {
			o.Close()
			return fmt.Errorf("write table: %w", err)
		}
	}
	if err := zw.Close(); err != nil {
		o.Close()
		return fmt.Errorf("write table: %w", err)
	}
	return o.Close()
}

// table returns one "AABBCC\tOrganization\n" line per MA-L assignment,
// sorted by assignment.
func table(r io.Reader) ([]string, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	recs, err := cr.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("read listing: %w", err)
	}
	seen := map[string]bool{}
	var lines []string
	for i, rec := range recs {
		if i == 0 || len(rec) < 3 || rec[0] != "MA-L" {
			continue
		}
		a := strings.ToUpper(strings.TrimSpace(rec[1]))
		name := strings.Join(strings.Fields(rec[2]), " ")
		if !hex6.MatchString(a) || name == "" || seen[a] {
			continue
		}
		seen[a] = true
		lines = append(lines, a+"\t"+name+"\n")
	}
	if len(lines) < 1000 {
		return nil, fmt.Errorf("read listing: only %d assignments, not the MA-L listing", len(lines))
	}
	sort.Strings(lines)
	return lines, nil
}
