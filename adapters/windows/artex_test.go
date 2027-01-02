package windows

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/platform"
)

// Invented values: none may come back from the reader.
const (
	fakeArtexKey  = "sk-fake-artex-0123456789abcdefABCDEF"
	fakeArtexAddr = "203.0.113.77"
	fakeArtexBind = "/home/someone/very-private-folder"
)

const artexGoMod = "module github.com/Autumn-27/artex\n\ngo 1.24\n"

func artexClone(t *testing.T, env string) string {
	t.Helper()
	root := t.TempDir()
	museWrite(t, filepath.Join(root, "go.mod"), artexGoMod)
	if env != "" {
		museWrite(t, filepath.Join(root, ".env"), env)
	}
	return root
}

// A repository is a clone of ARTEX when its go.mod names ARTEX's module, and
// only then: a fork keeps the module, another project that depends on it
// does not have it as its own.
func TestReadArtexByGoMod(t *testing.T) {
	for _, c := range []struct {
		name, gomod string
		want        bool
	}{
		{"the module", artexGoMod, true},
		{"a fork, same module, a replace below", "// a fork\nmodule github.com/Autumn-27/artex // upstream\n\nreplace github.com/Autumn-27/norma => github.com/BaaRai/Norma v0.4.15\n", true},
		{"quoted", "module \"github.com/Autumn-27/artex\"\n", true},
		{"in a block", "module (\n\tgithub.com/Autumn-27/artex\n)\n", true},
		{"windows line ends", "module github.com/Autumn-27/artex\r\n\r\ngo 1.24\r\n", true},
		{"another module that requires it", "module example.com/mine\n\nrequire github.com/Autumn-27/artex v0.7.3\n", false},
		{"a longer module path", "module github.com/Autumn-27/artex/v2\n", false},
		{"other letter case", "module github.com/autumn-27/ARTEX\n", false},
		{"only in a comment", "// module github.com/Autumn-27/artex\nmodule example.com/x\n", false},
		{"empty", "", false},
	} {
		root := t.TempDir()
		museWrite(t, filepath.Join(root, "go.mod"), c.gomod)
		museWrite(t, filepath.Join(root, ".env"), "ANTHROPIC_API_KEY="+fakeArtexKey+"\n")
		scan := ReadArtex([]string{root})
		if got := len(scan.Clones) == 1; got != c.want {
			t.Errorf("%s: clone %v, want %v", c.name, got, c.want)
		}
	}
	// No go.mod, and a go.mod that is a symbolic link: not followed.
	bare := t.TempDir()
	linked := t.TempDir()
	if err := os.Symlink(filepath.Join(artexClone(t, ""), "go.mod"), filepath.Join(linked, "go.mod")); err != nil {
		t.Skip("no symbolic links here:", err)
	}
	if scan := ReadArtex([]string{bare, linked}); len(scan.Clones) != 0 {
		t.Errorf("clones without a go.mod of their own: %+v", scan)
	}
}

// One clone is one agent; the same folder listed twice is one.
func TestReadArtexOneAgentPerClone(t *testing.T) {
	a, b := artexClone(t, ""), artexClone(t, "ARTEX_SANDBOX=off\n")
	scan := ReadArtex([]string{a, t.TempDir(), b, a})
	if len(scan.Clones) != 2 || scan.Clones[0].Root != a || scan.Clones[1].Root != b {
		t.Fatalf("clones: %+v", scan.Clones)
	}
	if scan.Clones[0].Env.Sandbox != platform.ArtexSandboxRequired || scan.Clones[1].Env.Sandbox != platform.ArtexSandboxOff {
		t.Errorf("each clone has its own .env: %+v", scan.Clones)
	}
}

// Without a .env ARTEX runs on its factory values.
func TestReadArtexNoEnv(t *testing.T) {
	scan := ReadArtex([]string{artexClone(t, "")})
	e := scan.Clones[0].Env
	if e.Status != platform.MCPSourceMissing || e.Sandbox != platform.ArtexSandboxRequired || e.BoundaryOff || e.Bind != platform.ArtexBindLoopback || e.ExtraBinds || len(e.Keys) != 0 {
		t.Errorf("no .env: %+v", e)
	}
}

