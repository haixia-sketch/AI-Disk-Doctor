package refs

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
)

type object map[string]any

func obj(v any) object  { a, _ := v.(object); return a }
func array(v any) []any { a, _ := v.([]any); return a }
func text(v any) string { s, _ := v.(string); return s }
func id(v any) string {
	if n, ok := v.(json.Number); ok {
		return n.String()
	}
	return text(v)
}

// Definitions and instance values can occur in either order. Bound both the
// decoded shape and expansion work independently of the byte and name limits.
// Charge containers extra to avoid allocating a large tree of empty objects.
func readValue(d *json.Decoder, depth int, units *int) (any, error) {
	*units += 1
	if depth >= 128 || *units > 1<<20 {
		return nil, errLimit
	}
	tok, err := d.Token()
	if err != nil {
		return nil, err
	}
	switch tok {
	case json.Delim('{'):
		*units += 8
		o := make(object)
		for d.More() {
			key, err := d.Token()
			if err != nil {
				return nil, err
			}
			k, ok := key.(string)
			if !ok {
				return nil, errors.New("invalid workflow object")
			}
			*units += 2
			value, err := readValue(d, depth+1, units)
			if err != nil {
				return nil, err
			}
			o[k] = value
		}
		_, err = d.Token()
		return o, err
	case json.Delim('['):
		*units += 4
		var a []any
		for d.More() {
			value, err := readValue(d, depth+1, units)
			if err != nil {
				return nil, err
			}
			a = append(a, value)
		}
		_, err = d.Token()
		return a, err
	}
	return tok, nil
}

type resolver struct {
	g           *graph
	definitions map[string]object
	stack       map[string]bool
}

func (r *resolver) spend(n int) error {
	r.g.work += n
	if r.g.work > 1<<20 {
		return errLimit
	}
	return nil
}

// Folder labels are descriptive only. Keep in sync with web/inspect.js.
var loaderFolders = map[string]string{
	"CheckpointLoaderSimple":      "checkpoints",
	"CheckpointLoader":            "checkpoints",
	"LoraLoader":                  "loras",
	"LoraLoaderModelOnly":         "loras",
	"Power Lora Loader (rgthree)": "loras",
	"UnetLoaderGGUF":              "diffusion_models",
	"UnetLoaderGGUFAdvanced":      "diffusion_models",
	"UNETLoader":                  "diffusion_models",
	"CLIPLoaderGGUF":              "text_encoders",
	"DualCLIPLoaderGGUF":          "text_encoders",
	"TripleCLIPLoaderGGUF":        "text_encoders",
	"QuadrupleCLIPLoaderGGUF":     "text_encoders",
	"CLIPLoader":                  "text_encoders",
	"DualCLIPLoader":              "text_encoders",
	"TripleCLIPLoader":            "text_encoders",
	"VAELoader":                   "vae",
	"ControlNetLoader":            "controlnet",
	"CLIPVisionLoader":            "clip_vision",
	"UpscaleModelLoader":          "upscale_models",
}

func folder(s string) string {
	if len(s) > 64 {
		return ""
	}
	for _, c := range s {
		if c != '_' && c != '-' && !(c >= '0' && c <= '9') && !(c >= 'a' && c <= 'z') && !(c >= 'A' && c <= 'Z') {
			return ""
		}
	}
	return s
}

func disabled(n object) bool {
	mode, _ := n["mode"].(json.Number)
	m, _ := mode.Float64()
	return m == 2 || m == 4 || n["on"] == false || n["enabled"] == false || n["disabled"] == true
}

