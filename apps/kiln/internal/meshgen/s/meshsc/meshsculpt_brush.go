package meshsc

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Brushes meshsculpt applies along a stroke.
const (
	SculptDraw    = "draw"
	SculptClay    = "clay"
	SculptInflate = "inflate"
	SculptCrease  = "crease"
	SculptGrab    = "grab"
	SculptFlatten = "flatten"
	SculptSmooth  = "smooth"
	SculptPinch   = "pinch"
)

// SculptBrushes lists the brushes in the order the help text names them.
var SculptBrushes = []string{SculptDraw, SculptClay, SculptInflate, SculptCrease, SculptGrab, SculptFlatten, SculptSmooth, SculptPinch}

// SculptFalloffs lists the falloff curves, each a weight from 1 at the stamp centre to 0 at its radius.
var SculptFalloffs = []string{"smooth", "sphere", "root", "sharp", "linear", "constant"}

const (
	msculptLabel = "meshsculpt"
	// msculptMaxRemeshPasses bounds the split passes after one stamp; each pass halves the edges it splits, so real meshes settle in a few.
	msculptMaxRemeshPasses = 32
	msculptEps             = 1e-12
	// msculptMaxStamps bounds the stamps all strokes may place together; each stamp scans the whole mesh, so more would run for hours.
	msculptMaxStamps = 100_000
)

// SculptPoint is one point of a stroke: a world-space position with the brush radius and strength there.
type SculptPoint struct {
	Pos      [3]float64 `json:"pos"`
	Radius   float64    `json:"radius"`
	Strength float64    `json:"strength"`
}

// SculptOptions configures SculptBuilt.
type SculptOptions struct {
	// Brush is one of SculptBrushes.
	Brush string
	// Strokes are world-space polylines; grab needs at least two points per stroke.
	Strokes [][]SculptPoint
	// Falloff is one of SculptFalloffs.
	Falloff string
	// Spacing is the distance between stamps along a stroke as a fraction of the radius, in (0, 1].
	Spacing float64
	// Symmetry is a subset of "xyz": each stamp is repeated mirrored across the world planes through the origin normal to those axes.
	Symmetry string
	// FrontFaces limits a stamp to vertices whose normal faces the same way as the surface under the stamp centre.
	FrontFaces bool
	// Connected limits a stamp to vertices joined to the surface under the stamp centre by edges inside the radius.
	Connected bool
	// Invert reverses draw, clay, inflate, crease, flatten and pinch.
	Invert bool
	// Remesh, when above 1, splits every edge a stamp touches that grows longer than Remesh times the input's local edge length.
	Remesh float64
	// MaxTriangles caps the triangles Remesh may grow the model to; 0 means four times the input.
	MaxTriangles int
}

// SculptReport summarizes a SculptBuilt run.
type SculptReport struct {
	Input            string     `json:"input,omitempty"`
	Output           string     `json:"output,omitempty"`
	Brush            string     `json:"brush"`
	Falloff          string     `json:"falloff"`
	Symmetry         string     `json:"symmetry,omitempty"`
	Invert           bool       `json:"invert,omitempty"`
	Strokes          int        `json:"strokes"`
	Stamps           int        `json:"stamps"`
	Parts            int        `json:"parts"`
	VerticesReached  int        `json:"verticesReached"`
	VerticesMoved    int        `json:"verticesMoved"`
	MaxDisplacement  float64    `json:"maxDisplacement"`
	MeanDisplacement float64    `json:"meanDisplacement"`
	EdgesSplit       int        `json:"edgesSplit,omitempty"`
	RemeshCapped     bool       `json:"remeshCapped,omitempty"`
	VerticesBefore   int        `json:"verticesBefore"`
	VerticesAfter    int        `json:"verticesAfter"`
	TrianglesBefore  int        `json:"trianglesBefore"`
	TrianglesAfter   int        `json:"trianglesAfter"`
	BoundsMin        [3]float64 `json:"boundsMin"`
	BoundsMax        [3]float64 `json:"boundsMax"`
}

// ParseSculptBrush validates a brush name.
func ParseSculptBrush(s string) (string, error) {
	b := strings.ToLower(strings.TrimSpace(s))
	if slices.Contains(SculptBrushes, b) {
		return b, nil
	}
	return "", fmt.Errorf("unknown brush %q (want %s)", s, strings.Join(SculptBrushes, ", "))
}

// ParseSculptFalloff validates a falloff name.
func ParseSculptFalloff(s string) (string, error) {
	f := strings.ToLower(strings.TrimSpace(s))
	if slices.Contains(SculptFalloffs, f) {
		return f, nil
	}
	return "", fmt.Errorf("unknown falloff %q (want %s)", s, strings.Join(SculptFalloffs, ", "))
}

// ParseSculptSymmetry canonicalizes a subset of x, y and z ("" for none).
func ParseSculptSymmetry(s string) (string, error) {
	var x, y, z bool
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		switch r {
		case 'x':
			x = true
		case 'y':
			y = true
		case 'z':
			z = true
		default:
			return "", fmt.Errorf("symmetry %q may only name the axes x, y and z", s)
		}
	}
	var b strings.Builder
	for _, a := range []struct {
		on bool
		c  byte
	}{{x, 'x'}, {y, 'y'}, {z, 'z'}} {
		if a.on {
			b.WriteByte(a.c)
		}
	}
	return b.String(), nil
}

