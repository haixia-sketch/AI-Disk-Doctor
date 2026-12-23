package refs

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const api = `{
  "4":{"inputs":{"ckpt_name":"SDXL\\Pastel.safetensors","clip":["5",0]},"class_type":"CheckpointLoaderSimple"},
  "5":{"class_type":"CLIPTextEncode","inputs":{"text":"not a real file.pt"}}
}`
const ui = `{
  "nodes":[
    {"type":"LoraLoader","widgets_values":["细节/光.sft",0.8,1]},
    {"type":"CheckpointLoaderSimple","widgets_values":["PASTEL.safetensors"]},
    {"type":"Note","widgets_values":["guess.ckpt"]}
  ],
  "definitions":{"subgraphs":[{"nodes":[
    {"widgets_values":[{"lora":"grain.PT","url":"https://example.org/m.pt"}],"type":"Custom"}
  ]}]}
}`

func file(t *testing.T, ext string, data []byte) string {
	t.Helper()
	name := filepath.Join(t.TempDir(), "test"+ext)
	if err := os.WriteFile(name, data, 0600); err != nil {
		t.Fatal(err)
	}
	return name
}

func TestPropertiesAndDisabledNodes(t *testing.T) {
	w := `{"definitions":{"subgraphs":[{"nodes":[
	{"properties":{"models":[{"name":"folder/declared.safetensors","directory":"bogus.pt","url":"not-a-url.pt"}],"other":"x.pt"},"type":"NewLoader"},
	{"type":"LoraLoader","widgets_values":[{"lora":"off.pt","on":false},{"on":true,"lora":"on.pt"}],"properties":{"models":[{"name":"off.pt"}]}},
	{"mode":4,"type":"Loader","widgets_values":["bypassed.pt"]},
	{"type":"Loader","properties":{"models":[{"name":"muted.pt"}]},"mode":2},
	{"type":"Loader","widgets_values":["shared.pt"],"enabled":false},
	{"type":"Loader","widgets_values":["SHARED.pt"]},
	{"class_type":"Foo","inputs":{"foo":{"lora":"off2.pt","on":false},"bar":"active.bin"}},
	{"class_type":"Foo","inputs":{"model":"disabled.bin"},"disabled":true},
	{"properties":{"models":[{"name":"unrelated.pt"}]}}
	]}]}}`
	for _, p := range []string{file(t, ".json", []byte(w)), file(t, ".png", fixture(t, chunk("tEXt", "workflow\x00"+w)))} {
		got, err := Inspect(p)
		if err != nil || !slices.Equal(got.Active, []string{"SHARED.pt", "active.bin", "on.pt"}) || !slices.Equal(got.Declared, []string{"declared.safetensors", "muted.pt"}) || !slices.Equal(got.Disabled, []string{"bypassed.pt", "disabled.bin", "off.pt", "off2.pt"}) {
			t.Fatal(got, err)
		}
	}
}

func TestJSON(t *testing.T) {
	for _, tc := range []struct {
		data string
		want []string
	}{
		{api, []string{"Pastel.safetensors"}},
		{"\ufeff" + ui, []string{"PASTEL.safetensors", "grain.PT", "光.sft"}},
		{"{\"prompt\":" + api + ",\"workflow\":" + ui + "}", []string{"Pastel.safetensors", "grain.PT", "光.sft"}},
		{"{\"name\":\"foo.bin\",\"type\":\"module\",\"inputs\":{\"path\":\"src/Foo.pt\"}}", nil},
	} {
		got, err := Read(file(t, ".JSON", []byte(tc.data)))
		if err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("Read = %q, %v, want %q", got, err, tc.want)
		}
	}
}

// Use a valid 1x1 PNG and insert synthetic ComfyUI chunks before IEND.
func fixture(t *testing.T, chunks ...[]byte) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	data := b.Bytes()
	return bytes.Join([][]byte{data[:len(data)-12], bytes.Join(chunks, nil), data[len(data)-12:]}, nil)
}

func chunk(kind, payload string) []byte {
	b := binary.BigEndian.AppendUint32(nil, uint32(len(payload)))
	b = append(b, kind...)
	b = append(b, payload...)
	return binary.BigEndian.AppendUint32(b, crc32.ChecksumIEEE(b[4:]))
}

func deflate(s string) string {
	var b bytes.Buffer
	z := zlib.NewWriter(&b)
	z.Write([]byte(s))
	z.Close()
	return b.String()
}

func TestPNG(t *testing.T) {
	for _, part := range [][]byte{
		chunk("tEXt", "prompt\x00"+api),
		chunk("zTXt", "prompt\x00\x00"+deflate(api)),
		chunk("iTXt", "prompt\x00\x00\x00en\x00Prompt\x00"+api),
		chunk("iTXt", "prompt\x00\x01\x00\x00\x00"+deflate(api)),
	} {
		input := fixture(t, part, chunk("iTXt", "workflow\x00\x00\x00zh\x00工作流\x00"+ui))
		got, err := Read(file(t, ".PNG", input))
		if err != nil || !slices.Equal(got, []string{"Pastel.safetensors", "grain.PT", "光.sft"}) {
			t.Errorf("Read = %q, %v", got, err)
		}
	}
	got, err := Read(file(t, ".png", fixture(t, chunk("tEXt", "Comment\x00"+api))))
	if err != nil || len(got) != 0 {
		t.Fatalf("unrelated PNG: %q, %v", got, err)
	}
}

