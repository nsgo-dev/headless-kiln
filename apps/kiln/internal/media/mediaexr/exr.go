package mediaexr

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
)

// LinearImage holds unclamped scene-referred linear RGBA float32 pixels in row-major top-down order.
type LinearImage struct {
	Width, Height int
	Pix           []float32 // length == Width * Height * 4 (R, G, B, A)
}

// NewLinearImage allocates a Width x Height linear RGBA float32 image.
func NewLinearImage(w, h int) *LinearImage {
	return &LinearImage{Width: w, Height: h, Pix: make([]float32, w*h*4)}
}

// At returns the linear (R, G, B, A) tuple at pixel (x, y).
func (im *LinearImage) At(x, y int) [4]float32 {
	off := (y*im.Width + x) * 4
	return [4]float32{im.Pix[off], im.Pix[off+1], im.Pix[off+2], im.Pix[off+3]}
}

// Set sets the linear (R, G, B, A) tuple at pixel (x, y).
func (im *LinearImage) Set(x, y int, rgba [4]float32) {
	off := (y*im.Width + x) * 4
	im.Pix[off], im.Pix[off+1], im.Pix[off+2], im.Pix[off+3] = rgba[0], rgba[1], rgba[2], rgba[3]
}

// WriteFile atomically writes raw bytes to path via a sibling temporary file.
func WriteFile(path string, data []byte) error {
	return WriteFileAtomic(path, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
}

// WriteEXR writes img as an uncompressed half-float (16-bit IEEE-754) OpenEXR 2.0 RGBA scanline file.
func WriteEXR(path string, img *LinearImage) error {
	return WriteFileAtomic(path, func(w io.Writer) error {
		return EncodeEXR(w, img)
	})
}

// EncodeEXR writes img to w in OpenEXR 2.0 single-part uncompressed scanline half-float RGBA format.
func EncodeEXR(w io.Writer, img *LinearImage) error {
	if img == nil || img.Width <= 0 || img.Height <= 0 || len(img.Pix) != img.Width*img.Height*4 {
		return errors.New("media: invalid LinearImage for OpenEXR encoding")
	}
	var hdr bytes.Buffer
	// Magic number (0x01312f76 little-endian) and version 2 (single-part scanline).
	hdr.Write([]byte{0x76, 0x2f, 0x31, 0x01})
	_ = binary.Write(&hdr, binary.LittleEndian, uint32(2))

	// Channel list in alphabetical order: A, B, G, R (each HALF = 1).
	var chBuf bytes.Buffer
	for _, name := range []string{"A", "B", "G", "R"} {
		chBuf.WriteString(name)
		chBuf.WriteByte(0)
		_ = binary.Write(&chBuf, binary.LittleEndian, int32(1)) // HALF
		chBuf.Write([]byte{0, 0, 0, 0})                         // pLinear=0 + 3 reserved bytes
		_ = binary.Write(&chBuf, binary.LittleEndian, int32(1)) // xSampling
		_ = binary.Write(&chBuf, binary.LittleEndian, int32(1)) // ySampling
	}
	chBuf.WriteByte(0) // terminate chlist
	writeEXRAttr(&hdr, "channels", "chlist", chBuf.Bytes())

	// compression: NO_COMPRESSION (0).
	writeEXRAttr(&hdr, "compression", "compression", []byte{0})

	// dataWindow and displayWindow: box2i [0, 0, W-1, H-1].
	var boxBuf bytes.Buffer
	_ = binary.Write(&boxBuf, binary.LittleEndian, int32(0))
	_ = binary.Write(&boxBuf, binary.LittleEndian, int32(0))
	_ = binary.Write(&boxBuf, binary.LittleEndian, int32(img.Width-1))
	_ = binary.Write(&boxBuf, binary.LittleEndian, int32(img.Height-1))
	writeEXRAttr(&hdr, "dataWindow", "box2i", boxBuf.Bytes())
	writeEXRAttr(&hdr, "displayWindow", "box2i", boxBuf.Bytes())

	// lineOrder: INCREASING_Y (0).
	writeEXRAttr(&hdr, "lineOrder", "lineOrder", []byte{0})

	// pixelAspectRatio: 1.0.
	var f32 [4]byte
	binary.LittleEndian.PutUint32(f32[:], math.Float32bits(1))
	writeEXRAttr(&hdr, "pixelAspectRatio", "float", f32[:])

	// screenWindowCenter: (0, 0).
	var v2 [8]byte
	writeEXRAttr(&hdr, "screenWindowCenter", "v2f", v2[:])

	// screenWindowWidth: 1.0.
	writeEXRAttr(&hdr, "screenWindowWidth", "float", f32[:])

	// End of header.
	hdr.WriteByte(0)

	// Offset table: H uint64 file offsets.
	rowDataSize := uint64(img.Width) * 4 * 2 // 4 channels * 2 bytes per half
	blockSize := uint64(8) + rowDataSize     // int32 y + int32 dataSize + pixel bytes
	tableOffset := uint64(hdr.Len())
	firstBlockOffset := tableOffset + uint64(img.Height)*8

	if _, err := w.Write(hdr.Bytes()); err != nil {
		return err
	}
	var offBuf [8]byte
	for y := range img.Height {
		binary.LittleEndian.PutUint64(offBuf[:], firstBlockOffset+uint64(y)*blockSize)
		if _, err := w.Write(offBuf[:]); err != nil {
			return err
		}
	}

	// Scanline blocks: planar channel order A, B, G, R per scanline.
	rowBuf := make([]byte, blockSize)
	chOffsets := [4]int{3, 2, 1, 0} // RGBA indices corresponding to A, B, G, R
	for y := range img.Height {
		binary.LittleEndian.PutUint32(rowBuf[0:4], uint32(int32(y)))
		binary.LittleEndian.PutUint32(rowBuf[4:8], uint32(rowDataSize))
		dst := 8
		base := y * img.Width * 4
		for _, ch := range chOffsets {
			for x := range img.Width {
				h := Float32ToHalf(img.Pix[base+x*4+ch])
				binary.LittleEndian.PutUint16(rowBuf[dst:dst+2], h)
				dst += 2
			}
		}
		if _, err := w.Write(rowBuf); err != nil {
			return err
		}
	}
	return nil
}

func writeEXRAttr(b *bytes.Buffer, name, typ string, val []byte) {
	b.WriteString(name)
	b.WriteByte(0)
	b.WriteString(typ)
	b.WriteByte(0)
	_ = binary.Write(b, binary.LittleEndian, int32(len(val)))
	b.Write(val)
}

// DecodeEXR decodes an uncompressed half-float RGBA OpenEXR scanline file written by EncodeEXR.
func DecodeEXR(r io.Reader) (*LinearImage, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	if len(data) < 8 || !bytes.Equal(data[0:4], []byte{0x76, 0x2f, 0x31, 0x01}) {
		return nil, errors.New("media: not an OpenEXR file")
	}
	pos := 8
	var w, h int
	var channels []string
	var compression byte
	for pos < len(data) {
		if data[pos] == 0 {
			pos++
			break
		}
		nEnd := bytes.IndexByte(data[pos:], 0)
		if nEnd < 0 {
			return nil, errors.New("media: truncated EXR attribute name")
		}
		name := string(data[pos : pos+nEnd])
		pos += nEnd + 1
		tEnd := bytes.IndexByte(data[pos:], 0)
		if tEnd < 0 {
			return nil, errors.New("media: truncated EXR attribute type")
		}
		pos += tEnd + 1
		if pos+4 > len(data) {
			return nil, errors.New("media: truncated EXR attribute size")
		}
		size := int(int32(binary.LittleEndian.Uint32(data[pos : pos+4])))
		pos += 4
		if size < 0 || pos+size > len(data) {
			return nil, errors.New("media: truncated EXR attribute value")
		}
		val := data[pos : pos+size]
		pos += size
		switch name {
		case "dataWindow":
			if len(val) == 16 {
				xMin := int(int32(binary.LittleEndian.Uint32(val[0:4])))
				yMin := int(int32(binary.LittleEndian.Uint32(val[4:8])))
				xMax := int(int32(binary.LittleEndian.Uint32(val[8:12])))
				yMax := int(int32(binary.LittleEndian.Uint32(val[12:16])))
				w, h = xMax-xMin+1, yMax-yMin+1
			}
		case "compression":
			if len(val) == 1 {
				compression = val[0]
			}
		case "channels":
			cp := 0
			for cp < len(val) && val[cp] != 0 {
				ce := bytes.IndexByte(val[cp:], 0)
				if ce < 0 {
					break
				}
				channels = append(channels, string(val[cp:cp+ce]))
				cp += ce + 1 + 16
			}
		}
	}
	if w <= 0 || h <= 0 || compression != 0 {
		return nil, fmt.Errorf("media: unsupported EXR (%dx%d compression=%d)", w, h, compression)
	}
	if pos+h*8 > len(data) {
		return nil, errors.New("media: truncated EXR offset table")
	}
	img := NewLinearImage(w, h)
	chIndex := map[string]int{"R": 0, "G": 1, "B": 2, "A": 3}
	for row := range h {
		off := int(binary.LittleEndian.Uint64(data[pos+row*8 : pos+(row+1)*8]))
		if off+8 > len(data) {
			return nil, errors.New("media: truncated EXR scanline header")
		}
		y := int(int32(binary.LittleEndian.Uint32(data[off : off+4])))
		sz := int(int32(binary.LittleEndian.Uint32(data[off+4 : off+8])))
		if y < 0 || y >= h || off+8+sz > len(data) {
			return nil, errors.New("media: invalid EXR scanline bounds")
		}
		cur := off + 8
		base := y * w * 4
		for _, chName := range channels {
			ci, known := chIndex[chName]
			for x := range w {
				bits := binary.LittleEndian.Uint16(data[cur : cur+2])
				cur += 2
				if known {
					img.Pix[base+x*4+ci] = HalfToFloat32(bits)
				}
			}
		}
	}
	return img, nil
}

// Float32ToHalf converts an IEEE-754 float32 to IEEE-754 binary16 (round to nearest even, clamping overflow to finite max 65504).
func Float32ToHalf(f float32) uint16 {
	if math.IsNaN(float64(f)) {
		return 0
	}
	bits := math.Float32bits(f)
	sign := uint16((bits >> 16) & 0x8000)
	exp := int((bits>>23)&0xff) - 127
	mant := bits & 0x7fffff
	if exp > 15 {
		return sign | 0x7bff // clamp finite max 65504
	}
	if exp < -24 {
		return sign
	}
	if exp < -14 {
		// Subnormal half.
		mant |= 0x800000
		shift := uint(-14 - exp + 13)
		halfMant := mant >> shift
		rem := mant & ((1 << shift) - 1)
		mid := uint32(1) << (shift - 1)
		if rem > mid || (rem == mid && halfMant&1 != 0) {
			halfMant++
		}
		return sign | uint16(halfMant)
	}
	hExp := uint16(exp+15) << 10
	hMant := uint16(mant >> 13)
	rem := mant & 0x1fff
	if rem > 0x1000 || (rem == 0x1000 && hMant&1 != 0) {
		hMant++
		if hMant == 0x400 {
			hMant = 0
			hExp += 0x400
			if hExp >= 0x7c00 {
				return sign | 0x7bff
			}
		}
	}
	return sign | hExp | hMant
}

// HalfToFloat32 converts an IEEE-754 binary16 value to float32.
func HalfToFloat32(h uint16) float32 {
	sign := uint32(h>>15) << 31
	exp := uint32((h >> 10) & 0x1f)
	mant := uint32(h & 0x3ff)
	switch exp {
	case 0:
		if mant == 0 {
			return math.Float32frombits(sign)
		}
		for mant&0x400 == 0 {
			mant <<= 1
			exp--
		}
		mant &= 0x3ff
		return math.Float32frombits(sign | ((exp + 127 - 15 + 1) << 23) | (mant << 13))
	case 31:
		return math.Float32frombits(sign | 0x7f800000 | (mant << 13))
	default:
		return math.Float32frombits(sign | ((exp + 127 - 15) << 23) | (mant << 13))
	}
}

// EXRChannel is one named scalar channel (e.g. "R", "depth.Z", "normal.X") in a multi-layer OpenEXR image.
// Data is row-major top-down with length width*height.
// When Float32 is true, the channel is stored as exact 32-bit IEEE-754 FLOAT (OpenEXR pixel type 2), required for bit-exact ID hashes such as Cryptomatte; otherwise it is stored as 16-bit HALF (pixel type 1).
type EXRChannel struct {
	Name    string
	Data    []float32
	Float32 bool
}

// WriteMultiLayerEXR writes a multi-layer OpenEXR 2.0 half-float scanline file containing all channels atomically to path.
func WriteMultiLayerEXR(path string, width, height int, channels []EXRChannel) error {
	return WriteFileAtomic(path, func(w io.Writer) error {
		return EncodeMultiLayerEXR(w, width, height, channels)
	})
}

// EncodeMultiLayerEXR writes named float32 channels to w in OpenEXR 2.0 single-part uncompressed half-float scanline format.
// Channels are sorted alphabetically by name as required by the OpenEXR specification.
func EncodeMultiLayerEXR(w io.Writer, width, height int, channels []EXRChannel) error {
	if width <= 0 || height <= 0 || len(channels) == 0 {
		return errors.New("media: invalid multi-layer OpenEXR dimensions or empty channel list")
	}
	wantLen := width * height
	sorted := make([]EXRChannel, len(channels))
	copy(sorted, channels)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Name < sorted[j].Name })
	for i, ch := range sorted {
		if ch.Name == "" {
			return errors.New("media: empty OpenEXR channel name")
		}
		if i > 0 && sorted[i-1].Name == ch.Name {
			return fmt.Errorf("media: duplicate OpenEXR channel name %q", ch.Name)
		}
		if len(ch.Data) != wantLen {
			return fmt.Errorf("media: OpenEXR channel %q has %d pixels, want %d", ch.Name, len(ch.Data), wantLen)
		}
	}

	var hdr bytes.Buffer
	hdr.Write([]byte{0x76, 0x2f, 0x31, 0x01})
	_ = binary.Write(&hdr, binary.LittleEndian, uint32(2))

	var chBuf bytes.Buffer
	var rowDataSize uint64
	for _, ch := range sorted {
		chBuf.WriteString(ch.Name)
		chBuf.WriteByte(0)
		if ch.Float32 {
			_ = binary.Write(&chBuf, binary.LittleEndian, int32(2)) // FLOAT
			rowDataSize += uint64(width) * 4
		} else {
			_ = binary.Write(&chBuf, binary.LittleEndian, int32(1)) // HALF
			rowDataSize += uint64(width) * 2
		}
		chBuf.Write([]byte{0, 0, 0, 0})                         // pLinear + reserved
		_ = binary.Write(&chBuf, binary.LittleEndian, int32(1)) // xSampling
		_ = binary.Write(&chBuf, binary.LittleEndian, int32(1)) // ySampling
	}
	chBuf.WriteByte(0)
	writeEXRAttr(&hdr, "channels", "chlist", chBuf.Bytes())
	writeEXRAttr(&hdr, "compression", "compression", []byte{0})

	var boxBuf bytes.Buffer
	_ = binary.Write(&boxBuf, binary.LittleEndian, int32(0))
	_ = binary.Write(&boxBuf, binary.LittleEndian, int32(0))
	_ = binary.Write(&boxBuf, binary.LittleEndian, int32(width-1))
	_ = binary.Write(&boxBuf, binary.LittleEndian, int32(height-1))
	writeEXRAttr(&hdr, "dataWindow", "box2i", boxBuf.Bytes())
	writeEXRAttr(&hdr, "displayWindow", "box2i", boxBuf.Bytes())
	writeEXRAttr(&hdr, "lineOrder", "lineOrder", []byte{0})

	var f32 [4]byte
	binary.LittleEndian.PutUint32(f32[:], math.Float32bits(1))
	writeEXRAttr(&hdr, "pixelAspectRatio", "float", f32[:])
	var v2 [8]byte
	writeEXRAttr(&hdr, "screenWindowCenter", "v2f", v2[:])
	writeEXRAttr(&hdr, "screenWindowWidth", "float", f32[:])
	hdr.WriteByte(0)

	blockSize := uint64(8) + rowDataSize
	tableOffset := uint64(hdr.Len())
	firstBlockOffset := tableOffset + uint64(height)*8

	if _, err := w.Write(hdr.Bytes()); err != nil {
		return err
	}
	var offBuf [8]byte
	for y := range height {
		binary.LittleEndian.PutUint64(offBuf[:], firstBlockOffset+uint64(y)*blockSize)
		if _, err := w.Write(offBuf[:]); err != nil {
			return err
		}
	}

	rowBuf := make([]byte, blockSize)
	for y := range height {
		binary.LittleEndian.PutUint32(rowBuf[0:4], uint32(int32(y)))
		binary.LittleEndian.PutUint32(rowBuf[4:8], uint32(rowDataSize))
		dst := 8
		rowBase := y * width
		for _, ch := range sorted {
			if ch.Float32 {
				for x := range width {
					binary.LittleEndian.PutUint32(rowBuf[dst:dst+4], math.Float32bits(ch.Data[rowBase+x]))
					dst += 4
				}
			} else {
				for x := range width {
					h := Float32ToHalf(ch.Data[rowBase+x])
					binary.LittleEndian.PutUint16(rowBuf[dst:dst+2], h)
					dst += 2
				}
			}
		}
		if _, err := w.Write(rowBuf); err != nil {
			return err
		}
	}
	return nil
}

