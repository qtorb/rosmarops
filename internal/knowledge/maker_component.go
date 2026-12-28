package knowledge

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// A MakerComponent is a part of an agent's installed app, put there by its
// maker, that the report names from the installed version alone: nothing of
// the app is opened to look for it. The lists hold only the versions someone
// saw carry it, per system; a version that is not listed says nothing,
// neither that it carries the part nor that it does not.
type MakerComponent struct {
	// ID is the part's code (umber_finch).
	ID string `json:"id"`
	// Maker is the company that put it there, as the report names it.
	Maker string `json:"maker"`
	// Windows and MacOS are the versions seen to carry it on each system.
	Windows []string `json:"windows"`
	MacOS   []string `json:"macos"`
	// GoneIn is the version that no longer carries it according to the
	// source, not checked by RosmarOps. It is never listed above.
	GoneIn string `json:"gone_in"`
	// SourceURL is the public analysis, and Verified the day it was read.
	SourceURL string `json:"source_url"`
	Verified  string `json:"verified"`
	// InstallersRead is the day RosmarOps read the maker's installers to see
	// which versions carry it; MakerReply the day of the maker's public reply.
	InstallersRead string `json:"installers_read"`
	MakerReply     string `json:"maker_reply"`
}

// Systems of MakerComponent's lists.
const (
	SystemWindows = "windows"
	SystemMacOS   = "macos"
)

// appVersion is a version as the apps write it: two to four numbers.
var appVersion = regexp.MustCompile(`^[0-9]{1,9}(\.[0-9]{1,9}){1,3}$`)

// checkMakerComponents rejects a component with an empty field, a source
// that is not https, a day that is not YYYY-MM-DD, a version that is not
// numbers and dots, a gone_in version that is also listed, or a repeated id.
func checkMakerComponents(list []MakerComponent) error {
	seen := map[string]bool{}
	for i, c := range list {
		if c.ID == "" || c.Maker == "" || c.GoneIn == "" || len(c.Windows)+len(c.MacOS) == 0 {
			return fmt.Errorf("maker component %d: empty field", i)
		}
		if !strings.HasPrefix(c.SourceURL, "https://") {
			return fmt.Errorf("maker component %s: source must be https", c.ID)
		}
		for _, d := range []string{c.Verified, c.InstallersRead, c.MakerReply} {
			if !isoDate.MatchString(d) {
				return fmt.Errorf("maker component %s: day %q is not YYYY-MM-DD", c.ID, d)
			}
		}
		for _, v := range append(append([]string{c.GoneIn}, c.Windows...), c.MacOS...) {
			if !appVersion.MatchString(v) {
				return fmt.Errorf("maker component %s: version %q", c.ID, v)
			}
		}
		if c.Carries(SystemWindows, c.GoneIn) || c.Carries(SystemMacOS, c.GoneIn) {
			return fmt.Errorf("maker component %s: %s is both listed and gone", c.ID, c.GoneIn)
		}
		if seen[c.ID] {
			return fmt.Errorf("maker component %s: duplicate", c.ID)
		}
		seen[c.ID] = true
	}
	return nil
}

// Carries reports that version, on system, is one of the versions seen to
// carry the part. Versions compare by their numbers, so 19.39161.7.0 (a
// Windows package version) is 19.39161.7.
func (c MakerComponent) Carries(system, version string) bool {
	list := c.Windows
	if system == SystemMacOS {
		list = c.MacOS
	} else if system != SystemWindows {
		return false
	}
	for _, v := range list {
		if CompareVersions(v, version) == 0 {
			return true
		}
	}
	return false
}

// CompareVersions compares two versions of numbers and dots, number by
// number, a missing number counting as 0: -1, 0 or 1. A version that is not
// numbers and dots compares below every other and equal to none.
func CompareVersions(a, b string) int {
	na, oka := versionNumbers(a)
	nb, okb := versionNumbers(b)
	switch {
	case !oka && !okb:
		return -1
	case !oka:
		return -1
	case !okb:
		return 1
	}
	for len(na) < len(nb) {
		na = append(na, 0)
	}
	for len(nb) < len(na) {
		nb = append(nb, 0)
	}
	for i := range na {
		if na[i] != nb[i] {
			if na[i] < nb[i] {
				return -1
			}
			return 1
		}
	}
	return 0
}

// IsAppVersion reports a version of two to four numbers.
func IsAppVersion(v string) bool { return appVersion.MatchString(v) }

// ShortVersion is a version without the trailing zero a Windows package adds
// as its fourth number: 19.39161.7.0 is 19.39161.7.
func ShortVersion(v string) string {
	if parts := strings.Split(v, "."); len(parts) == 4 && parts[3] == "0" {
		return strings.Join(parts[:3], ".")
	}
	return v
}

func versionNumbers(v string) ([]int, bool) {
	if !appVersion.MatchString(v) {
		return nil, false
	}
	var out []int
	for _, p := range strings.Split(v, ".") {
		n, err := strconv.Atoi(p)
		if err != nil {
			return nil, false
		}
		out = append(out, n)
	}
	return out, true
}
