package scan

import (
	"context"
	"os"
	"testing"
)

func TestPromotedModelsInScan(t *testing.T) {
	dir := t.TempDir()
	data, err := os.ReadFile("../refs/testdata/promoted.json")
	if err != nil {
		t.Fatal(err)
	}
	put(t, dir, "workflow.json", data)
	put(t, dir, "ComfyUI/models/clip/stale-encoder.safetensors", []byte("a"))
	put(t, dir, "ComfyUI/models/loras/bypassed.safetensors", []byte("bc"))
	r, err := Run(context.Background(), []string{dir}, nil)
	if err != nil || len(r.Missing) != 3 || len(r.Models) != 2 || r.Models[0].Refs+r.Models[1].Refs != 0 || r.Models[0].DisabledRefs+r.Models[1].DisabledRefs != 1 {
		t.Fatal(r, err)
	}
	for i, name := range []string{"ae.safetensors", "current.safetensors", "encoder.safetensors"} {
		if r.Missing[i].Name != name || r.Missing[i].Count != 1 {
			t.Fatal(r.Missing)
		}
	}
}
