package sceneclothproxy

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// CorrectiveSmoothType is how neighbours weigh in each smoothing step, as Blender's Smooth Type.
type CorrectiveSmoothType string

const (
	// CorrectiveSmoothSimple moves each vertex toward the plain mean of its edge neighbours.
	CorrectiveSmoothSimple CorrectiveSmoothType = "simple"
	// CorrectiveSmoothLengthWeight weighs each neighbour by its edge length, as Blender's Length Weight.
	CorrectiveSmoothLengthWeight CorrectiveSmoothType = "length-weight"
)

// CorrectiveRest is the shape the rest-pose deltas are measured on, as Blender's Rest Source.
type CorrectiveRest string

const (
	// CorrectiveRestOriginal measures deltas on the mesh's own vertex positions (Blender's Original Coords).
	CorrectiveRestOriginal CorrectiveRest = "original"
	// CorrectiveRestBind measures deltas on the mesh as the skin deforms it at the rig's rest pose, morph weights included (Blender's Bind Coords).
	CorrectiveRestBind CorrectiveRest = "bind"
)

const (
	DefaultCorrectiveIterations = 5
	MaxCorrectiveIterations     = 200
	DefaultCorrectiveFactor     = 0.5
	DefaultCorrectiveScale      = 1.0
	// DefaultCorrectivePrefix starts the names of the morph targets CorrectiveSmoothClip adds.
	DefaultCorrectivePrefix = "corrective"
)

// correctiveWeldTol is the distance under which rest vertices of one drawable count as one, so UV and material seams smooth as one surface.
const correctiveWeldTol = 1e-6

// correctiveResidualTol is how far a baked frame may land from the corrected shape before CorrectiveSmoothReport counts it as unrepresentable.
const correctiveResidualTol = 1e-4

// CorrectiveSmoothOptions configures Blender's Corrective Smooth (delta mush) on the skinned meshes of a model.
type CorrectiveSmoothOptions struct {
	Iterations  int
	Factor      float64
	Scale       float64
	Smooth      CorrectiveSmoothType
	PinBoundary bool
	// OnlySmooth outputs the smoothed deformed mesh without re-adding the rest deltas.
	OnlySmooth bool
	Rest       CorrectiveRest
	// VGroup limits the effect per vertex: joint:<name> reads that joint's skin weight, color:r|g|b|a a COLOR_0 channel. Empty applies everywhere.
	VGroup       string
	InvertVGroup bool
}

// DefaultCorrectiveSmoothOptions returns Blender's defaults.
func DefaultCorrectiveSmoothOptions() CorrectiveSmoothOptions {
	return CorrectiveSmoothOptions{
		Iterations: DefaultCorrectiveIterations,
		Factor:     DefaultCorrectiveFactor,
		Scale:      DefaultCorrectiveScale,
		Smooth:     CorrectiveSmoothSimple,
		Rest:       CorrectiveRestOriginal,
	}
}

// ParseCorrectiveSmoothType parses simple or length-weight.
func ParseCorrectiveSmoothType(s string) (CorrectiveSmoothType, error) {
	switch t := CorrectiveSmoothType(strings.ToLower(strings.TrimSpace(s))); t {
	case CorrectiveSmoothSimple, CorrectiveSmoothLengthWeight:
		return t, nil
	}
	return "", fmt.Errorf("unknown smooth type %q (want simple or length-weight)", s)
}

// ParseCorrectiveRest parses original or bind.
func ParseCorrectiveRest(s string) (CorrectiveRest, error) {
	switch r := CorrectiveRest(strings.ToLower(strings.TrimSpace(s))); r {
	case CorrectiveRestOriginal, CorrectiveRestBind:
		return r, nil
	}
	return "", fmt.Errorf("unknown rest source %q (want original or bind)", s)
}

// ValidateCorrectiveSmoothOptions reports the first option out of range.
func ValidateCorrectiveSmoothOptions(o CorrectiveSmoothOptions) error {
	if o.Iterations < 0 || o.Iterations > MaxCorrectiveIterations {
		return fmt.Errorf("iterations must be between 0 and %d, got %d", MaxCorrectiveIterations, o.Iterations)
	}
	if math.IsNaN(o.Factor) || o.Factor < 0 || o.Factor > 1 {
		return fmt.Errorf("factor must be in [0, 1], got %v", o.Factor)
	}
	if math.IsNaN(o.Scale) || math.IsInf(o.Scale, 0) {
		return fmt.Errorf("scale must be finite, got %v", o.Scale)
	}
	if _, err := ParseCorrectiveSmoothType(string(o.Smooth)); err != nil {
		return err
	}
	if _, err := ParseCorrectiveRest(string(o.Rest)); err != nil {
		return err
	}
	if o.VGroup != "" {
		if _, _, err := parseCorrectiveVGroup(o.VGroup); err != nil {
			return err
		}
	}
	return nil
}

// CorrectiveSmoothReport summarizes a corrective smooth run.
type CorrectiveSmoothReport struct {
	Rest        CorrectiveRest       `json:"rest"`
	Smooth      CorrectiveSmoothType `json:"smooth"`
	Iterations  int                  `json:"iterations"`
	Factor      float64              `json:"factor"`
	Scale       float64              `json:"scale"`
	PinBoundary bool                 `json:"pinBoundary"`
	OnlySmooth  bool                 `json:"onlySmooth"`
	VGroup      string               `json:"vgroup,omitempty"`
	Clip        string               `json:"clip,omitempty"`
	Time        float64              `json:"time"`
	Frames      int                  `json:"frames"`
	Drawables   int                  `json:"drawables"`
	Parts       int                  `json:"parts"`
	Vertices    int                  `json:"vertices"`
	// WeldedVertices counts the surface points the smoothing runs on once seams are welded.
	WeldedVertices   int `json:"weldedVertices"`
	BoundaryVertices int `json:"boundaryVertices"`
	// MaxCorrection and MeanCorrection measure how far the result moves vertices from linear blend skinning, over every frame.
	MaxCorrection  float64 `json:"maxCorrection"`
	MeanCorrection float64 `json:"meanCorrection"`
	Targets        int     `json:"targets,omitempty"`
	// Unrepresentable counts the vertex frames of a clip bake whose correction a morph target under the skin cannot carry, as where a 180 degree twist blends a vertex's joints into a singular matrix; MaxResidual is the largest distance such a frame stays from the corrected shape.
	Unrepresentable int     `json:"unrepresentable,omitempty"`
	MaxResidual     float64 `json:"maxResidual,omitempty"`
}

