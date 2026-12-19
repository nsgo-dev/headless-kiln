package dem

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
)

func TestDecodeRaw16Layouts(t *testing.T) {
	// 3 columns by 2 rows: 0 1 2 / 3 4 65535.
	vals := []uint16{0, 1, 2, 3, 4, 65535}
	data := make([]byte, 2*len(vals))
	for i, v := range vals {
		binary.LittleEndian.PutUint16(data[2*i:], v)
	}
	g, err := DecodeRaw16(data, 3, 2, FormatR16)
	if err != nil {
		t.Fatal(err)
	}
	if g.Metric || g.Full != 65535 || !slices.Equal(g.Heights, []float64{0, 1, 2, 3, 4, 65535}) {
		t.Fatalf("r16 = %+v", g)
	}
	g, err = DecodeRaw16(data, 3, 2, FormatUnityRaw)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(g.Heights, []float64{2, 1, 0, 65535, 4, 3}) {
		t.Fatalf("unity raw heights = %v, want columns mirrored", g.Heights)
	}
	if _, err := DecodeRaw16(data, 0, 0, FormatR16); err == nil || !strings.Contains(err.Error(), "not a square") {
		t.Fatalf("6 samples as a square: err = %v", err)
	}
	if _, err := DecodeRaw16(data, 2, 2, FormatR16); err == nil {
		t.Fatal("2x2 accepted from 6 samples")
	}
	sq := make([]byte, 2*4*4)
	if g, err := DecodeRaw16(sq, 0, 0, FormatR16); err != nil || g.Cols != 4 || g.Rows != 4 {
		t.Fatalf("square inference: %+v, %v", g, err)
	}
}

func TestDecodeRaw32(t *testing.T) {
	vals := []float32{-12.5, 0, 3.25, float32(math.NaN()), 100, 7}
	data := make([]byte, 4*len(vals))
	for i, v := range vals {
		binary.LittleEndian.PutUint32(data[4*i:], math.Float32bits(v))
	}
	g, err := DecodeRaw32(data, 3, 2)
	if err != nil {
		t.Fatal(err)
	}
	// The NaN at (0,1) takes the mean of its neighbours -12.5, 0, 100.
	want := []float64{-12.5, 0, 3.25, (-12.5 + 0 + 100) / 3, 100, 7}
	if !g.Metric || g.Filled != 1 || !slices.Equal(g.Heights, want) {
		t.Fatalf("r32 = %v filled %d, want %v", g.Heights, g.Filled, want)
	}
}

func hgtBytes(n int, at func(x, y int) int16) []byte {
	data := make([]byte, 2*n*n)
	for y := range n {
		for x := range n {
			binary.BigEndian.PutUint16(data[2*(y*n+x):], uint16(at(x, y)))
		}
	}
	return data
}

