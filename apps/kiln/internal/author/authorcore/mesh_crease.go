package authorcore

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
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	mcrsDefaultAngleDeg = 30.0
	mcrsDefaultWeight   = "area-angle"
	mcrsWeldTol         = 1e-5
	mcrsMinLen          = 1e-12
	mcrsAngleEpsDeg     = 1e-4
	mcrsQuantScale      = 1e5
)

// MeshCreaseOptions configures CreaseMeshBuilt and CreaseMeshGLB.
type MeshCreaseOptions struct {
	// AngleDeg is the crease angle threshold in degrees (0..180, default 30.0).
	// Adjacent triangles whose face normals differ by <= AngleDeg share a smooth normal;
	// edges steeper than AngleDeg are split into sharp crease edges.
	AngleDeg float64
	// Weight selects the normal weighting scheme inside each smoothing group:
	// "area-angle" (default), "area", or "uniform".
	Weight string
	// PreserveUVSeams keeps distinct vertices across UV seam boundaries even when
	// normals are smoothed (default true).
	PreserveUVSeams bool
	// RecomputeTangents refreshes per-vertex glTF TANGENT vectors when TANGENT is present (default false).
	RecomputeTangents bool
}

// DefaultMeshCreaseOptions returns the default edge-split and auto-smooth crease options.
func DefaultMeshCreaseOptions() MeshCreaseOptions {
	return MeshCreaseOptions{
		AngleDeg:          mcrsDefaultAngleDeg,
		Weight:            mcrsDefaultWeight,
		PreserveUVSeams:   true,
		RecomputeTangents: false,
	}
}

// MeshCreaseReport summarizes a CreaseMeshBuilt or CreaseMeshGLB run.
type MeshCreaseReport struct {
	Input               string  `json:"input,omitempty"`
	Output              string  `json:"output,omitempty"`
	PrimitivesProcessed int     `json:"primitivesProcessed"`
	VerticesBefore      int     `json:"verticesBefore"`
	VerticesAfter       int     `json:"verticesAfter"`
	Triangles           int     `json:"triangles"`
	CreaseEdges         int     `json:"creaseEdges"`
	SmoothEdges         int     `json:"smoothEdges"`
	AngleDeg            float64 `json:"angleDeg"`
	Weight              string  `json:"weight"`
}

type mcrsCellKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type mcrsEdgeKey struct {
	A, B int `json:"-" yaml:"-" xml:"-"`
}

type mcrsVertKey struct {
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

type mcrsDSU struct {
	parent []int
	rank   []int
}

func mcrsNewDSU(n int) *mcrsDSU {
	p := make([]int, n)
	for i := range n {
		p[i] = i
	}
	return &mcrsDSU{
		parent: p,
		rank:   make([]int, n),
	}
}

func (d *mcrsDSU) Find(x int) int {
	for d.parent[x] != x {
		d.parent[x] = d.parent[d.parent[x]]
		x = d.parent[x]
	}
	return x
}

func (d *mcrsDSU) Union(a, b int) {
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

func mcrsNormalizeOptions(opts *MeshCreaseOptions) error {
	if math.IsNaN(opts.AngleDeg) || math.IsInf(opts.AngleDeg, 0) || opts.AngleDeg < 0 || opts.AngleDeg > 180 {
		return fmt.Errorf("meshcrease: angle must be finite and in [0, 180], got %v", opts.AngleDeg)
	}
	w := strings.ToLower(strings.TrimSpace(opts.Weight))
	if w == "" {
		w = mcrsDefaultWeight
	}
	switch w {
	case "area-angle", "area", "uniform":
		opts.Weight = w
	default:
		return fmt.Errorf("meshcrease: weight must be area-angle, area, or uniform, got %q", opts.Weight)
	}
	return nil
}

// CreaseMeshBuilt welds coincident positions to detect face adjacency, splits smoothing groups
// along edges steeper than opts.AngleDeg, and computes weighted vertex normals across every
// primitive of b in place.
func CreaseMeshBuilt(b *scenemodel.Built, opts MeshCreaseOptions) (MeshCreaseReport, error) {
	if b == nil {
		return MeshCreaseReport{}, errors.New("meshcrease: nil built scene")
	}
	if err := mcrsNormalizeOptions(&opts); err != nil {
		return MeshCreaseReport{}, err
	}

	rep := MeshCreaseReport{
		AngleDeg: opts.AngleDeg,
		Weight:   opts.Weight,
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
			rep.PrimitivesProcessed++

			morphs := d.MorphTargets(pi)
			att := &scenemesh.VertexFetchAttachments{
				VertexColors: p.VertexColors,
				Skin:         p.Skin,
				MorphTargets: morphs,
			}
			mcrsCreasePrimitive(&p.Mesh, att, opts, &rep)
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
				mcrsCreasePrimitive(lm, lodAtt, opts, nil)
				p.LODs[li].Skin = lodAtt.Skin
			}

			if len(p.Mesh.Positions) > 0 {
				pb := p.Mesh.Bounds()
				if !hasBounds {
					bounds = pb
					hasBounds = true
				} else {
					bounds = mcrsUnionAABB(bounds, pb)
				}
			}
		}
		if d.Node != nil && hasBounds {
			d.Node.LocalBounds = bounds
		}
	}

	return rep, nil
}

