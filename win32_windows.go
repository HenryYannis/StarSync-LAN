//go:build windows

package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

var appVersion = "v1.1.4"

var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	user32   = syscall.NewLazyDLL("user32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	advapi32 = syscall.NewLazyDLL("advapi32.dll")
	ole32    = syscall.NewLazyDLL("ole32.dll")

	procCreateMutexW           = kernel32.NewProc("CreateMutexW")
	procGetModuleHandleW       = kernel32.NewProc("GetModuleHandleW")
	procRegisterClassExW       = user32.NewProc("RegisterClassExW")
	procCreateWindowExW        = user32.NewProc("CreateWindowExW")
	procDefWindowProcW         = user32.NewProc("DefWindowProcW")
	procGetMessageW            = user32.NewProc("GetMessageW")
	procTranslateMessage       = user32.NewProc("TranslateMessage")
	procDispatchMessageW       = user32.NewProc("DispatchMessageW")
	procPostQuitMessage        = user32.NewProc("PostQuitMessage")
	procCreatePopupMenu        = user32.NewProc("CreatePopupMenu")
	procAppendMenuW            = user32.NewProc("AppendMenuW")
	procTrackPopupMenu         = user32.NewProc("TrackPopupMenu")
	procSetForegroundWindow    = user32.NewProc("SetForegroundWindow")
	procGetCursorPos           = user32.NewProc("GetCursorPos")
	procDestroyMenu            = user32.NewProc("DestroyMenu")
	procLoadImageW             = user32.NewProc("LoadImageW")
	procPostMessageW           = user32.NewProc("PostMessageW")
	procMessageBoxW            = user32.NewProc("MessageBoxW")
	procGetSystemMetrics       = user32.NewProc("GetSystemMetrics")
	procEnumWindows            = user32.NewProc("EnumWindows")
	procGetWindowTextW         = user32.NewProc("GetWindowTextW")
	procGetClassNameW          = user32.NewProc("GetClassNameW")
	procIsWindowVisible        = user32.NewProc("IsWindowVisible")
	procSetWindowPos           = user32.NewProc("SetWindowPos")
	procShowWindow             = user32.NewProc("ShowWindow")
	procRegisterWindowMessageW = user32.NewProc("RegisterWindowMessageW")

	procShellNotifyIconW    = shell32.NewProc("Shell_NotifyIconW")
	procShellExecuteW       = shell32.NewProc("ShellExecuteW")
	procSHBrowseForFolderW  = shell32.NewProc("SHBrowseForFolderW")
	procSHGetPathFromIDListW = shell32.NewProc("SHGetPathFromIDListW")

	procCoInitializeEx = ole32.NewProc("CoInitializeEx")
	procCoUninitialize = ole32.NewProc("CoUninitialize")
	procCoTaskMemFree  = ole32.NewProc("CoTaskMemFree")

	procRegOpenKeyExW    = advapi32.NewProc("RegOpenKeyExW")
	procRegSetValueExW   = advapi32.NewProc("RegSetValueExW")
	procRegDeleteValueW  = advapi32.NewProc("RegDeleteValueW")
	procRegQueryValueExW = advapi32.NewProc("RegQueryValueExW")
	procRegCloseKey      = advapi32.NewProc("RegCloseKey")
)

var (
	procCreateJobObjectW         = kernel32.NewProc("CreateJobObjectW")
	procSetInformationJobObject   = kernel32.NewProc("SetInformationJobObject")
	procAssignProcessToJobObject = kernel32.NewProc("AssignProcessToJobObject")
	procOpenProcess              = kernel32.NewProc("OpenProcess")
	procCloseHandle              = kernel32.NewProc("CloseHandle")
)

