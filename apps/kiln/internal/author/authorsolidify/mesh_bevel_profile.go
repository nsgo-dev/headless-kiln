package authorsolidify

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// BevelProfileKind names the cross-section an edge bevel sweeps along each edge.
type BevelProfileKind string

const (
	// BevelProfileCircle is a circular arc tangent to both faces (the default).
	BevelProfileCircle BevelProfileKind = "circle"
	// BevelProfileSuperellipse is the superellipse |u|^r + |v|^r = 1 that Blender's Superellipse profile draws, set by BevelProfile.Shape.
	BevelProfileSuperellipse BevelProfileKind = "superellipse"
	// BevelProfileCustom is a polyline read from a file, like Blender's Custom profile.
	BevelProfileCustom BevelProfileKind = "custom"

	// DefaultBevelProfileShape is the superellipse shape Blender defaults to, a quarter ellipse.
	DefaultBevelProfileShape = 0.5

	bevelProfileEndTol = 1e-3
)

// BevelProfile is the cross-section of an edge bevel, drawn in the frame where (1, 0) is the cut on one face, (0, 1) the cut on the other, (1, 1) the original edge and (0, 0) the corner opposite it.
type BevelProfile struct {
	// Kind is circle, superellipse or custom; empty means circle.
	Kind BevelProfileKind
	// Shape is the superellipse shape in [0, 1], Blender's profile Shape: the profile is u^r + v^r = 1 with r = ln 4 / -ln Shape, so 0.25 is a straight chamfer, 0.5 a quarter ellipse (a quarter circle on a right-angled edge cut equally on both faces), 1 a square corner and 0 a cove pulled in to (0, 0).
	Shape float64
	// Points is the custom profile, a polyline from (1, 0) to (0, 1); with exactly Segments+1 points they are used as they are, otherwise the polyline is resampled to Segments equal lengths.
	Points [][2]float64
	// File is the custom profile file Points came from.
	File string
}

// ParseBevelProfile parses a profile name: circle (or empty), superellipse, superellipse:<shape> or custom:<file>, reading the custom profile file with read.
func ParseBevelProfile(s string, read func(string) ([]byte, error)) (BevelProfile, error) {
	s = strings.TrimSpace(s)
	key, arg, hasArg := strings.Cut(s, ":")
	switch BevelProfileKind(strings.ToLower(strings.TrimSpace(key))) {
	case "", BevelProfileCircle:
		if hasArg {
			return BevelProfile{}, fmt.Errorf("profile circle takes no argument, got %q", s)
		}
		return BevelProfile{Kind: BevelProfileCircle}, nil
	case BevelProfileSuperellipse:
		p := BevelProfile{Kind: BevelProfileSuperellipse, Shape: DefaultBevelProfileShape}
		if hasArg {
			v, err := strconv.ParseFloat(strings.TrimSpace(arg), 64)
			if err != nil {
				return BevelProfile{}, fmt.Errorf("profile superellipse shape %q is not a number", arg)
			}
			p.Shape = v
		}
		return p, p.validate()
	case BevelProfileCustom:
		arg = strings.TrimSpace(arg)
		if arg == "" {
			return BevelProfile{}, errors.New("profile custom needs a file: custom:<file>")
		}
		if read == nil {
			return BevelProfile{}, fmt.Errorf("profile: cannot read %s", arg)
		}
		data, err := read(arg)
		if err != nil {
			return BevelProfile{}, fmt.Errorf("profile file: %w", err)
		}
		pts, err := ParseBevelProfilePoints(data)
		if err != nil {
			return BevelProfile{}, fmt.Errorf("profile file %s: %w", arg, err)
		}
		return BevelProfile{Kind: BevelProfileCustom, Points: pts, File: arg}, nil
	}
	return BevelProfile{}, fmt.Errorf("unknown bevel profile %q (want circle, superellipse, superellipse:<shape> or custom:<file>)", s)
}

