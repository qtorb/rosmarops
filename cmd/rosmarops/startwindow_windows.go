//go:build windows

package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/winpath"
)

// startWindowAvailable: on Windows, no arguments and rosmarops://run open
// the start window.
func startWindowAvailable() bool { return true }

// The start window's lock and its «come to the front» signal, named kernel
// objects of this user's session that Windows removes when the program
// ends: nothing is written to disk or to the registry.
const (
	startWindowMutex = `Local\RosmarOps.StartWindow`
	startWindowFront = `Local\RosmarOps.StartWindow.Front`
)

// The start window's self-test hooks: with them, the window reports its
// layout and presses the buttons it is told to, and can save a picture of
// each view. Only a development build passes them to the window.
const (
	startSelfTestEnv        = "ROSMAROPS_START_WINDOW_SELFTEST"
	startSelfTestAnswersEnv = "ROSMAROPS_START_WINDOW_SELFTEST_ANSWERS"
	startShotDirEnv         = "ROSMAROPS_START_WINDOW_SHOT_DIR"
	startShotScaleEnv       = "ROSMAROPS_START_WINDOW_SHOT_SCALE"
)

func startWindowEnv(env []string) []string {
	return windowEnvFor(env, startSelfTestEnv, startSelfTestAnswersEnv, startShotDirEnv, startShotScaleEnv)
}

var (
	kernel32Start        = syscall.NewLazyDLL("kernel32.dll")
	procCreateMutexW     = kernel32Start.NewProc("CreateMutexW")
	procCreateEventW     = kernel32Start.NewProc("CreateEventW")
	procOpenEventW       = kernel32Start.NewProc("OpenEventW")
	procSetEvent         = kernel32Start.NewProc("SetEvent")
	procWaitForSingleObj = kernel32Start.NewProc("WaitForSingleObject")
	procCloseHandleStart = kernel32Start.NewProc("CloseHandle")
	procAllocConsole     = kernel32Start.NewProc("AllocConsole")
	user32Start          = syscall.NewLazyDLL("user32.dll")
	procAllowSetFG       = user32Start.NewProc("AllowSetForegroundWindow")
	procMessageBoxW      = user32Start.NewProc("MessageBoxW")
)

// startNoPowerShellEnv makes a development build behave as if PowerShell
// were missing, so a test can see the message RosmarOps shows instead of
// its window. A published version never reads it.
const startNoPowerShellEnv = "ROSMAROPS_START_WINDOW_SELFTEST_NO_POWERSHELL"

// startShowLimit is how long the start window's PowerShell may take to show
// the window. A PowerShell that a policy blocks usually ends at once; one
// that hangs would otherwise leave the person with nothing on the screen.
const startShowLimit = 60 * time.Second

// startPowerShell is the PowerShell that draws the start window.
var startPowerShell = func() string {
	if developmentBuild() && os.Getenv(startNoPowerShellEnv) != "" {
		return `C:\nonexistent\powershell.exe`
	}
	if ps := winpath.PowerShellExe(); ps != "" {
		return ps
	}
	return "powershell"
}

// startUnavailable tells the person, with a message box of Windows itself
// and no PowerShell, that the start window cannot open and how to review
// anyway.
var startUnavailable = func(text string) {
	title, _ := syscall.UTF16PtrFromString("RosmarOps")
	body, _ := syscall.UTF16PtrFromString(text)
	const mbOK, mbIconWarning, mbSetForeground = 0x0, 0x30, 0x10000
	_, _, _ = procMessageBoxW.Call(0, uintptr(unsafe.Pointer(body)), uintptr(unsafe.Pointer(title)), mbOK|mbIconWarning|mbSetForeground)
}

// lockStartWindow takes the start window's lock. When another start window
// holds it, ok is false. front delivers each request of a later opening to
// bring this window to the front.
// https://learn.microsoft.com/windows/win32/api/synchapi/nf-synchapi-createmutexw
// https://learn.microsoft.com/windows/win32/api/synchapi/nf-synchapi-createeventw
func lockStartWindow() (release func(), front <-chan struct{}, ok bool) {
	name, err := syscall.UTF16PtrFromString(startWindowMutex)
	if err != nil || procCreateMutexW.Find() != nil {
		return func() {}, nil, false
	}
	h, _, callErr := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(name)))
	if h == 0 {
		return func() {}, nil, false
	}
	if errno, isErrno := callErr.(syscall.Errno); isErrno && errno == errorAlreadyExists {
		_, _, _ = procCloseHandleStart.Call(h)
		return func() {}, nil, false
	}
	ch := make(chan struct{}, 1)
	ev := uintptr(0)
	if evName, err := syscall.UTF16PtrFromString(startWindowFront); err == nil {
		// An auto-reset event: each SetEvent wakes one wait.
		ev, _, _ = procCreateEventW.Call(0, 0, 0, uintptr(unsafe.Pointer(evName)))
	}
	if ev != 0 {
		go func() {
			const infinite = 0xFFFFFFFF
			for {
				if r, _, _ := procWaitForSingleObj.Call(ev, infinite); r != 0 {
					return
				}
				select {
				case ch <- struct{}{}:
				default:
				}
			}
		}()
	}
	return func() { _, _, _ = procCloseHandleStart.Call(h) }, ch, true
}

