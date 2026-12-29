package authormeshshrinkwrap

import (
	"container/heap"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mshdwDefaultRatio        = 0.5
	mshdwDefaultMinTris      = 4
	mshdwDefaultWeldEpsilon  = 1e-4
	mshdwDefaultBias         = 0.0
	mshdwMinBias             = -0.5
	mshdwMaxBias             = 0.5
	mshdwDefaultMaterialName = "shadow_proxy"

	mshdwEps            = 1e-12
	mshdwAreaEpsSq      = 1e-18
	mshdwBoundaryWeight = 100.0
	mshdwMinNormalDot   = 0.1
)

// MeshShadowOptions configures BuildMeshShadowBuilt and BuildMeshShadowGLB.
type MeshShadowOptions struct {
	// Ratio is the target fraction of welded triangles to retain in (0, 1] (default 0.5).
	// When Ratio < 1.0 (or TargetTris > 0), QEM decimation is applied.
	Ratio float64
	// TargetTris is an optional explicit target triangle count (>= 0).
	// When > 0, it overrides Ratio.
	TargetTris int
	// MinTris is the lower bound on output triangles during decimation (>= 1, default 4).
	MinTris int
	// WeldEpsilon is the spatial vertex welding radius in meters (>= 0, default 1e-4).
	// Vertices within WeldEpsilon are welded regardless of UV or normal seams.
	WeldEpsilon float64
	// Bias pushes vertices inward along welded smooth normals in [-0.5, 0.5] (default 0).
	// Positive values shrink the shadow proxy slightly inward to prevent self-shadow acne.
	Bias float64
	// MinPartTris drops loose connected detail parts with fewer than MinPartTris triangles (>= 0, default 0).
	MinPartTris int
	// MaterialName is the single matte material and node name for the shadow proxy (default "shadow_proxy").
	MaterialName string
}

// DefaultMeshShadowOptions returns the default GPU shadow-caster proxy options.
func DefaultMeshShadowOptions() MeshShadowOptions {
	return MeshShadowOptions{
		Ratio:        mshdwDefaultRatio,
		TargetTris:   0,
		MinTris:      mshdwDefaultMinTris,
		WeldEpsilon:  mshdwDefaultWeldEpsilon,
		Bias:         mshdwDefaultBias,
		MinPartTris:  0,
		MaterialName: mshdwDefaultMaterialName,
	}
}

// MeshShadowReport summarizes a BuildMeshShadowBuilt or BuildMeshShadowGLB run.
type MeshShadowReport struct {
	Input                string  `json:"input,omitempty"`
	Output               string  `json:"output,omitempty"`
	InputSubmeshes       int     `json:"inputSubmeshes"`
	OutputSubmeshes      int     `json:"outputSubmeshes"`
	InputVertices        int     `json:"inputVertices"`
	OutputVertices       int     `json:"outputVertices"`
	InputTriangles       int     `json:"inputTriangles"`
	OutputTriangles      int     `json:"outputTriangles"`
	VertexReductionPct   float64 `json:"vertexReductionPct"`
	TriangleReductionPct float64 `json:"triangleReductionPct"`
	DroppedParts         int     `json:"droppedParts"`
	Ratio                float64 `json:"ratio"`
	Bias                 float64 `json:"bias"`
	InputBytes           int     `json:"inputBytes,omitempty"`
	OutputBytes          int     `json:"outputBytes,omitempty"`
}

func mshdwValidateOptions(o *MeshShadowOptions) error {
	if !mshdwIsFinite(o.Ratio) || o.Ratio <= 0 || o.Ratio > 1.0 {
		return fmt.Errorf("meshshadow: ratio must be in (0, 1], got %v", o.Ratio)
	}
	if o.TargetTris < 0 {
		return fmt.Errorf("meshshadow: target-tris must be >= 0, got %d", o.TargetTris)
	}
	if o.MinTris < 1 {
		return fmt.Errorf("meshshadow: min-tris must be >= 1, got %d", o.MinTris)
	}
	if !mshdwIsFinite(o.WeldEpsilon) || o.WeldEpsilon < 0 {
		return fmt.Errorf("meshshadow: weld must be finite and >= 0, got %v", o.WeldEpsilon)
	}
	if !mshdwIsFinite(o.Bias) || o.Bias < mshdwMinBias || o.Bias > mshdwMaxBias {
		return fmt.Errorf("meshshadow: bias must be in [%g, %g], got %v", mshdwMinBias, mshdwMaxBias, o.Bias)
	}
	if o.MinPartTris < 0 {
		return fmt.Errorf("meshshadow: min-part-tris must be >= 0, got %d", o.MinPartTris)
	}
	o.MaterialName = strings.TrimSpace(o.MaterialName)
	if o.MaterialName == "" {
		o.MaterialName = mshdwDefaultMaterialName
	}
	return nil
}

