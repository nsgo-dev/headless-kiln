package authormeshchair

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Lattice deform follows Blender's Lattice modifier: an axis-aligned grid of control points fitted to the mesh bounds stores per-point offsets from its rest position, and each vertex moves by the offsets of its 4x4x4 neighbouring points weighted per axis with Blender's key interpolation weights (key_curve_position_weights) and grid indices clamped at the edges.

const (
	// LatticeMaxRes is the largest number of control points along one lattice axis.
	LatticeMaxRes = 64
	// DefaultLatticeStrength is the preset strength used when none is given.
	DefaultLatticeStrength = 0.5

	latdMaxStrength = 10.0
	latdMinExtent   = 1e-6
	latdMoveEps     = 1e-9
	// latdCardinalTension is Blender's KEY_CARDINAL tension; Catmull-Rom uses 0.5.
	latdCardinalTension = 0.71
)

// LatticePointOffset displaces lattice control point (I, J, K) by Offset metres in world space.
type LatticePointOffset struct {
	I      int        `json:"i"`
	J      int        `json:"j"`
	K      int        `json:"k"`
	Offset [3]float64 `json:"offset"`
}

// LatticeDeformOptions configures LatticeDeformBuilt.
type LatticeDeformOptions struct {
	// Res is the number of control points along x, y and z, each in [1, LatticeMaxRes] (Blender default 2,2,2).
	Res [3]int
	// Interp is linear, cardinal, catmull-rom or bspline (Blender default bspline).
	Interp string
	// Preset displaces control points procedurally before Points are added: none, bulge, pinch, taper or twist.
	Preset string
	// Axis is the preset's long axis: x, y or z.
	Axis string
	// Strength scales the preset; for twist it is the far end's turn in half turns.
	Strength float64
	// Points are explicit control point offsets added on top of the preset.
	Points []LatticePointOffset
	// Groups restricts deformation to drawables whose object or node name contains one of these case-insensitive substrings; empty deforms everything. The lattice is fitted to the matched geometry only.
	Groups []string
}

// DefaultLatticeDeformOptions returns Blender's lattice defaults with no displacement.
func DefaultLatticeDeformOptions() LatticeDeformOptions {
	return LatticeDeformOptions{Res: [3]int{2, 2, 2}, Interp: "bspline", Preset: "none", Axis: "y", Strength: DefaultLatticeStrength}
}

// LatticeDeformReport summarizes a LatticeDeformBuilt run.
type LatticeDeformReport struct {
	Res                 [3]int     `json:"res"`
	Interp              string     `json:"interp"`
	Preset              string     `json:"preset"`
	Axis                string     `json:"axis,omitempty"`
	Strength            float64    `json:"strength,omitempty"`
	ControlPoints       int        `json:"controlPoints"`
	DisplacedPoints     int        `json:"displacedPoints"`
	LatticeMin          [3]float64 `json:"latticeMin"`
	LatticeMax          [3]float64 `json:"latticeMax"`
	PrimitivesProcessed int        `json:"primitivesProcessed"`
	VerticesProcessed   int        `json:"verticesProcessed"`
	VerticesMoved       int        `json:"verticesMoved"`
	MaxDisplacement     float64    `json:"maxDisplacement"`
	BoundsMin           [3]float64 `json:"boundsMin"`
	BoundsMax           [3]float64 `json:"boundsMax"`
}

// ParseLatticeInterp validates an interpolation name.
func ParseLatticeInterp(s string) (string, error) {
	switch v := strings.ToLower(strings.TrimSpace(s)); v {
	case "linear", "cardinal", "catmull-rom", "bspline":
		return v, nil
	case "":
		return "bspline", nil
	default:
		return "", fmt.Errorf("lattice: interp %q must be linear, cardinal, catmull-rom or bspline", s)
	}
}