const (
	errorAlreadyExists = 183

	wmDestroy         = 0x0002
	wmClose           = 0x0010
	wmQueryEndSession = 0x0011
	wmEndSession      = 0x0016
	wmCommand         = 0x0111
	wmUser            = 0x0400
	wmTrayCallback    = wmUser + 1
	wmLButtonDblClk   = 0x0203
	wmRButtonUp       = 0x0205

	nimAdd    = 0x00000000
	nimModify = 0x00000001
	nimDelete = 0x00000002

	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004

	imageIcon       = 1
	lrLoadFromFile  = 0x00000010
	lrDefaultSize   = 0x00000040
	mfString        = 0x00000000
	mfChecked       = 0x00000008
	mfSeparator     = 0x00000800
	tpmRightButton  = 0x0002
	tpmBottomAlign  = 0x0020
	swShowNormal    = 1
	createNoWindow  = 0x08000000

	hkeyCurrentUser = uintptr(0x80000001)
	keyRead         = 0x20019
	keySetValue     = 0x0002
	regSZ           = 1
	regExpandSZ     = 2

	cmdOpenUI      = 1001
	cmdAutoStart   = 1002
	cmdExit        = 1003
	cmdTutorial    = 1004
	cmdCheckUpdate = 1005
	cmdRestart     = 1006

	defaultTrayTip    = "StarSync-LAN (双击打开管理界面)"
	restartingTrayTip = "StarSync-LAN (正在重启...)"

	tutorialURL   = "https://xbkjz.cn/posts/2026/12-07-starsync-lan-tutorial/"
	downloadMirror = "https://files.xbkjz.cn/apps/starsync-lan/"
	githubLatestAPI = "https://api.github.com/repos/HenryYannis/StarSync-LAN/releases/latest"
)

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type point struct {
	x int32
	y int32
}

type msg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
}

type notifyIconDataW struct {
	cbSize           uint32
	hWnd             uintptr
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            uintptr
	szTip            [128]uint16
	dwState          uint32
	dwStateMask      uint32
	szInfo           [256]uint16
	uVersion         uint32
	szInfoTitle      [64]uint16
	dwInfoFlags      uint32
}

func acquireSingleInstance(name string) (uintptr, bool) {
	p, _ := syscall.UTF16PtrFromString(name)
	h, _, err := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(p)))
	if h == 0 {
		return 0, false
	}
	if errno, ok := err.(syscall.Errno); ok && errno == errorAlreadyExists {
		return h, false
	}
	return h, true
}

func showMessageBox(title, text string) {
	t, _ := syscall.UTF16PtrFromString(title)
	m, _ := syscall.UTF16PtrFromString(text)
	procMessageBoxW.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), 0x10)
}

func showInfoBox(title, text string) {
	t, _ := syscall.UTF16PtrFromString(title)
	m, _ := syscall.UTF16PtrFromString(text)
	procMessageBoxW.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), 0x40)
}

func askYesNo(title, text string) bool {
	const idYes = 6
	t, _ := syscall.UTF16PtrFromString(title)
	m, _ := syscall.UTF16PtrFromString(text)
	ret, _, _ := procMessageBoxW.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), 0x44)
	return ret == idYes
}

var updateChecking int32

func checkForUpdates() {
	if !atomic.CompareAndSwapInt32(&updateChecking, 0, 1) {
		return
	}
	defer atomic.StoreInt32(&updateChecking, 0)

	client := &http.Client{Timeout: 5 * time.Second}
	req, err := http.NewRequest("GET", githubLatestAPI, nil)
	if err != nil {
		return
	}
	req.Header.Set("User-Agent", "StarSync-LAN/"+appVersion)

	resp, err := client.Do(req)
	if err != nil {
		if askYesNo("检查更新", "暂时无法连接 GitHub 检查最新版本。\n\n是否直接打开国内镜像下载页查看？") {
			openExternalURL(downloadMirror)
		}
		return
	}
	defer resp.Body.Close()

	var release struct {
		TagName string `json:"tag_name"`
	}
	if resp.StatusCode != 200 || json.NewDecoder(resp.Body).Decode(&release) != nil || release.TagName == "" {
		if askYesNo("检查更新", "暂时无法获取 GitHub 最新发布信息。\n\n是否直接打开国内镜像下载页查看？") {
			openExternalURL(downloadMirror)
		}
		return
	}

	if isNewerVersion(release.TagName, appVersion) {
		msg := fmt.Sprintf("发现新版本 %s（当前版本 %s）。\n\n是否前往国内镜像页面下载更新？", release.TagName, appVersion)
		if askYesNo("发现新版本", msg) {
			openExternalURL(downloadMirror)
		}
		return
	}

	showInfoBox("检查更新", fmt.Sprintf("当前已是最新版本 (%s)。", appVersion))
}