// BuildMeshShadowBuilt combines all visible submeshes in b into a single shadow-caster
// proxy mesh, strips shading attributes (UVs, UV2s, tangents, vertex colors, extra materials),
// aggressively welds spatially coincident seam vertices, optionally drops tiny loose detail parts,
// applies optional QEM triangle decimation, and optionally shrinks inward along smooth normals.
func BuildMeshShadowBuilt(b *scenemodel.Built, opts MeshShadowOptions) (MeshShadowReport, error) {
	if b == nil {
		return MeshShadowReport{}, errors.New("meshshadow: nil built scene")
	}
	if err := mshdwValidateOptions(&opts); err != nil {
		return MeshShadowReport{}, err
	}

	positions, tris, inSubmeshes, inVerts, inTris := mshdwExtractMergedGeometry(b)
	if len(positions) == 0 || len(tris) == 0 {
		return MeshShadowReport{}, errors.New("meshshadow: input mesh has no triangles")
	}

	// Step 1: Aggressive spatial welding across all UV/normal seams, plus cleanup.
	positions, tris = mshdwWeldAndClean(positions, tris, opts.WeldEpsilon)
	if len(positions) == 0 || len(tris) == 0 {
		return MeshShadowReport{}, errors.New("meshshadow: no valid triangles remain after welding")
	}

	// Step 2: Optional filtering of tiny loose detail parts.
	droppedParts := 0
	if opts.MinPartTris > 0 {
		positions, tris, droppedParts = mshdwDropSmallParts(positions, tris, opts.MinPartTris)
		if len(positions) == 0 || len(tris) == 0 {
			return MeshShadowReport{}, errors.New("meshshadow: no triangles remain after dropping small parts")
		}
	}

	// Step 3: Optional QEM triangle decimation.
	targetTris := len(tris)
	if opts.TargetTris > 0 {
		targetTris = opts.TargetTris
	} else if opts.Ratio < 1.0 {
		targetTris = int(math.Round(float64(len(tris)) * opts.Ratio))
	}
	if targetTris < opts.MinTris {
		targetTris = opts.MinTris
	}
	if targetTris < len(tris) {
		positions, tris = mshdwDecimateQEM(positions, tris, targetTris, opts.MinTris)
		positions, tris = mshdwCleanAndCompact(positions, tris)
		if len(positions) == 0 || len(tris) == 0 {
			return MeshShadowReport{}, errors.New("meshshadow: no triangles remain after decimation")
		}
	}

	// Step 4: Compute welded smooth normals and apply optional inward normal bias.
	normals := mshdwComputeSmoothNormals(positions, tris)
	if opts.Bias != 0 {
		for i := range positions {
			positions[i][0] -= normals[i][0] * opts.Bias
			positions[i][1] -= normals[i][1] * opts.Bias
			positions[i][2] -= normals[i][2] * opts.Bias
		}
		normals = mshdwComputeSmoothNormals(positions, tris)
	}

	// Step 5: Assemble single-submesh, single-material shadow-caster geometry.
	outPositions := make([]math3d.Vec3, len(positions))
	outNormals := make([]math3d.Vec3, len(normals))
	for i := range positions {
		outPositions[i] = math3d.Vec3{
			X: float32(positions[i][0]),
			Y: float32(positions[i][1]),
			Z: float32(positions[i][2]),
		}
		outNormals[i] = math3d.Vec3{
			X: float32(normals[i][0]),
			Y: float32(normals[i][1]),
			Z: float32(normals[i][2]),
		}
	}
	outIndices := make([]uint32, 0, len(tris)*3)
	for _, t := range tris {
		outIndices = append(outIndices, uint32(t[0]), uint32(t[1]), uint32(t[2]))
	}

	mat := scenemodel.Material{
		Name:      opts.MaterialName,
		BaseColor: math3d.Vec4{X: 0.25, Y: 0.25, Z: 0.25, W: 1.0},
		Roughness: 1.0,
		Metallic:  0.0,
	}
	part := scenemodel.Part{
		Mesh: render3d.Mesh{
			Positions: outPositions,
			Normals:   outNormals,
			Indices:   outIndices,
		},
		MeshID:     0,
		MaterialID: 0,
		Material:   mat,
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode(opts.MaterialName)
	if err := root.AddChild(node); err != nil {
		return MeshShadowReport{}, fmt.Errorf("meshshadow: build scene graph: %w", err)
	}
	b.Layers = map[string]*scene3d.Node{"main": root}
	b.Objects = map[string]*scene3d.Node{opts.MaterialName: node}
	b.Drawables = []*scenemodel.Drawable{{
		Node:   node,
		Object: opts.MaterialName,
		Parts:  []scenemodel.Part{part},
	}}
	b.Skins = nil
	b.Cameras = nil
	b.Meshes = 1
	b.Materials = 1

	outVerts := len(outPositions)
	outTris := len(tris)
	vertRed := 0.0
	if inVerts > 0 {
		vertRed = float64(inVerts-outVerts) * 100.0 / float64(inVerts)
	}
	triRed := 0.0
	if inTris > 0 {
		triRed = float64(inTris-outTris) * 100.0 / float64(inTris)
	}

	return MeshShadowReport{
		InputSubmeshes:       inSubmeshes,
		OutputSubmeshes:      1,
		InputVertices:        inVerts,
		OutputVertices:       outVerts,
		InputTriangles:       inTris,
		OutputTriangles:      outTris,
		VertexReductionPct:   mshdwCleanZero(vertRed),
		TriangleReductionPct: mshdwCleanZero(triRed),
		DroppedParts:         droppedParts,
		Ratio:                opts.Ratio,
		Bias:                 mshdwCleanZero(opts.Bias),
	}, nil
}

// BuildMeshShadowGLB loads inPath, generates the shadow-caster proxy mesh,
// and writes the resulting GLB atomically to outPath.
func BuildMeshShadowGLB(inPath, outPath string, opts MeshShadowOptions) (MeshShadowReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshShadowReport{}, errors.New("meshshadow: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshShadowReport{}, errors.New("meshshadow: output path is required")
	}
	if err := mshdwValidateOptions(&opts); err != nil {
		return MeshShadowReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshShadowReport{}, fmt.Errorf("meshshadow: resolve %s: %w", inPath, err)
	}
	st, err := os.Stat(absIn)
	if err != nil {
		return MeshShadowReport{}, fmt.Errorf("meshshadow: %w", err)
	}
	inputBytes := int(st.Size())

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshShadowReport{}, fmt.Errorf("meshshadow: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshShadowReport{}, fmt.Errorf("meshshadow: load %s: %s", inPath, d.Message)
			}
		}
		return MeshShadowReport{}, fmt.Errorf("meshshadow: load %s: empty scene", inPath)
	}

	rep, err := BuildMeshShadowBuilt(sc.Built, opts)
	if err != nil {
		return MeshShadowReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, nil)
	if err != nil {
		return MeshShadowReport{}, fmt.Errorf("meshshadow: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshShadowReport{}, fmt.Errorf("meshshadow: mkdir: %w", err)
	}
	if err := mshdwWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshShadowReport{}, fmt.Errorf("meshshadow: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	rep.InputBytes = inputBytes
	rep.OutputBytes = len(glbBytes)
	return rep, nil
}

// --- Geometry extraction ---

func mshdwExtractMergedGeometry(b *scenemodel.Built) ([][3]float64, [][3]int, int, int, int) {
	ident := math3d.Mat4Identity()
	var positions [][3]float64
	var tris [][3]int
	inSubmeshes := 0
	inVerts := 0
	inTris := 0

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil && !mshdwNodeVisible(d.Node) {
			continue
		}
		wm := ident
		isIdent := true
		flipWinding := false
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
			isIdent = wm == ident
			if !isIdent {
				flipWinding = mshdwMat4Upper3x3Det(wm) < 0
			}
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			n := len(p.Mesh.Positions)
			if n == 0 {
				continue
			}
			inSubmeshes++
			inVerts += n
			base := len(positions)
			for _, pos := range p.Mesh.Positions {
				if !isIdent {
					pos = wm.TransformPoint(pos)
				}
				positions = append(positions, [3]float64{float64(pos.X), float64(pos.Y), float64(pos.Z)})
			}
			if len(p.Mesh.Indices) >= 3 {
				for i := 0; i+2 < len(p.Mesh.Indices); i += 3 {
					a := int(p.Mesh.Indices[i])
					c1 := int(p.Mesh.Indices[i+1])
					c2 := int(p.Mesh.Indices[i+2])
					if a < 0 || a >= n || c1 < 0 || c1 >= n || c2 < 0 || c2 >= n {
						continue
					}
					inTris++
					if flipWinding {
						tris = append(tris, [3]int{base + a, base + c2, base + c1})
					} else {
						tris = append(tris, [3]int{base + a, base + c1, base + c2})
					}
				}
			} else {
				for i := 0; i+2 < n; i += 3 {
					inTris++
					if flipWinding {
						tris = append(tris, [3]int{base + i, base + i + 2, base + i + 1})
					} else {
						tris = append(tris, [3]int{base + i, base + i + 1, base + i + 2})
					}
				}
			}
		}
	}
	return positions, tris, inSubmeshes, inVerts, inTris
}

func mshdwNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func mshdwMat4Upper3x3Det(m math3d.Mat4) float64 {
	o := m.TransformPoint(math3d.Vec3{X: 0, Y: 0, Z: 0})
	ex := m.TransformPoint(math3d.Vec3{X: 1, Y: 0, Z: 0})
	ey := m.TransformPoint(math3d.Vec3{X: 0, Y: 1, Z: 0})
	ez := m.TransformPoint(math3d.Vec3{X: 0, Y: 0, Z: 1})
	ax := [3]float64{float64(ex.X - o.X), float64(ex.Y - o.Y), float64(ex.Z - o.Z)}
	ay := [3]float64{float64(ey.X - o.X), float64(ey.Y - o.Y), float64(ey.Z - o.Z)}
	az := [3]float64{float64(ez.X - o.X), float64(ez.Y - o.Y), float64(ez.Z - o.Z)}
	return mshdwDot(ax, mshdwCross(ay, az))
}

// --- Spatial welding & cleanup ---

type mshdwCellKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type mshdwExactKey struct {
	x, y, z uint64
}

type mshdwTriKey struct {
	a, b, c int
}

func mshdwWeldAndClean(positions [][3]float64, tris [][3]int, eps float64) ([][3]float64, [][3]int) {
	n := len(positions)
	remap := make([]int, n)
	var welded [][3]float64

	if eps == 0 {
		exactMap := make(map[mshdwExactKey]int, n)
		for i, p := range positions {
			if !mshdwIsFiniteVec3(p) {
				remap[i] = -1
				continue
			}
			k := mshdwExactKey{
				x: math.Float64bits(mshdwCleanZero(p[0])),
				y: math.Float64bits(mshdwCleanZero(p[1])),
				z: math.Float64bits(mshdwCleanZero(p[2])),
			}
			if idx, ok := exactMap[k]; ok {
				remap[i] = idx
			} else {
				idx = len(welded)
				exactMap[k] = idx
				welded = append(welded, p)
				remap[i] = idx
			}
		}
	} else {
		epsSq := eps * eps
		invCell := 1.0 / eps
		grid := make(map[mshdwCellKey][]int, n)
		for i, p := range positions {
			if !mshdwIsFiniteVec3(p) {
				remap[i] = -1
				continue
			}
			cx := int64(math.Floor(p[0] * invCell))
			cy := int64(math.Floor(p[1] * invCell))
			cz := int64(math.Floor(p[2] * invCell))

			bestIdx := -1
			for dx := int64(-1); dx <= 1; dx++ {
				for dy := int64(-1); dy <= 1; dy++ {
					for dz := int64(-1); dz <= 1; dz++ {
						bucket := grid[mshdwCellKey{cx + dx, cy + dy, cz + dz}]
						for _, cand := range bucket {
							if bestIdx >= 0 && cand >= bestIdx {
								continue
							}
							q := welded[cand]
							ddx := p[0] - q[0]
							ddy := p[1] - q[1]
							ddz := p[2] - q[2]
							if ddx*ddx+ddy*ddy+ddz*ddz <= epsSq {
								bestIdx = cand
							}
						}
					}
				}
			}

			if bestIdx >= 0 {
				remap[i] = bestIdx
			} else {
				idx := len(welded)
				welded = append(welded, p)
				ck := mshdwCellKey{cx, cy, cz}
				grid[ck] = append(grid[ck], idx)
				remap[i] = idx
			}
		}
	}

	remappedTris := make([][3]int, 0, len(tris))
	for _, t := range tris {
		a, b, c := remap[t[0]], remap[t[1]], remap[t[2]]
		if a < 0 || b < 0 || c < 0 {
			continue
		}
		remappedTris = append(remappedTris, [3]int{a, b, c})
	}
	return mshdwCleanAndCompact(welded, remappedTris)
}