// askStartWindowFront asks the start window already open to come to the
// front, and lets it: this opening is the one the person just made, so it
// may hand the foreground on.
// https://learn.microsoft.com/windows/win32/api/winuser/nf-winuser-allowsetforegroundwindow
func askStartWindowFront() {
	const asfwAny = ^uintptr(0)
	if procAllowSetFG.Find() == nil {
		_, _, _ = procAllowSetFG.Call(asfwAny)
	}
	name, err := syscall.UTF16PtrFromString(startWindowFront)
	if err != nil || procOpenEventW.Find() != nil {
		return
	}
	const eventModifyState = 0x0002
	h, _, _ := procOpenEventW.Call(eventModifyState, 0, uintptr(unsafe.Pointer(name)))
	if h == 0 {
		return
	}
	_, _, _ = procSetEvent.Call(h)
	_, _, _ = procCloseHandleStart.Call(h)
}

// runStartWindow is RosmarOps opened with no arguments or through
// rosmarops://run. It writes nothing: no log, no state, no report.
func runStartWindow() int { return runStartWindowWith(false) }

// runStartWindowWith is the start window; with review, it starts the review
// at once, as «Review now» does: the person pressed «Check it now» in the
// confirmation window. A start window already open only comes to the front.
func runStartWindowWith(review bool) int {
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	release, front, ok := lockStartWindow()
	if !ok {
		askStartWindowFront()
		return 0
	}
	defer release()
	cat, err := catalog.Load(systemLang())
	if err != nil {
		cat, _ = catalog.Load(catalog.DefaultLang)
	}
	first := idleView(cat, loadStartData(), time.Now(), noteNone)
	ui, err := newPSStartUI(first)
	if err == nil && !ui.waitShown(startShowLimit) {
		err = errStartNotShown
	}
	if err != nil {
		// No window: say so and how to review from a terminal. It reviews
		// nothing and writes nothing.
		startUnavailable(cat.Text("start.unavailable", nil))
		return 1
	}
	h := &startHost{
		cat:       cat,
		load:      loadStartData,
		ui:        &firstRendered{startUI: ui},
		spawn:     spawnStartChild,
		openSpace: func() { openSpaceURL(spaceURL) },
		// The report is a file of this computer: the browser opens it from
		// disk, and nothing is sent.
		openReport: func(path string) { openReport(path) },
		now:        time.Now,
		frontReq:   front,
		reviewNow:  review,
		tick: func() (<-chan time.Time, func()) {
			t := time.NewTicker(time.Second)
			return t.C, t.Stop
		},
	}
	code := h.run()
	ui.close()
	return code
}

// firstRendered skips the host's first render: the window already shows
// that view, which came with its config.
type firstRendered struct {
	startUI
	done bool
}

func (f *firstRendered) render(v startView) {
	if !f.done {
		f.done = true
		return
	}
	f.startUI.render(v)
}

// psStartUI is the start window's PowerShell.
type psStartUI struct {
	cmd    *exec.Cmd
	mu     sync.Mutex
	stdin  io.WriteCloser
	ev     chan string
	closed bool
	shown  chan struct{} // closed when the window is on the screen
	ended  chan struct{} // closed when the window's output ends
}

var errStartNotShown = errors.New("the start window did not show")

// waitShown reports whether the window showed within limit. When it did not,
// its PowerShell is ended.
func (u *psStartUI) waitShown(limit time.Duration) bool {
	t := time.NewTimer(limit)
	defer t.Stop()
	select {
	case <-u.shown:
		return true
	case <-u.ended:
	case <-t.C:
	}
	_ = u.cmd.Process.Kill()
	_ = u.cmd.Wait()
	return false
}

type startWindowConfig struct {
	Title        string    `json:"title"`
	Icon         string    `json:"icon"`
	IconFallback string    `json:"iconfallback"`
	View         startView `json:"view"`
}

