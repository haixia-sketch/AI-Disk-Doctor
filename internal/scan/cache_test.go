package scan

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestOllamaSharedTagsAndIndependentRoots(t *testing.T) {
	dir := t.TempDir()
	digest := strings.Repeat("a", 64)
	other := strings.Repeat("c", 64)
	input := []byte(fmt.Sprintf(`{"layers":[{"digest":"sha256:%s"},{"digest":"sha256:%s"},{"digest":"sha256:../../ignored"}],"config":{"digest":"sha256:%s"}}`, digest, digest, other))
	a := put(t, dir, "models/blobs/sha256-"+digest, []byte("first model"))
	b := put(t, dir, "models/blobs/sha256-"+other, []byte("config"))
	c := put(t, dir, "another/blobs/sha256-"+digest, []byte("second"))
	for _, name := range []string{"library/qwen3/latest", "library/qwen3/8b", "acme/mini/2.0"} {
		put(t, dir, "models/manifests/registry.ollama.ai/"+name, input)
	}
	put(t, dir, "another/manifests/registry.ollama.ai/library/local/abc", input)
	put(t, dir, "models/manifests/registry.ollama.ai/library/bad/1", []byte("{"))
	want := map[string][]string{a: {"acme/mini:2.0", "qwen3:8b", "qwen3:latest"}, b: {"acme/mini:2.0", "qwen3:8b", "qwen3:latest"}, c: {"local:abc"}}
	got, err := Run(context.Background(), []string{dir}, nil)
	if err != nil || len(got.Models) != 2 || len(got.OllamaExtras) != 1 || got.OllamaExtras[0].Path != b || len(got.Warnings) != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	for _, m := range append(got.Models, got.OllamaExtras...) {
		if m.App != "ollama" || m.Digest != "" || !slices.Equal(m.Labels, want[m.Path]) {
			t.Fatalf("%+v", m)
		}
	}
}

func TestOllamaLayerRoles(t *testing.T) {
	for _, includeWeights := range []bool{false, true} {
		dir := t.TempDir()
		var layers []string
		add := func(role string, i int) string {
			d := strings.Repeat(fmt.Sprintf("%x", i), 64)
			put(t, dir, "blobs/sha256-"+d, []byte(role))
			return fmt.Sprintf(`{"mediaType":"application/vnd.ollama.image.%s","digest":"sha256:%s"}`, role, d)
		}
		for i, role := range []string{"model", "license", "template", "params"} {
			layers = append(layers, add(role, i))
		}
		want := 1
		if includeWeights {
			layers = append(layers, add("adapter", 5), add("projector", 6))
			want += 2
		}
		data := fmt.Sprintf(`{"layers":[%s],"config":%s}`, strings.Join(layers, ","), add("model", 4))
		for _, tag := range []string{"8b", "latest"} {
			put(t, dir, "manifests/registry.ollama.ai/library/qwen3/"+tag, []byte(data))
		}
		var progress Progress
		r, err := Run(context.Background(), []string{dir}, func(p Progress) { progress = p })
		if err != nil || len(r.Models) != want || len(r.OllamaExtras) != 4 || progress.Models != want {
			t.Fatalf("%+v %v", r, err)
		}
		for _, m := range r.Models {
			if len(m.Roles) != 1 || !slices.Contains([]string{"model", "adapter", "projector"}, m.Roles[0]) || len(m.Labels) != 2 {
				t.Fatal(m)
			}
		}
		for _, m := range r.OllamaExtras {
			if len(m.Roles) != 1 || !slices.Contains([]string{"config", "params", "template", "license"}, m.Roles[0]) || m.Size <= 0 {
				t.Fatal(m)
			}
		}
	}
}

