package authormorph

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Face selector kinds, modelled on cadcore.FaceSelector but for imported triangle meshes.
const (
	// FaceSelectAll picks every face.
	FaceSelectAll = "all"
	// FaceSelectNormal picks faces whose normal lies within AngleDeg of Direction.
	FaceSelectNormal = "normal"
	// FaceSelectMaterial picks faces of the parts whose material index is Material.
	FaceSelectMaterial = "material"
	// FaceSelectGroup picks faces whose mean corner weight in the vertex group Group is at least MinWeight.
	FaceSelectGroup = "group"
	// FaceSelectBox picks faces whose centroid lies in the box from Min to Max.
	FaceSelectBox = "box"
	// FaceSelectSphere picks faces whose centroid lies within Radius of Center.
	FaceSelectSphere = "sphere"
	// FaceSelectConnected grows a region from the face nearest Seed across edges whose two faces meet within AngleDeg, Blender's Select Linked Flat Faces.
	FaceSelectConnected = "connected"

	faceSelDefaultAngle  = 30.0
	faceSelDefaultWeight = 0.5
)

// FaceSelector picks a subset of a mesh's triangles by geometry or attributes rather than by fragile face indices. When Union is non-empty the selection is the union of its children and when Intersect is non-empty it is their intersection; otherwise Kind with its parameters decides. Invert then flips the result. AngleDeg at or below 0 means 30 degrees, MinWeight at or below 0 means any weight above 0, and all positions and directions are in world space.
type FaceSelector struct {
	Kind      string         `json:"kind,omitempty"`
	Direction [3]float64     `json:"direction,omitzero"`
	AngleDeg  float64        `json:"angleDeg,omitempty"`
	Material  int            `json:"material,omitempty"`
	Group     string         `json:"group,omitempty"`
	MinWeight float64        `json:"minWeight,omitempty"`
	Min       [3]float64     `json:"min,omitzero"`
	Max       [3]float64     `json:"max,omitzero"`
	Center    [3]float64     `json:"center,omitzero"`
	Radius    float64        `json:"radius,omitempty"`
	Seed      [3]float64     `json:"seed,omitzero"`
	Invert    bool           `json:"invert,omitempty"`
	Union     []FaceSelector `json:"union,omitempty"`
	Intersect []FaceSelector `json:"intersect,omitempty"`
}

// SelectMesh is the welded world-space triangle mesh face selectors run on. Tris index Pos; Material holds each triangle's material index (nil means none match FaceSelectMaterial); Weights holds per-vertex weights in [0, 1] for each vertex group channel a selector names, keyed by its trimmed Group string.
type SelectMesh struct {
	Pos      [][3]float64
	Tris     [][3]int
	Material []int
	Weights  map[string][]float64
}

// ParseFaceSelector parses a selector spec: terms joined by | (union) and & (intersection, binding tighter), each term optionally prefixed by ! (invert). Terms are all, normal:x,y,z[,angle], material:N, joint:<name>[@min] or color:r|g|b|a[@min] (vertex group channels, as mask -vgroup and hook name them), box:x0,y0,z0,x1,y1,z1, sphere:x,y,z,r and connected:x,y,z[,angle].
func ParseFaceSelector(spec string) (FaceSelector, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return FaceSelector{}, errors.New("face selector is empty")
	}
	var union []FaceSelector
	for orTerm := range strings.SplitSeq(spec, "|") {
		var inter []FaceSelector
		for andTerm := range strings.SplitSeq(orTerm, "&") {
			s, err := faceSelParseTerm(andTerm)
			if err != nil {
				return FaceSelector{}, err
			}
			inter = append(inter, s)
		}
		if len(inter) == 1 {
			union = append(union, inter[0])
		} else {
			union = append(union, FaceSelector{Intersect: inter})
		}
	}
	if len(union) == 1 {
		return union[0], nil
	}
	return FaceSelector{Union: union}, nil
}

