// Package scan inventories local model files. It never modifies scanned data.
package scan

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"aidiskdoctor/internal/refs"
)

type Progress struct {
	Phase   string `json:"phase"`
	Files   int    `json:"files"`
	Models  int    `json:"models"`
	Bytes   int64  `json:"bytes"`
	Read    int    `json:"read"`
	Sources int    `json:"sources"` // PNG and JSON candidates
	Hashed  int64  `json:"hashed"`
	Total   int64  `json:"total"`
}

type Report struct {
	OllamaExtras    []Model   `json:"ollamaExtras,omitempty"`
	CacheJSON       int       `json:"cacheJson"`
	LargeJSON       int       `json:"largeJson"`
	Partial         int       `json:"partial"`
	PartialExamples []string  `json:"partialExamples,omitempty"`
	Models          []Model   `json:"models"`
	Files           int       `json:"files"`
	Sources         int       `json:"sources"` // files containing model references
	Skipped         int       `json:"skipped"`
	Warnings        []string  `json:"warnings"`
	Missing         []Missing `json:"missing"`
}

type Missing struct {
	Name     string   `json:"name"`
	Count    int      `json:"count"`
	Examples []string `json:"examples"`
}

// Model represents one physical file. Links includes hard links outside the
// selected directories. Digest is present only for verified duplicate groups.
type Model struct {
	DisabledRefs     int      `json:"disabledRefs,omitempty"`
	DisabledExamples []string `json:"disabledExamples,omitempty"`
	Roles            []string `json:"roles,omitempty"`
	Labels           []string `json:"labels,omitempty"`
	SnapshotNames    []string `json:"snapshotNames,omitempty"`
	Path             string   `json:"path"`
	Size             int64    `json:"size"`
	App              string   `json:"app"`
	Links            int      `json:"links"`
	Aliases          []string `json:"aliases"`
	Digest           string   `json:"digest"`
	Refs             int      `json:"refs"`
	Examples         []string `json:"examples"`
}

const (
	maxPaths    = 250_000 // separately for models and metadata sources
	maxMissing  = 100_000
	maxWarnings = 12
	maxDepth    = 256
)

type identity struct{ volume, index uint64 }
type snapshot struct {
	id       identity
	modified time.Time
}

type scanner struct {
	hfRoots    []string
	cache      cacheIndex
	ctx        context.Context
	progress   func(Progress)
	lastUpdate time.Time
	p          Progress
	report     Report
	files      map[identity]int
	snapshots  []snapshot
	sources    []string
	modelPaths int
}

// Run reads the supplied directory trees and returns a point-in-time inventory.
// The progress callback runs synchronously. Cancellation discards partial data.
func Run(ctx context.Context, roots []string, progress func(Progress)) (Report, error) {
	s := &scanner{
		hfRoots: hfCacheRoots(),
		ctx:     ctx, progress: progress, p: Progress{Phase: "walk"},
		files:  make(map[identity]int),
		report: Report{Models: []Model{}, Warnings: []string{}, Missing: []Missing{}},
	}
	s.update(true)
	var dirs []string
	for _, path := range roots {
		if err := ctx.Err(); err != nil {
			return Report{}, err
		}
		if path == "" {
			continue
		}
		root, err := filepath.Abs(path)
		if err != nil {
			s.warn(path, err)
			continue
		}
		info, err := os.Lstat(root)
		if err != nil {
			s.warn(root, err)
			continue
		}
		if !info.IsDir() || isLink(info) {
			s.warn(root, errors.New("expected a directory, not a link or file"))
			continue
		}
		dirs = append(dirs, root)
	}
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	if len(dirs) == 0 {
		return Report{}, errors.New("choose at least one accessible directory")
	}
	// A shorter parent path always comes before its descendants.
	sort.Slice(dirs, func(i, j int) bool { return len(dirs[i]) < len(dirs[j]) })
	var walked []string
	for _, root := range dirs {
		if covered(root, walked) {
			continue
		}
		if s.walk(root, 0) {
			walked = append(walked, root)
		}
		if err := ctx.Err(); err != nil {
			return Report{}, err
		}
	}
	if len(walked) == 0 {
		return Report{}, errors.New("no selected directory could be read")
	}
	s.nameModels()
	s.references()
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	s.duplicates()
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	s.update(true)
	s.report.Files = s.p.Files
	sort.Slice(s.report.Models, func(i, j int) bool {
		a, b := &s.report.Models[i], &s.report.Models[j]
		if a.Size == b.Size {
			return a.Path < b.Path
		}
		return a.Size > b.Size
	})
	return s.report, nil
}

