package gltfvalidate

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

const (
	chunkJSON = 0x4E4F534A // "JSON"
	chunkBIN  = 0x004E4942 // "BIN\0"
)

func chunkName(t uint32) string {
	switch t {
	case chunkJSON:
		return "JSON"
	case chunkBIN:
		return "BIN"
	}
	return fmt.Sprintf("0x%08x", t)
}

// readGLB checks the GLB container and returns its JSON chunk, keeping the BIN chunk for buffers[0]; it returns nil when there is no JSON to read.
func (c *checker) readGLB(data []byte) []byte {
	if len(data) < 12 {
		c.addAt("GLB_UNEXPECTED_END_OF_HEADER", int64(len(data)))
		return nil
	}
	if magic := binary.LittleEndian.Uint32(data); magic != glbMagic {
		c.addAt("GLB_INVALID_MAGIC", 0, magic)
		return nil
	}
	if version := binary.LittleEndian.Uint32(data[4:]); version != 2 {
		c.addAt("GLB_INVALID_VERSION", 4, version)
		return nil
	}
	length := int64(binary.LittleEndian.Uint32(data[8:]))
	end := int64(len(data))
	switch {
	case length < 20:
		c.addAt("GLB_LENGTH_TOO_SMALL", 8, length)
	case length > end:
		c.addAt("GLB_LENGTH_MISMATCH", 8, length, end)
	case length < end:
		c.addAt("GLB_EXTRA_DATA", length)
		end = length
	}

	var jsonData []byte
	seenJSON, seenBIN := false, false
	off := int64(12)
	for i := 0; off < end; i++ {
		if end-off < 8 {
			c.addAt("GLB_UNEXPECTED_END_OF_CHUNK_HEADER", off)
			break
		}
		clen := int64(binary.LittleEndian.Uint32(data[off:]))
		ctype := binary.LittleEndian.Uint32(data[off+4:])
		name := chunkName(ctype)
		if clen%4 != 0 {
			c.addAt("GLB_CHUNK_LENGTH_UNALIGNED", off, name)
		}
		start := off + 8
		stop := start + clen
		if stop > end {
			// Past the declared length the chunk is too big; past the end of a file shorter than its declared length, the file was cut short.
			if length > int64(len(data)) {
				c.addAt("GLB_UNEXPECTED_END_OF_CHUNK_DATA", start)
			} else {
				c.addAt("GLB_CHUNK_TOO_BIG", off, name, clen)
			}
			stop = end
		}
		chunk := data[start:stop]
		if i == 0 && ctype != chunkJSON {
			c.addAt("GLB_UNEXPECTED_FIRST_CHUNK", off, name)
		}
		switch ctype {
		case chunkJSON:
			switch {
			case seenJSON:
				c.addAt("GLB_DUPLICATE_CHUNK", off, name)
			case clen == 0:
				c.addAt("GLB_EMPTY_CHUNK", off, name)
				seenJSON = true
			case i == 0:
				seenJSON = true
				jsonData = c.trimJSONPadding(chunk, start)
			}
		case chunkBIN:
			switch {
			case seenBIN:
				c.addAt("GLB_DUPLICATE_CHUNK", off, name)
			case i != 1:
				c.addAt("GLB_UNEXPECTED_BIN_CHUNK", off)
			default:
				seenBIN = true
				if clen == 0 {
					c.addAt("GLB_EMPTY_BIN_CHUNK", off)
				} else {
					c.bin, c.hasBin = chunk, true
				}
			}
		default:
			c.addAt("GLB_UNKNOWN_CHUNK_TYPE", off, name)
		}
		off = stop
	}
	if !seenJSON && off == 12 && end >= 12 {
		c.addAt("GLB_UNEXPECTED_END_OF_CHUNK_HEADER", 12)
	}
	return jsonData
}

// trimJSONPadding strips the NUL bytes a writer padded the JSON chunk with, which is not JSON whitespace, reporting it once, so the rest of the JSON is still checked.
func (c *checker) trimJSONPadding(chunk []byte, start int64) []byte {
	trimmed := bytes.TrimRight(chunk, "\x00")
	if len(trimmed) < len(chunk) && len(bytes.TrimSpace(trimmed)) > 0 {
		c.addAt("INVALID_JSON", start+int64(len(trimmed)), "the JSON chunk is padded with 0x00 bytes; GLB JSON padding must be JSON whitespace such as spaces (0x20)")
	}
	return trimmed
}