func newPSStartUI(first startView) (*psStartUI, error) {
	cmd := exec.Command(startPowerShell(), windowCmdArgs()...)
	cmd.Env = winpath.ChildEnv(startWindowEnv(os.Environ()))
	// The start window's process has no console, so PowerShell gets none
	// either: without CREATE_NO_WINDOW Windows would open one for it.
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	u := &psStartUI{cmd: cmd, stdin: stdin, ev: make(chan string, 64), shown: make(chan struct{}), ended: make(chan struct{})}
	if err := writeWindow(stdin, startWindowScript); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, err
	}
	icon, _ := os.Executable()
	if _, err := fmt.Fprintln(stdin, encodeLine(startWindowConfig{Title: "RosmarOps", Icon: icon, View: first})); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, err
	}
	go func() {
		r := bufio.NewReader(stdout)
		for {
			line, err := r.ReadString('\n')
			if t := trimLine(line); t != "" {
				if t == "SHOWN" {
					noteSelfTestShown(t, "start", startSelfTestEnv)
					select {
					case <-u.shown:
					default:
						close(u.shown)
					}
				} else {
					u.ev <- t
				}
			}
			if err != nil {
				close(u.ended)
				close(u.ev)
				return
			}
		}
	}()
	return u, nil
}

func trimLine(s string) string {
	for len(s) > 0 && (s[len(s)-1] == '\n' || s[len(s)-1] == '\r') {
		s = s[:len(s)-1]
	}
	return s
}

func (u *psStartUI) send(line string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.closed {
		return
	}
	_, _ = io.WriteString(u.stdin, line+"\n")
}

func (u *psStartUI) render(v startView)    { u.send("view " + encodeLine(v)) }
func (u *psStartUI) hide()                 { u.send("hide") }
func (u *psStartUI) show()                 { u.send("show") }
func (u *psStartUI) front()                { u.send("front") }
func (u *psStartUI) events() <-chan string { return u.ev }

// close ends the window: the end of its input closes it.
func (u *psStartUI) close() {
	u.mu.Lock()
	if u.closed {
		u.mu.Unlock()
		return
	}
	u.closed = true
	_ = u.stdin.Close()
	u.mu.Unlock()
	waitWindowExit(u.cmd, "start", windowExitLimit)
}

// psChild is a start-child process.
type psChild struct {
	cmd   *exec.Cmd
	stdin io.WriteCloser
	out   chan string
	once  sync.Once
	code  int
	ended chan struct{}
}

// spawnStartChild runs this same program as the start window's child, with
// no console window of its own: its tools (git, PowerShell) then inherit a
// hidden console instead of each opening one.
func spawnStartChild(action string) (startChild, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(exe, startChildCmd, action)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	c := &psChild{cmd: cmd, stdin: stdin, out: make(chan string, 64), ended: make(chan struct{})}
	go func() {
		sc := bufio.NewScanner(stdout)
		sc.Buffer(make([]byte, 64*1024), 1024*1024)
		for sc.Scan() {
			c.out <- sc.Text()
		}
		close(c.out)
		err := cmd.Wait()
		c.code = 0
		if err != nil {
			c.code = 1
			if ee, ok := err.(*exec.ExitError); ok {
				c.code = ee.ExitCode()
			}
		}
		close(c.ended)
	}()
	return c, nil
}

func (c *psChild) lines() <-chan string { return c.out }

// cancel closes the child's input, which it takes as Ctrl+C.
func (c *psChild) cancel() { c.once.Do(func() { _ = c.stdin.Close() }) }

func (c *psChild) wait() int {
	<-c.ended
	c.cancel()
	return c.code
}

// questionConsoleAvailable: a start window's child can open a console for
// a question.
const questionConsoleAvailable = true

// openQuestionConsole gives the child a console window for a question: it
// lets go of the hidden console it was started with and asks Windows for a
// new one, which the person sees.
// https://learn.microsoft.com/windows/console/allocconsole
func openQuestionConsole() (in, out io.ReadWriteCloser, ok bool) {
	freeConsole()
	if procAllocConsole.Find() != nil {
		return nil, nil, false
	}
	if r, _, _ := procAllocConsole.Call(); r == 0 {
		return nil, nil, false
	}
	setConsoleTitle("RosmarOps")
	inF, err1 := consoleHandle("CONIN$")
	outF, err2 := consoleHandle("CONOUT$")
	if err1 != nil || err2 != nil {
		if inF != nil {
			_ = inF.Close()
		}
		if outF != nil {
			_ = outF.Close()
		}
		freeConsole()
		return nil, nil, false
	}
	return inF, outF, true
}

// consoleHandle opens the console's input or output buffer.
// https://learn.microsoft.com/windows/console/console-handles
func consoleHandle(name string) (*os.File, error) {
	p, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	h, err := syscall.CreateFile(p, syscall.GENERIC_READ|syscall.GENERIC_WRITE,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(h), name), nil
}

// freeQuestionConsole closes the console a question opened.
func freeQuestionConsole() { freeConsole() }