func faceSelParseTerm(term string) (FaceSelector, error) {
	term = strings.TrimSpace(term)
	invert := false
	if rest, ok := strings.CutPrefix(term, "!"); ok {
		invert = true
		term = strings.TrimSpace(rest)
	}
	if term == "" {
		return FaceSelector{}, errors.New("face selector has an empty term")
	}
	kind, args, _ := strings.Cut(term, ":")
	kind = strings.ToLower(strings.TrimSpace(kind))
	args = strings.TrimSpace(args)
	s := FaceSelector{Kind: kind, Invert: invert}
	switch kind {
	case FaceSelectAll:
		if args != "" {
			return s, fmt.Errorf("face selector %q takes no arguments", term)
		}
	case FaceSelectNormal, FaceSelectConnected:
		v, err := faceSelNumbers(term, args, 3, 4)
		if err != nil {
			return s, err
		}
		s.AngleDeg = faceSelDefaultAngle
		if len(v) == 4 {
			s.AngleDeg = v[3]
		}
		if s.AngleDeg <= 0 || s.AngleDeg > 180 {
			return s, fmt.Errorf("face selector %q: angle must be in (0, 180] degrees", term)
		}
		if kind == FaceSelectNormal {
			s.Direction = [3]float64{v[0], v[1], v[2]}
			if faceSelLen(s.Direction) == 0 {
				return s, fmt.Errorf("face selector %q: direction must be non-zero", term)
			}
		} else {
			s.Seed = [3]float64{v[0], v[1], v[2]}
		}
	case FaceSelectMaterial:
		n, err := strconv.Atoi(args)
		if err != nil || n < 0 {
			return s, fmt.Errorf("face selector %q: material must be an index >= 0", term)
		}
		s.Material = n
	case FaceSelectGroup:
		return s, fmt.Errorf("face selector %q: a vertex group channel takes no group: prefix, so write %s", term, args)
	case "joint", "color":
		s.Kind = FaceSelectGroup
		channel, minW, hasMin := strings.Cut(args, "@")
		s.Group = kind + ":" + strings.TrimSpace(channel)
		if err := faceSelCheckGroup(s.Group); err != nil {
			return s, fmt.Errorf("face selector %q: %w", term, err)
		}
		s.MinWeight = faceSelDefaultWeight
		if hasMin {
			w, err := strconv.ParseFloat(strings.TrimSpace(minW), 64)
			if err != nil || w <= 0 || w > 1 {
				return s, fmt.Errorf("face selector %q: minimum weight must be in (0, 1]", term)
			}
			s.MinWeight = w
		}
	case FaceSelectBox:
		lo, hi, err := ParseBoxRegion(args)
		if err != nil {
			return s, fmt.Errorf("face selector %q: %w", term, err)
		}
		s.Min, s.Max = lo, hi
	case FaceSelectSphere:
		v, err := faceSelNumbers(term, args, 4, 4)
		if err != nil {
			return s, err
		}
		s.Center = [3]float64{v[0], v[1], v[2]}
		s.Radius = v[3]
		if s.Radius <= 0 {
			return s, fmt.Errorf("face selector %q: radius must be > 0", term)
		}
	default:
		return s, fmt.Errorf("face selector %q: unknown kind %q (allowed: all, normal, material, joint, color, box, sphere, connected)", term, kind)
	}
	return s, nil
}

// ParseBoxRegion parses the x0,y0,z0,x1,y1,z1 of a box: region term, the minimum corner and then the maximum, as inset, meshextrude, laplacian and maskextract all write it.
func ParseBoxRegion(args string) (lo, hi [3]float64, err error) {
	if a, b, ok := strings.Cut(args, ".."); ok {
		return lo, hi, fmt.Errorf("box takes x0,y0,z0,x1,y1,z1, so write box:%s,%s", strings.TrimSpace(a), strings.TrimSpace(b))
	}
	parts := strings.Split(args, ",")
	if len(parts) != 6 {
		return lo, hi, fmt.Errorf("box takes six comma-separated numbers x0,y0,z0,x1,y1,z1, got %q", args)
	}
	for i, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return lo, hi, fmt.Errorf("box: %q is not a finite number", strings.TrimSpace(p))
		}
		if i < 3 {
			lo[i] = v
		} else {
			hi[i-3] = v
		}
	}
	for a := range 3 {
		if lo[a] > hi[a] {
			return lo, hi, errors.New("box minimum must not exceed its maximum")
		}
	}
	return lo, hi, nil
}

