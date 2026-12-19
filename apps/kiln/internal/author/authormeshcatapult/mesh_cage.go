package authormeshcatapult

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mcagDefaultPush         = 0.02
	mcagDefaultMargin       = 0.005
	mcagDefaultSmoothPasses = 2
	mcagMaxSmoothPasses     = 16
	mcagDefaultSearchFrac   = 0.25
	mcagWeldScale           = 1e5
	mcagEps                 = 1e-12
	mcagEncloseEps          = 1e-5
	mcagBVHLeafMax          = 4
)

// MeshCageOptions configures BuildMeshCageBuilt and BuildMeshCageGLB.
type MeshCageOptions struct {
	// Push is the base outward extrusion distance along welded smooth normals
	// (>= 0, default 0.02). When Relative is true, Push is multiplied by the
	// low-poly bounding box diagonal.
	Push float64
	// Relative scales Push by the low-poly mesh bounding box diagonal (default false).
	Relative bool
	// HighPath is an optional path to a high-poly source GLB used for automatic
	// envelope fitting so high-poly protrusions stay enclosed inside the cage.
	HighPath string
	// SearchRadius is the neighborhood radius for high-poly envelope fitting
	// (>= 0; default 0 uses 0.25 * bboxDiag).
	SearchRadius float64
	// Margin is the extra clearance added beyond the maximum outward high-poly
	// projection during envelope auto-fitting (>= 0, default 0.005).
	Margin float64
	// MaxPush optionally caps the per-vertex push distance in metres (>= 0;
	// default 0 means unlimited).
	MaxPush float64
	// SmoothPasses is the number of Laplacian smoothing passes applied to the
	// per-vertex push scalar (in [0, 16], default 2).
	SmoothPasses int
	// RecomputeNormals updates cage vertex normals (and refreshes tangents when
	// present) to match the extruded cage surface (default true).
	RecomputeNormals bool
}

// DefaultMeshCageOptions returns the default baking cage generation options.
func DefaultMeshCageOptions() MeshCageOptions {
	return MeshCageOptions{
		Push:             mcagDefaultPush,
		Relative:         false,
		HighPath:         "",
		SearchRadius:     0,
		Margin:           mcagDefaultMargin,
		MaxPush:          0,
		SmoothPasses:     mcagDefaultSmoothPasses,
		RecomputeNormals: true,
	}
}

// MeshCageReport summarizes a BuildMeshCageBuilt or BuildMeshCageGLB run.
type MeshCageReport struct {
	Input             string  `json:"input,omitempty"`
	Output            string  `json:"output,omitempty"`
	HighPath          string  `json:"highPath,omitempty"`
	Vertices          int     `json:"vertices"`
	Triangles         int     `json:"triangles"`
	TopologyPreserved bool    `json:"topologyPreserved"`
	UsedHighPoly      bool    `json:"usedHighPoly"`
	MinPush           float64 `json:"minPush"`
	MaxPush           float64 `json:"maxPush"`
	AvgPush           float64 `json:"avgPush"`
	EnclosedHighVerts int     `json:"enclosedHighVerts"`
	TotalHighVerts    int     `json:"totalHighVerts"`
}

func mcagNormalizeOptions(o *MeshCageOptions) error {
	if !mcagIsFiniteFloat(o.Push) || o.Push < 0 {
		return fmt.Errorf("meshcage: push must be finite and >= 0, got %v", o.Push)
	}
	if !mcagIsFiniteFloat(o.SearchRadius) || o.SearchRadius < 0 {
		return fmt.Errorf("meshcage: search-radius must be finite and >= 0, got %v", o.SearchRadius)
	}
	if !mcagIsFiniteFloat(o.Margin) || o.Margin < 0 {
		return fmt.Errorf("meshcage: margin must be finite and >= 0, got %v", o.Margin)
	}
	if !mcagIsFiniteFloat(o.MaxPush) || o.MaxPush < 0 {
		return fmt.Errorf("meshcage: max-push must be finite and >= 0, got %v", o.MaxPush)
	}
	if o.SmoothPasses < 0 || o.SmoothPasses > mcagMaxSmoothPasses {
		return fmt.Errorf("meshcage: smooth-passes must be in [0, %d], got %d", mcagMaxSmoothPasses, o.SmoothPasses)
	}
	o.HighPath = strings.TrimSpace(o.HighPath)
	return nil
}

type mcagPosKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type mcagCellKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type mcagPartRef struct {
	mesh        *render3d.Mesh
	wm          math3d.Mat4
	invM3       math3d.Mat3
	normalM3    math3d.Mat3
	isIdentity  bool
	isLOD       bool
	spatialIDs  []int
	worldPos    [][3]float64
	needTangent bool
}