func isNewerVersion(latest, current string) bool {
	parse := func(v string) [3]int {
		v = strings.TrimPrefix(strings.TrimSpace(v), "v")
		parts := strings.Split(v, ".")
		var res [3]int
		for i := 0; i < 3 && i < len(parts); i++ {
			numStr := strings.SplitN(parts[i], "-", 2)[0]
			n, _ := strconv.Atoi(numStr)
			res[i] = n
		}
		return res
	}
	l := parse(latest)
	c := parse(current)
	for i := 0; i < 3; i++ {
		if l[i] != c[i] {
			return l[i] > c[i]
		}
	}
	return false
}

type browseInfoW struct {
	hwndOwner      uintptr
	pidlRoot       uintptr
	pszDisplayName *uint16
	lpszTitle      *uint16
	ulFlags        uint32
	lpfn           uintptr
	lParam         uintptr
	iImage         int32
}

func pickFolder(title string) (string, bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	const coinitApartmentThreaded = 0x2
	const bifReturnOnlyFSDirs = 0x00000001
	const bifNewDialogStyle = 0x00000040

	hr, _, _ := procCoInitializeEx.Call(0, coinitApartmentThreaded)
	if hr == 0 || hr == 1 {
		defer procCoUninitialize.Call()
	}

	titlePtr, _ := syscall.UTF16PtrFromString(title)
	var displayBuf [260]uint16
	bi := browseInfoW{
		pszDisplayName: &displayBuf[0],
		lpszTitle:      titlePtr,
		ulFlags:        bifReturnOnlyFSDirs | bifNewDialogStyle,
	}

	pidl, _, _ := procSHBrowseForFolderW.Call(uintptr(unsafe.Pointer(&bi)))
	if pidl == 0 {
		return "", false
	}
	defer procCoTaskMemFree.Call(pidl)

	var pathBuf [260]uint16
	ok, _, _ := procSHGetPathFromIDListW.Call(pidl, uintptr(unsafe.Pointer(&pathBuf[0])))
	if ok == 0 {
		return "", false
	}
	return syscall.UTF16ToString(pathBuf[:]), true
}

func openExternalURL(url string) {
	verb, _ := syscall.UTF16PtrFromString("open")
	target, _ := syscall.UTF16PtrFromString(url)
	procShellExecuteW.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(target)), 0, 0, swShowNormal)
}

func openURL(url string, waitCenter bool) {
	if browser := findAppModeBrowser(); browser != "" {
		w, h, x, y := centeredWindowRect()
		if existing := findWebUIWindows(); len(existing) > 0 {
			positionWebUIWindow(existing[0], w, h, x, y)
			return
		}
		cmd := exec.Command(
			browser,
			"--app="+url,
			fmt.Sprintf("--window-size=%d,%d", w, h),
			fmt.Sprintf("--window-position=%d,%d", x, y),
		)
		if err := cmd.Start(); err == nil {
			if waitCenter {
				enforceCenteredWindow(w, h, x, y)
			} else {
				go enforceCenteredWindow(w, h, x, y)
			}
			return
		}
	}
	verb, _ := syscall.UTF16PtrFromString("open")
	target, _ := syscall.UTF16PtrFromString(url)
	procShellExecuteW.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(target)), 0, 0, swShowNormal)
}

func enforceCenteredWindow(w, h, x, y int) {
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if wins := findWebUIWindows(); len(wins) > 0 {
			positionWebUIWindow(wins[0], w, h, x, y)
			return
		}
		time.Sleep(80 * time.Millisecond)
	}
}