// ParseLatticePreset validates a preset name.
func ParseLatticePreset(s string) (string, error) {
	switch v := strings.ToLower(strings.TrimSpace(s)); v {
	case "none", "bulge", "pinch", "taper", "twist":
		return v, nil
	case "":
		return "none", nil
	default:
		return "", fmt.Errorf("lattice: preset %q must be none, bulge, pinch, taper or twist", s)
	}
}

// ParseLatticeRes parses "u,v,w" into point counts, each in [1, LatticeMaxRes].
func ParseLatticeRes(s string) ([3]int, error) {
	parts := strings.Split(s, ",")
	if len(parts) != 3 {
		return [3]int{}, fmt.Errorf("lattice: res %q must be u,v,w", s)
	}
	var res [3]int
	for i, p := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || n < 1 || n > LatticeMaxRes {
			return [3]int{}, fmt.Errorf("lattice: res %q must hold three integers in [1, %d]", s, LatticeMaxRes)
		}
		res[i] = n
	}
	return res, nil
}

// ParseLatticePoints parses "i,j,k:dx,dy,dz;..." into control point offsets.
func ParseLatticePoints(s string) ([]LatticePointOffset, error) {
	var out []LatticePointOffset
	for entry := range strings.SplitSeq(s, ";") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		idx, off, ok := strings.Cut(entry, ":")
		if !ok {
			return nil, fmt.Errorf("lattice: point %q must be i,j,k:dx,dy,dz", entry)
		}
		is := strings.Split(idx, ",")
		ds := strings.Split(off, ",")
		if len(is) != 3 || len(ds) != 3 {
			return nil, fmt.Errorf("lattice: point %q must be i,j,k:dx,dy,dz", entry)
		}
		var p LatticePointOffset
		ijk := [3]*int{&p.I, &p.J, &p.K}
		for a := range 3 {
			n, err := strconv.Atoi(strings.TrimSpace(is[a]))
			if err != nil {
				return nil, fmt.Errorf("lattice: point %q has a non-integer index", entry)
			}
			*ijk[a] = n
			f, err := strconv.ParseFloat(strings.TrimSpace(ds[a]), 64)
			if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
				return nil, fmt.Errorf("lattice: point %q has a non-finite offset", entry)
			}
			p.Offset[a] = f
		}
		out = append(out, p)
	}
	return out, nil
}

// NormalizeLatticeDeformOptions validates o and canonicalizes its names in place.
func NormalizeLatticeDeformOptions(o *LatticeDeformOptions) error {
	for a, n := range o.Res {
		if n < 1 || n > LatticeMaxRes {
			return fmt.Errorf("lattice: res[%d] must be in [1, %d], got %d", a, LatticeMaxRes, n)
		}
	}
	var err error
	if o.Interp, err = ParseLatticeInterp(o.Interp); err != nil {
		return err
	}
	if o.Preset, err = ParseLatticePreset(o.Preset); err != nil {
		return err
	}
	if o.Axis, err = authorcore.ParseMeshSpherizeAxis(o.Axis); err != nil {
		return fmt.Errorf("lattice: axis %q must be x, y or z", o.Axis)
	}
	if math.IsNaN(o.Strength) || math.IsInf(o.Strength, 0) || math.Abs(o.Strength) > latdMaxStrength {
		return fmt.Errorf("lattice: strength must be finite and in [-%g, %g], got %v", latdMaxStrength, latdMaxStrength, o.Strength)
	}
	ax := latdAxisIndex(o.Axis)
	switch o.Preset {
	case "bulge", "pinch":
		if o.Res[ax] < 3 {
			return fmt.Errorf("lattice: preset %s needs at least 3 points along %s, got res %d", o.Preset, o.Axis, o.Res[ax])
		}
	case "taper", "twist":
		if o.Res[ax] < 2 {
			return fmt.Errorf("lattice: preset %s needs at least 2 points along %s, got res %d", o.Preset, o.Axis, o.Res[ax])
		}
	}
	for _, p := range o.Points {
		if p.I < 0 || p.I >= o.Res[0] || p.J < 0 || p.J >= o.Res[1] || p.K < 0 || p.K >= o.Res[2] {
			return fmt.Errorf("lattice: point (%d,%d,%d) is outside res %d,%d,%d", p.I, p.J, p.K, o.Res[0], o.Res[1], o.Res[2])
		}
		for _, v := range p.Offset {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return fmt.Errorf("lattice: point (%d,%d,%d) offset must be finite", p.I, p.J, p.K)
			}
		}
	}
	return nil
}

