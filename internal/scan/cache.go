package scan

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"aidiskdoctor/internal/refs"
)

// Keys are literal paths inside the scanned trees. A manifest or symlink is
// only a naming hint: its contents are never opened as a new file path.
type cacheIndex struct {
	roles   map[string]map[string]bool
	labels  map[string]map[string]bool
	count   int
	limited bool
}

// Hub caches can contain large tokenizer metadata and ordinary JSON config.
// Match by directory components, never by a common filename alone.
func hfCacheRoots() []string {
	var roots []string
	for _, name := range []string{"HF_HUB_CACHE", "HUGGINGFACE_HUB_CACHE", "TRANSFORMERS_CACHE", "HF_DATASETS_CACHE", "HF_HOME"} {
		if v := os.Getenv(name); filepath.IsAbs(v) && filepath.Dir(v) != filepath.Clean(v) {
			if name == "HF_HOME" {
				for _, sub := range []string{"hub", "datasets", "transformers"} {
					roots = append(roots, filepath.Join(v, sub))
				}
			} else {
				roots = append(roots, filepath.Clean(v))
			}
		}
	}
	return roots
}

func (s *scanner) cacheJSON(path string) bool {
	dir := filepath.Dir(path)
	parts := strings.Split(strings.ToLower(filepath.ToSlash(dir)), "/")
	for i, d := range parts {
		if i+1 < len(parts) && (strings.HasPrefix(d, "models--") || strings.HasPrefix(d, "datasets--") || strings.HasPrefix(d, "spaces--")) &&
			(parts[i+1] == "snapshots" || parts[i+1] == "blobs" || parts[i+1] == ".no_exist") {
			return true
		}
	}
	// A cache root can double as a user's entire AI workspace. Outside
	// a recognizable repo layout, exclude only known metadata filenames
	// directly in a cache root, never a whole subtree.
	switch strings.ToLower(filepath.Base(path)) {
	case "tokenizer.json", "tokenizer_config.json", "vocab.json", "special_tokens_map.json", "generation_config.json", "model.safetensors.index.json", "pytorch_model.bin.index.json":
		last := parts[len(parts)-1]
		if last == "huggingface" || last == ".huggingface" ||
			(len(parts) > 1 && (last == "hub" || last == "datasets" || last == "transformers") && strings.TrimPrefix(parts[len(parts)-2], ".") == "huggingface") {
			return true
		}
		for _, root := range s.hfRoots {
			if rel, err := filepath.Rel(root, dir); err == nil && rel == "." {
				return true
			}
		}
	}
	return false
}

func (s *scanner) indexLabel(path, label string) {
	if len(label) > 1024 || label == "" {
		return
	}
	if s.cache.count >= maxPaths {
		if !s.cache.limited {
			s.warn(path, errors.New("cache name limit reached"))
			s.cache.limited = true
		}
		return
	}
	if s.cache.labels == nil {
		s.cache.labels = make(map[string]map[string]bool)
	}
	if s.cache.labels[path] == nil {
		s.cache.labels[path] = make(map[string]bool)
	}
	if !s.cache.labels[path][label] {
		s.cache.labels[path][label] = true
		s.cache.count++
	}
}

func manifestLocation(path string) (root, tag string) {
	parts := strings.Split(filepath.ToSlash(path), "/")
	n := len(parts)
	// manifests/<registry>/<namespace>/<model>/<tag>
	if n < 5 || !strings.EqualFold(parts[n-5], "manifests") {
		return "", ""
	}
	registry, ns, model, version := parts[n-4], parts[n-3], parts[n-2], parts[n-1]
	if registry == "" || ns == "" || model == "" || version == "" {
		return "", ""
	}
	tag = model + ":" + version
	if ns != "library" {
		tag = ns + "/" + tag
	}
	if registry != "registry.ollama.ai" {
		tag = registry + "/" + tag
	}
	for range 5 {
		path = filepath.Dir(path)
	}
	return path, tag
}