// BuildMeshCageBuilt extrudes all visible drawable parts in low in place along
// welded angle-weighted smooth normals to form a topology-preserving baking
// projection cage. When high is non-nil, per-vertex push distances are
// automatically expanded to enclose nearby high-poly protrusions.
func BuildMeshCageBuilt(low *scenemodel.Built, high *scenemodel.Built, opts MeshCageOptions) (MeshCageReport, error) {
	if low == nil {
		return MeshCageReport{}, errors.New("meshcage: nil low-poly scene")
	}
	if err := mcagNormalizeOptions(&opts); err != nil {
		return MeshCageReport{}, err
	}

	rep := MeshCageReport{
		TopologyPreserved: true,
		UsedHighPoly:      high != nil,
	}

	refs := mcagCollectParts(low)
	if len(refs) == 0 {
		if high != nil {
			highVerts := mcagCollectHighVerts(high)
			rep.TotalHighVerts = len(highVerts)
		}
		return rep, nil
	}

	// Pass 1: compute world positions, weld coincident vertices (1e-5), and compute low-poly AABB.
	keyToSpatial := make(map[mcagPosKey]int)
	var canonicalPos [][3]float64
	var lowMin, lowMax [3]float64
	hasBounds := false
	primarySpatial := make([]bool, 0)

	for ri := range refs {
		ref := &refs[ri]
		m := ref.mesh
		n := len(m.Positions)
		ref.spatialIDs = make([]int, n)
		ref.worldPos = make([][3]float64, n)

		for i, pos := range m.Positions {
			wp := pos
			if !ref.isIdentity {
				wp = ref.wm.TransformPoint(pos)
			}
			w := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
			ref.worldPos[i] = w

			key := mcagQuantizePos(w[0], w[1], w[2])
			sid, ok := keyToSpatial[key]
			if !ok {
				sid = len(canonicalPos)
				keyToSpatial[key] = sid
				canonicalPos = append(canonicalPos, [3]float64{
					float64(key.X) / mcagWeldScale,
					float64(key.Y) / mcagWeldScale,
					float64(key.Z) / mcagWeldScale,
				})
				primarySpatial = append(primarySpatial, false)
			}
			ref.spatialIDs[i] = sid

			if !ref.isLOD {
				primarySpatial[sid] = true
				if mcagIsFiniteVec3(wp) {
					mcagIncludeBounds(w, &lowMin, &lowMax, &hasBounds)
				}
			}
		}

		if !ref.isLOD {
			rep.Vertices += n
			rep.Triangles += len(mcagExtractTriangles(m))
		}
	}

	numSpatial := len(canonicalPos)
	bboxDiag := 0.0
	if hasBounds {
		dx := lowMax[0] - lowMin[0]
		dy := lowMax[1] - lowMin[1]
		dz := lowMax[2] - lowMin[2]
		bboxDiag = math.Sqrt(dx*dx + dy*dy + dz*dz)
	}

	basePush := opts.Push
	if opts.Relative {
		basePush = opts.Push * bboxDiag
	}
	if opts.MaxPush > 0 && basePush > opts.MaxPush {
		basePush = opts.MaxPush
	}

	// Pass 2: compute angle-weighted welded smooth normals and welded edge adjacency.
	weldedNormals, adj := mcagComputeWeldedNormalsAndAdj(refs, numSpatial)

	// Pass 3: initialize per-welded-vertex push scalar and optionally auto-fit to high-poly envelope.
	pushVals := make([]float64, numSpatial)
	for sid := range numSpatial {
		pushVals[sid] = basePush
	}

	var highVerts [][3]float64
	if high != nil {
		highVerts = mcagCollectHighVerts(high)
		rep.TotalHighVerts = len(highVerts)

		if len(highVerts) > 0 {
			searchR := opts.SearchRadius
			if searchR <= 0 {
				searchR = mcagDefaultSearchFrac * bboxDiag
				if searchR <= mcagEps {
					searchR = 1.0
				}
			}
			searchR2 := searchR * searchR
			cellSize := math.Max(searchR, 1e-3)
			grid := mcagBuildPointGrid(highVerts, cellSize)

			for sid := range numSpatial {
				p := canonicalPos[sid]
				n := weldedNormals[sid]
				cx := int64(math.Floor(p[0] / cellSize))
				cy := int64(math.Floor(p[1] / cellSize))
				cz := int64(math.Floor(p[2] / cellSize))

				maxProj := 0.0
				found := false
				for dx := int64(-1); dx <= 1; dx++ {
					for dy := int64(-1); dy <= 1; dy++ {
						for dz := int64(-1); dz <= 1; dz++ {
							idxs := grid[mcagCellKey{X: cx + dx, Y: cy + dy, Z: cz + dz}]
							for _, hi := range idxs {
								hp := highVerts[hi]
								vx := hp[0] - p[0]
								vy := hp[1] - p[1]
								vz := hp[2] - p[2]
								if vx*vx+vy*vy+vz*vz > searchR2 {
									continue
								}
								proj := vx*n[0] + vy*n[1] + vz*n[2]
								if proj > 0 && (!found || proj > maxProj) {
									maxProj = proj
									found = true
								}
							}
						}
					}
				}

				if found {
					needed := maxProj + opts.Margin
					if needed > pushVals[sid] {
						pushVals[sid] = needed
					}
				}
				if opts.MaxPush > 0 && pushVals[sid] > opts.MaxPush {
					pushVals[sid] = opts.MaxPush
				}
			}
		}
	}

	// Pass 4: Laplacian smoothing of per-vertex push scalar so the cage stays smooth without spikes.
	if opts.SmoothPasses > 0 && numSpatial > 0 {
		next := make([]float64, numSpatial)
		for range opts.SmoothPasses {
			for sid := range numSpatial {
				nbrs := adj[sid]
				if len(nbrs) == 0 {
					next[sid] = pushVals[sid]
					continue
				}
				sum := 0.0
				for _, nid := range nbrs {
					sum += pushVals[nid]
				}
				avg := sum / float64(len(nbrs))
				v := 0.5*pushVals[sid] + 0.5*avg
				if opts.MaxPush > 0 && v > opts.MaxPush {
					v = opts.MaxPush
				}
				next[sid] = v
			}
			pushVals, next = next, pushVals
		}
	}

	// Pass 5: apply welded extrusion in place, preserving vertex count, indices, and UVs.
	for ri := range refs {
		ref := &refs[ri]
		m := ref.mesh

		for i, sid := range ref.spatialIDs {
			d := pushVals[sid]
			if d != 0 {
				n := weldedNormals[sid]
				dx, dy, dz := n[0]*d, n[1]*d, n[2]*d
				var dlx, dly, dlz float64
				if ref.isIdentity {
					dlx, dly, dlz = dx, dy, dz
				} else {
					dl := ref.invM3.MulVec3(math3d.Vec3{
						X: float32(dx),
						Y: float32(dy),
						Z: float32(dz),
					})
					dlx, dly, dlz = float64(dl.X), float64(dl.Y), float64(dl.Z)
				}
				orig := m.Positions[i]
				m.Positions[i] = math3d.Vec3{
					X: mcagCleanZero32(float32(float64(orig.X) + dlx)),
					Y: mcagCleanZero32(float32(float64(orig.Y) + dly)),
					Z: mcagCleanZero32(float32(float64(orig.Z) + dlz)),
				}
			}
		}

		if opts.RecomputeNormals {
			mcagRecalcSmoothNormals(m)
			if ref.needTangent {
				mcagRefreshTangents(m)
			}
		}
	}

	// Pass 6: summarize push statistics over primary welded positions.
	minP := math.Inf(1)
	maxP := math.Inf(-1)
	sumP := 0.0
	cntP := 0
	for sid := range numSpatial {
		if !primarySpatial[sid] {
			continue
		}
		p := pushVals[sid]
		if p < minP {
			minP = p
		}
		if p > maxP {
			maxP = p
		}
		sumP += p
		cntP++
	}
	if cntP > 0 {
		rep.MinPush = mcagCleanZero64(minP)
		rep.MaxPush = mcagCleanZero64(maxP)
		rep.AvgPush = mcagCleanZero64(sumP / float64(cntP))
	}

	// Pass 7: evaluate how many high-poly vertices are enclosed by the extruded cage.
	if len(highVerts) > 0 {
		cageTris := mcagCollectWorldTriangles(refs)
		if len(cageTris) > 0 {
			bvh := mcagBuildBVH(cageTris)
			enclosed := 0
			for _, hp := range highVerts {
				if mcagIsPointEnclosed(bvh, hp) {
					enclosed++
				}
			}
			rep.EnclosedHighVerts = enclosed
		}
	}

	return rep, nil
}

