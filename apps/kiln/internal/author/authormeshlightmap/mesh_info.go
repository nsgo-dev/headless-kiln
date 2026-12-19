package authormeshlightmap

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	minfoWeldEps       = 1e-5
	minfoDegenerateEps = 1e-10
	minfoUVBoxEps      = 1e-6
	minfoGLBMagic      = uint32(0x46546C67) // "glTF"
	minfoGLBVersion    = uint32(2)
	minfoChunkJSON     = uint32(0x4E4F534A) // "JSON"
)

// MeshInfoOptions configures InspectMeshBuilt and InspectMeshGLB budget and lint gates.
type MeshInfoOptions struct {
	// MaxTriangles fails the budget gate when > 0 and Triangles exceeds MaxTriangles.
	MaxTriangles int
	// MaxVertices fails the budget gate when > 0 and Vertices exceeds MaxVertices.
	MaxVertices int
	// RequireWatertight fails the budget gate when true and Watertight is false.
	RequireWatertight bool
	// RequireUVs fails the budget gate when true and HasUVs is false.
	RequireUVs bool
	// RequireUnitUV fails the budget gate when true and UVOutOfUnitBox > 0.
	RequireUnitUV bool
	// NoNonManifold fails the budget gate when true and NonManifoldEdges > 0.
	NoNonManifold bool
}

// DefaultMeshInfoOptions returns the default mesh inspection options (no active gates).
func DefaultMeshInfoOptions() MeshInfoOptions {
	return MeshInfoOptions{}
}

// MeshInfoBounds holds the world-space axis-aligned bounding box metrics.
type MeshInfoBounds struct {
	Min    [3]float64 `json:"min"`
	Max    [3]float64 `json:"max"`
	Size   [3]float64 `json:"size"`
	Center [3]float64 `json:"center"`
}

// MeshInfoReport summarizes geometry, topology, UV, scene, and budget gate diagnostics for a mesh asset.
type MeshInfoReport struct {
	Input               string         `json:"input,omitempty"`
	FileBytes           int64          `json:"fileBytes,omitempty"`
	Submeshes           int            `json:"submeshes"`
	Vertices            int            `json:"vertices"`
	UniquePositions     int            `json:"uniquePositions"`
	Triangles           int            `json:"triangles"`
	DegenerateTriangles int            `json:"degenerateTriangles"`
	Edges               int            `json:"edges"`
	BoundaryEdges       int            `json:"boundaryEdges"`
	NonManifoldEdges    int            `json:"nonManifoldEdges"`
	Watertight          bool           `json:"watertight"`
	ConnectedComponents int            `json:"connectedComponents"`
	Bounds              MeshInfoBounds `json:"bounds"`
	SurfaceArea         float64        `json:"surfaceArea"`
	SignedVolume        float64        `json:"signedVolume"`
	AbsVolume           float64        `json:"absVolume"`
	HasNormals          bool           `json:"hasNormals"`
	HasUVs              bool           `json:"hasUVs"`
	HasVertexColors     bool           `json:"hasVertexColors"`
	UVOutOfUnitBox      int            `json:"uvOutOfUnitBox"`
	Materials           int            `json:"materials"`
	Textures            int            `json:"textures"`
	Skins               int            `json:"skins"`
	Animations          int            `json:"animations"`
	MaterialNames       []string       `json:"materialNames,omitempty"`
	Violations          []string       `json:"violations,omitempty"`
	Pass                bool           `json:"pass"`
}

type minfoPosKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type minfoEdgeKey struct {
	A, B int `json:"-" yaml:"-" xml:"-"`
}

type minfoUnionFind struct {
	parent []int
	rank   []uint8
}

func minfoNewUnionFind(n int) *minfoUnionFind {
	p := make([]int, n)
	for i := range p {
		p[i] = i
	}
	return &minfoUnionFind{
		parent: p,
		rank:   make([]uint8, n),
	}
}

func (u *minfoUnionFind) Find(x int) int {
	for u.parent[x] != x {
		u.parent[x] = u.parent[u.parent[x]]
		x = u.parent[x]
	}
	return x
}

func (u *minfoUnionFind) Union(a, b int) {
	ra, rb := u.Find(a), u.Find(b)
	if ra == rb {
		return
	}
	if u.rank[ra] < u.rank[rb] {
		ra, rb = rb, ra
	}
	u.parent[rb] = ra
	if u.rank[ra] == u.rank[rb] {
		u.rank[ra]++
	}
}

