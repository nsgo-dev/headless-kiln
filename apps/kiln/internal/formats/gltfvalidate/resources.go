package gltfvalidate

import (
	"encoding/base64"
	"net/url"
	"strings"
)

// loadBuffers gives each buffer its bytes: the GLB BIN chunk for an undefined uri of buffers[0], a data URI, or an external file through Options.ReadURI.
func (c *checker) loadBuffers() {
	for i, b := range c.doc.buffers {
		if b == nil {
			continue
		}
		switch {
		case b.hasURI:
			if data, _, ok := c.resolveURI(b.uri, b.ptr+"/uri", true); ok {
				b.data, b.loaded = data, true
			}
		case c.isGLB && i == 0 && c.hasBin:
			b.data, b.loaded = c.bin, true
			if b.byteLength > 0 {
				if extra := int64(len(c.bin)) - align4(b.byteLength); extra > 0 {
					c.add("BUFFER_GLB_CHUNK_TOO_BIG", b.ptr, extra)
				}
			}
		case b.fallback:
		default:
			c.add("BUFFER_MISSING_GLB_DATA", b.ptr)
		}
		if b.loaded && b.byteLength > 0 && int64(len(b.data)) < b.byteLength {
			c.add("BUFFER_BYTE_LENGTH_MISMATCH", b.ptr+"/byteLength", len(b.data), b.byteLength)
			b.loaded = false
		}
	}
}

func align4(n int64) int64 { return (n + 3) &^ 3 }

// resolveURI returns the bytes a buffer or image uri names and, for a data URI, its media type. It reports a malformed URI, an absolute one (which it never fetches), a URI inside a GLB, and a file Options.ReadURI could not read.
func (c *checker) resolveURI(uri, ptr string, isBuffer bool) ([]byte, string, bool) {
	if rest, ok := strings.CutPrefix(uri, "data:"); ok {
		if c.isGLB {
			c.add("DATA_URI_GLB", ptr)
		}
		meta, payload, ok := strings.Cut(rest, ",")
		if !ok {
			c.add("INVALID_URI", ptr, clip(uri), "a data URI needs a comma before its data")
			return nil, "", false
		}
		mime, isBase64 := strings.CutSuffix(meta, ";base64")
		mime, _, _ = strings.Cut(mime, ";")
		if isBuffer && mime != "application/octet-stream" && mime != "application/gltf-buffer" {
			c.add("BUFFER_DATA_URI_MIME_TYPE_INVALID", ptr, mime)
		}
		var data []byte
		var err error
		if isBase64 {
			data, err = base64.StdEncoding.DecodeString(payload)
		} else {
			var s string
			s, err = url.PathUnescape(payload)
			data = []byte(s)
		}
		if err != nil {
			c.add("INVALID_URI", ptr, clip(uri), err.Error())
			return nil, "", false
		}
		return data, mime, true
	}
	u, err := url.Parse(uri)
	if err != nil {
		c.add("INVALID_URI", ptr, clip(uri), err.Error())
		return nil, "", false
	}
	if u.Scheme != "" || u.Host != "" || strings.HasPrefix(uri, "/") {
		c.add("NON_RELATIVE_URI", ptr, clip(uri))
		return nil, "", false
	}
	if c.isGLB {
		c.add("URI_GLB", ptr)
	}
	if c.opts.ReadURI == nil {
		return nil, "", false
	}
	data, err := c.opts.ReadURI(u.Path)
	if err != nil {
		c.add("IO_ERROR", ptr, err.Error())
		return nil, "", false
	}
	return data, "", true
}

// clip shortens a long URI, such as a data URI, for a message.
func clip(s string) string {
	if len(s) > 64 {
		return s[:61] + "..."
	}
	return s
}