// BuildMeshCageGLB loads lowPath (and optionally opts.HighPath), generates a
// topology-preserving smooth-normal baking cage, and writes the resulting GLB
// atomically to outPath.
func BuildMeshCageGLB(lowPath, outPath string, opts MeshCageOptions) (MeshCageReport, error) {
	if strings.TrimSpace(lowPath) == "" {
		return MeshCageReport{}, errors.New("meshcage: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshCageReport{}, errors.New("meshcage: output path is required")
	}
	if err := mcagNormalizeOptions(&opts); err != nil {
		return MeshCageReport{}, err
	}

	lowBuilt, modelAnims, err := mcagLoadGLB(lowPath)
	if err != nil {
		return MeshCageReport{}, err
	}

	var highBuilt *scenemodel.Built
	if opts.HighPath != "" {
		hb, _, err := mcagLoadGLB(opts.HighPath)
		if err != nil {
			return MeshCageReport{}, fmt.Errorf("meshcage: load high-poly %s: %w", opts.HighPath, err)
		}
		highBuilt = hb
	}

	rep, err := BuildMeshCageBuilt(lowBuilt, highBuilt, opts)
	if err != nil {
		return MeshCageReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(lowBuilt, modelAnims)
	if err != nil {
		return MeshCageReport{}, fmt.Errorf("meshcage: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshCageReport{}, fmt.Errorf("meshcage: mkdir: %w", err)
	}
	if err := mcagWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshCageReport{}, fmt.Errorf("meshcage: write %s: %w", outPath, err)
	}

	rep.Input = lowPath
	rep.Output = outPath
	rep.HighPath = opts.HighPath
	return rep, nil
}

func mcagLoadGLB(path string) (*scenemodel.Built, []scenemodel.GLBAnimation, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, nil, fmt.Errorf("meshcage: resolve %s: %w", path, err)
	}
	if _, err := os.Stat(absPath); err != nil {
		return nil, nil, fmt.Errorf("meshcage: %w", err)
	}
	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absPath)), filepath.Base(absPath), scenecore2.ImportOptions{})
	if err != nil {
		return nil, nil, fmt.Errorf("meshcage: load %s: %w", path, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return nil, nil, fmt.Errorf("meshcage: load %s: %s", path, d.Message)
			}
		}
		return nil, nil, fmt.Errorf("meshcage: load %s: empty scene", path)
	}
	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}
	return sc.Built, modelAnims, nil
}

