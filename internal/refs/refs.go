// Package refs finds filename hints in ComfyUI graphs. It never runs nodes,
// opens model paths from metadata or interprets a match as proof of use.
package refs

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path"
	"sort"
	"strings"
	"unicode/utf8"
)

const maxMetadata = 8 << 20

// MaxJSONBytes lets the directory scanner exclude oversized JSON before queueing it.
const MaxJSONBytes = maxMetadata

var errLimit = errors.New("workflow metadata exceeds scan limits")

// IsModel reports whether name ends in a recognized model-like extension.
// Some formats, notably .bin, can also contain unrelated data.
func IsModel(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".safetensors", ".gguf", ".ggml", ".ckpt", ".pt", ".pth",
		".bin", ".onnx", ".tflite", ".pb", ".sft", ".pkl", ".pt2", ".mlmodel":
		return true
	}
	return false
}

// Read returns case-preserving basenames, deduplicated case-insensitively.
// An ordinary PNG or unrelated JSON file yields no names and no error.
func Read(filename string) ([]string, error) {
	names, _, err := ReadWithStatus(filename)
	return names, err
}

// ReadWithStatus distinguishes a partially recovered PNG from a failed file.
func ReadWithStatus(filename string) ([]string, bool, error) {
	ext := strings.ToLower(path.Ext(filename))
	if ext != ".png" && ext != ".json" {
		return nil, false, nil
	}
	f, err := os.Open(filename)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, false, err
	}
	if !info.Mode().IsRegular() {
		return nil, false, errors.New("not a regular file")
	}
	g := graph{remaining: maxMetadata, seen: make(map[string]string)}
	if ext == ".png" {
		err = g.png(f, info.Size())
	} else if info.Size() > maxMetadata {
		return nil, false, errLimit
	} else {
		var data []byte
		data, err = io.ReadAll(io.LimitReader(f, maxMetadata+1))
		if err == nil {
			err = g.parse(data)
		}
	}
	if err != nil {
		return nil, false, err
	}
	var names []string
	for _, name := range g.seen {
		names = append(names, name)
	}
	sort.Strings(names)
	return names, g.partial, nil
}

type graph struct {
	partial    bool
	remaining  int
	candidates int
	seen       map[string]string
}

func (g *graph) parse(data []byte) error {
	return g.parseEncoded(data, false)
}

func (g *graph) parseEncoded(data []byte, latinFallback bool) error {
	g.remaining -= len(data)
	if g.remaining < 0 {
		return errLimit
	}
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	if !utf8.Valid(data) {
		if !latinFallback {
			return errors.New("invalid UTF-8 workflow metadata")
		}
		// tEXt and zTXt are Latin-1 in PNG, but many producers emit UTF-8.
		// Charge the original inflated bytes against the per-file budget.
		utf := make([]byte, 0, len(data))
		for _, b := range data {
			utf = utf8.AppendRune(utf, rune(b))
		}
		data = utf
	}
	data = normalizeNumbers(data)
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if _, err := g.visit(dec, 0, nil); err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		return errors.New("unexpected data after workflow")
	}
	return nil
}

// Python serializers sometimes emit bare non-finite values. Never rewrite
// inside JSON strings (including escaped quotes), keys or larger tokens.
func normalizeNumbers(data []byte) []byte {
	var out []byte
	last := 0
	quoted := false
	for i := 0; i < len(data); i++ {
		if quoted {
			switch data[i] {
			case '\\':
				i++
			case '"':
				quoted = false
			}
			continue
		}
		if data[i] == '"' {
			quoted = true
			continue
		}
		var token string
		switch data[i] {
		case 'N':
			token = "NaN"
		case '-':
			token = "-Infinity"
		case 'I':
			token = "Infinity"
		default:
			continue
		}
		end := i + len(token)
		if end > len(data) || string(data[i:end]) != token {
			continue
		}
		if i > 0 && !strings.ContainsRune("[:, \r\n\t", rune(data[i-1])) {
			continue
		}
		if end < len(data) && !strings.ContainsRune(",]} \r\n\t", rune(data[end])) {
			continue
		}
		if out == nil {
			out = make([]byte, 0, len(data))
		}
		out = append(out, data[last:i]...)
		out = append(out, "null"...)
		last = end
		i = end - 1
	}
	if last == 0 {
		return data
	}
	return append(out, data[last:]...)
}

// Stream tokens to avoid materializing large maps or arrays. Node fields can
// arrive in either order, so defer accepting names until the object closes.
func (g *graph) visit(dec *json.Decoder, depth int, collect *[]string) (string, error) {
	if depth >= 128 {
		return "", errLimit
	}
	tok, err := dec.Token()
	if err != nil {
		return "", err
	}
	if s, ok := tok.(string); ok {
		if collect != nil && IsModel(s) && !strings.Contains(s, "://") && !strings.ContainsAny(s, "\x00\r\n") {
			name := s[strings.LastIndexAny(s, "/\\")+1:]
			if len(name) <= 1024 && name != path.Ext(name) {
				g.candidates++
				if g.candidates > 16384 {
					return "", errLimit
				}
				*collect = append(*collect, strings.Clone(name))
			}
		}
		return s, nil
	}
	switch tok {
	case json.Delim('['):
		for dec.More() {
			if _, err := g.visit(dec, depth+1, collect); err != nil {
				return "", err
			}
		}
	case json.Delim('{'):
		var apiType, uiType string
		var inputs, widgets []string
		for dec.More() {
			key, err := dec.Token()
			if err != nil {
				return "", err
			}
			dest := collect
			switch key {
			case "inputs":
				dest = &inputs
			case "widgets_values":
				dest = &widgets
			case "text", "positive", "negative", "caption", "description":
				dest = nil
			}
			value, err := g.visit(dec, depth+1, dest)
			if err != nil {
				return "", err
			}
			switch key {
			case "class_type":
				apiType = value
			case "type":
				uiType = value
			}
		}
		if apiType != "" {
			g.add(inputs)
		}
		if uiType != "" && uiType != "Note" && uiType != "MarkdownNote" && uiType != "CLIPTextEncode" {
			g.add(widgets)
		}
	default:
		return "", nil
	}
	_, err = dec.Token() // closing bracket or brace
	return "", err
}

func (g *graph) add(names []string) {
	for _, name := range names {
		k := strings.ToLower(name)
		if _, ok := g.seen[k]; !ok {
			g.seen[k] = name
		}
	}
}
