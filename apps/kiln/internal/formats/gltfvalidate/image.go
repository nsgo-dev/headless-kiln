package gltfvalidate

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"slices"
)

// imageData is what the validator learned of an image: its format, from its signature or else its declared type, and its size when the header gives it.
type imageData struct {
	mime          string
	storage       string
	uri           string
	byteLength    int
	width, height int
}

var (
	errImageEOS          = errors.New("unexpected end of image stream")
	errImageUnrecognized = errors.New("image format not recognized")
)

// checkImages reads each image's signature and header, checks them against its declared media type, and then checks the media type each texture source allows.
func (c *checker) checkImages() {
	d := c.doc
	for i, im := range d.images {
		if im == nil {
			continue
		}
		info := &imageData{mime: im.mimeType}
		c.images[i] = info
		var data []byte
		ok := false
		switch {
		case im.hasURI:
			var dataMime string
			data, dataMime, ok = c.resolveURI(im.uri, im.ptr+"/uri", false)
			info.storage, info.uri = "external", im.uri
			if dataMime != "" || hasPrefixFold(im.uri, "data:") {
				info.storage, info.uri = "data-uri", ""
				if info.mime == "" {
					info.mime = dataMime
				}
			}
		case im.bufferView >= 0:
			info.storage = "buffer-view"
			data = c.viewBytes(im.bufferView)
			ok = data != nil
		}
		declared := info.mime
		if ok {
			info.byteLength = len(data)
			mime, w, h, err := sniffImage(data)
			switch {
			case errors.Is(err, errImageUnrecognized):
				c.add("IMAGE_UNRECOGNIZED_FORMAT", im.ptr)
			case errors.Is(err, errImageEOS):
				c.add("IMAGE_UNEXPECTED_EOS", im.ptr)
			case err != nil:
				c.add("IMAGE_DATA_INVALID", im.ptr, err.Error())
			}
			if mime != "" {
				if declared != "" && declared != mime {
					c.add("IMAGE_MIME_TYPE_INVALID", im.ptr, mime, declared)
				}
				info.mime, info.width, info.height = mime, w, h
				if w > 0 && h > 0 && (w&(w-1) != 0 || h&(h-1) != 0) {
					c.add("IMAGE_NPOT_DIMENSIONS", im.ptr, w, h)
				}
			}
		}
		if ext, needs := mimeExtension[info.mime]; needs && !c.extUsed[ext] {
			c.add("IMAGE_NON_ENABLED_MIME_TYPE", im.ptr, info.mime)
		}
	}
	for _, t := range d.textures {
		if t == nil {
			continue
		}
		for _, s := range t.sources {
			img := c.images[s.image]
			if img == nil || img.mime == "" || slices.Contains(s.allowed, img.mime) {
				continue
			}
			c.add("TEXTURE_INVALID_IMAGE_MIME_TYPE", s.ptr, img.mime, quoteList(s.allowed))
		}
	}
}

func hasPrefixFold(s, prefix string) bool {
	return len(s) >= len(prefix) && bytes.EqualFold([]byte(s[:len(prefix)]), []byte(prefix))
}

var (
	pngSignature  = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'}
	ktx2Signature = []byte{0xAB, 'K', 'T', 'X', ' ', '2', '0', 0xBB, '\r', '\n', 0x1A, '\n'}
)

// sniffImage recognizes an image by its signature and reads its size from its header; for PNG it also walks every chunk to its end, checking their CRCs.
func sniffImage(b []byte) (mime string, w, h int, err error) {
	switch {
	case bytes.HasPrefix(b, pngSignature):
		w, h, err = sniffPNG(b)
		return "image/png", w, h, err
	case bytes.HasPrefix(b, []byte{0xFF, 0xD8, 0xFF}):
		w, h, err = sniffJPEG(b)
		return "image/jpeg", w, h, err
	case len(b) >= 12 && bytes.Equal(b[:4], []byte("RIFF")) && bytes.Equal(b[8:12], []byte("WEBP")):
		w, h, err = sniffWebP(b)
		return "image/webp", w, h, err
	case bytes.HasPrefix(b, ktx2Signature):
		if len(b) < 28 {
			return "image/ktx2", 0, 0, errImageEOS
		}
		return "image/ktx2", int(binary.LittleEndian.Uint32(b[20:])), int(binary.LittleEndian.Uint32(b[24:])), nil
	case len(b) >= 12 && bytes.Equal(b[4:8], []byte("ftyp")) && (bytes.Equal(b[8:12], []byte("avif")) || bytes.Equal(b[8:12], []byte("avis"))):
		return "image/avif", 0, 0, nil
	}
	if len(b) < 12 && (bytes.HasPrefix(pngSignature, b) || bytes.HasPrefix(ktx2Signature, b)) && len(b) > 0 {
		return "", 0, 0, errImageEOS
	}
	return "", 0, 0, errImageUnrecognized
}