// ParseBevelProfilePoints reads a custom profile: JSON, an array of [u, v] points or an object with a "points" array; or text, one "u v" point per line separated by spaces or commas, with # starting a comment. The points run from (1, 0) to (0, 1).
func ParseBevelProfilePoints(data []byte) ([][2]float64, error) {
	trimmed := bytes.TrimSpace(data)
	var pts [][2]float64
	if len(trimmed) > 0 && (trimmed[0] == '[' || trimmed[0] == '{') {
		var raw [][]float64
		if trimmed[0] == '{' {
			var doc struct {
				Points [][]float64 `json:"points"`
			}
			if err := json.Unmarshal(trimmed, &doc); err != nil {
				return nil, err
			}
			raw = doc.Points
		} else if err := json.Unmarshal(trimmed, &raw); err != nil {
			return nil, err
		}
		for i, r := range raw {
			if len(r) != 2 {
				return nil, fmt.Errorf("point %d: want [u, v], got %d numbers", i+1, len(r))
			}
			pts = append(pts, [2]float64{r[0], r[1]})
		}
	} else {
		sc := bufio.NewScanner(bytes.NewReader(trimmed))
		line := 0
		for sc.Scan() {
			line++
			text, _, _ := strings.Cut(sc.Text(), "#")
			fields := strings.FieldsFunc(text, func(r rune) bool { return r == ' ' || r == '\t' || r == ',' })
			if len(fields) == 0 {
				continue
			}
			if len(fields) != 2 {
				return nil, fmt.Errorf("line %d: want 2 numbers u v, got %d", line, len(fields))
			}
			var p [2]float64
			for k, f := range fields {
				v, err := strconv.ParseFloat(f, 64)
				if err != nil {
					return nil, fmt.Errorf("line %d: %q is not a number", line, f)
				}
				p[k] = v
			}
			pts = append(pts, p)
		}
		if err := sc.Err(); err != nil {
			return nil, err
		}
	}
	prof := BevelProfile{Kind: BevelProfileCustom, Points: pts}
	if err := prof.validate(); err != nil {
		return nil, err
	}
	return prof.Points, nil
}

// validate checks the profile and snaps custom end points onto (1, 0) and (0, 1).
func (p *BevelProfile) validate() error {
	switch p.Kind {
	case "", BevelProfileCircle:
		p.Kind = BevelProfileCircle
	case BevelProfileSuperellipse:
		if math.IsNaN(p.Shape) || p.Shape < 0 || p.Shape > 1 {
			return fmt.Errorf("profile superellipse shape must be in [0, 1], got %v", p.Shape)
		}
	case BevelProfileCustom:
		if len(p.Points) < 2 {
			return fmt.Errorf("a custom profile needs at least 2 points, got %d", len(p.Points))
		}
		for i, q := range p.Points {
			if math.IsNaN(q[0]) || math.IsInf(q[0], 0) || math.IsNaN(q[1]) || math.IsInf(q[1], 0) {
				return fmt.Errorf("point %d is not finite", i+1)
			}
		}
		first, last := p.Points[0], p.Points[len(p.Points)-1]
		if math.Hypot(first[0]-1, first[1]) > bevelProfileEndTol || math.Hypot(last[0], last[1]-1) > bevelProfileEndTol {
			return fmt.Errorf("a custom profile runs from (1, 0) to (0, 1), got (%g, %g) to (%g, %g)", first[0], first[1], last[0], last[1])
		}
		p.Points[0], p.Points[len(p.Points)-1] = [2]float64{1, 0}, [2]float64{0, 1}
	default:
		return fmt.Errorf("unknown bevel profile %q (want circle, superellipse or custom)", p.Kind)
	}
	return nil
}

func (p BevelProfile) isCircle() bool {
	return p.Kind == "" || p.Kind == BevelProfileCircle
}

// superExponent is the exponent r of the superellipse u^r + v^r = 1 for Shape: +Inf at 1 and 0 at 0.
func (p BevelProfile) superExponent() float64 {
	switch {
	case p.Shape >= 1:
		return math.Inf(1)
	case p.Shape <= 0:
		return 0
	}
	return math.Log(4) / -math.Log(p.Shape)
}