// Only elements of a node list can instantiate a named definition. In
// particular a type string in UI state or link metadata cannot activate one.
func (r *resolver) visit(value any, depth int, collect, off bool, dir string, incoming overrides, isNode bool) error {
	if depth >= 128 || r.spend(1) != nil {
		return errLimit
	}
	switch v := value.(type) {
	case string:
		if collect {
			if err := r.spend(len(v) >> 8); err != nil {
				return err
			}
			return r.g.hint(v, off, dir, false)
		}
	case []any:
		for _, child := range v {
			if err := r.visit(child, depth+1, collect, off, dir, nil, false); err != nil {
				return err
			}
		}
	case object:
		off = off || disabled(v)
		api, ui := text(v["class_type"]), text(v["type"])
		if label := loaderFolders[api]; label != "" {
			dir = label
		} else if label := loaderFolders[ui]; label != "" {
			dir = label
		}
		groups := array(obj(v["definitions"])["subgraphs"])
		if len(groups) > 0 {
			if err := r.spend(len(groups)); err != nil {
				return err
			}
			for _, raw := range groups {
				def := obj(raw)
				if key := id(def["id"]); key != "" {
					last := r.definitions[key]
					r.definitions[key] = def
					defer func() {
						if last != nil {
							r.definitions[key] = last
						} else {
							delete(r.definitions, key)
						}
					}()
				}
			}
		}
		var def object
		if isNode && ui != "" {
			def = r.definitions[ui]
		}
		start := len(r.g.found)
		if err := r.spend(len(v)); err != nil {
			return err
		}
		for _, key := range slices.Sorted(maps.Keys(v)) {
			include := collect
			switch key {
			case "widgets_values", "definitions", "properties", "type", "class_type", "url", "directory":
				continue
			case "extra", "links", "groups", "config":
				if _, ok := v["nodes"].([]any); ok {
					continue
				}
			case "nodes":
				nodes, ok := v[key].([]any)
				if !ok {
					break
				}
				for _, child := range nodes {
					if err := r.visit(child, depth+1, false, off, dir, nil, true); err != nil {
						return err
					}
				}
				continue
			case "inputs":
				if api == "" {
					continue
				}
				include = true
			case "text", "positive", "negative", "caption", "description":
				include = false
			}
			if err := r.visit(v[key], depth+1, include, off, dir, nil, false); err != nil {
				return err
			}
		}
		overridden := false
		if ui != "" && ui != "Note" && ui != "MarkdownNote" && ui != "CLIPTextEncode" {
			b, err := r.bind(v, def, incoming)
			if err != nil {
				return err
			}
			overridden = b.overridden
			for _, item := range b.selected {
				if err := r.visit(item, depth+1, true, off, dir, nil, false); err != nil {
					return err
				}
			}
			if def != nil && !r.stack[ui] {
				r.stack[ui] = true
				for i, child := range array(def["nodes"]) {
					if err := r.visit(child, depth+1, false, off, dir, b.outgoing[i], true); err != nil {
						return err
					}
				}
				delete(r.stack, ui)
			}
		}
		// Older inline groups lack an ID. There is no instance to look up.
		for _, raw := range groups {
			if id(obj(raw)["id"]) == "" {
				if err := r.visit(raw, depth+1, false, off, dir, nil, false); err != nil {
					return err
				}
			}
		}
		if ui != "" || api != "" {
			return r.metadata(array(obj(v["properties"])["models"]), start, off, dir, overridden)
		}
	}
	return nil
}

func (r *resolver) metadata(models []any, start int, off bool, dir string, overridden bool) error {
	if len(models) == 0 {
		return nil
	}
	selected := r.g.found[start:]
	if err := r.spend(len(models) + len(selected)); err != nil {
		return err
	}
	hints := make(map[string]string)
	for _, raw := range models {
		m := obj(raw)
		name := text(m["name"])
		if err := r.spend(len(name) >> 8); err != nil {
			return err
		}
		if name == "" {
			continue
		}
		d := folder(text(m["directory"]))
		if len(selected) == 0 && !overridden {
			if d == "" {
				d = dir
			}
			if err := r.g.hint(name, off || disabled(m), d, true); err != nil {
				return err
			}
		} else if d != "" {
			hints[strings.ToLower(name[strings.LastIndexAny(name, "/\\")+1:])] = d
		}
	}
	for i, c := range selected {
		if d := hints[strings.ToLower(c.name)]; d != "" {
			selected[i].dir = d
		}
	}
	return nil
}