func covered(path string, walked []string) bool {
	for _, parent := range walked {
		rel, err := filepath.Rel(parent, path)
		if err == nil && filepath.IsLocal(rel) {
			return true
		}
	}
	return false
}

func (s *scanner) update(force bool) {
	if s.progress == nil || (!force && time.Since(s.lastUpdate) < 100*time.Millisecond) {
		return
	}
	s.lastUpdate = time.Now()
	s.progress(s.p)
}

func (s *scanner) warn(path string, err error) {
	s.report.Skipped++
	if len(s.report.Warnings) < maxWarnings {
		if e, ok := err.(*os.PathError); ok && e.Path == path {
			err = e.Err
		}
		s.report.Warnings = append(s.report.Warnings, fmt.Sprintf("%s: %v", path, err))
	}
}

// Batching avoids loading an entire directory of generated images into RAM.
func (s *scanner) walk(dir string, depth int) bool {
	if depth > maxDepth {
		s.warn(dir, errors.New("directory depth limit reached"))
		return false
	}
	f, err := os.Open(dir)
	if err != nil {
		s.warn(dir, err)
		return false
	}
	defer f.Close()
	for {
		entries, readErr := f.ReadDir(128)
		for _, entry := range entries {
			if s.ctx.Err() != nil {
				return false
			}
			s.update(false)
			path := filepath.Join(dir, entry.Name())
			isJSON := strings.EqualFold(filepath.Ext(entry.Name()), ".json")
			if isJSON && !entry.IsDir() && s.cacheJSON(path) {
				s.report.CacheJSON++
				if entry.Type().IsRegular() {
					s.p.Files++
				}
				continue
			}
			if entry.Type()&os.ModeSymlink != 0 {
				s.snapshotLink(path)
				s.report.Skipped++
				continue
			}
			if entry.IsDir() {
				switch strings.ToLower(entry.Name()) {
				case ".git", ".venv", "venv", "node_modules", "__pycache__":
					s.report.Skipped++
					continue
				}
				info, err := entry.Info()
				if err != nil {
					s.warn(path, err)
					continue
				}
				if isLink(info) {
					s.report.Skipped++
					continue
				}
				s.walk(path, depth+1)
				continue
			}
			if !entry.Type().IsRegular() {
				s.report.Skipped++
				continue
			}
			s.p.Files++
			if root, tag := manifestLocation(path); tag != "" {
				s.manifest(path, root, tag)
				continue
			}
			switch strings.ToLower(filepath.Ext(entry.Name())) {
			case ".png", ".json":
				if isJSON {
					info, err := entry.Info()
					if err != nil {
						s.warn(path, err)
						continue
					}
					if info.Size() > refs.MaxJSONBytes {
						s.report.LargeJSON++
						continue
					}
				}
				if len(s.sources) >= maxPaths {
					s.warn(path, errors.New("metadata file limit reached"))
					continue
				}
				s.sources = append(s.sources, path)
				s.p.Sources++
			default:
				if app := classify(path); app != "" {
					s.addModel(path, app)
				}
			}
		}
		if readErr == io.EOF {
			return true
		}
		if readErr != nil {
			s.warn(dir, readErr)
			return false
		}
	}
}

