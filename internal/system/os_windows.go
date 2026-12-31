package system

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func hardlink(fs.FileInfo) (Inode, bool) { return Inode{}, false }

// LinkCount is how many names a file has. Copies made with hard links share their space.
func LinkCount(path string) uint32 {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	var info windows.ByHandleFileInformation
	if windows.GetFileInformationByHandle(windows.Handle(f.Fd()), &info) != nil {
		return 1
	}
	return info.NumberOfLinks
}

func DiskSize(fi fs.FileInfo) int64 { return fi.Size() }

// CloudOnly reports OneDrive-style placeholders: they use no local space and
// reading them would trigger a download.
func CloudOnly(fi fs.FileInfo) bool {
	d, ok := fi.Sys().(*syscall.Win32FileAttributeData)
	return ok && d.FileAttributes&(windows.FILE_ATTRIBUTE_OFFLINE|windows.FILE_ATTRIBUTE_RECALL_ON_DATA_ACCESS|windows.FILE_ATTRIBUTE_RECALL_ON_OPEN) != 0
}

func Created(fi fs.FileInfo) time.Time {
	if d, ok := fi.Sys().(*syscall.Win32FileAttributeData); ok {
		if t := time.Unix(0, d.CreationTime.Nanoseconds()); t.Year() > 1990 {
			return t
		}
	}
	return fi.ModTime()
}

// Drives lists fixed local drives, for example C:\ and D:\.
func Drives() []string {
	var out []string
	mask, _ := windows.GetLogicalDrives()
	for i := 0; i < 26; i++ {
		if mask&(1<<i) == 0 {
			continue
		}
		root := string(rune('A'+i)) + `:\`
		p, _ := windows.UTF16PtrFromString(root)
		if windows.GetDriveType(p) == windows.DRIVE_FIXED {
			out = append(out, root)
		}
	}
	return out
}

func DiskSpace(path string) (free, all uint64) {
	p, err := windows.UTF16PtrFromString(path)
	if err == nil {
		windows.GetDiskFreeSpaceEx(p, nil, &all, &free)
	}
	return
}

func DataDir() string { return filepath.Join(os.Getenv("LOCALAPPDATA"), "PC-Akinator") }

type shFileOp struct {
	hwnd      uintptr
	fn        uint32
	from, to  *uint16
	flags     uint16
	aborted   int32
	mappings  uintptr
	progTitle *uint16
}

var (
	shell32   = windows.NewLazySystemDLL("shell32.dll")
	shFileOpW = shell32.NewProc("SHFileOperationW")
)

// Trash moves a path to the Recycle Bin. FOF_WANTNUKEWARNING makes Windows ask
// first when something is too big for the bin and would be erased instead.
func Trash(path string) error {
	from, err := windows.UTF16FromString(path)
	if err != nil {
		return err
	}
	from = append(from, 0) // the list ends with a second NUL
	const foDelete, allowUndo, noConfirm, noErrUI, silent, nukeWarn = 3, 0x40, 0x10, 0x400, 0x4, 0x4000
	op := shFileOp{fn: foDelete, from: &from[0], flags: allowUndo | noConfirm | noErrUI | silent | nukeWarn}
	r, _, _ := shFileOpW.Call(uintptr(unsafe.Pointer(&op)))
	if op.aborted != 0 {
		return errors.New("cancelled in the Windows prompt; nothing more was removed")
	}
	if r != 0 {
		return errors.New("Windows could not move this to the Recycle Bin. A program may be using it, or its paths are too long. Close the program, or use permanent delete")
	}
	if _, err := os.Lstat(path); err == nil {
		return errors.New("some files are still in place, probably because a program is using them")
	}
	return nil
}

// Reveal opens a folder in File Explorer, or shows a file selected in its folder.
func Reveal(path string) error {
	line := `explorer.exe "` + strings.ReplaceAll(path, `"`, "") + `"`
	if fi, err := os.Stat(path); err != nil || !fi.IsDir() {
		line = `explorer.exe /select,"` + strings.ReplaceAll(path, `"`, "") + `"`
	}
	dir, err := windows.GetSystemWindowsDirectory()
	if err != nil {
		return err
	}
	c := exec.Command(filepath.Join(dir, "explorer.exe"))
	c.SysProcAttr = &syscall.SysProcAttr{CmdLine: line}
	return c.Start()
}

func Quiet(c *exec.Cmd) *exec.Cmd {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	return c
}

// lockTaken locks the file, or reports that another copy of the app holds it.
func lockTaken(f *os.File) bool {
	err := windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, new(windows.Overlapped))
	return errors.Is(err, windows.ERROR_LOCK_VIOLATION) || errors.Is(err, windows.ERROR_IO_PENDING)
}

var (
	user32        = windows.NewLazySystemDLL("user32.dll")
	findWindow    = user32.NewProc("FindWindowW")
	isIconic      = user32.NewProc("IsIconic")
	showWindowCmd = user32.NewProc("ShowWindow")
	setForeground = user32.NewProc("SetForegroundWindow")
)

// raiseWindow brings the window of the copy that is already open to the front.
func raiseWindow() bool {
	class, _ := windows.UTF16PtrFromString("webview")
	title, _ := windows.UTF16PtrFromString("PC Akinator")
	w, _, _ := findWindow.Call(uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(title)))
	if w == 0 {
		return false
	}
	if min, _, _ := isIconic.Call(w); min != 0 {
		showWindowCmd.Call(w, windows.SW_RESTORE)
	}
	setForeground.Call(w)
	return true
}

func tellBusy() {
	say("PC Akinator is already open, but its window did not answer. Close it, wait a minute and try again.", windows.MB_OK|windows.MB_ICONINFORMATION)
}
