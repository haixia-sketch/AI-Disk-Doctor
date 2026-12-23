//go:build unix

package scan

import (
	"os"
	"syscall"
)

func isLink(info os.FileInfo) bool {
	return info.Mode()&os.ModeSymlink != 0
}

func identify(f *os.File) (identity, int, error) {
	info, err := f.Stat()
	if err != nil {
		return identity{}, 0, err
	}
	data := info.Sys().(*syscall.Stat_t)
	return identity{uint64(data.Dev), uint64(data.Ino)}, int(data.Nlink), nil
}