func (s *scanner) manifest(path, root, tag string) {
	const limit = 2 << 20
	st, err := os.Lstat(path)
	if err != nil {
		s.warn(path, err)
		return
	}
	if isLink(st) || !st.Mode().IsRegular() {
		s.report.Skipped++
		return
	}
	if st.Size() > limit {
		s.warn(path, errors.New("Ollama manifest over 2 MiB"))
		return
	}
	f, err := os.Open(path)
	if err != nil {
		s.warn(path, err)
		return
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		s.warn(path, err)
		return
	}
	type descriptor struct {
		MediaType string `json:"mediaType"`
		Digest    string `json:"digest"`
	}
	var manifest struct {
		Layers []descriptor `json:"layers"`
		Config descriptor   `json:"config"`
	}
	if len(b) > limit || json.Unmarshal(b, &manifest) != nil {
		s.warn(path, errors.New("invalid Ollama manifest"))
		return
	}
	for i, layer := range append(manifest.Layers, manifest.Config) {
		d, ok := strings.CutPrefix(strings.ToLower(layer.Digest), "sha256:")
		if !ok || !validHash(d, 64) {
			continue
		}
		key := filepath.Join(root, "blobs", "sha256-"+d)
		s.indexLabel(key, tag)
		if !s.cache.labels[key][tag] {
			continue
		}
		role, known := strings.CutPrefix(layer.MediaType, "application/vnd.ollama.image.")
		if i == len(manifest.Layers) {
			role = "config"
		} else if !known {
			role = "unknown"
		} else {
			switch role {
			case "model", "adapter", "projector", "license", "template", "params", "system", "messages", "prompt":
			default:
				role = "unknown"
			}
		}
		if s.cache.roles == nil {
			s.cache.roles = make(map[string]map[string]bool)
		}
		if s.cache.roles[key] == nil {
			s.cache.roles[key] = make(map[string]bool)
		}
		s.cache.roles[key][role] = true
	}
}

func hfRepoName(repo string) string {
	name := filepath.Base(repo)
	if !strings.HasPrefix(name, "models--") {
		return ""
	}
	return strings.ReplaceAll(strings.TrimPrefix(name, "models--"), "--", "/")
}

func (s *scanner) snapshotLink(path string) {
	if !refs.IsModel(filepath.Base(path)) {
		return
	}
	dir := filepath.Dir(path)
	for dir != filepath.Dir(dir) && filepath.Base(dir) != "snapshots" {
		dir = filepath.Dir(dir)
	}
	if filepath.Base(dir) != "snapshots" {
		return
	}
	repo := filepath.Dir(dir)
	if hfRepoName(repo) == "" {
		return
	}
	target, err := os.Readlink(path)
	if err != nil {
		return
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(path), target)
	}
	// Compare path strings only, even for links pointing outside the scan.
	target = filepath.Clean(target)
	if filepath.Dir(target) != filepath.Join(repo, "blobs") {
		return
	}
	digest := filepath.Base(target)
	if validHash(strings.ToLower(digest), 64) || validHash(strings.ToLower(digest), 40) {
		s.indexLabel(target, filepath.Base(path))
	}
}

func (s *scanner) nameModels() {
	kept := 0
	for i := range s.report.Models {
		if s.ctx.Err() != nil {
			return
		}
		m := &s.report.Models[i]
		labels, names := map[string]bool{}, map[string]bool{}
		roles := map[string]bool{}
		// Keep any file with an ambiguous or non-Ollama alias. Only
		// positively identified auxiliary blobs leave the model inventory.
		auxiliary := true
		visit := func(path string) {
			dir := filepath.Dir(path)
			if !strings.EqualFold(filepath.Base(dir), "blobs") {
				auxiliary = false
				return
			}
			key := filepath.Join(dir, strings.ToLower(filepath.Base(path)))
			if repo := hfRepoName(filepath.Dir(dir)); repo != "" {
				auxiliary = false
				labels[repo] = true
				for name := range s.cache.labels[path] {
					names[name] = true
				}
			} else {
				if len(s.cache.roles[key]) == 0 {
					auxiliary = false
				}
				for role := range s.cache.roles[key] {
					roles[role] = true
					switch role {
					case "model", "adapter", "projector", "unknown":
						auxiliary = false
					}
				}
				for tag := range s.cache.labels[key] {
					labels[tag] = true
				}
			}
		}
		visit(m.Path)
		for _, alias := range m.Aliases {
			visit(alias)
		}
		for tag := range labels {
			m.Labels = append(m.Labels, tag)
		}
		for name := range names {
			m.SnapshotNames = append(m.SnapshotNames, name)
		}
		sort.Strings(m.Labels)
		sort.Strings(m.SnapshotNames)
		for role := range roles {
			m.Roles = append(m.Roles, role)
		}
		sort.Strings(m.Roles)
		if auxiliary {
			s.report.OllamaExtras = append(s.report.OllamaExtras, *m)
			s.p.Models--
			s.p.Bytes -= m.Size
			continue
		}
		s.report.Models[kept] = *m
		s.snapshots[kept] = s.snapshots[i]
		kept++
	}
	s.report.Models = s.report.Models[:kept]
	s.snapshots = s.snapshots[:kept]
	sort.Slice(s.report.OllamaExtras, func(i, j int) bool { return s.report.OllamaExtras[i].Path < s.report.OllamaExtras[j].Path })
}
