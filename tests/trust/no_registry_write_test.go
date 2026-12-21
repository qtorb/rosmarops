package trust_test

// Trust test (the rosmarops:// link): the program never writes the Windows
// registry. The link's protocol is declared only in the Store package's
// manifest, so Windows registers it on install and removes it on uninstall;
// RosmarOps itself creates, changes and deletes no key or value. This test
// reads every source file of the program (not the tests) and fails on any
// way to write the registry: the Win32 calls, the .NET registry classes, the
// PowerShell cmdlets and reg.exe, and Go's registry package.

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// registryWrites are the ways to write the registry, case-insensitive.
var registryWrites = regexp.MustCompile(`(?i)` + strings.Join([]string{
	// Win32 (advapi32 and shlwapi).
	`\bReg(SetValue|SetKeyValue|CreateKey|DeleteKey|DeleteValue|DeleteTree|CopyTree|LoadKey|UnLoadKey|RestoreKey|ReplaceKey|SaveKey|RenameKey|SetKeySecurity|LoadAppKey)`,
	`\bSH(SetValue|DeleteKey|DeleteEmptyKey|DeleteValue|RegSetUSValue|RegWriteUSValue|CopyKey|RegCreateUSKey|RegDeleteUSValue|RegDeleteEmptyUSKey)`,
	`\bKEY_(WRITE|SET_VALUE|CREATE_SUB_KEY|CREATE_LINK|ALL_ACCESS)\b`,
	// .NET.
	`Microsoft\.Win32\.Registry`,
	// PowerShell.
	`\b(Set|New|Remove|Rename|Copy|Move|Clear)-ItemProperty\b`,
	`\b(Set|New|Remove|Rename|Copy|Move|Clear)-Item\b[^\n]*(HK[A-Z]{1,4}:|Registry::)`,
	// reg.exe and the registry editor.
	`\breg(\.exe)?['"]?\s*[, ]\s*['"]?(add|delete|import|copy|restore|load|unload|save)\b`,
	`\bregedit\b`,
	// Go.
	`golang\.org/x/sys/windows/registry`,
}, "|"))

func TestNoRegistryWrite(t *testing.T) {
	root := repoRoot(t)
	files := 0
	for _, dir := range []string{"cmd", "internal", "adapters"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			files++
			for i, line := range strings.Split(string(src), "\n") {
				if m := registryWrites.FindString(line); m != "" {
					rel, _ := filepath.Rel(root, path)
					t.Errorf("%s:%d writes the Windows registry (%q): %s", rel, i+1, m, strings.TrimSpace(line))
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if files < 100 {
		t.Fatalf("only %d source files read: wrong root?", files)
	}
}

// TestRegistryWritePatterns checks that the patterns catch each way to write
// the registry, and leave reading it alone.
func TestRegistryWritePatterns(t *testing.T) {
	for _, s := range []string{
		`proc := advapi32.NewProc("RegSetValueExW")`,
		`syscall.RegCreateKeyEx(h, p, 0, nil, 0, syscall.KEY_WRITE, nil, &k, nil)`,
		`[Microsoft.Win32.Registry]::CurrentUser.CreateSubKey('Software\Classes\rosmarops')`,
		`Set-ItemProperty -Path 'HKCU:\Software\Classes\rosmarops' -Name 'URL Protocol' -Value ''`,
		`New-Item -Path 'HKCU:\Software\Classes\rosmarops' -Force`,
		`exec.Command("reg", "add", "HKCU\\Software\\Classes\\rosmarops")`,
		`reg.exe import protocol.reg`,
		`"golang.org/x/sys/windows/registry"`,
	} {
		if !registryWrites.MatchString(s) {
			t.Errorf("not caught: %s", s)
		}
	}
	for _, s := range []string{
		`$v = (Get-ItemProperty -LiteralPath $p -Name 'Settings' -ErrorAction SilentlyContinue).Settings`,
		`syscall.RegOpenKeyEx(syscall.HKEY_LOCAL_MACHINE, path, 0, syscall.KEY_READ, &key)`,
		`syscall.RegQueryValueEx(h, n, nil, &typ, nil, &size)`,
		`$fd.SetValue($null, $x)`,
		`New-Item -ItemType Directory -Path $dir`,
	} {
		if registryWrites.MatchString(s) {
			t.Errorf("a read caught as a write: %s", s)
		}
	}
}