func sniffPNG(b []byte) (int, int, error) {
	off := 8
	w, h := 0, 0
	for first := true; ; first = false {
		if len(b)-off < 12 {
			return w, h, errImageEOS
		}
		n := int(binary.BigEndian.Uint32(b[off:]))
		typ := string(b[off+4 : off+8])
		if n < 0 || n > len(b)-off-12 {
			return w, h, errImageEOS
		}
		body := b[off+8 : off+8+n]
		if crc32.ChecksumIEEE(b[off+4:off+8+n]) != binary.BigEndian.Uint32(b[off+8+n:]) {
			return w, h, fmt.Errorf("PNG chunk %q has a bad CRC", typ)
		}
		if first {
			if typ != "IHDR" || n != 13 {
				return 0, 0, errors.New("PNG does not start with an IHDR chunk")
			}
			w, h = int(binary.BigEndian.Uint32(body)), int(binary.BigEndian.Uint32(body[4:]))
		}
		off += 12 + n
		if typ == "IEND" {
			return w, h, nil
		}
	}
}

func sniffJPEG(b []byte) (int, int, error) {
	off := 2
	for {
		for off < len(b) && b[off] == 0xFF {
			off++
		}
		if off >= len(b) {
			return 0, 0, errImageEOS
		}
		marker := b[off]
		off++
		if marker == 0xD8 || (marker >= 0xD0 && marker <= 0xD7) || marker == 0x01 {
			continue
		}
		if marker == 0xD9 || marker == 0xDA {
			return 0, 0, errors.New("JPEG has no start-of-frame marker before its scan")
		}
		if len(b)-off < 2 {
			return 0, 0, errImageEOS
		}
		n := int(binary.BigEndian.Uint16(b[off:]))
		if n < 2 || len(b)-off < n {
			return 0, 0, errImageEOS
		}
		if marker >= 0xC0 && marker <= 0xCF && marker != 0xC4 && marker != 0xC8 && marker != 0xCC {
			if marker > 0xC2 {
				return 0, 0, fmt.Errorf("JPEG uses start-of-frame marker 0x%02X; only baseline, extended sequential and progressive (SOF0 to SOF2) are allowed", marker)
			}
			if n < 7 {
				return 0, 0, errImageEOS
			}
			return int(binary.BigEndian.Uint16(b[off+5:])), int(binary.BigEndian.Uint16(b[off+3:])), nil
		}
		off += n
	}
}

func sniffWebP(b []byte) (int, int, error) {
	if len(b) < 30 {
		return 0, 0, errImageEOS
	}
	chunk := string(b[12:16])
	p := b[20:]
	switch chunk {
	case "VP8X":
		w := int(p[4]) | int(p[5])<<8 | int(p[6])<<16
		h := int(p[7]) | int(p[8])<<8 | int(p[9])<<16
		return w + 1, h + 1, nil
	case "VP8L":
		if p[0] != 0x2F {
			return 0, 0, errors.New("WebP lossless data has a bad signature")
		}
		bits := binary.LittleEndian.Uint32(p[1:])
		return int(bits&0x3FFF) + 1, int(bits>>14&0x3FFF) + 1, nil
	case "VP8 ":
		if p[3] != 0x9D || p[4] != 0x01 || p[5] != 0x2A {
			return 0, 0, errors.New("WebP lossy data has a bad start code")
		}
		return int(binary.LittleEndian.Uint16(p[6:]) & 0x3FFF), int(binary.LittleEndian.Uint16(p[8:]) & 0x3FFF), nil
	}
	return 0, 0, fmt.Errorf("WebP has an unknown first chunk %q", chunk)
}