// CreaseMeshGLB loads inPath, applies edge-split auto-smooth crease normal generation according
// to opts, and writes the resulting deterministic GLB atomically to outPath.
func CreaseMeshGLB(inPath, outPath string, opts MeshCreaseOptions) (MeshCreaseReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshCreaseReport{}, errors.New("meshcrease: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshCreaseReport{}, errors.New("meshcrease: output path is required")
	}
	if err := mcrsNormalizeOptions(&opts); err != nil {
		return MeshCreaseReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshCreaseReport{}, fmt.Errorf("meshcrease: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshCreaseReport{}, fmt.Errorf("meshcrease: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshCreaseReport{}, fmt.Errorf("meshcrease: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshCreaseReport{}, fmt.Errorf("meshcrease: load %s: %s", inPath, d.Message)
			}
		}
		return MeshCreaseReport{}, fmt.Errorf("meshcrease: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	if rawBytes, readErr := os.ReadFile(absIn); readErr == nil {
		mcrsSyncAuthoredTangents(sc.Built, rawBytes)
	}

	rep, err := CreaseMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshCreaseReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshCreaseReport{}, fmt.Errorf("meshcrease: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshCreaseReport{}, fmt.Errorf("meshcrease: mkdir: %w", err)
	}
	if err := mcrsWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshCreaseReport{}, fmt.Errorf("meshcrease: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

func mcrsSyncAuthoredTangents(b *scenemodel.Built, rawBytes []byte) {
	doc, err := gltf.Load(rawBytes, nil)
	if err != nil || doc == nil {
		return
	}

	var rawPrims []*gltf.Primitive
	var walk func(nodeIdx int)
	walk = func(nodeIdx int) {
		if nodeIdx < 0 || nodeIdx >= len(doc.Nodes) {
			return
		}
		nd := &doc.Nodes[nodeIdx]
		if nd.Mesh >= 0 && nd.Mesh < len(doc.Meshes) {
			gm := &doc.Meshes[nd.Mesh]
			for pi := range gm.Primitives {
				rawPrims = append(rawPrims, &gm.Primitives[pi])
			}
		}
		for _, ch := range nd.Children {
			walk(ch)
		}
	}

	if len(doc.Scenes) > 0 {
		si := doc.Scene
		if si < 0 || si >= len(doc.Scenes) {
			si = 0
		}
		for _, rootIdx := range doc.Scenes[si].Roots {
			walk(rootIdx)
		}
	} else {
		for ni := range doc.Nodes {
			if doc.Nodes[ni].Parent < 0 {
				walk(ni)
			}
		}
	}

	var builtParts []*scenemodel.Part
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			if len(d.Parts[pi].Mesh.Positions) == 0 {
				continue
			}
			builtParts = append(builtParts, &d.Parts[pi])
		}
	}

	if len(rawPrims) != len(builtParts) {
		return
	}
	for i, part := range builtParts {
		rp := rawPrims[i]
		n := len(part.Mesh.Positions)
		if len(rp.Tangents) == n && n > 0 {
			part.Mesh.Tangents = append([]math3d.Vec4(nil), rp.Tangents...)
		} else {
			part.Mesh.Tangents = nil
		}
	}
}

func mcrsCreasePrimitive(
	m *render3d.Mesh,
	att *scenemesh.VertexFetchAttachments,
	opts MeshCreaseOptions,
	rep *MeshCreaseReport,
) {
	n := len(m.Positions)
	if n == 0 {
		return
	}
	if rep != nil {
		rep.VerticesBefore += n
	}

	tc := mcrsTriCount(m)
	if tc == 0 {
		if rep != nil {
			rep.VerticesAfter += n
		}
		return
	}

	// Step 1: Weld coincident positions via exact spatial hash to detect adjacency across pre-split seams.
	weldID := mcrsWeldPositions(m.Positions, mcrsWeldTol)

	// Step 2: Extract triangle corners, face normals, areas, corner angles, and undirected welded edges.
	tris := make([][3]uint32, tc)
	triWelds := make([][3]int, tc)
	faceN := make([][3]float64, tc)
	faceArea := make([]float64, tc)
	cornerAngle := make([][3]float64, tc)
	faceValid := make([]bool, tc)

	edgeTris := make(map[mcrsEdgeKey][]int, tc*3/2)
	edgeOrder := make([]mcrsEdgeKey, 0, tc*3/2)

	for t := range tc {
		i0, i1, i2 := mcrsTriIndices(m, t)
		if int(i0) >= n || int(i1) >= n || int(i2) >= n {
			continue
		}
		tris[t] = [3]uint32{i0, i1, i2}
		w0, w1, w2 := weldID[i0], weldID[i1], weldID[i2]
		triWelds[t] = [3]int{w0, w1, w2}

		p0 := mcrsVec3To64(m.Positions[i0])
		p1 := mcrsVec3To64(m.Positions[i1])
		p2 := mcrsVec3To64(m.Positions[i2])

		e01 := mcrsSub3(p1, p0)
		e02 := mcrsSub3(p2, p0)
		cr := mcrsCross3(e01, e02)
		crLen := mcrsLen3(cr)
		if crLen > mcrsMinLen && mcrsIsFiniteFloat(crLen) {
			inv := 1.0 / crLen
			faceN[t] = [3]float64{cr[0] * inv, cr[1] * inv, cr[2] * inv}
			faceArea[t] = 0.5 * crLen
			faceValid[t] = true

			cornerAngle[t][0] = mcrsCornerAngle(p0, p1, p2)
			cornerAngle[t][1] = mcrsCornerAngle(p1, p2, p0)
			cornerAngle[t][2] = mcrsCornerAngle(p2, p0, p1)
		}

		edges := [3][2]int{{w0, w1}, {w1, w2}, {w2, w0}}
		for _, ep := range edges {
			if ep[0] == ep[1] {
				continue
			}
			ek := mcrsMakeEdgeKey(ep[0], ep[1])
			if _, exists := edgeTris[ek]; !exists {
				edgeOrder = append(edgeOrder, ek)
			}
			edgeTris[ek] = append(edgeTris[ek], t)
		}
	}

	// Step 3: Classify interior edges as smooth or crease and union smooth-adjacent triangle corners.
	dsu := mcrsNewDSU(tc * 3)
	creaseEdges := 0
	smoothEdges := 0

	for _, ek := range edgeOrder {
		inc := edgeTris[ek]
		if len(inc) < 2 {
			continue
		}
		allSmooth := true
		compared := false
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
				compared = true
				deg := mcrsDihedralDeg(faceN[ta], faceN[tb])
				isSmooth := opts.AngleDeg >= 180.0 || deg <= opts.AngleDeg+mcrsAngleEpsDeg
				if isSmooth {
					mcrsUnionEdgeEndpoint(dsu, triWelds, ta, tb, ek.A)
					mcrsUnionEdgeEndpoint(dsu, triWelds, ta, tb, ek.B)
				} else {
					allSmooth = false
				}
			}
		}
		if compared {
			if allSmooth {
				smoothEdges++
			} else {
				creaseEdges++
			}
		}
	}

	// Step 4: Accumulate weighted normals per smoothing group in deterministic triangle/corner order.
	groupSum := make(map[int][3]float64, tc)
	groupUnweighted := make(map[int][3]float64, tc)
	for t := range tc {
		if !faceValid[t] {
			continue
		}
		fn := faceN[t]
		for c := range 3 {
			root := dsu.Find(t*3 + c)
			wt := 1.0
			switch opts.Weight {
			case "area-angle":
				wt = faceArea[t] * cornerAngle[t][c]
			case "area":
				wt = faceArea[t]
			case "uniform":
				wt = 1.0
			}
			s := groupSum[root]
			s[0] += fn[0] * wt
			s[1] += fn[1] * wt
			s[2] += fn[2] * wt
			groupSum[root] = s

			u := groupUnweighted[root]
			u[0] += fn[0]
			u[1] += fn[1]
			u[2] += fn[2]
			groupUnweighted[root] = u
		}
	}

	groupNorm := make(map[int]math3d.Vec3, len(groupSum))
	for root, s := range groupSum {
		if unit, ok := mcrsNormalize3(s); ok {
			groupNorm[root] = math3d.Vec3{
				X: mcrsCleanZero(float32(unit[0])),
				Y: mcrsCleanZero(float32(unit[1])),
				Z: mcrsCleanZero(float32(unit[2])),
			}
		} else if unit, ok := mcrsNormalize3(groupUnweighted[root]); ok {
			groupNorm[root] = math3d.Vec3{
				X: mcrsCleanZero(float32(unit[0])),
				Y: mcrsCleanZero(float32(unit[1])),
				Z: mcrsCleanZero(float32(unit[2])),
			}
		} else {
			groupNorm[root] = math3d.Vec3{Y: 1}
		}
	}

	// Step 5: Emit deduplicated vertices preserving UVs, colors, skinning, tangents, and morph targets.
	hasNormals := len(m.Normals) == n
	hasUVs := len(m.UVs) == n
	hasUV2s := len(m.UV2s) == n
	hasColors := len(m.Colors) == n
	hasLinColors := len(m.LinearColors) == n
	hasTangents := len(m.Tangents) == n
	hasVertColors := att != nil && len(att.VertexColors) == n
	hasSkin := att != nil && att.Skin != nil && len(att.Skin.Joints) == n && len(att.Skin.Weights) == n

	newPos := make([]math3d.Vec3, 0, n)
	newNorm := make([]math3d.Vec3, 0, n)
	var newUV []math3d.Vec2
	if hasUVs {
		newUV = make([]math3d.Vec2, 0, n)
	}
	var newUV2 []math3d.Vec2
	if hasUV2s {
		newUV2 = make([]math3d.Vec2, 0, n)
	}
	var newColors []core.Color
	if hasColors {
		newColors = make([]core.Color, 0, n)
	}
	var newLinColors []math3d.Vec4
	if hasLinColors {
		newLinColors = make([]math3d.Vec4, 0, n)
	}
	var newVertColors []math3d.Vec4
	if hasVertColors {
		newVertColors = make([]math3d.Vec4, 0, n)
	}
	var newTangents []math3d.Vec4
	if hasTangents {
		newTangents = make([]math3d.Vec4, 0, n)
	}
	var newJoints [][4]uint16
	var newWeights []math3d.Vec4
	if hasSkin {
		newJoints = make([][4]uint16, 0, n)
		newWeights = make([]math3d.Vec4, 0, n)
	}
	srcOrig := make([]uint32, 0, n)

	newIndices := make([]uint32, 0, tc*3)
	vertMap := make(map[mcrsVertKey]uint32, n)

	for t := range tc {
		for c := range 3 {
			origV := tris[t][c]
			if int(origV) >= n {
				continue
			}
			root := dsu.Find(t*3 + c)
			key := mcrsVertKey{
				weldID: weldID[origV],
				group:  root,
			}
			if opts.PreserveUVSeams {
				if hasUVs {
					key.hasUV = true
					key.uQ = mcrsQuantize(float64(m.UVs[origV].X))
					key.vQ = mcrsQuantize(float64(m.UVs[origV].Y))
				}
				if hasUV2s {
					key.hasUV2 = true
					key.u2Q = mcrsQuantize(float64(m.UV2s[origV].X))
					key.v2Q = mcrsQuantize(float64(m.UV2s[origV].Y))
				}
			}
			if hasColors {
				key.hasCol = true
				key.col = m.Colors[origV]
			}
			if hasLinColors {
				key.hasLin = true
				lc := m.LinearColors[origV]
				key.linQ = [4]int64{
					mcrsQuantize(float64(lc.X)),
					mcrsQuantize(float64(lc.Y)),
					mcrsQuantize(float64(lc.Z)),
					mcrsQuantize(float64(lc.W)),
				}
			}
			if hasVertColors {
				key.hasVC = true
				vc := att.VertexColors[origV]
				key.vcQ = [4]int64{
					mcrsQuantize(float64(vc.X)),
					mcrsQuantize(float64(vc.Y)),
					mcrsQuantize(float64(vc.Z)),
					mcrsQuantize(float64(vc.W)),
				}
			}
			if hasSkin {
				key.hasSkin = true
				key.joints = att.Skin.Joints[origV]
				sw := att.Skin.Weights[origV]
				key.wtQ = [4]int64{
					mcrsQuantize(float64(sw.X)),
					mcrsQuantize(float64(sw.Y)),
					mcrsQuantize(float64(sw.Z)),
					mcrsQuantize(float64(sw.W)),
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
				if hasNormals {
					if unit, okN := mcrsNormalize3(mcrsVec3To64(m.Normals[origV])); okN {
						nv = math3d.Vec3{
							X: mcrsCleanZero(float32(unit[0])),
							Y: mcrsCleanZero(float32(unit[1])),
							Z: mcrsCleanZero(float32(unit[2])),
						}
					} else {
						nv = math3d.Vec3{Y: 1}
					}
				} else {
					nv = math3d.Vec3{Y: 1}
				}
			}
			newNorm = append(newNorm, nv)

			if hasUVs {
				newUV = append(newUV, m.UVs[origV])
			}
			if hasUV2s {
				newUV2 = append(newUV2, m.UV2s[origV])
			}
			if hasColors {
				newColors = append(newColors, m.Colors[origV])
			}
			if hasLinColors {
				newLinColors = append(newLinColors, m.LinearColors[origV])
			}
			if hasVertColors {
				newVertColors = append(newVertColors, att.VertexColors[origV])
			}
			if hasTangents {
				newTangents = append(newTangents, m.Tangents[origV])
			}
			if hasSkin {
				newJoints = append(newJoints, att.Skin.Joints[origV])
				newWeights = append(newWeights, att.Skin.Weights[origV])
			}
		}
	}

	m.Positions = newPos
	m.Normals = newNorm
	m.Indices = newIndices
	if hasUVs {
		m.UVs = newUV
	}
	if hasUV2s {
		m.UV2s = newUV2
	}
	if hasColors {
		m.Colors = newColors
	}
	if hasLinColors {
		m.LinearColors = newLinColors
	}
	if hasTangents {
		m.Tangents = newTangents
	}

	if att != nil {
		if hasVertColors {
			att.VertexColors = newVertColors
		}
		if hasSkin {
			cp := *att.Skin
			cp.Joints = newJoints
			cp.Weights = newWeights
			att.Skin = &cp
		}
		newN := len(newPos)
		for mi := range att.MorphTargets {
			mt := &att.MorphTargets[mi]
			if len(mt.Positions) == n {
				dst := make([]math3d.Vec3, newN)
				for ni, old := range srcOrig {
					dst[ni] = mt.Positions[old]
				}
				mt.Positions = dst
			}
			if len(mt.Normals) == n {
				dst := make([]math3d.Vec3, newN)
				for ni, old := range srcOrig {
					dst[ni] = mt.Normals[old]
				}
				mt.Normals = dst
			}
		}
	}

	// Step 6: Optionally recompute orthogonalized per-vertex tangents when TANGENT was present.
	if opts.RecomputeTangents && hasTangents {
		mcrsRecomputeTangents(m)
	}

	if rep != nil {
		rep.VerticesAfter += len(m.Positions)
		rep.Triangles += len(m.Indices) / 3
		rep.CreaseEdges += creaseEdges
		rep.SmoothEdges += smoothEdges
	}
}