// The .env: the credential keys that have a value, by name; the two
// settings as ARTEX reads them; the class of the address; whether extra
// folders are set. No value, address or folder is in the scan.
func TestReadArtexEnv(t *testing.T) {
	root := artexClone(t, strings.Join([]string{
		"# ARTEX",
		"ANTHROPIC_API_KEY=" + fakeArtexKey,
		"OPENAI_API_KEY=",
		"ARTEX_LLM_API_KEY=''",
		"POSTGRES_PASSWORD=\"" + fakeArtexKey + "\"",
		"ARTEX_RUNNER_TOKEN=" + fakeArtexKey,
		"SOME_OTHER_KEY=" + fakeArtexKey,
		"ARTEX_SANDBOX= OFF ",
		"ARTEX_UNTRUSTED_BOUNDARY=No",
		"ARTEX_BIND_ADDR=" + fakeArtexAddr,
		"ARTEX_WORKER_EXTRA_BIND_ROOTS=" + fakeArtexBind,
	}, "\n"))
	scan := ReadArtex([]string{root})
	e := scan.Clones[0].Env
	if e.Status != platform.MCPSourceRead {
		t.Fatalf("status %s %s", e.Status, e.Reason)
	}
	if want := []string{"ANTHROPIC_API_KEY", "POSTGRES_PASSWORD", "ARTEX_RUNNER_TOKEN"}; !reflect.DeepEqual(e.Keys, want) {
		t.Errorf("keys %v, want %v", e.Keys, want)
	}
	if e.Sandbox != platform.ArtexSandboxOff || !e.BoundaryOff || e.Bind != platform.ArtexBindOther || !e.ExtraBinds {
		t.Errorf("settings: %+v", e)
	}
	dump := fmt.Sprintf("%+v %#v", scan, scan)
	for _, secret := range []string{fakeArtexKey, fakeArtexAddr, fakeArtexBind, "very-private"} {
		if strings.Contains(dump, secret) {
			t.Errorf("the scan holds %q", secret)
		}
	}
}

// ARTEX_SANDBOX, ARTEX_UNTRUSTED_BOUNDARY and ARTEX_BIND_ADDR, value by value.
func TestReadArtexSettings(t *testing.T) {
	for value, want := range map[string]string{
		"": platform.ArtexSandboxRequired, "required": platform.ArtexSandboxRequired, " Required ": platform.ArtexSandboxRequired,
		"off": platform.ArtexSandboxOff, "OFF": platform.ArtexSandboxOff,
		"0": platform.ArtexSandboxInvalid, "false": platform.ArtexSandboxInvalid, "optional": platform.ArtexSandboxInvalid,
	} {
		if got := platform.ArtexSandbox(value); got != want {
			t.Errorf("ARTEX_SANDBOX=%q: %s, want %s", value, got, want)
		}
	}
	for value, off := range map[string]bool{
		"": false, "1": false, "true": false, "on": false, "anything": false,
		"0": true, "false": true, "FALSE": true, "off": true, " no ": true,
	} {
		if got := platform.ArtexBoundaryOff(value); got != off {
			t.Errorf("ARTEX_UNTRUSTED_BOUNDARY=%q: off %v, want %v", value, got, off)
		}
	}
	for value, want := range map[string]string{
		"": platform.ArtexBindLoopback, "127.0.0.1": platform.ArtexBindLoopback, "localhost": platform.ArtexBindLoopback,
		"::1": platform.ArtexBindLoopback, "[::1]": platform.ArtexBindLoopback, "127.8.9.1": platform.ArtexBindLoopback,
		"0.0.0.0": platform.ArtexBindAll, "::": platform.ArtexBindAll, "[::]": platform.ArtexBindAll, "*": platform.ArtexBindAll,
		"192.168.1.20": platform.ArtexBindOther, "10.0.0.5": platform.ArtexBindOther, "my-host.lan": platform.ArtexBindOther, "127.0.0.999": platform.ArtexBindOther,
	} {
		if got := platform.ArtexBind(value); got != want {
			t.Errorf("ARTEX_BIND_ADDR=%q: %s, want %s", value, got, want)
		}
	}
}

// A .env that is a symbolic link, or over the size limit, is a source that
// could not be read, never a clean one.
func TestReadArtexEnvNotRead(t *testing.T) {
	root := artexClone(t, "")
	target := filepath.Join(t.TempDir(), "elsewhere.env")
	museWrite(t, target, "ARTEX_SANDBOX=off\nANTHROPIC_API_KEY="+fakeArtexKey+"\n")
	if err := os.Symlink(target, filepath.Join(root, ".env")); err == nil {
		e := ReadArtex([]string{root}).Clones[0].Env
		if e.Status != platform.MCPSourceFailed || e.Sandbox == platform.ArtexSandboxOff || len(e.Keys) != 0 {
			t.Errorf("a linked .env was followed: %+v", e)
		}
	}
	big := artexClone(t, "ARTEX_SANDBOX=off\n# "+strings.Repeat("x", MaxConfigBytes)+"\n")
	if e := ReadArtex([]string{big}).Clones[0].Env; e.Status != platform.MCPSourceFailed || e.Sandbox == platform.ArtexSandboxOff {
		t.Errorf("a .env over the limit was read: %+v", e)
	}
}
