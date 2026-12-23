package platform

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func sandbox(t *testing.T) string {
	t.Helper()
	path, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLocal(t *testing.T) {
	dir := sandbox(t)
	s := string(filepath.Separator)
	file := filepath.Join(dir, "not-a-folder")
	if err := os.WriteFile(file, nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"", ".", "..", "models", "//server/share", dir + "\x00", file, filepath.Join(dir, "absent")} {
		if got, err := Local(path); err == nil || got != "" {
			t.Errorf("accepted %q as %q", path, got)
		}
	}
	root := filepath.VolumeName(dir) + s
	for _, path := range []string{dir, root, dir + s + "." + s, dir + s + "sub" + s + ".."} {
		if got, err := Local(path); err != nil || got != filepath.Clean(path) {
			t.Errorf("Local(%q) = %q, %v", path, got, err)
		}
	}
}

func TestLocalRejectsLinkedAncestors(t *testing.T) {
	dir := sandbox(t)
	target := filepath.Join(dir, "target")
	if err := os.MkdirAll(filepath.Join(target, "nested"), 0700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink creation is not available: %v", err)
	}
	for _, path := range []string{link, filepath.Join(link, "nested")} {
		if _, err := Local(path); err == nil {
			t.Errorf("accepted linked path %q", path)
		}
	}
}

func TestSuggest(t *testing.T) {
	home := sandbox(t)
	hub := filepath.Join(home, "HF cache", "hub")
	ollama := filepath.Join(home, ".ollama", "models")
	lmstudio := filepath.Join(home, ".lmstudio", "models")
	comfy := filepath.Join(home, "Documents", "ComfyUI")
	extra := filepath.Join(home, "模型")
	for _, path := range []string{hub, ollama, lmstudio, comfy, extra, filepath.Join(home, "nested", "ComfyUI")} {
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	vars := map[string]string{
		"HF_HOME":            filepath.Dir(hub),
		"OLLAMA_MODELS":      ollama,
		"TRANSFORMERS_CACHE": home,
		"HF_HUB_CACHE":       "relative",
		"COMFYUI_PATH":       filepath.VolumeName(home) + string(filepath.Separator),
	}
	got := suggest(home, func(key string) string { return vars[key] }, []string{comfy, extra})
	want := []string{ollama, hub, lmstudio, comfy, extra}
	if !slices.Equal(got, want) {
		t.Fatalf("suggest = %q, want %q", got, want)
	}
}
