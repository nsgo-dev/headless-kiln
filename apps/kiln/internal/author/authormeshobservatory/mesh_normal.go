package authormeshobservatory

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	mnrmModDefaultMode        = "weighted"
	mnrmModDefaultSmoothAngle = 35.0
	mnrmModDefaultWeightPower = 2.0
	mnrmModWeldTol            = 1e-5
	mnrmModMinLen             = 1e-12
	mnrmModAngleEpsDeg        = 1e-4
	mnrmModQuantScale         = 1e5
)

// MeshNormalOptions configures EditMeshNormalsBuilt and EditMeshNormalsGLB.
type MeshNormalOptions struct {
	// Mode selects the normal generation mode:
	// "weighted" (default), "smooth", "flat", "autosmooth", or "radial".
	Mode string
	// SmoothAngle is the dihedral angle threshold in degrees (0..180, default 35)
	// used by autosmooth to split sharp edges.
	SmoothAngle float64
	// WeightPower is the face-area exponent (0..10, default 2.0) used by weighted
	// and autosmooth modes so larger flat faces dominate over narrow bevel strips.
	WeightPower float64
	// RecalcOutside computes signed volume per closed connected component and flips
	// triangles in any negative-volume component so normals point outward.
	RecalcOutside bool
	// Flip reverses triangle winding and negates normals.
	Flip bool
}

// DefaultMeshNormalOptions returns the default face-weighted normal editor options.
func DefaultMeshNormalOptions() MeshNormalOptions {
	return MeshNormalOptions{
		Mode:          mnrmModDefaultMode,
		SmoothAngle:   mnrmModDefaultSmoothAngle,
		WeightPower:   mnrmModDefaultWeightPower,
		RecalcOutside: false,
		Flip:          false,
	}
}

// MeshNormalReport summarizes an EditMeshNormalsBuilt or EditMeshNormalsGLB run.
type MeshNormalReport struct {
	Input             string  `json:"input,omitempty"`
	Output            string  `json:"output,omitempty"`
	Mode              string  `json:"mode"`
	InputVertices     int     `json:"inputVertices"`
	OutputVertices    int     `json:"outputVertices"`
	Triangles         int     `json:"triangles"`
	FlippedComponents int     `json:"flippedComponents"`
	FlippedTriangles  int     `json:"flippedTriangles"`
	SplitVertices     int     `json:"splitVertices"`
	SmoothAngle       float64 `json:"smoothAngle"`
	WeightPower       float64 `json:"weightPower"`
}

type mnrmModCellKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type mnrmModEdgeKey struct {
	A, B int `json:"-" yaml:"-" xml:"-"`
}

type mnrmModVertKey struct {
	weldID  int
	group   int
	hasUV   bool
	uQ, vQ  int64
	hasUV2  bool
	u2Q     int64
	v2Q     int64
	hasCol  bool
	col     core.Color
	hasLin  bool
	linQ    [4]int64
	hasVC   bool
	vcQ     [4]int64
	hasSkin bool
	joints  [4]uint16
	wtQ     [4]int64
}

type mnrmModDSU struct {
	parent []int
	rank   []int
}

func mnrmModNewDSU(n int) *mnrmModDSU {
	p := make([]int, n)
	for i := range n {
		p[i] = i
	}
	return &mnrmModDSU{
		parent: p,
		rank:   make([]int, n),
	}
}

func (d *mnrmModDSU) Find(x int) int {
	for d.parent[x] != x {
		d.parent[x] = d.parent[d.parent[x]]
		x = d.parent[x]
	}
	return x
}

func (d *mnrmModDSU) Union(a, b int) {
	ra, rb := d.Find(a), d.Find(b)
	if ra == rb {
		return
	}
	if d.rank[ra] < d.rank[rb] {
		ra, rb = rb, ra
	}
	d.parent[rb] = ra
	if d.rank[ra] == d.rank[rb] {
		d.rank[ra]++
	}
}