func mshdwCleanAndCompact(positions [][3]float64, tris [][3]int) ([][3]float64, [][3]int) {
	seen := make(map[mshdwTriKey]struct{}, len(tris))
	kept := make([][3]int, 0, len(tris))

	for _, t := range tris {
		a, b, c := t[0], t[1], t[2]
		if a == b || b == c || c == a {
			continue
		}
		if mshdwTriCrossLenSq(positions[a], positions[b], positions[c]) <= mshdwAreaEpsSq {
			continue
		}
		tk := mshdwSortedTriKey(a, b, c)
		if _, dup := seen[tk]; dup {
			continue
		}
		seen[tk] = struct{}{}
		kept = append(kept, t)
	}

	used := make([]int, len(positions))
	for i := range used {
		used[i] = -1
	}
	outPos := make([][3]float64, 0, len(positions))
	for i := range kept {
		for k := range 3 {
			v := kept[i][k]
			if used[v] < 0 {
				used[v] = len(outPos)
				outPos = append(outPos, positions[v])
			}
			kept[i][k] = used[v]
		}
	}
	return outPos, kept
}

func mshdwSortedTriKey(a, b, c int) mshdwTriKey {
	if a > b {
		a, b = b, a
	}
	if b > c {
		b, c = c, b
	}
	if a > b {
		a, b = b, a
	}
	return mshdwTriKey{a: a, b: b, c: c}
}

