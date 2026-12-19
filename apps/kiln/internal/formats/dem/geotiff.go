package dem

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"golang.org/x/image/tiff/lzw"
)

// FormatGeoTIFF is a single-band TIFF DEM, the case golang.org/x/image/tiff refuses: signed and float samples, strips or tiles, uncompressed, LZW or Deflate, with TIFF predictors 2 and 3.
const FormatGeoTIFF = "geotiff"

// TIFF and GeoTIFF tags read here.
const (
	tagImageWidth      = 256
	tagImageLength     = 257
	tagBitsPerSample   = 258
	tagCompression     = 259
	tagStripOffsets    = 273
	tagSamplesPerPixel = 277
	tagRowsPerStrip    = 278
	tagStripByteCounts = 279
	tagPredictor       = 317
	tagTileWidth       = 322
	tagTileLength      = 323
	tagTileOffsets     = 324
	tagTileByteCounts  = 325
	tagSampleFormat    = 339
	tagModelPixelScale = 33550
	tagModelTiepoint   = 33922
	tagGeoKeyDirectory = 34735
	tagGDALNoData      = 42113
)

// GeoKeys read from the GeoKeyDirectory.
const (
	keyModelType       = 1024
	keyRasterType      = 1025
	keyProjLinearUnits = 3076
	keyVerticalUnits   = 4099

	modelTypeProjected  = 1
	modelTypeGeographic = 2

	rasterPixelIsPoint = 2
)

// EPSG linear unit codes and their length in metres.
var linearUnits = map[uint64]float64{9001: 1, 9002: 0.3048, 9003: 1200.0 / 3937.0}

// tiffTypeSize is the byte size of each TIFF field type.
var tiffTypeSize = map[uint16]int{1: 1, 2: 1, 3: 2, 4: 4, 5: 8, 6: 1, 7: 1, 8: 2, 9: 4, 10: 8, 11: 4, 12: 8}

// DecodeGeoTIFF reads the first image of a TIFF holding one band of 8-, 16- or 32-bit integer or 32- or 64-bit float heights in metres. An unsigned TIFF without GeoKeys is read as a grayscale image instead, its full scale the largest sample value. GDAL_NODATA and NaN samples are filled from their neighbours; ModelPixelScale gives the cell size, in degrees for a geographic model and in the projection's linear unit, converted to metres, for a projected one.
func DecodeGeoTIFF(data []byte) (*Grid, error) {
	g, err := decodeGeoTIFF(data, MaxSamples)
	if err != nil {
		return nil, fmt.Errorf("dem: geotiff: %w", err)
	}
	return g, nil
}

type tiffField struct {
	typ   uint16
	count int
	raw   []byte
}

type tiffFile struct {
	data   []byte
	order  binary.ByteOrder
	fields map[uint16]tiffField
}

// IsImageTIFF reports whether a TIFF is a plain image rather than an elevation grid: it has no GeoTIFF keys, and either more than one sample per pixel or unsigned 8- or 16-bit samples, which an image decoder such as golang.org/x/image/tiff reads the way it reads a PNG. A file this package cannot parse is not one.
func IsImageTIFF(data []byte) bool {
	f, err := openTIFF(data)
	if err != nil {
		return false
	}
	if _, geo := f.fields[tagGeoKeyDirectory]; geo {
		return false
	}
	if spp, err := f.uint(tagSamplesPerPixel, 1); err != nil || spp != 1 {
		return err == nil
	}
	bps, err1 := f.uint(tagBitsPerSample, 1)
	sf, err2 := f.uint(tagSampleFormat, 1)
	return err1 == nil && err2 == nil && sf == 1 && (bps == 8 || bps == 16)
}

// openTIFF reads a classic TIFF's byte order and first IFD.
func openTIFF(data []byte) (*tiffFile, error) {
	if len(data) < 8 {
		return nil, errors.New("not a TIFF file")
	}
	f := &tiffFile{data: data, fields: map[uint16]tiffField{}}
	switch string(data[:4]) {
	case "II*\x00":
		f.order = binary.LittleEndian
	case "MM\x00*":
		f.order = binary.BigEndian
	case "II+\x00", "MM\x00+":
		return nil, errors.New("BigTIFF is not supported")
	default:
		return nil, errors.New("not a TIFF file")
	}
	if err := f.readIFD(int64(f.order.Uint32(data[4:8]))); err != nil {
		return nil, err
	}
	return f, nil
}

