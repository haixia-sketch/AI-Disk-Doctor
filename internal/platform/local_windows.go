package platform

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var kernel = syscall.NewLazyDLL("kernel32.dll")
var driveType = kernel.NewProc("GetDriveTypeW")

func checkVolume(root string) error {
	// Permit only X:\ volumes. This excludes UNC, device and extended paths.
	if len(root) != 3 || root[1] != ':' ||
		!(('a' <= root[0] && root[0] <= 'z') || ('A' <= root[0] && root[0] <= 'Z')) {
		return errors.New("choose a local drive letter")
	}
	ptr, err := syscall.UTF16PtrFromString(root)
	if err != nil {
		return err
	}
	kind, _, _ := driveType.Call(uintptr(unsafe.Pointer(ptr)))
	switch kind {
	case 2, 3, 5, 6: // removable, fixed, CD-ROM, RAM disk
		return nil
	}
	return fmt.Errorf("drive unavailable or not local: %s", root)
}

func checkName(path string) error {
	if len(path) > 3 {
		name := filepath.Base(path)
		if strings.HasSuffix(name, " ") || strings.HasSuffix(name, ".") || !filepath.IsLocal(name) {
			return fmt.Errorf("invalid Windows folder name: %s", name)
		}
	}
	return nil
}

func reparse(info os.FileInfo) bool {
	attr := info.Sys().(*syscall.Win32FileAttributeData)
	return attr.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0
}

func commonFolders() []string {
	var paths []string
	for _, root := range []string{"C:\\", "D:\\", "E:\\"} {
		ptr, _ := syscall.UTF16PtrFromString(root)
		kind, _, _ := driveType.Call(uintptr(unsafe.Pointer(ptr)))
		if kind != 3 { // only probe fixed disks automatically
			continue
		}
		paths = append(paths, root+"ComfyUI", root+"AI\\ComfyUI", root+"ComfyUI_windows_portable\\ComfyUI")
	}
	return paths
}