// SculptFractionBrush reports whether brush moves each vertex a fraction of the way to a target, so its strength may not exceed 1.
func SculptFractionBrush(brush string) bool {
	switch brush {
	case SculptFlatten, SculptSmooth, SculptPinch, SculptCrease, SculptClay:
		return true
	}
	return false
}

// ParseSculptStroke reads a stroke of points separated by semicolons or spaces, each x,y,z with an optional radius and strength (x,y,z,radius or x,y,z,radius,strength); points without them take radius and strength.
func ParseSculptStroke(s string, radius, strength float64) ([]SculptPoint, error) {
	fields := strings.FieldsFunc(s, func(r rune) bool { return r == ';' || unicode.IsSpace(r) })
	if len(fields) == 0 {
		return nil, errors.New("a stroke needs at least one x,y,z point")
	}
	out := make([]SculptPoint, 0, len(fields))
	for _, f := range fields {
		parts := strings.Split(f, ",")
		if len(parts) < 3 || len(parts) > 5 {
			return nil, fmt.Errorf("point %q wants x,y,z, x,y,z,radius or x,y,z,radius,strength", f)
		}
		var v [5]float64
		for i, p := range parts {
			x, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
			if err != nil || math.IsNaN(x) || math.IsInf(x, 0) {
				return nil, fmt.Errorf("point %q: %q is not a finite number", f, p)
			}
			v[i] = x
		}
		pt := SculptPoint{Pos: [3]float64{v[0], v[1], v[2]}, Radius: radius, Strength: strength}
		if len(parts) >= 4 {
			pt.Radius = v[3]
		}
		if len(parts) == 5 {
			pt.Strength = v[4]
		}
		out = append(out, pt)
	}
	return out, nil
}

func msculptValidate(opts *SculptOptions) error {
	b, err := ParseSculptBrush(opts.Brush)
	if err != nil {
		return err
	}
	opts.Brush = b
	f, err := ParseSculptFalloff(opts.Falloff)
	if err != nil {
		return err
	}
	opts.Falloff = f
	sym, err := ParseSculptSymmetry(opts.Symmetry)
	if err != nil {
		return err
	}
	opts.Symmetry = sym
	if len(opts.Strokes) == 0 {
		return errors.New("no strokes")
	}
	if math.IsNaN(opts.Spacing) || opts.Spacing <= 0 || opts.Spacing > 1 {
		return fmt.Errorf("spacing must be in (0, 1], got %v", opts.Spacing)
	}
	if opts.Invert && (b == SculptSmooth || b == SculptGrab) {
		return fmt.Errorf("the %s brush cannot be inverted", b)
	}
	if math.IsNaN(opts.Remesh) || math.IsInf(opts.Remesh, 0) || (opts.Remesh != 0 && (opts.Remesh <= 1 || opts.Remesh > 10)) {
		return fmt.Errorf("remesh must be 0 (off) or in (1, 10], got %v", opts.Remesh)
	}
	if opts.MaxTriangles < 0 {
		return fmt.Errorf("max-triangles must be >= 0, got %d", opts.MaxTriangles)
	}
	mirrors := float64(len(msculptMirrors(sym)))
	var stamps float64
	for si, st := range opts.Strokes {
		if len(st) == 0 {
			return fmt.Errorf("stroke %d has no points", si+1)
		}
		if b == SculptGrab && len(st) < 2 {
			return fmt.Errorf("stroke %d: grab drags from a stroke's first point to its last, so it needs at least two points", si+1)
		}
		for pi, p := range st {
			if !scenecore2.FiniteVec3(p.Pos) {
				return fmt.Errorf("stroke %d point %d is not finite", si+1, pi+1)
			}
			if math.IsNaN(p.Radius) || math.IsInf(p.Radius, 0) || p.Radius <= 0 {
				return fmt.Errorf("stroke %d point %d: radius must be finite and > 0, got %v", si+1, pi+1, p.Radius)
			}
			if math.IsNaN(p.Strength) || math.IsInf(p.Strength, 0) || p.Strength <= 0 {
				return fmt.Errorf("stroke %d point %d: strength must be finite and > 0, got %v", si+1, pi+1, p.Strength)
			}
			if SculptFractionBrush(b) && p.Strength > 1 {
				return fmt.Errorf("stroke %d point %d: the %s brush's strength must be at most 1, got %v", si+1, pi+1, b, p.Strength)
			}
		}
		// Every mirror copy is a stamp of its own, and grab stamps once per stroke. Compared as a float, so a stroke too long to count in an int is refused rather than overflowing.
		n := 1.0
		if b != SculptGrab {
			n = msculptStampCount(st, opts.Spacing)
		}
		stamps += n * mirrors
		if !(stamps <= msculptMaxStamps) {
			return fmt.Errorf("stroke %d brings the strokes to more than %d stamps, counting each -symmetry mirror copy; use a larger -radius or -spacing, or shorter or fewer strokes", si+1, msculptMaxStamps)
		}
	}
	return nil
}

