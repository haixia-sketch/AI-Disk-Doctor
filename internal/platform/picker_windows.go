package platform

import (
	"fmt"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

// These are the COM interfaces used by the Windows common item dialog.
// The slot offsets include inherited methods from IUnknown and IModalWindow.
type fileDialog struct {
	vt *struct {
		queryInterface, addRef, release, show uintptr
		_                                     [5]uintptr
		setOptions, getOptions                uintptr
		_                                     [6]uintptr
		setTitle                              uintptr
		_                                     [2]uintptr
		getResult                             uintptr
	}
}

type shellItem struct {
	vt *struct {
		queryInterface, addRef, release, bindToHandler, getParent, getDisplayName uintptr
	}
}

var (
	clsidFileOpenDialog = syscall.GUID{Data1: 0xdc1c5a9c, Data2: 0xe88a, Data3: 0x4dde,
		Data4: [8]byte{0xa5, 0xa1, 0x60, 0xf8, 0x2a, 0x20, 0xae, 0xf7}}
	iidFileOpenDialog = syscall.GUID{Data1: 0xd57c7288, Data2: 0xd4ad, Data3: 0x4768,
		Data4: [8]byte{0xbe, 0x02, 0x9d, 0x96, 0x95, 0x32, 0xd9, 0x60}}
)

func systemDirectory() (string, error) {
	var buf [syscall.MAX_PATH]uint16
	n, _, err := kernel.NewProc("GetSystemDirectoryW").Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 || n >= uintptr(len(buf)) {
		return "", fmt.Errorf("GetSystemDirectoryW: %w", err)
	}
	return syscall.UTF16ToString(buf[:n]), nil
}

func comError(method string, hr uintptr) error {
	return fmt.Errorf("folder picker %s: HRESULT 0x%08x", method, uint32(hr))
}

// Pick shows a native, single-folder dialog. Cancel returns ("", nil).
func Pick() (string, error) {
	system, err := systemDirectory()
	if err != nil {
		return "", err
	}
	ole, err := syscall.LoadDLL(filepath.Join(system, "ole32.dll"))
	if err != nil {
		return "", err
	}
	defer ole.Release()
	user, err := syscall.LoadDLL(filepath.Join(system, "user32.dll"))
	if err != nil {
		return "", err
	}
	defer user.Release()

	// COM's single-threaded apartment and the window both belong to this thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := ole.MustFindProc("CoInitializeEx").Call(0, 2) // COINIT_APARTMENTTHREADED
	if int32(hr) < 0 {
		return "", comError("CoInitializeEx", hr)
	}
	defer ole.MustFindProc("CoUninitialize").Call()
	var dlg *fileDialog
	hr, _, _ = ole.MustFindProc("CoCreateInstance").Call(
		uintptr(unsafe.Pointer(&clsidFileOpenDialog)), 0, 1, // CLSCTX_INPROC_SERVER
		uintptr(unsafe.Pointer(&iidFileOpenDialog)), uintptr(unsafe.Pointer(&dlg)))
	if int32(hr) < 0 {
		return "", comError("CoCreateInstance", hr)
	}
	defer syscall.SyscallN(dlg.vt.release, uintptr(unsafe.Pointer(dlg)))

	const (
		noChangeDir        = 0x8
		pickFolders        = 0x20
		forceFileSystem    = 0x40
		pathMustExist      = 0x800
		noDereferenceLinks = 0x100000
		dontAddToRecent    = 0x2000000
	)
	var flags uint32
	hr, _, _ = syscall.SyscallN(dlg.vt.getOptions, uintptr(unsafe.Pointer(dlg)), uintptr(unsafe.Pointer(&flags)))
	if int32(hr) < 0 {
		return "", comError("GetOptions", hr)
	}
	flags |= noChangeDir | pickFolders | forceFileSystem | pathMustExist | noDereferenceLinks | dontAddToRecent
	hr, _, _ = syscall.SyscallN(dlg.vt.setOptions, uintptr(unsafe.Pointer(dlg)), uintptr(flags))
	if int32(hr) < 0 {
		return "", comError("SetOptions", hr)
	}
	title, _ := syscall.UTF16PtrFromString("AI Disk Doctor")
	hr, _, _ = syscall.SyscallN(dlg.vt.setTitle, uintptr(unsafe.Pointer(dlg)), uintptr(unsafe.Pointer(title)))
	if int32(hr) < 0 {
		return "", comError("SetTitle", hr)
	}

	// Use a hidden topmost owner for the modal dialog, leaving browser
	// windows in other processes independent and interactive.
	const topmostToolWindow, popup = 0x88, 0x80000000
	class, _ := syscall.UTF16PtrFromString("STATIC")
	owner, _, err := user.MustFindProc("CreateWindowExW").Call(topmostToolWindow,
		uintptr(unsafe.Pointer(class)), 0, popup, 0, 0, 1, 1, 0, 0, 0, 0)
	if owner == 0 {
		return "", fmt.Errorf("create dialog owner: %w", err)
	}
	defer user.MustFindProc("DestroyWindow").Call(owner)
	hr, _, _ = syscall.SyscallN(dlg.vt.show, uintptr(unsafe.Pointer(dlg)), owner)
	if uint32(hr) == 0x800704c7 { // HRESULT_FROM_WIN32(ERROR_CANCELLED)
		return "", nil
	}
	if int32(hr) < 0 {
		return "", comError("Show", hr)
	}

	var item *shellItem
	hr, _, _ = syscall.SyscallN(dlg.vt.getResult, uintptr(unsafe.Pointer(dlg)), uintptr(unsafe.Pointer(&item)))
	if int32(hr) < 0 {
		return "", comError("GetResult", hr)
	}
	defer syscall.SyscallN(item.vt.release, uintptr(unsafe.Pointer(item)))
	var path *uint16
	const fileSystemPath = 0x80058000 // SIGDN_FILESYSPATH
	hr, _, _ = syscall.SyscallN(item.vt.getDisplayName, uintptr(unsafe.Pointer(item)), fileSystemPath, uintptr(unsafe.Pointer(&path)))
	if int32(hr) < 0 {
		return "", comError("GetDisplayName", hr)
	}
	defer ole.MustFindProc("CoTaskMemFree").Call(uintptr(unsafe.Pointer(path)))
	n, _, _ := kernel.NewProc("lstrlenW").Call(uintptr(unsafe.Pointer(path)))
	return Local(syscall.UTF16ToString(unsafe.Slice(path, n)))
}