// --- Loose small part dropping ---

func mshdwDropSmallParts(positions [][3]float64, tris [][3]int, minPartTris int) ([][3]float64, [][3]int, int) {
	n := len(positions)
	parent := make([]int, n)
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	union := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra != rb {
			if ra < rb {
				parent[rb] = ra
			} else {
				parent[ra] = rb
			}
		}
	}

	for _, t := range tris {
		union(t[0], t[1])
		union(t[1], t[2])
	}

	compCount := make(map[int]int)
	for _, t := range tris {
		compCount[find(t[0])]++
	}

	// Deterministic component ordering; ensure at least the largest component survives.
	type compInfo struct {
		root  int
		count int
	}
	comps := make([]compInfo, 0, len(compCount))
	for r, c := range compCount {
		comps = append(comps, compInfo{root: r, count: c})
	}
	sort.Slice(comps, func(i, j int) bool {
		if comps[i].count != comps[j].count {
			return comps[i].count > comps[j].count
		}
		return comps[i].root < comps[j].root
	})

	keepComp := make(map[int]bool, len(comps))
	dropped := 0
	for i, ci := range comps {
		if ci.count >= minPartTris || i == 0 {
			keepComp[ci.root] = true
		} else {
			dropped++
		}
	}
	if dropped == 0 {
		return positions, tris, 0
	}

	kept := make([][3]int, 0, len(tris))
	for _, t := range tris {
		if keepComp[find(t[0])] {
			kept = append(kept, t)
		}
	}
	outPos, outTris := mshdwCleanAndCompact(positions, kept)
	return outPos, outTris, dropped
}

// --- Position-only QEM decimation ---

// mshdwQuadric stores a symmetric 4x4 Garland-Heckbert quadric matrix in upper-triangular order:
// [a00, a01, a02, a03, a11, a12, a13, a22, a23, a33].
type mshdwQuadric [10]float64

func mshdwPlaneQuadric(a, b, c, d, w float64) mshdwQuadric {
	return mshdwQuadric{
		w * a * a, w * a * b, w * a * c, w * a * d,
		w * b * b, w * b * c, w * b * d,
		w * c * c, w * c * d,
		w * d * d,
	}
}

func (q *mshdwQuadric) Add(o mshdwQuadric) {
	for i := range 10 {
		q[i] += o[i]
	}
}