func latdAxisIndex(axis string) int {
	switch axis {
	case "x":
		return 0
	case "z":
		return 2
	default:
		return 1
	}
}

// latticeGrid is a fitted lattice: rest points span [min, min+size] and deltas hold each point's offset, x fastest like Blender's lattice point array.
type latticeGrid struct {
	res    [3]int
	min    [3]float64
	size   [3]float64
	interp string
	deltas [][3]float64
}

func newLatticeGrid(res [3]int, bMin, bMax [3]float64, interp string) *latticeGrid {
	g := &latticeGrid{res: res, interp: interp, deltas: make([][3]float64, res[0]*res[1]*res[2])}
	maxExt := 0.0
	for a := range 3 {
		maxExt = max(maxExt, bMax[a]-bMin[a])
	}
	for a := range 3 {
		ext := bMax[a] - bMin[a]
		if ext < latdMinExtent {
			// A flat axis gets a thin slab so its lattice cells stay finite.
			ext = max(1e-3, 0.01*maxExt)
		}
		c := 0.5 * (bMin[a] + bMax[a])
		g.min[a] = c - 0.5*ext
		g.size[a] = ext
	}
	return g
}

func (g *latticeGrid) index(i, j, k int) int { return (k*g.res[1]+j)*g.res[0] + i }

// rest returns the undeformed position of point (i, j, k); a single-point axis sits at the lattice centre.
func (g *latticeGrid) rest(i, j, k int) [3]float64 {
	ijk := [3]int{i, j, k}
	var p [3]float64
	for a := range 3 {
		if g.res[a] == 1 {
			p[a] = g.min[a] + 0.5*g.size[a]
		} else {
			p[a] = g.min[a] + g.size[a]*float64(ijk[a])/float64(g.res[a]-1)
		}
	}
	return p
}

// latticeWeights returns Blender's key_curve_position_weights for parameter t in [0, 1) between points 1 and 2 of a 4-point window.
func latticeWeights(t float64, interp string) [4]float64 {
	switch interp {
	case "linear":
		return [4]float64{0, 1 - t, t, 0}
	case "cardinal", "catmull-rom":
		fc := latdCardinalTension
		if interp == "catmull-rom" {
			fc = 0.5
		}
		t2 := t * t
		t3 := t2 * t
		return [4]float64{
			-fc*t3 + 2*fc*t2 - fc*t,
			(2-fc)*t3 + (fc-3)*t2 + 1,
			(fc-2)*t3 + (3-2*fc)*t2 + fc*t,
			fc*t3 - fc*t2,
		}
	default: // bspline
		t2 := t * t
		t3 := t2 * t
		return [4]float64{
			-t3/6 + t2/2 - t/2 + 1.0/6,
			t3/2 - t2 + 2.0/3,
			-t3/2 + t2/2 + t/2 + 1.0/6,
			t3 / 6,
		}
	}
}

func (g *latticeGrid) axisWeights(a int, x float64) (int, [4]float64) {
	if g.res[a] == 1 {
		return 0, [4]float64{0, 1, 0, 0}
	}
	u := (x - g.min[a]) / g.size[a] * float64(g.res[a]-1)
	ui := int(math.Floor(u))
	return ui, latticeWeights(u-float64(ui), g.interp)
}

func latdClamp(i, n int) int { return min(max(i, 0), n-1) }

