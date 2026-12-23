package platform

import (
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"aidiskdoctor/internal/scan"
)

func TestWindowsPathValidation(t *testing.T) {
	dir := sandbox(t)
	for _, path := range []string{
		"\\\\server\\share", "\\\\?\\UNC\\server\\share", "\\\\.\\C:\\", "\\\\?\\" + dir,
		"\\Windows", "C:relative", dir + ".", dir + " ", dir + ":stream", dir + "\\NUL",
	} {
		if _, err := Local(path); err == nil {
			t.Errorf("accepted %q", path)
		}
	}
	if got, err := Local(filepath.ToSlash(dir)); err != nil || got != dir {
		t.Errorf("slash path returned %q, %v", got, err)
	}
}

// Unlike a symlink, an NTFS junction can be created without Developer Mode.
func TestWindowsRejectsJunction(t *testing.T) {
	dir := sandbox(t)
	target := filepath.Join(dir, "target")
	link := filepath.Join(dir, "junction")
	if err := os.MkdirAll(filepath.Join(target, "child"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(link, 0700); err != nil {
		t.Fatal(err)
	}
	name, _ := syscall.UTF16PtrFromString(link)
	h, err := syscall.CreateFile(name, syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_EXISTING,
		syscall.FILE_FLAG_BACKUP_SEMANTICS|syscall.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		t.Fatal(err)
	}
	// REPARSE_DATA_BUFFER with a mount point substitute name and display name.
	sub, _ := syscall.UTF16FromString("\\??\\" + target)
	display, _ := syscall.UTF16FromString(target)
	buf := make([]byte, 16)
	binary.LittleEndian.PutUint32(buf, 0xa0000003) // IO_REPARSE_TAG_MOUNT_POINT
	binary.LittleEndian.PutUint16(buf[10:], uint16(2*(len(sub)-1)))
	binary.LittleEndian.PutUint16(buf[12:], uint16(2*len(sub)))
	binary.LittleEndian.PutUint16(buf[14:], uint16(2*(len(display)-1)))
	for _, ch := range append(sub, display...) {
		buf = binary.LittleEndian.AppendUint16(buf, ch)
	}
	binary.LittleEndian.PutUint16(buf[4:], uint16(len(buf)-8))
	const setReparsePoint = 0x900a4
	var n uint32
	err = syscall.DeviceIoControl(h, setReparsePoint, &buf[0], uint32(len(buf)), nil, 0, &n, nil)
	syscall.CloseHandle(h)
	if err != nil {
		t.Skipf("junctions not supported on temporary volume: %v", err)
	}
	child := filepath.Join(link, "child")
	if _, err = os.Stat(child); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{link, child} {
		if _, err := Local(path); err == nil {
			t.Errorf("accepted junction path: %q", path)
		}
	}
	// A valid root may also contain a junction discovered later by the walker.
	report, err := scan.Run(context.Background(), []string{dir}, nil)
	if err != nil || report.Skipped != 1 {
		t.Errorf("scan containing one junction: skipped %d, err %v", report.Skipped, err)
	}
}
