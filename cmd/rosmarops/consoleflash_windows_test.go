//go:build windows

package main

import (
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// TestConsoleFlash measures, on a real Windows desktop, how long the console
// Windows gives the program stays on screen when RosmarOps opens its start
// window (no arguments, or the rosmarops://run link), which lets go of it
// first thing (freeConsole in main). The program is started with a console
// of its own, as the Start menu and a link from the browser start it; a
// poller lists the visible console windows (conhost's ConsoleWindowClass and
// Windows Terminal's CASCADIA_HOSTING_WINDOW_CLASS) every couple of
// milliseconds, and the screen is captured as often as it can be. It writes
// the timings (flash.json) and the frames that show a console to the folder
// in ROSMAROPS_CONSOLE_FLASH_DIR; the diagnostic-windows.yml start-window job
// sets it and uploads them. It never runs in the normal test job.
func TestConsoleFlash(t *testing.T) {
	dir := os.Getenv("ROSMAROPS_CONSOLE_FLASH_DIR")
	if dir == "" {
		t.Skip("set ROSMAROPS_CONSOLE_FLASH_DIR to measure the console flash on a Windows runner")
	}
	exe := filepath.Join(t.TempDir(), "rosmarops.exe")
	build := exec.Command("go", "build", "-o", exe, ".")
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		t.Fatal(err)
	}
	label := os.Getenv("ROSMAROPS_CONSOLE_FLASH_LABEL")
	if label == "" {
		label = "default"
	}
	var results []flashResult
	for _, c := range []struct {
		name string
		args []string
	}{
		{"run-link", []string{"rosmarops://run"}},
		{"no-args", nil},
	} {
		for i := 0; i < 5; i++ {
			r := measureFlash(t, exe, c.args, filepath.Join(dir, fmt.Sprintf("%s-%s-%d", label, c.name, i)))
			r.Case, r.Try, r.Terminal = c.name, i, label
			t.Logf("%s %s try %d: console windows seen %d, visible %d ms (first at %d ms, last at %d ms), frames with a console %d of %d, windows %q",
				label, c.name, i, r.Windows, r.VisibleMS, r.FirstMS, r.LastMS, r.FramesWithConsole, r.Frames, r.Titles)
			results = append(results, r)
		}
	}
	b, _ := json.MarshalIndent(results, "", "  ")
	if err := os.WriteFile(filepath.Join(dir, label+"-flash.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
}

type flashResult struct {
	Terminal          string   `json:"terminal"`
	Case              string   `json:"case"`
	Try               int      `json:"try"`
	Windows           int      `json:"console_windows"`
	Classes           []string `json:"classes"`
	Titles            []string `json:"titles"`
	FirstMS           int64    `json:"first_ms"`
	LastMS            int64    `json:"last_ms"`
	VisibleMS         int64    `json:"visible_ms"`
	Frames            int      `json:"frames"`
	FramesWithConsole int      `json:"frames_with_console"`
}

var (
	user32                 = syscall.NewLazyDLL("user32.dll")
	gdi32                  = syscall.NewLazyDLL("gdi32.dll")
	procEnumWindows        = user32.NewProc("EnumWindows")
	procGetClassName       = user32.NewProc("GetClassNameW")
	procGetWindowText      = user32.NewProc("GetWindowTextW")
	procIsWindowVisible    = user32.NewProc("IsWindowVisible")
	procGetDC              = user32.NewProc("GetDC")
	procReleaseDC          = user32.NewProc("ReleaseDC")
	procGetSystemMetrics   = user32.NewProc("GetSystemMetrics")
	procCreateCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	procCreateDIBSection   = gdi32.NewProc("CreateDIBSection")
	procSelectObject       = gdi32.NewProc("SelectObject")
	procBitBlt             = gdi32.NewProc("BitBlt")
	procDeleteDC           = gdi32.NewProc("DeleteDC")
	procDeleteObject       = gdi32.NewProc("DeleteObject")
	consoleClasses         = map[string]bool{"ConsoleWindowClass": true, "CASCADIA_HOSTING_WINDOW_CLASS": true}
	enumMu                 sync.Mutex
	enumFound              []string
	enumCallback                  = syscall.NewCallback(enumConsoleWindow)
	createNewConsole       uint32 = 0x00000010
)

func enumConsoleWindow(hwnd uintptr, _ uintptr) uintptr {
	var buf [256]uint16
	n, _, _ := procGetClassName.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return 1
	}
	cls := syscall.UTF16ToString(buf[:n])
	if v, _, _ := procIsWindowVisible.Call(hwnd); v != 0 && consoleClasses[cls] {
		var title [512]uint16
		tn, _, _ := procGetWindowText.Call(hwnd, uintptr(unsafe.Pointer(&title[0])), uintptr(len(title)))
		enumFound = append(enumFound, fmt.Sprintf("%s:%x:%s", cls, hwnd, syscall.UTF16ToString(title[:tn])))
	}
	return 1
}

// visibleConsoles lists the visible console windows, as class:handle.
func visibleConsoles() []string {
	enumMu.Lock()
	defer enumMu.Unlock()
	enumFound = nil
	_, _, _ = procEnumWindows.Call(enumCallback, 0)
	return append([]string(nil), enumFound...)
}

// measureFlash starts exe with a console of its own and watches for 2.5 s.
func measureFlash(t *testing.T, exe string, args []string, prefix string) flashResult {
	t.Helper()
	// Windows already on screen are known by class and handle: one that only
	// changes its title is not new.
	key := func(w string) string {
		parts := strings.SplitN(w, ":", 3)
		return parts[0] + ":" + parts[1]
	}
	before := map[string]bool{}
	for _, w := range visibleConsoles() {
		before[key(w)] = true
	}
	baseline := captureScreen()
	home := t.TempDir()
	cmd := exec.Command(exe, args...)
	cmd.Env = append(os.Environ(), "USERPROFILE="+home, "HOME="+home, "LOCALAPPDATA="+filepath.Join(home, "AppData", "Local"), "APPDATA="+filepath.Join(home, "AppData", "Roaming"),
		// The start window closes itself once shown, so each try ends with
		// the program and leaves no window behind for the next one.
		startSelfTestEnv+"=1", startSelfTestAnswersEnv+"=x")
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNewConsole}

	var r flashResult
	seen := map[string]bool{}
	classes := map[string]bool{}
	titles := map[string]bool{}
	type frame struct {
		img     *image.RGBA
		console bool
		ms      int64
	}
	var frames []frame
	start := time.Now()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	r.FirstMS = -1
	stop := time.Now().Add(2500 * time.Millisecond)
	lastShot := time.Time{}
	for time.Now().Before(stop) {
		ms := time.Since(start).Milliseconds()
		var now []string
		for _, w := range visibleConsoles() {
			if !before[key(w)] {
				now = append(now, w)
			}
		}
		if len(now) > 0 {
			if r.FirstMS < 0 {
				r.FirstMS = ms
			}
			r.LastMS = ms
			for _, w := range now {
				parts := strings.SplitN(w, ":", 3)
				seen[parts[0]+":"+parts[1]] = true
				classes[parts[0]] = true
				titles[parts[0]+" "+parts[2]] = true
			}
		}
		if time.Since(lastShot) >= 15*time.Millisecond && len(frames) < 80 {
			lastShot = time.Now()
			if img := captureScreen(); img != nil {
				frames = append(frames, frame{img, len(now) > 0, ms})
			}
		}
		time.Sleep(time.Millisecond)
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	r.Windows = len(seen)
	for c := range classes {
		r.Classes = append(r.Classes, c)
	}
	for c := range titles {
		r.Titles = append(r.Titles, c)
	}
	if r.FirstMS >= 0 {
		r.VisibleMS = r.LastMS - r.FirstMS
	} else {
		r.FirstMS = 0
	}
	r.Frames = len(frames)
	// The screen just before the launch beside the first frame with a new
	// console, at half size: what the person sees appear.
	for _, f := range frames {
		if f.console && baseline != nil {
			writePNG(t, prefix+"-sheet.png", contactSheet([]*image.RGBA{baseline, f.img}))
			break
		}
	}
	for i, f := range frames {
		if f.console {
			r.FramesWithConsole++
		}
		// The frames with a console, and the first and last one, for the PR.
		if f.console || i == 0 || i == len(frames)-1 {
			writePNG(t, fmt.Sprintf("%s-%04dms.png", prefix, f.ms), f.img)
		}
	}
	return r
}

func captureScreen() *image.RGBA {
	w, _, _ := procGetSystemMetrics.Call(0) // SM_CXSCREEN
	h, _, _ := procGetSystemMetrics.Call(1) // SM_CYSCREEN
	if w == 0 || h == 0 {
		return nil
	}
	screen, _, _ := procGetDC.Call(0)
	if screen == 0 {
		return nil
	}
	defer procReleaseDC.Call(0, screen)
	mem, _, _ := procCreateCompatibleDC.Call(screen)
	if mem == 0 {
		return nil
	}
	defer procDeleteDC.Call(mem)
	type bitmapInfoHeader struct {
		Size          uint32
		Width         int32
		Height        int32
		Planes        uint16
		BitCount      uint16
		Compression   uint32
		SizeImage     uint32
		XPelsPerMeter int32
		YPelsPerMeter int32
		ClrUsed       uint32
		ClrImportant  uint32
	}
	bi := bitmapInfoHeader{Width: int32(w), Height: -int32(h), Planes: 1, BitCount: 32}
	bi.Size = uint32(unsafe.Sizeof(bi))
	var bits unsafe.Pointer
	bmp, _, _ := procCreateDIBSection.Call(mem, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 {
		return nil
	}
	defer procDeleteObject.Call(bmp)
	old, _, _ := procSelectObject.Call(mem, bmp)
	defer procSelectObject.Call(mem, old)
	if ok, _, _ := procBitBlt.Call(mem, 0, 0, w, h, screen, 0, 0, 0x00CC0020); ok == 0 { // SRCCOPY
		return nil
	}
	n := int(w) * int(h) * 4
	src := unsafe.Slice((*byte)(bits), n)
	img := image.NewRGBA(image.Rect(0, 0, int(w), int(h)))
	for i := 0; i < n; i += 4 { // BGRA to RGBA
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = src[i+2], src[i+1], src[i], 255
	}
	return img
}

// contactSheet puts the frames side by side at half their size.
func contactSheet(imgs []*image.RGBA) *image.RGBA {
	w, h := imgs[0].Bounds().Dx()/2, imgs[0].Bounds().Dy()/2
	out := image.NewRGBA(image.Rect(0, 0, w*len(imgs), h))
	for k, img := range imgs {
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				out.Set(k*w+x, y, img.At(x*2, y*2))
			}
		}
	}
	return out
}

func writePNG(t *testing.T, path string, img *image.RGBA) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}