// offset returns the lattice displacement at world position p.
func (g *latticeGrid) offset(p [3]float64) [3]float64 {
	ui, wu := g.axisWeights(0, p[0])
	vi, wv := g.axisWeights(1, p[1])
	wi, ww := g.axisWeights(2, p[2])
	var d [3]float64
	for c := range 4 {
		if ww[c] == 0 {
			continue
		}
		k := latdClamp(wi-1+c, g.res[2])
		for b := range 4 {
			wvw := wv[b] * ww[c]
			if wvw == 0 {
				continue
			}
			j := latdClamp(vi-1+b, g.res[1])
			for a := range 4 {
				w := wu[a] * wvw
				if w == 0 {
					continue
				}
				dl := g.deltas[g.index(latdClamp(ui-1+a, g.res[0]), j, k)]
				d[0] += w * dl[0]
				d[1] += w * dl[1]
				d[2] += w * dl[2]
			}
		}
	}
	return d
}

// jacobian returns the deformation gradient I + d(offset)/dp by central differences, row-major.
func (g *latticeGrid) jacobian(p [3]float64) [9]float64 {
	var j [9]float64
	for c := range 3 {
		h := 1e-4 * g.size[c]
		pp, pm := p, p
		pp[c] += h
		pm[c] -= h
		dp, dm := g.offset(pp), g.offset(pm)
		for r := range 3 {
			j[r*3+c] = (dp[r] - dm[r]) / (2 * h)
		}
		j[c*3+c]++
	}
	return j
}

// applyPreset writes the preset's offsets into the grid's deltas.
func (g *latticeGrid) applyPreset(preset string, axis int, strength float64) {
	if preset == "none" || strength == 0 {
		return
	}
	b, c := (axis+1)%3, (axis+2)%3
	center := [3]float64{}
	for a := range 3 {
		center[a] = g.min[a] + 0.5*g.size[a]
	}
	for k := range g.res[2] {
		for j := range g.res[1] {
			for i := range g.res[0] {
				r := g.rest(i, j, k)
				t := (r[axis] - g.min[axis]) / g.size[axis]
				db, dc := r[b]-center[b], r[c]-center[c]
				var nb, nc float64
				switch preset {
				case "bulge", "pinch":
					s := strength * (1 - (2*t-1)*(2*t-1))
					if preset == "pinch" {
						s = -s
					}
					nb, nc = db*s, dc*s
				case "taper":
					s := -strength * t
					nb, nc = db*s, dc*s
				case "twist":
					ang := strength * math.Pi * t
					sn, cs := math.Sincos(ang)
					nb = db*cs - dc*sn - db
					nc = db*sn + dc*cs - dc
				}
				d := &g.deltas[g.index(i, j, k)]
				d[b] += nb
				d[c] += nc
			}
		}
	}
}

type latdPart struct {
	mesh       *render3d.Mesh
	wm         math3d.Mat4
	m3, invM3  [9]float64
	isIdentity bool
	isLOD      bool
}

func latdMat3(m math3d.Mat3) [9]float64 {
	var out [9]float64
	for r := range 3 {
		for c := range 3 {
			out[r*3+c] = float64(m.At(r, c))
		}
	}
	return out
}

func latdMul(m [9]float64, v [3]float64) [3]float64 {
	return [3]float64{
		m[0]*v[0] + m[1]*v[1] + m[2]*v[2],
		m[3]*v[0] + m[4]*v[1] + m[5]*v[2],
		m[6]*v[0] + m[7]*v[1] + m[8]*v[2],
	}
}

func latdMulT(m [9]float64, v [3]float64) [3]float64 {
	return [3]float64{
		m[0]*v[0] + m[3]*v[1] + m[6]*v[2],
		m[1]*v[0] + m[4]*v[1] + m[7]*v[2],
		m[2]*v[0] + m[5]*v[1] + m[8]*v[2],
	}
}