// msculptStampCount is the number of stamps msculptStamps places along stroke, as a float so an absurdly long stroke does not overflow.
func msculptStampCount(stroke []SculptPoint, spacing float64) float64 {
	var total float64
	minR := stroke[0].Radius
	for i := 1; i < len(stroke); i++ {
		total += msculptLen(msculptSub(stroke[i].Pos, stroke[i-1].Pos))
		minR = min(minR, stroke[i].Radius)
	}
	if total <= msculptEps {
		return 1
	}
	return math.Ceil(total/(spacing*minR)) + 1
}

// msculptFalloff is the weight of a vertex at t = distance / radius in [0, 1).
func msculptFalloff(kind string, t float64) float64 {
	switch kind {
	case "sphere":
		return math.Sqrt(1 - t*t)
	case "root":
		return math.Sqrt(1 - t)
	case "sharp":
		return (1 - t) * (1 - t)
	case "linear":
		return 1 - t
	case "constant":
		return 1
	}
	u := 1 - t
	return u * u * (3 - 2*u)
}

// msculptPart is one visible drawable part, copied so splits can grow its vertex arrays.
type msculptPart struct {
	d       *scenemodel.Drawable
	pi      int
	mesh    render3d.Mesh
	vc      []math3d.Vec4
	weld    []int32
	touched bool
}

// msculptTri is one triangle: its part, its corners in that part and the welded vertices at them, in winding order.
type msculptTri struct {
	part int32
	r    [3]uint32
	w    [3]int32
}

// msculptMesh welds every visible part's vertices by position so strokes cross UV seams, hard edges and material boundaries without tearing them.
type msculptMesh struct {
	parts    []*msculptPart
	pos      [][3]float64
	start    [][3]float64
	detail   []float64
	tris     []msculptTri
	vertTris [][]int32
	moved    []bool
	dirty    []bool
	reached  []bool
	nOrig    int

	gen      uint32
	nrmGen   []uint32
	nrm      [][3]float64
	markGen  uint32
	mark     []uint32
	delta    [][3]float64
	inDelta  []bool
	deltaIDs []int32
	// wSum and wMax are the summed and largest falloff weights the current group's stamps gave each vertex, so mirrored copies that overlap blend instead of stacking.
	wSum []float64
	wMax []float64
}

// SculptBuilt applies opts' strokes to every visible part of b in world space: vertices welded by position move together, normals are recomputed where the surface changed (split along the hard edges they had), tangents are regenerated for parts that had them or a normal map, and -remesh splits stretched edges. It refuses drawables with morph targets, and -remesh on skinned parts. Like the other world-space deformers it bakes node transforms into the vertices and drops LODs.
func SculptBuilt(b *scenemodel.Built, opts SculptOptions) (SculptReport, error) {
	if b == nil {
		return SculptReport{}, errors.New("meshsculpt: nil built scene")
	}
	if err := msculptValidate(&opts); err != nil {
		return SculptReport{}, fmt.Errorf("meshsculpt: %w", err)
	}
	rep := SculptReport{Brush: opts.Brush, Falloff: opts.Falloff, Symmetry: opts.Symmetry, Invert: opts.Invert, Strokes: len(opts.Strokes)}

	mm := &scenemesh.MeshMutator{Next: 1}
	hadTangents := map[*scenemodel.Part]bool{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		if len(d.MorphTargetNames()) > 0 {
			return rep, fmt.Errorf("meshsculpt: %s has morph targets, which a stroke would move off the surface they were measured on; sculpt the model before its shapes are added", d.Object)
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if p.MeshID >= mm.Next {
				mm.Next = p.MeshID + 1
			}
			if opts.Remesh > 0 && p.Skin != nil {
				return rep, fmt.Errorf("meshsculpt: %s part %d is skinned, and -remesh cannot give the vertices it adds rest skinning matrices; sculpt it without -remesh", d.Object, pi)
			}
			if len(p.Mesh.Tangents) > 0 || p.Material.NormalTexture != nil {
				hadTangents[p] = true
			}
		}
	}

	ws, err := scenemesh.EnterWorldSpace(b, mm, msculptLabel)
	if err != nil {
		return rep, err
	}
	sm, err := msculptBuild(b)
	if err != nil {
		return rep, err
	}
	if len(sm.tris) == 0 {
		return rep, errors.New("meshsculpt: the model has no visible triangles")
	}
	for _, p := range sm.parts {
		rep.VerticesBefore += len(p.mesh.Positions)
	}
	rep.TrianglesBefore = len(sm.tris)
	maxTris := opts.MaxTriangles
	if maxTris == 0 {
		maxTris = 4 * len(sm.tris)
	}
	mirrors := msculptMirrors(opts.Symmetry)

	for _, stroke := range opts.Strokes {
		if opts.Brush == SculptGrab {
			sm.beginGroup()
			first, last := stroke[0], stroke[len(stroke)-1]
			drag := msculptSub(last.Pos, first.Pos)
			for _, m := range mirrors {
				st := msculptStamp{center: msculptMirror(first.Pos, m), radius: first.Radius, strength: first.Strength, factor: 1, drag: msculptMirror(drag, m)}
				sm.stamp(st, opts)
				rep.Stamps++
			}
			if err := sm.endGroup(opts, maxTris, &rep); err != nil {
				return rep, err
			}
			continue
		}
		for _, st := range msculptStamps(stroke, opts.Spacing) {
			sm.beginGroup()
			for _, m := range mirrors {
				ms := st
				ms.center = msculptMirror(st.center, m)
				sm.stamp(ms, opts)
				rep.Stamps++
			}
			if err := sm.endGroup(opts, maxTris, &rep); err != nil {
				return rep, err
			}
		}
	}

	for v := range sm.reached {
		if sm.reached[v] && v < sm.nOrig {
			rep.VerticesReached++
		}
	}
	if rep.VerticesReached == 0 {
		return rep, errors.New("meshsculpt: no vertex lies within the brush radius of any stroke; check that the strokes lie on the model (kiln meshinfo prints its bounds) and that the radius spans at least one edge")
	}
	var sumDisp float64
	for v := range sm.nOrig {
		if !sm.moved[v] {
			continue
		}
		disp := msculptLen(msculptSub(sm.pos[v], sm.start[v]))
		if disp == 0 {
			continue
		}
		rep.VerticesMoved++
		sumDisp += disp
		rep.MaxDisplacement = max(rep.MaxDisplacement, disp)
	}
	if rep.VerticesMoved > 0 {
		rep.MeanDisplacement = sumDisp / float64(rep.VerticesMoved)
	}

	if err := sm.writeBack(mm, hadTangents); err != nil {
		return rep, err
	}
	for _, p := range sm.parts {
		if p.touched {
			rep.Parts++
		}
		rep.VerticesAfter += len(p.mesh.Positions)
	}
	rep.TrianglesAfter = len(sm.tris)
	have := false
	for v := range sm.pos {
		if len(sm.vertTris[v]) == 0 {
			continue
		}
		for k := range 3 {
			if !have || sm.pos[v][k] < rep.BoundsMin[k] {
				rep.BoundsMin[k] = sm.pos[v][k]
			}
			if !have || sm.pos[v][k] > rep.BoundsMax[k] {
				rep.BoundsMax[k] = sm.pos[v][k]
			}
		}
		have = true
	}
	return rep, ws.Leave(b, mm, msculptLabel)
}