// --- Scene collection, welded normals, adjacency, and geometry helpers ---

func mcagNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func mcagCollectParts(b *scenemodel.Built) []mcagPartRef {
	ident := math3d.Mat4Identity()
	refs := make([]mcagPartRef, 0)
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil && !mcagNodeVisible(d.Node) {
			continue
		}
		wm := ident
		isIdent := true
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
			isIdent = wm == ident
		}
		m3 := wm.Mat3()
		invM3 := math3d.Mat3Identity()
		normalM3 := math3d.Mat3Identity()
		if !isIdent {
			if inv, ok := m3.Inverse(); ok {
				invM3 = inv
				normalM3 = inv.Transpose()
			} else {
				normalM3 = m3
			}
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			needTan := len(p.Mesh.Tangents) == len(p.Mesh.Positions) && len(p.Mesh.Tangents) > 0
			refs = append(refs, mcagPartRef{
				mesh:        &p.Mesh,
				wm:          wm,
				invM3:       invM3,
				normalM3:    normalM3,
				isIdentity:  isIdent,
				isLOD:       false,
				needTangent: needTan,
			})
			for li := range p.LODs {
				lod := &p.LODs[li]
				if len(lod.Mesh.Positions) == 0 {
					continue
				}
				lodNeedTan := len(lod.Mesh.Tangents) == len(lod.Mesh.Positions) && len(lod.Mesh.Tangents) > 0
				refs = append(refs, mcagPartRef{
					mesh:        &lod.Mesh,
					wm:          wm,
					invM3:       invM3,
					normalM3:    normalM3,
					isIdentity:  isIdent,
					isLOD:       true,
					needTangent: lodNeedTan,
				})
			}
		}
	}
	return refs
}

func mcagCollectHighVerts(b *scenemodel.Built) [][3]float64 {
	ident := math3d.Mat4Identity()
	var verts [][3]float64
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil && !mcagNodeVisible(d.Node) {
			continue
		}
		wm := ident
		isIdent := true
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
			isIdent = wm == ident
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			for _, pos := range p.Mesh.Positions {
				wp := pos
				if !isIdent {
					wp = wm.TransformPoint(pos)
				}
				if mcagIsFiniteVec3(wp) {
					verts = append(verts, [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)})
				}
			}
		}
	}
	return verts
}

func mcagBuildPointGrid(pts [][3]float64, cellSize float64) map[mcagCellKey][]int {
	grid := make(map[mcagCellKey][]int, len(pts))
	for i, p := range pts {
		k := mcagCellKey{
			X: int64(math.Floor(p[0] / cellSize)),
			Y: int64(math.Floor(p[1] / cellSize)),
			Z: int64(math.Floor(p[2] / cellSize)),
		}
		grid[k] = append(grid[k], i)
	}
	return grid
}

func mcagQuantizePos(x, y, z float64) mcagPosKey {
	return mcagPosKey{
		X: int64(math.Round(x * mcagWeldScale)),
		Y: int64(math.Round(y * mcagWeldScale)),
		Z: int64(math.Round(z * mcagWeldScale)),
	}
}