func mnrmModNormalizeOptions(opts *MeshNormalOptions) error {
	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	if mode == "" {
		mode = mnrmModDefaultMode
	}
	switch mode {
	case "weighted", "smooth", "flat", "autosmooth", "radial":
		opts.Mode = mode
	default:
		return fmt.Errorf("meshnormal: mode must be weighted, smooth, flat, autosmooth, or radial, got %q", opts.Mode)
	}
	if math.IsNaN(opts.SmoothAngle) || math.IsInf(opts.SmoothAngle, 0) || opts.SmoothAngle < 0 || opts.SmoothAngle > 180 {
		return fmt.Errorf("meshnormal: smooth angle must be finite and in [0, 180], got %v", opts.SmoothAngle)
	}
	if math.IsNaN(opts.WeightPower) || math.IsInf(opts.WeightPower, 0) || opts.WeightPower < 0 || opts.WeightPower > 10 {
		return fmt.Errorf("meshnormal: weight power must be finite and in [0, 10], got %v", opts.WeightPower)
	}
	return nil
}

// EditMeshNormalsBuilt applies optional winding operations (recalc-outside, flip) and
// recomputes vertex normals across every primitive of b in place.
func EditMeshNormalsBuilt(b *scenemodel.Built, opts MeshNormalOptions) (MeshNormalReport, error) {
	if b == nil {
		return MeshNormalReport{}, errors.New("meshnormal: nil built scene")
	}
	if err := mnrmModNormalizeOptions(&opts); err != nil {
		return MeshNormalReport{}, err
	}

	rep := MeshNormalReport{
		Mode:        opts.Mode,
		SmoothAngle: opts.SmoothAngle,
		WeightPower: opts.WeightPower,
	}

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		var bounds math3d.AABB
		hasBounds := false
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}

			morphs := d.MorphTargets(pi)
			att := &scenemesh.VertexFetchAttachments{
				VertexColors: p.VertexColors,
				Skin:         p.Skin,
				MorphTargets: morphs,
			}
			origN := len(p.Mesh.Positions)
			mnrmModProcessPrimitive(&p.Mesh, att, opts, &rep)
			// Flat and autosmooth split vertices: carry the morph targets, remapped onto the split vertices, over to the new vertex count.
			if len(morphs) > 0 && len(p.Mesh.Positions) != origN {
				if err := d.SetMorphTargets(pi, att.MorphTargets); err != nil {
					return MeshNormalReport{}, fmt.Errorf("meshnormal: %w", err)
				}
			}
			p.VertexColors = att.VertexColors
			if len(p.VertexColors) == len(p.Mesh.Positions) && len(p.Mesh.LinearColors) == len(p.Mesh.Positions) {
				p.Mesh.LinearColors = p.VertexColors
			}
			p.Skin = att.Skin

			for li := range p.LODs {
				lm := &p.LODs[li].Mesh
				if len(lm.Positions) == 0 {
					continue
				}
				lodAtt := &scenemesh.VertexFetchAttachments{
					Skin: p.LODs[li].Skin,
				}
				mnrmModProcessPrimitive(lm, lodAtt, opts, nil)
				p.LODs[li].Skin = lodAtt.Skin
			}

			if len(p.Mesh.Positions) > 0 {
				pb := p.Mesh.Bounds()
				if !hasBounds {
					bounds = pb
					hasBounds = true
				} else {
					bounds = mnrmModUnionAABB(bounds, pb)
				}
			}
		}
		if d.Node != nil && hasBounds {
			d.Node.LocalBounds = bounds
		}
	}

	return rep, nil
}