func mshdwAddQuadrics(a, b mshdwQuadric) mshdwQuadric {
	var out mshdwQuadric
	for i := range 10 {
		out[i] = a[i] + b[i]
	}
	return out
}

func (q mshdwQuadric) Eval(p [3]float64) float64 {
	x, y, z := p[0], p[1], p[2]
	val := q[0]*x*x + 2*q[1]*x*y + 2*q[2]*x*z + 2*q[3]*x +
		q[4]*y*y + 2*q[5]*y*z + 2*q[6]*y +
		q[7]*z*z + 2*q[8]*z +
		q[9]
	if val < 0 {
		return 0
	}
	return val
}

func (q mshdwQuadric) Solve() ([3]float64, bool) {
	a00, a01, a02 := q[0], q[1], q[2]
	a11, a12 := q[4], q[5]
	a22 := q[7]

	c00 := a11*a22 - a12*a12
	c01 := -(a01*a22 - a12*a02)
	c02 := a01*a12 - a11*a02
	det := a00*c00 + a01*c01 + a02*c02
	if math.Abs(det) <= mshdwEps {
		return [3]float64{}, false
	}

	c11 := a00*a22 - a02*a02
	c12 := -(a00*a12 - a01*a02)
	c22 := a00*a11 - a01*a01

	b0, b1, b2 := -q[3], -q[6], -q[8]
	invDet := 1.0 / det
	px := (c00*b0 + c01*b1 + c02*b2) * invDet
	py := (c01*b0 + c11*b1 + c12*b2) * invDet
	pz := (c02*b0 + c12*b1 + c22*b2) * invDet
	if !mshdwIsFinite(px) || !mshdwIsFinite(py) || !mshdwIsFinite(pz) {
		return [3]float64{}, false
	}
	return [3]float64{px, py, pz}, true
}

type mshdwEdge struct {
	A, B int `json:"-" yaml:"-" xml:"-"`
}

type mshdwCollapse struct {
	v0, v1     int
	rev0, rev1 int
	err        float64
	pos        [3]float64
}

type mshdwHeap []mshdwCollapse

func (h mshdwHeap) Len() int { return len(h) }

func (h mshdwHeap) Less(i, j int) bool {
	if h[i].err != h[j].err {
		return h[i].err < h[j].err
	}
	if h[i].v0 != h[j].v0 {
		return h[i].v0 < h[j].v0
	}
	return h[i].v1 < h[j].v1
}

func (h mshdwHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i] }

func (h *mshdwHeap) Push(x any) { *h = append(*h, x.(mshdwCollapse)) }

func (h *mshdwHeap) Pop() any {
	old := *h
	n := len(old)
	item := old[n-1]
	*h = old[:n-1]
	return item
}

type mshdwQEMTri struct {
	v     [3]int
	alive bool
}