// CorrectivePose picks the pose CorrectiveSmoothPose corrects: an embedded clip at Time seconds, a pose library asset, or, with neither, the rest pose.
type CorrectivePose struct {
	Clip string
	Time float64
	Pose *scenelod.PoseAsset
}

type csVec = [3]float64

func csAdd(a, b csVec) csVec { return csVec{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }

func csSub(a, b csVec) csVec { return csVec{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func csMul(a csVec, s float64) csVec { return csVec{a[0] * s, a[1] * s, a[2] * s} }

func csDot(a, b csVec) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func csLen(a csVec) float64 { return math.Sqrt(csDot(a, a)) }

func csOf(p math3d.Vec3) csVec { return csVec{float64(p.X), float64(p.Y), float64(p.Z)} }

func csToVec3(a csVec) math3d.Vec3 {
	return math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])}
}

func csMadd(a, b csVec, s float64) csVec { return csVec{a[0] + b[0]*s, a[1] + b[1]*s, a[2] + b[2]*s} }

func csCross(a, b csVec) csVec {
	return csVec{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

func csNorm(a csVec) (csVec, bool) {
	l := csLen(a)
	if !(l > 1e-12) {
		return csVec{}, false
	}
	return csMul(a, 1/l), true
}

// csMat3 is a 3x3 matrix in column-major order.
type csMat3 [9]float64

func csMat3Of(m math3d.Mat4) csMat3 {
	return csMat3{float64(m[0]), float64(m[1]), float64(m[2]), float64(m[4]), float64(m[5]), float64(m[6]), float64(m[8]), float64(m[9]), float64(m[10])}
}

func (m csMat3) Mul(v csVec) csVec {
	return csVec{m[0]*v[0] + m[3]*v[1] + m[6]*v[2], m[1]*v[0] + m[4]*v[1] + m[7]*v[2], m[2]*v[0] + m[5]*v[1] + m[8]*v[2]}
}

func (m csMat3) transpose() csMat3 {
	return csMat3{m[0], m[3], m[6], m[1], m[4], m[7], m[2], m[5], m[8]}
}

func (m csMat3) Inverse() (csMat3, bool) {
	a, b, c := m[0], m[3], m[6]
	d, e, f := m[1], m[4], m[7]
	g, h, i := m[2], m[5], m[8]
	A, B, C := e*i-f*h, -(d*i - f*g), d*h-e*g
	det := a*A + b*B + c*C
	if math.Abs(det) < 1e-18 {
		return csMat3{}, false
	}
	inv := 1 / det
	// The adjugate over the determinant, column-major.
	r := csMat3{
		A * inv, B * inv, C * inv,
		-(b*i - c*h) * inv, (a*i - c*g) * inv, -(a*h - b*g) * inv,
		(b*f - c*e) * inv, -(a*f - c*d) * inv, (a*e - b*d) * inv,
	}
	return r, true
}

// csDampedSolve returns argmin |m x - c|^2 + lambda |x|^2 with lambda a small fraction of m's scale.
func csDampedSolve(m csMat3, c csVec) csVec {
	var frob float64
	for _, e := range m {
		frob += e * e
	}
	lambda := 1e-4 * frob
	mt := m.transpose()
	var a csMat3
	for col := range 3 {
		mc := m.Mul(csVec{b2f(col == 0), b2f(col == 1), b2f(col == 2)})
		ac := mt.Mul(mc)
		ac[col] += lambda
		a[col*3], a[col*3+1], a[col*3+2] = ac[0], ac[1], ac[2]
	}
	inv, ok := a.Inverse()
	if !ok {
		return csVec{}
	}
	return inv.Mul(mt.Mul(c))
}

func b2f(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

func csTransformPoint(m math3d.Mat4, p csVec) csVec {
	return csVec{
		float64(m[0])*p[0] + float64(m[4])*p[1] + float64(m[8])*p[2] + float64(m[12]),
		float64(m[1])*p[0] + float64(m[5])*p[1] + float64(m[9])*p[2] + float64(m[13]),
		float64(m[2])*p[0] + float64(m[6])*p[1] + float64(m[10])*p[2] + float64(m[14]),
	}
}

// csPart is one skinned part of a skinParts: its index in the drawable and where its vertices start in the flat vertex list.
type csPart struct {
	pi, off, n int
}

// skinParts is the skinned parts of one drawable laid out as one flat vertex list, the unit a skin correction freezes or bakes.
type skinParts struct {
	d     *scenemodel.Drawable
	parts []csPart
	nv    int
}

// newSkinParts collects the skinned parts of d that have vertices.
func newSkinParts(d *scenemodel.Drawable) skinParts {
	sp := skinParts{d: d}
	for pi := range d.Parts {
		if scenecore5.SkinnedPart(d, pi) && len(d.Parts[pi].Mesh.Positions) > 0 {
			sp.parts = append(sp.parts, csPart{pi: pi, off: sp.nv, n: len(d.Parts[pi].Mesh.Positions)})
			sp.nv += len(d.Parts[pi].Mesh.Positions)
		}
	}
	return sp
}

// csCorner is one triangle corner on the welded surface.
type csCorner struct {
	v, next, prev int
}

// csMesh is the welded surface of one drawable's skinned parts and its rest-pose deltas.
type csMesh struct {
	skinParts
	group      []int // flat vertex -> welded point
	ng         int
	gcount     []int
	edges      [][2]int
	ecount     []int
	corners    []csCorner
	weight     []float64 // per welded point smoothing weight (vertex group and pinning)
	onBoundary []bool
	delta      []csVec // per corner, in the corner's rest frame
	cluster    []int   // flat vertex -> normal sharing cluster
	nclust     int
	boundary   int
}

// csSetup holds the options and the welded meshes of one run.
type csSetup struct {
	opts   CorrectiveSmoothOptions
	meshes []*csMesh
	rep    CorrectiveSmoothReport
	sumCor float64
	nCor   int
}

func parseCorrectiveVGroup(s string) (kind, name string, err error) {
	k, n, ok := strings.Cut(strings.TrimSpace(s), ":")
	switch {
	case ok && k == "joint" && n != "":
		return k, n, nil
	case ok && k == "color" && (n == "r" || n == "g" || n == "b" || n == "a"):
		return k, n, nil
	}
	return "", "", fmt.Errorf("vertex group %q must be joint:<name> or color:r|g|b|a", s)
}

// newCorrectiveSetup welds the visible skinned drawables of b at the current (rest) pose and stores their rest deltas.
func newCorrectiveSetup(b *scenemodel.Built, opts CorrectiveSmoothOptions) (*csSetup, error) {
	if err := ValidateCorrectiveSmoothOptions(opts); err != nil {
		return nil, err
	}
	s := &csSetup{opts: opts, rep: CorrectiveSmoothReport{
		Rest: opts.Rest, Smooth: opts.Smooth, Iterations: opts.Iterations, Factor: opts.Factor, Scale: opts.Scale,
		PinBoundary: opts.PinBoundary, OnlySmooth: opts.OnlySmooth, VGroup: opts.VGroup,
	}}
	var vkind, vname string
	if opts.VGroup != "" {
		vkind, vname, _ = parseCorrectiveVGroup(opts.VGroup)
	}
	jointFound := false
	seen := map[*scenemodel.Drawable]bool{}
	for _, dp := range scenecore5.VisibleDrawableParts(b) {
		d := dp.D
		if seen[d] {
			continue
		}
		seen[d] = true
		m := &csMesh{skinParts: newSkinParts(d)}
		if len(m.parts) == 0 {
			continue
		}
		jointIdx, err := m.vgroupJoint(opts.VGroup, vkind, vname)
		if err != nil {
			return nil, err
		}
		jointFound = jointFound || jointIdx >= 0
		rest := m.flatRest(opts.Rest)
		m.weld()
		if len(m.corners) == 0 {
			continue
		}
		m.vertexWeights(vkind, vname, jointIdx, opts)
		m.normalClusters()
		m.delta = make([]csVec, len(m.corners))
		if !opts.OnlySmooth {
			r := m.groupMean(rest)
			sm := m.smooth(r, opts)
			frames, _ := m.cornerFrames(sm)
			for ci, c := range m.corners {
				dv := csSub(r[c.v], sm[c.v])
				f := frames[ci]
				m.delta[ci] = csVec{csDot(dv, f[0]), csDot(dv, f[1]), csDot(dv, f[2])}
			}
		}
		s.meshes = append(s.meshes, m)
		s.rep.Drawables++
		s.rep.Parts += len(m.parts)
		s.rep.Vertices += m.nv
		s.rep.WeldedVertices += m.ng
		s.rep.BoundaryVertices += m.boundary
	}
	if len(s.meshes) == 0 {
		return nil, errors.New("the model has no skinned triangle meshes to correct")
	}
	if vkind == "joint" && !jointFound {
		return nil, fmt.Errorf("vertex group %s: no skin has a joint named %q", opts.VGroup, vname)
	}
	return s, nil
}

// vgroupJoint checks that sp can read the vertex group kind:name (vgroup as the user wrote it) and returns the index of its joint in sp's skin, or -1 when the group is no joint group or the skin has no such joint.
func (sp skinParts) vgroupJoint(vgroup, kind, name string) (int, error) {
	switch kind {
	case "color":
		for _, cp := range sp.parts {
			if len(sp.d.Parts[cp.pi].VertexColors) != cp.n {
				return -1, fmt.Errorf("vertex group %s: part %d of %s has no COLOR_0", vgroup, cp.pi, scenecore3.DrawableLabel(sp.d))
			}
		}
	case "joint":
		for ji, j := range sp.d.Skin.Joints {
			if j != nil && j.Name == name {
				return ji, nil
			}
		}
	}
	return -1, nil
}

// flatRest returns the rest positions of m's vertices: the mesh's own positions, or for bind the skin's rest-pose deformation in world space.
func (m *csMesh) flatRest(rest CorrectiveRest) []csVec {
	out := make([]csVec, m.nv)
	for _, cp := range m.parts {
		p := &m.d.Parts[cp.pi]
		if rest == CorrectiveRestBind {
			posed, world := m.d.PosedMesh(cp.pi)
			for v, q := range posed.Positions {
				out[cp.off+v] = csTransformPoint(world, csOf(q))
			}
			continue
		}
		for v, q := range p.Mesh.Positions {
			out[cp.off+v] = csOf(q)
		}
	}
	return out
}

// weld merges coincident rest vertices into points and builds the welded edges, corners and boundary.
func (m *csMesh) weld() {
	type key [3]int64
	m.group = make([]int, m.nv)
	ids := map[key]int{}
	for _, cp := range m.parts {
		for v, q := range m.d.Parts[cp.pi].Mesh.Positions {
			k := key{int64(math.Round(float64(q.X) / correctiveWeldTol)), int64(math.Round(float64(q.Y) / correctiveWeldTol)), int64(math.Round(float64(q.Z) / correctiveWeldTol))}
			g, ok := ids[k]
			if !ok {
				g = len(ids)
				ids[k] = g
				m.gcount = append(m.gcount, 0)
			}
			m.group[cp.off+v] = g
			m.gcount[g]++
		}
	}
	m.ng = len(m.gcount)
	faces := map[[2]int]int{}
	for _, cp := range m.parts {
		for _, t := range partTriangles(&m.d.Parts[cp.pi]) {
			a, b, c := m.group[cp.off+t[0]], m.group[cp.off+t[1]], m.group[cp.off+t[2]]
			if a == b || b == c || a == c {
				continue
			}
			tri := [3]int{a, b, c}
			for k := range 3 {
				m.corners = append(m.corners, csCorner{v: tri[k], next: tri[(k+1)%3], prev: tri[(k+2)%3]})
				e := [2]int{min(tri[k], tri[(k+1)%3]), max(tri[k], tri[(k+1)%3])}
				faces[e]++
			}
		}
	}
	m.edges = make([][2]int, 0, len(faces))
	for e := range faces {
		m.edges = append(m.edges, e)
	}
	slices.SortFunc(m.edges, func(a, b [2]int) int {
		if a[0] != b[0] {
			return a[0] - b[0]
		}
		return a[1] - b[1]
	})
	m.ecount = make([]int, m.ng)
	onBoundary := make([]bool, m.ng)
	for _, e := range m.edges {
		m.ecount[e[0]]++
		m.ecount[e[1]]++
		if faces[e] == 1 {
			onBoundary[e[0]], onBoundary[e[1]] = true, true
		}
	}
	m.onBoundary = onBoundary
	for _, b := range onBoundary {
		if b {
			m.boundary++
		}
	}
}

// partTriangles lists the triangles of p, three consecutive positions each when it has no indices.
func partTriangles(p *scenemodel.Part) [][3]int {
	n := len(p.Mesh.Positions)
	idx := p.Mesh.Indices
	var out [][3]int
	if len(idx) == 0 {
		for i := 0; i+2 < n; i += 3 {
			out = append(out, [3]int{i, i + 1, i + 2})
		}
		return out
	}
	for i := 0; i+2 < len(idx); i += 3 {
		a, b, c := int(idx[i]), int(idx[i+1]), int(idx[i+2])
		if a < n && b < n && c < n {
			out = append(out, [3]int{a, b, c})
		}
	}
	return out
}

// vertexWeights sets each welded point's smoothing weight from the vertex group, averaged over its vertices, and pins boundaries when asked.
func (m *csMesh) vertexWeights(kind, name string, jointIdx int, opts CorrectiveSmoothOptions) {
	sum := make([]float64, m.ng)
	for _, cp := range m.parts {
		p := &m.d.Parts[cp.pi]
		for v := range cp.n {
			sum[m.group[cp.off+v]] += vgroupVertexWeight(p, v, kind, name, jointIdx)
		}
	}
	m.weight = make([]float64, m.ng)
	for g := range m.ng {
		w := sum[g] / float64(m.gcount[g])
		if opts.InvertVGroup {
			w = 1 - w
		}
		if opts.PinBoundary && m.onBoundary[g] {
			w = 0
		}
		m.weight[g] = w
	}
}

// vgroupVertexWeight returns vertex v's weight in [0, 1] in the vertex group kind:name of parseCorrectiveVGroup, jointIdx being the named joint's index in the skin or -1, and 1 without a group.
func vgroupVertexWeight(p *scenemodel.Part, v int, kind, name string, jointIdx int) float64 {
	w := 1.0
	switch kind {
	case "joint":
		w = 0
		if jointIdx >= 0 {
			ws := p.Skin.Weights[v]
			total := float64(ws.X + ws.Y + ws.Z + ws.W)
			arr := [4]float32{ws.X, ws.Y, ws.Z, ws.W}
			for k := range 4 {
				if int(p.Skin.Joints[v][k]) == jointIdx && total > 0 {
					w += float64(arr[k]) / total
				}
			}
		}
	case "color":
		c := p.VertexColors[v]
		w = float64(map[string]float32{"r": c.X, "g": c.Y, "b": c.Z, "a": c.W}[name])
	}
	return min(max(w, 0), 1)
}

// normalClusters groups the vertices of each welded point whose rest normals agree, so recomputed normals stay smooth across UV seams and hard across creases.
func (m *csMesh) normalClusters() {
	m.cluster = make([]int, m.nv)
	type rep struct {
		id int
		n  csVec
		ok bool
	}
	byGroup := make([][]rep, m.ng)
	for _, cp := range m.parts {
		p := &m.d.Parts[cp.pi]
		hasN := len(p.Mesh.Normals) == cp.n
		for v := range cp.n {
			g := m.group[cp.off+v]
			var n csVec
			ok := false
			if hasN {
				n, ok = csNorm(csOf(p.Mesh.Normals[v]))
			}
			id := -1
			for _, r := range byGroup[g] {
				if r.ok == ok && (!ok || csDot(r.n, n) > 0.999) {
					id = r.id
					break
				}
			}
			if id < 0 {
				id = m.nclust
				m.nclust++
				byGroup[g] = append(byGroup[g], rep{id: id, n: n, ok: ok})
			}
			m.cluster[cp.off+v] = id
		}
	}
}

func (m *csMesh) groupMean(flat []csVec) []csVec {
	out := make([]csVec, m.ng)
	for v, q := range flat {
		g := m.group[v]
		out[g] = csAdd(out[g], q)
	}
	for g := range out {
		out[g] = csMul(out[g], 1/float64(m.gcount[g]))
	}
	return out
}

// smooth runs Blender's simple or length-weighted Laplacian iterations on welded points.
func (m *csMesh) smooth(pos []csVec, opts CorrectiveSmoothOptions) []csVec {
	cur := slices.Clone(pos)
	acc := make([]csVec, m.ng)
	lsum := make([]float64, m.ng)
	for range opts.Iterations {
		clear(acc)
		clear(lsum)
		for _, e := range m.edges {
			d := csSub(cur[e[1]], cur[e[0]])
			if opts.Smooth == CorrectiveSmoothLengthWeight {
				l := csLen(d)
				d = csMul(d, l)
				lsum[e[0]] += l
				lsum[e[1]] += l
			}
			acc[e[0]] = csAdd(acc[e[0]], d)
			acc[e[1]] = csSub(acc[e[1]], d)
		}
		for g := range m.ng {
			n := float64(m.ecount[g])
			if n == 0 || m.weight[g] == 0 {
				continue
			}
			if opts.Smooth == CorrectiveSmoothLengthWeight {
				div := lsum[g] * n
				if div > 1e-12 {
					cur[g] = csMadd(cur[g], acc[g], 2*opts.Factor*m.weight[g]/div)
				}
				continue
			}
			cur[g] = csMadd(cur[g], acc[g], opts.Factor*m.weight[g]/n)
		}
	}
	return cur
}

// cornerFrames returns the orthonormal frame (edge bisector, binormal, face normal) of every corner on pos, and each corner's angle weight, zero where the corner is degenerate.
func (m *csMesh) cornerFrames(pos []csVec) ([][3]csVec, []float64) {
	frames := make([][3]csVec, len(m.corners))
	weights := make([]float64, len(m.corners))
	for ci, c := range m.corners {
		frames[ci] = [3]csVec{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
		en, ok1 := csNorm(csSub(pos[c.next], pos[c.v]))
		ep, ok2 := csNorm(csSub(pos[c.prev], pos[c.v]))
		if !ok1 || !ok2 {
			continue
		}
		n, okn := csNorm(csCross(en, ep))
		t, okt := csNorm(csAdd(en, ep))
		if !okn || !okt {
			continue
		}
		frames[ci] = [3]csVec{t, csCross(n, t), n}
		weights[ci] = math.Acos(min(max(csDot(en, ep), -1), 1))
	}
	return frames, weights
}

// correct returns the corrected positions of m's flat deformed vertices def.
func (m *csMesh) correct(def []csVec, opts CorrectiveSmoothOptions) []csVec {
	d := m.groupMean(def)
	c := m.smooth(d, opts)
	if !opts.OnlySmooth {
		frames, weights := m.cornerFrames(c)
		wsum := make([]float64, m.ng)
		for ci, cn := range m.corners {
			wsum[cn.v] += weights[ci]
		}
		add := make([]csVec, m.ng)
		for ci, cn := range m.corners {
			if !(weights[ci] > 0) {
				continue
			}
			f, dl := frames[ci], m.delta[ci]
			world := csAdd(csAdd(csMul(f[0], dl[0]), csMul(f[1], dl[1])), csMul(f[2], dl[2]))
			add[cn.v] = csMadd(add[cn.v], world, weights[ci]/wsum[cn.v])
		}
		for g := range c {
			c[g] = csMadd(c[g], add[g], opts.Scale)
		}
	}
	out := make([]csVec, m.nv)
	for v, q := range def {
		g := m.group[v]
		out[v] = csAdd(q, csSub(c[g], d[g]))
	}
	return out
}

// recalcNormals returns area-weighted vertex normals of pos over m's parts, shared within each normal cluster.
func (m *csMesh) recalcNormals(pos []csVec) []csVec {
	acc := make([]csVec, m.nclust)
	for _, cp := range m.parts {
		for _, t := range partTriangles(&m.d.Parts[cp.pi]) {
			a, b, c := cp.off+t[0], cp.off+t[1], cp.off+t[2]
			fn := csCross(csSub(pos[b], pos[a]), csSub(pos[c], pos[a]))
			for _, v := range [3]int{a, b, c} {
				acc[m.cluster[v]] = csAdd(acc[m.cluster[v]], fn)
			}
		}
	}
	out := make([]csVec, m.nv)
	for v := range out {
		out[v], _ = csNorm(acc[m.cluster[v]])
	}
	return out
}

// csFrame is one corrected pose of a csMesh: the skinned and corrected world positions and the world normals to draw them with.
type csFrame struct {
	def, out []csVec
	defN     []csVec // posed authored world normals, nil entries where a part has none
	outN     []csVec
}

// evaluate corrects m at the current pose.
func (s *csSetup) evaluate(m *csMesh) csFrame {
	f := csFrame{def: make([]csVec, m.nv), defN: make([]csVec, m.nv)}
	for _, cp := range m.parts {
		posed, world := m.d.PosedMesh(cp.pi)
		nm, _ := csMat3Of(world).Inverse()
		nm = nm.transpose()
		for v, q := range posed.Positions {
			f.def[cp.off+v] = csTransformPoint(world, csOf(q))
		}
		if len(posed.Normals) == cp.n {
			for v, n := range posed.Normals {
				f.defN[cp.off+v], _ = csNorm(nm.Mul(csOf(n)))
			}
		}
	}
	f.out = m.correct(f.def, s.opts)
	recDef, recOut := m.recalcNormals(f.def), m.recalcNormals(f.out)
	f.outN = make([]csVec, m.nv)
	for v := range f.outN {
		base := f.defN[v]
		if base == (csVec{}) {
			base = recDef[v]
		}
		f.outN[v], _ = csNorm(csAdd(base, csSub(recOut[v], recDef[v])))
		if f.outN[v] == (csVec{}) {
			f.outN[v] = base
		}
	}
	for v := range f.out {
		c := csLen(csSub(f.out[v], f.def[v]))
		s.rep.MaxCorrection = max(s.rep.MaxCorrection, c)
		s.sumCor += c
		s.nCor++
	}
	return f
}

func (s *csSetup) Finish() CorrectiveSmoothReport {
	if s.nCor > 0 {
		s.rep.MeanCorrection = s.sumCor / float64(s.nCor)
	}
	s.rep.MaxCorrection = scenescatter.Round6(s.rep.MaxCorrection)
	s.rep.MaxResidual = scenescatter.Round6(s.rep.MaxResidual)
	s.rep.MeanCorrection = scenescatter.Round6(s.rep.MeanCorrection)
	return s.rep
}

// correctiveFindClip finds the embedded glTF clip named name, or the only clip when name is empty; it fails on an empty name when there are several.
func correctiveFindClip(b *scenemodel.Built, name string) (*scenemodel.Model, *gltf.Animation, string, error) {
	m, a, found, err := findVATClip(b, name)
	if err != nil {
		return nil, nil, "", errors.New(strings.TrimPrefix(err.Error(), "vat bake: "))
	}
	return m, a, found, nil
}

func drawablesByNode(b *scenemodel.Built) map[*scene3d.Node][]*scenemodel.Drawable {
	out := map[*scene3d.Node][]*scenemodel.Drawable{}
	for _, d := range b.Drawables {
		if d != nil && d.Node != nil {
			out[d.Node] = append(out[d.Node], d)
		}
	}
	return out
}

// snapshotMorphWeights records every drawable's morph weights and returns a function that restores them.
func snapshotMorphWeights(b *scenemodel.Built) func() {
	saved := map[*scenemodel.Drawable][]float32{}
	for _, d := range b.Drawables {
		if d != nil {
			saved[d] = d.MorphWeights()
		}
	}
	return func() {
		for d, w := range saved {
			if w != nil {
				_ = d.SetMorphWeights(w)
			}
		}
	}
}

// applyPoseAsset sets the local transform of every skin joint p names, starting from the joint's current (rest) transform.
func applyPoseAsset(b *scenemodel.Built, p *scenelod.PoseAsset) error {
	if p == nil || len(p.Bones) == 0 {
		return errors.New("the pose has no bones")
	}
	done := map[*scene3d.Node]bool{}
	for _, d := range b.Drawables {
		if d == nil || d.Skin == nil {
			continue
		}
		for _, j := range d.Skin.Joints {
			if j == nil || done[j] {
				continue
			}
			if bp, ok := p.Bones[j.Name]; ok {
				j.SetLocal(scenelod.ResolveBonePose(j.Local, bp))
				done[j] = true
			}
		}
	}
	if len(done) == 0 {
		return errors.New("the pose names no joint of the model's skins")
	}
	return nil
}

// CorrectiveSmoothPose applies Blender's Corrective Smooth to b at pose and freezes the result into static meshes at b's rest node transforms: every skinned part is corrected, every other moved or morphed part keeps its posed shape, and skins and morph targets are dropped.
func CorrectiveSmoothPose(b *scenemodel.Built, pose CorrectivePose, opts CorrectiveSmoothOptions) (CorrectiveSmoothReport, error) {
	if b == nil {
		return CorrectiveSmoothReport{}, errors.New("nil built scene")
	}
	s, err := newCorrectiveSetup(b, opts)
	if err != nil {
		return CorrectiveSmoothReport{}, err
	}
	meshes := make([]skinParts, len(s.meshes))
	for i, m := range s.meshes {
		meshes[i] = m.skinParts
	}
	s.rep.Clip, s.rep.Time, err = freezeSkinCorrection(b, pose, meshes, func(i int) csFrame { return s.evaluate(s.meshes[i]) })
	if err != nil {
		return s.rep, err
	}
	s.rep.Frames = 1
	return s.Finish(), nil
}

// freezeSkinCorrection poses b at pose, has eval correct meshes[i] there, and freezes the result into static meshes at b's rest node transforms: every part of meshes takes eval's out positions and normals, every other moved or morphed part keeps its posed shape, and skins and morph targets are dropped. It returns the clip and time it posed at, empty for a pose asset or the rest pose.
func freezeSkinCorrection(b *scenemodel.Built, pose CorrectivePose, meshes []skinParts, eval func(i int) csFrame) (string, float64, error) {
	var clipName string
	var clipTime float64
	restoreNodes := scenecore5.SnapshotNodeLocals(b)
	restoreWeights := snapshotMorphWeights(b)
	restWorld := map[*scenemodel.Drawable]math3d.Mat4{}
	for _, d := range b.Drawables {
		if d != nil && d.Node != nil {
			restWorld[d] = d.Node.WorldMatrix()
		}
	}
	undo := func() { restoreNodes(); restoreWeights() }

	switch {
	case pose.Pose != nil:
		if err := applyPoseAsset(b, pose.Pose); err != nil {
			undo()
			return clipName, clipTime, err
		}
	case pose.Clip != "" || len(b.Models) > 0:
		m, a, name, err := correctiveFindClip(b, pose.Clip)
		if err != nil {
			if pose.Clip != "" || builtHasClips(b) {
				undo()
				return clipName, clipTime, err
			}
			break // no clips: the rest pose
		}
		dur := vatClipDuration(a)
		if pose.Time < 0 || pose.Time > dur+1e-6 {
			undo()
			return clipName, clipTime, fmt.Errorf("time %g s is outside clip %q (0..%g s)", pose.Time, name, dur)
		}
		applyVATClipAt(m, a, drawablesByNode(b), float32(min(pose.Time, dur)))
		clipName, clipTime = name, scenescatter.Round6(pose.Time)
	}

	type frozen struct {
		pos, nrm []csVec
	}
	byPart := map[*scenemodel.Drawable][]frozen{}
	corrected := map[*scenemodel.Drawable]int{}
	for i, m := range meshes {
		corrected[m.d] = i
	}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		parts := make([]frozen, len(d.Parts))
		var cf csFrame
		var m *skinParts
		if i, ok := corrected[d]; ok {
			m, cf = &meshes[i], eval(i)
		}
		changed := m != nil || !d.Node.WorldMatrix().ApproxEqual(restWorld[d], 0) || slices.ContainsFunc(d.MorphWeights(), func(w float32) bool { return w != 0 })
		if !changed {
			continue
		}
		for pi := range d.Parts {
			if m != nil {
				if i := slices.IndexFunc(m.parts, func(cp csPart) bool { return cp.pi == pi }); i >= 0 {
					cp := m.parts[i]
					parts[pi] = frozen{pos: cf.out[cp.off : cp.off+cp.n], nrm: cf.outN[cp.off : cp.off+cp.n]}
					continue
				}
			}
			posed, world := d.PosedMesh(pi)
			nm, _ := csMat3Of(world).Inverse()
			nm = nm.transpose()
			fz := frozen{pos: make([]csVec, len(posed.Positions))}
			for v, q := range posed.Positions {
				fz.pos[v] = csTransformPoint(world, csOf(q))
			}
			if len(posed.Normals) == len(posed.Positions) {
				fz.nrm = make([]csVec, len(posed.Normals))
				for v, n := range posed.Normals {
					fz.nrm[v], _ = csNorm(nm.Mul(csOf(n)))
				}
			}
			parts[pi] = fz
		}
		byPart[d] = parts
	}
	undo()

	for _, d := range b.Drawables {
		parts, ok := byPart[d]
		if !ok {
			continue
		}
		if len(d.MorphTargetNames()) > 0 {
			for pi := range d.Parts {
				if err := d.SetMorphTargets(pi, nil); err != nil {
					return clipName, clipTime, err
				}
			}
		}
		rw := restWorld[d]
		inv, ok := rw.Inverse()
		if !ok {
			return clipName, clipTime, fmt.Errorf("%s: its node's world matrix has no inverse", scenecore3.DrawableLabel(d))
		}
		toLocalN := csMat3Of(rw).transpose()
		for pi := range d.Parts {
			p := &d.Parts[pi]
			fz := parts[pi]
			pos := make([]math3d.Vec3, len(fz.pos))
			for v, q := range fz.pos {
				pos[v] = csToVec3(csTransformPoint(inv, q))
			}
			p.Mesh.Positions = pos
			if len(p.Mesh.Normals) == len(pos) && len(fz.nrm) == len(pos) {
				nrm := make([]math3d.Vec3, len(pos))
				for v, n := range fz.nrm {
					ln, _ := csNorm(toLocalN.Mul(n))
					nrm[v] = csToVec3(ln)
				}
				p.Mesh.Normals = nrm
			}
			if len(p.Mesh.Tangents) > 0 {
				if len(p.Mesh.UVs) == len(pos) && len(p.Mesh.Normals) == len(pos) {
					if err := scenemesh.GltfTangents(&p.Mesh); err != nil {
						return clipName, clipTime, err
					}
				} else {
					p.Mesh.Tangents = nil
				}
			}
			p.Skin = nil
			p.LODs = nil
		}
		d.Skin = nil
	}
	return clipName, clipTime, nil
}

// CorrectiveSmoothClip bakes Blender's Corrective Smooth over clip into morph targets on b's skinned drawables, one per sampled frame and named <prefix>.<clip>.<frame>, keeping the skin. It returns the model's clips for ExportGLB, the baked clip resampled at every 1/fps seconds and its own keys, with a weights channel that blends between neighbouring frames' targets, and every other clip's weights channels padded for the new targets.
func CorrectiveSmoothClip(b *scenemodel.Built, clip string, fps int, prefix string, opts CorrectiveSmoothOptions) ([]scenemodel.GLBAnimation, CorrectiveSmoothReport, error) {
	if b == nil {
		return nil, CorrectiveSmoothReport{}, errors.New("nil built scene")
	}
	if prefix == "" {
		prefix = DefaultCorrectivePrefix
	}
	if _, _, _, err := correctiveFindClip(b, clip); err != nil {
		return nil, CorrectiveSmoothReport{}, err
	}
	s, err := newCorrectiveSetup(b, opts)
	if err != nil {
		return nil, CorrectiveSmoothReport{}, err
	}
	meshes := make([]skinParts, len(s.meshes))
	for i, m := range s.meshes {
		meshes[i] = m.skinParts
	}
	anims, bk, err := bakeSkinCorrectionClip(b, clip, fps, prefix, meshes, func(i int) csFrame { return s.evaluate(s.meshes[i]) })
	s.rep.Clip, s.rep.Frames, s.rep.Targets = bk.clip, bk.frames, bk.targets
	s.rep.Unrepresentable, s.rep.MaxResidual = bk.unrepresentable, bk.maxResidual
	if err != nil {
		return nil, s.rep, err
	}
	return anims, s.Finish(), nil
}

// skinBake summarizes a bakeSkinCorrectionClip run.
type skinBake struct {
	clip            string
	frames, targets int
	// unrepresentable counts the vertex frames whose correction no morph target under the skin carries within correctiveResidualTol, and maxResidual is the largest miss.
	unrepresentable int
	maxResidual     float64
}

// bakeSkinCorrectionClip bakes the corrections eval computes for meshes[i] at every sampled frame of clip into morph targets on their drawables, one per frame and named <prefix>.<clip>.<frame>, keeping the skin: each target is the correction pulled back through the vertex's blended skin matrix, solved by damped least squares where that matrix is near singular. It returns the model's clips for ExportGLB, the baked clip resampled at every 1/fps seconds and its own keys, with a weights channel that blends between neighbouring frames' targets, and every other clip's weights channels padded for the new targets.
func bakeSkinCorrectionClip(b *scenemodel.Built, clip string, fps int, prefix string, meshes []skinParts, eval func(i int) csFrame) ([]scenemodel.GLBAnimation, skinBake, error) {
	var bk skinBake
	if fps <= 0 {
		return nil, bk, fmt.Errorf("fps must be > 0, got %d", fps)
	}
	m, a, name, err := correctiveFindClip(b, clip)
	if err != nil {
		return nil, bk, err
	}
	bk.clip = name
	clips, _ := scenefbx.ModelClips(b, fps)
	var anims []scenemodel.GLBAnimation
	baked := -1
	for _, mc := range clips {
		if baked < 0 && mc.Animation.Name == name {
			baked = len(anims)
		}
		anims = append(anims, mc.Animation)
	}
	if baked < 0 {
		return nil, bk, fmt.Errorf("clip %q animates no node the scene builds", name)
	}
	dur := vatClipDuration(a)
	times := correctiveTimes(anims[baked].Times, dur, fps)
	width := len(fmt.Sprint(len(times) - 1))
	targetName := func(f int) string { return fmt.Sprintf("%s.%s.%0*d", prefix, name, width, f) }
	for _, cm := range meshes {
		names := cm.d.MorphTargetNames()
		for f := range times {
			if slices.Contains(names, targetName(f)) {
				return nil, bk, fmt.Errorf("%s already has a morph target named %q", scenecore3.DrawableLabel(cm.d), targetName(f))
			}
		}
	}

	src := anims[baked]
	chans := make([]scenemodel.GLBChannel, len(src.Channels))
	for ci, ch := range src.Channels {
		chans[ci] = scenemodel.GLBChannel{Node: ch.Node, NodeName: ch.NodeName, Path: ch.Path}
	}
	byNode := drawablesByNode(b)
	restoreNodes := scenecore5.SnapshotNodeLocals(b)
	restoreWeights := snapshotMorphWeights(b)
	targets := make([][][]scenemodel.MorphTarget, len(meshes)) // mesh -> part -> frame target
	for mi, cm := range meshes {
		targets[mi] = make([][]scenemodel.MorphTarget, len(cm.d.Parts))
		for pi := range cm.d.Parts {
			targets[mi][pi] = make([]scenemodel.MorphTarget, len(times))
		}
	}
	for f, t := range times {
		applyVATClipAt(m, a, byNode, t)
		for ci, ch := range src.Channels {
			switch ch.Path {
			case scenemodel.GLBPathTranslation:
				chans[ci].Translations = append(chans[ci].Translations, ch.Node.Local.Pos)
			case scenemodel.GLBPathRotation:
				q := ch.Node.Local.Rot
				if k := len(chans[ci].Rotations); k > 0 && q.X*chans[ci].Rotations[k-1].X+q.Y*chans[ci].Rotations[k-1].Y+q.Z*chans[ci].Rotations[k-1].Z+q.W*chans[ci].Rotations[k-1].W < 0 {
					q = math3d.Quat{X: -q.X, Y: -q.Y, Z: -q.Z, W: -q.W}
				}
				chans[ci].Rotations = append(chans[ci].Rotations, q)
			case scenemodel.GLBPathScale:
				chans[ci].Scales = append(chans[ci].Scales, ch.Node.Local.Scale)
			case scenemodel.GLBPathWeights:
				var w []float32
				if ds := byNode[ch.Node]; len(ds) > 0 {
					w = ds[0].MorphWeights()
				}
				chans[ci].Weights = append(chans[ci].Weights, w)
			}
		}
		for mi, cm := range meshes {
			cf := eval(mi)
			jms := map[*scenemodel.Skin][]math3d.Mat4{}
			for pi := range cm.d.Parts {
				n := len(cm.d.Parts[pi].Mesh.Positions)
				targets[mi][pi][f] = scenemodel.MorphTarget{Name: targetName(f), Positions: make([]math3d.Vec3, n)}
			}
			for _, cp := range cm.parts {
				mv := scenecore6.PosedVertexMatrices(cm.d, cp.pi, jms)
				tg := &targets[mi][cp.pi][f]
				withN := len(cm.d.Parts[cp.pi].Mesh.Normals) == cp.n
				if withN {
					tg.Normals = make([]math3d.Vec3, cp.n)
				}
				anyN := false
				for v := range cp.n {
					fv := cp.off + v
					mat := csMat3Of(mv(v))
					c := csSub(cf.out[fv], cf.def[fv])
					part := &cm.d.Parts[cp.pi]
					base, jm := part.Mesh.Positions[v], jms[cm.d.Skin]
					from, _ := render3d.SkinVertex(base, math3d.Vec3{}, part.Skin.Joints[v], part.Skin.Weights[v], jm)
					// residual is how far the renderer's per-joint float32 skinning of the morphed vertex lands from the correction; it loses the correction where the joints' terms cancel.
					residual := func(dl math3d.Vec3) float64 {
						to, _ := render3d.SkinVertex(base.Add(dl), math3d.Vec3{}, part.Skin.Joints[v], part.Skin.Weights[v], jm)
						return csLen(csSub(csOf(to.Sub(from)), c))
					}
					inv, exact := mat.Inverse()
					if csLen(c) > 1e-9 {
						dl, r := math3d.Vec3{}, csLen(c)
						if exact {
							dl = csToVec3(inv.Mul(c))
							r = residual(dl)
						}
						if r > correctiveResidualTol {
							exact = false
							// Damped least squares carries what the near-singular matrix can of the correction without an unbounded delta.
							if ld := csToVec3(csDampedSolve(mat, c)); residual(ld) < r {
								dl, r = ld, residual(ld)
							}
						}
						tg.Positions[v] = dl
						if r > correctiveResidualTol {
							bk.unrepresentable++
							bk.maxResidual = max(bk.maxResidual, r)
						}
					}
					if !exact {
						continue
					}
					if withN && cf.defN[fv] != (csVec{}) {
						a, _ := csNorm(inv.Mul(cf.outN[fv]))
						b, _ := csNorm(inv.Mul(cf.defN[fv]))
						if dn := csSub(a, b); csLen(dn) > 1e-6 {
							tg.Normals[v] = csToVec3(dn)
							anyN = true
						}
					}
				}
				if withN && !anyN {
					tg.Normals = nil
				}
			}
		}
	}
	restoreNodes()
	restoreWeights()

	oldCount := map[*scene3d.Node]int{}
	for mi, cm := range meshes {
		oldCount[cm.d.Node] = len(cm.d.MorphTargetNames())
		if err := scenemesh.AppendMorphTargets(cm.d, targets[mi]); err != nil {
			return nil, bk, err
		}
		bk.targets += len(times)
	}
	frameKeys := func(node *scene3d.Node, old []float32, f int) []float32 {
		w := make([]float32, oldCount[node]+len(times))
		copy(w, old)
		w[oldCount[node]+f] = 1
		return w
	}
	hasWeights := map[*scene3d.Node]bool{}
	for ci := range chans {
		if chans[ci].Path != scenemodel.GLBPathWeights {
			continue
		}
		if _, ok := oldCount[chans[ci].Node]; ok {
			hasWeights[chans[ci].Node] = true
			for f := range chans[ci].Weights {
				chans[ci].Weights[f] = frameKeys(chans[ci].Node, chans[ci].Weights[f], f)
			}
		}
	}
	for _, cm := range meshes {
		if hasWeights[cm.d.Node] {
			continue
		}
		hasWeights[cm.d.Node] = true
		ch := scenemodel.GLBChannel{Node: cm.d.Node, Path: scenemodel.GLBPathWeights, Weights: make([][]float32, len(times))}
		for f := range times {
			ch.Weights[f] = frameKeys(cm.d.Node, nil, f)
		}
		chans = append(chans, ch)
	}
	out := src
	out.Times = times
	out.Channels = chans
	anims[baked] = out
	for ai := range anims {
		if ai == baked {
			continue
		}
		for ci := range anims[ai].Channels {
			ch := &anims[ai].Channels[ci]
			n, ok := oldCount[ch.Node]
			if ch.Path != scenemodel.GLBPathWeights || !ok {
				continue
			}
			for k, w := range ch.Weights {
				padded := make([]float32, n+len(times))
				copy(padded, w)
				ch.Weights[k] = padded
			}
		}
	}
	bk.frames = len(times)
	return anims, bk, nil
}

// correctiveTimes merges a clip's own keys with a 1/fps grid over [0, dur], dropping times closer than 1e-5 s.
func correctiveTimes(keys []float32, dur float64, fps int) []float32 {
	var all []float32
	for _, t := range keys {
		if t >= 0 && float64(t) <= dur+1e-6 {
			all = append(all, t)
		}
	}
	for k := 0; float64(k)/float64(fps) < dur-1e-6; k++ {
		all = append(all, float32(float64(k)/float64(fps)))
	}
	all = append(all, float32(dur))
	slices.Sort(all)
	out := all[:0]
	for _, t := range all {
		if len(out) == 0 || t-out[len(out)-1] > 1e-5 {
			out = append(out, t)
		}
	}
	return out
}