func decodeGeoTIFF(data []byte, limit int) (*Grid, error) {
	f, err := openTIFF(data)
	if err != nil {
		return nil, err
	}

	width, err := f.uint(tagImageWidth, 0)
	if err != nil {
		return nil, err
	}
	height, err := f.uint(tagImageLength, 0)
	if err != nil {
		return nil, err
	}
	if width > uint64(limit) || height > uint64(limit) {
		return nil, fmt.Errorf("image %dx%d exceeds %d samples", width, height, limit)
	}
	cols, rows := int(width), int(height)
	if err := checkDims(cols, rows, limit); err != nil {
		return nil, err
	}
	if spp, err := f.uint(tagSamplesPerPixel, 1); err != nil || spp != 1 {
		return nil, fmt.Errorf("want one band, got %d samples per pixel", spp)
	}
	bps, err := f.uint(tagBitsPerSample, 1)
	if err != nil {
		return nil, err
	}
	sf, err := f.uint(tagSampleFormat, 1)
	if err != nil {
		return nil, err
	}
	sample, err := tiffSampleReader(f.order, sf, bps)
	if err != nil {
		return nil, err
	}
	bytesPer := int(bps / 8)
	compression, err := f.uint(tagCompression, 1)
	if err != nil {
		return nil, err
	}
	predictor, err := f.uint(tagPredictor, 1)
	if err != nil {
		return nil, err
	}
	switch {
	case predictor == 1:
	case predictor == 2 && sf != 3:
	case predictor == 3 && sf == 3:
	default:
		return nil, fmt.Errorf("predictor %d does not apply to sample format %d", predictor, sf)
	}

	// Chunks are strips one image wide or tiles; both are read as rectangles of chunkW x chunkH samples.
	var chunkW, chunkH, across int
	var offsets, counts []uint64
	_, tiled := f.fields[tagTileWidth]
	if tiled {
		tw, err := f.uint(tagTileWidth, 0)
		if err != nil {
			return nil, err
		}
		th, err := f.uint(tagTileLength, 0)
		if err != nil {
			return nil, err
		}
		if tw == 0 || th == 0 || tw > uint64(limit) || th > uint64(limit) || tw*th > uint64(limit) {
			return nil, fmt.Errorf("tile size %dx%d is out of range", tw, th)
		}
		chunkW, chunkH = int(tw), int(th)
		across = (cols + chunkW - 1) / chunkW
		if offsets, err = f.uints(tagTileOffsets); err != nil {
			return nil, err
		}
		if counts, err = f.uints(tagTileByteCounts); err != nil {
			return nil, err
		}
	} else {
		rps, err := f.uint(tagRowsPerStrip, uint64(rows))
		if err != nil {
			return nil, err
		}
		chunkW, chunkH, across = cols, int(min(max(rps, 1), uint64(rows))), 1
		if offsets, err = f.uints(tagStripOffsets); err != nil {
			return nil, err
		}
		if counts, err = f.uints(tagStripByteCounts); err != nil {
			return nil, err
		}
	}
	down := (rows + chunkH - 1) / chunkH
	if len(offsets) != across*down || len(counts) != len(offsets) {
		return nil, fmt.Errorf("%d chunk offsets and %d byte counts, want %d", len(offsets), len(counts), across*down)
	}

	nodata, hasNodata := f.nodata()
	if sf == 3 && bps == 32 {
		// GDAL writes the value in full, but the samples hold it rounded to float32.
		nodata = float64(float32(nodata))
	}
	g := &Grid{Format: FormatGeoTIFF, Cols: cols, Rows: rows, Heights: make([]float64, cols*rows), Metric: true}
	void := make([]bool, cols*rows)
	buf := make([]byte, chunkW*chunkH*bytesPer)
	for c := range offsets {
		cx, cy := (c%across)*chunkW, (c/across)*chunkH
		// The last strip may stop at the image's edge; tiles are always whole.
		h := chunkH
		if !tiled {
			h = min(chunkH, rows-cy)
		}
		chunk := buf[:chunkW*h*bytesPer]
		if err := f.readChunk(chunk, offsets[c], counts[c], compression); err != nil {
			return nil, fmt.Errorf("chunk %d: %w", c, err)
		}
		for y := range min(h, rows-cy) {
			row := chunk[y*chunkW*bytesPer : (y+1)*chunkW*bytesPer]
			switch predictor {
			case 2:
				undoHorizontal(row, bytesPer, f.order)
			case 3:
				undoFloatPredictor(row, bytesPer, f.order)
			}
			iy := cy + y
			for x := range min(chunkW, cols-cx) {
				i := iy*cols + cx + x
				v := sample(row[x*bytesPer:])
				if math.IsNaN(v) || math.IsInf(v, 0) || (hasNodata && v == nodata) {
					void[i] = true
					continue
				}
				g.Heights[i] = v
			}
		}
	}
	if err := f.georeference(g); err != nil {
		return nil, err
	}
	if _, geo := f.fields[tagGeoKeyDirectory]; !geo && sf == 1 {
		// An unsigned TIFF without georeferencing is a grayscale heightmap image, scaled like a PNG.
		g.Metric, g.Full = false, math.Exp2(float64(bps))-1
	}
	if g.Filled, err = fillVoids(g.Heights, void, cols, rows); err != nil {
		return nil, err
	}
	return g, nil
}