func faceSelNumbers(term, args string, lo, hi int) ([]float64, error) {
	if args == "" {
		return nil, fmt.Errorf("face selector %q needs %d comma-separated numbers", term, lo)
	}
	parts := strings.Split(args, ",")
	if len(parts) < lo || len(parts) > hi {
		if lo == hi {
			return nil, fmt.Errorf("face selector %q needs %d comma-separated numbers, got %d", term, lo, len(parts))
		}
		return nil, fmt.Errorf("face selector %q needs %d or %d comma-separated numbers, got %d", term, lo, hi, len(parts))
	}
	out := make([]float64, len(parts))
	for i, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, fmt.Errorf("face selector %q: %q is not a finite number", term, strings.TrimSpace(p))
		}
		out[i] = v
	}
	return out, nil
}

func faceSelCheckGroup(g string) error {
	kind, name, ok := strings.Cut(g, ":")
	name = strings.TrimSpace(name)
	if !ok || name == "" {
		return fmt.Errorf("vertex group %q must be joint:<name> or color:r|g|b|a", g)
	}
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "joint":
		return nil
	case "color":
		if len(name) != 1 || !strings.Contains("rgba", strings.ToLower(name)) {
			return fmt.Errorf("vertex group color channel %q must be r, g, b or a", name)
		}
		return nil
	}
	return fmt.Errorf("vertex group %q must be joint:<name> or color:r|g|b|a", g)
}

// Groups returns the distinct vertex group channels s and its children name, in first-use order, so a caller knows which weights SelectMesh needs.
func (s FaceSelector) Groups() []string {
	var out []string
	seen := map[string]bool{}
	var walk func(FaceSelector)
	walk = func(f FaceSelector) {
		if f.Kind == FaceSelectGroup {
			g := strings.TrimSpace(f.Group)
			if !seen[g] {
				seen[g] = true
				out = append(out, g)
			}
		}
		for _, c := range f.Union {
			walk(c)
		}
		for _, c := range f.Intersect {
			walk(c)
		}
	}
	walk(s)
	return out
}

// faceSelCtx caches per-triangle geometry and edge adjacency for one SelectFaces call.
type faceSelCtx struct {
	m         *SelectMesh
	normals   [][3]float64
	centroids [][3]float64
	adj       [][]int
}

// SelectFaces evaluates s on m and returns one flag per triangle of m.Tris. The result is deterministic for a given mesh and selector.
func SelectFaces(m *SelectMesh, s FaceSelector) ([]bool, error) {
	if m == nil {
		return nil, errors.New("face selector: nil mesh")
	}
	for ti, t := range m.Tris {
		for _, v := range t {
			if v < 0 || v >= len(m.Pos) {
				return nil, fmt.Errorf("face selector: triangle %d indexes vertex %d of %d", ti, v, len(m.Pos))
			}
		}
	}
	c := &faceSelCtx{m: m}
	c.normals = make([][3]float64, len(m.Tris))
	c.centroids = make([][3]float64, len(m.Tris))
	for ti, t := range m.Tris {
		a, b, d := m.Pos[t[0]], m.Pos[t[1]], m.Pos[t[2]]
		c.normals[ti] = faceSelNorm(faceSelCross(faceSelSub(b, a), faceSelSub(d, a)))
		c.centroids[ti] = [3]float64{(a[0] + b[0] + d[0]) / 3, (a[1] + b[1] + d[1]) / 3, (a[2] + b[2] + d[2]) / 3}
	}
	return c.eval(s)
}

