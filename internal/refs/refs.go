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
	result, err := Inspect(filename)
	return result.Active, result.Partial, err
}

// Result keeps template metadata separate from actual selected values.
// Within one source an active selection takes precedence over a disabled one.
type Result struct {
	Active, Disabled, Declared []string
	Partial                    bool
}

func Inspect(filename string) (Result, error) {
	ext := strings.ToLower(path.Ext(filename))
	if ext != ".png" && ext != ".json" {
		return Result{}, nil
	}
	f, err := os.Open(filename)
	if err != nil {
		return Result{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return Result{}, err
	}
	if !info.Mode().IsRegular() {
		return Result{}, errors.New("not a regular file")
	}
	g := graph{remaining: maxMetadata}
	if ext == ".png" {
		err = g.png(f, info.Size())
	} else if info.Size() > maxMetadata {
		return Result{}, errLimit
	} else {
		var data []byte
		data, err = io.ReadAll(io.LimitReader(f, maxMetadata+1))
		if err == nil {
			err = g.parse(data)
		}
	}
	if err != nil {
		return Result{}, err
	}
	seen := make(map[string]candidate)
	for _, c := range g.found {
		k := strings.ToLower(c.name)
		old, ok := seen[k]
		if !ok || old.declared && !c.declared || !old.declared && old.off && !c.off && !c.declared {
			seen[k] = c
		}
	}
	out := Result{Partial: g.partial}
	for _, c := range seen {
		switch {
		case c.declared:
			out.Declared = append(out.Declared, c.name)
		case c.off:
			out.Disabled = append(out.Disabled, c.name)
		default:
			out.Active = append(out.Active, c.name)
		}
	}
	sort.Strings(out.Active)
	sort.Strings(out.Disabled)
	sort.Strings(out.Declared)
	return out, nil
}

type graph struct {
	found      []candidate
	partial    bool
	remaining  int
	candidates int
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
	if _, err := g.visit(dec, 0, nil, ""); err != nil {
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

// Avoid materializing arbitrary JSON trees. Hold only filename hints until
// an object's type, mode and any per-widget switches have been read.
type candidate struct {
	declared bool
	name     string
	off      bool
}

func (g *graph) visit(dec *json.Decoder, depth int, collect *[]candidate, field string) (any, error) {
	if depth >= 128 {
		return nil, errLimit
	}
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch tok {
	case json.Delim('['):
		if field == "models" {
			field = "descriptor"
		}
		for dec.More() {
			if _, err := g.visit(dec, depth+1, collect, field); err != nil {
				return nil, err
			}
		}
	case json.Delim('{'):
		var apiType, uiType string
		var inputs, widgets, declared []candidate
		start := len(g.found)
		at := 0
		if collect != nil {
			at = len(*collect)
		}
		off := false
		for dec.More() {
			key, err := dec.Token()
			if err != nil {
				return nil, err
			}
			dest := collect
			scope := ""
			switch key {
			case "inputs":
				dest = &inputs
			case "widgets_values":
				dest = &widgets
			case "properties":
				dest = &declared
				scope = "properties"
			case "models":
				if field == "properties" {
					scope = "models"
				}
			case "text", "positive", "negative", "caption", "description", "url", "directory", "type", "class_type":
				dest = nil
			}
			if field == "properties" && key != "models" || field == "descriptor" && key != "name" ||
				field == "models" {
				dest = nil
			}
			value, err := g.visit(dec, depth+1, dest, scope)
			if err != nil {
				return nil, err
			}
			switch key {
			case "class_type":
				apiType, _ = value.(string)
			case "type":
				uiType, _ = value.(string)
			case "mode":
				if n, ok := value.(json.Number); ok {
					mode, _ := n.Float64()
					off = off || mode == 2 || mode == 4
				}
			case "on", "enabled":
				off = off || value == false
			case "disabled":
				off = off || value == true
			}
		}
		if apiType != "" {
			g.found = append(g.found, inputs...)
		}
		if uiType != "" && uiType != "Note" && uiType != "MarkdownNote" && uiType != "CLIPTextEncode" {
			g.found = append(g.found, widgets...)
		}
		// A template may still describe the original model after a user
		// has changed the widget. Never turn declarations into requirements.
		if (uiType != "" || apiType != "") && len(g.found) == start {
			for _, c := range declared {
				c.declared = true
				g.found = append(g.found, c)
			}
		}
		if off {
			for i := start; i < len(g.found); i++ {
				g.found[i].off = true
			}
			if collect != nil {
				for i := at; i < len(*collect); i++ {
					(*collect)[i].off = true
				}
			}
		}
	default:
		if s, ok := tok.(string); ok && collect != nil && field == "" && IsModel(s) && !strings.Contains(s, "://") && !strings.ContainsAny(s, "\x00\r\n") {
			name := s[strings.LastIndexAny(s, "/\\")+1:]
			if len(name) <= 1024 && name != path.Ext(name) {
				g.candidates++
				if g.candidates > 16384 {
					return nil, errLimit
				}
				*collect = append(*collect, candidate{name: strings.Clone(name)})
			}
		}
		return tok, nil
	}
	_, err = dec.Token()
	return nil, err
}