func TestLatin1FallbackOnlyInLegacyChunks(t *testing.T) {
	raw := strings.ReplaceAll(api, "Pastel", "mod\xe8le")
	for _, part := range [][]byte{chunk("tEXt", "prompt\x00"+raw), chunk("zTXt", "prompt\x00\x00"+deflate(raw))} {
		got, err := Read(file(t, ".png", fixture(t, part)))
		if err != nil || !slices.Equal(got, []string{"modèle.safetensors"}) {
			t.Fatal(got, err)
		}
	}
	for _, p := range []string{file(t, ".json", []byte(raw)), file(t, ".png", fixture(t, chunk("iTXt", "prompt\x00\x00\x00\x00\x00"+raw)))} {
		if _, err := Read(p); err == nil {
			t.Fatal("accepted invalid UTF-8", p)
		}
	}
}

func TestMalformed(t *testing.T) {
	badCRC := chunk("tEXt", "workflow\x00"+ui)
	badCRC[len(badCRC)-1] ^= 1
	for _, data := range [][]byte{
		[]byte("not a PNG"),
		fixture(t)[:26],
		fixture(t, badCRC),
		fixture(t, chunk("iTXt", "prompt\x00\x01\x00en")),
		fixture(t, chunk("zTXt", "workflow\x00\x00oops")),
		fixture(t, chunk("zTXt", "prompt\x00\x00"+deflate(strings.Repeat(" ", maxMetadata)+api))),
	} {
		if _, err := Read(file(t, ".png", data)); err == nil {
			t.Error("bad PNG accepted")
		}
	}
	for _, data := range []string{api + "[]", "[", "{", "{\"x\":", strings.Repeat("[", 129) + strings.Repeat("]", 129)} {
		if _, err := Read(file(t, ".json", []byte(data))); err == nil {
			t.Error("bad JSON accepted")
		}
	}
}

func TestBareNumbersAndQuotedNames(t *testing.T) {
	source := `{"1":{"class_type":"CheckpointLoaderSimple","inputs":{"ckpt_name":"base.safetensors","lora":"NaN-Infinity.sft","nonfinite":Infinity,"mix":[-Infinity,NaN],"escaped":"\"NaN\".pt"},"is_changed":[NaN],"NaN":"NaN"}}`
	want := []string{`"NaN".pt`, "NaN-Infinity.sft", "base.safetensors"}
	for _, p := range []string{
		file(t, ".json", []byte(source)),
		file(t, ".png", fixture(t, chunk("zTXt", "prompt\x00\x00"+deflate(source)), chunk("tEXt", "workflow\x00{}"))),
	} {
		names, partial, err := ReadWithStatus(p)
		if err != nil || partial || !slices.Equal(names, want) {
			t.Fatalf("%v partial=%v err=%v", names, partial, err)
		}
	}
	if string(normalizeNumbers([]byte(`[NaN,"NaN",{"Infinity":-Infinity,"s":"\\\"NaN"},Infinity]`))) != `[null,"NaN",{"Infinity":null,"s":"\\\"NaN"},null]` {
		t.Fatal("corrupted quoted data")
	}
	for _, token := range []string{"NaNx", "+Infinity", "fooNaN", "0NaN", "NaN1"} {
		if _, err := Read(file(t, ".json", []byte("["+token+"]"))); err == nil {
			t.Fatalf("accepted %s", token)
		}
	}
}

func TestPartialPNGRecovery(t *testing.T) {
	good := chunk("tEXt", "workflow\x00"+api)
	crc := chunk("tEXt", "prompt\x00"+ui)
	crc[len(crc)-1] ^= 1
	for _, bad := range [][]byte{crc, chunk("tEXt", "prompt\x00"+ui+" trailing"), chunk("zTXt", "prompt\x00\x00oops"), chunk("iTXt", "prompt\x00\x01"), chunk("tEXt", "prompt\x00\xff")} {
		for _, data := range [][]byte{fixture(t, bad, good), fixture(t, good, bad)} {
			names, partial, err := ReadWithStatus(file(t, ".png", data))
			if err != nil || !partial || !slices.Equal(names, []string{"Pastel.safetensors"}) {
				t.Fatalf("names=%v partial=%v err=%v", names, partial, err)
			}
		}
	}
	reverse := fixture(t, chunk("tEXt", "prompt\x00"+api), chunk("tEXt", "workflow\x00{"))
	if names, partial, err := ReadWithStatus(file(t, ".png", reverse)); err != nil || !partial || len(names) != 1 {
		t.Fatal("lost prompt")
	}
	over := chunk("zTXt", "prompt\x00\x00"+deflate(strings.Repeat(" ", maxMetadata)+ui))
	if _, _, err := ReadWithStatus(file(t, ".png", fixture(t, good, over))); err != errLimit {
		t.Fatal("bypassed limit")
	}
}
