package scan

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
)

const window = 64 << 10

var errChanged = errors.New("file changed during scan")

func (s *scanner) duplicates() {
	bySize := make(map[int64][]int)
	for i, m := range s.report.Models {
		bySize[m.Size] = append(bySize[m.Size], i)
	}
	for size, group := range bySize {
		if len(group) < 2 {
			continue
		}
		if size > 3*window {
			size += 3 * window
		}
		s.p.Total += size * int64(len(group))
	}
	s.p.Phase = "hash"
	s.update(true)
	buffer := make([]byte, 1<<20)
	for size, group := range bySize {
		if s.ctx.Err() != nil {
			return
		}
		if len(group) < 2 {
			continue
		}
		candidates := group
		if size > 3*window {
			// A matching sample only qualifies a file for full verification.
			var matching []int
			for _, ids := range s.groupByHash(group, buffer, true) {
				if len(ids) > 1 {
					matching = append(matching, ids...)
				}
			}
			s.p.Total -= size * int64(len(group)-len(matching))
			candidates = matching
		}
		for digest, ids := range s.groupByHash(candidates, buffer, false) {
			if len(ids) < 2 {
				continue
			}
			// Re-check identity and timestamps after reading all members. A
			// change during another file's hash invalidates this member.
			valid := ids[:0]
			for _, idx := range ids {
				if s.ctx.Err() != nil {
					return
				}
				f, err := s.openUnchanged(idx)
				if err != nil {
					s.warn(s.report.Models[idx].Path, err)
					continue
				}
				f.Close()
				valid = append(valid, idx)
			}
			if len(valid) > 1 {
				for _, idx := range valid {
					s.report.Models[idx].Digest = digest
				}
			}
		}
	}
}

func (s *scanner) groupByHash(ids []int, buffer []byte, sample bool) map[string][]int {
	groups := make(map[string][]int)
	for _, idx := range ids {
		if s.ctx.Err() != nil {
			break
		}
		before := s.p.Hashed
		digest, err := s.hash(idx, buffer, sample)
		if err != nil {
			planned := s.report.Models[idx].Size
			if sample {
				planned = 3 * window
			}
			s.p.Total -= planned - (s.p.Hashed - before)
			s.warn(s.report.Models[idx].Path, err)
			continue
		}
		groups[digest] = append(groups[digest], idx)
	}
	return groups
}

func (s *scanner) openUnchanged(idx int) (*os.File, error) {
	m, snap := &s.report.Models[idx], s.snapshots[idx]
	info, err := os.Lstat(m.Path)
	if err != nil {
		return nil, err
	}
	if isLink(info) || !info.Mode().IsRegular() || info.Size() != m.Size || !info.ModTime().Equal(snap.modified) {
		return nil, errChanged
	}
	f, err := os.Open(m.Path)
	if err != nil {
		return nil, err
	}
	id, links, err := identify(f)
	if err != nil || id != snap.id || links != m.Links {
		f.Close()
		if err != nil {
			return nil, err
		}
		return nil, errChanged
	}
	return f, nil
}

func (s *scanner) hash(idx int, buf []byte, sample bool) (string, error) {
	f, err := s.openUnchanged(idx)
	if err != nil {
		return "", err
	}
	defer f.Close()
	size := s.report.Models[idx].Size
	hash := sha256.New()
	read := func(offset int64, bytes []byte) error {
		if err := s.ctx.Err(); err != nil {
			return err
		}
		n, err := f.ReadAt(bytes, offset)
		s.p.Hashed += int64(n)
		s.update(false)
		if err != nil {
			return err
		}
		hash.Write(bytes)
		return nil
	}
	if sample {
		for _, offset := range []int64{0, (size - window) / 2, size - window} {
			if err := read(offset, buf[:window]); err != nil {
				return "", err
			}
		}
	} else {
		for offset := int64(0); offset < size; {
			n := min(size-offset, int64(len(buf)))
			if err := read(offset, buf[:n]); err != nil {
				return "", err
			}
			offset += n
		}
	}
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	if info.Size() != size || !info.ModTime().Equal(s.snapshots[idx].modified) {
		return "", errChanged
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