func (f *tiffFile) readIFD(off int64) error {
	if off < 8 || off+2 > int64(len(f.data)) {
		return fmt.Errorf("IFD offset %d is outside the file", off)
	}
	n := int64(f.order.Uint16(f.data[off:]))
	if off+2+12*n > int64(len(f.data)) {
		return errors.New("truncated IFD")
	}
	for i := range n {
		e := f.data[off+2+12*i : off+14+12*i]
		tag, typ, count := f.order.Uint16(e[0:]), f.order.Uint16(e[2:]), int64(f.order.Uint32(e[4:]))
		size, known := tiffTypeSize[typ]
		if !known {
			continue
		}
		total := count * int64(size)
		var raw []byte
		if total <= 4 {
			raw = e[8 : 8+total]
		} else {
			at := int64(f.order.Uint32(e[8:]))
			if at < 0 || at+total > int64(len(f.data)) {
				return fmt.Errorf("tag %d's values lie outside the file", tag)
			}
			raw = f.data[at : at+total]
		}
		f.fields[tag] = tiffField{typ: typ, count: int(count), raw: raw}
	}
	return nil
}

// uints returns an integer field's values.
func (f *tiffFile) uints(tag uint16) ([]uint64, error) {
	fd, ok := f.fields[tag]
	if !ok {
		return nil, fmt.Errorf("missing tag %d", tag)
	}
	out := make([]uint64, fd.count)
	for i := range out {
		switch fd.typ {
		case 1, 7:
			out[i] = uint64(fd.raw[i])
		case 3:
			out[i] = uint64(f.order.Uint16(fd.raw[2*i:]))
		case 4:
			out[i] = uint64(f.order.Uint32(fd.raw[4*i:]))
		default:
			return nil, fmt.Errorf("tag %d has type %d, want an unsigned integer", tag, fd.typ)
		}
	}
	return out, nil
}

// uint returns an integer field's first value, all of its values when they must agree (BitsPerSample, SampleFormat), or def when it is absent.
func (f *tiffFile) uint(tag uint16, def uint64) (uint64, error) {
	if _, ok := f.fields[tag]; !ok {
		if def == 0 {
			return 0, fmt.Errorf("missing tag %d", tag)
		}
		return def, nil
	}
	v, err := f.uints(tag)
	if err != nil {
		return 0, err
	}
	if len(v) == 0 {
		return 0, fmt.Errorf("tag %d has no value", tag)
	}
	for _, x := range v[1:] {
		if x != v[0] {
			return 0, fmt.Errorf("tag %d differs between samples", tag)
		}
	}
	return v[0], nil
}

func (f *tiffFile) doubles(tag uint16) []float64 {
	fd, ok := f.fields[tag]
	if !ok || fd.typ != 12 {
		return nil
	}
	out := make([]float64, fd.count)
	for i := range out {
		out[i] = math.Float64frombits(f.order.Uint64(fd.raw[8*i:]))
	}
	return out
}

func (f *tiffFile) nodata() (float64, bool) {
	fd, ok := f.fields[tagGDALNoData]
	if !ok || fd.typ != 2 {
		return 0, false
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimRight(string(fd.raw), "\x00")), 64)
	return v, err == nil && !math.IsNaN(v)
}

// geoKeys returns the GeoKeyDirectory's short-valued keys.
func (f *tiffFile) geoKeys() map[uint64]uint64 {
	dir, err := f.uints(tagGeoKeyDirectory)
	if err != nil || len(dir) < 4 {
		return nil
	}
	keys := map[uint64]uint64{}
	for i := 4; i+3 < len(dir) && (i-4)/4 < int(dir[3]); i += 4 {
		if dir[i+1] == 0 {
			keys[dir[i]] = dir[i+3]
		}
	}
	return keys
}

