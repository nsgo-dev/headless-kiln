package dem

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// FormatASC is an Esri ASCII grid: a key-value header, then rows of numbers, north row first.
const FormatASC = "asc"

// DecodeASC reads an Esri ASCII grid, filling NODATA_value cells from their neighbours. The cell size is taken as metres unless it is below 0.01 with the lower-left corner inside longitude and latitude, which marks a geographic grid in degrees.
func DecodeASC(data []byte) (*Grid, error) {
	g, err := decodeASC(data, MaxSamples)
	if err != nil {
		return nil, fmt.Errorf("dem: asc: %w", err)
	}
	return g, nil
}

func decodeASC(data []byte, limit int) (*Grid, error) {
	t := &ascTokens{data: data}
	header := map[string]float64{}
	var first []byte
	for {
		tok := t.next()
		if tok == nil {
			return nil, fmt.Errorf("no grid values after the header")
		}
		if c := tok[0]; c == '-' || c == '+' || c == '.' || (c >= '0' && c <= '9') {
			first = tok
			break
		}
		key := strings.ToLower(string(tok))
		val := t.next()
		if val == nil {
			return nil, fmt.Errorf("header key %s has no value", key)
		}
		v, err := strconv.ParseFloat(string(val), 64)
		if err != nil {
			return nil, fmt.Errorf("header key %s: %q is not a number", key, val)
		}
		switch key {
		case "ncols", "nrows", "xllcorner", "yllcorner", "xllcenter", "yllcenter", "cellsize", "dx", "dy", "nodata_value":
		default:
			return nil, fmt.Errorf("unknown header key %q", key)
		}
		if _, dup := header[key]; dup {
			return nil, fmt.Errorf("header key %s given twice", key)
		}
		header[key] = v
	}
	nc, okc := header["ncols"]
	nr, okr := header["nrows"]
	if !okc || !okr {
		return nil, fmt.Errorf("header needs ncols and nrows")
	}
	if nc != math.Trunc(nc) || nr != math.Trunc(nr) || nc > float64(limit) || nr > float64(limit) {
		return nil, fmt.Errorf("ncols %g and nrows %g must be whole numbers within %d", nc, nr, limit)
	}
	cols, rows := int(nc), int(nr)
	if err := checkDims(cols, rows, limit); err != nil {
		return nil, err
	}
	// Each value takes at least one character and a separator.
	if cols*rows > (len(data)+1)/2 {
		return nil, fmt.Errorf("%dx%d grid needs %d values, more than the file can hold", cols, rows, cols*rows)
	}
	cellX, cellY := header["cellsize"], header["cellsize"]
	if _, ok := header["cellsize"]; !ok {
		cellX, cellY = header["dx"], header["dy"]
	}
	if !(cellX > 0) || !(cellY > 0) || math.IsInf(cellX, 0) || math.IsInf(cellY, 0) {
		return nil, fmt.Errorf("header needs a positive cellsize (or dx and dy)")
	}
	nodata, hasNodata := header["nodata_value"]

	g := &Grid{Format: FormatASC, Cols: cols, Rows: rows, Heights: make([]float64, cols*rows), Metric: true, CellX: cellX, CellY: cellY, CellUnit: UnitMetre}
	if x, y, ok := ascLowerLeft(header, cellX, cellY); ok && cellX < 0.01 && cellY < 0.01 && math.Abs(x) <= 180 && math.Abs(y) <= 90 {
		g.CellUnit = UnitDegree
		g.CentreLat = y + cellY*float64(rows)/2
		g.HasLat = math.Abs(g.CentreLat) <= 90
		// The corner is the extent's, half a cell outside the first sample.
		g.West, g.North = x+cellX/2, y+cellY*float64(rows)-cellY/2
		g.HasCorner = g.HasLat
	}
	void := make([]bool, cols*rows)
	tok := first
	for i := range g.Heights {
		if tok == nil {
			return nil, fmt.Errorf("%dx%d grid has only %d values", cols, rows, i)
		}
		v, err := strconv.ParseFloat(string(tok), 64)
		if err != nil {
			return nil, fmt.Errorf("value %d: %q is not a number", i+1, tok)
		}
		if math.IsNaN(v) || math.IsInf(v, 0) || (hasNodata && v == nodata) {
			void[i] = true
		} else {
			g.Heights[i] = v
		}
		tok = t.next()
	}
	if tok != nil {
		return nil, fmt.Errorf("%dx%d grid has more than %d values", cols, rows, cols*rows)
	}
	var err error
	if g.Filled, err = fillVoids(g.Heights, void, cols, rows); err != nil {
		return nil, err
	}
	return g, nil
}

// ascLowerLeft returns the lower-left corner of the grid's extent.
func ascLowerLeft(h map[string]float64, cellX, cellY float64) (float64, float64, bool) {
	x, okx := h["xllcorner"]
	y, oky := h["yllcorner"]
	if cx, ok := h["xllcenter"]; ok {
		x, okx = cx-cellX/2, true
	}
	if cy, ok := h["yllcenter"]; ok {
		y, oky = cy-cellY/2, true
	}
	return x, y, okx && oky
}

// ascTokens splits the file into whitespace-separated tokens without copying it.
type ascTokens struct {
	data []byte
	pos  int
}

func (t *ascTokens) next() []byte {
	for t.pos < len(t.data) && isASCSpace(t.data[t.pos]) {
		t.pos++
	}
	if t.pos >= len(t.data) {
		return nil
	}
	start := t.pos
	for t.pos < len(t.data) && !isASCSpace(t.data[t.pos]) {
		t.pos++
	}
	return t.data[start:t.pos]
}

func isASCSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == '\v'
}