func (c *faceSelCtx) eval(s FaceSelector) ([]bool, error) {
	n := len(c.m.Tris)
	if len(s.Union) > 0 && len(s.Intersect) > 0 {
		return nil, errors.New("face selector: union and intersect cannot both be set")
	}
	var out []bool
	switch {
	case len(s.Union) > 0:
		out = make([]bool, n)
		for _, child := range s.Union {
			sel, err := c.eval(child)
			if err != nil {
				return nil, err
			}
			for i, v := range sel {
				out[i] = out[i] || v
			}
		}
	case len(s.Intersect) > 0:
		out = make([]bool, n)
		for i := range out {
			out[i] = true
		}
		for _, child := range s.Intersect {
			sel, err := c.eval(child)
			if err != nil {
				return nil, err
			}
			for i, v := range sel {
				out[i] = out[i] && v
			}
		}
	default:
		var err error
		out, err = c.evalKind(s)
		if err != nil {
			return nil, err
		}
	}
	if s.Invert {
		for i := range out {
			out[i] = !out[i]
		}
	}
	return out, nil
}

func faceSelAngle(deg float64) float64 {
	if deg <= 0 {
		return faceSelDefaultAngle
	}
	return deg
}

func (c *faceSelCtx) evalKind(s FaceSelector) ([]bool, error) {
	n := len(c.m.Tris)
	out := make([]bool, n)
	switch strings.ToLower(strings.TrimSpace(s.Kind)) {
	case "", FaceSelectAll:
		for i := range out {
			out[i] = true
		}
	case FaceSelectNormal:
		dir := faceSelNorm(s.Direction)
		if faceSelLen(dir) == 0 {
			return nil, errors.New("face selector normal: direction must be non-zero")
		}
		cosMax := math.Cos(faceSelAngle(s.AngleDeg) * math.Pi / 180)
		for i, fn := range c.normals {
			out[i] = faceSelLen(fn) > 0 && faceSelDot(fn, dir) >= cosMax-1e-9
		}
	case FaceSelectMaterial:
		if len(c.m.Material) == len(c.m.Tris) {
			for i, mat := range c.m.Material {
				out[i] = mat == s.Material
			}
		}
	case FaceSelectGroup:
		g := strings.TrimSpace(s.Group)
		w, ok := c.m.Weights[g]
		if !ok || len(w) != len(c.m.Pos) {
			return nil, fmt.Errorf("face selector group: no vertex group %q on the mesh", g)
		}
		for i, t := range c.m.Tris {
			mean := (w[t[0]] + w[t[1]] + w[t[2]]) / 3
			out[i] = mean > 0 && mean >= s.MinWeight-1e-9
		}
	case FaceSelectBox:
		for i, p := range c.centroids {
			in := true
			for a := range 3 {
				if p[a] < s.Min[a]-1e-9 || p[a] > s.Max[a]+1e-9 {
					in = false
				}
			}
			out[i] = in
		}
	case FaceSelectSphere:
		if s.Radius <= 0 {
			return nil, errors.New("face selector sphere: radius must be > 0")
		}
		r2 := s.Radius * s.Radius
		for i, p := range c.centroids {
			d := faceSelSub(p, s.Center)
			out[i] = faceSelDot(d, d) <= r2+1e-12
		}
	case FaceSelectConnected:
		c.connected(s, out)
	default:
		return nil, fmt.Errorf("face selector: unknown kind %q", s.Kind)
	}
	return out, nil
}