// EditMeshNormalsGLB loads inPath, applies the configured winding and normal edits,
// and writes the resulting deterministic GLB atomically to outPath.
func EditMeshNormalsGLB(inPath, outPath string, opts MeshNormalOptions) (MeshNormalReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshNormalReport{}, errors.New("meshnormal: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshNormalReport{}, errors.New("meshnormal: output path is required")
	}
	if err := mnrmModNormalizeOptions(&opts); err != nil {
		return MeshNormalReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshNormalReport{}, fmt.Errorf("meshnormal: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshNormalReport{}, fmt.Errorf("meshnormal: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshNormalReport{}, fmt.Errorf("meshnormal: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshNormalReport{}, fmt.Errorf("meshnormal: load %s: %s", inPath, d.Message)
			}
		}
		return MeshNormalReport{}, fmt.Errorf("meshnormal: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := EditMeshNormalsBuilt(sc.Built, opts)
	if err != nil {
		return MeshNormalReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshNormalReport{}, fmt.Errorf("meshnormal: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshNormalReport{}, fmt.Errorf("meshnormal: mkdir: %w", err)
	}
	if err := mnrmModWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshNormalReport{}, fmt.Errorf("meshnormal: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

func mnrmModProcessPrimitive(
	m *render3d.Mesh,
	att *scenemesh.VertexFetchAttachments,
	opts MeshNormalOptions,
	rep *MeshNormalReport,
) {
	n := len(m.Positions)
	if n == 0 {
		return
	}
	if rep != nil {
		rep.InputVertices += n
	}

	tc := mnrmModTriCount(m)
	if tc == 0 {
		if opts.Mode == "radial" {
			mnrmModApplyRadial(m, opts.Flip)
		}
		if rep != nil {
			rep.OutputVertices += len(m.Positions)
		}
		return
	}

	// Step 1: Weld coincident positions for adjacency, component winding, and smooth normal sharing.
	weldID := mnrmModWeldPositions(m.Positions, mnrmModWeldTol)

	// Step 2: Extract triangle indices and welded vertex indices.
	tris := make([][3]uint32, tc)
	triWelds := make([][3]int, tc)
	edgeTris := make(map[mnrmModEdgeKey][]int, tc*3/2)
	edgeOrder := make([]mnrmModEdgeKey, 0, tc*3/2)

	for t := range tc {
		i0, i1, i2 := mnrmModTriIndices(m, t)
		if int(i0) >= n || int(i1) >= n || int(i2) >= n {
			continue
		}
		tris[t] = [3]uint32{i0, i1, i2}
		w0, w1, w2 := weldID[i0], weldID[i1], weldID[i2]
		triWelds[t] = [3]int{w0, w1, w2}

		edges := [3][2]int{{w0, w1}, {w1, w2}, {w2, w0}}
		for _, ep := range edges {
			if ep[0] == ep[1] {
				continue
			}
			ek := mnrmModMakeEdgeKey(ep[0], ep[1])
			if _, exists := edgeTris[ek]; !exists {
				edgeOrder = append(edgeOrder, ek)
			}
			edgeTris[ek] = append(edgeTris[ek], t)
		}
	}

	// Step 3: Optional winding operations (applied before normal computation).
	windingChanged := false
	flippedComps := 0
	flippedTris := 0

	if opts.RecalcOutside {
		fc, ft := mnrmModRecalcOutside(m.Positions, tris, triWelds, edgeTris)
		if ft > 0 {
			windingChanged = true
			flippedComps += fc
			flippedTris += ft
		}
	}
	if opts.Flip {
		for t := range tc {
			tris[t][1], tris[t][2] = tris[t][2], tris[t][1]
			triWelds[t][1], triWelds[t][2] = triWelds[t][2], triWelds[t][1]
		}
		windingChanged = true
		flippedTris += tc
	}

	if windingChanged {
		if len(m.Indices) < tc*3 {
			m.Indices = make([]uint32, tc*3)
		}
		for t := range tc {
			m.Indices[t*3] = tris[t][0]
			m.Indices[t*3+1] = tris[t][1]
			m.Indices[t*3+2] = tris[t][2]
		}
	}

	// Step 4: Compute face normals, areas, and corner angles from final winding.
	faceN := make([][3]float64, tc)
	faceArea := make([]float64, tc)
	cornerAngle := make([][3]float64, tc)
	faceValid := make([]bool, tc)

	for t := range tc {
		i0, i1, i2 := tris[t][0], tris[t][1], tris[t][2]
		if int(i0) >= n || int(i1) >= n || int(i2) >= n {
			continue
		}
		p0 := mnrmModVec3To64(m.Positions[i0])
		p1 := mnrmModVec3To64(m.Positions[i1])
		p2 := mnrmModVec3To64(m.Positions[i2])

		cr := mnrmModCross3(mnrmModSub3(p1, p0), mnrmModSub3(p2, p0))
		crLen := mnrmModLen3(cr)
		if crLen > mnrmModMinLen && mnrmModIsFiniteFloat(crLen) {
			inv := 1.0 / crLen
			faceN[t] = [3]float64{cr[0] * inv, cr[1] * inv, cr[2] * inv}
			faceArea[t] = 0.5 * crLen
			faceValid[t] = true

			cornerAngle[t][0] = mnrmModCornerAngle(p0, p1, p2)
			cornerAngle[t][1] = mnrmModCornerAngle(p1, p2, p0)
			cornerAngle[t][2] = mnrmModCornerAngle(p2, p0, p1)
		}
	}

	// Step 5: Compute normals according to selected mode.
	switch opts.Mode {
	case "radial":
		mnrmModApplyRadial(m, opts.Flip)
	case "weighted":
		mnrmModApplyWeldedNormals(m, weldID, tris, triWelds, faceN, faceArea, cornerAngle, faceValid, opts.WeightPower, true)
	case "smooth":
		mnrmModApplyWeldedNormals(m, weldID, tris, triWelds, faceN, faceArea, cornerAngle, faceValid, 0, false)
	case "flat":
		mnrmModApplyFlat(m, att, tris, faceN, faceValid)
	case "autosmooth":
		mnrmModApplyAutoSmooth(m, att, weldID, tris, triWelds, edgeTris, edgeOrder, faceN, faceArea, cornerAngle, faceValid, opts)
	}

	if rep != nil {
		outV := len(m.Positions)
		rep.OutputVertices += outV
		rep.Triangles += tc
		rep.FlippedComponents += flippedComps
		rep.FlippedTriangles += flippedTris
		if outV > n {
			rep.SplitVertices += outV - n
		}
	}
}

// mnrmModRecalcOutside finds closed connected components of triangles via shared welded edges,
// computes each closed component's signed volume, and flips triangles in negative-volume components.
func mnrmModRecalcOutside(
	positions []math3d.Vec3,
	tris [][3]uint32,
	triWelds [][3]int,
	edgeTris map[mnrmModEdgeKey][]int,
) (flippedComponents int, flippedTriangles int) {
	tc := len(tris)
	if tc < 4 {
		return 0, 0
	}

	visited := make([]bool, tc)
	queue := make([]int, 0, tc)

	for start := range tc {
		if visited[start] {
			continue
		}
		visited[start] = true
		queue = queue[:0]
		queue = append(queue, start)
		comp := make([]int, 0, 16)
		closed := true

		for head := 0; head < len(queue); head++ {
			t := queue[head]
			comp = append(comp, t)
			w := triWelds[t]
			edges := [3][2]int{{w[0], w[1]}, {w[1], w[2]}, {w[2], w[0]}}
			for _, ep := range edges {
				if ep[0] == ep[1] {
					continue
				}
				ek := mnrmModMakeEdgeKey(ep[0], ep[1])
				inc := edgeTris[ek]
				if len(inc) < 2 {
					closed = false
				}
				for _, nb := range inc {
					if !visited[nb] {
						visited[nb] = true
						queue = append(queue, nb)
					}
				}
			}
		}

		if !closed || len(comp) < 4 {
			continue
		}

		origin := mnrmModVec3To64(positions[tris[comp[0]][0]])
		signedVol6 := 0.0
		for _, t := range comp {
			p0 := mnrmModSub3(mnrmModVec3To64(positions[tris[t][0]]), origin)
			p1 := mnrmModSub3(mnrmModVec3To64(positions[tris[t][1]]), origin)
			p2 := mnrmModSub3(mnrmModVec3To64(positions[tris[t][2]]), origin)
			signedVol6 += mnrmModDot3(p0, mnrmModCross3(p1, p2))
		}

		if signedVol6 < -mnrmModMinLen {
			for _, t := range comp {
				tris[t][1], tris[t][2] = tris[t][2], tris[t][1]
				triWelds[t][1], triWelds[t][2] = triWelds[t][2], triWelds[t][1]
			}
			flippedComponents++
			flippedTriangles += len(comp)
		}
	}

	return flippedComponents, flippedTriangles
}

func mnrmModApplyRadial(m *render3d.Mesh, flip bool) {
	n := len(m.Positions)
	if n == 0 {
		return
	}
	b := m.Bounds()
	cx := 0.5 * (float64(b.Min.X) + float64(b.Max.X))
	cy := 0.5 * (float64(b.Min.Y) + float64(b.Max.Y))
	cz := 0.5 * (float64(b.Min.Z) + float64(b.Max.Z))

	fallback := math3d.Vec3{Y: 1}
	if flip {
		fallback = math3d.Vec3{Y: -1}
	}

	norms := make([]math3d.Vec3, n)
	for i, p := range m.Positions {
		dir := [3]float64{float64(p.X) - cx, float64(p.Y) - cy, float64(p.Z) - cz}
		if flip {
			dir[0], dir[1], dir[2] = -dir[0], -dir[1], -dir[2]
		}
		if unit, ok := mnrmModNormalize3(dir); ok {
			norms[i] = mnrmModVec3From64(unit)
		} else {
			norms[i] = fallback
		}
	}
	m.Normals = norms
}

func mnrmModApplyWeldedNormals(
	m *render3d.Mesh,
	weldID []int,
	tris [][3]uint32,
	triWelds [][3]int,
	faceN [][3]float64,
	faceArea []float64,
	cornerAngle [][3]float64,
	faceValid []bool,
	weightPower float64,
	areaWeighted bool,
) {
	n := len(m.Positions)
	maxWeld := 0
	for _, w := range weldID {
		if w > maxWeld {
			maxWeld = w
		}
	}
	numWelds := maxWeld + 1
	weldSum := make([][3]float64, numWelds)
	weldFallback := make([][3]float64, numWelds)

	for t := range len(tris) {
		if !faceValid[t] {
			continue
		}
		fn := faceN[t]
		areaFactor := 1.0
		if areaWeighted {
			areaFactor = math.Pow(faceArea[t], weightPower)
		}
		for c := range 3 {
			w := triWelds[t][c]
			wt := areaFactor * cornerAngle[t][c]
			weldSum[w][0] += fn[0] * wt
			weldSum[w][1] += fn[1] * wt
			weldSum[w][2] += fn[2] * wt

			weldFallback[w][0] += fn[0]
			weldFallback[w][1] += fn[1]
			weldFallback[w][2] += fn[2]
		}
	}

	weldNorm := make([]math3d.Vec3, numWelds)
	for w := range numWelds {
		if unit, ok := mnrmModNormalize3(weldSum[w]); ok {
			weldNorm[w] = mnrmModVec3From64(unit)
		} else if unit, ok := mnrmModNormalize3(weldFallback[w]); ok {
			weldNorm[w] = mnrmModVec3From64(unit)
		} else {
			weldNorm[w] = math3d.Vec3{Y: 1}
		}
	}

	norms := make([]math3d.Vec3, n)
	for i := range n {
		norms[i] = weldNorm[weldID[i]]
	}
	m.Normals = norms
}

func mnrmModApplyFlat(
	m *render3d.Mesh,
	att *scenemesh.VertexFetchAttachments,
	tris [][3]uint32,
	faceN [][3]float64,
	faceValid []bool,
) {
	n := len(m.Positions)
	tc := len(tris)
	outN := tc * 3

	srcOrig := make([]uint32, 0, outN)
	newPos := make([]math3d.Vec3, 0, outN)
	newNorm := make([]math3d.Vec3, 0, outN)
	newIndices := make([]uint32, 0, outN)

	for t := range tc {
		var nv math3d.Vec3
		if faceValid[t] {
			nv = mnrmModVec3From64(faceN[t])
		} else {
			nv = math3d.Vec3{Y: 1}
		}
		for c := range 3 {
			origV := tris[t][c]
			if int(origV) >= n {
				continue
			}
			newIndices = append(newIndices, uint32(len(newPos)))
			srcOrig = append(srcOrig, origV)
			newPos = append(newPos, m.Positions[origV])
			newNorm = append(newNorm, nv)
		}
	}

	mnrmModRemapAttributes(m, att, n, srcOrig, newPos, newNorm, newIndices)
}

func mnrmModApplyAutoSmooth(
	m *render3d.Mesh,
	att *scenemesh.VertexFetchAttachments,
	weldID []int,
	tris [][3]uint32,
	triWelds [][3]int,
	edgeTris map[mnrmModEdgeKey][]int,
	edgeOrder []mnrmModEdgeKey,
	faceN [][3]float64,
	faceArea []float64,
	cornerAngle [][3]float64,
	faceValid []bool,
	opts MeshNormalOptions,
) {
	n := len(m.Positions)
	tc := len(tris)

	dsu := mnrmModNewDSU(tc * 3)
	for _, ek := range edgeOrder {
		inc := edgeTris[ek]
		if len(inc) < 2 {
			continue
		}
		for a := 0; a < len(inc); a++ {
			ta := inc[a]
			if !faceValid[ta] {
				continue
			}
			for b := a + 1; b < len(inc); b++ {
				tb := inc[b]
				if !faceValid[tb] || ta == tb {
					continue
				}
				deg := mnrmModDihedralDeg(faceN[ta], faceN[tb])
				if opts.SmoothAngle >= 180.0 || deg <= opts.SmoothAngle+mnrmModAngleEpsDeg {
					mnrmModUnionEdgeEndpoint(dsu, triWelds, ta, tb, ek.A)
					mnrmModUnionEdgeEndpoint(dsu, triWelds, ta, tb, ek.B)
				}
			}
		}
	}

	groupSum := make(map[int][3]float64, tc)
	groupFallback := make(map[int][3]float64, tc)
	for t := range tc {
		if !faceValid[t] {
			continue
		}
		fn := faceN[t]
		areaFactor := math.Pow(faceArea[t], opts.WeightPower)
		for c := range 3 {
			root := dsu.Find(t*3 + c)
			wt := areaFactor * cornerAngle[t][c]
			s := groupSum[root]
			s[0] += fn[0] * wt
			s[1] += fn[1] * wt
			s[2] += fn[2] * wt
			groupSum[root] = s

			u := groupFallback[root]
			u[0] += fn[0]
			u[1] += fn[1]
			u[2] += fn[2]
			groupFallback[root] = u
		}
	}

	groupNorm := make(map[int]math3d.Vec3, len(groupSum))
	for root, s := range groupSum {
		if unit, ok := mnrmModNormalize3(s); ok {
			groupNorm[root] = mnrmModVec3From64(unit)
		} else if unit, ok := mnrmModNormalize3(groupFallback[root]); ok {
			groupNorm[root] = mnrmModVec3From64(unit)
		} else {
			groupNorm[root] = math3d.Vec3{Y: 1}
		}
	}

	hasUVs := len(m.UVs) == n
	hasUV2s := len(m.UV2s) == n
	hasColors := len(m.Colors) == n
	hasLinColors := len(m.LinearColors) == n
	hasVertColors := att != nil && len(att.VertexColors) == n
	hasSkin := att != nil && att.Skin != nil && len(att.Skin.Joints) == n && len(att.Skin.Weights) == n

	srcOrig := make([]uint32, 0, n)
	newPos := make([]math3d.Vec3, 0, n)
	newNorm := make([]math3d.Vec3, 0, n)
	newIndices := make([]uint32, 0, tc*3)
	vertMap := make(map[mnrmModVertKey]uint32, n)

	for t := range tc {
		for c := range 3 {
			origV := tris[t][c]
			if int(origV) >= n {
				continue
			}
			root := dsu.Find(t*3 + c)
			key := mnrmModVertKey{
				weldID: weldID[origV],
				group:  root,
			}
			if hasUVs {
				key.hasUV = true
				key.uQ = mnrmModQuantize(float64(m.UVs[origV].X))
				key.vQ = mnrmModQuantize(float64(m.UVs[origV].Y))
			}
			if hasUV2s {
				key.hasUV2 = true
				key.u2Q = mnrmModQuantize(float64(m.UV2s[origV].X))
				key.v2Q = mnrmModQuantize(float64(m.UV2s[origV].Y))
			}
			if hasColors {
				key.hasCol = true
				key.col = m.Colors[origV]
			}
			if hasLinColors {
				key.hasLin = true
				lc := m.LinearColors[origV]
				key.linQ = [4]int64{
					mnrmModQuantize(float64(lc.X)),
					mnrmModQuantize(float64(lc.Y)),
					mnrmModQuantize(float64(lc.Z)),
					mnrmModQuantize(float64(lc.W)),
				}
			}
			if hasVertColors {
				key.hasVC = true
				vc := att.VertexColors[origV]
				key.vcQ = [4]int64{
					mnrmModQuantize(float64(vc.X)),
					mnrmModQuantize(float64(vc.Y)),
					mnrmModQuantize(float64(vc.Z)),
					mnrmModQuantize(float64(vc.W)),
				}
			}
			if hasSkin {
				key.hasSkin = true
				key.joints = att.Skin.Joints[origV]
				sw := att.Skin.Weights[origV]
				key.wtQ = [4]int64{
					mnrmModQuantize(float64(sw.X)),
					mnrmModQuantize(float64(sw.Y)),
					mnrmModQuantize(float64(sw.Z)),
					mnrmModQuantize(float64(sw.W)),
				}
			}

			if idx, ok := vertMap[key]; ok {
				newIndices = append(newIndices, idx)
				continue
			}

			newIdx := uint32(len(newPos))
			vertMap[key] = newIdx
			newIndices = append(newIndices, newIdx)
			srcOrig = append(srcOrig, origV)
			newPos = append(newPos, m.Positions[origV])
			nv, ok := groupNorm[root]
			if !ok {
				nv = math3d.Vec3{Y: 1}
			}
			newNorm = append(newNorm, nv)
		}
	}

	mnrmModRemapAttributes(m, att, n, srcOrig, newPos, newNorm, newIndices)
}

func mnrmModRemapAttributes(
	m *render3d.Mesh,
	att *scenemesh.VertexFetchAttachments,
	origN int,
	srcOrig []uint32,
	newPos []math3d.Vec3,
	newNorm []math3d.Vec3,
	newIndices []uint32,
) {
	newN := len(srcOrig)
	if len(m.UVs) == origN {
		dst := make([]math3d.Vec2, newN)
		for i, old := range srcOrig {
			dst[i] = m.UVs[old]
		}
		m.UVs = dst
	}
	if len(m.UV2s) == origN {
		dst := make([]math3d.Vec2, newN)
		for i, old := range srcOrig {
			dst[i] = m.UV2s[old]
		}
		m.UV2s = dst
	}
	if len(m.Colors) == origN {
		dst := make([]core.Color, newN)
		for i, old := range srcOrig {
			dst[i] = m.Colors[old]
		}
		m.Colors = dst
	}
	if len(m.LinearColors) == origN {
		dst := make([]math3d.Vec4, newN)
		for i, old := range srcOrig {
			dst[i] = m.LinearColors[old]
		}
		m.LinearColors = dst
	}
	if len(m.Tangents) == origN {
		dst := make([]math3d.Vec4, newN)
		for i, old := range srcOrig {
			dst[i] = m.Tangents[old]
		}
		m.Tangents = dst
	}

	m.Positions = newPos
	m.Normals = newNorm
	m.Indices = newIndices

	if att != nil {
		if len(att.VertexColors) == origN {
			dst := make([]math3d.Vec4, newN)
			for i, old := range srcOrig {
				dst[i] = att.VertexColors[old]
			}
			att.VertexColors = dst
		}
		if att.Skin != nil && len(att.Skin.Joints) == origN && len(att.Skin.Weights) == origN {
			cp := *att.Skin
			cp.Joints = make([][4]uint16, newN)
			cp.Weights = make([]math3d.Vec4, newN)
			for i, old := range srcOrig {
				cp.Joints[i] = att.Skin.Joints[old]
				cp.Weights[i] = att.Skin.Weights[old]
			}
			att.Skin = &cp
		}
		for mi := range att.MorphTargets {
			mt := &att.MorphTargets[mi]
			if len(mt.Positions) == origN {
				dst := make([]math3d.Vec3, newN)
				for i, old := range srcOrig {
					dst[i] = mt.Positions[old]
				}
				mt.Positions = dst
			}
			if len(mt.Normals) == origN {
				dst := make([]math3d.Vec3, newN)
				for i, old := range srcOrig {
					dst[i] = mt.Normals[old]
				}
				mt.Normals = dst
			}
		}
	}
}

func mnrmModWeldPositions(positions []math3d.Vec3, tol float64) []int {
	n := len(positions)
	weldID := make([]int, n)
	invCell := 1.0 / tol
	tolSq := tol * tol
	grid := make(map[mnrmModCellKey][]int, n)
	anchors := make([][3]float64, 0, n)

	for i, p := range positions {
		px, py, pz := float64(p.X), float64(p.Y), float64(p.Z)
		best := -1
		bestDistSq := math.Inf(1)

		if mnrmModIsFiniteFloat(px) && mnrmModIsFiniteFloat(py) && mnrmModIsFiniteFloat(pz) {
			cell := mnrmModCellOf(px, py, pz, invCell)
			for dx := int64(-1); dx <= 1; dx++ {
				for dy := int64(-1); dy <= 1; dy++ {
					for dz := int64(-1); dz <= 1; dz++ {
						nb := mnrmModCellKey{X: cell.X + dx, Y: cell.Y + dy, Z: cell.Z + dz}
						for _, wid := range grid[nb] {
							ap := anchors[wid]
							ddx := px - ap[0]
							ddy := py - ap[1]
							ddz := pz - ap[2]
							d2 := ddx*ddx + ddy*ddy + ddz*ddz
							if d2 <= tolSq && (d2 < bestDistSq || (d2 == bestDistSq && (best < 0 || wid < best))) {
								bestDistSq = d2
								best = wid
							}
						}
					}
				}
			}
		}

		if best >= 0 {
			weldID[i] = best
			continue
		}

		wid := len(anchors)
		anchors = append(anchors, [3]float64{px, py, pz})
		weldID[i] = wid
		if mnrmModIsFiniteFloat(px) && mnrmModIsFiniteFloat(py) && mnrmModIsFiniteFloat(pz) {
			cell := mnrmModCellOf(px, py, pz, invCell)
			grid[cell] = append(grid[cell], wid)
		}
	}
	return weldID
}

func mnrmModCellOf(x, y, z, invCell float64) mnrmModCellKey {
	return mnrmModCellKey{
		X: int64(math.Floor(x * invCell)),
		Y: int64(math.Floor(y * invCell)),
		Z: int64(math.Floor(z * invCell)),
	}
}

func mnrmModMakeEdgeKey(a, b int) mnrmModEdgeKey {
	if a > b {
		a, b = b, a
	}
	return mnrmModEdgeKey{A: a, B: b}
}

func mnrmModUnionEdgeEndpoint(dsu *mnrmModDSU, triWelds [][3]int, ta, tb, w int) {
	ca, cb := -1, -1
	for c := range 3 {
		if triWelds[ta][c] == w && ca < 0 {
			ca = c
		}
		if triWelds[tb][c] == w && cb < 0 {
			cb = c
		}
	}
	if ca >= 0 && cb >= 0 {
		dsu.Union(ta*3+ca, tb*3+cb)
	}
}

func mnrmModCornerAngle(a, b, c [3]float64) float64 {
	u, okU := mnrmModNormalize3(mnrmModSub3(b, a))
	v, okV := mnrmModNormalize3(mnrmModSub3(c, a))
	if !okU || !okV {
		return 0
	}
	d := mnrmModDot3(u, v)
	if d > 1 {
		d = 1
	} else if d < -1 {
		d = -1
	}
	return math.Acos(d)
}

func mnrmModDihedralDeg(n1, n2 [3]float64) float64 {
	d := mnrmModDot3(n1, n2)
	if d > 1 {
		d = 1
	} else if d < -1 {
		d = -1
	}
	return math.Acos(d) * (180.0 / math.Pi)
}

func mnrmModQuantize(v float64) int64 {
	if !mnrmModIsFiniteFloat(v) {
		return 0
	}
	return int64(math.Round(v * mnrmModQuantScale))
}

func mnrmModTriCount(m *render3d.Mesh) int {
	if len(m.Indices) > 0 {
		return len(m.Indices) / 3
	}
	return len(m.Positions) / 3
}

func mnrmModTriIndices(m *render3d.Mesh, tri int) (uint32, uint32, uint32) {
	base := tri * 3
	if len(m.Indices) >= base+3 {
		return m.Indices[base], m.Indices[base+1], m.Indices[base+2]
	}
	return uint32(base), uint32(base + 1), uint32(base + 2)
}

func mnrmModUnionAABB(a, b math3d.AABB) math3d.AABB {
	return math3d.AABB{
		Min: math3d.Vec3{
			X: min(a.Min.X, b.Min.X),
			Y: min(a.Min.Y, b.Min.Y),
			Z: min(a.Min.Z, b.Min.Z),
		},
		Max: math3d.Vec3{
			X: max(a.Max.X, b.Max.X),
			Y: max(a.Max.Y, b.Max.Y),
			Z: max(a.Max.Z, b.Max.Z),
		},
	}
}

func mnrmModVec3To64(v math3d.Vec3) [3]float64 {
	return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
}

func mnrmModVec3From64(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{
		X: mnrmModCleanZero(float32(v[0])),
		Y: mnrmModCleanZero(float32(v[1])),
		Z: mnrmModCleanZero(float32(v[2])),
	}
}

func mnrmModSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mnrmModCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mnrmModDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mnrmModLen3(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func mnrmModNormalize3(v [3]float64) ([3]float64, bool) {
	l := mnrmModLen3(v)
	if l <= mnrmModMinLen || !mnrmModIsFiniteFloat(l) {
		return [3]float64{}, false
	}
	inv := 1.0 / l
	return [3]float64{v[0] * inv, v[1] * inv, v[2] * inv}, true
}

func mnrmModIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mnrmModCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mnrmModWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshnormal-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