func minfoValidateOptions(opts MeshInfoOptions) error {
	if opts.MaxTriangles < 0 {
		return fmt.Errorf("meshinfo: max-tris must be >= 0, got %d", opts.MaxTriangles)
	}
	if opts.MaxVertices < 0 {
		return fmt.Errorf("meshinfo: max-verts must be >= 0, got %d", opts.MaxVertices)
	}
	return nil
}

// InspectMeshBuilt inspects all drawables in b without mutating b and returns
// geometry, topology, attribute, and budget-gate diagnostics.
// Even when Pass is false, it returns (report, nil) so callers can emit the
// full report before failing.
func InspectMeshBuilt(b *scenemodel.Built, opts MeshInfoOptions) (MeshInfoReport, error) {
	if b == nil {
		return MeshInfoReport{}, errors.New("meshinfo: nil built scene")
	}
	if err := minfoValidateOptions(opts); err != nil {
		return MeshInfoReport{}, err
	}

	rep := MeshInfoReport{Pass: true}
	ident := math3d.Mat4Identity()

	weldMap := make(map[minfoPosKey]int)
	edgeCount := make(map[minfoEdgeKey]int)
	var triWeld [][3]int

	var bMin, bMax [3]float64
	hasBounds := false
	var totalArea, totalSignedVol float64

	matNameSeen := make(map[string]bool)
	var matNames []string
	skinParts := 0

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		var wm math3d.Mat4
		hasWM := false
		if d.Node != nil {
			m := d.Node.WorldMatrix()
			if m != ident {
				wm = m
				hasWM = true
			}
		}

		for pi := range d.Parts {
			p := &d.Parts[pi]
			n := len(p.Mesh.Positions)
			if n == 0 {
				continue
			}

			rep.Submeshes++
			rep.Vertices += n

			if len(p.Mesh.Normals) > 0 {
				rep.HasNormals = true
			}
			if len(p.Mesh.UVs) > 0 {
				rep.HasUVs = true
				for _, uv := range p.Mesh.UVs {
					u := float64(uv.X)
					v := float64(uv.Y)
					if !minfoIsFinite(u) || !minfoIsFinite(v) ||
						u < -minfoUVBoxEps || u > 1.0+minfoUVBoxEps ||
						v < -minfoUVBoxEps || v > 1.0+minfoUVBoxEps {
						rep.UVOutOfUnitBox++
					}
				}
			}
			if len(p.VertexColors) > 0 {
				rep.HasVertexColors = true
			}
			if p.Skin != nil {
				skinParts++
			}
			if name := strings.TrimSpace(p.Material.Name); name != "" && !matNameSeen[name] {
				matNameSeen[name] = true
				matNames = append(matNames, name)
			}

			worldPos := make([][3]float64, n)
			validPos := make([]bool, n)
			weldIdx := make([]int, n)
			for i := range weldIdx {
				weldIdx[i] = -1
			}

			for i, pos := range p.Mesh.Positions {
				wp := pos
				if hasWM {
					wp = wm.TransformPoint(pos)
				}
				if !minfoIsFiniteVec3(wp) {
					continue
				}
				v := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
				worldPos[i] = v
				validPos[i] = true
				minfoIncludeBounds(v, &bMin, &bMax, &hasBounds)

				qk := minfoQuantizePos(v)
				wid, ok := weldMap[qk]
				if !ok {
					wid = len(weldMap)
					weldMap[qk] = wid
				}
				weldIdx[i] = wid
			}

			addTri := func(i0, i1, i2 int) {
				if i0 < 0 || i1 < 0 || i2 < 0 || i0 >= n || i1 >= n || i2 >= n {
					return
				}
				rep.Triangles++
				if !validPos[i0] || !validPos[i1] || !validPos[i2] {
					rep.DegenerateTriangles++
					return
				}
				v0, v1, v2 := worldPos[i0], worldPos[i1], worldPos[i2]
				e1 := minfoSub(v1, v0)
				e2 := minfoSub(v2, v0)
				area := 0.5 * minfoLen(minfoCross(e1, e2))
				if !minfoIsFinite(area) || area < minfoDegenerateEps {
					rep.DegenerateTriangles++
				} else {
					totalArea += area
				}
				sv := minfoDot(v0, minfoCross(v1, v2)) / 6.0
				if minfoIsFinite(sv) {
					totalSignedVol += sv
				}

				w0, w1, w2 := weldIdx[i0], weldIdx[i1], weldIdx[i2]
				if w0 < 0 || w1 < 0 || w2 < 0 || w0 == w1 || w1 == w2 || w2 == w0 {
					return
				}
				edgeCount[minfoMakeEdge(w0, w1)]++
				edgeCount[minfoMakeEdge(w1, w2)]++
				edgeCount[minfoMakeEdge(w2, w0)]++
				triWeld = append(triWeld, [3]int{w0, w1, w2})
			}

			if len(p.Mesh.Indices) > 0 {
				for i := 0; i+2 < len(p.Mesh.Indices); i += 3 {
					addTri(int(p.Mesh.Indices[i]), int(p.Mesh.Indices[i+1]), int(p.Mesh.Indices[i+2]))
				}
			} else {
				for i := 0; i+2 < n; i += 3 {
					addTri(i, i+1, i+2)
				}
			}
		}
	}

	rep.UniquePositions = len(weldMap)
	rep.Edges = len(edgeCount)
	for _, count := range edgeCount {
		if count == 1 {
			rep.BoundaryEdges++
		} else if count > 2 {
			rep.NonManifoldEdges++
		}
	}
	rep.Watertight = rep.BoundaryEdges == 0 && rep.NonManifoldEdges == 0 && rep.Triangles > 0

	if rep.UniquePositions > 0 {
		uf := minfoNewUnionFind(rep.UniquePositions)
		used := make([]bool, rep.UniquePositions)
		hasUsed := false
		for _, t := range triWeld {
			uf.Union(t[0], t[1])
			uf.Union(t[1], t[2])
			used[t[0]] = true
			used[t[1]] = true
			used[t[2]] = true
			hasUsed = true
		}
		roots := make(map[int]struct{})
		if hasUsed {
			for i, ok := range used {
				if ok {
					roots[uf.Find(i)] = struct{}{}
				}
			}
		} else {
			for i := range rep.UniquePositions {
				roots[uf.Find(i)] = struct{}{}
			}
		}
		rep.ConnectedComponents = len(roots)
	}

	if hasBounds {
		rep.Bounds = MeshInfoBounds{
			Min: minfoCleanVec3(bMin),
			Max: minfoCleanVec3(bMax),
			Size: [3]float64{
				minfoCleanZero(bMax[0] - bMin[0]),
				minfoCleanZero(bMax[1] - bMin[1]),
				minfoCleanZero(bMax[2] - bMin[2]),
			},
			Center: [3]float64{
				minfoCleanZero(0.5 * (bMin[0] + bMax[0])),
				minfoCleanZero(0.5 * (bMin[1] + bMax[1])),
				minfoCleanZero(0.5 * (bMin[2] + bMax[2])),
			},
		}
	}

	rep.SurfaceArea = minfoCleanZero(totalArea)
	rep.SignedVolume = minfoCleanZero(totalSignedVol)
	rep.AbsVolume = minfoCleanZero(math.Abs(totalSignedVol))

	rep.Materials = b.Materials
	if rep.Materials == 0 && len(matNames) > 0 {
		rep.Materials = len(matNames)
	}
	rep.MaterialNames = matNames
	if skinParts > 0 {
		rep.Skins = skinParts
	}

	minfoEvaluateGates(&rep, opts)
	return rep, nil
}

