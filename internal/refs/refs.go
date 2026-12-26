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

// Read is the legacy filename-only reader. It includes hints from both PNG
// chunks. Use Inspect or ReadWithStatus to determine required models.
// An ordinary PNG or unrelated JSON file yields no names and no error.
func Read(filename string) ([]string, error) {
	r, err := inspect(filename, true)
	return r.Active, err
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
	// Directories holds display hints for active basenames, never paths to open.
	Directories map[string]string
	Partial     bool
}

func Inspect(filename string) (Result, error) {
	return inspect(filename, false)
}

func inspect(filename string, namesOnly bool) (Result, error) {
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
	g := graph{remaining: maxMetadata, namesOnly: namesOnly}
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
		} else if old.off == c.off && old.declared == c.declared && old.dir == "" && c.dir != "" {
			old.dir = c.dir
			seen[k] = old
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
			if c.dir != "" {
				if out.Directories == nil {
					out.Directories = make(map[string]string)
				}
				out.Directories[c.name] = c.dir
			}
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
	namesOnly  bool
	prompt     bool
	work       int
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
	root, err := readValue(dec, 0, new(int))
	if err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		return errors.New("unexpected data after workflow")
	}
	if g.prompt && obj(root) == nil {
		return errors.New("invalid PNG prompt")
	}
	w := resolver{g: g, definitions: make(map[string]object), stack: make(map[string]bool)}
	return w.visit(root, 0, false, false, "", nil, false)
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

type candidate struct {
	name, dir     string
	off, declared bool
}

func (g *graph) hint(s string, off bool, dir string, declared bool) error {
	if !IsModel(s) || strings.Contains(s, "://") || strings.ContainsAny(s, "\x00\r\n") {
		return nil
	}
	name := s[strings.LastIndexAny(s, "/\\")+1:]
	if len(name) > 1024 || name == path.Ext(name) {
		return nil
	}
	g.candidates++
	if g.candidates > 16384 {
		return errLimit
	}
	g.found = append(g.found, candidate{name: strings.Clone(name), dir: dir, off: off, declared: declared})
	return nil
}