// georeference sets the cell size, centre latitude and a geographic grid's corner from ModelPixelScale, ModelTiepoint and the GeoKeys, and converts heights in feet to metres.
func (f *tiffFile) georeference(g *Grid) error {
	keys := f.geoKeys()
	if unit, ok := keys[keyVerticalUnits]; ok {
		m, known := linearUnits[unit]
		if !known {
			return fmt.Errorf("vertical unit %d is not metres or feet", unit)
		}
		if m != 1 {
			for i := range g.Heights {
				g.Heights[i] *= m
			}
		}
	}
	scale := f.doubles(tagModelPixelScale)
	if len(scale) < 2 || !(scale[0] > 0) || !(scale[1] > 0) || math.IsInf(scale[0], 0) || math.IsInf(scale[1], 0) {
		return nil
	}
	switch keys[keyModelType] {
	case modelTypeProjected:
		m := 1.0
		if unit, ok := keys[keyProjLinearUnits]; ok {
			if m, ok = linearUnits[unit]; !ok {
				return nil
			}
		}
		g.CellX, g.CellY, g.CellUnit = scale[0]*m, scale[1]*m, UnitMetre
	case modelTypeGeographic:
		g.CellX, g.CellY, g.CellUnit = scale[0], scale[1], UnitDegree
		if tie := f.doubles(tagModelTiepoint); len(tie) >= 6 {
			lat := tie[4] - (float64(g.Rows)/2-tie[1])*scale[1]
			g.CentreLat, g.HasLat = lat, math.Abs(lat) <= 90
			// The tie point names a raster position, a pixel's corner unless the raster type says pixels are points.
			off := 0.5
			if keys[keyRasterType] == rasterPixelIsPoint {
				off = 0
			}
			g.West, g.North = tie[3]+(off-tie[0])*scale[0], tie[4]-(off-tie[1])*scale[1]
			g.HasCorner = g.HasLat && math.Abs(g.West) <= 360 && math.Abs(g.North) <= 90
		}
	}
	return nil
}

// readChunk decompresses one strip or tile into dst, which it must fill exactly.
func (f *tiffFile) readChunk(dst []byte, off, count, compression uint64) error {
	if off > uint64(len(f.data)) || count > uint64(len(f.data))-off {
		return errors.New("data lies outside the file")
	}
	src := f.data[off : off+count]
	var r io.Reader
	switch compression {
	case 1:
		if len(src) < len(dst) {
			return fmt.Errorf("%d bytes, want %d", len(src), len(dst))
		}
		copy(dst, src)
		return nil
	case 5:
		lr := lzw.NewReader(bytes.NewReader(src), lzw.MSB, 8)
		defer lr.Close()
		r = lr
	case 8, 32946:
		zr, err := zlib.NewReader(bytes.NewReader(src))
		if err != nil {
			return err
		}
		defer zr.Close()
		r = zr
	default:
		return fmt.Errorf("compression %d is not uncompressed, LZW or Deflate", compression)
	}
	if _, err := io.ReadFull(r, dst); err != nil {
		return fmt.Errorf("decompress: %w", err)
	}
	return nil
}

// tiffSampleReader returns the decoder of one sample of the given SampleFormat and bit depth.
func tiffSampleReader(order binary.ByteOrder, format, bits uint64) (func([]byte) float64, error) {
	switch {
	case format == 1 && bits == 8:
		return func(b []byte) float64 { return float64(b[0]) }, nil
	case format == 1 && bits == 16:
		return func(b []byte) float64 { return float64(order.Uint16(b)) }, nil
	case format == 1 && bits == 32:
		return func(b []byte) float64 { return float64(order.Uint32(b)) }, nil
	case format == 2 && bits == 8:
		return func(b []byte) float64 { return float64(int8(b[0])) }, nil
	case format == 2 && bits == 16:
		return func(b []byte) float64 { return float64(int16(order.Uint16(b))) }, nil
	case format == 2 && bits == 32:
		return func(b []byte) float64 { return float64(int32(order.Uint32(b))) }, nil
	case format == 3 && bits == 32:
		return func(b []byte) float64 { return float64(math.Float32frombits(order.Uint32(b))) }, nil
	case format == 3 && bits == 64:
		return func(b []byte) float64 { return math.Float64frombits(order.Uint64(b)) }, nil
	}
	return nil, fmt.Errorf("sample format %d at %d bits is not 8/16/32-bit integer or 32/64-bit float", format, bits)
}

// undoHorizontal reverses TIFF predictor 2 on one row: each integer sample was stored as its difference from the one before.
func undoHorizontal(row []byte, size int, order binary.ByteOrder) {
	for i := size; i+size <= len(row); i += size {
		switch size {
		case 1:
			row[i] += row[i-1]
		case 2:
			order.PutUint16(row[i:], order.Uint16(row[i:])+order.Uint16(row[i-2:]))
		case 4:
			order.PutUint32(row[i:], order.Uint32(row[i:])+order.Uint32(row[i-4:]))
		}
	}
}

// undoFloatPredictor reverses TIFF predictor 3 on one row: the samples' bytes were split into planes, most significant first, and then differenced byte by byte across the row. The row is rewritten in the file's byte order.
func undoFloatPredictor(row []byte, size int, order binary.ByteOrder) {
	for i := 1; i < len(row); i++ {
		row[i] += row[i-1]
	}
	n := len(row) / size
	planes := make([]byte, len(row))
	copy(planes, row)
	for x := range n {
		for b := range size {
			v := planes[b*n+x]
			if order == binary.LittleEndian {
				row[x*size+size-1-b] = v
			} else {
				row[x*size+b] = v
			}
		}
	}
}
