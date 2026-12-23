// Package platform handles native selection and validation of scan roots.
package platform

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Local validates every component starting at the volume root. Checking only
// the leaf would allow an intermediate junction to point outside the drive.
// Call again at scan time, even for folders previously offered by Suggest.
func Local(path string) (string, error) {
	if !filepath.IsAbs(path) || strings.HasPrefix(path, "//") || strings.IndexByte(path, 0) >= 0 {
		return "", errors.New("choose an absolute path on a local drive")
	}
	path = filepath.Clean(path)
	root := filepath.VolumeName(path) + string(filepath.Separator)
	if err := checkVolume(root); err != nil {
		return "", err
	}
	if err := checkDir(root); err != nil {
		return "", err
	}
	// Check prefixes without repeated path joins or following a link.
	for i := len(root); i < len(path); i++ {
		if path[i] == filepath.Separator {
			if err := checkDir(path[:i]); err != nil {
				return "", err
			}
		}
	}
	if path != root {
		if err := checkDir(path); err != nil {
			return "", err
		}
	}
	return path, nil
}

func checkDir(path string) error {
	if err := checkName(path); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || reparse(info) {
		return fmt.Errorf("select the real directory instead of a link or reparse point: %s", path)
	}
	if !info.IsDir() {
		return fmt.Errorf("expected a directory: %s", path)
	}
	return nil
}

// Suggest probes a fixed list of model locations. It never enumerates a
// directory or reads an application's configuration.
func Suggest() []string {
	home, _ := os.UserHomeDir()
	return suggest(home, os.Getenv, commonFolders())
}

func suggest(home string, env func(string) string, extra []string) []string {
	paths := []string{}
	seen := map[string]bool{}
	key := func(p string) string {
		if runtime.GOOS == "windows" {
			return strings.ToLower(p)
		}
		return p
	}
	add := func(base string, parts ...string) {
		if base == "" || !filepath.IsAbs(base) {
			return
		}
		path := filepath.Join(append([]string{base}, parts...)...)
		k := key(path)
		// An accidental broad override should never offer a whole drive or home.
		if seen[k] || k == key(filepath.Clean(home)) || filepath.Dir(path) == path {
			return
		}
		seen[k] = true
		if dir, err := Local(path); err == nil {
			paths = append(paths, dir)
		}
	}
	for _, name := range []string{"OLLAMA_MODELS", "HF_HUB_CACHE", "HUGGINGFACE_HUB_CACHE",
		"TRANSFORMERS_CACHE", "LMSTUDIO_MODELS", "COMFYUI_PATH", "COMFYUI_HOME"} {
		add(env(name))
	}
	add(env("HF_HOME"), "hub")
	add(env("XDG_CACHE_HOME"), "huggingface", "hub")
	add(home, ".ollama", "models")
	add(home, ".cache", "huggingface", "hub")
	add(home, ".lmstudio", "models")
	add(home, ".cache", "lm-studio", "models")
	add(home, "ComfyUI")
	add(home, "Documents", "ComfyUI")
	add(home, "Desktop", "ComfyUI")
	add(home, "ComfyUI_windows_portable", "ComfyUI")
	for _, path := range extra {
		add(path)
	}
	return paths
}