// connected marks the faces reached from the face nearest s.Seed by crossing shared edges whose faces' normals differ by at most the angle limit.
func (c *faceSelCtx) connected(s FaceSelector, out []bool) {
	if len(c.m.Tris) == 0 {
		return
	}
	seed, best := -1, math.Inf(1)
	for i, t := range c.m.Tris {
		if faceSelLen(c.normals[i]) == 0 {
			continue
		}
		d := faceSelPointTriDist2(s.Seed, c.m.Pos[t[0]], c.m.Pos[t[1]], c.m.Pos[t[2]])
		if d < best-1e-15 {
			seed, best = i, d
		}
	}
	if seed < 0 {
		return
	}
	c.buildAdjacency()
	cosMax := math.Cos(faceSelAngle(s.AngleDeg) * math.Pi / 180)
	out[seed] = true
	queue := []int{seed}
	for len(queue) > 0 {
		f := queue[0]
		queue = queue[1:]
		for _, g := range c.adj[f] {
			if out[g] || faceSelLen(c.normals[g]) == 0 {
				continue
			}
			if faceSelDot(c.normals[f], c.normals[g]) >= cosMax-1e-9 {
				out[g] = true
				queue = append(queue, g)
			}
		}
	}
}

func (c *faceSelCtx) buildAdjacency() {
	if c.adj != nil {
		return
	}
	edges := map[[2]int][]int{}
	for i, t := range c.m.Tris {
		for e := range 3 {
			edges[faceSelEdgeKey(t[e], t[(e+1)%3])] = append(edges[faceSelEdgeKey(t[e], t[(e+1)%3])], i)
		}
	}
	c.adj = make([][]int, len(c.m.Tris))
	for i, t := range c.m.Tris {
		for e := range 3 {
			for _, g := range edges[faceSelEdgeKey(t[e], t[(e+1)%3])] {
				if g != i {
					c.adj[i] = append(c.adj[i], g)
				}
			}
		}
	}
}

func faceSelEdgeKey(a, b int) [2]int {
	if a > b {
		a, b = b, a
	}
	return [2]int{a, b}
}

// faceSelPointTriDist2 returns the squared distance from p to triangle abc (Ericson, Real-Time Collision Detection 5.1.5).
func faceSelPointTriDist2(p, a, b, c [3]float64) float64 {
	ab, ac, ap := faceSelSub(b, a), faceSelSub(c, a), faceSelSub(p, a)
	d1, d2 := faceSelDot(ab, ap), faceSelDot(ac, ap)
	var q [3]float64
	switch {
	case d1 <= 0 && d2 <= 0:
		q = a
	default:
		bp := faceSelSub(p, b)
		d3, d4 := faceSelDot(ab, bp), faceSelDot(ac, bp)
		cp := faceSelSub(p, c)
		d5, d6 := faceSelDot(ab, cp), faceSelDot(ac, cp)
		vc := d1*d4 - d3*d2
		vb := d5*d2 - d1*d6
		va := d3*d6 - d5*d4
		switch {
		case d3 >= 0 && d4 <= d3:
			q = b
		case vc <= 0 && d1 >= 0 && d3 <= 0:
			q = faceSelAdd(a, faceSelScale(ab, d1/(d1-d3)))
		case d6 >= 0 && d5 <= d6:
			q = c
		case vb <= 0 && d2 >= 0 && d6 <= 0:
			q = faceSelAdd(a, faceSelScale(ac, d2/(d2-d6)))
		case va <= 0 && (d4-d3) >= 0 && (d5-d6) >= 0:
			q = faceSelAdd(b, faceSelScale(faceSelSub(c, b), (d4-d3)/((d4-d3)+(d5-d6))))
		default:
			den := va + vb + vc
			if den == 0 {
				q = a
			} else {
				q = faceSelAdd(a, faceSelAdd(faceSelScale(ab, vb/den), faceSelScale(ac, vc/den)))
			}
		}
	}
	d := faceSelSub(p, q)
	return faceSelDot(d, d)
}

func faceSelSub(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func faceSelAdd(a, b [3]float64) [3]float64 { return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }

func faceSelScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func faceSelDot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func faceSelCross(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

func faceSelLen(a [3]float64) float64 { return math.Sqrt(faceSelDot(a, a)) }

func faceSelNorm(a [3]float64) [3]float64 {
	l := faceSelLen(a)
	if l <= 1e-18 || math.IsNaN(l) || math.IsInf(l, 0) {
		return [3]float64{}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}
