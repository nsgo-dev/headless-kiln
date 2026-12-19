package dem

import (
	"encoding/binary"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

// FormatHGT is an SRTM tile: big-endian signed 16-bit metres, north row first, one degree square with shared edges.
const FormatHGT = "hgt"

// hgtVoid marks a sample SRTM could not measure.
const hgtVoid = -32768

// DecodeHGT reads an SRTM `.hgt` tile of 1201 x 1201 (3 arc-seconds) or 3601 x 3601 (1 arc-second) samples, filling voids from their neighbours. name is the file's name: its latitude, as in N37W122.hgt, places the tile for CellMetres.
func DecodeHGT(data []byte, name string) (*Grid, error) {
	var n int
	switch len(data) {
	case 2 * 1201 * 1201:
		n = 1201
	case 2 * 3601 * 3601:
		n = 3601
	default:
		return nil, fmt.Errorf("dem: hgt: %d bytes is neither a 1201x1201 nor a 3601x3601 tile", len(data))
	}
	cell := 1.0 / float64(n-1)
	g := &Grid{Format: FormatHGT, Cols: n, Rows: n, Heights: make([]float64, n*n), Metric: true, CellX: cell, CellY: cell, CellUnit: UnitDegree}
	if lat, ok := hgtLatitude(name); ok {
		g.CentreLat, g.HasLat = lat+0.5, true
		// Samples lie on the tile's edges, so the first is its north-west corner.
		if lon, ok := hgtLongitude(name); ok {
			g.West, g.North, g.HasCorner = lon, lat+1, true
		}
	}
	void := make([]bool, n*n)
	for i := range g.Heights {
		v := int16(binary.BigEndian.Uint16(data[2*i:]))
		if v == hgtVoid {
			void[i] = true
			continue
		}
		g.Heights[i] = float64(v)
	}
	var err error
	if g.Filled, err = fillVoids(g.Heights, void, n, n); err != nil {
		return nil, fmt.Errorf("dem: hgt: %w", err)
	}
	return g, nil
}

// hgtLatitude reads the south edge's latitude from a tile name such as N37W122 or s12e130.
func hgtLatitude(name string) (float64, bool) {
	base := strings.ToUpper(filepath.Base(name))
	if len(base) < 3 || (base[0] != 'N' && base[0] != 'S') {
		return 0, false
	}
	lat, err := strconv.Atoi(base[1:3])
	if err != nil || lat > 90 {
		return 0, false
	}
	if base[0] == 'S' {
		lat = -lat
	}
	return float64(lat), true
}

// hgtLongitude reads the west edge's longitude from a tile name such as N37W122 or s12e130.
func hgtLongitude(name string) (float64, bool) {
	base := strings.ToUpper(filepath.Base(name))
	if len(base) < 7 || (base[3] != 'E' && base[3] != 'W') {
		return 0, false
	}
	lon, err := strconv.Atoi(base[4:7])
	if err != nil || lon > 180 {
		return 0, false
	}
	if base[3] == 'W' {
		lon = -lon
	}
	return float64(lon), true
}
