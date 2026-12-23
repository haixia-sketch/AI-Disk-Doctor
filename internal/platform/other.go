//go:build !windows

package platform

import (
	"errors"
	"os"
)

// Standard Unix paths do not distinguish an ordinary mount from a network
// mount. The caller needs to select locally mounted storage.
func checkVolume(string) error { return nil }
func checkName(string) error   { return nil }
func reparse(os.FileInfo) bool { return false }
func commonFolders() []string  { return nil }

// Pick falls back to the manual path field outside Windows.
func Pick() (string, error) {
	return "", errors.New("native folder selection requires Windows, please enter an absolute path")
}