func positionWebUIWindow(hwnd uintptr, w, h, x, y int) {
	const swRestore = 9
	const swpNoZOrder = 0x0004
	const swpShowWindow = 0x0040
	procShowWindow.Call(hwnd, swRestore)
	procSetWindowPos.Call(hwnd, 0, uintptr(x), uintptr(y), uintptr(w), uintptr(h), swpNoZOrder|swpShowWindow)
	procSetForegroundWindow.Call(hwnd)
}

func centeredWindowRect() (w, h, x, y int) {
	sw, _, _ := procGetSystemMetrics.Call(0) // SM_CXSCREEN
	sh, _, _ := procGetSystemMetrics.Call(1) // SM_CYSCREEN
	screenW := int(sw)
	screenH := int(sh)
	if screenW <= 0 || screenH <= 0 {
		return 1536, 864, 120, 60
	}

	w = screenW * 90 / 100
	if w < 1024 {
		w = 1024
	}
	if w > 1728 {
		w = 1728
	}
	if w > screenW-40 {
		w = screenW - 40
	}
	h = w * 9 / 16
	if h > screenH-80 {
		h = screenH - 80
		w = h * 16 / 9
	}
	x = (screenW - w) / 2
	y = (screenH - h) / 2
	return w, h, x, y
}

func closeWebUIWindow() {
	for _, hwnd := range findWebUIWindows() {
		procPostMessageW.Call(hwnd, wmClose, 0, 0)
	}
}

var enumWebUIWindowsCallback = syscall.NewCallback(func(hwnd uintptr, lParam uintptr) uintptr {
	visible, _, _ := procIsWindowVisible.Call(hwnd)
	if visible == 0 {
		return 1
	}

	var classBuf [64]uint16
	nClass, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&classBuf[0])), uintptr(len(classBuf)))
	if nClass == 0 || syscall.UTF16ToString(classBuf[:nClass]) != "Chrome_WidgetWin_1" {
		return 1
	}

	var titleBuf [256]uint16
	nTitle, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&titleBuf[0])), uintptr(len(titleBuf)))
	if nTitle == 0 {
		return 1
	}
	title := syscall.UTF16ToString(titleBuf[:nTitle])
	if strings.HasSuffix(title, "| Syncthing") || title == "Syncthing" || title == "127.0.0.1:8384" {
		foundPtr := (*[]uintptr)(unsafe.Pointer(lParam))
		*foundPtr = append(*foundPtr, hwnd)
	}
	return 1
})

func findWebUIWindows() []uintptr {
	var found []uintptr
	procEnumWindows.Call(enumWebUIWindowsCallback, uintptr(unsafe.Pointer(&found)))
	runtime.KeepAlive(&found)
	return found
}