func mshdwDecimateQEM(positions [][3]float64, tris [][3]int, targetTris, minTris int) ([][3]float64, [][3]int) {
	nv := len(positions)
	nt := len(tris)
	if nt <= targetTris || nt <= minTris {
		return positions, tris
	}

	pos := make([][3]float64, nv)
	copy(pos, positions)
	aliveVert := make([]bool, nv)
	for i := range aliveVert {
		aliveVert[i] = true
	}
	rev := make([]int, nv)
	quadrics := make([]mshdwQuadric, nv)
	vertTris := make([][]int, nv)

	qtris := make([]mshdwQEMTri, nt)
	edgeTriCount := make(map[mshdwEdge]int, nt*2)
	edgeTriSample := make(map[mshdwEdge]int, nt*2)

	for ti, t := range tris {
		qtris[ti] = mshdwQEMTri{v: t, alive: true}
		p0, p1, p2 := pos[t[0]], pos[t[1]], pos[t[2]]
		n, area := mshdwTriNormalAndArea(p0, p1, p2)
		if area > 0 {
			d := -(n[0]*p0[0] + n[1]*p0[1] + n[2]*p0[2])
			pq := mshdwPlaneQuadric(n[0], n[1], n[2], d, area)
			quadrics[t[0]].Add(pq)
			quadrics[t[1]].Add(pq)
			quadrics[t[2]].Add(pq)
		}
		for k := range 3 {
			v := t[k]
			vertTris[v] = append(vertTris[v], ti)
			u := t[(k+1)%3]
			e := mshdwOrderedEdge(v, u)
			edgeTriCount[e]++
			edgeTriSample[e] = ti
		}
	}

	// Add perpendicular boundary-wall quadrics for open boundary edges.
	edges := make([]mshdwEdge, 0, len(edgeTriCount))
	for e := range edgeTriCount {
		edges = append(edges, e)
	}
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].A != edges[j].A {
			return edges[i].A < edges[j].A
		}
		return edges[i].B < edges[j].B
	})

	for _, e := range edges {
		if edgeTriCount[e] != 1 {
			continue
		}
		ti := edgeTriSample[e]
		t := qtris[ti].v
		tn, _ := mshdwTriNormalAndArea(pos[t[0]], pos[t[1]], pos[t[2]])
		ed := mshdwSub(pos[e.B], pos[e.A])
		wallN := mshdwNormalize(mshdwCross(ed, tn))
		if wallN != ([3]float64{}) {
			el := mshdwLen(ed)
			d := -(wallN[0]*pos[e.A][0] + wallN[1]*pos[e.A][1] + wallN[2]*pos[e.A][2])
			wq := mshdwPlaneQuadric(wallN[0], wallN[1], wallN[2], d, mshdwBoundaryWeight*el)
			quadrics[e.A].Add(wq)
			quadrics[e.B].Add(wq)
		}
	}

	evalEdge := func(v0, v1 int) mshdwCollapse {
		if v0 > v1 {
			v0, v1 = v1, v0
		}
		q := mshdwAddQuadrics(quadrics[v0], quadrics[v1])
		p0, p1 := pos[v0], pos[v1]
		mid := [3]float64{0.5 * (p0[0] + p1[0]), 0.5 * (p0[1] + p1[1]), 0.5 * (p0[2] + p1[2])}

		bestPos := p0
		bestErr := q.Eval(p0)
		if e1 := q.Eval(p1); e1 < bestErr {
			bestErr = e1
			bestPos = p1
		}
		if em := q.Eval(mid); em < bestErr {
			bestErr = em
			bestPos = mid
		}
		if sp, ok := q.Solve(); ok {
			// Guard against wildly extrapolated solutions on near-singular quadrics.
			edgeLen := mshdwLen(mshdwSub(p1, p0))
			if mshdwLen(mshdwSub(sp, mid)) <= 2.0*edgeLen+1e-6 {
				if es := q.Eval(sp); es < bestErr {
					bestErr = es
					bestPos = sp
				}
			}
		}
		return mshdwCollapse{
			v0:   v0,
			v1:   v1,
			rev0: rev[v0],
			rev1: rev[v1],
			err:  bestErr,
			pos:  bestPos,
		}
	}

	h := make(mshdwHeap, 0, len(edges))
	for _, e := range edges {
		h = append(h, evalEdge(e.A, e.B))
	}
	heap.Init(&h)

	aliveTris := nt

	for h.Len() > 0 && aliveTris > targetTris && aliveTris > minTris {
		c := heap.Pop(&h).(mshdwCollapse)
		if !aliveVert[c.v0] || !aliveVert[c.v1] {
			continue
		}
		if rev[c.v0] != c.rev0 || rev[c.v1] != c.rev1 {
			continue
		}

		// Count how many triangles will be removed and check for normal inversions.
		removed := 0
		invert := false
		seenTri := make(map[int]struct{}, len(vertTris[c.v0])+len(vertTris[c.v1]))
		for _, list := range [][]int{vertTris[c.v0], vertTris[c.v1]} {
			for _, ti := range list {
				if !qtris[ti].alive {
					continue
				}
				if _, ok := seenTri[ti]; ok {
					continue
				}
				seenTri[ti] = struct{}{}
				tv := qtris[ti].v
				has0 := tv[0] == c.v0 || tv[1] == c.v0 || tv[2] == c.v0
				has1 := tv[0] == c.v1 || tv[1] == c.v1 || tv[2] == c.v1
				if has0 && has1 {
					removed++
					continue
				}
				oldN, oldArea := mshdwTriNormalAndArea(pos[tv[0]], pos[tv[1]], pos[tv[2]])
				if oldArea <= 0 {
					continue
				}
				np := [3][3]float64{pos[tv[0]], pos[tv[1]], pos[tv[2]]}
				for k := range 3 {
					if tv[k] == c.v0 || tv[k] == c.v1 {
						np[k] = c.pos
					}
				}
				newN, newArea := mshdwTriNormalAndArea(np[0], np[1], np[2])
				if newArea <= 0 || mshdwDot(oldN, newN) < mshdwMinNormalDot {
					invert = true
					break
				}
			}
			if invert {
				break
			}
		}
		if invert || removed == 0 || aliveTris-removed < minTris {
			continue
		}

		// Execute collapse v1 -> v0.
		aliveVert[c.v1] = false
		pos[c.v0] = c.pos
		quadrics[c.v0].Add(quadrics[c.v1])
		rev[c.v0]++
		rev[c.v1]++

		newIncident := make([]int, 0, len(seenTri))
		neighbors := make(map[int]struct{})
		for _, list := range [][]int{vertTris[c.v0], vertTris[c.v1]} {
			for _, ti := range list {
				if !qtris[ti].alive {
					continue
				}
				tv := qtris[ti].v
				has0 := tv[0] == c.v0 || tv[1] == c.v0 || tv[2] == c.v0
				has1 := tv[0] == c.v1 || tv[1] == c.v1 || tv[2] == c.v1
				if has0 && has1 {
					qtris[ti].alive = false
					aliveTris--
					continue
				}
				for k := range 3 {
					if tv[k] == c.v1 {
						tv[k] = c.v0
					}
				}
				qtris[ti].v = tv
				newIncident = append(newIncident, ti)
				for k := range 3 {
					if tv[k] != c.v0 && aliveVert[tv[k]] {
						neighbors[tv[k]] = struct{}{}
					}
				}
			}
		}
		vertTris[c.v0] = newIncident
		vertTris[c.v1] = nil

		// Push updated incident edges in deterministic neighbor order.
		nbrList := make([]int, 0, len(neighbors))
		for nb := range neighbors {
			nbrList = append(nbrList, nb)
		}
		sort.Ints(nbrList)
		for _, nb := range nbrList {
			heap.Push(&h, evalEdge(c.v0, nb))
		}
	}

	outTris := make([][3]int, 0, aliveTris)
	for _, qt := range qtris {
		if qt.alive {
			outTris = append(outTris, qt.v)
		}
	}
	return pos, outTris
}