// latdCofactor returns cof(m) = det(m) * m^-T, which maps normals through m and stays defined when m is near singular.
func latdCofactor(m [9]float64) [9]float64 {
	return [9]float64{
		m[4]*m[8] - m[5]*m[7], m[5]*m[6] - m[3]*m[8], m[3]*m[7] - m[4]*m[6],
		m[2]*m[7] - m[1]*m[8], m[0]*m[8] - m[2]*m[6], m[1]*m[6] - m[0]*m[7],
		m[1]*m[5] - m[2]*m[4], m[2]*m[3] - m[0]*m[5], m[0]*m[4] - m[1]*m[3],
	}
}

func latdUnit(v [3]float64) ([3]float64, bool) {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l <= 1e-20 || math.IsNaN(l) || math.IsInf(l, 0) {
		return v, false
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}, true
}

func latdVec(v math3d.Vec3) [3]float64 { return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)} }

func latdVec32(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: authorcore.MsphCleanZero32(float32(v[0])), Y: authorcore.MsphCleanZero32(float32(v[1])), Z: authorcore.MsphCleanZero32(float32(v[2]))}
}

func latdMatches(d *scenemodel.Drawable, groups []string) bool {
	if len(groups) == 0 {
		return true
	}
	names := []string{strings.ToLower(d.Object)}
	if d.Node != nil {
		names = append(names, strings.ToLower(d.Node.Name))
	}
	for _, g := range groups {
		g = strings.ToLower(strings.TrimSpace(g))
		if g == "" {
			continue
		}
		for _, n := range names {
			if strings.Contains(n, g) {
				return true
			}
		}
	}
	return false
}