// msculptBuild copies every visible part of b, now in world space, and welds their vertices.
func msculptBuild(b *scenemodel.Built) (*msculptMesh, error) {
	sm := &msculptMesh{}
	keyToWeld := map[[3]int64]int32{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			src := &d.Parts[pi]
			n := len(src.Mesh.Positions)
			if n == 0 {
				continue
			}
			p := &msculptPart{d: d, pi: pi, mesh: msculptCloneMesh(src.Mesh), weld: make([]int32, n)}
			if len(src.VertexColors) == n {
				p.vc = append([]math3d.Vec4(nil), src.VertexColors...)
			}
			for i, pos := range p.mesh.Positions {
				q := scenecore5.QuantizeWorld(pos)
				key := [3]int64{q.X, q.Y, q.Z}
				w, ok := keyToWeld[key]
				if !ok {
					w = int32(len(sm.pos))
					keyToWeld[key] = w
					sm.pos = append(sm.pos, [3]float64{float64(pos.X), float64(pos.Y), float64(pos.Z)})
				}
				p.weld[i] = w
			}
			partIdx := int32(len(sm.parts))
			sm.parts = append(sm.parts, p)
			triCount := n / 3
			if len(p.mesh.Indices) > 0 {
				triCount = len(p.mesh.Indices) / 3
			}
			for t := range triCount {
				var r [3]uint32
				for k := range 3 {
					if len(p.mesh.Indices) > 0 {
						r[k] = p.mesh.Indices[3*t+k]
					} else {
						r[k] = uint32(3*t + k)
					}
					if int(r[k]) >= n {
						return nil, fmt.Errorf("meshsculpt: %s part %d: index %d is out of range for %d vertices", d.Object, pi, r[k], n)
					}
				}
				sm.tris = append(sm.tris, msculptTri{part: partIdx, r: r, w: [3]int32{p.weld[r[0]], p.weld[r[1]], p.weld[r[2]]}})
			}
		}
	}
	nv := len(sm.pos)
	sm.nOrig = nv
	sm.start = append([][3]float64(nil), sm.pos...)
	sm.vertTris = make([][]int32, nv)
	for ti, t := range sm.tris {
		for k := range 3 {
			sm.vertTris[t.w[k]] = append(sm.vertTris[t.w[k]], int32(ti))
		}
	}
	// detail is each vertex's mean incident edge length in the input, the length -remesh keeps edges near.
	sm.detail = make([]float64, nv)
	counts := make([]int, nv)
	for _, t := range sm.tris {
		for k := range 3 {
			a, c := t.w[k], t.w[(k+1)%3]
			l := msculptLen(msculptSub(sm.pos[a], sm.pos[c]))
			sm.detail[a] += l
			sm.detail[c] += l
			counts[a]++
			counts[c]++
		}
	}
	for v := range nv {
		if counts[v] > 0 {
			sm.detail[v] /= float64(counts[v])
		}
	}
	sm.moved = make([]bool, nv)
	sm.dirty = make([]bool, nv)
	sm.reached = make([]bool, nv)
	sm.grow()
	return sm, nil
}