func TestDecodeHGTFillsVoids(t *testing.T) {
	const n = 1201
	// A plane rising east, with negative heights below sea level, and a 3x3 void whose centre is only reachable through the void's ring.
	plane := func(x, y int) int16 { return int16(x - 400) }
	data := hgtBytes(n, func(x, y int) int16 {
		if x >= 10 && x <= 12 && y >= 20 && y <= 22 {
			return hgtVoid
		}
		return plane(x, y)
	})
	g, err := DecodeHGT(data, "/dem/N45E007.hgt")
	if err != nil {
		t.Fatal(err)
	}
	if g.Cols != n || g.Rows != n || g.Filled != 9 || !g.HasLat || g.CentreLat != 45.5 || g.CellUnit != UnitDegree {
		t.Fatalf("hgt grid = %dx%d filled %d lat %v %v unit %s", g.Cols, g.Rows, g.Filled, g.HasLat, g.CentreLat, g.CellUnit)
	}
	if !g.HasCorner || g.West != 7 || g.North != 46 {
		t.Fatalf("hgt corner %v %v (%v)", g.West, g.North, g.HasCorner)
	}
	for y := range n {
		for x := range n {
			if x >= 10 && x <= 12 && y >= 20 && y <= 22 {
				continue
			}
			if got := g.Heights[y*n+x]; got != float64(plane(x, y)) {
				t.Fatalf("height(%d,%d) = %v, want %v", x, y, got, plane(x, y))
			}
		}
	}
	// Each ring takes the mean of the cells filled before it: the west side of the void sees only column 9, the north and south middles see columns 10-12, and the centre the whole ring.
	for p, want := range map[[2]int]float64{{10, 21}: 9, {12, 21}: 13, {11, 20}: 11, {11, 22}: 11, {10, 20}: 9.6, {11, 21}: 11} {
		if got := g.Heights[p[1]*n+p[0]]; math.Abs(got-(want-400)) > 1e-9 {
			t.Fatalf("filled (%d,%d) = %v, want %v", p[0], p[1], got, want-400)
		}
	}
	lo, hi := g.Range()
	if lo != -400 || hi != 800 {
		t.Fatalf("range = %v..%v", lo, hi)
	}
	x, y, ok := g.CellMetres()
	if !ok || math.Abs(y-92.66) > 0.01 || math.Abs(x-y*math.Cos(45.5*math.Pi/180)) > 1e-9 {
		t.Fatalf("cell metres = %v x %v (%v)", x, y, ok)
	}
	if g, err := DecodeHGT(data, "tile.hgt"); err != nil || g.HasLat {
		t.Fatalf("unnamed tile: %v, %v", g.HasLat, err)
	} else if _, _, ok := g.CellMetres(); ok {
		t.Fatal("cell metres without a latitude")
	}
	if _, err := DecodeHGT(data[:100], "N00E000.hgt"); err == nil {
		t.Fatal("short hgt accepted")
	}
	allVoid := hgtBytes(n, func(x, y int) int16 { return hgtVoid })
	if _, err := DecodeHGT(allVoid, "N00E000.hgt"); err == nil || !strings.Contains(err.Error(), "void") {
		t.Fatalf("all-void hgt: %v", err)
	}
}

const ascSample = `ncols 4
nrows 3
xllcorner 500000
yllcorner 4100000
cellsize 30
NODATA_value -9999
1 2 3 4
5 -9999 7 8
9 10 11 12.5
`

