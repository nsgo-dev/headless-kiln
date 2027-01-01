package authormeshweld

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	// DefaultWeldDistance is the default spatial merge threshold in meters.
	DefaultWeldDistance = 1e-4
	// DefaultWeldNormalDeg is the default maximum normal angle difference in degrees for welding.
	DefaultWeldNormalDeg = 30.0
	// DefaultWeldUVTol is the default maximum UV distance for welding across vertices.
	DefaultWeldUVTol = 1e-4
)

// WeldOptions configures WeldMeshBuilt and WeldMeshGLB.
type WeldOptions struct {
	// Distance is the spatial merge threshold in meters (>0, default 1e-4).
	Distance float64
	// NormalDeg is the maximum normal angle difference in degrees (0..180) to allow welding; 180 ignores normals (default 30.0).
	NormalDeg float64
	// UVTol is the maximum UV distance to allow welding; <0 ignores UVs (default 1e-4).
	UVTol float64
	// IgnoreUV welds across UV seams regardless of UVTol (default false).
	IgnoreUV bool
	// RecalcNormals recomputes area-weighted smooth vertex normals after welding (default false).
	RecalcNormals bool
	// RecalcTangents recomputes glTF tangents after welding when UVs are present (default true).
	RecalcTangents bool
	// Mode is WeldModeAll (empty means all) or WeldModeConnected, which merges only along edges shorter than Distance.
	Mode string
	// KeepDegenerates keeps the triangles welding collapses onto a line or a point instead of dropping them, so the triangle count and order stay as they were.
	KeepDegenerates bool
}

// DefaultWeldOptions returns the default seam-preserving vertex welding options.
func DefaultWeldOptions() WeldOptions {
	return WeldOptions{
		Distance:       DefaultWeldDistance,
		NormalDeg:      DefaultWeldNormalDeg,
		UVTol:          DefaultWeldUVTol,
		IgnoreUV:       false,
		RecalcNormals:  false,
		RecalcTangents: true,
	}
}

// WeldReport summarizes before/after vertex and triangle counts from a weld pass.
type WeldReport struct {
	Input              string  `json:"input,omitempty"`
	Output             string  `json:"output,omitempty"`
	Distance           float64 `json:"distance"`
	Mode               string  `json:"mode,omitempty"`
	VerticesBefore     int     `json:"verticesBefore"`
	VerticesAfter      int     `json:"verticesAfter"`
	VerticesMerged     int     `json:"verticesMerged"`
	ReductionPct       float64 `json:"reductionPct"`
	TrianglesBefore    int     `json:"trianglesBefore"`
	TrianglesAfter     int     `json:"trianglesAfter"`
	DegeneratesRemoved int     `json:"degeneratesRemoved"`
}

type mwldCellKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type mwldCluster struct {
	id         int
	anchorIdx  int
	anchorPos  [3]float64
	anchorNorm [3]float64
	hasNorm    bool
	anchorUV   [2]float64
	anchorUV2  [2]float64

	count       int
	sumPos      [3]float64
	sumNorm     [3]float64
	sumUV       [2]float64
	sumUV2      [2]float64
	sumLinCol   [4]float64
	sumVertCol  [4]float64
	sumTanXYZ   [3]float64
	anchorTanW  float32
	anchorColor core.Color
	members     []int
}

func mwldNormalizeOptions(opts *WeldOptions) error {
	if math.IsNaN(opts.Distance) || math.IsInf(opts.Distance, 0) || opts.Distance < 0 {
		return fmt.Errorf("weld: distance must be > 0, got %v", opts.Distance)
	}
	if opts.Distance == 0 {
		opts.Distance = DefaultWeldDistance
	}
	if math.IsNaN(opts.NormalDeg) || math.IsInf(opts.NormalDeg, 0) || opts.NormalDeg < 0 || opts.NormalDeg > 180 {
		return fmt.Errorf("weld: normal-deg must be in [0, 180], got %v", opts.NormalDeg)
	}
	if math.IsNaN(opts.UVTol) || math.IsInf(opts.UVTol, 0) {
		return fmt.Errorf("weld: uv-tol must be finite, got %v", opts.UVTol)
	}
	if err := weldValidMode("weld", opts.Mode); err != nil {
		return err
	}
	if opts.Mode == WeldModeAll {
		opts.Mode = ""
	}
	return nil
}