// WriteLinearEXR writes img atomically to path as an RGBA OpenEXR file, with exact 32-bit FLOAT channels when float is true and HALF channels otherwise.
func WriteLinearEXR(path string, img *LinearImage, float bool) error {
	return WriteFileAtomic(path, func(w io.Writer) error {
		return EncodeLinearEXR(w, img, float)
	})
}

// EncodeLinearEXR writes img to w as an RGBA OpenEXR file, with exact 32-bit FLOAT channels when float is true and HALF channels otherwise.
func EncodeLinearEXR(w io.Writer, img *LinearImage, float bool) error {
	if img == nil || img.Width <= 0 || img.Height <= 0 || len(img.Pix) != img.Width*img.Height*4 {
		return errors.New("media: invalid LinearImage for OpenEXR encoding")
	}
	n := img.Width * img.Height
	channels := make([]EXRChannel, 4)
	for c, name := range []string{"R", "G", "B", "A"} {
		data := make([]float32, n)
		for i := range n {
			data[i] = img.Pix[4*i+c]
		}
		channels[c] = EXRChannel{Name: name, Data: data, Float32: float}
	}
	return EncodeMultiLayerEXR(w, img.Width, img.Height, channels)
}

// DecodeMultiLayerEXR decodes an uncompressed half-float OpenEXR scanline file and returns all channels keyed by name.
func DecodeMultiLayerEXR(r io.Reader) (int, int, map[string][]float32, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return 0, 0, nil, err
	}
	if len(data) < 8 || !bytes.Equal(data[0:4], []byte{0x76, 0x2f, 0x31, 0x01}) {
		return 0, 0, nil, errors.New("media: not an OpenEXR file")
	}
	pos := 8
	var w, h int
	var chNames []string
	var chTypes []int32
	var compression byte
	for pos < len(data) {
		if data[pos] == 0 {
			pos++
			break
		}
		nEnd := bytes.IndexByte(data[pos:], 0)
		if nEnd < 0 {
			return 0, 0, nil, errors.New("media: truncated EXR attribute name")
		}
		name := string(data[pos : pos+nEnd])
		pos += nEnd + 1
		tEnd := bytes.IndexByte(data[pos:], 0)
		if tEnd < 0 {
			return 0, 0, nil, errors.New("media: truncated EXR attribute type")
		}
		pos += tEnd + 1
		if pos+4 > len(data) {
			return 0, 0, nil, errors.New("media: truncated EXR attribute size")
		}
		size := int(int32(binary.LittleEndian.Uint32(data[pos : pos+4])))
		pos += 4
		if size < 0 || pos+size > len(data) {
			return 0, 0, nil, errors.New("media: truncated EXR attribute value")
		}
		val := data[pos : pos+size]
		pos += size
		switch name {
		case "dataWindow":
			if len(val) == 16 {
				xMin := int(int32(binary.LittleEndian.Uint32(val[0:4])))
				yMin := int(int32(binary.LittleEndian.Uint32(val[4:8])))
				xMax := int(int32(binary.LittleEndian.Uint32(val[8:12])))
				yMax := int(int32(binary.LittleEndian.Uint32(val[12:16])))
				w, h = xMax-xMin+1, yMax-yMin+1
			}
		case "compression":
			if len(val) == 1 {
				compression = val[0]
			}
		case "channels":
			cp := 0
			for cp < len(val) && val[cp] != 0 {
				ce := bytes.IndexByte(val[cp:], 0)
				if ce < 0 {
					break
				}
				chNames = append(chNames, string(val[cp:cp+ce]))
				var ptype int32 = 1
				if cp+ce+1+4 <= len(val) {
					ptype = int32(binary.LittleEndian.Uint32(val[cp+ce+1 : cp+ce+5]))
				}
				chTypes = append(chTypes, ptype)
				cp += ce + 1 + 16
			}
		}
	}
	if w <= 0 || h <= 0 || compression != 0 || len(chNames) == 0 {
		return 0, 0, nil, fmt.Errorf("media: unsupported EXR (%dx%d compression=%d channels=%d)", w, h, compression, len(chNames))
	}
	if pos+h*8 > len(data) {
		return 0, 0, nil, errors.New("media: truncated EXR offset table")
	}
	out := make(map[string][]float32, len(chNames))
	for _, cn := range chNames {
		out[cn] = make([]float32, w*h)
	}
	for row := range h {
		off := int(binary.LittleEndian.Uint64(data[pos+row*8 : pos+(row+1)*8]))
		if off < 0 || off+8 > len(data) {
			return 0, 0, nil, errors.New("media: truncated EXR scanline header")
		}
		y := int(int32(binary.LittleEndian.Uint32(data[off : off+4])))
		sz := int(int32(binary.LittleEndian.Uint32(data[off+4 : off+8])))
		if y < 0 || y >= h || off+8+sz > len(data) {
			return 0, 0, nil, errors.New("media: invalid EXR scanline bounds")
		}
		need := 0
		for ci := range chNames {
			if ci < len(chTypes) && chTypes[ci] == 2 {
				need += 4 * w
			} else {
				need += 2 * w
			}
		}
		if sz < need {
			return 0, 0, nil, fmt.Errorf("media: EXR scanline %d holds %d bytes, want %d", y, sz, need)
		}
		cur := off + 8
		rowBase := y * w
		for ci, cn := range chNames {
			plane := out[cn]
			if ci < len(chTypes) && chTypes[ci] == 2 {
				for x := range w {
					bits := binary.LittleEndian.Uint32(data[cur : cur+4])
					cur += 4
					plane[rowBase+x] = math.Float32frombits(bits)
				}
			} else {
				for x := range w {
					bits := binary.LittleEndian.Uint16(data[cur : cur+2])
					cur += 2
					plane[rowBase+x] = HalfToFloat32(bits)
				}
			}
		}
	}
	return w, h, out, nil
}
