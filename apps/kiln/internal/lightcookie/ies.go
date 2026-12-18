package lightcookie

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
)

// Limits that keep a malformed or hostile IES file from allocating without bound.
const (
	maxIESBytes  = 16 << 20
	maxIESAngles = 10000
	maxIESValues = 4 << 20
)

// Photometric types of LM-63 (field 6 of the first data line).
const (
	PhotometricC = 1
	PhotometricB = 2
	PhotometricA = 3
)

// Horizontal symmetries of a type C file, from its first and last horizontal angle.
const (
	SymmetryRotational = "rotational" // one horizontal angle
	SymmetryQuadrant   = "quadrant"   // 0 to 90
	SymmetryBilateral  = "bilateral"  // 0 to 180, or 90 to 270
	SymmetryFull       = "full"       // 0 to 360
)

// Photometry is a parsed IES LM-63 file with its multipliers applied to the candela table.
type Photometry struct {
	// Format is LM-63-1986, LM-63-1991, LM-63-1995 or LM-63-2002, from the first line.
	Format   string
	Keywords map[string]string
	// Tilt is NONE, INCLUDE or the file a TILT=<file> line names; kiln never applies tilt.
	Tilt            string
	Lamps           int
	LumensPerLamp   float64 // -1 for absolute photometry
	Multiplier      float64
	PhotometricType int
	UnitsType       int // 1 feet, 2 metres
	Width           float64
	Length          float64
	Height          float64
	BallastFactor   float64
	// BallastLampFactor is LM-63-1995's ballast-lamp photometric factor, "future use" (1) in 2002.
	BallastLampFactor float64
	InputWatts        float64
	Vertical          []float64
	Horizontal        []float64
	// Candela holds Candela[h][v] for Horizontal[h] and Vertical[v], multipliers applied.
	Candela  [][]float64
	Symmetry string
}

