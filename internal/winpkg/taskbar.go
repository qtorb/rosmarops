package winpkg

import (
	"encoding/base64"
	"encoding/json"
	"os"
)

// RosmarOps's windows are WinForms drawn by powershell.exe. Without an
// identity of their own the taskbar groups them under powershell.exe and
// shows PowerShell's icon. TaskbarScript gives the PowerShell process
// RosmarOps's identity before it draws anything: with the package's
// application identity when RosmarOps runs from its MSIX package, and
// otherwise with a fixed one, plus the icon of rosmarops.exe on each window.
// It only calls shell32 inside that PowerShell process: nothing is written to
// the registry, no shortcut is made and the manifest is not touched.

// ApplicationID is the Id of RosmarOps's application in its MSIX manifest
// (packaging/msix/AppxManifest.xml, <Application Id>), checked by
// TestApplicationMatchesManifest.
const ApplicationID = "RosmarOps"

// UnpackagedAppID is the AppUserModelID of RosmarOps's windows when it runs
// without package identity (the .exe of the GitHub release).
const UnpackagedAppID = "RosmarOps.RosmarOps"

// exeIconResource is the icon of rosmarops.exe as a resource reference:
// tools/winres writes the program's icon as RT_GROUP_ICON 1, and a resource
// reference takes the id with a minus sign.
const exeIconResource = ",-1"

// WindowIdentity is what TaskbarScript reads on its first line of input.
type WindowIdentity struct {
	// AppID is the AppUserModelID set on the PowerShell process.
	AppID string `json:"appid"`
	// RelaunchIcon, only without package identity, is the icon set on each
	// window (System.AppUserModel.RelaunchIconResource, with the AppID on the
	// window too, which that property needs); "" sets nothing on the window.
	RelaunchIcon string `json:"relaunchicon"`
}

// Window is the identity of this process's windows: the package's own
// application identity when RosmarOps runs from its package, otherwise
// UnpackagedAppID and the icon of the running rosmarops.exe.
func Window() WindowIdentity {
	exe, _ := os.Executable()
	return windowIdentity(AppUserModelID(), exe)
}

func windowIdentity(aumid, exe string) WindowIdentity {
	if aumid == Family+"!"+ApplicationID {
		return WindowIdentity{AppID: aumid}
	}
	w := WindowIdentity{AppID: UnpackagedAppID}
	if exe != "" {
		w.RelaunchIcon = exe + exeIconResource
	}
	return w
}

// Line is the identity as TaskbarScript reads it: base64 of its JSON, so no
// code page touches the path.
func (w WindowIdentity) Line() string {
	b, _ := json.Marshal(w)
	return base64.StdEncoding.EncodeToString(b)
}