func (s *scanner) addModel(path, app string) {
	if s.modelPaths >= maxPaths {
		s.warn(path, errors.New("model file limit reached"))
		return
	}
	info, err := os.Lstat(path)
	if err != nil {
		s.warn(path, err)
		return
	}
	if isLink(info) || !info.Mode().IsRegular() || info.Size() == 0 {
		s.report.Skipped++
		return
	}
	f, err := os.Open(path)
	if err != nil {
		s.warn(path, err)
		return
	}
	defer f.Close()
	id, links, err := identify(f)
	if err != nil {
		s.warn(path, err)
		return
	}
	s.modelPaths++
	if i, ok := s.files[id]; ok {
		m := &s.report.Models[i]
		if path < m.Path {
			path, m.Path, m.App = m.Path, path, app
		}
		m.Aliases = append(m.Aliases, path)
		return
	}
	s.files[id] = len(s.report.Models)
	s.snapshots = append(s.snapshots, snapshot{id, info.ModTime()})
	s.report.Models = append(s.report.Models, Model{
		Path: path, Size: info.Size(), App: app, Links: links, Aliases: []string{}, Examples: []string{},
	})
	s.p.Models++
	s.p.Bytes += info.Size()
}

func (s *scanner) references() {
	if len(s.sources) == 0 {
		return
	}
	s.p.Phase = "refs"
	s.update(true)
	byName := make(map[string][]int)
	for i, model := range s.report.Models {
		if s.ctx.Err() != nil {
			return
		}
		add := func(path string) {
			key := strings.ToLower(filepath.Base(path))
			byName[key] = append(byName[key], i)
		}
		add(model.Path)
		for _, name := range model.SnapshotNames {
			add(name)
		}
		for _, path := range model.Aliases {
			add(path)
		}
	}
	missing := make(map[string]int)
	for _, path := range s.sources {
		if s.ctx.Err() != nil {
			return
		}
		s.update(false)
		s.p.Read++
		info, err := os.Lstat(path)
		if err != nil {
			s.warn(path, err)
			continue
		}
		if isLink(info) || !info.Mode().IsRegular() {
			s.report.Skipped++
			continue
		}
		result, err := refs.Inspect(path)
		if err != nil {
			s.warn(path, err)
			continue
		}
		if result.Partial {
			s.report.Partial++
			if len(s.report.PartialExamples) < 5 {
				s.report.PartialExamples = append(s.report.PartialExamples, path)
			}
		}
		if len(result.Active) == 0 && len(result.Disabled) == 0 {
			continue
		}
		s.report.Sources++
		// Count a source once per physical model, even if it names aliases.
		seen := make(map[int]bool)
		for _, name := range result.Active {
			key := strings.ToLower(name)
			matches := byName[key]
			if len(matches) == 0 {
				idx, ok := missing[key]
				if !ok {
					if len(missing) >= maxMissing {
						s.warn(path, errors.New("missing name limit reached"))
						continue
					}
					idx = len(s.report.Missing)
					missing[key] = idx
					s.report.Missing = append(s.report.Missing, Missing{Name: name})
				}
				entry := &s.report.Missing[idx]
				entry.Count++
				if len(entry.Examples) < 5 {
					entry.Examples = append(entry.Examples, path)
				}
				continue
			}
			for _, idx := range matches {
				if seen[idx] {
					continue
				}
				seen[idx] = true
				m := &s.report.Models[idx]
				m.Refs++
				if len(m.Examples) < 5 {
					m.Examples = append(m.Examples, path)
				}
			}
		}
		for _, name := range result.Disabled {
			for _, idx := range byName[strings.ToLower(name)] {
				if seen[idx] {
					continue
				}
				seen[idx] = true
				m := &s.report.Models[idx]
				m.DisabledRefs++
				if len(m.DisabledExamples) < 5 {
					m.DisabledExamples = append(m.DisabledExamples, path)
				}
			}
		}
	}
	s.update(true)
	sort.Slice(s.report.Missing, func(i, j int) bool {
		a, b := s.report.Missing[i], s.report.Missing[j]
		if a.Count == b.Count {
			return a.Name < b.Name
		}
		return a.Count > b.Count
	})
}