func TestHFNameWithoutSnapshot(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "hub/models--acme--night-sky/blobs/"+strings.Repeat("a", 40), []byte("blob"))
	got, err := Run(context.Background(), []string{dir}, nil)
	if err != nil || len(got.Models) != 1 || !slices.Equal(got.Models[0].Labels, []string{"acme/night-sky"}) {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestCacheJSONDoesNotUseWarnings(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HF_HUB_CACHE", filepath.Join(dir, "external-hub"))
	oversized := make([]byte, 9<<20)
	put(t, dir, ".cache/huggingface/hub/models--org--name/snapshots/rev/tokenizer.json", oversized)
	put(t, dir, "hub/models--org--name/snapshots/rev/config.json", []byte("{"))
	put(t, dir, "external-hub/tokenizer.json", []byte("ordinary cache metadata"))
	put(t, dir, "user/too-big.json", oversized)
	put(t, dir, "user/tokenizer.json", []byte(`{"nodes":[{"type":"test","widgets_values":["custom.pt"]}]}`))
	for i := 0; i < 12; i++ {
		put(t, dir, fmt.Sprintf("bad-%d.json", i), []byte("{"))
	}
	got, err := Run(context.Background(), []string{dir}, nil)
	if err != nil || got.CacheJSON != 3 || got.LargeJSON != 1 || got.Skipped != 12 || len(got.Warnings) != 12 || got.Sources != 1 || len(got.Missing) != 1 || got.Missing[0].Name != "custom.pt" {
		t.Fatalf("report=%+v err=%v", got, err)
	}
	for _, w := range got.Warnings {
		if !strings.Contains(w, "bad-") {
			t.Fatalf("unexpected warning %s", w)
		}
	}
}

func TestMixedHFWorkspaceKeepsWorkflows(t *testing.T) {
	dir := t.TempDir()
	for _, env := range []string{"HF_HOME", "HF_HUB_CACHE", "HUGGINGFACE_HUB_CACHE", "TRANSFORMERS_CACHE"} {
		t.Setenv(env, dir)
	}
	put(t, dir, "ComfyUI/models/checkpoints/base.safetensors", []byte("base"))
	for _, p := range []string{"ComfyUI/workflow.json", "huggingface/personal/workflow.json", ".huggingface/workflow.json", "hub/ComfyUI/config.json", "datasets/my-art/workflow.json", "models--notes/personal.json"} {
		put(t, dir, p, []byte(`{"nodes":[{"type":"Loader","widgets_values":["base.safetensors"]}]}`))
	}
	for _, p := range []string{"hub/models--org--repo/snapshots/a/config.json", "datasets/datasets--a--b/snapshots/2/config.json", "hub/tokenizer.json", "tokenizer_config.json"} {
		put(t, dir, p, []byte("{"))
	}
	got, err := Run(context.Background(), []string{dir}, nil)
	if err != nil || len(got.Models) != 1 || got.Models[0].Refs != 6 || got.Sources != 6 || got.CacheJSON != 4 || len(got.Warnings) != 0 {
		t.Fatalf("mixed workspace: %+v %v", got, err)
	}
}

func TestLargeTokenizerAlone(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "huggingface/tokenizer.json", make([]byte, 9<<20))
	got, err := Run(context.Background(), []string{dir}, nil)
	if err != nil || got.CacheJSON != 1 || got.Skipped != 0 || got.LargeJSON != 0 || len(got.Warnings) > 0 {
		t.Fatalf("%+v err=%v", got, err)
	}
}

func TestHFReadLinkNameWithoutFollowing(t *testing.T) {
	dir := t.TempDir()
	repo := filepath.Join(dir, "hub", "models--acme--paint")
	digest := strings.Repeat("2", 64)
	put(t, repo, "blobs/"+digest, []byte("blob"))
	snapshot := filepath.Join(repo, "snapshots", "revision")
	if err := os.MkdirAll(snapshot, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("..", "..", "blobs", digest), filepath.Join(snapshot, "paint.safetensors")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	foreign := put(t, t.TempDir(), "blobs/"+digest, []byte("external"))
	if err := os.Symlink(foreign, filepath.Join(snapshot, "outside.gguf")); err != nil {
		t.Fatal(err)
	}
	put(t, dir, "workflow.json", []byte(`{"nodes":[{"type":"Loader","widgets_values":["paint.safetensors","outside.gguf"]}]}`))
	got, err := Run(context.Background(), []string{dir}, nil)
	if err != nil || len(got.Models) != 1 || !slices.Equal(got.Models[0].SnapshotNames, []string{"paint.safetensors"}) || got.Models[0].Refs != 1 || len(got.Missing) != 1 || got.Missing[0].Name != "outside.gguf" {
		t.Fatalf("%+v %v", got, err)
	}
}