func mcagExtractTriangles(m *render3d.Mesh) [][3]int {
	n := len(m.Positions)
	if len(m.Indices) >= 3 {
		tris := make([][3]int, 0, len(m.Indices)/3)
		for i := 0; i+2 < len(m.Indices); i += 3 {
			i0, i1, i2 := int(m.Indices[i]), int(m.Indices[i+1]), int(m.Indices[i+2])
			if i0 >= 0 && i0 < n && i1 >= 0 && i1 < n && i2 >= 0 && i2 < n {
				tris = append(tris, [3]int{i0, i1, i2})
			}
		}
		return tris
	}
	tris := make([][3]int, 0, n/3)
	for i := 0; i+2 < n; i += 3 {
		tris = append(tris, [3]int{i, i + 1, i + 2})
	}
	return tris
}

func mcagTriangleNormalArea(p0, p1, p2 [3]float64) ([3]float64, float64) {
	e1x, e1y, e1z := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	e2x, e2y, e2z := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	cx := e1y*e2z - e1z*e2y
	cy := e1z*e2x - e1x*e2z
	cz := e1x*e2y - e1y*e2x
	l := math.Sqrt(cx*cx + cy*cy + cz*cz)
	if l <= mcagEps || !mcagIsFiniteFloat(l) {
		return [3]float64{}, 0
	}
	return [3]float64{cx / l, cy / l, cz / l}, 0.5 * l
}

func mcagCornerAngle(a, b, c [3]float64) float64 {
	ux, uy, uz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	vx, vy, vz := c[0]-a[0], c[1]-a[1], c[2]-a[2]
	lu := math.Sqrt(ux*ux + uy*uy + uz*uz)
	lv := math.Sqrt(vx*vx + vy*vy + vz*vz)
	if lu <= mcagEps || lv <= mcagEps {
		return 0
	}
	dot := (ux*vx + uy*vy + uz*vz) / (lu * lv)
	if dot < -1 {
		dot = -1
	} else if dot > 1 {
		dot = 1
	}
	return math.Acos(dot)
}

func mcagComputeWeldedNormalsAndAdj(refs []mcagPartRef, numSpatial int) ([][3]float64, [][]int) {
	acc := make([][3]float64, numSpatial)
	fallback := make([][3]float64, numSpatial)
	hasFallback := make([]bool, numSpatial)
	adjSets := make([]map[int]struct{}, numSpatial)

	addEdge := func(a, b int) {
		if a == b {
			return
		}
		if adjSets[a] == nil {
			adjSets[a] = make(map[int]struct{})
		}
		adjSets[a][b] = struct{}{}
		if adjSets[b] == nil {
			adjSets[b] = make(map[int]struct{})
		}
		adjSets[b][a] = struct{}{}
	}

	for ri := range refs {
		ref := &refs[ri]
		if ref.isLOD {
			continue
		}
		tris := mcagExtractTriangles(ref.mesh)
		for _, tri := range tris {
			s0, s1, s2 := ref.spatialIDs[tri[0]], ref.spatialIDs[tri[1]], ref.spatialIDs[tri[2]]
			addEdge(s0, s1)
			addEdge(s1, s2)
			addEdge(s2, s0)

			p0 := ref.worldPos[tri[0]]
			p1 := ref.worldPos[tri[1]]
			p2 := ref.worldPos[tri[2]]
			fn, area := mcagTriangleNormalArea(p0, p1, p2)
			if area <= 0 {
				continue
			}
			angles := [3]float64{
				mcagCornerAngle(p0, p1, p2),
				mcagCornerAngle(p1, p2, p0),
				mcagCornerAngle(p2, p0, p1),
			}
			sids := [3]int{s0, s1, s2}
			for c := range 3 {
				sid := sids[c]
				w := angles[c]
				if w <= 1e-18 {
					w = area
				}
				acc[sid][0] += fn[0] * w
				acc[sid][1] += fn[1] * w
				acc[sid][2] += fn[2] * w
				if !hasFallback[sid] {
					fallback[sid] = fn
					hasFallback[sid] = true
				}
			}
		}
	}

	// Fallback to existing vertex normals for vertices without non-degenerate primary triangles.
	for ri := range refs {
		ref := &refs[ri]
		m := ref.mesh
		if len(m.Normals) != len(m.Positions) {
			continue
		}
		for i, nrm := range m.Normals {
			sid := ref.spatialIDs[i]
			if hasFallback[sid] {
				continue
			}
			wn := nrm
			if !ref.isIdentity {
				wn = ref.normalM3.MulVec3(nrm)
			}
			nx, ny, nz := float64(wn.X), float64(wn.Y), float64(wn.Z)
			if l := math.Sqrt(nx*nx + ny*ny + nz*nz); l > mcagEps {
				fallback[sid] = [3]float64{nx / l, ny / l, nz / l}
				hasFallback[sid] = true
			}
		}
	}

	normals := make([][3]float64, numSpatial)
	adj := make([][]int, numSpatial)
	for sid := range numSpatial {
		a := acc[sid]
		if l := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2]); l > mcagEps {
			normals[sid] = [3]float64{a[0] / l, a[1] / l, a[2] / l}
		} else if hasFallback[sid] {
			normals[sid] = fallback[sid]
		} else {
			normals[sid] = [3]float64{0, 1, 0}
		}

		if len(adjSets[sid]) > 0 {
			nbrs := make([]int, 0, len(adjSets[sid]))
			for nid := range adjSets[sid] {
				nbrs = append(nbrs, nid)
			}
			sort.Ints(nbrs)
			adj[sid] = nbrs
		}
	}

	return normals, adj
}