// msculptCloneMesh deep-copies every per-vertex array of m, including the linear colours and custom attributes CloneMesh shares.
func msculptCloneMesh(m render3d.Mesh) render3d.Mesh {
	out := scenecore2.CloneMesh(m)
	if len(m.LinearColors) > 0 {
		out.LinearColors = append([]math3d.Vec4(nil), m.LinearColors...)
	}
	if len(m.Custom) > 0 {
		out.Custom = make(map[string]render3d.VertexAttribute, len(m.Custom))
		for name, a := range m.Custom {
			a.Data = append([]float32(nil), a.Data...)
			out.Custom[name] = a
		}
	}
	return out
}

// grow sizes the per-vertex scratch arrays to the welded vertex count.
func (sm *msculptMesh) grow() {
	n := len(sm.pos)
	for len(sm.nrm) < n {
		sm.nrm = append(sm.nrm, [3]float64{})
		sm.nrmGen = append(sm.nrmGen, 0)
		sm.mark = append(sm.mark, 0)
		sm.delta = append(sm.delta, [3]float64{})
		sm.inDelta = append(sm.inDelta, false)
		sm.wSum = append(sm.wSum, 0)
		sm.wMax = append(sm.wMax, 0)
	}
}

// normal is v's area-weighted normal from the positions every stamp of the current group reads.
func (sm *msculptMesh) normal(v int32) [3]float64 {
	if sm.nrmGen[v] == sm.gen {
		return sm.nrm[v]
	}
	var n [3]float64
	for _, ti := range sm.vertTris[v] {
		n = msculptAdd(n, sm.triCross(ti))
	}
	n = msculptNorm(n)
	sm.nrm[v], sm.nrmGen[v] = n, sm.gen
	return n
}

func (sm *msculptMesh) triCross(ti int32) [3]float64 {
	t := sm.tris[ti]
	a, b, c := sm.pos[t.w[0]], sm.pos[t.w[1]], sm.pos[t.w[2]]
	return msculptCross(msculptSub(b, a), msculptSub(c, a))
}