// samples returns segs+1 profile points (u, v) from (1, 0) to (0, 1); a superellipse is sampled at even angles around (0, 0), so a circle gets even arcs.
func (p BevelProfile) samples(segs int) [][2]float64 {
	out := make([][2]float64, segs+1)
	out[0], out[segs] = [2]float64{1, 0}, [2]float64{0, 1}
	switch p.Kind {
	case BevelProfileCustom:
		if len(p.Points) == segs+1 {
			copy(out, p.Points)
			return out
		}
		return resamplePolyline(p.Points, segs)
	default:
		r := p.superExponent()
		for s := 1; s < segs; s++ {
			th := float64(s) / float64(segs) * math.Pi / 2
			d := [3]float64{math.Cos(th), math.Sin(th), 0}
			q := superNormalize(d, r)
			out[s] = [2]float64{q[0], q[1]}
		}
	}
	return out
}

// diagonal is where the profile crosses the diagonal u = v, as the value s of the point (s, s): 0.5 for a chamfer, 1/sqrt(2) for a circle, 1 for a square corner.
func (p BevelProfile) diagonal() float64 {
	switch p.Kind {
	case BevelProfileSuperellipse:
		r := p.superExponent()
		if r <= 0 {
			return 0
		}
		return math.Pow(2, -1/r)
	case BevelProfileCustom:
		mid := resamplePolyline(p.Points, 2)[1]
		return (mid[0] + mid[1]) / 2
	}
	return math.Sqrt2 / 2
}

// cornerExponent is the superellipsoid exponent a three-edge corner patch uses: the superellipse's own, or for a custom profile the superellipse crossing the diagonal where it does.
func (p BevelProfile) cornerExponent() float64 {
	if p.Kind == BevelProfileSuperellipse {
		return p.superExponent()
	}
	s := p.diagonal()
	switch {
	case s >= 1:
		return math.Inf(1)
	case s <= 0:
		return 0
	}
	return math.Log(2) / -math.Log(s)
}

// superNormalize scales the non-negative direction d onto the superellipsoid x^r + y^r + z^r = 1; with r = 0 any direction with two non-zero components lands on the origin.
func superNormalize(d [3]float64, r float64) [3]float64 {
	m := max(d[0], d[1], d[2])
	if m <= 0 {
		return [3]float64{}
	}
	var norm float64
	switch {
	case math.IsInf(r, 1):
		norm = m
	case r <= 0:
		nonZero := 0
		for _, c := range d {
			if c > 0 {
				nonZero++
			}
		}
		if nonZero > 1 {
			return [3]float64{}
		}
		norm = m
	default:
		sum := 0.0
		for _, c := range d {
			if c > 0 {
				sum += math.Pow(c/m, r)
			}
		}
		norm = m * math.Pow(sum, 1/r)
	}
	if math.IsInf(norm, 1) || norm <= 0 {
		return [3]float64{}
	}
	return [3]float64{d[0] / norm, d[1] / norm, d[2] / norm}
}

// resamplePolyline places segs+1 points at equal arc lengths along pts, keeping both ends.
func resamplePolyline(pts [][2]float64, segs int) [][2]float64 {
	out := make([][2]float64, segs+1)
	cum := make([]float64, len(pts))
	for i := 1; i < len(pts); i++ {
		cum[i] = cum[i-1] + math.Hypot(pts[i][0]-pts[i-1][0], pts[i][1]-pts[i-1][1])
	}
	total := cum[len(cum)-1]
	out[0], out[segs] = pts[0], pts[len(pts)-1]
	j := 0
	for s := 1; s < segs; s++ {
		target := total * float64(s) / float64(segs)
		for j+1 < len(cum)-1 && cum[j+1] < target {
			j++
		}
		seg := cum[j+1] - cum[j]
		t := 0.0
		if seg > 0 {
			t = (target - cum[j]) / seg
		}
		out[s] = [2]float64{pts[j][0] + t*(pts[j+1][0]-pts[j][0]), pts[j][1] + t*(pts[j+1][1]-pts[j][1])}
	}
	return out
}

// profilePoint maps profile point q into the bevel frame through the cuts pL at (1, 0) and pR at (0, 1) and the original edge apex at (1, 1).
func profilePoint(pL, pR, apex [3]float64, q [2]float64) [3]float64 {
	o := vec3Sub64(vec3Add64(pL, pR), apex)
	return vec3Add64(o, vec3Add64(vec3Scale64(vec3Sub64(pL, o), q[0]), vec3Scale64(vec3Sub64(pR, o), q[1])))
}