func mshdwOrderedEdge(a, b int) mshdwEdge {
	if a > b {
		return mshdwEdge{A: b, B: a}
	}
	return mshdwEdge{A: a, B: b}
}

// --- Smooth normals & vector helpers ---

func mshdwComputeSmoothNormals(positions [][3]float64, tris [][3]int) [][3]float64 {
	normals := make([][3]float64, len(positions))
	for _, t := range tris {
		p0, p1, p2 := positions[t[0]], positions[t[1]], positions[t[2]]
		n := mshdwCross(mshdwSub(p1, p0), mshdwSub(p2, p0))
		for k := range 3 {
			normals[t[k]][0] += n[0]
			normals[t[k]][1] += n[1]
			normals[t[k]][2] += n[2]
		}
	}
	for i := range normals {
		n := mshdwNormalize(normals[i])
		if n == ([3]float64{}) {
			n = [3]float64{0, 1, 0}
		}
		normals[i] = n
	}
	return normals
}

func mshdwSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mshdwCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mshdwDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mshdwLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mshdwNormalize(a [3]float64) [3]float64 {
	l := mshdwLen(a)
	if l <= mshdwEps {
		return [3]float64{}
	}
	inv := 1.0 / l
	return [3]float64{a[0] * inv, a[1] * inv, a[2] * inv}
}

func mshdwTriCrossLenSq(p0, p1, p2 [3]float64) float64 {
	c := mshdwCross(mshdwSub(p1, p0), mshdwSub(p2, p0))
	return c[0]*c[0] + c[1]*c[1] + c[2]*c[2]
}

func mshdwTriNormalAndArea(p0, p1, p2 [3]float64) ([3]float64, float64) {
	c := mshdwCross(mshdwSub(p1, p0), mshdwSub(p2, p0))
	l := mshdwLen(c)
	if l <= mshdwEps {
		return [3]float64{}, 0
	}
	inv := 1.0 / l
	return [3]float64{c[0] * inv, c[1] * inv, c[2] * inv}, 0.5 * l
}

func mshdwIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mshdwIsFiniteVec3(v [3]float64) bool {
	return mshdwIsFinite(v[0]) && mshdwIsFinite(v[1]) && mshdwIsFinite(v[2])
}

func mshdwCleanZero(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mshdwWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshshadow-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