type minfoGLTFMaterial struct {
	Name string `json:"name"`
}

type minfoGLTFDoc struct {
	Materials  []minfoGLTFMaterial `json:"materials"`
	Textures   []json.RawMessage   `json:"textures"`
	Skins      []json.RawMessage   `json:"skins"`
	Animations []json.RawMessage   `json:"animations"`
}

func minfoParseGLBSummary(glb []byte) (minfoGLTFDoc, bool) {
	if len(glb) < 12 {
		return minfoGLTFDoc{}, false
	}
	magic := binary.LittleEndian.Uint32(glb[0:4])
	version := binary.LittleEndian.Uint32(glb[4:8])
	totalLen := binary.LittleEndian.Uint32(glb[8:12])
	if magic != minfoGLBMagic || version != minfoGLBVersion || int(totalLen) > len(glb) {
		return minfoGLTFDoc{}, false
	}

	offset := 12
	for offset+8 <= int(totalLen) {
		chunkLen := int(binary.LittleEndian.Uint32(glb[offset : offset+4]))
		chunkType := binary.LittleEndian.Uint32(glb[offset+4 : offset+8])
		offset += 8
		if chunkLen < 0 || offset+chunkLen > int(totalLen) {
			return minfoGLTFDoc{}, false
		}
		chunkData := glb[offset : offset+chunkLen]
		offset += chunkLen
		if chunkType == minfoChunkJSON {
			var doc minfoGLTFDoc
			if err := json.Unmarshal(chunkData, &doc); err != nil {
				return minfoGLTFDoc{}, false
			}
			return doc, true
		}
	}
	return minfoGLTFDoc{}, false
}