// ParseIES reads an IES LM-63 file (1986, 1991, 1995 or 2002).
func ParseIES(r io.Reader) (*Photometry, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxIESBytes+1))
	if err != nil {
		return nil, fmt.Errorf("ies: read: %w", err)
	}
	if len(data) > maxIESBytes {
		return nil, fmt.Errorf("ies: file is larger than %d bytes", maxIESBytes)
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	text := strings.ReplaceAll(strings.ReplaceAll(string(data), "\r\n", "\n"), "\r", "\n")
	lines := strings.Split(text, "\n")
	p := &Photometry{Keywords: map[string]string{}}

	first := 0
	head := strings.ToUpper(strings.TrimSpace(lines[0]))
	switch {
	case strings.HasPrefix(head, "IESNA:LM-63-2002"):
		p.Format, first = "LM-63-2002", 1
	case strings.HasPrefix(head, "IESNA:LM-63-1995"):
		p.Format, first = "LM-63-1995", 1
	case strings.HasPrefix(head, "IESNA91"):
		p.Format, first = "LM-63-1991", 1
	case strings.HasPrefix(head, "IESNA"):
		p.Format, first = strings.TrimSpace(lines[0]), 1
	default:
		p.Format = "LM-63-1986"
	}

	tiltLine := -1
	last := ""
	for i := first; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if strings.HasPrefix(strings.ToUpper(line), "TILT") {
			key, val, ok := strings.Cut(line, "=")
			if ok && strings.EqualFold(strings.TrimSpace(key), "TILT") {
				p.Tilt = strings.TrimSpace(val)
				tiltLine = i
				break
			}
		}
		if !strings.HasPrefix(line, "[") {
			continue
		}
		end := strings.Index(line, "]")
		if end < 0 {
			continue
		}
		key := strings.ToUpper(strings.TrimSpace(line[1:end]))
		val := strings.TrimSpace(line[end+1:])
		if key == "MORE" && last != "" {
			p.Keywords[last] += "\n" + val
			continue
		}
		if prev, ok := p.Keywords[key]; ok {
			val = prev + "\n" + val
		}
		p.Keywords[key] = val
		last = key
	}
	if tiltLine < 0 {
		return nil, fmt.Errorf("ies: no TILT= line")
	}
	if p.Tilt == "" {
		return nil, fmt.Errorf("ies: TILT= names nothing; want NONE, INCLUDE or a file")
	}

	toks := strings.FieldsFunc(strings.Join(lines[tiltLine+1:], "\n"), func(r rune) bool {
		return r == ' ' || r == '\t' || r == '\n' || r == ','
	})
	rd := &tokens{toks: toks}

	if strings.EqualFold(p.Tilt, "INCLUDE") {
		p.Tilt = "INCLUDE"
		rd.num("tilt lamp-to-luminaire geometry")
		n := rd.count("tilt angle count", maxIESAngles)
		for range 2 * n {
			rd.num("tilt data")
		}
	} else if strings.EqualFold(p.Tilt, "NONE") {
		p.Tilt = "NONE"
	}

	p.Lamps = rd.count("number of lamps", 1<<20)
	p.LumensPerLamp = rd.num("lumens per lamp")
	p.Multiplier = rd.num("candela multiplier")
	nv := rd.count("number of vertical angles", maxIESAngles)
	nh := rd.count("number of horizontal angles", maxIESAngles)
	p.PhotometricType = rd.count("photometric type", 3)
	p.UnitsType = rd.count("units type", 2)
	p.Width = rd.num("width")
	p.Length = rd.num("length")
	p.Height = rd.num("height")
	p.BallastFactor = rd.num("ballast factor")
	p.BallastLampFactor = rd.num("ballast-lamp photometric factor")
	p.InputWatts = rd.num("input watts")
	if rd.err != nil {
		return nil, rd.err
	}
	if nv < 1 || nh < 1 {
		return nil, fmt.Errorf("ies: want at least one vertical and one horizontal angle, got %d and %d", nv, nh)
	}
	if nv*nh > maxIESValues {
		return nil, fmt.Errorf("ies: %d x %d candela values is more than %d", nv, nh, maxIESValues)
	}
	if p.PhotometricType < 1 {
		return nil, fmt.Errorf("ies: photometric type must be 1 (C), 2 (B) or 3 (A), got %d", p.PhotometricType)
	}
	if p.UnitsType < 1 {
		return nil, fmt.Errorf("ies: units type must be 1 (feet) or 2 (metres), got %d", p.UnitsType)
	}
	if p.Multiplier < 0 || p.BallastFactor < 0 || p.BallastLampFactor < 0 {
		return nil, fmt.Errorf("ies: multipliers must not be negative")
	}
	p.Vertical = make([]float64, nv)
	for i := range p.Vertical {
		p.Vertical[i] = rd.num("vertical angle")
	}
	p.Horizontal = make([]float64, nh)
	for i := range p.Horizontal {
		p.Horizontal[i] = rd.num("horizontal angle")
	}
	scale := p.Multiplier * p.BallastFactor * p.BallastLampFactor
	p.Candela = make([][]float64, nh)
	for h := range p.Candela {
		row := make([]float64, nv)
		for v := range row {
			c := rd.num("candela value")
			if c < 0 && rd.err == nil {
				rd.err = fmt.Errorf("ies: candela value %d of horizontal angle %d is negative (%g)", v+1, h+1, c)
			}
			row[v] = c * scale
		}
		p.Candela[h] = row
	}
	if rd.err != nil {
		return nil, rd.err
	}
	if err := checkAscending("vertical", p.Vertical); err != nil {
		return nil, err
	}
	if err := checkAscending("horizontal", p.Horizontal); err != nil {
		return nil, err
	}
	if p.PhotometricType == PhotometricC {
		if p.Vertical[0] < 0 || p.Vertical[nv-1] > 180 {
			return nil, fmt.Errorf("ies: type C vertical angles must lie in 0..180, got %g..%g", p.Vertical[0], p.Vertical[nv-1])
		}
		sym, err := typeCSymmetry(p.Horizontal)
		if err != nil {
			return nil, err
		}
		p.Symmetry = sym
	}
	return p, nil
}

func checkAscending(name string, a []float64) error {
	for i := 1; i < len(a); i++ {
		if !(a[i] > a[i-1]) {
			return fmt.Errorf("ies: %s angles must increase, got %g after %g", name, a[i], a[i-1])
		}
	}
	return nil
}

