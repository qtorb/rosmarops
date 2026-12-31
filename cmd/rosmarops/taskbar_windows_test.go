//go:build windows

package main

import (
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/winpkg"
)

// taskbarProbe runs after winpkg.TaskbarScript, as a window script does, and
// reads back what it set: the process's AppUserModelID and, on a form it
// makes (never shown), the window's relaunch icon (id 3) and AppUserModelID
// (id 5). The probe compiles a helper with Add-Type: it is a test, not a
// window.
const taskbarProbe = `$ErrorActionPreference = 'Stop'
Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
public static class RoTaskbarProbe {
  [DllImport("shell32.dll")] public static extern int GetCurrentProcessExplicitAppUserModelID([MarshalAs(UnmanagedType.LPWStr)] out string id);
  [DllImport("shell32.dll")] static extern int SHGetPropertyStoreForWindow(IntPtr h, ref Guid iid, [MarshalAs(UnmanagedType.Interface)] out IPropertyStore s);
  [ComImport, Guid("886D8EEB-8CF2-4446-8D02-CDBA1DBDCF99"), InterfaceType(ComInterfaceType.InterfaceIsIUnknown)]
  interface IPropertyStore {
    int GetCount(out uint c);
    int GetAt(uint i, out PropertyKey k);
    int GetValue(ref PropertyKey k, out PropVariant v);
    int SetValue(ref PropertyKey k, ref PropVariant v);
    int Commit();
  }
  [StructLayout(LayoutKind.Sequential)] struct PropertyKey { public Guid fmtid; public uint pid; }
  [StructLayout(LayoutKind.Explicit, Size = 24)] struct PropVariant { [FieldOffset(0)] public ushort vt; [FieldOffset(8)] public IntPtr p; }
  public static string Process() {
    string id;
    return GetCurrentProcessExplicitAppUserModelID(out id) == 0 ? id : "";
  }
  public static string Window(IntPtr h, uint pid) {
    Guid iid = new Guid("886D8EEB-8CF2-4446-8D02-CDBA1DBDCF99");
    IPropertyStore s;
    if (SHGetPropertyStoreForWindow(h, ref iid, out s) != 0) return "error";
    PropertyKey k = new PropertyKey { fmtid = new Guid("9F4C2855-9F79-4B39-A8D0-E1D42DE1D5F3"), pid = pid };
    PropVariant v;
    if (s.GetValue(ref k, out v) != 0) return "error";
    return v.vt == 31 ? Marshal.PtrToStringUni(v.p) : "";
  }
}
'@
[Console]::Out.WriteLine('PROCESS=' + [RoTaskbarProbe]::Process())
Add-Type -AssemblyName System.Windows.Forms
$form = New-Object System.Windows.Forms.Form
Set-RosmarOpsWindowIdentity $form
$h = $form.Handle
[Console]::Out.WriteLine('ICON=' + [RoTaskbarProbe]::Window($h, 3))
[Console]::Out.WriteLine('WINDOW=' + [RoTaskbarProbe]::Window($h, 5))
$form.Dispose()`

// On Windows PowerShell 5.1, through the real bootstrap: the window script's
// process gets the identity it was sent before its form exists, and only
// without package identity does the form's window get rosmarops.exe's icon
// and the same identity.
func TestTaskbarIdentityOnWindows(t *testing.T) {
	icon := `C:\Program Files\RosmarOps\rosmarops.exe,-1`
	for _, c := range []struct {
		name string
		id   winpkg.WindowIdentity
		want []string
	}{
		{
			"packaged",
			winpkg.WindowIdentity{AppID: winpkg.Family + "!" + winpkg.ApplicationID},
			[]string{"PROCESS=" + winpkg.Family + "!" + winpkg.ApplicationID, "ICON=", "WINDOW="},
		},
		{
			"unpackaged",
			winpkg.WindowIdentity{AppID: winpkg.UnpackagedAppID, RelaunchIcon: icon},
			[]string{"PROCESS=" + winpkg.UnpackagedAppID, "ICON=" + icon, "WINDOW=" + winpkg.UnpackagedAppID},
		},
	} {
		out, err := runBootstrap(t, windowScript(taskbarProbe), c.id.Line())
		if err != nil {
			t.Fatalf("%s: %v (output %q)", c.name, err, out)
		}
		got := splitLines(out)
		if strings.Join(got, "\n") != strings.Join(c.want, "\n") {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
		t.Logf("%s: %q", c.name, got)
	}
}
