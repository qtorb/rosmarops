// Package gitremote turns a git remote address, as .git/config writes it,
// into the clean form the person writes in config.json's team_repositories:
// host, optional port and path, in lower case, with no scheme, no user or
// token and no trailing ".git". It is pure: it reads nothing and keeps
// nothing. The address as written, which may carry a user name or a token,
// only lives in memory while it is cleaned; callers keep only the result.
package gitremote

import (
	"regexp"
	"strings"
)

// Pattern is the shape of a clean remote, the same as the pattern of
// team_repositories[].remote in config.v1 and space-view.v1.
var Pattern = regexp.MustCompile(`^[a-z0-9.-]+(:[0-9]{1,5})?/[a-z0-9._~/-]+$`)

// MaxLen is the longest clean remote the schemas accept.
const MaxLen = 256

// defaultPorts are the ports a scheme uses when none is written; they are
// dropped so the same repository gives the same clean remote.
var defaultPorts = map[string]string{"https": "443", "http": "80", "ssh": "22", "git": "9418"}

// Clean is the clean form of a remote address, or false when it is not
// eligible: a local path, a file:// or other scheme, or anything that does
// not end up with the clean shape.
func Clean(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" || strings.ContainsAny(s, " \t\r\n%?#") {
		return "", false
	}
	scheme := ""
	if i := strings.Index(s, "://"); i >= 0 {
		scheme = strings.ToLower(s[:i])
		if _, ok := defaultPorts[scheme]; !ok {
			return "", false // file:// and any other scheme
		}
		s = s[i+3:]
	} else {
		// scp form, [user@]host:path, with ':' before the first '/'. A local
		// path (C:\..., /..., ./..., ../...) is not eligible.
		colon := strings.Index(s, ":")
		slash := strings.Index(s, "/")
		if colon <= 0 || (slash >= 0 && slash < colon) || strings.Contains(s, `\`) {
			return "", false
		}
		host := s[:colon]
		if len(host) == 1 { // a drive letter, C:...
			return "", false
		}
		s = host + "/" + s[colon+1:]
	}
	// The server part runs to the first '/'.
	server, path, ok := strings.Cut(s, "/")
	if !ok {
		return "", false
	}
	// Drop the user information: everything up to the last '@' of the
	// server part (user, user:token, x-access-token:...).
	if i := strings.LastIndex(server, "@"); i >= 0 {
		server = server[i+1:]
	}
	server = strings.ToLower(server)
	if host, port, ok := strings.Cut(server, ":"); ok {
		if port == "" || port == defaultPorts[scheme] {
			server = host
		}
	}
	// The path: no leading or trailing '/', no repeated '//', no trailing
	// ".git", lower case.
	for strings.Contains(path, "//") {
		path = strings.ReplaceAll(path, "//", "/")
	}
	path = strings.Trim(path, "/")
	path = strings.TrimSuffix(path, ".git")
	path = strings.Trim(strings.ToLower(path), "/")
	out := server + "/" + path
	if len(out) > MaxLen || !Pattern.MatchString(out) {
		return "", false
	}
	return out, true
}