func mcagRecalcSmoothNormals(m *render3d.Mesh) {
	tris := mcagExtractTriangles(m)
	n := len(m.Positions)
	if n == 0 || len(tris) == 0 {
		return
	}

	vertToSpatial := make([]int, n)
	keyToSpatial := make(map[mcagPosKey]int, n)
	nextSpatial := 0
	for i, p := range m.Positions {
		key := mcagQuantizePos(float64(p.X), float64(p.Y), float64(p.Z))
		if sid, ok := keyToSpatial[key]; ok {
			vertToSpatial[i] = sid
		} else {
			keyToSpatial[key] = nextSpatial
			vertToSpatial[i] = nextSpatial
			nextSpatial++
		}
	}

	acc := make([][3]float64, nextSpatial)
	fallback := make([][3]float64, nextSpatial)
	hasFallback := make([]bool, nextSpatial)

	for _, tri := range tris {
		p0 := [3]float64{float64(m.Positions[tri[0]].X), float64(m.Positions[tri[0]].Y), float64(m.Positions[tri[0]].Z)}
		p1 := [3]float64{float64(m.Positions[tri[1]].X), float64(m.Positions[tri[1]].Y), float64(m.Positions[tri[1]].Z)}
		p2 := [3]float64{float64(m.Positions[tri[2]].X), float64(m.Positions[tri[2]].Y), float64(m.Positions[tri[2]].Z)}
		fn, area := mcagTriangleNormalArea(p0, p1, p2)
		if area <= 0 {
			continue
		}
		angles := [3]float64{
			mcagCornerAngle(p0, p1, p2),
			mcagCornerAngle(p1, p2, p0),
			mcagCornerAngle(p2, p0, p1),
		}
		for c := range 3 {
			s := vertToSpatial[tri[c]]
			w := angles[c]
			if w <= 1e-18 {
				w = area
			}
			acc[s][0] += fn[0] * w
			acc[s][1] += fn[1] * w
			acc[s][2] += fn[2] * w
			if !hasFallback[s] {
				fallback[s] = fn
				hasFallback[s] = true
			}
		}
	}

	groupNorm := make([]math3d.Vec3, nextSpatial)
	for s := range nextSpatial {
		sx, sy, sz := acc[s][0], acc[s][1], acc[s][2]
		if l := math.Sqrt(sx*sx + sy*sy + sz*sz); l > mcagEps {
			groupNorm[s] = math3d.Vec3{
				X: mcagCleanZero32(float32(sx / l)),
				Y: mcagCleanZero32(float32(sy / l)),
				Z: mcagCleanZero32(float32(sz / l)),
			}
		} else if hasFallback[s] {
			fn := fallback[s]
			groupNorm[s] = math3d.Vec3{
				X: mcagCleanZero32(float32(fn[0])),
				Y: mcagCleanZero32(float32(fn[1])),
				Z: mcagCleanZero32(float32(fn[2])),
			}
		} else {
			groupNorm[s] = math3d.Vec3{Y: 1}
		}
	}

	outNorm := make([]math3d.Vec3, n)
	for i := range n {
		outNorm[i] = groupNorm[vertToSpatial[i]]
	}
	m.Normals = outNorm
}

func mcagRefreshTangents(m *render3d.Mesh) {
	n := len(m.Positions)
	if len(m.UVs) == n && len(m.Normals) == n {
		if err := authorcore.GenerateGLTFAwareTangents(m); err == nil && len(m.Tangents) == n {
			return
		}
	}
}

// --- BVH nearest-triangle enclosure check ---

type mcagTri struct {
	p0, p1, p2 [3]float64
	normal     [3]float64
	bMin, bMax [3]float64
	centroid   [3]float64
}

type mcagBVHNode struct {
	bMin, bMax  [3]float64
	left, right int
	start, cnt  int
}

type mcagBVH struct {
	tris  []mcagTri
	nodes []mcagBVHNode
}