// WeldMeshBuilt welds coincident vertices within opts.Distance per primitive in b in place
// while respecting normal-angle and UV seam constraints, and drops collapsed degenerate triangles.
func WeldMeshBuilt(b *scenemodel.Built, opts WeldOptions) (WeldReport, error) {
	if b == nil {
		return WeldReport{}, errors.New("weld: nil built scene")
	}
	if err := mwldNormalizeOptions(&opts); err != nil {
		return WeldReport{}, err
	}

	rep := WeldReport{
		Distance: opts.Distance,
		Mode:     opts.Mode,
	}

	for di, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			morphs := d.MorphTargets(pi)
			att := &scenemesh.VertexFetchAttachments{
				VertexColors: p.VertexColors,
				Skin:         p.Skin,
				MorphTargets: morphs,
			}
			vBefore, vAfter, tBefore, tAfter, degen := mwldWeldPart(&p.Mesh, att, opts)
			if tBefore > 0 && tAfter == 0 {
				return rep, fmt.Errorf("weld: -weld-tol %v collapses every triangle of drawable %d part %d; use a smaller -weld-tol", opts.Distance, di, pi)
			}
			rep.VerticesBefore += vBefore
			rep.VerticesAfter += vAfter
			rep.TrianglesBefore += tBefore
			rep.TrianglesAfter += tAfter
			rep.DegeneratesRemoved += degen

			p.VertexColors = att.VertexColors
			if len(p.VertexColors) == len(p.Mesh.Positions) && len(p.Mesh.LinearColors) == len(p.Mesh.Positions) {
				p.Mesh.LinearColors = p.VertexColors
			}
			p.Skin = att.Skin
			if len(morphs) > 0 {
				_ = d.SetMorphTargets(pi, att.MorphTargets)
			}

			for li := range p.LODs {
				lod := &p.LODs[li]
				if len(lod.Mesh.Positions) == 0 {
					continue
				}
				lodAtt := &scenemesh.VertexFetchAttachments{
					VertexColors: lod.VertexColors,
					Skin:         lod.Skin,
				}
				if _, _, lodBefore, lodAfter, _ := mwldWeldPart(&lod.Mesh, lodAtt, opts); lodBefore > 0 && lodAfter == 0 {
					return rep, fmt.Errorf("weld: -weld-tol %v collapses every triangle of drawable %d part %d LOD %d; use a smaller -weld-tol", opts.Distance, di, pi, li+1)
				}
				lod.VertexColors = lodAtt.VertexColors
				if len(lod.VertexColors) == len(lod.Mesh.Positions) && len(lod.Mesh.LinearColors) == len(lod.Mesh.Positions) {
					lod.Mesh.LinearColors = lod.VertexColors
				}
				lod.Skin = lodAtt.Skin
				lod.Vertices = uint32(len(lod.Mesh.Positions))
				lod.Triangles = uint32(len(lod.Mesh.Indices) / 3)
			}
		}
	}

	rep.VerticesMerged = rep.VerticesBefore - rep.VerticesAfter
	if rep.VerticesBefore > 0 {
		rep.ReductionPct = float64(rep.VerticesMerged) * 100.0 / float64(rep.VerticesBefore)
	}
	return rep, nil
}

