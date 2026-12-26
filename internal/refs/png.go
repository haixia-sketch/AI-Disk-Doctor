package refs

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"strings"
)

var errPNG = errors.New("invalid PNG workflow metadata or chunk framing")

// ReadAt skips the pixels entirely. Only relevant text chunks are checked
// for corruption. Bound both compressed input and inflated metadata per file.
func (g *graph) png(r io.ReaderAt, size int64) error {
	var header [8]byte
	if _, err := r.ReadAt(header[:], 0); err != nil || string(header[:]) != "\x89PNG\r\n\x1a\n" {
		return errPNG
	}
	offset := int64(8)
	budget := int64(maxMetadata)
	valid := false
	var prompt, workflow []candidate
	hasPrompt := false
	var failed error
	for chunk := 0; chunk < 65536; chunk++ {
		if _, err := r.ReadAt(header[:], offset); err != nil {
			return errPNG
		}
		n := int64(binary.BigEndian.Uint32(header[:4]))
		kind := string(header[4:])
		start := offset + 8
		offset = start + n + 4 // includes trailing CRC
		if n > 0x7fffffff || offset > size || (chunk == 0 && (kind != "IHDR" || n != 13)) {
			return errPNG
		}
		switch kind {
		case "IEND":
			if n != 0 {
				return errPNG
			}
			if !valid {
				return failed
			}
			g.partial = failed != nil
			if !g.namesOnly && !hasPrompt {
				g.found = workflow
			} else if hasPrompt && !g.namesOnly {
				// A valid prompt may select zero models. Keep only matching
				// metadata and disabled references from the editing graph.
				dirs := make(map[string]string)
				for _, c := range workflow {
					if c.off && !c.declared {
						g.found = append(g.found, c)
					}
					if c.dir != "" {
						dirs[strings.ToLower(c.name)] = c.dir
					}
				}
				for _, c := range prompt {
					if c.dir == "" {
						c.dir = dirs[strings.ToLower(c.name)]
					}
					g.found = append(g.found, c)
				}
			}
			return nil
		case "tEXt", "zTXt", "iTXt":
			// Other apps can embed large XMP profiles. Skip unrelated keys.
			var key [9]byte
			if _, err := r.ReadAt(key[:min(n, 9)], start); err != nil {
				return errPNG
			}
			k := bytes.IndexByte(key[:min(n, 9)], 0)
			if k < 0 || (string(key[:k]) != "prompt" && string(key[:k]) != "workflow") {
				continue
			}
			budget -= n
			if budget < 0 {
				return errLimit
			}
			data := make([]byte, n+4)
			if _, err := r.ReadAt(data, start); err != nil {
				return errPNG
			}
			crc := crc32.Update(crc32.ChecksumIEEE(header[4:]), crc32.IEEETable, data[:n])
			if crc != binary.BigEndian.Uint32(data[n:]) {
				failed = errPNG
				continue
			}
			// Parse into a separate map. Never keep names from a malformed
			// chunk, even when its first complete object looked valid.
			child := graph{remaining: g.remaining, candidates: g.candidates, work: g.work, prompt: string(key[:k]) == "prompt"}
			err := child.text(kind, data[k+1:n])
			g.remaining, g.candidates, g.work = child.remaining, child.candidates, child.work
			if errors.Is(err, errLimit) {
				return errLimit
			}
			if err != nil {
				failed = err
				continue
			}
			valid = true
			if g.namesOnly {
				g.found = append(g.found, child.found...)
			} else if child.prompt {
				hasPrompt = true
				prompt = append(prompt, child.found...)
			} else {
				workflow = append(workflow, child.found...)
			}
		}
	}
	return errLimit
}

func (g *graph) text(kind string, data []byte) error {
	compressed := false
	switch kind {
	case "zTXt":
		if len(data) < 1 || data[0] != 0 {
			return errPNG
		}
		compressed, data = true, data[1:]
	case "iTXt":
		if len(data) < 2 || data[0] > 1 || data[1] != 0 {
			return errPNG
		}
		compressed, data = data[0] == 1, data[2:]
		for i := 0; i < 2; i++ { // language tag, translated keyword
			end := bytes.IndexByte(data, 0)
			if end < 0 {
				return errPNG
			}
			data = data[end+1:]
		}
	}
	if compressed {
		z, err := zlib.NewReader(bytes.NewReader(data))
		if err != nil {
			return err
		}
		defer z.Close()
		data, err = io.ReadAll(io.LimitReader(z, int64(g.remaining)+1))
		if err != nil {
			g.remaining -= len(data)
			if g.remaining < 0 {
				return errLimit
			}
			return err
		}
	}
	return g.parseEncoded(data, kind != "iTXt")
}
