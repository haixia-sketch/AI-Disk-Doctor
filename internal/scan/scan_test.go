package scan

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSelectedModelsBeatStaleTemplatesAndDisabledStayVisible(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "ComfyUI/models/loras/mine.safetensors", []byte("mine"))
	put(t, dir, "ComfyUI/models/loras/disabled.pt", []byte("off"))
	put(t, dir, "workflow.json", []byte(`{"nodes":[
	{"type":"LoraLoader","properties":{"models":[{"name":"template-default.safetensors"}]},"widgets_values":["mine.safetensors"]},
	{"type":"LoraLoader","properties":{"models":[{"name":"not-confirmed.pt"}]}},
	{"type":"LoraLoader","mode":4,"widgets_values":["disabled.pt","absent-disabled.pt"]},
	{"type":"Loader","widgets_values":["gone.safetensors"]}]}`))
	r, err := Run(context.Background(), []string{dir}, nil)
	if err != nil || len(r.Models) != 2 || len(r.Missing) != 1 || r.Missing[0].Name != "gone.safetensors" || r.Models[0].Refs != 1 || r.Models[1].Refs != 0 || r.Models[1].DisabledRefs != 1 || len(r.Models[1].DisabledExamples) != 1 {
		t.Fatalf("report=%+v err=%v", r, err)
	}
}