// WeldMeshGLB loads inPath, welds coincident vertices per primitive according to opts,
// and writes the resulting deterministic GLB atomically to outPath.
func WeldMeshGLB(inPath, outPath string, opts WeldOptions) (WeldReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return WeldReport{}, errors.New("weld: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return WeldReport{}, errors.New("weld: output path is required")
	}
	if err := mwldNormalizeOptions(&opts); err != nil {
		return WeldReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return WeldReport{}, fmt.Errorf("weld: resolve %s: %w", inPath, err)
	}
	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return WeldReport{}, fmt.Errorf("weld: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return WeldReport{}, fmt.Errorf("weld: load %s: %s", inPath, d.Message)
			}
		}
		return WeldReport{}, fmt.Errorf("weld: load %s: empty scene", inPath)
	}

	rep, err := WeldMeshBuilt(sc.Built, opts)
	if err != nil {
		return WeldReport{}, err
	}
	rep.Input = inPath

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	outBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return WeldReport{}, fmt.Errorf("weld: export %s: %w", outPath, err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return WeldReport{}, fmt.Errorf("weld: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mwldWriteFileAtomic(outPath, outBytes); err != nil {
		return WeldReport{}, fmt.Errorf("weld: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mwldWeldPart(m *render3d.Mesh, att *scenemesh.VertexFetchAttachments, opts WeldOptions) (vBefore, vAfter, tBefore, tAfter, degen int) {
	n := len(m.Positions)
	if n == 0 {
		m.Indices = nil
		return 0, 0, 0, 0, 0
	}

	// Materialize sequential indices for unindexed triangle soup.
	if len(m.Indices) == 0 && n >= 3 {
		triCount := n / 3
		m.Indices = make([]uint32, triCount*3)
		for i := range triCount * 3 {
			m.Indices[i] = uint32(i)
		}
	}

	vBefore = n
	tBefore = len(m.Indices) / 3

	hasNormals := len(m.Normals) == n
	hasUVs := len(m.UVs) == n
	hasUV2s := len(m.UV2s) == n
	hasColors := len(m.Colors) == n
	hasLinColors := len(m.LinearColors) == n
	hasTangents := len(m.Tangents) == n
	hasVertColors := att != nil && len(att.VertexColors) == n
	hasSkin := att != nil && att.Skin != nil && len(att.Skin.Joints) == n && len(att.Skin.Weights) == n

	checkNormals := hasNormals && opts.NormalDeg < 180.0
	cosThresh := math.Cos(opts.NormalDeg*math.Pi/180.0) - 1e-6
	checkUV := !opts.IgnoreUV && opts.UVTol >= 0
	uvTolSq := opts.UVTol * opts.UVTol
	distSqMax := opts.Distance * opts.Distance
	invCell := 1.0 / opts.Distance

	grid := make(map[mwldCellKey][]int, n)
	clusters := make([]mwldCluster, 0, n)
	remap := make([]uint32, n)

	// Connected mode joins only the ends of short edges, under the same normal and UV seam tests as the spatial search.
	var roots []int
	if opts.Mode == WeldModeConnected {
		roots = weldConnectedRoots(n, tBefore, func(t int) (uint32, uint32, uint32) {
			return m.Indices[3*t], m.Indices[3*t+1], m.Indices[3*t+2]
		}, m.Positions, distSqMax, func(a, b int) bool {
			if checkNormals {
				ax, ay, az, aok := mwldUnitNormal(m.Normals[a])
				bx, by, bz, bok := mwldUnitNormal(m.Normals[b])
				if aok != bok || (aok && ax*bx+ay*by+az*bz < cosThresh) {
					return false
				}
			}
			if checkUV {
				if hasUVs && mwldDistSq2(float64(m.UVs[a].X), float64(m.UVs[a].Y), float64(m.UVs[b].X), float64(m.UVs[b].Y)) > uvTolSq+1e-12 {
					return false
				}
				if hasUV2s && mwldDistSq2(float64(m.UV2s[a].X), float64(m.UV2s[a].Y), float64(m.UV2s[b].X), float64(m.UV2s[b].Y)) > uvTolSq+1e-12 {
					return false
				}
			}
			return true
		})
	}

	for i := range n {
		p := m.Positions[i]
		px, py, pz := float64(p.X), float64(p.Y), float64(p.Z)

		var nx, ny, nz float64
		normValid := false
		if hasNormals {
			nx, ny, nz, normValid = mwldUnitNormal(m.Normals[i])
		}

		var u0, v0 float64
		if hasUVs {
			u0, v0 = float64(m.UVs[i].X), float64(m.UVs[i].Y)
		}
		var u2, v2 float64
		if hasUV2s {
			u2, v2 = float64(m.UV2s[i].X), float64(m.UV2s[i].Y)
		}

		bestCluster := -1
		bestDistSq := math.Inf(1)

		if roots != nil {
			if r := roots[i]; r != i {
				bestCluster = int(remap[r])
			}
		} else if mwldIsFiniteVec3(p) {
			cell := mwldCellOf(px, py, pz, invCell)
			for dx := int64(-1); dx <= 1; dx++ {
				for dy := int64(-1); dy <= 1; dy++ {
					for dz := int64(-1); dz <= 1; dz++ {
						nbCell := mwldCellKey{X: cell.X + dx, Y: cell.Y + dy, Z: cell.Z + dz}
						bucket := grid[nbCell]
						for _, cid := range bucket {
							c := &clusters[cid]
							d2 := mwldDistSq3(px, py, pz, c.anchorPos[0], c.anchorPos[1], c.anchorPos[2])
							if d2 > distSqMax {
								continue
							}
							if checkNormals {
								if normValid != c.hasNorm {
									continue
								}
								if normValid {
									dot := nx*c.anchorNorm[0] + ny*c.anchorNorm[1] + nz*c.anchorNorm[2]
									if dot < cosThresh {
										continue
									}
								}
							}
							if checkUV {
								if hasUVs && mwldDistSq2(u0, v0, c.anchorUV[0], c.anchorUV[1]) > uvTolSq+1e-12 {
									continue
								}
								if hasUV2s && mwldDistSq2(u2, v2, c.anchorUV2[0], c.anchorUV2[1]) > uvTolSq+1e-12 {
									continue
								}
							}
							if d2 < bestDistSq || (d2 == bestDistSq && (bestCluster < 0 || cid < bestCluster)) {
								bestDistSq = d2
								bestCluster = cid
							}
						}
					}
				}
			}
		}

		if bestCluster >= 0 {
			c := &clusters[bestCluster]
			c.count++
			c.sumPos[0] += px
			c.sumPos[1] += py
			c.sumPos[2] += pz
			if hasNormals && normValid {
				c.sumNorm[0] += nx
				c.sumNorm[1] += ny
				c.sumNorm[2] += nz
			}
			if hasUVs {
				c.sumUV[0] += u0
				c.sumUV[1] += v0
			}
			if hasUV2s {
				c.sumUV2[0] += u2
				c.sumUV2[1] += v2
			}
			if hasLinColors {
				lc := m.LinearColors[i]
				c.sumLinCol[0] += float64(lc.X)
				c.sumLinCol[1] += float64(lc.Y)
				c.sumLinCol[2] += float64(lc.Z)
				c.sumLinCol[3] += float64(lc.W)
			}
			if hasVertColors {
				vc := att.VertexColors[i]
				c.sumVertCol[0] += float64(vc.X)
				c.sumVertCol[1] += float64(vc.Y)
				c.sumVertCol[2] += float64(vc.Z)
				c.sumVertCol[3] += float64(vc.W)
			}
			if hasTangents {
				tg := m.Tangents[i]
				c.sumTanXYZ[0] += float64(tg.X)
				c.sumTanXYZ[1] += float64(tg.Y)
				c.sumTanXYZ[2] += float64(tg.Z)
			}
			c.members = append(c.members, i)
			remap[i] = uint32(bestCluster)
			continue
		}

		cid := len(clusters)
		c := mwldCluster{
			id:         cid,
			anchorIdx:  i,
			anchorPos:  [3]float64{px, py, pz},
			anchorNorm: [3]float64{nx, ny, nz},
			hasNorm:    normValid,
			anchorUV:   [2]float64{u0, v0},
			anchorUV2:  [2]float64{u2, v2},
			count:      1,
			sumPos:     [3]float64{px, py, pz},
			sumUV:      [2]float64{u0, v0},
			sumUV2:     [2]float64{u2, v2},
			members:    []int{i},
		}
		if hasNormals && normValid {
			c.sumNorm = [3]float64{nx, ny, nz}
		}
		if hasColors {
			c.anchorColor = m.Colors[i]
		}
		if hasLinColors {
			lc := m.LinearColors[i]
			c.sumLinCol = [4]float64{float64(lc.X), float64(lc.Y), float64(lc.Z), float64(lc.W)}
		}
		if hasVertColors {
			vc := att.VertexColors[i]
			c.sumVertCol = [4]float64{float64(vc.X), float64(vc.Y), float64(vc.Z), float64(vc.W)}
		}
		if hasTangents {
			tg := m.Tangents[i]
			c.sumTanXYZ = [3]float64{float64(tg.X), float64(tg.Y), float64(tg.Z)}
			c.anchorTanW = tg.W
		}
		clusters = append(clusters, c)
		if mwldIsFiniteVec3(p) {
			cell := mwldCellOf(px, py, pz, invCell)
			grid[cell] = append(grid[cell], cid)
		}
		remap[i] = uint32(cid)
	}

	newN := len(clusters)
	vAfter = newN

	newPos := make([]math3d.Vec3, newN)
	var newNorm []math3d.Vec3
	if hasNormals {
		newNorm = make([]math3d.Vec3, newN)
	}
	var newUV []math3d.Vec2
	if hasUVs {
		newUV = make([]math3d.Vec2, newN)
	}
	var newUV2 []math3d.Vec2
	if hasUV2s {
		newUV2 = make([]math3d.Vec2, newN)
	}
	var newColors []core.Color
	if hasColors {
		newColors = make([]core.Color, newN)
	}
	var newLinColors []math3d.Vec4
	if hasLinColors {
		newLinColors = make([]math3d.Vec4, newN)
	}
	var newVertColors []math3d.Vec4
	if hasVertColors {
		newVertColors = make([]math3d.Vec4, newN)
	}
	var newTangents []math3d.Vec4
	if hasTangents {
		newTangents = make([]math3d.Vec4, newN)
	}
	var newJoints [][4]uint16
	var newWeights []math3d.Vec4
	if hasSkin {
		newJoints = make([][4]uint16, newN)
		newWeights = make([]math3d.Vec4, newN)
	}

	for ci := range clusters {
		c := &clusters[ci]
		inv := 1.0 / float64(c.count)
		newPos[ci] = math3d.Vec3{
			X: float32(c.sumPos[0] * inv),
			Y: float32(c.sumPos[1] * inv),
			Z: float32(c.sumPos[2] * inv),
		}
		if hasNormals {
			l := math.Sqrt(c.sumNorm[0]*c.sumNorm[0] + c.sumNorm[1]*c.sumNorm[1] + c.sumNorm[2]*c.sumNorm[2])
			if l > 1e-12 {
				newNorm[ci] = math3d.Vec3{
					X: float32(c.sumNorm[0] / l),
					Y: float32(c.sumNorm[1] / l),
					Z: float32(c.sumNorm[2] / l),
				}
			} else if c.hasNorm {
				newNorm[ci] = math3d.Vec3{
					X: float32(c.anchorNorm[0]),
					Y: float32(c.anchorNorm[1]),
					Z: float32(c.anchorNorm[2]),
				}
			} else {
				newNorm[ci] = math3d.Vec3{Y: 1}
			}
		}
		if hasUVs {
			if opts.IgnoreUV {
				newUV[ci] = math3d.Vec2{X: float32(c.anchorUV[0]), Y: float32(c.anchorUV[1])}
			} else {
				newUV[ci] = math3d.Vec2{X: float32(c.sumUV[0] * inv), Y: float32(c.sumUV[1] * inv)}
			}
		}
		if hasUV2s {
			if opts.IgnoreUV {
				newUV2[ci] = math3d.Vec2{X: float32(c.anchorUV2[0]), Y: float32(c.anchorUV2[1])}
			} else {
				newUV2[ci] = math3d.Vec2{X: float32(c.sumUV2[0] * inv), Y: float32(c.sumUV2[1] * inv)}
			}
		}
		if hasColors {
			newColors[ci] = c.anchorColor
		}
		if hasLinColors {
			newLinColors[ci] = math3d.Vec4{
				X: float32(c.sumLinCol[0] * inv),
				Y: float32(c.sumLinCol[1] * inv),
				Z: float32(c.sumLinCol[2] * inv),
				W: float32(c.sumLinCol[3] * inv),
			}
		}
		if hasVertColors {
			newVertColors[ci] = math3d.Vec4{
				X: float32(c.sumVertCol[0] * inv),
				Y: float32(c.sumVertCol[1] * inv),
				Z: float32(c.sumVertCol[2] * inv),
				W: float32(c.sumVertCol[3] * inv),
			}
		}
		if hasTangents {
			tl := math.Sqrt(c.sumTanXYZ[0]*c.sumTanXYZ[0] + c.sumTanXYZ[1]*c.sumTanXYZ[1] + c.sumTanXYZ[2]*c.sumTanXYZ[2])
			w := c.anchorTanW
			if w == 0 {
				w = 1
			}
			if tl > 1e-12 {
				newTangents[ci] = math3d.Vec4{
					X: float32(c.sumTanXYZ[0] / tl),
					Y: float32(c.sumTanXYZ[1] / tl),
					Z: float32(c.sumTanXYZ[2] / tl),
					W: w,
				}
			} else {
				newTangents[ci] = math3d.Vec4{X: 1, W: w}
			}
		}
		if hasSkin {
			newJoints[ci] = att.Skin.Joints[c.anchorIdx]
			newWeights[ci] = att.Skin.Weights[c.anchorIdx]
		}
	}

	m.Positions = newPos
	if hasNormals {
		m.Normals = newNorm
	}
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
		for mi := range att.MorphTargets {
			mt := &att.MorphTargets[mi]
			if len(mt.Positions) == n {
				dst := make([]math3d.Vec3, newN)
				for ci := range clusters {
					var sx, sy, sz float64
					for _, old := range clusters[ci].members {
						sx += float64(mt.Positions[old].X)
						sy += float64(mt.Positions[old].Y)
						sz += float64(mt.Positions[old].Z)
					}
					inv := 1.0 / float64(len(clusters[ci].members))
					dst[ci] = math3d.Vec3{X: float32(sx * inv), Y: float32(sy * inv), Z: float32(sz * inv)}
				}
				mt.Positions = dst
			}
			if len(mt.Normals) == n {
				dst := make([]math3d.Vec3, newN)
				for ci := range clusters {
					var sx, sy, sz float64
					for _, old := range clusters[ci].members {
						sx += float64(mt.Normals[old].X)
						sy += float64(mt.Normals[old].Y)
						sz += float64(mt.Normals[old].Z)
					}
					inv := 1.0 / float64(len(clusters[ci].members))
					dst[ci] = math3d.Vec3{X: float32(sx * inv), Y: float32(sy * inv), Z: float32(sz * inv)}
				}
				mt.Normals = dst
			}
		}
	}

	// Remap triangle indices and drop triangles collapsed to degenerate 2-vertex slivers unless KeepDegenerates keeps them.
	kept := make([]uint32, 0, len(m.Indices))
	picked := make([]int, 0, tBefore)
	for t := range tBefore {
		i0, i1, i2 := m.Indices[3*t], m.Indices[3*t+1], m.Indices[3*t+2]
		if int(i0) >= n || int(i1) >= n || int(i2) >= n {
			degen++
			continue
		}
		n0, n1, n2 := remap[i0], remap[i1], remap[i2]
		if (n0 == n1 || n1 == n2 || n2 == n0) && !opts.KeepDegenerates {
			degen++
			continue
		}
		kept = append(kept, n0, n1, n2)
		picked = append(picked, t)
	}
	m.Faces = meshfaces.Pick(m.Faces, tBefore, picked)
	m.Indices = kept
	tAfter = len(kept) / 3

	if opts.RecalcNormals && len(m.Positions) > 0 && len(m.Indices) >= 3 {
		mwldRecomputeNormals(m)
	}
	if opts.RecalcTangents && len(m.Positions) > 0 && len(m.Indices) >= 3 && len(m.UVs) == len(m.Positions) {
		_ = authorcore.GenerateGLTFAwareTangents(m)
	}

	return vBefore, vAfter, tBefore, tAfter, degen
}

func mwldRecomputeNormals(m *render3d.Mesh) {
	n := len(m.Positions)
	if n == 0 {
		return
	}
	acc := make([][3]float64, n)
	triCount := len(m.Indices) / 3
	for t := range triCount {
		i0, i1, i2 := int(m.Indices[3*t]), int(m.Indices[3*t+1]), int(m.Indices[3*t+2])
		if i0 >= n || i1 >= n || i2 >= n {
			continue
		}
		p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
		e1x, e1y, e1z := float64(p1.X)-float64(p0.X), float64(p1.Y)-float64(p0.Y), float64(p1.Z)-float64(p0.Z)
		e2x, e2y, e2z := float64(p2.X)-float64(p0.X), float64(p2.Y)-float64(p0.Y), float64(p2.Z)-float64(p0.Z)
		nx := e1y*e2z - e1z*e2y
		ny := e1z*e2x - e1x*e2z
		nz := e1x*e2y - e1y*e2x
		acc[i0][0] += nx
		acc[i0][1] += ny
		acc[i0][2] += nz
		acc[i1][0] += nx
		acc[i1][1] += ny
		acc[i1][2] += nz
		acc[i2][0] += nx
		acc[i2][1] += ny
		acc[i2][2] += nz
	}
	norms := make([]math3d.Vec3, n)
	for i := range n {
		nx, ny, nz := acc[i][0], acc[i][1], acc[i][2]
		l := math.Sqrt(nx*nx + ny*ny + nz*nz)
		if l > 1e-12 {
			norms[i] = math3d.Vec3{X: float32(nx / l), Y: float32(ny / l), Z: float32(nz / l)}
		} else {
			norms[i] = math3d.Vec3{Y: 1}
		}
	}
	m.Normals = norms
}

func mwldCellOf(x, y, z, invCell float64) mwldCellKey {
	return mwldCellKey{
		X: int64(math.Floor(x * invCell)),
		Y: int64(math.Floor(y * invCell)),
		Z: int64(math.Floor(z * invCell)),
	}
}

func mwldDistSq3(ax, ay, az, bx, by, bz float64) float64 {
	dx := ax - bx
	dy := ay - by
	dz := az - bz
	return dx*dx + dy*dy + dz*dz
}

func mwldDistSq2(au, av, bu, bv float64) float64 {
	du := au - bu
	dv := av - bv
	return du*du + dv*dv
}

func mwldUnitNormal(v math3d.Vec3) (float64, float64, float64, bool) {
	if !mwldIsFiniteVec3(v) {
		return 0, 0, 0, false
	}
	x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 0, 0, false
	}
	return x / l, y / l, z / l, true
}

func mwldIsFiniteVec3(v math3d.Vec3) bool {
	return !math.IsNaN(float64(v.X)) && !math.IsInf(float64(v.X), 0) &&
		!math.IsNaN(float64(v.Y)) && !math.IsInf(float64(v.Y), 0) &&
		!math.IsNaN(float64(v.Z)) && !math.IsInf(float64(v.Z), 0)
}

func mwldWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".weld-*.tmp")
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