// neighbors returns v's distinct edge neighbours in ascending order.
func (sm *msculptMesh) neighbors(v int32) []int32 {
	var out []int32
	for _, ti := range sm.vertTris[v] {
		for _, w := range sm.tris[ti].w {
			if w != v {
				out = append(out, w)
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// edgeTris returns the triangles holding the edge a-b, in ascending order.
func (sm *msculptMesh) edgeTris(a, b int32) []int32 {
	var out []int32
	for _, ti := range sm.vertTris[a] {
		w := sm.tris[ti].w
		if w[0] == b || w[1] == b || w[2] == b {
			out = append(out, ti)
		}
	}
	slices.Sort(out)
	return out
}

// snap returns the closest point of the surface to p and the triangle it lies on.
func (sm *msculptMesh) snap(p [3]float64) ([3]float64, int32) {
	best := math.Inf(1)
	var bestPt [3]float64
	bestTri := int32(-1)
	for ti, t := range sm.tris {
		a, b, c := sm.pos[t.w[0]], sm.pos[t.w[1]], sm.pos[t.w[2]]
		var box float64
		for k := range 3 {
			lo, hi := min(a[k], b[k], c[k]), max(a[k], b[k], c[k])
			if p[k] < lo {
				box += (lo - p[k]) * (lo - p[k])
			} else if p[k] > hi {
				box += (p[k] - hi) * (p[k] - hi)
			}
		}
		if box >= best {
			continue
		}
		q := msculptClosestOnTri(p, a, b, c)
		if d := msculptLen2(msculptSub(q, p)); d < best {
			best, bestPt, bestTri = d, q, int32(ti)
		}
	}
	return bestPt, bestTri
}

// msculptStamp is one dab of the brush.
type msculptStamp struct {
	center   [3]float64
	radius   float64
	strength float64
	// factor scales a stroke's stamps by their spacing, so a stroke applies about its strength wherever it passes however densely or briefly it is stamped; a one-point stroke stamps once at full strength.
	factor float64
	// drag is grab's world-space delta.
	drag [3]float64
}

// msculptStamps places stamps evenly along a polyline, at most spacing times the smallest radius apart, interpolating radius and strength.
func msculptStamps(stroke []SculptPoint, spacing float64) []msculptStamp {
	cum := make([]float64, len(stroke))
	for i := 1; i < len(stroke); i++ {
		cum[i] = cum[i-1] + msculptLen(msculptSub(stroke[i].Pos, stroke[i-1].Pos))
	}
	total := cum[len(cum)-1]
	if total <= msculptEps {
		p := stroke[0]
		return []msculptStamp{{center: p.Pos, radius: p.Radius, strength: p.Strength, factor: 1}}
	}
	n := int(msculptStampCount(stroke, spacing))
	step := total / float64(n-1)
	out := make([]msculptStamp, 0, n)
	seg := 0
	for k := range n {
		s := total * float64(k) / float64(n-1)
		for seg < len(stroke)-2 && s > cum[seg+1] {
			seg++
		}
		a, b := stroke[seg], stroke[seg+1]
		segLen := cum[seg+1] - cum[seg]
		t := 0.0
		if segLen > msculptEps {
			t = min(max((s-cum[seg])/segLen, 0), 1)
		}
		r := a.Radius + t*(b.Radius-a.Radius)
		out = append(out, msculptStamp{
			center:   msculptLerp(a.Pos, b.Pos, t),
			radius:   r,
			strength: a.Strength + t*(b.Strength-a.Strength),
			// A point mid-stroke gathers the stamps within r on either side, about r/step of them weighted by the falloff, so step/r gives it one dab's weight. A stroke shorter than r reaches a point with all its stamps at nearly full weight, so they share one dab: step/(total+step) is 1/n, and two nearly coincident stamps add up to the one-point dab.
			factor: step / min(r, total+step),
		})
	}
	return out
}

// msculptMirrors returns the sign flips of each mirror copy symmetry asks for, the unmirrored stamp first.
func msculptMirrors(symmetry string) [][3]float64 {
	var mask int
	for i, c := range "xyz" {
		if strings.ContainsRune(symmetry, c) {
			mask |= 1 << i
		}
	}
	var out [][3]float64
	for combo := 0; combo < 8; combo++ {
		if combo&^mask != 0 {
			continue
		}
		m := [3]float64{1, 1, 1}
		for i := range 3 {
			if combo&(1<<i) != 0 {
				m[i] = -1
			}
		}
		out = append(out, m)
	}
	return out
}

func msculptMirror(p, m [3]float64) [3]float64 {
	return [3]float64{p[0] * m[0], p[1] * m[1], p[2] * m[2]}
}

// beginGroup starts a set of stamps that all read the same positions, so mirrored copies of one stamp see the same surface.
func (sm *msculptMesh) beginGroup() {
	sm.gen++
	sm.deltaIDs = sm.deltaIDs[:0]
}

// addDelta adds one stamp's displacement d of v, which the stamp weighted w, to the current group.
func (sm *msculptMesh) addDelta(v int32, d [3]float64, w float64) {
	if !sm.inDelta[v] {
		sm.inDelta[v] = true
		sm.delta[v] = [3]float64{}
		sm.wSum[v], sm.wMax[v] = 0, 0
		sm.deltaIDs = append(sm.deltaIDs, v)
	}
	sm.delta[v] = msculptAdd(sm.delta[v], d)
	sm.wSum[v] += w
	sm.wMax[v] = max(sm.wMax[v], w)
}

// gather returns the vertices one stamp reaches, in ascending order, with their distances from the stamp centre c.
func (sm *msculptMesh) gather(c [3]float64, r float64, tri int32, opts SculptOptions) ([]int32, []float64) {
	front := msculptNorm(sm.triCross(tri))
	useFront := opts.FrontFaces && front != [3]float64{}
	sm.markGen++
	var ids []int32
	for v := range sm.pos {
		if len(sm.vertTris[v]) == 0 || msculptLen2(msculptSub(sm.pos[v], c)) >= r*r {
			continue
		}
		if useFront && msculptDot(sm.normal(int32(v)), front) <= 0 {
			continue
		}
		sm.mark[v] = sm.markGen
		ids = append(ids, int32(v))
	}
	if opts.Connected {
		seed := int32(-1)
		bestD := math.Inf(1)
		for _, w := range sm.tris[tri].w {
			if sm.mark[w] != sm.markGen {
				continue
			}
			if d := msculptLen2(msculptSub(sm.pos[w], c)); d < bestD || (d == bestD && w < seed) {
				seed, bestD = w, d
			}
		}
		sm.markGen++
		inside := sm.markGen - 1
		var reached []int32
		if seed >= 0 {
			sm.mark[seed] = sm.markGen
			queue := []int32{seed}
			for len(queue) > 0 {
				v := queue[0]
				queue = queue[1:]
				reached = append(reached, v)
				for _, u := range sm.neighbors(v) {
					if sm.mark[u] == inside {
						sm.mark[u] = sm.markGen
						queue = append(queue, u)
					}
				}
			}
		}
		slices.Sort(reached)
		ids = reached
	}
	dist := make([]float64, len(ids))
	for i, v := range ids {
		dist[i] = msculptLen(msculptSub(sm.pos[v], c))
	}
	return ids, dist
}

// stamp adds one stamp's displacements to the current group.
func (sm *msculptMesh) stamp(st msculptStamp, opts SculptOptions) {
	// A stamp centre within its radius of the surface moves onto it, so a stroke traced just above or below the model still follows it; one farther off touches nothing.
	c, tri := sm.snap(st.center)
	if tri < 0 || msculptLen2(msculptSub(c, st.center)) >= st.radius*st.radius {
		return
	}
	ids, dist := sm.gather(c, st.radius, tri, opts)
	if len(ids) == 0 {
		return
	}
	w := make([]float64, len(ids))
	var wsum float64
	var area, nsum [3]float64
	for i, v := range ids {
		sm.reached[v] = true
		w[i] = msculptFalloff(opts.Falloff, dist[i]/st.radius)
		wsum += w[i]
		area = msculptAdd(area, msculptScale(sm.pos[v], w[i]))
		nsum = msculptAdd(nsum, msculptScale(sm.normal(v), w[i]))
	}
	// The area plane through the weighted centre, facing the weighted normal, is what draw, clay, crease, flatten and pinch measure against.
	n := msculptNorm(nsum)
	if n == [3]float64{} {
		n = msculptNorm(sm.triCross(tri))
	}
	if wsum > 0 {
		area = msculptScale(area, 1/wsum)
	} else {
		area = c
	}
	sign := 1.0
	if opts.Invert {
		sign = -1
	}
	s, r := st.strength, st.radius
	for i, v := range ids {
		if w[i] == 0 {
			continue
		}
		p := sm.pos[v]
		k := w[i] * st.factor
		var d [3]float64
		switch opts.Brush {
		case SculptDraw:
			d = msculptScale(n, sign*s*r*k)
		case SculptInflate:
			d = msculptScale(sm.normal(v), sign*s*r*k)
		case SculptCrease:
			d = msculptAdd(msculptScale(n, -sign*s*r*k), msculptScale(msculptTangent(msculptSub(c, p), n), s*k))
		case SculptClay:
			plane := msculptAdd(area, msculptScale(n, sign*s*r))
			if h := msculptDot(msculptSub(p, plane), n); sign*h < 0 {
				d = msculptScale(n, -h*k)
			}
		case SculptFlatten:
			d = msculptScale(n, -sign*s*k*msculptDot(msculptSub(p, area), n))
		case SculptSmooth:
			d = msculptScale(msculptSub(sm.smoothTarget(v), p), s*k)
		case SculptPinch:
			d = msculptScale(msculptTangent(msculptSub(c, p), n), sign*s*k)
		case SculptGrab:
			d = msculptScale(st.drag, s*w[i])
		}
		sm.addDelta(v, d, w[i])
	}
}

// smoothTarget is the mean of v's neighbours, or of its boundary neighbours when v lies on an open boundary, so smoothing does not pull a border inward.
func (sm *msculptMesh) smoothTarget(v int32) [3]float64 {
	nb := sm.neighbors(v)
	var border []int32
	for _, u := range nb {
		if len(sm.edgeTris(v, u)) == 1 {
			border = append(border, u)
		}
	}
	if len(border) > 0 {
		nb = border
	}
	if len(nb) == 0 {
		return sm.pos[v]
	}
	var sum [3]float64
	for _, u := range nb {
		sum = msculptAdd(sum, sm.pos[u])
	}
	return msculptScale(sum, 1/float64(len(nb)))
}

// endGroup moves the group's vertices and, with -remesh, splits the edges it stretched.
func (sm *msculptMesh) endGroup(opts SculptOptions, maxTris int, rep *SculptReport) error {
	var touched []int32
	for _, v := range sm.deltaIDs {
		sm.inDelta[v] = false
		d := sm.delta[v]
		// Mirrored copies of a stamp that reach the same vertex, as on or near the mirror plane, blend by weight so the vertex moves at most as far as one copy would move it; a vertex one copy reaches keeps that copy's move exactly.
		if sm.wMax[v] != sm.wSum[v] {
			d = msculptScale(d, sm.wMax[v]/sm.wSum[v])
		}
		if d == [3]float64{} {
			continue
		}
		np := msculptAdd(sm.pos[v], d)
		if !scenecore2.FiniteVec3(np) {
			return fmt.Errorf("meshsculpt: a stroke moved a vertex to a non-finite position")
		}
		sm.pos[v] = np
		sm.moved[v] = true
		touched = append(touched, v)
	}
	sm.markDirty(touched)
	if opts.Remesh > 0 && len(touched) > 0 && !rep.RemeshCapped {
		splits, capped := sm.splitStretched(touched, opts.Remesh, maxTris)
		rep.EdgesSplit += splits
		rep.RemeshCapped = capped
	}
	return nil
}

// markDirty marks vs and their neighbours, whose normals the moves change.
func (sm *msculptMesh) markDirty(vs []int32) {
	for _, v := range vs {
		sm.dirty[v] = true
		for _, u := range sm.neighbors(v) {
			sm.dirty[u] = true
		}
		for _, ti := range sm.vertTris[v] {
			sm.parts[sm.tris[ti].part].touched = true
		}
	}
}

// writeBack writes the moved positions into each touched part, recomputes the normals the strokes changed and stores every part it changed.
func (sm *msculptMesh) writeBack(mm *scenemesh.MeshMutator, hadTangents map[*scenemodel.Part]bool) error {
	type groupKey struct {
		w int32
		n [3]int64
	}
	partTris := make([][]int32, len(sm.parts))
	for ti, t := range sm.tris {
		partTris[t.part] = append(partTris[t.part], int32(ti))
	}
	// Group the corners near the change by welded vertex and old normal across all parts, so recomputed normals stay split along hard edges and shared across UV seams and the boundaries between parts that were smooth. Touched parts make the groups; an untouched part's corner joins one only when it shared that normal with a touched part, so the normals of parts the strokes did not reach stay as they were.
	group := make([][]int, len(sm.parts))
	keys := map[groupKey]int{}
	var accum [][3]float64
	write := make([]bool, len(sm.parts))
	for _, pass := range []bool{true, false} {
		for pi, p := range sm.parts {
			if p.touched != pass {
				continue
			}
			m := &p.mesh
			n := len(m.Positions)
			if len(m.Normals) != n {
				continue
			}
			group[pi] = make([]int, n)
			for i := range n {
				group[pi][i] = -1
				w := p.weld[i]
				if !sm.dirty[w] {
					continue
				}
				on := m.Normals[i]
				k := groupKey{w: w, n: [3]int64{int64(math.Round(float64(on.X) * 1e3)), int64(math.Round(float64(on.Y) * 1e3)), int64(math.Round(float64(on.Z) * 1e3))}}
				g, ok := keys[k]
				if !ok {
					if !pass {
						continue
					}
					g = len(accum)
					keys[k] = g
					accum = append(accum, [3]float64{})
				}
				group[pi][i] = g
				write[pi] = true
			}
		}
	}
	for ti, t := range sm.tris {
		pg := group[t.part]
		if pg == nil {
			continue
		}
		fn := sm.triCross(int32(ti))
		for k := range 3 {
			if g := pg[t.r[k]]; g >= 0 {
				accum[g] = msculptAdd(accum[g], fn)
			}
		}
	}
	for pi, p := range sm.parts {
		if !p.touched && !write[pi] {
			continue
		}
		m := &p.mesh
		n := len(m.Positions)
		for i := range n {
			if w := p.weld[i]; sm.moved[w] {
				m.Positions[i] = math3d.Vec3{X: float32(sm.pos[w][0]), Y: float32(sm.pos[w][1]), Z: float32(sm.pos[w][2])}
			}
		}
		m.Indices = make([]uint32, 0, 3*len(partTris[pi]))
		for _, ti := range partTris[pi] {
			r := sm.tris[ti].r
			m.Indices = append(m.Indices, r[0], r[1], r[2])
		}
		if pg := group[pi]; pg != nil {
			for i := range n {
				if g := pg[i]; g >= 0 {
					if nn := msculptNorm(accum[g]); nn != [3]float64{} {
						m.Normals[i] = math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])}
					}
				}
			}
		}
		src := &p.d.Parts[p.pi]
		if hadTangents[src] && len(m.UVs) == n && len(m.Normals) == n {
			if err := scenemesh.GltfTangents(m); err != nil {
				return fmt.Errorf("meshsculpt tangents: %w", err)
			}
		}
		if err := mm.Set(p.d, p.pi, *m, p.vc, src.Skin, msculptLabel); err != nil {
			return err
		}
	}
	return nil
}

func msculptClosestOnTri(p, a, b, c [3]float64) [3]float64 {
	ab, ac, ap := msculptSub(b, a), msculptSub(c, a), msculptSub(p, a)
	d1, d2 := msculptDot(ab, ap), msculptDot(ac, ap)
	if d1 <= 0 && d2 <= 0 {
		return a
	}
	bp := msculptSub(p, b)
	d3, d4 := msculptDot(ab, bp), msculptDot(ac, bp)
	if d3 >= 0 && d4 <= d3 {
		return b
	}
	vc := d1*d4 - d3*d2
	if vc <= 0 && d1 >= 0 && d3 <= 0 {
		return msculptAdd(a, msculptScale(ab, d1/(d1-d3)))
	}
	cp := msculptSub(p, c)
	d5, d6 := msculptDot(ab, cp), msculptDot(ac, cp)
	if d6 >= 0 && d5 <= d6 {
		return c
	}
	vb := d5*d2 - d1*d6
	if vb <= 0 && d2 >= 0 && d6 <= 0 {
		return msculptAdd(a, msculptScale(ac, d2/(d2-d6)))
	}
	va := d3*d6 - d5*d4
	if va <= 0 && d4-d3 >= 0 && d5-d6 >= 0 {
		return msculptAdd(b, msculptScale(msculptSub(c, b), (d4-d3)/((d4-d3)+(d5-d6))))
	}
	sum := va + vb + vc
	if sum <= 0 {
		return a
	}
	return msculptAdd(a, msculptAdd(msculptScale(ab, vb/sum), msculptScale(ac, vc/sum)))
}

// msculptTangent removes v's component along the unit normal n.
func msculptTangent(v, n [3]float64) [3]float64 {
	return msculptSub(v, msculptScale(n, msculptDot(v, n)))
}

func msculptAdd(a, b [3]float64) [3]float64 { return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func msculptSub(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func msculptScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}
func msculptDot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func msculptCross(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func msculptLen2(a [3]float64) float64 { return msculptDot(a, a) }
func msculptLen(a [3]float64) float64  { return math.Sqrt(msculptDot(a, a)) }
func msculptLerp(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{a[0] + t*(b[0]-a[0]), a[1] + t*(b[1]-a[1]), a[2] + t*(b[2]-a[2])}
}

// msculptNorm returns a unit-length a, or zero when a is too short to have a direction.
func msculptNorm(a [3]float64) [3]float64 {
	l := msculptLen(a)
	if l <= msculptEps {
		return [3]float64{}
	}
	return msculptScale(a, 1/l)
}
