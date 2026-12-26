package rendercore

import (
	"bufio"
	"fmt"
	"image"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	minCubeLUTSize = 2
	maxCubeLUTSize = 129
)

// LUT3D holds a parsed Adobe/Blender .cube 3D color lookup table with trilinear interpolation.
type LUT3D struct {
	Title     string
	Size      int
	DomainMin [3]float64
	DomainMax [3]float64
	// Table stores Size*Size*Size RGB triplets in standard .cube order (R fastest, then G, then B).
	Table [][3]float64
}

// LoadCubeLUT reads and parses a 3D .cube LUT file from disk.
func LoadCubeLUT(path string) (*LUT3D, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("lut %q: %w", path, err)
	}
	defer f.Close()
	lut, err := ParseCubeLUT(f)
	if err != nil {
		return nil, fmt.Errorf("lut %q: %w", path, err)
	}
	return lut, nil
}

// ParseCubeLUT parses an Adobe/Blender .cube 3D LUT from r.
func ParseCubeLUT(r io.Reader) (*LUT3D, error) {
	lut := &LUT3D{
		DomainMin: [3]float64{0, 0, 0},
		DomainMax: [3]float64{1, 1, 1},
	}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	lineNo := 0
	for sc.Scan() {
		lineNo++
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if idx := strings.IndexByte(line, '#'); idx >= 0 {
			line = strings.TrimSpace(line[:idx])
			if line == "" {
				continue
			}
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		kw := strings.ToUpper(fields[0])
		switch kw {
		case "TITLE":
			rest := strings.TrimSpace(line[len(fields[0]):])
			lut.Title = strings.Trim(rest, "\"'")
			continue
		case "LUT_1D_SIZE":
			return nil, fmt.Errorf("line %d: 1D .cube LUTs are not supported; expected LUT_3D_SIZE", lineNo)
		case "LUT_3D_SIZE":
			if len(fields) != 2 {
				return nil, fmt.Errorf("line %d: LUT_3D_SIZE expects 1 integer, got %q", lineNo, line)
			}
			sz, err := strconv.Atoi(fields[1])
			if err != nil || sz < minCubeLUTSize || sz > maxCubeLUTSize {
				return nil, fmt.Errorf("line %d: LUT_3D_SIZE must be between %d and %d, got %q", lineNo, minCubeLUTSize, maxCubeLUTSize, fields[1])
			}
			lut.Size = sz
			lut.Table = make([][3]float64, 0, sz*sz*sz)
			continue
		case "DOMAIN_MIN":
			v, err := parseCubeTriplet(fields[1:], lineNo, "DOMAIN_MIN")
			if err != nil {
				return nil, err
			}
			lut.DomainMin = v
			continue
		case "DOMAIN_MAX":
			v, err := parseCubeTriplet(fields[1:], lineNo, "DOMAIN_MAX")
			if err != nil {
				return nil, err
			}
			lut.DomainMax = v
			continue
		case "LUT_3D_INPUT_RANGE", "LUT_1D_INPUT_RANGE":
			// Optional Resolve/IRIDAS range keyword; ignore if header-level.
			continue
		}
		// A comment or title may be in another encoding, but numbers are ASCII.
		if !utf8.ValidString(line) || strings.ContainsFunc(line, func(r rune) bool { return r < ' ' && r != '\t' }) {
			return nil, fmt.Errorf("line %d is not text, so this is no .cube LUT", lineNo)
		}
		if len(fields) != 3 {
			return nil, fmt.Errorf("line %d: expected 3 RGB floats or keyword, got %q", lineNo, line)
		}
		v, err := parseCubeTriplet(fields, lineNo, "RGB entry")
		if err != nil {
			return nil, err
		}
		lut.Table = append(lut.Table, v)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if lut.Size == 0 {
		return nil, fmt.Errorf("missing LUT_3D_SIZE header")
	}
	for c := range 3 {
		if lut.DomainMax[c] <= lut.DomainMin[c] {
			return nil, fmt.Errorf("invalid LUT domain: min=%v must be less than max=%v", lut.DomainMin, lut.DomainMax)
		}
	}
	want := lut.Size * lut.Size * lut.Size
	if len(lut.Table) != want {
		return nil, fmt.Errorf("expected %d RGB entries for LUT_3D_SIZE %d, got %d", want, lut.Size, len(lut.Table))
	}
	return lut, nil
}

func parseCubeTriplet(fields []string, lineNo int, what string) ([3]float64, error) {
	if len(fields) != 3 {
		return [3]float64{}, fmt.Errorf("line %d: %s expects 3 numbers, got %d", lineNo, what, len(fields))
	}
	var out [3]float64
	for i := range 3 {
		v, err := strconv.ParseFloat(fields[i], 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return [3]float64{}, fmt.Errorf("line %d: invalid float %q in %s", lineNo, fields[i], what)
		}
		out[i] = v
	}
	return out, nil
}

// Apply evaluates the 3D LUT at display RGB (r, g, b) using trilinear interpolation.
func (l *LUT3D) Apply(r, g, b float64) (float64, float64, float64) {
	if l == nil || l.Size < 2 || len(l.Table) == 0 {
		return r, g, b
	}
	rn := Clamp01f64((r - l.DomainMin[0]) / (l.DomainMax[0] - l.DomainMin[0]))
	gn := Clamp01f64((g - l.DomainMin[1]) / (l.DomainMax[1] - l.DomainMin[1]))
	bn := Clamp01f64((b - l.DomainMin[2]) / (l.DomainMax[2] - l.DomainMin[2]))

	n := l.Size
	maxIdx := float64(n - 1)
	rf := rn * maxIdx
	gf := gn * maxIdx
	bf := bn * maxIdx

	r0 := int(math.Floor(rf))
	g0 := int(math.Floor(gf))
	b0 := int(math.Floor(bf))
	r1 := min(r0+1, n-1)
	g1 := min(g0+1, n-1)
	b1 := min(b0+1, n-1)

	dr := rf - float64(r0)
	dg := gf - float64(g0)
	db := bf - float64(b0)

	at := func(ri, gi, bi int) [3]float64 {
		return l.Table[(bi*n+gi)*n+ri]
	}

	c000 := at(r0, g0, b0)
	c100 := at(r1, g0, b0)
	c010 := at(r0, g1, b0)
	c110 := at(r1, g1, b0)
	c001 := at(r0, g0, b1)
	c101 := at(r1, g0, b1)
	c011 := at(r0, g1, b1)
	c111 := at(r1, g1, b1)

	var out [3]float64
	for ch := range 3 {
		c00 := c000[ch]*(1-dr) + c100[ch]*dr
		c10 := c010[ch]*(1-dr) + c110[ch]*dr
		c01 := c001[ch]*(1-dr) + c101[ch]*dr
		c11 := c011[ch]*(1-dr) + c111[ch]*dr
		c0 := c00*(1-dg) + c10*dg
		c1 := c01*(1-dg) + c11*dg
		out[ch] = Clamp01f64(c0*(1-db) + c1*db)
	}
	return out[0], out[1], out[2]
}

// ApplyImage applies the 3D LUT in place to an *image.RGBA or *image.RGBA64 image.
func (l *LUT3D) ApplyImage(img image.Image) {
	if l == nil || img == nil {
		return
	}
	switch im := img.(type) {
	case *image.RGBA:
		for i := 0; i < len(im.Pix); i += 4 {
			r, g, b := l.Apply(float64(im.Pix[i])/255.0, float64(im.Pix[i+1])/255.0, float64(im.Pix[i+2])/255.0)
			im.Pix[i] = uint8(math.Round(r * 255.0))
			im.Pix[i+1] = uint8(math.Round(g * 255.0))
			im.Pix[i+2] = uint8(math.Round(b * 255.0))
		}
	case *image.RGBA64:
		for i := 0; i < len(im.Pix); i += 8 {
			r0 := float64(uint16(im.Pix[i])<<8|uint16(im.Pix[i+1])) / 65535.0
			g0 := float64(uint16(im.Pix[i+2])<<8|uint16(im.Pix[i+3])) / 65535.0
			b0 := float64(uint16(im.Pix[i+4])<<8|uint16(im.Pix[i+5])) / 65535.0
			r, g, b := l.Apply(r0, g0, b0)
			rv := uint16(math.Round(r * 65535.0))
			gv := uint16(math.Round(g * 65535.0))
			bv := uint16(math.Round(b * 65535.0))
			im.Pix[i], im.Pix[i+1] = uint8(rv>>8), uint8(rv)
			im.Pix[i+2], im.Pix[i+3] = uint8(gv>>8), uint8(gv)
			im.Pix[i+4], im.Pix[i+5] = uint8(bv>>8), uint8(bv)
		}
	}
}