func put(t *testing.T, root, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestClassify(t *testing.T) {
	sha := strings.Repeat("a", 64)
	for path, want := range map[string]string{
		"/ComfyUI_windows_portable/ComfyUI/models/other/one.SAFETENSORS": "comfyui",
		"/.lmstudio/models/a.gguf":                                       "lmstudio",
		"/.cache/lm-studio/models/a.gguf":                                "lmstudio",
		"/any/blobs/sha256-" + sha:                                       "ollama",
		"/any/blobs/sha256-" + sha + "-partial":                          "",
		"/cache/models--org--repo/blobs/" + sha:                          "huggingface",
		"/cache/models--org--repo/snapshots/rev/file.bin":                "huggingface",
		"/cache/datasets--org--repo/blobs/" + sha:                        "",
		"/tmp/" + sha:                           "",
		"/models/weights.bin":                   "other",
		"/tmp/pytorch_model-00001-of-00002.bin": "other",
		"/tmp/data.bin":                         "",
		"/tmp/demo.pt":                          "other",
		"/tmp/foo.safetensors.part":             "",
	} {
		if got := classify(filepath.FromSlash(path)); got != want {
			t.Errorf("classify(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestHardlinksAndOverlappingRoots(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "scanned")
	a := put(t, root, "ComfyUI/a.safetensors", []byte("sample"))
	b := filepath.Join(root, "b.gguf")
	for _, path := range []string{b, filepath.Join(dir, "outside.gguf")} {
		if err := os.Link(a, path); err != nil {
			t.Skipf("hard links unavailable: %v", err)
		}
	}
	put(t, root, ".venv/skipped.gguf", []byte("sample"))
	put(t, root, "workflow.json", []byte(`{"nodes":[{"type":"Loader","widgets_values":["a.safetensors","B.gguf"]}]}`))
	got, err := Run(context.Background(), []string{filepath.Dir(a), root, root}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Models) != 1 || got.Files != 3 || got.Sources != 1 {
		t.Fatalf("unexpected report: %+v", got)
	}
	m := got.Models[0]
	if m.Path != a || m.App != "comfyui" || m.Links != 3 || len(m.Aliases) != 1 || m.Aliases[0] != b ||
		m.Refs != 1 || len(m.Examples) != 1 || m.Digest != "" || len(got.Missing) != 0 {
		t.Fatalf("unexpected report: %+v", got)
	}
}

func TestMatchingSamplesDoNotProveEquality(t *testing.T) {
	dir := t.TempDir()
	data := bytes.Repeat([]byte("a"), 8*window)
	wantDigest := fmt.Sprintf("%x", sha256.Sum256(data))
	put(t, dir, "one.gguf", data)
	put(t, dir, "two.gguf", data)
	data[window+1]++ // outside each of the three sample windows
	put(t, dir, "different.gguf", data)
	data[0]++ // different first window
	put(t, dir, "sampled.gguf", data)
	put(t, dir, "unique.gguf", data[:100])
	var last Progress
	got, err := Run(context.Background(), []string{dir}, func(p Progress) { last = p })
	if err != nil {
		t.Fatal(err)
	}
	if last.Phase != "hash" || last.Hashed != last.Total || last.Total != 4*3*window+3*int64(len(data)) {
		t.Fatalf("unexpected hash work: %+v", last)
	}
	if len(got.Models) != 5 {
		t.Fatalf("unexpected report: %+v", got)
	}
	for _, m := range got.Models {
		want := ""
		if name := filepath.Base(m.Path); name == "one.gguf" || name == "two.gguf" {
			want = wantDigest
		}
		if m.Digest != want {
			t.Errorf("%s: got digest %q, want %q", m.Path, m.Digest, want)
		}
	}
}

func TestReferencesCountSourceFilesAndAmbiguities(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "a/Flower.pt", []byte("a"))
	put(t, dir, "b/flower.pt", []byte("b"))
	for i := 0; i < 7; i++ {
		put(t, dir, fmt.Sprintf("workflow_%d.json", i), []byte(`{"1":{"class_type":"Loader","inputs":{"foo":"flower.pt","bar":"a/Flower.pt","baz":"gone.ckpt"}}}`))
	}
	put(t, dir, "plain.json", []byte(`{"other":"x.pt"}`))
	var metadata Progress
	got, err := Run(context.Background(), []string{dir}, func(p Progress) {
		if p.Phase == "refs" {
			metadata = p
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if metadata.Sources != 8 || metadata.Read != 8 {
		t.Fatalf("unexpected metadata progress: %+v", metadata)
	}
	if got.Sources != 7 || len(got.Missing) != 1 || got.Missing[0].Name != "gone.ckpt" ||
		got.Missing[0].Count != 7 || len(got.Missing[0].Examples) != 5 || len(got.Models) != 2 {
		t.Fatalf("unexpected report: %+v", got)
	}
	for _, m := range got.Models {
		if m.Refs != 7 || len(m.Examples) != 5 || m.Digest != "" {
			t.Errorf("unexpected model: %+v", m)
		}
	}
}

func TestMutationIsSkipped(t *testing.T) {
	dir := t.TempDir()
	path := put(t, dir, "a.gguf", []byte("foo"))
	put(t, dir, "b.gguf", []byte("foo"))
	mutated := false
	got, err := Run(context.Background(), []string{dir}, func(p Progress) {
		if p.Phase == "hash" && !mutated {
			if err := os.WriteFile(path, []byte("changed"), 0600); err != nil {
				t.Fatal(err)
			}
			mutated = true
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if !mutated || got.Skipped != 1 || len(got.Warnings) != 1 {
		t.Fatalf("unexpected result: %+v", got)
	}
	for _, m := range got.Models {
		if m.Digest != "" {
			t.Fatal("reported changed file as duplicate")
		}
	}
}

func TestSymlinks(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	remote := put(t, outside, "unsafe.gguf", []byte("secret"))
	for _, path := range []string{remote, outside} {
		if err := os.Symlink(path, filepath.Join(dir, filepath.Base(path))); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
	}
	got, err := Run(context.Background(), []string{dir}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Models) != 0 || got.Skipped != 2 {
		t.Fatalf("unexpected result: %+v", got)
	}
}

func TestCancellation(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "a.gguf", []byte("a"))
	put(t, dir, "b.gguf", []byte("a"))
	put(t, dir, "test.json", []byte("{}"))
	for _, phase := range []string{"walk", "refs", "hash"} {
		ctx, cancel := context.WithCancel(context.Background())
		got, err := Run(ctx, []string{dir}, func(p Progress) {
			if p.Phase == phase {
				cancel()
			}
		})
		cancel()
		if !errors.Is(err, context.Canceled) || len(got.Models) != 0 {
			t.Fatalf("cancellation during %s: %+v, %v", phase, got, err)
		}
	}
}

func TestWarningLimit(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 15; i++ {
		put(t, dir, fmt.Sprintf("%d.json", i), []byte("!"))
	}
	got, err := Run(context.Background(), []string{dir}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Skipped != 15 || len(got.Warnings) != 12 {
		t.Fatalf("unexpected report: %+v", got)
	}
	if _, err := Run(context.Background(), nil, nil); err == nil {
		t.Fatal("empty roots should fail")
	}
}