// LatticeDeformBuilt fits a lattice to the visible (and group-matched) geometry of b, displaces its control points by the preset and explicit offsets, and deforms every vertex in place. Normals and tangents follow the deformation gradient, so authored hard edges and UVs are kept; meshes without normals get smooth normals.
func LatticeDeformBuilt(b *scenemodel.Built, opts LatticeDeformOptions) (LatticeDeformReport, error) {
	if b == nil {
		return LatticeDeformReport{}, errors.New("lattice: nil built scene")
	}
	if err := NormalizeLatticeDeformOptions(&opts); err != nil {
		return LatticeDeformReport{}, err
	}
	rep := LatticeDeformReport{
		Res:           opts.Res,
		Interp:        opts.Interp,
		Preset:        opts.Preset,
		ControlPoints: opts.Res[0] * opts.Res[1] * opts.Res[2],
	}
	if opts.Preset != "none" {
		rep.Axis = opts.Axis
		rep.Strength = opts.Strength
	}

	ident := math3d.Mat4Identity()
	var parts []latdPart
	for _, d := range b.Drawables {
		if d == nil || (d.Node != nil && !msphNodeVisible(d.Node)) || !latdMatches(d, opts.Groups) {
			continue
		}
		wm := ident
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
		}
		ref := latdPart{wm: wm, isIdentity: wm == ident, m3: latdMat3(math3d.Mat3Identity()), invM3: latdMat3(math3d.Mat3Identity())}
		if !ref.isIdentity {
			m3 := wm.Mat3()
			ref.m3 = latdMat3(m3)
			if inv, ok := m3.Inverse(); ok {
				ref.invM3 = latdMat3(inv)
			}
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			rep.PrimitivesProcessed++
			r := ref
			r.mesh = &p.Mesh
			parts = append(parts, r)
			for li := range p.LODs {
				if len(p.LODs[li].Mesh.Positions) == 0 {
					continue
				}
				l := ref
				l.mesh = &p.LODs[li].Mesh
				l.isLOD = true
				parts = append(parts, l)
			}
		}
	}

	world := make([][][3]float64, len(parts))
	var bMin, bMax [3]float64
	hasBounds := false
	for pi, part := range parts {
		world[pi] = make([][3]float64, len(part.mesh.Positions))
		for i, pos := range part.mesh.Positions {
			wp := pos
			if !part.isIdentity {
				wp = part.wm.TransformPoint(pos)
			}
			world[pi][i] = latdVec(wp)
			if !part.isLOD && msphIsFiniteVec3(wp) {
				msphIncludeBounds(world[pi][i], &bMin, &bMax, &hasBounds)
			}
		}
		if !part.isLOD {
			rep.VerticesProcessed += len(part.mesh.Positions)
		}
	}
	if !hasBounds {
		return rep, nil
	}

	g := newLatticeGrid(opts.Res, bMin, bMax, opts.Interp)
	for a := range 3 {
		rep.LatticeMin[a] = msphCleanZero64(g.min[a])
		rep.LatticeMax[a] = msphCleanZero64(g.min[a] + g.size[a])
	}
	g.applyPreset(opts.Preset, latdAxisIndex(opts.Axis), opts.Strength)
	for _, p := range opts.Points {
		d := &g.deltas[g.index(p.I, p.J, p.K)]
		for a := range 3 {
			d[a] += p.Offset[a]
		}
	}
	for _, d := range g.deltas {
		if d != ([3]float64{}) {
			rep.DisplacedPoints++
		}
	}

	var fMin, fMax [3]float64
	hasFinal := false
	for pi, part := range parts {
		m := part.mesh
		n := len(m.Positions)
		hasNormals := len(m.Normals) == n
		hasTangents := len(m.Tangents) == n
		for i := range n {
			wp := world[pi][i]
			if math.IsNaN(wp[0]+wp[1]+wp[2]) || math.IsInf(wp[0]+wp[1]+wp[2], 0) {
				continue
			}
			if rep.DisplacedPoints > 0 {
				dw := g.offset(wp)
				if dw != ([3]float64{}) {
					dl := dw
					if !part.isIdentity {
						dl = latdMul(part.invM3, dw)
					}
					orig := latdVec(m.Positions[i])
					m.Positions[i] = latdVec32([3]float64{orig[0] + dl[0], orig[1] + dl[1], orig[2] + dl[2]})
				}
				if hasNormals || hasTangents {
					jac := g.jacobian(wp)
					if hasNormals {
						// Local normal to world uses M^-T; back to local uses M^T.
						nw := latdMulT(part.invM3, latdVec(m.Normals[i]))
						nw = latdMul(latdCofactor(jac), nw)
						if nl, ok := latdUnit(latdMulT(part.m3, nw)); ok {
							m.Normals[i] = latdVec32(nl)
						}
					}
					if hasTangents {
						t := m.Tangents[i]
						tw := latdMul(jac, latdMul(part.m3, [3]float64{float64(t.X), float64(t.Y), float64(t.Z)}))
						if tl, ok := latdUnit(latdMul(part.invM3, tw)); ok {
							m.Tangents[i] = math3d.Vec4{X: float32(tl[0]), Y: float32(tl[1]), Z: float32(tl[2]), W: t.W}
						}
					}
				}
			}
			if part.isLOD {
				continue
			}
			fp := m.Positions[i]
			if !part.isIdentity {
				fp = part.wm.TransformPoint(fp)
			}
			fw := latdVec(fp)
			msphIncludeBounds(fw, &fMin, &fMax, &hasFinal)
			dx, dy, dz := fw[0]-wp[0], fw[1]-wp[1], fw[2]-wp[2]
			dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
			if dist > latdMoveEps {
				rep.VerticesMoved++
			}
			rep.MaxDisplacement = max(rep.MaxDisplacement, dist)
		}
		if !hasNormals && rep.DisplacedPoints > 0 {
			msphRecalcSmoothNormals(m)
		}
	}
	rep.MaxDisplacement = msphCleanZero64(rep.MaxDisplacement)
	if hasFinal {
		rep.BoundsMin = msphCleanVec3_64(fMin)
		rep.BoundsMax = msphCleanVec3_64(fMax)
	}
	return rep, nil
}