func findAppModeBrowser() string {
	candidates := []string{
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("LocalAppData"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(os.Getenv("LocalAppData"), "Google", "Chrome", "Application", "chrome.exe"),
	}
	for _, p := range candidates {
		if p != "" {
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
	}
	for _, name := range []string{"msedge.exe", "chrome.exe"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	return ""
}

const runSubKey = `Software\Microsoft\Windows\CurrentVersion\Run`
const appRegName = "StarSyncLAN"

// Job Object support: ensure child processes (syncthing.exe) are terminated
// by the kernel when this process exits for ANY reason (crash, force-kill),
// so they never become orphans holding port 8384.
const (
	jobObjectExtendedLimitInformationClass = 9
	jobObjectLimitKillOnJobClose           = 0x00002000
)

type jobObjectBasicLimitInformation struct {
	PerProcessUserTimeLimit int64
	PerJobUserTimeLimit     int64
	LimitFlags              uint32
	MinimumWorkingSetSize   uintptr
	MaximumWorkingSetSize   uintptr
	ActiveProcessLimit      uint32
	Affinity                uintptr
	PriorityClass           uint32
	SchedulingClass         uint32
}

type ioCounters struct {
	ReadOperationCount  uint64
	WriteOperationCount uint64
	OtherOperationCount uint64
	ReadTransferCount   uint64
	WriteTransferCount  uint64
	OtherTransferCount  uint64
}

type jobObjectExtendedLimitInformation struct {
	BasicLimitInformation jobObjectBasicLimitInformation
	basicPad              jobObjectBasicTailPad
	IoInfo                ioCounters
	ProcessMemoryLimit    uintptr
	JobMemoryLimit        uintptr
	PeakProcessMemoryUsed uintptr
	PeakJobMemoryUsed     uintptr
}

// newKillOnCloseJob creates a Job Object configured to terminate all its
// processes when the last handle to it is closed. Returns 0 on failure.
// The caller must keep the handle open for as long as the child should live.
func newKillOnCloseJob() uintptr {
	hJob, _, _ := procCreateJobObjectW.Call(0, 0)
	if hJob == 0 {
		return 0
	}
	var info jobObjectExtendedLimitInformation
	info.BasicLimitInformation.LimitFlags = jobObjectLimitKillOnJobClose
	r, _, _ := procSetInformationJobObject.Call(
		hJob,
		jobObjectExtendedLimitInformationClass,
		uintptr(unsafe.Pointer(&info)),
		unsafe.Sizeof(info),
	)
	if r == 0 {
		procCloseHandle.Call(hJob) // no processes assigned yet: closing is a no-op
		return 0
	}
	return hJob
}

// Access rights required by AssignProcessToJobObject.
const (
	processSetQuota  = 0x0100
	processTerminate = 0x0001
)

// assignProcessToJob adds a child process to the job (best effort: on old
// Windows versions it may fail if the process is already in another job).
func assignProcessToJob(hJob uintptr, cmd *exec.Cmd) {
	if hJob == 0 || cmd == nil || cmd.Process == nil {
		return
	}
	// os.Process.Handle is unexported, so open our own handle from the PID
	hProcess, _, _ := procOpenProcess.Call(processSetQuota|processTerminate, 0, uintptr(cmd.Process.Pid))
	if hProcess == 0 {
		return
	}
	defer procCloseHandle.Call(hProcess)
	procAssignProcessToJobObject.Call(hJob, hProcess)
}

func closeJobHandle(hJob uintptr) {
	if hJob != 0 {
		procCloseHandle.Call(hJob)
	}
}

func expectedAutoStartValue(exePath string) string {
	return `"` + exePath + `" --autostart`
}

func getAutoStartValue() string {
	subKey, _ := syscall.UTF16PtrFromString(runSubKey)
	valName, _ := syscall.UTF16PtrFromString(appRegName)
	var hKey uintptr
	r, _, _ := procRegOpenKeyExW.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(subKey)), 0, keyRead, uintptr(unsafe.Pointer(&hKey)))
	if r != 0 {
		return ""
	}
	defer procRegCloseKey.Call(hKey)

	var dataType uint32
	var byteLen uint32
	r, _, _ = procRegQueryValueExW.Call(hKey, uintptr(unsafe.Pointer(valName)), 0, uintptr(unsafe.Pointer(&dataType)), 0, uintptr(unsafe.Pointer(&byteLen)))
	if r != 0 || byteLen == 0 || (dataType != regSZ && dataType != regExpandSZ) {
		return ""
	}
	buf := make([]uint16, (byteLen+1)/2)
	r, _, _ = procRegQueryValueExW.Call(hKey, uintptr(unsafe.Pointer(valName)), 0, uintptr(unsafe.Pointer(&dataType)), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&byteLen)))
	if r != 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

func isAutoStartEnabled() bool {
	return strings.TrimSpace(getAutoStartValue()) != ""
}