// TaskbarScript goes in front of every RosmarOps window script. It reads the
// identity line (WindowIdentity.Line) from the standard input and, before
// the script creates any window, sets the process's AppUserModelID
// (SetCurrentProcessExplicitAppUserModelID). It defines
// Set-RosmarOpsWindowIdentity, which each script calls on its form: when the
// line carries a relaunch icon, the form's window gets the AppUserModelID
// and that icon through its property store (SHGetPropertyStoreForWindow).
//
// The calls into shell32 are made from a class built in memory
// (System.Reflection.Emit), as the findings map does: no compiler runs and no
// file is written. Anything that fails leaves the window as it was: the
// identity is never a reason for a window not to show.
const TaskbarScript = `$script:roAppId = ''
$script:roRelaunchIcon = ''
try {
  $roIdentity = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String([Console]::In.ReadLine().Trim())) | ConvertFrom-Json
  $script:roAppId = [string]$roIdentity.appid
  $script:roRelaunchIcon = [string]$roIdentity.relaunchicon
} catch { }
$script:roShell = $null
try {
  $roAb = [AppDomain]::CurrentDomain.DefineDynamicAssembly((New-Object System.Reflection.AssemblyName 'RosmarOpsTaskbar'), [System.Reflection.Emit.AssemblyBuilderAccess]::Run)
  $roTb = $roAb.DefineDynamicModule('RosmarOpsTaskbar').DefineType('RosmarOpsTaskbar', [System.Reflection.TypeAttributes]'Public,Class,Abstract,Sealed')
  $roPi = [System.Reflection.MethodAttributes]'Public,Static,PinvokeImpl,HideBySig'
  $roM = $roTb.DefinePInvokeMethod('SetCurrentProcessExplicitAppUserModelID', 'shell32.dll', $roPi, [System.Reflection.CallingConventions]::Standard, [int], [type[]]@([string]), [System.Runtime.InteropServices.CallingConvention]::Winapi, [System.Runtime.InteropServices.CharSet]::Unicode)
  $roM.SetImplementationFlags([System.Reflection.MethodImplAttributes]::PreserveSig)
  $roM = $roTb.DefinePInvokeMethod('SHGetPropertyStoreForWindow', 'shell32.dll', $roPi, [System.Reflection.CallingConventions]::Standard, [int], [type[]]@([IntPtr], [IntPtr], [IntPtr]), [System.Runtime.InteropServices.CallingConvention]::Winapi, [System.Runtime.InteropServices.CharSet]::Unicode)
  $roM.SetImplementationFlags([System.Reflection.MethodImplAttributes]::PreserveSig)
  # CallN(f, a1..aN) calls the COM method at f (an IPropertyStore slot).
  foreach ($roN in 1, 3) {
    $roMb = $roTb.DefineMethod('Call' + $roN, [System.Reflection.MethodAttributes]'Public,Static,HideBySig', [int], [type[]](@([IntPtr]) * ($roN + 1)))
    $roIl = $roMb.GetILGenerator()
    for ($roI = 1; $roI -le $roN; $roI++) { $roIl.Emit([System.Reflection.Emit.OpCodes]::Ldarg, [int16]$roI) }
    $roIl.Emit([System.Reflection.Emit.OpCodes]::Ldarg_0)
    $roIl.EmitCalli([System.Reflection.Emit.OpCodes]::Calli, [System.Runtime.InteropServices.CallingConvention]::StdCall, [int], [type[]](@([IntPtr]) * $roN))
    $roIl.Emit([System.Reflection.Emit.OpCodes]::Ret)
  }
  $script:roShell = $roTb.CreateType()
} catch { $script:roShell = $null }
# The process's identity, before any window exists.
if ($script:roShell -and $script:roAppId) {
  try { [void]$script:roShell::SetCurrentProcessExplicitAppUserModelID($script:roAppId) } catch { }
}
# One string property of a window's property store (PROPVARIANT VT_LPWSTR).
function Set-RosmarOpsWindowProp([IntPtr]$store, [IntPtr]$setValue, [int]$id, [string]$value) {
  $M = [System.Runtime.InteropServices.Marshal]
  $key = $M::AllocHGlobal(20)
  $pv = $M::AllocHGlobal(24)
  $str = $M::StringToCoTaskMemUni($value)
  try {
    # PKEY_AppUserModel_*: {9F4C2855-9F79-4B39-A8D0-E1D42DE1D5F3}, id.
    $M::Copy([byte[]](([Guid]'9F4C2855-9F79-4B39-A8D0-E1D42DE1D5F3').ToByteArray() + [BitConverter]::GetBytes($id)), 0, $key, 20)
    $M::Copy((New-Object byte[] 24), 0, $pv, 24)
    $M::WriteInt16($pv, [int16]31)
    $M::WriteIntPtr($pv, 8, $str)
    [void]$script:roShell::Call3($setValue, $store, $key, $pv)
  } finally { $M::FreeCoTaskMem($str); $M::FreeHGlobal($pv); $M::FreeHGlobal($key) }
}
# The relaunch icon (id 3), then the AppUserModelID (id 5) the icon needs.
function Set-RosmarOpsWindowProps([IntPtr]$hwnd) {
  if (-not $script:roShell -or -not $script:roAppId -or -not $script:roRelaunchIcon) { return }
  $M = [System.Runtime.InteropServices.Marshal]
  $iid = $M::AllocHGlobal(16)
  $out = $M::AllocHGlobal([IntPtr]::Size)
  try {
    $M::Copy(([Guid]'886D8EEB-8CF2-4446-8D02-CDBA1DBDCF99').ToByteArray(), 0, $iid, 16)
    $M::WriteIntPtr($out, [IntPtr]::Zero)
    if ($script:roShell::SHGetPropertyStoreForWindow($hwnd, $iid, $out) -ne 0) { return }
    $store = $M::ReadIntPtr($out)
    if ($store -eq [IntPtr]::Zero) { return }
    $vt = $M::ReadIntPtr($store)
    try {
      $setValue = $M::ReadIntPtr($vt, 6 * [IntPtr]::Size)
      Set-RosmarOpsWindowProp $store $setValue 3 $script:roRelaunchIcon
      Set-RosmarOpsWindowProp $store $setValue 5 $script:roAppId
      [void]$script:roShell::Call1($M::ReadIntPtr($vt, 7 * [IntPtr]::Size), $store)
    } finally { [void]$script:roShell::Call1($M::ReadIntPtr($vt, 2 * [IntPtr]::Size), $store) }
  } catch { } finally { $M::FreeHGlobal($out); $M::FreeHGlobal($iid) }
}
# Called on each form: now if its window exists, and whenever it is made.
function Set-RosmarOpsWindowIdentity($roForm) {
  if (-not $script:roRelaunchIcon) { return }
  try {
    $roForm.add_HandleCreated({ param($s, $e) Set-RosmarOpsWindowProps $s.Handle })
    if ($roForm.IsHandleCreated) { Set-RosmarOpsWindowProps $roForm.Handle }
  } catch { }
}
`
