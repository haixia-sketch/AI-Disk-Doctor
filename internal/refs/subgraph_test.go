package refs

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestPromotedModels(t *testing.T) {
	data, err := os.ReadFile("testdata/promoted.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, filename := range []string{"testdata/promoted.json", file(t, ".png", fixture(t, chunk("tEXt", "workflow\x00"+string(data))))} {
		got, err := Inspect(filename)
		if err != nil || !slices.Equal(got.Active, []string{"ae.safetensors", "current.safetensors", "encoder.safetensors"}) ||
			!maps.Equal(got.Directories, map[string]string{"ae.safetensors": "vae", "current.safetensors": "diffusion_models", "encoder.safetensors": "text_encoders"}) ||
			!slices.Equal(got.Disabled, []string{"bypassed.safetensors"}) || len(got.Declared) != 0 {
			t.Fatalf("%+v %v", got, err)
		}
	}
}

func TestLegacyProxies(t *testing.T) {
	raw, err := os.ReadFile("testdata/proxies.json")
	if err != nil {
		t.Fatal(err)
	}
	var data struct {
		Nodes       []json.RawMessage `json:"nodes"`
		Definitions json.RawMessage   `json:"definitions"`
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	cases := []map[string]string{
		{"original-encoder.pt": "text_encoders", "original-vae.pt": "vae"},
		{"new-encoder.pt": "text_encoders", "new-vae.pt": "vae"}, nil,
	}
	if len(data.Nodes) != len(cases) {
		t.Fatal("proxy fixture count")
	}
	for i, node := range data.Nodes {
		one := data
		one.Nodes = []json.RawMessage{node}
		buf, err := json.Marshal(one)
		if err != nil {
			t.Fatal(err)
		}
		r, err := Inspect(file(t, ".json", buf))
		if err != nil || len(r.Active) != len(cases[i]) || !maps.Equal(r.Directories, cases[i]) {
			t.Fatal(i, r, err)
		}
	}
}

func TestBoundaryChoices(t *testing.T) {
	// Use the same loader routes as the legacy proxy test. The extra internal
	// UNET input has no boundary route and must never regain its stale value.
	raw, err := os.ReadFile("testdata/proxies.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct{ Definitions json.RawMessage }
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	raw, err = os.ReadFile("testdata/boundary-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Label string
		Host  map[string]any
		Want  map[string]string
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases {
		t.Run(tc.Label, func(t *testing.T) {
			tc.Host["type"] = "legacy"
			doc, err := json.Marshal(map[string]any{"nodes": []any{tc.Host}, "definitions": fixture.Definitions})
			if err != nil {
				t.Fatal(err)
			}
			r, err := Inspect(file(t, ".json", doc))
			if err != nil || !slices.Equal(r.Active, slices.Sorted(maps.Keys(tc.Want))) || !maps.Equal(r.Directories, tc.Want) ||
				r.Partial || len(r.Declared)+len(r.Disabled) != 0 {
				t.Fatalf("Inspect = %+v, %v, want %v", r, err, tc.Want)
			}
		})
	}
}

func TestNestedPromotions(t *testing.T) {
	r, err := Inspect("testdata/nested.json")
	if err != nil || !slices.Equal(r.Active, []string{"first.pt", "second.pt"}) ||
		!maps.Equal(r.Directories, map[string]string{"first.pt": "vae", "second.pt": "vae"}) ||
		!slices.Equal(r.Disabled, []string{"off.pt"}) || len(r.Declared) != 0 {
		t.Fatal(r, err)
	}
}

func TestLinkedWidgetSlots(t *testing.T) {
	for _, values := range []string{`["stale.pt","second.pt"]`, `{"clip_name1":"stale.pt","clip_name2":"second.pt"}`} {
		data := `{"nodes":[
  {"type":"DualCLIPLoader","inputs":[{"name":"clip_name1","widget":{"name":"clip_name1"},"link":0},{"name":"clip_name2","widget":{"name":"clip_name2"},"link":null}],"widgets_values":` + values + `},
  {"type":"LoraLoader","inputs":[{"name":"model","type":"MODEL","link":1}],"widgets_values":["adapter.sft"]},
  {"type":"VAELoader","inputs":[{"name":"vae_name","widget":{"name":"vae_name"},"link":0}],"widgets_values":["old.pt"],"properties":{"models":[{"name":"old.pt"}]}}
  ]}`
		r, err := Inspect(file(t, ".json", []byte(data)))
		if err != nil || !slices.Equal(r.Active, []string{"adapter.sft", "second.pt"}) || len(r.Declared) != 0 {
			t.Fatal(r, err)
		}
	}
}

func TestSubgraphScope(t *testing.T) {
	data := `{"definitions":{"subgraphs":[
   {"id":"unused","nodes":[{"type":"Loader","widgets_values":["ghost.pt"]}]},
   {"id":"outer","nodes":[{"type":"child","mode":4,"widgets_values":["disabled.pt"]},{"type":"child","widgets_values":["real.pt"]},{"type":"outer"}]},
   {"id":"child","inputs":[{"name":"unet_name","type":"COMBO","linkIds":[5]}],"nodes":[
     {"type":"UNETLoader","id":6,"inputs":[{"name":"unet_name","widget":{"name":"unet_name"},"link":5}],"widgets_values":["stale.pt"]},
     {"type":"VAELoader","widgets_values":["always.pt"]}
   ]}
 ]},"nodes":[{"type":"outer"}]}`
	r, err := Inspect(file(t, ".json", []byte(data)))
	if err != nil || !slices.Equal(r.Active, []string{"always.pt", "real.pt"}) || !slices.Equal(r.Disabled, []string{"disabled.pt"}) {
		t.Fatal(r, err)
	}
	r, err = Inspect(file(t, ".json", []byte(strings.Replace(data, `[{"type":"outer"}]`, `[]`, 1))))
	if err != nil || len(r.Active)+len(r.Disabled)+len(r.Declared) != 0 {
		t.Fatal(r, err)
	}
}

func TestExpansionLimits(t *testing.T) {
	// A tiny DAG must not force the directory scanner to enumerate every path.
	defs := []string{`{"id":"g0","nodes":[{"type":"Loader","widgets_values":["model.pt"]}]}`}
	for i := 1; i <= 18; i++ {
		defs = append(defs, fmt.Sprintf(`{"id":"g%d","nodes":[{"type":"g%d"},{"type":"g%d"}]}`, i, i-1, i-1))
	}
	doc := `{"nodes":[{"type":"g18"}],"definitions":{"subgraphs":[` + strings.Join(defs, ",") + `]}}`
	if _, err := Inspect(file(t, ".json", []byte(doc))); err != errLimit {
		t.Fatalf("unbounded expansion: %v", err)
	}
}

func TestPromptRequirements(t *testing.T) {
	w := chunk("tEXt", "workflow\x00"+`{"nodes":[
  {"type":"VAELoader","widgets_values":["real.pt"]},
  {"type":"CLIPLoader","widgets_values":["obsolete.pt"]},
  {"type":"LoraLoader","mode":4,"widgets_values":["muted.pt"]},
  {"type":"Loader","properties":{"models":[{"name":"unconfirmed.pt"}]}}
 ]}`)
	p := chunk("zTXt", "prompt\x00\x00"+deflate(`{"1":{"class_type":"CustomLoader","inputs":{"name":"REAL.pt"}}}`))
	for _, data := range [][]byte{fixture(t, p, w), fixture(t, w, p)} {
		f := file(t, ".png", data)
		r, err := Inspect(f)
		if err != nil || r.Partial || !slices.Equal(r.Active, []string{"REAL.pt"}) || r.Directories["REAL.pt"] != "vae" || !slices.Equal(r.Disabled, []string{"muted.pt"}) || len(r.Declared) != 0 {
			t.Fatal(r, err)
		}
		names, partial, err := ReadWithStatus(f)
		if err != nil || partial || !slices.Equal(names, r.Active) {
			t.Fatal(names, partial, err)
		}
	}
	r, err := Inspect(file(t, ".png", fixture(t, w, chunk("tEXt", "prompt\x00{}"))))
	if err != nil || r.Partial || len(r.Active) != 0 {
		t.Fatal(r, err)
	}
	r, err = Inspect(file(t, ".png", fixture(t, w, chunk("tEXt", "prompt\x00{"))))
	if err != nil || !r.Partial || !slices.Equal(r.Active, []string{"obsolete.pt", "real.pt"}) {
		t.Fatal(r, err)
	}
}
