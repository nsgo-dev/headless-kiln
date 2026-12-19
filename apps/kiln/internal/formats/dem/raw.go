package dem

import (
	"encoding/binary"
	"fmt"
	"math"
)

// RAW layouts.
const (
	// FormatR16 is Unreal's Landscape heightmap: 16-bit little-endian unsigned samples, row 0 at the -Z edge and columns along +X, as `kiln terrain -export unreal` writes it.
	FormatR16 = "r16"
	// FormatUnityRaw is Unity's terrain heightmap: the same samples with X mirrored against Kiln's axes, as `kiln terrain -export unity` writes it.
	FormatUnityRaw = "raw"
	// FormatR32 is 32-bit little-endian float samples in metres, the float RAW of World Machine and Gaea; neither Unity nor Unreal reads or writes one.
	FormatR32 = "r32"
)

// DecodeRaw16 reads 16-bit little-endian unsigned samples, cols x rows, or a square inferred from the length when both are zero. format is FormatR16 or FormatUnityRaw; the latter mirrors columns back into Kiln's axes.
func DecodeRaw16(data []byte, cols, rows int, format string) (*Grid, error) {
	if format != FormatR16 && format != FormatUnityRaw {
		return nil, fmt.Errorf("dem: unknown 16-bit RAW layout %q", format)
	}
	cols, rows, err := rawDims(len(data), 2, cols, rows, MaxSamples)
	if err != nil {
		return nil, fmt.Errorf("dem: %s: %w", format, err)
	}
	g := &Grid{Format: format, Cols: cols, Rows: rows, Heights: make([]float64, cols*rows), Full: 65535}
	for y := range rows {
		for x := range cols {
			sx := x
			if format == FormatUnityRaw {
				sx = cols - 1 - x
			}
			g.Heights[y*cols+x] = float64(binary.LittleEndian.Uint16(data[2*(y*cols+sx):]))
		}
	}
	return g, nil
}

// DecodeRaw32 reads 32-bit little-endian float samples in metres, cols x rows, or a square inferred from the length when both are zero. NaN samples are voids filled from their neighbours.
func DecodeRaw32(data []byte, cols, rows int) (*Grid, error) {
	cols, rows, err := rawDims(len(data), 4, cols, rows, MaxSamples)
	if err != nil {
		return nil, fmt.Errorf("dem: r32: %w", err)
	}
	g := &Grid{Format: FormatR32, Cols: cols, Rows: rows, Heights: make([]float64, cols*rows), Metric: true}
	void := make([]bool, cols*rows)
	for i := range g.Heights {
		v := float64(math.Float32frombits(binary.LittleEndian.Uint32(data[4*i:])))
		if math.IsNaN(v) || math.IsInf(v, 0) {
			void[i] = true
			continue
		}
		g.Heights[i] = v
	}
	if g.Filled, err = fillVoids(g.Heights, void, cols, rows); err != nil {
		return nil, fmt.Errorf("dem: r32: %w", err)
	}
	return g, nil
}

func rawDims(n, bytesPer, cols, rows, limit int) (int, int, error) {
	if cols < 0 || rows < 0 || (cols == 0) != (rows == 0) {
		return 0, 0, fmt.Errorf("give both columns and rows, or neither for a square, got %dx%d", cols, rows)
	}
	if n%bytesPer != 0 {
		return 0, 0, fmt.Errorf("%d bytes is not a whole number of %d-byte samples", n, bytesPer)
	}
	samples := n / bytesPer
	if cols == 0 {
		side := int(math.Round(math.Sqrt(float64(samples))))
		if side*side != samples {
			return 0, 0, fmt.Errorf("%d samples is not a square; give its columns and rows", samples)
		}
		cols, rows = side, side
	}
	if err := checkDims(cols, rows, limit); err != nil {
		return 0, 0, err
	}
	if cols*rows != samples {
		return 0, 0, fmt.Errorf("%dx%d needs %d bytes, the file has %d", cols, rows, cols*rows*bytesPer, n)
	}
	return cols, rows, nil
}