func mcagCollectWorldTriangles(refs []mcagPartRef) []mcagTri {
	var tris []mcagTri
	for ri := range refs {
		ref := &refs[ri]
		if ref.isLOD {
			continue
		}
		m := ref.mesh
		raw := mcagExtractTriangles(m)
		for _, t := range raw {
			var p [3][3]float64
			for c := range 3 {
				wp := m.Positions[t[c]]
				if !ref.isIdentity {
					wp = ref.wm.TransformPoint(wp)
				}
				p[c] = [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
			}
			fn, area := mcagTriangleNormalArea(p[0], p[1], p[2])
			if area <= 0 {
				continue
			}
			bMin := [3]float64{
				min(p[0][0], min(p[1][0], p[2][0])),
				min(p[0][1], min(p[1][1], p[2][1])),
				min(p[0][2], min(p[1][2], p[2][2])),
			}
			bMax := [3]float64{
				max(p[0][0], max(p[1][0], p[2][0])),
				max(p[0][1], max(p[1][1], p[2][1])),
				max(p[0][2], max(p[1][2], p[2][2])),
			}
			cent := [3]float64{
				(p[0][0] + p[1][0] + p[2][0]) / 3.0,
				(p[0][1] + p[1][1] + p[2][1]) / 3.0,
				(p[0][2] + p[1][2] + p[2][2]) / 3.0,
			}
			tris = append(tris, mcagTri{
				p0: p[0], p1: p[1], p2: p[2],
				normal:   fn,
				bMin:     bMin,
				bMax:     bMax,
				centroid: cent,
			})
		}
	}
	return tris
}

func mcagBuildBVH(tris []mcagTri) *mcagBVH {
	b := &mcagBVH{
		tris:  tris,
		nodes: make([]mcagBVHNode, 0, len(tris)*2),
	}
	b.BuildNode(0, len(tris))
	return b
}

func (b *mcagBVH) BuildNode(start, cnt int) int {
	idx := len(b.nodes)
	b.nodes = append(b.nodes, mcagBVHNode{left: -1, right: -1, start: start, cnt: cnt})

	bMin := b.tris[start].bMin
	bMax := b.tris[start].bMax
	for i := start + 1; i < start+cnt; i++ {
		t := &b.tris[i]
		for a := range 3 {
			if t.bMin[a] < bMin[a] {
				bMin[a] = t.bMin[a]
			}
			if t.bMax[a] > bMax[a] {
				bMax[a] = t.bMax[a]
			}
		}
	}
	b.nodes[idx].bMin = bMin
	b.nodes[idx].bMax = bMax

	if cnt <= mcagBVHLeafMax {
		return idx
	}

	axis := 0
	ext0 := bMax[0] - bMin[0]
	ext1 := bMax[1] - bMin[1]
	ext2 := bMax[2] - bMin[2]
	if ext1 > ext0 {
		axis = 1
		ext0 = ext1
	}
	if ext2 > ext0 {
		axis = 2
	}

	slice := b.tris[start : start+cnt]
	sort.Slice(slice, func(i, j int) bool {
		return slice[i].centroid[axis] < slice[j].centroid[axis]
	})

	mid := cnt / 2
	left := b.BuildNode(start, mid)
	right := b.BuildNode(start+mid, cnt-mid)
	b.nodes[idx].left = left
	b.nodes[idx].right = right
	b.nodes[idx].cnt = 0
	return idx
}

func mcagPointAABBMinDist2(p, bMin, bMax [3]float64) float64 {
	d2 := 0.0
	for a := range 3 {
		if p[a] < bMin[a] {
			d := bMin[a] - p[a]
			d2 += d * d
		} else if p[a] > bMax[a] {
			d := p[a] - bMax[a]
			d2 += d * d
		}
	}
	return d2
}

func mcagClosestPointOnTri(p, a, b, c [3]float64) [3]float64 {
	ab := [3]float64{b[0] - a[0], b[1] - a[1], b[2] - a[2]}
	ac := [3]float64{c[0] - a[0], c[1] - a[1], c[2] - a[2]}
	ap := [3]float64{p[0] - a[0], p[1] - a[1], p[2] - a[2]}

	d1 := ab[0]*ap[0] + ab[1]*ap[1] + ab[2]*ap[2]
	d2 := ac[0]*ap[0] + ac[1]*ap[1] + ac[2]*ap[2]
	if d1 <= 0 && d2 <= 0 {
		return a
	}

	bp := [3]float64{p[0] - b[0], p[1] - b[1], p[2] - b[2]}
	d3 := ab[0]*bp[0] + ab[1]*bp[1] + ab[2]*bp[2]
	d4 := ac[0]*bp[0] + ac[1]*bp[1] + ac[2]*bp[2]
	if d3 >= 0 && d4 <= d3 {
		return b
	}

	vc := d1*d4 - d3*d2
	if vc <= 0 && d1 >= 0 && d3 <= 0 {
		v := d1 / (d1 - d3)
		return [3]float64{a[0] + v*ab[0], a[1] + v*ab[1], a[2] + v*ab[2]}
	}

	cp := [3]float64{p[0] - c[0], p[1] - c[1], p[2] - c[2]}
	d5 := ab[0]*cp[0] + ab[1]*cp[1] + ab[2]*cp[2]
	d6 := ac[0]*cp[0] + ac[1]*cp[1] + ac[2]*cp[2]
	if d6 >= 0 && d5 <= d6 {
		return c
	}

	vb := d5*d2 - d1*d6
	if vb <= 0 && d2 >= 0 && d6 <= 0 {
		w := d2 / (d2 - d6)
		return [3]float64{a[0] + w*ac[0], a[1] + w*ac[1], a[2] + w*ac[2]}
	}

	va := d3*d6 - d5*d4
	if va <= 0 && (d4-d3) >= 0 && (d5-d6) >= 0 {
		w := (d4 - d3) / ((d4 - d3) + (d5 - d6))
		return [3]float64{b[0] + w*(c[0]-b[0]), b[1] + w*(c[1]-b[1]), b[2] + w*(c[2]-b[2])}
	}

	denom := 1.0 / (va + vb + vc)
	v := vb * denom
	w := vc * denom
	return [3]float64{
		a[0] + ab[0]*v + ac[0]*w,
		a[1] + ab[1]*v + ac[1]*w,
		a[2] + ab[2]*v + ac[2]*w,
	}
}

func mcagIsPointEnclosed(bvh *mcagBVH, p [3]float64) bool {
	if len(bvh.nodes) == 0 {
		return false
	}
	bestDist2 := math.Inf(1)
	var bestCP [3]float64
	var bestNormSum [3]float64
	found := false

	const tieEps = 1e-9

	var stack [64]int
	sp := 1
	stack[0] = 0

	for sp > 0 {
		sp--
		n := &bvh.nodes[stack[sp]]
		if mcagPointAABBMinDist2(p, n.bMin, n.bMax) > bestDist2+tieEps {
			continue
		}
		if n.cnt > 0 {
			for i := n.start; i < n.start+n.cnt; i++ {
				t := &bvh.tris[i]
				cp := mcagClosestPointOnTri(p, t.p0, t.p1, t.p2)
				dx, dy, dz := p[0]-cp[0], p[1]-cp[1], p[2]-cp[2]
				d2 := dx*dx + dy*dy + dz*dz
				if !found || d2 < bestDist2-tieEps {
					bestDist2 = d2
					bestCP = cp
					bestNormSum = t.normal
					found = true
				} else if math.Abs(d2-bestDist2) <= tieEps {
					bestNormSum[0] += t.normal[0]
					bestNormSum[1] += t.normal[1]
					bestNormSum[2] += t.normal[2]
				}
			}
			continue
		}
		dL := mcagPointAABBMinDist2(p, bvh.nodes[n.left].bMin, bvh.nodes[n.left].bMax)
		dR := mcagPointAABBMinDist2(p, bvh.nodes[n.right].bMin, bvh.nodes[n.right].bMax)
		if dL < dR {
			if dR <= bestDist2+tieEps && sp < len(stack) {
				stack[sp] = n.right
				sp++
			}
			if dL <= bestDist2+tieEps && sp < len(stack) {
				stack[sp] = n.left
				sp++
			}
		} else {
			if dL <= bestDist2+tieEps && sp < len(stack) {
				stack[sp] = n.left
				sp++
			}
			if dR <= bestDist2+tieEps && sp < len(stack) {
				stack[sp] = n.right
				sp++
			}
		}
	}

	if !found {
		return false
	}
	l := math.Sqrt(bestNormSum[0]*bestNormSum[0] + bestNormSum[1]*bestNormSum[1] + bestNormSum[2]*bestNormSum[2])
	if l <= mcagEps {
		return false
	}
	nx, ny, nz := bestNormSum[0]/l, bestNormSum[1]/l, bestNormSum[2]/l
	signed := (p[0]-bestCP[0])*nx + (p[1]-bestCP[1])*ny + (p[2]-bestCP[2])*nz
	return signed <= mcagEncloseEps
}

// --- Scalar and file helpers ---

func mcagIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mcagIsFiniteVec3(v math3d.Vec3) bool {
	return mcagIsFiniteFloat(float64(v.X)) &&
		mcagIsFiniteFloat(float64(v.Y)) &&
		mcagIsFiniteFloat(float64(v.Z))
}

func mcagCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mcagCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mcagIncludeBounds(p [3]float64, bMin, bMax *[3]float64, hasBounds *bool) {
	if !*hasBounds {
		*bMin = p
		*bMax = p
		*hasBounds = true
		return
	}
	bMin[0] = min(bMin[0], p[0])
	bMin[1] = min(bMin[1], p[1])
	bMin[2] = min(bMin[2], p[2])
	bMax[0] = max(bMax[0], p[0])
	bMax[1] = max(bMax[1], p[1])
	bMax[2] = max(bMax[2], p[2])
}

func mcagWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshcage-*.tmp")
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
