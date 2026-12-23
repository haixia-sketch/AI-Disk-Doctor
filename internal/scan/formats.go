package scan

import (
	"path/filepath"
	"strings"

	"aidiskdoctor/internal/refs"
)

// classify uses names and cache layouts only. A blob may be metadata or
// auxiliary data. Never load a checkpoint or trust a hash from a filename.
func classify(path string) string {
	filename := filepath.Base(path)
	ext := refs.IsModel(filename)
	if !ext && !strings.EqualFold(filepath.Base(filepath.Dir(path)), "blobs") {
		return ""
	}
	name := strings.ToLower(filename)
	dir := strings.ToLower(filepath.ToSlash(filepath.Dir(path))) + "/"
	if strings.HasSuffix(dir, "/blobs/") {
		if strings.HasPrefix(name, "sha256-") && validHash(name[len("sha256-"):], 64) {
			return "ollama"
		}
		if strings.Contains(dir, "/models--") && (validHash(name, 64) || validHash(name, 40)) {
			return "huggingface"
		}
	}
	if !ext {
		return ""
	}
	switch {
	case strings.Contains(dir, "/models--"), strings.Contains(dir, "/huggingface/"), strings.Contains(dir, "/.huggingface/"):
		return "huggingface"
	case strings.Contains(dir, "/.ollama/"), strings.Contains(dir, "/ollama/"):
		return "ollama"
	case strings.Contains(dir, "/.lmstudio/"), strings.Contains(dir, "/lmstudio/"),
		strings.Contains(dir, "/lm-studio/"), strings.Contains(dir, "/lm studio/"):
		return "lmstudio"
	case strings.Contains(dir, "/comfyui/"), strings.Contains(dir, "/comfyui_"), strings.Contains(dir, "/comfyui-"):
		return "comfyui"
	}
	// Avoid treating unrelated system/application data as generic weights.
	switch filepath.Ext(name) {
	case ".bin", ".pb", ".pkl":
		if !strings.Contains(dir, "/models/") && !strings.Contains(name, "model") &&
			!strings.HasPrefix(name, "ggml") && !strings.HasPrefix(name, "pytorch") &&
			!strings.HasPrefix(name, "consolidated") {
			return ""
		}
	}
	return "other"
}

func validHash(s string, length int) bool {
	if len(s) != length {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'f' || r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}