func typeCSymmetry(h []float64) (string, error) {
	first, last := h[0], h[len(h)-1]
	switch {
	case len(h) == 1:
		return SymmetryRotational, nil
	case first == 0 && last == 90:
		return SymmetryQuadrant, nil
	case first == 0 && last == 180, first == 90 && last == 270:
		return SymmetryBilateral, nil
	case first == 0 && last > 180 && last <= 360:
		return SymmetryFull, nil
	}
	return "", fmt.Errorf("ies: type C horizontal angles %g..%g match no LM-63 symmetry (0, 0..90, 0..180, 90..270 or 0..360)", first, last)
}

// tokens reads numbers in order, keeping the first error.
type tokens struct {
	toks []string
	i    int
	err  error
}

func (t *tokens) num(what string) float64 {
	if t.err != nil {
		return 0
	}
	if t.i >= len(t.toks) {
		t.err = fmt.Errorf("ies: file ends before the %s", what)
		return 0
	}
	s := t.toks[t.i]
	t.i++
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		t.err = fmt.Errorf("ies: %s %q is not a finite number", what, s)
		return 0
	}
	return v
}

func (t *tokens) count(what string, max int) int {
	v := t.num(what)
	if t.err != nil {
		return 0
	}
	if v != math.Trunc(v) || v < 0 || v > float64(max) {
		t.err = fmt.Errorf("ies: %s must be a whole number in 0..%d, got %g", what, max, v)
		return 0
	}
	return int(v)
}

// Intensity returns the luminous intensity toward vertical angle v (0 is nadir, straight down the luminaire's axis; 180 straight up) and horizontal angle h, both in degrees, for a type C file: bilinear in the table, with its horizontal symmetry unfolded, and zero outside its vertical range.
func (p *Photometry) Intensity(v, h float64) float64 {
	nv := len(p.Vertical)
	if v < p.Vertical[0] || v > p.Vertical[nv-1] {
		return 0
	}
	h = math.Mod(h, 360)
	if h < 0 {
		h += 360
	}
	switch p.Symmetry {
	case SymmetryRotational:
		return interp1(p.Vertical, p.Candela[0], v)
	case SymmetryQuadrant:
		if h > 180 {
			h = 360 - h
		}
		if h > 90 {
			h = 180 - h
		}
	case SymmetryBilateral:
		if p.Horizontal[0] == 0 {
			if h > 180 {
				h = 360 - h
			}
		} else if h < 90 || h > 270 {
			h = math.Mod(540-h, 360)
		}
	}
	hs := p.Horizontal
	n := len(hs)
	// Full symmetry may stop short of 360; the gap wraps back to the first plane.
	if h > hs[n-1] {
		span := 360 - hs[n-1] + hs[0]
		t := (h - hs[n-1]) / span
		a := interp1(p.Vertical, p.Candela[n-1], v)
		b := interp1(p.Vertical, p.Candela[0], v)
		return a + (b-a)*t
	}
	if h <= hs[0] {
		return interp1(p.Vertical, p.Candela[0], v)
	}
	k := sort.SearchFloat64s(hs, h)
	if hs[k] == h {
		return interp1(p.Vertical, p.Candela[k], v)
	}
	t := (h - hs[k-1]) / (hs[k] - hs[k-1])
	a := interp1(p.Vertical, p.Candela[k-1], v)
	b := interp1(p.Vertical, p.Candela[k], v)
	return a + (b-a)*t
}

func interp1(xs, ys []float64, x float64) float64 {
	n := len(xs)
	if x <= xs[0] {
		return ys[0]
	}
	if x >= xs[n-1] {
		return ys[n-1]
	}
	k := sort.SearchFloat64s(xs, x)
	if xs[k] == x {
		return ys[k]
	}
	t := (x - xs[k-1]) / (xs[k] - xs[k-1])
	return ys[k-1] + (ys[k]-ys[k-1])*t
}

// Peak returns the largest candela value in the table.
func (p *Photometry) Peak() float64 {
	m := 0.0
	for _, row := range p.Candela {
		for _, c := range row {
			m = math.Max(m, c)
		}
	}
	return m
}