func setAutoStart(enable bool, exePath string) error {
	subKey, _ := syscall.UTF16PtrFromString(runSubKey)
	valName, _ := syscall.UTF16PtrFromString(appRegName)
	var hKey uintptr
	r, _, _ := procRegOpenKeyExW.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(subKey)), 0, keySetValue, uintptr(unsafe.Pointer(&hKey)))
	if r != 0 {
		return syscall.Errno(r)
	}
	defer procRegCloseKey.Call(hKey)

	if !enable {
		r, _, _ = procRegDeleteValueW.Call(hKey, uintptr(unsafe.Pointer(valName)))
		if r != 0 && r != 2 { // 2 = ERROR_FILE_NOT_FOUND
			return syscall.Errno(r)
		}
		return nil
	}

	quoted := expectedAutoStartValue(exePath)
	u16, _ := syscall.UTF16FromString(quoted)
	byteLen := uint32(len(u16) * 2)
	r, _, _ = procRegSetValueExW.Call(
		hKey,
		uintptr(unsafe.Pointer(valName)),
		0,
		regSZ,
		uintptr(unsafe.Pointer(&u16[0])),
		uintptr(byteLen),
	)
	if r != 0 {
		return syscall.Errno(r)
	}
	return nil
}

func noAutoStartMarkerPath(dataDir string) string {
	return filepath.Join(dataDir, ".no-autostart")
}

// syncAutoStartPreference keeps the Run registry path up to date if the
// portable folder was moved, and enables auto-start by default unless the
// user explicitly unchecked it in the tray menu.
func syncAutoStartPreference(exePath, dataDir string) {
	current := getAutoStartValue()
	expected := expectedAutoStartValue(exePath)
	marker := noAutoStartMarkerPath(dataDir)

	if strings.TrimSpace(current) != "" {
		if !strings.EqualFold(current, expected) {
			_ = setAutoStart(true, exePath)
		}
		return
	}

	if _, err := os.Stat(marker); os.IsNotExist(err) {
		_ = setAutoStart(true, exePath)
	}
}

type trayApp struct {
	hwnd              uintptr
	icon              uintptr
	exePath           string
	noAutoStartMarker string
	onOpenUI          func()
	onRestart         func(setTip func(string))
	onExit            func()
	exitOnce          sync.Once
	closed            int32
}

func (a *trayApp) shutdown() {
	a.exitOnce.Do(func() {
		atomic.StoreInt32(&a.closed, 1)
		a.removeTrayIcon()
		if a.onExit != nil {
			a.onExit()
		}
	})
}

func runTray(iconPath, exePath, noAutoStartMarker string, onOpenUI func(), onRestart func(setTip func(string)), onExit func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	app := &trayApp{
		exePath:           exePath,
		noAutoStartMarker: noAutoStartMarker,
		onOpenUI:          onOpenUI,
		onRestart:         onRestart,
		onExit:            onExit,
	}

	hInst, _, _ := procGetModuleHandleW.Call(0)
	className, _ := syscall.UTF16PtrFromString("StarSyncTrayClass")
	iconPathPtr, _ := syscall.UTF16PtrFromString(iconPath)
	app.icon, _, _ = procLoadImageW.Call(0, uintptr(unsafe.Pointer(iconPathPtr)), imageIcon, 0, 0, lrLoadFromFile|lrDefaultSize)

	taskbarMsgName, _ := syscall.UTF16PtrFromString("TaskbarCreated")
	wmTaskbarCreated, _, _ := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(taskbarMsgName)))

	wndProc := syscall.NewCallback(func(hwnd uintptr, uMsg uint32, wParam, lParam uintptr) uintptr {
		if wmTaskbarCreated != 0 && uintptr(uMsg) == wmTaskbarCreated {
			app.addTrayIcon(defaultTrayTip)
			return 0
		}
		switch uMsg {
		case wmTrayCallback:
			switch uint32(lParam) {
			case wmLButtonDblClk:
				if app.onOpenUI != nil {
					app.onOpenUI()
				}
			case wmRButtonUp:
				app.showContextMenu(hwnd)
			}
			return 0
		case wmCommand:
			switch int(wParam & 0xFFFF) {
			case cmdOpenUI:
				if app.onOpenUI != nil {
					app.onOpenUI()
				}
			case cmdAutoStart:
				enable := !isAutoStartEnabled()
				if setAutoStart(enable, app.exePath) == nil {
					if enable {
						_ = os.Remove(app.noAutoStartMarker)
					} else {
						_ = os.WriteFile(app.noAutoStartMarker, []byte("disabled\n"), 0644)
					}
				}
			case cmdTutorial:
				openExternalURL(tutorialURL)
			case cmdCheckUpdate:
				go checkForUpdates()
			case cmdRestart:
				if app.onRestart != nil {
					go app.onRestart(app.setTrayTip)
				}
			case cmdExit:
				app.shutdown()
				procPostQuitMessage.Call(0)
			}
			return 0
		case wmQueryEndSession:
			return 1
		case wmEndSession:
			if wParam != 0 {
				app.shutdown()
			}
			return 0
		case wmDestroy:
			app.shutdown()
			procPostQuitMessage.Call(0)
			return 0
		}
		ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(uMsg), wParam, lParam)
		return ret
	})

	wc := wndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		lpfnWndProc:   wndProc,
		hInstance:     hInst,
		lpszClassName: className,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	hwnd, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(className)),
		0, 0, 0, 0, 0,
		0, 0, hInst, 0,
	)
	app.hwnd = hwnd
	app.addTrayIcon(defaultTrayTip)

	var m msg
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func (a *trayApp) addTrayIcon(tip string) {
	var nid notifyIconDataW
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = a.hwnd
	nid.uID = 1
	nid.uFlags = nifMessage | nifIcon | nifTip
	nid.uCallbackMessage = wmTrayCallback
	nid.hIcon = a.icon
	u16, _ := syscall.UTF16FromString(tip)
	copy(nid.szTip[:], u16)
	procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))
}