func mcrsWeldPositions(positions []math3d.Vec3, tol float64) []int {
	n := len(positions)
	weldID := make([]int, n)
	invCell := 1.0 / tol
	tolSq := tol * tol
	grid := make(map[mcrsCellKey][]int, n)
	anchors := make([][3]float64, 0, n)

	for i, p := range positions {
		px, py, pz := float64(p.X), float64(p.Y), float64(p.Z)
		best := -1
		bestDistSq := math.Inf(1)

		if mcrsIsFiniteFloat(px) && mcrsIsFiniteFloat(py) && mcrsIsFiniteFloat(pz) {
			cell := mcrsCellOf(px, py, pz, invCell)
			for dx := int64(-1); dx <= 1; dx++ {
				for dy := int64(-1); dy <= 1; dy++ {
					for dz := int64(-1); dz <= 1; dz++ {
						nb := mcrsCellKey{X: cell.X + dx, Y: cell.Y + dy, Z: cell.Z + dz}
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
		if mcrsIsFiniteFloat(px) && mcrsIsFiniteFloat(py) && mcrsIsFiniteFloat(pz) {
			cell := mcrsCellOf(px, py, pz, invCell)
			grid[cell] = append(grid[cell], wid)
		}
	}
	return weldID
}

func mcrsCellOf(x, y, z, invCell float64) mcrsCellKey {
	return mcrsCellKey{
		X: int64(math.Floor(x * invCell)),
		Y: int64(math.Floor(y * invCell)),
		Z: int64(math.Floor(z * invCell)),
	}
}

func mcrsMakeEdgeKey(a, b int) mcrsEdgeKey {
	if a > b {
		a, b = b, a
	}
	return mcrsEdgeKey{A: a, B: b}
}

func mcrsUnionEdgeEndpoint(dsu *mcrsDSU, triWelds [][3]int, ta, tb, w int) {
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

func mcrsRecomputeTangents(m *render3d.Mesh) {
	if n := len(m.Positions); n > 0 && len(m.Normals) == n && len(m.UVs) == n && GenerateGLTFAwareTangents(m) == nil {
		return
	}
	n := len(m.Positions)
	if n == 0 {
		return
	}
	tc := mcrsTriCount(m)
	tan1 := make([][3]float64, n)
	tan2 := make([][3]float64, n)
	hasUVs := len(m.UVs) == n

	if hasUVs && tc > 0 {
		for t := range tc {
			i0, i1, i2 := mcrsTriIndices(m, t)
			if int(i0) >= n || int(i1) >= n || int(i2) >= n {
				continue
			}
			p0 := mcrsVec3To64(m.Positions[i0])
			p1 := mcrsVec3To64(m.Positions[i1])
			p2 := mcrsVec3To64(m.Positions[i2])

			uv0 := m.UVs[i0]
			uv1 := m.UVs[i1]
			uv2 := m.UVs[i2]

			du1 := float64(uv1.X) - float64(uv0.X)
			dv1 := float64(uv1.Y) - float64(uv0.Y)
			du2 := float64(uv2.X) - float64(uv0.X)
			dv2 := float64(uv2.Y) - float64(uv0.Y)

			det := du1*dv2 - du2*dv1
			if math.Abs(det) <= mcrsMinLen || !mcrsIsFiniteFloat(det) {
				continue
			}
			invDet := 1.0 / det
			e1 := mcrsSub3(p1, p0)
			e2 := mcrsSub3(p2, p0)

			sdir := [3]float64{
				(dv2*e1[0] - dv1*e2[0]) * invDet,
				(dv2*e1[1] - dv1*e2[1]) * invDet,
				(dv2*e1[2] - dv1*e2[2]) * invDet,
			}
			tdir := [3]float64{
				(du1*e2[0] - du2*e1[0]) * invDet,
				(du1*e2[1] - du2*e1[1]) * invDet,
				(du1*e2[2] - du2*e1[2]) * invDet,
			}

			a0 := mcrsCornerAngle(p0, p1, p2)
			a1 := mcrsCornerAngle(p1, p2, p0)
			a2 := mcrsCornerAngle(p2, p0, p1)

			verts := [3]uint32{i0, i1, i2}
			angles := [3]float64{a0, a1, a2}
			for k := range 3 {
				vi := verts[k]
				w := angles[k]
				tan1[vi][0] += sdir[0] * w
				tan1[vi][1] += sdir[1] * w
				tan1[vi][2] += sdir[2] * w
				tan2[vi][0] += tdir[0] * w
				tan2[vi][1] += tdir[1] * w
				tan2[vi][2] += tdir[2] * w
			}
		}
	}

	out := make([]math3d.Vec4, n)
	for i := range n {
		nv, okN := mcrsNormalize3(mcrsVec3To64(m.Normals[i]))
		if !okN {
			nv = [3]float64{0, 1, 0}
		}
		t1 := tan1[i]
		ndott := mcrsDot3(nv, t1)
		ortho := [3]float64{
			t1[0] - nv[0]*ndott,
			t1[1] - nv[1]*ndott,
			t1[2] - nv[2]*ndott,
		}
		tUnit, okT := mcrsNormalize3(ortho)
		w := float32(1.0)
		if !okT {
			tUnit = mcrsFallbackTangent(nv)
		} else {
			if mcrsDot3(mcrsCross3(nv, tUnit), tan2[i]) < 0 {
				w = -1.0
			}
		}
		out[i] = math3d.Vec4{
			X: mcrsCleanZero(float32(tUnit[0])),
			Y: mcrsCleanZero(float32(tUnit[1])),
			Z: mcrsCleanZero(float32(tUnit[2])),
			W: w,
		}
	}
	m.Tangents = out
}

func mcrsFallbackTangent(n [3]float64) [3]float64 {
	var ref [3]float64
	if math.Abs(n[0]) < 0.9 {
		ref = [3]float64{1, 0, 0}
	} else {
		ref = [3]float64{0, 1, 0}
	}
	d := mcrsDot3(n, ref)
	proj := [3]float64{
		ref[0] - n[0]*d,
		ref[1] - n[1]*d,
		ref[2] - n[2]*d,
	}
	if unit, ok := mcrsNormalize3(proj); ok {
		return unit
	}
	return [3]float64{1, 0, 0}
}

func mcrsCornerAngle(a, b, c [3]float64) float64 {
	u, okU := mcrsNormalize3(mcrsSub3(b, a))
	v, okV := mcrsNormalize3(mcrsSub3(c, a))
	if !okU || !okV {
		return 0
	}
	d := mcrsDot3(u, v)
	if d > 1 {
		d = 1
	} else if d < -1 {
		d = -1
	}
	return math.Acos(d)
}

func mcrsDihedralDeg(n1, n2 [3]float64) float64 {
	d := mcrsDot3(n1, n2)
	if d > 1 {
		d = 1
	} else if d < -1 {
		d = -1
	}
	return math.Acos(d) * (180.0 / math.Pi)
}

func mcrsQuantize(v float64) int64 {
	if !mcrsIsFiniteFloat(v) {
		return 0
	}
	return int64(math.Round(v * mcrsQuantScale))
}

func mcrsTriCount(m *render3d.Mesh) int {
	if len(m.Indices) > 0 {
		return len(m.Indices) / 3
	}
	return len(m.Positions) / 3
}

func mcrsTriIndices(m *render3d.Mesh, tri int) (uint32, uint32, uint32) {
	base := tri * 3
	if len(m.Indices) >= base+3 {
		return m.Indices[base], m.Indices[base+1], m.Indices[base+2]
	}
	return uint32(base), uint32(base + 1), uint32(base + 2)
}

func mcrsUnionAABB(a, b math3d.AABB) math3d.AABB {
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

func mcrsVec3To64(v math3d.Vec3) [3]float64 {
	return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
}

func mcrsSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mcrsCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mcrsDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mcrsLen3(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func mcrsNormalize3(v [3]float64) ([3]float64, bool) {
	l := mcrsLen3(v)
	if l <= mcrsMinLen || !mcrsIsFiniteFloat(l) {
		return [3]float64{}, false
	}
	inv := 1.0 / l
	return [3]float64{v[0] * inv, v[1] * inv, v[2] * inv}, true
}

func mcrsIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mcrsCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mcrsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshcrease-*.tmp")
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