func TestDecodeASC(t *testing.T) {
	g, err := DecodeASC([]byte(ascSample))
	if err != nil {
		t.Fatal(err)
	}
	want := []float64{1, 2, 3, 4, 5, (1 + 2 + 3 + 5 + 7 + 9 + 10 + 11) / 8.0, 7, 8, 9, 10, 11, 12.5}
	if g.Cols != 4 || g.Rows != 3 || g.Filled != 1 || !slices.Equal(g.Heights, want) {
		t.Fatalf("asc = %dx%d filled %d %v", g.Cols, g.Rows, g.Filled, g.Heights)
	}
	if x, y, ok := g.CellMetres(); !ok || x != 30 || y != 30 {
		t.Fatalf("cell = %v x %v (%v)", x, y, ok)
	}
	geo := strings.Replace(strings.Replace(ascSample, "500000", "7.0", 1), "4100000", "45.0", 1)
	geo = strings.Replace(geo, "cellsize 30", "CELLSIZE 0.000833333333", 1)
	g, err = DecodeASC([]byte(geo))
	if err != nil {
		t.Fatal(err)
	}
	if g.CellUnit != UnitDegree || !g.HasLat || math.Abs(g.CentreLat-(45+0.000833333333*1.5)) > 1e-12 {
		t.Fatalf("geographic asc: unit %s lat %v", g.CellUnit, g.CentreLat)
	}
	if !g.HasCorner || math.Abs(g.West-(7+0.000833333333/2)) > 1e-12 || math.Abs(g.North-(45+0.000833333333*2.5)) > 1e-12 {
		t.Fatalf("geographic asc corner %v %v (%v)", g.West, g.North, g.HasCorner)
	}
	for _, bad := range []string{
		"",
		"ncols 2\nnrows 2\ncellsize 1\n1 2 3",
		"ncols 2\nnrows 2\ncellsize 1\n1 2 3 4 5",
		"ncols 2\nnrows 2\n1 2 3 4",
		"ncols 2\nnrows 2\ncellsize 1\nfoo 1\n1 2 3 4",
		"ncols 2.5\nnrows 2\ncellsize 1\n1 2 3 4",
		"ncols 99999999\nnrows 99999999\ncellsize 1\n1",
		"ncols 2\nnrows 2\ncellsize 1\n1 x 3 4",
		"ncols 2\nnrows 2\ncellsize 1\nNODATA_value 0\n0 0 0 0",
	} {
		if _, err := DecodeASC([]byte(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

// tiffImage describes a test GeoTIFF.
type tiffImage struct {
	order        binary.ByteOrder
	cols, rows   int
	tileW, tileH int // 0 for strips
	rowsPerStrip int
	sampleFormat uint16
	bits         uint16
	compression  uint16
	predictor    uint16
	geographic   bool
	plain        bool // no GeoTIFF tags
	nodata       string
	sample       func(x, y int) float64
}

func (ti tiffImage) putSample(b []byte, v float64) {
	switch {
	case ti.sampleFormat == 3 && ti.bits == 32:
		ti.order.PutUint32(b, math.Float32bits(float32(v)))
	case ti.sampleFormat == 3 && ti.bits == 64:
		ti.order.PutUint64(b, math.Float64bits(v))
	case ti.bits == 16:
		ti.order.PutUint16(b, uint16(int16(v)))
		if ti.sampleFormat == 1 {
			ti.order.PutUint16(b, uint16(v))
		}
	case ti.bits == 32:
		ti.order.PutUint32(b, uint32(int32(v)))
	case ti.bits == 8:
		b[0] = byte(int8(v))
	}
}

// chunk returns the raw bytes of the chunkW x chunkH rectangle at (x0, y0), padded with zeros past the image, with the predictor applied.
func (ti tiffImage) chunk(x0, y0, w, h int) []byte {
	size := int(ti.bits / 8)
	out := make([]byte, w*h*size)
	for y := range h {
		row := out[y*w*size : (y+1)*w*size]
		for x := range w {
			if x0+x < ti.cols && y0+y < ti.rows {
				ti.putSample(row[x*size:], ti.sample(x0+x, y0+y))
			}
		}
		switch ti.predictor {
		case 2:
			for x := w - 1; x >= 1; x-- {
				switch size {
				case 1:
					row[x] -= row[x-1]
				case 2:
					ti.order.PutUint16(row[x*2:], ti.order.Uint16(row[x*2:])-ti.order.Uint16(row[x*2-2:]))
				case 4:
					ti.order.PutUint32(row[x*4:], ti.order.Uint32(row[x*4:])-ti.order.Uint32(row[x*4-4:]))
				}
			}
		case 3:
			planes := make([]byte, len(row))
			for x := range w {
				for b := range size {
					v := row[x*size+b]
					if ti.order == binary.LittleEndian {
						v = row[x*size+size-1-b]
					}
					planes[b*w+x] = v
				}
			}
			for i := len(planes) - 1; i >= 1; i-- {
				planes[i] -= planes[i-1]
			}
			copy(row, planes)
		}
	}
	return out
}

// tiffLZW encodes data as TIFF LZW with literal codes only, clearing the table before it would widen past 9 bits.
func tiffLZW(data []byte) []byte {
	var out []byte
	var acc uint32
	var nbits uint
	put := func(code uint32) {
		acc = acc<<9 | code
		nbits += 9
		for nbits >= 8 {
			out = append(out, byte(acc>>(nbits-8)))
			nbits -= 8
		}
	}
	for i, b := range data {
		if i%200 == 0 {
			put(256)
		}
		put(uint32(b))
	}
	put(257)
	if nbits > 0 {
		out = append(out, byte(acc<<(8-nbits)))
	}
	return out
}

func (ti tiffImage) compress(raw []byte) []byte {
	switch ti.compression {
	case 5:
		return tiffLZW(raw)
	case 8:
		var buf bytes.Buffer
		zw := zlib.NewWriter(&buf)
		zw.Write(raw)
		zw.Close()
		return buf.Bytes()
	}
	return raw
}

// encode writes the image as a TIFF with its chunks first and the IFD last.
func (ti tiffImage) encode() []byte {
	var chunks [][]byte
	if ti.tileW > 0 {
		for ty := 0; ty < ti.rows; ty += ti.tileH {
			for tx := 0; tx < ti.cols; tx += ti.tileW {
				chunks = append(chunks, ti.compress(ti.chunk(tx, ty, ti.tileW, ti.tileH)))
			}
		}
	} else {
		for y := 0; y < ti.rows; y += ti.rowsPerStrip {
			chunks = append(chunks, ti.compress(ti.chunk(0, y, ti.cols, min(ti.rowsPerStrip, ti.rows-y))))
		}
	}
	var body bytes.Buffer
	if ti.order == binary.LittleEndian {
		body.WriteString("II*\x00")
	} else {
		body.WriteString("MM\x00*")
	}
	body.Write(make([]byte, 4))
	var offsets, counts []uint32
	for _, c := range chunks {
		offsets = append(offsets, uint32(body.Len()))
		counts = append(counts, uint32(len(c)))
		body.Write(c)
	}
	type entry struct {
		tag, typ uint16
		vals     []byte
		count    int
	}
	u16 := func(tag uint16, v ...uint16) entry {
		b := make([]byte, 2*len(v))
		for i, x := range v {
			ti.order.PutUint16(b[2*i:], x)
		}
		return entry{tag, 3, b, len(v)}
	}
	u32 := func(tag uint16, v ...uint32) entry {
		b := make([]byte, 4*len(v))
		for i, x := range v {
			ti.order.PutUint32(b[4*i:], x)
		}
		return entry{tag, 4, b, len(v)}
	}
	f64 := func(tag uint16, v ...float64) entry {
		b := make([]byte, 8*len(v))
		for i, x := range v {
			ti.order.PutUint64(b[8*i:], math.Float64bits(x))
		}
		return entry{tag, 12, b, len(v)}
	}
	entries := []entry{
		u32(tagImageWidth, uint32(ti.cols)),
		u32(tagImageLength, uint32(ti.rows)),
		u16(tagBitsPerSample, ti.bits),
		u16(tagCompression, max(ti.compression, 1)),
		u16(262, 1),
		u16(tagSamplesPerPixel, 1),
		u16(tagPredictor, max(ti.predictor, 1)),
		u16(tagSampleFormat, ti.sampleFormat),
	}
	if ti.tileW > 0 {
		entries = append(entries, u16(tagTileWidth, uint16(ti.tileW)), u16(tagTileLength, uint16(ti.tileH)), u32(tagTileOffsets, offsets...), u32(tagTileByteCounts, counts...))
	} else {
		entries = append(entries, u32(tagStripOffsets, offsets...), u32(tagRowsPerStrip, uint32(ti.rowsPerStrip)), u32(tagStripByteCounts, counts...))
	}
	switch {
	case ti.plain:
	case ti.geographic:
		entries = append(entries, f64(tagModelPixelScale, 0.001, 0.001, 0), f64(tagModelTiepoint, 0, 0, 0, 10, 50, 0), u16(tagGeoKeyDirectory, 1, 1, 0, 1, keyModelType, 0, 1, modelTypeGeographic))
	default:
		entries = append(entries, f64(tagModelPixelScale, 10, 10, 0), u16(tagGeoKeyDirectory, 1, 1, 0, 2, keyModelType, 0, 1, modelTypeProjected, keyProjLinearUnits, 0, 1, 9001))
	}
	if ti.nodata != "" {
		entries = append(entries, entry{tagGDALNoData, 2, append([]byte(ti.nodata), 0), len(ti.nodata) + 1})
	}
	slices.SortFunc(entries, func(a, b entry) int { return int(a.tag) - int(b.tag) })
	// Values over 4 bytes go after the IFD.
	ifd := body.Len()
	ti.order.PutUint32(body.Bytes()[4:], uint32(ifd))
	extra := ifd + 2 + 12*len(entries) + 4
	var tail bytes.Buffer
	dir := make([]byte, 2+12*len(entries)+4)
	ti.order.PutUint16(dir, uint16(len(entries)))
	for i, e := range entries {
		p := dir[2+12*i:]
		ti.order.PutUint16(p, e.tag)
		ti.order.PutUint16(p[2:], e.typ)
		ti.order.PutUint32(p[4:], uint32(e.count))
		if len(e.vals) <= 4 {
			copy(p[8:12], e.vals)
		} else {
			ti.order.PutUint32(p[8:], uint32(extra+tail.Len()))
			tail.Write(e.vals)
		}
	}
	body.Write(dir)
	body.Write(tail.Bytes())
	return body.Bytes()
}

func ramp(x, y int) float64 { return float64(x)*1.5 - float64(y)*0.25 + 100 }

func TestDecodeGeoTIFF(t *testing.T) {
	cases := map[string]tiffImage{
		"float32 LZW tiled":           {order: binary.LittleEndian, cols: 37, rows: 21, tileW: 16, tileH: 16, sampleFormat: 3, bits: 32, compression: 5},
		"float32 deflate predictor 3": {order: binary.BigEndian, cols: 19, rows: 7, rowsPerStrip: 3, sampleFormat: 3, bits: 32, compression: 8, predictor: 3},
		"float32 LZW predictor 3 LE":  {order: binary.LittleEndian, cols: 19, rows: 7, tileW: 16, tileH: 16, sampleFormat: 3, bits: 32, compression: 5, predictor: 3},
		"float64 strips":              {order: binary.LittleEndian, cols: 5, rows: 4, rowsPerStrip: 4, sampleFormat: 3, bits: 64},
		"int16 deflate predictor 2":   {order: binary.BigEndian, cols: 23, rows: 9, rowsPerStrip: 2, sampleFormat: 2, bits: 16, compression: 8, predictor: 2},
		"uint16 uncompressed":         {order: binary.LittleEndian, cols: 8, rows: 5, rowsPerStrip: 2, sampleFormat: 1, bits: 16},
		"int32 LZW predictor 2 tiled": {order: binary.LittleEndian, cols: 17, rows: 17, tileW: 16, tileH: 16, sampleFormat: 2, bits: 32, compression: 5, predictor: 2},
	}
	for name, ti := range cases {
		t.Run(name, func(t *testing.T) {
			ti.sample = func(x, y int) float64 {
				v := ramp(x, y)
				if ti.sampleFormat == 3 {
					return v
				}
				if ti.sampleFormat == 2 {
					return math.Floor(v) - 300
				}
				return math.Floor(v)
			}
			g, err := DecodeGeoTIFF(ti.encode())
			if err != nil {
				t.Fatal(err)
			}
			if g.Cols != ti.cols || g.Rows != ti.rows {
				t.Fatalf("size %dx%d", g.Cols, g.Rows)
			}
			for y := range ti.rows {
				for x := range ti.cols {
					if got, want := g.Heights[y*ti.cols+x], ti.sample(x, y); got != want {
						t.Fatalf("height(%d,%d) = %v, want %v", x, y, got, want)
					}
				}
			}
			if x, y, ok := g.CellMetres(); !ok || x != 10 || y != 10 {
				t.Fatalf("cell = %v x %v (%v)", x, y, ok)
			}
		})
	}
}

func TestDecodeGeoTIFFNoDataAndGeographic(t *testing.T) {
	ti := tiffImage{order: binary.LittleEndian, cols: 6, rows: 4, rowsPerStrip: 4, sampleFormat: 3, bits: 32, geographic: true, nodata: "-3.4e+38"}
	ti.sample = func(x, y int) float64 {
		if x == 2 && y == 1 {
			return -3.4e38
		}
		return 5
	}
	g, err := DecodeGeoTIFF(ti.encode())
	if err != nil {
		t.Fatal(err)
	}
	if g.Filled != 1 || g.Heights[1*6+2] != 5 {
		t.Fatalf("filled %d, height %v", g.Filled, g.Heights[1*6+2])
	}
	if g.CellUnit != UnitDegree || !g.HasLat || math.Abs(g.CentreLat-(50-2*0.001)) > 1e-12 {
		t.Fatalf("unit %s lat %v", g.CellUnit, g.CentreLat)
	}
	// The tie point is the first pixel's corner, so its centre is half a cell inside.
	if !g.HasCorner || math.Abs(g.West-10.0005) > 1e-12 || math.Abs(g.North-49.9995) > 1e-12 {
		t.Fatalf("corner %v %v (%v)", g.West, g.North, g.HasCorner)
	}
}

func TestDecodeTIFFWithoutGeoKeys(t *testing.T) {
	ti := tiffImage{order: binary.LittleEndian, cols: 3, rows: 2, rowsPerStrip: 2, sampleFormat: 1, bits: 16, plain: true, sample: func(x, y int) float64 { return float64(x * 30000) }}
	g, err := DecodeGeoTIFF(ti.encode())
	if err != nil {
		t.Fatal(err)
	}
	if g.Metric || g.Full != 65535 || g.CellUnit != "" || g.Heights[2] != 60000 {
		t.Fatalf("plain 16-bit TIFF: metric %v full %v unit %q heights %v", g.Metric, g.Full, g.CellUnit, g.Heights)
	}
	ti.sampleFormat = 3
	ti.bits = 32
	if g, err := DecodeGeoTIFF(ti.encode()); err != nil || !g.Metric {
		t.Fatalf("plain float TIFF: %v, %v", g, err)
	}
}

// TestIsImageTIFF: an untagged TIFF of unsigned 8- or 16-bit samples, or of several bands, is a plain image; float, signed or 32-bit samples and any GeoTIFF are elevation grids.
func TestIsImageTIFF(t *testing.T) {
	plain := func(sf, bits uint16, geo bool) []byte {
		return tiffImage{order: binary.LittleEndian, cols: 3, rows: 2, rowsPerStrip: 2, sampleFormat: sf, bits: bits, plain: !geo, sample: func(x, y int) float64 { return float64(x) }}.encode()
	}
	for _, c := range []struct {
		name string
		data []byte
		want bool
	}{
		{"uint16 untagged", plain(1, 16, false), true},
		{"uint8 untagged", plain(1, 8, false), true},
		{"uint16 GeoTIFF", plain(1, 16, true), false},
		{"uint32 untagged", plain(1, 32, false), false},
		{"int16 untagged", plain(2, 16, false), false},
		{"float32 untagged", plain(3, 32, false), false},
		{"not a TIFF", []byte("PNG not a tiff"), false},
	} {
		if got := IsImageTIFF(c.data); got != c.want {
			t.Errorf("%s: IsImageTIFF = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestDecodeGeoTIFFRejects(t *testing.T) {
	base := tiffImage{order: binary.LittleEndian, cols: 4, rows: 4, rowsPerStrip: 4, sampleFormat: 3, bits: 32, sample: ramp}
	good := base.encode()
	rgb := slices.Clone(good)
	for _, data := range [][]byte{nil, []byte("II*\x00"), []byte("II+\x00\x08\x00\x00\x00"), good[:len(good)-20], good[:40]} {
		if _, err := DecodeGeoTIFF(data); err == nil {
			t.Errorf("accepted %d bytes", len(data))
		}
	}
	// SamplesPerPixel 3.
	if i := bytes.Index(rgb, []byte{tagSamplesPerPixel & 0xff, tagSamplesPerPixel >> 8, 3, 0, 1, 0, 0, 0, 1, 0}); i >= 0 {
		rgb[i+8] = 3
		if _, err := DecodeGeoTIFF(rgb); err == nil || !strings.Contains(err.Error(), "one band") {
			t.Errorf("RGB TIFF: %v", err)
		}
	} else {
		t.Fatal("SamplesPerPixel entry not found")
	}
	bad := base
	bad.bits = 24
	if _, err := DecodeGeoTIFF(bad.encode()); err == nil {
		t.Error("24-bit float accepted")
	}
	bad = base
	bad.predictor = 2
	if _, err := DecodeGeoTIFF(bad.encode()); err == nil {
		t.Error("horizontal predictor on floats accepted")
	}
}

func FuzzDecodeGeoTIFF(f *testing.F) {
	for _, ti := range []tiffImage{
		{order: binary.LittleEndian, cols: 5, rows: 3, tileW: 16, tileH: 16, sampleFormat: 3, bits: 32, compression: 5, sample: ramp},
		{order: binary.BigEndian, cols: 5, rows: 3, rowsPerStrip: 2, sampleFormat: 2, bits: 16, compression: 8, predictor: 2, sample: ramp},
		{order: binary.LittleEndian, cols: 4, rows: 4, rowsPerStrip: 4, sampleFormat: 3, bits: 32, predictor: 3, geographic: true, nodata: "0", sample: ramp},
	} {
		f.Add(ti.encode())
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		g, err := decodeGeoTIFF(data, 1<<16)
		if err == nil && len(g.Heights) != g.Cols*g.Rows {
			t.Fatalf("%dx%d grid with %d heights", g.Cols, g.Rows, len(g.Heights))
		}
	})
}

func FuzzDecodeASC(f *testing.F) {
	f.Add([]byte(ascSample))
	f.Add([]byte("ncols 2\nnrows 2\nxllcenter 7\nyllcenter 45\ndx 0.001\ndy 0.002\n1 2 3 4\n"))
	f.Add([]byte(fmt.Sprintf("ncols 3\nnrows 2\ncellsize 1\nnodata_value nan\n%s", "1 nan 3 4 5 inf")))
	f.Fuzz(func(t *testing.T, data []byte) {
		g, err := decodeASC(data, 1<<16)
		if err == nil && len(g.Heights) != g.Cols*g.Rows {
			t.Fatalf("%dx%d grid with %d heights", g.Cols, g.Rows, len(g.Heights))
		}
	})
}