// InspectMeshGLB loads inPath read-only, parses its GLB scene summary and
// geometry/topology metrics, and evaluates budget gates.
// Returns (report, nil) even when Pass is false so callers can print the report
// before exiting non-zero.
func InspectMeshGLB(inPath string, opts MeshInfoOptions) (MeshInfoReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshInfoReport{}, errors.New("meshinfo: input path is required")
	}
	if err := minfoValidateOptions(opts); err != nil {
		return MeshInfoReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshInfoReport{}, fmt.Errorf("meshinfo: resolve %s: %w", inPath, err)
	}
	raw, err := os.ReadFile(absIn)
	if err != nil {
		return MeshInfoReport{}, fmt.Errorf("meshinfo: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshInfoReport{}, fmt.Errorf("meshinfo: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshInfoReport{}, fmt.Errorf("meshinfo: load %s: %s", inPath, d.Message)
			}
		}
		return MeshInfoReport{}, fmt.Errorf("meshinfo: load %s: empty scene", inPath)
	}

	rep, err := InspectMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshInfoReport{}, err
	}
	rep.Input = inPath
	rep.FileBytes = int64(len(raw))

	if gltfDoc, ok := minfoParseGLBSummary(raw); ok {
		rep.Materials = len(gltfDoc.Materials)
		rep.Textures = len(gltfDoc.Textures)
		rep.Skins = len(gltfDoc.Skins)
		rep.Animations = len(gltfDoc.Animations)
		names := make([]string, 0, len(gltfDoc.Materials))
		for _, m := range gltfDoc.Materials {
			if name := strings.TrimSpace(m.Name); name != "" {
				names = append(names, name)
			}
		}
		rep.MaterialNames = names
	}

	return rep, nil
}

func minfoEvaluateGates(rep *MeshInfoReport, opts MeshInfoOptions) {
	var violations []string
	if opts.MaxTriangles > 0 && rep.Triangles > opts.MaxTriangles {
		violations = append(violations, fmt.Sprintf("triangle count %d exceeds max-tris %d", rep.Triangles, opts.MaxTriangles))
	}
	if opts.MaxVertices > 0 && rep.Vertices > opts.MaxVertices {
		violations = append(violations, fmt.Sprintf("vertex count %d exceeds max-verts %d", rep.Vertices, opts.MaxVertices))
	}
	if opts.RequireWatertight && !rep.Watertight {
		violations = append(violations, fmt.Sprintf("mesh is not watertight (boundary edges=%d, non-manifold edges=%d, triangles=%d)",
			rep.BoundaryEdges, rep.NonManifoldEdges, rep.Triangles))
	}
	if opts.RequireUVs && !rep.HasUVs {
		violations = append(violations, "mesh is missing UVs (TEXCOORD_0)")
	}
	if opts.RequireUnitUV && rep.UVOutOfUnitBox > 0 {
		violations = append(violations, fmt.Sprintf("%d UV vertices lie outside [0, 1] x [0, 1]", rep.UVOutOfUnitBox))
	}
	if opts.NoNonManifold && rep.NonManifoldEdges > 0 {
		violations = append(violations, fmt.Sprintf("mesh has %d non-manifold edges", rep.NonManifoldEdges))
	}
	rep.Violations = violations
	rep.Pass = len(violations) == 0
}

func minfoQuantizePos(v [3]float64) minfoPosKey {
	return minfoPosKey{
		X: int64(math.Round(v[0] / minfoWeldEps)),
		Y: int64(math.Round(v[1] / minfoWeldEps)),
		Z: int64(math.Round(v[2] / minfoWeldEps)),
	}
}

func minfoMakeEdge(a, b int) minfoEdgeKey {
	if a > b {
		a, b = b, a
	}
	return minfoEdgeKey{A: a, B: b}
}

func minfoSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func minfoDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func minfoCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func minfoLen(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func minfoIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func minfoIsFiniteVec3(v math3d.Vec3) bool {
	return minfoIsFinite(float64(v.X)) &&
		minfoIsFinite(float64(v.Y)) &&
		minfoIsFinite(float64(v.Z))
}

func minfoCleanZero(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func minfoCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{minfoCleanZero(v[0]), minfoCleanZero(v[1]), minfoCleanZero(v[2])}
}

func minfoIncludeBounds(p [3]float64, bMin, bMax *[3]float64, hasBounds *bool) {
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