func (a *trayApp) setTrayTip(tip string) {
	if atomic.LoadInt32(&a.closed) != 0 || a.hwnd == 0 {
		return
	}
	var nid notifyIconDataW
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = a.hwnd
	nid.uID = 1
	nid.uFlags = nifTip
	u16, _ := syscall.UTF16FromString(tip)
	copy(nid.szTip[:], u16)
	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
}

func (a *trayApp) removeTrayIcon() {
	var nid notifyIconDataW
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = a.hwnd
	nid.uID = 1
	procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
}

func (a *trayApp) showContextMenu(hwnd uintptr) {
	hMenu, _, _ := procCreatePopupMenu.Call()
	if hMenu == 0 {
		return
	}
	defer procDestroyMenu.Call(hMenu)

	openText, _ := syscall.UTF16PtrFromString("打开管理界面 (127.0.0.1:8384)")
	autoText, _ := syscall.UTF16PtrFromString("开机自启动")
	tutText, _ := syscall.UTF16PtrFromString("使用教程")
	updText, _ := syscall.UTF16PtrFromString(fmt.Sprintf("检查更新 (%s)", appVersion))
	restartText, _ := syscall.UTF16PtrFromString("重启 StarSync")
	exitText, _ := syscall.UTF16PtrFromString("退出 StarSync")

	procAppendMenuW.Call(hMenu, mfString, cmdOpenUI, uintptr(unsafe.Pointer(openText)))
	autoFlags := uintptr(mfString)
	if isAutoStartEnabled() {
		autoFlags |= mfChecked
	}
	procAppendMenuW.Call(hMenu, autoFlags, cmdAutoStart, uintptr(unsafe.Pointer(autoText)))
	procAppendMenuW.Call(hMenu, mfString, cmdTutorial, uintptr(unsafe.Pointer(tutText)))
	procAppendMenuW.Call(hMenu, mfString, cmdCheckUpdate, uintptr(unsafe.Pointer(updText)))
	procAppendMenuW.Call(hMenu, mfSeparator, 0, 0)
	procAppendMenuW.Call(hMenu, mfString, cmdRestart, uintptr(unsafe.Pointer(restartText)))
	procAppendMenuW.Call(hMenu, mfString, cmdExit, uintptr(unsafe.Pointer(exitText)))

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForegroundWindow.Call(hwnd)
	procTrackPopupMenu.Call(hMenu, tpmRightButton|tpmBottomAlign, uintptr(pt.x), uintptr(pt.y), 0, hwnd, 0)
	procPostMessageW.Call(hwnd, 0, 0, 0)
}
