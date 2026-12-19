package authormeshislands

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	// DefaultIslandsWeldTol is the default spatial vertex welding tolerance in meters.
	DefaultIslandsWeldTol = 1e-5
	// DefaultIslandsMinTris is the default minimum triangle count for keeping an island shell.
	DefaultIslandsMinTris = 1
)

// IslandsOptions configures SplitIslandsGLB.
type IslandsOptions struct {
	// WeldTol is the spatial quantization tolerance in meters used to connect split UV/normal seams (default 1e-5).
	WeldTol float64
	// MinTris drops shells with fewer than MinTris triangles (default 1).
	MinTris int
	// MinSize drops shells whose bounding-box diagonal is strictly less than MinSize meters (default 0.0).
	MinSize float64
	// LargestOnly keeps only the single largest passing shell by triangle count.
	LargestOnly bool
	// CenterEach recenters XZ to 0 and grounds minY=0 for each exported shell in OutDir.
	CenterEach bool
}

// DefaultIslandsOptions returns the default loose-shell decomposition and filtering options.
func DefaultIslandsOptions() IslandsOptions {
	return IslandsOptions{
		WeldTol: DefaultIslandsWeldTol,
		MinTris: DefaultIslandsMinTris,
		MinSize: 0.0,
	}
}

// IslandInfo describes one connected geometric shell found in the input model.
type IslandInfo struct {
	Index     int        `json:"index"`
	File      string     `json:"file,omitempty"`
	Triangles int        `json:"triangles"`
	Vertices  int        `json:"vertices"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
	Diagonal  float64    `json:"diagonal"`
	Kept      bool       `json:"kept"`
}

// IslandsReport summarizes a SplitIslandsGLB run and is also written to <outDir>/islands.json.
type IslandsReport struct {
	Input           string       `json:"input,omitempty"`
	Output          string       `json:"output,omitempty"`
	OutDir          string       `json:"outDir,omitempty"`
	TotalIslands    int          `json:"totalIslands"`
	KeptIslands     int          `json:"keptIslands"`
	DroppedIslands  int          `json:"droppedIslands"`
	TrianglesBefore int          `json:"trianglesBefore"`
	TrianglesAfter  int          `json:"trianglesAfter"`
	Islands         []IslandInfo `json:"islands"`
}

func mislNormalizeOptions(opts *IslandsOptions) error {
	if math.IsNaN(opts.WeldTol) || math.IsInf(opts.WeldTol, 0) || opts.WeldTol < 0 {
		return fmt.Errorf("islands: weld-tol must be >= 0, got %v", opts.WeldTol)
	}
	if opts.WeldTol == 0 {
		opts.WeldTol = DefaultIslandsWeldTol
	}
	if opts.MinTris < 0 {
		return fmt.Errorf("islands: min-tris must be >= 1, got %d", opts.MinTris)
	}
	if opts.MinTris == 0 {
		opts.MinTris = DefaultIslandsMinTris
	}
	if math.IsNaN(opts.MinSize) || math.IsInf(opts.MinSize, 0) || opts.MinSize < 0 {
		return fmt.Errorf("islands: min-size must be >= 0, got %v", opts.MinSize)
	}
	return nil
}

type mislPartData struct {
	drawableIdx int
	partIdx     int
	drawable    *scenemodel.Drawable
	part        *scenemodel.Part
	wPos        []math3d.Vec3
	wNorm       []math3d.Vec3
	wTan        []math3d.Vec4
	flipWinding bool
	tris        [][3]uint32
	vertOffset  int
}

type mislComponent struct {
	firstOrder int
	partTris   map[int][][3]uint32
	usedVerts  map[[2]int]struct{}
	aabb       math3d.AABB
	centroid   [3]float64
	diagonal   float64
	triangles  int
	vertices   int
	hasSkin    bool
	kept       bool
}

type mislDSU struct {
	parent []int
	rank   []uint8
}

func mislNewDSU(n int) *mislDSU {
	p := make([]int, n)
	for i := range n {
		p[i] = i
	}
	return &mislDSU{parent: p, rank: make([]uint8, n)}
}

func (d *mislDSU) Find(x int) int {
	for d.parent[x] != x {
		d.parent[x] = d.parent[d.parent[x]]
		x = d.parent[x]
	}
	return x
}

func (d *mislDSU) Union(a, b int) {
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

type mislGridCell struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

// SplitIslandsGLB decomposes inPath into connected geometric shells using spatial vertex welding,
// filters shells according to opts, and optionally writes individual GLB shells plus islands.json
// to outDir and/or a single filtered GLB to outPath. When both outPath and outDir are empty, it
// inspects the model and returns the report without writing files.
func SplitIslandsGLB(inPath, outPath, outDir string, opts IslandsOptions) (IslandsReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return IslandsReport{}, errors.New("islands: input path is required")
	}
	if err := mislNormalizeOptions(&opts); err != nil {
		return IslandsReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return IslandsReport{}, fmt.Errorf("islands: %w", err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return IslandsReport{}, fmt.Errorf("islands: %w", err)
	}

	mDir := filepath.Dir(absIn)
	mStem := mislSanitizeStem(strings.TrimSuffix(filepath.Base(absIn), filepath.Ext(absIn)))
	wrapper := filepath.Join(mDir, "_kiln_islands_wrapper.scene.yaml")
	sc, ds, err := sceneclothedit1.LoadBytes(wrapper, scenecore8.WrapModelYAML(mStem, mStem, filepath.Base(absIn)), scenecore2.LoadOptions{
		FS:                os.DirFS(mDir),
		SkipAutoLightmaps: true,
	})
	if err != nil && sc == nil {
		return IslandsReport{}, fmt.Errorf("islands: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return IslandsReport{}, fmt.Errorf("islands: load %s: %s", inPath, d.Message)
			}
		}
		return IslandsReport{}, fmt.Errorf("islands: failed to load %s", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	partsData, totalVerts, trisBefore := mislExtractParts(sc.Built)
	if trisBefore == 0 {
		return IslandsReport{}, errors.New("islands: input model contains no valid triangles")
	}

	comps := mislFindComponents(partsData, totalVerts, opts.WeldTol)
	mislSortComponents(comps)

	keptCount := 0
	trisAfter := 0
	for _, c := range comps {
		pass := c.triangles >= opts.MinTris && c.diagonal >= opts.MinSize
		if pass && opts.LargestOnly && keptCount >= 1 {
			pass = false
		}
		c.kept = pass
		if pass {
			keptCount++
			trisAfter += c.triangles
		}
	}

	report := IslandsReport{
		Input:           inPath,
		Output:          outPath,
		OutDir:          outDir,
		TotalIslands:    len(comps),
		KeptIslands:     keptCount,
		DroppedIslands:  len(comps) - keptCount,
		TrianglesBefore: trisBefore,
		TrianglesAfter:  trisAfter,
		Islands:         make([]IslandInfo, len(comps)),
	}

	keptIdx := 0
	for i, c := range comps {
		info := IslandInfo{
			Index:     i,
			Triangles: c.triangles,
			Vertices:  c.vertices,
			BoundsMin: [3]float64{float64(c.aabb.Min.X), float64(c.aabb.Min.Y), float64(c.aabb.Min.Z)},
			BoundsMax: [3]float64{float64(c.aabb.Max.X), float64(c.aabb.Max.Y), float64(c.aabb.Max.Z)},
			Diagonal:  c.diagonal,
			Kept:      c.kept,
		}
		if c.kept && strings.TrimSpace(outDir) != "" {
			info.File = fmt.Sprintf("island_%02d.glb", keptIdx)
			keptIdx++
		}
		report.Islands[i] = info
	}

	// Export per-island GLBs and islands.json before mutating sc.Built for outPath.
	if strings.TrimSpace(outDir) != "" {
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return IslandsReport{}, fmt.Errorf("islands: create out-dir: %w", err)
		}
		for i, c := range comps {
			if !c.kept {
				continue
			}
			var shift [3]float32
			if opts.CenterEach {
				shift[0] = float32((float64(c.aabb.Min.X) + float64(c.aabb.Max.X)) * 0.5)
				shift[1] = c.aabb.Min.Y
				shift[2] = float32((float64(c.aabb.Min.Z) + float64(c.aabb.Max.Z)) * 0.5)
				for axis := range 3 {
					report.Islands[i].BoundsMin[axis] -= float64(shift[axis])
					report.Islands[i].BoundsMax[axis] -= float64(shift[axis])
				}
			}

			islandName := strings.TrimSuffix(report.Islands[i].File, ".glb")
			var islandBuilt *scenemodel.Built
			var islandAnims []scenemodel.GLBAnimation
			if c.hasSkin {
				islandBuilt = mislBuildSkinnedIsland(sc.Built, partsData, c, shift)
				islandAnims = modelAnims
			} else {
				islandBuilt = mislBuildStaticIsland(islandName, partsData, c, shift)
			}

			glbBytes, _, err := sceneexportglb.ExportGLB(islandBuilt, islandAnims)
			if err != nil {
				return IslandsReport{}, fmt.Errorf("islands: export %s: %w", report.Islands[i].File, err)
			}
			dest := filepath.Join(outDir, report.Islands[i].File)
			if err := mislWriteFileAtomic(dest, glbBytes); err != nil {
				return IslandsReport{}, fmt.Errorf("islands: write %s: %w", dest, err)
			}
		}

		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		if err := enc.Encode(report); err != nil {
			return IslandsReport{}, fmt.Errorf("islands: encode islands.json: %w", err)
		}
		manifestPath := filepath.Join(outDir, "islands.json")
		if err := mislWriteFileAtomic(manifestPath, buf.Bytes()); err != nil {
			return IslandsReport{}, fmt.Errorf("islands: write %s: %w", manifestPath, err)
		}
	}

	// Export single filtered GLB to outPath.
	if strings.TrimSpace(outPath) != "" {
		if keptCount == 0 {
			return IslandsReport{}, fmt.Errorf("islands: no islands passed filter (min-tris=%d, min-size=%g)", opts.MinTris, opts.MinSize)
		}
		mislApplyFilterInPlace(sc.Built, partsData, comps)
		glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
		if err != nil {
			return IslandsReport{}, fmt.Errorf("islands: export %s: %w", outPath, err)
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return IslandsReport{}, fmt.Errorf("islands: mkdir: %w", err)
		}
		if err := mislWriteFileAtomic(outPath, glbBytes); err != nil {
			return IslandsReport{}, fmt.Errorf("islands: write %s: %w", outPath, err)
		}
	}

	return report, nil
}

func mislExtractParts(b *scenemodel.Built) ([]*mislPartData, int, int) {
	var parts []*mislPartData
	totalVerts := 0
	totalTris := 0
	for di, d := range b.Drawables {
		if d == nil || (d.Node != nil && !mislNodeChainVisible(d.Node)) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			nPos := len(p.Mesh.Positions)
			if nPos == 0 {
				continue
			}
			tris := mislValidTriangles(p.Mesh.Indices, nPos)
			if len(tris) == 0 {
				continue
			}
			wPos, wNorm, wTan, flipWinding := mislTransformPart(d.Node, p)
			parts = append(parts, &mislPartData{
				drawableIdx: di,
				partIdx:     pi,
				drawable:    d,
				part:        p,
				wPos:        wPos,
				wNorm:       wNorm,
				wTan:        wTan,
				flipWinding: flipWinding,
				tris:        tris,
				vertOffset:  totalVerts,
			})
			totalVerts += nPos
			totalTris += len(tris)
		}
	}
	return parts, totalVerts, totalTris
}

func mislFindComponents(parts []*mislPartData, totalVerts int, weldTol float64) []*mislComponent {
	dsu := mislNewDSU(totalVerts)

	invTol := 1.0 / weldTol
	tolSq := weldTol * weldTol
	grid := make(map[mislGridCell][]int, totalVerts)
	allPos := make([]math3d.Vec3, totalVerts)

	for _, pd := range parts {
		off := pd.vertOffset
		for vi, pos := range pd.wPos {
			gid := off + vi
			allPos[gid] = pos
			gx := int64(math.Floor(float64(pos.X) * invTol))
			gy := int64(math.Floor(float64(pos.Y) * invTol))
			gz := int64(math.Floor(float64(pos.Z) * invTol))
			for dx := int64(-1); dx <= 1; dx++ {
				for dy := int64(-1); dy <= 1; dy++ {
					for dz := int64(-1); dz <= 1; dz++ {
						cell := mislGridCell{X: gx + dx, Y: gy + dy, Z: gz + dz}
						for _, other := range grid[cell] {
							if dsu.Find(gid) == dsu.Find(other) {
								continue
							}
							op := allPos[other]
							ex := float64(pos.X) - float64(op.X)
							ey := float64(pos.Y) - float64(op.Y)
							ez := float64(pos.Z) - float64(op.Z)
							if ex*ex+ey*ey+ez*ez <= tolSq {
								dsu.Union(gid, other)
							}
						}
					}
				}
			}
			center := mislGridCell{X: gx, Y: gy, Z: gz}
			grid[center] = append(grid[center], gid)
		}
	}

	for _, pd := range parts {
		off := pd.vertOffset
		for _, tri := range pd.tris {
			g0 := off + int(tri[0])
			g1 := off + int(tri[1])
			g2 := off + int(tri[2])
			dsu.Union(g0, g1)
			dsu.Union(g1, g2)
		}
	}

	byRoot := make(map[int]*mislComponent)
	var comps []*mislComponent

	for pdi, pd := range parts {
		off := pd.vertOffset
		partSkinned := pd.drawable.Skin != nil || pd.part.Skin != nil
		for _, tri := range pd.tris {
			root := dsu.Find(off + int(tri[0]))
			c, ok := byRoot[root]
			if !ok {
				c = &mislComponent{
					firstOrder: len(comps),
					partTris:   make(map[int][][3]uint32),
					usedVerts:  make(map[[2]int]struct{}),
					aabb:       math3d.AABBEmpty(),
				}
				byRoot[root] = c
				comps = append(comps, c)
			}
			c.partTris[pdi] = append(c.partTris[pdi], tri)
			c.triangles++
			if partSkinned {
				c.hasSkin = true
			}
			for k := range 3 {
				vi := int(tri[k])
				c.usedVerts[[2]int{pdi, vi}] = struct{}{}
				c.aabb = c.aabb.ExpandPoint(pd.wPos[vi])
			}
		}
	}

	for _, c := range comps {
		c.vertices = len(c.usedVerts)
		dx := float64(c.aabb.Max.X) - float64(c.aabb.Min.X)
		dy := float64(c.aabb.Max.Y) - float64(c.aabb.Min.Y)
		dz := float64(c.aabb.Max.Z) - float64(c.aabb.Min.Z)
		c.diagonal = math.Sqrt(dx*dx + dy*dy + dz*dz)
		c.centroid = [3]float64{
			(float64(c.aabb.Min.X) + float64(c.aabb.Max.X)) * 0.5,
			(float64(c.aabb.Min.Y) + float64(c.aabb.Max.Y)) * 0.5,
			(float64(c.aabb.Min.Z) + float64(c.aabb.Max.Z)) * 0.5,
		}
	}

	return comps
}

func mislSortComponents(comps []*mislComponent) {
	sort.Slice(comps, func(i, j int) bool {
		a, b := comps[i], comps[j]
		if a.triangles != b.triangles {
			return a.triangles > b.triangles
		}
		for axis := range 3 {
			if a.centroid[axis] != b.centroid[axis] {
				return a.centroid[axis] < b.centroid[axis]
			}
		}
		if a.vertices != b.vertices {
			return a.vertices > b.vertices
		}
		return a.firstOrder < b.firstOrder
	})
}

func mislBuildStaticIsland(name string, parts []*mislPartData, comp *mislComponent, shift [3]float32) *scenemodel.Built {
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(name)
	_ = root.AddChild(node)

	outParts := make([]scenemodel.Part, 0, len(comp.partTris))
	var nextID uint32 = 1
	aabb := math3d.AABBEmpty()

	for pdi, pd := range parts {
		tris := comp.partTris[pdi]
		if len(tris) == 0 {
			continue
		}
		cp := mislCompactWorldPart(pd, tris, shift)
		cp.MeshID = nextID
		cp.MaterialID = nextID
		nextID++
		for _, pos := range cp.Mesh.Positions {
			aabb = aabb.ExpandPoint(pos)
		}
		outParts = append(outParts, cp)
	}
	if len(outParts) > 0 {
		node.SetLocalBounds(aabb)
	}

	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{name: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: name,
			Parts:  outParts,
		}},
		Meshes:    len(outParts),
		Materials: len(outParts),
	}
}

func mislBuildSkinnedIsland(src *scenemodel.Built, parts []*mislPartData, comp *mislComponent, shift [3]float32) *scenemodel.Built {
	drawParts := make(map[int][]scenemodel.Part)
	var nextMeshID uint32 = 1
	for pdi, pd := range parts {
		tris := comp.partTris[pdi]
		if len(tris) == 0 {
			continue
		}
		cp := mislCompactLocalPart(pd.part, tris, shift)
		cp.MeshID = nextMeshID
		nextMeshID++
		drawParts[pd.drawableIdx] = append(drawParts[pd.drawableIdx], cp)
	}

	outDrawables := make([]*scenemodel.Drawable, 0, len(drawParts))
	for di, d := range src.Drawables {
		ps := drawParts[di]
		if len(ps) == 0 {
			continue
		}
		cloned := *d
		cloned.Parts = ps
		outDrawables = append(outDrawables, &cloned)
	}

	return &scenemodel.Built{
		Layers:    src.Layers,
		Objects:   src.Objects,
		Skins:     src.Skins,
		Drawables: outDrawables,
		Meshes:    int(nextMeshID - 1),
		Materials: src.Materials,
	}
}

func mislApplyFilterInPlace(b *scenemodel.Built, parts []*mislPartData, comps []*mislComponent) {
	// Collect kept triangles per partsData index, preserving original triangle order.
	keptByPart := make([][][3]uint32, len(parts))
	// Build a fast lookup of kept component roots by checking each part's triangles in comps.
	// Since comps partition all triangles across parts, we can mark kept triangles per part via a set of triangle indices or merge kept comp slices.
	for _, c := range comps {
		if !c.kept {
			continue
		}
		for pdi, tris := range c.partTris {
			keptByPart[pdi] = append(keptByPart[pdi], tris...)
		}
	}

	drawNewParts := make([][]scenemodel.Part, len(b.Drawables))
	var nextMeshID uint32 = 1
	for pdi, pd := range parts {
		tris := keptByPart[pdi]
		if len(tris) == 0 {
			continue
		}
		cp := mislCompactLocalPart(pd.part, tris, [3]float32{})
		cp.MeshID = nextMeshID
		nextMeshID++
		drawNewParts[pd.drawableIdx] = append(drawNewParts[pd.drawableIdx], cp)
	}

	newDrawables := make([]*scenemodel.Drawable, 0, len(b.Drawables))
	for di, d := range b.Drawables {
		if d == nil {
			continue
		}
		if len(drawNewParts[di]) == 0 {
			continue
		}
		d.Parts = drawNewParts[di]
		newDrawables = append(newDrawables, d)
	}
	b.Drawables = newDrawables
	b.Meshes = int(nextMeshID - 1)
}

func mislCompactWorldPart(pd *mislPartData, tris [][3]uint32, shift [3]float32) scenemodel.Part {
	src := pd.part
	nVerts := len(pd.wPos)
	remap := make([]int32, nVerts)
	for i := range remap {
		remap[i] = -1
	}

	hasNormals := len(pd.wNorm) == nVerts
	hasUVs := len(src.Mesh.UVs) == nVerts
	hasUV2s := len(src.Mesh.UV2s) == nVerts
	hasTangents := len(pd.wTan) == nVerts
	hasColors := len(src.Mesh.Colors) == nVerts
	hasLinColors := len(src.Mesh.LinearColors) == nVerts
	hasVertColors := len(src.VertexColors) == nVerts

	estVerts := min(nVerts, len(tris)*3)
	dst := render3d.Mesh{
		Positions: make([]math3d.Vec3, 0, estVerts),
		Indices:   make([]uint32, 0, len(tris)*3),
	}
	if hasNormals {
		dst.Normals = make([]math3d.Vec3, 0, estVerts)
	}
	if hasUVs {
		dst.UVs = make([]math3d.Vec2, 0, estVerts)
	}
	if hasUV2s {
		dst.UV2s = make([]math3d.Vec2, 0, estVerts)
	}
	if hasTangents {
		dst.Tangents = make([]math3d.Vec4, 0, estVerts)
	}
	if hasColors {
		dst.Colors = make([]core.Color, 0, estVerts)
	}
	if hasLinColors {
		dst.LinearColors = make([]math3d.Vec4, 0, estVerts)
	}
	var dstVertColors []math3d.Vec4
	if hasVertColors {
		dstVertColors = make([]math3d.Vec4, 0, estVerts)
	}

	for _, tri := range tris {
		if pd.flipWinding {
			tri[1], tri[2] = tri[2], tri[1]
		}
		for _, oldIdx := range tri {
			ni := remap[oldIdx]
			if ni < 0 {
				ni = int32(len(dst.Positions))
				remap[oldIdx] = ni
				p := pd.wPos[oldIdx]
				p.X -= shift[0]
				p.Y -= shift[1]
				p.Z -= shift[2]
				dst.Positions = append(dst.Positions, p)
				if hasNormals {
					dst.Normals = append(dst.Normals, pd.wNorm[oldIdx])
				}
				if hasUVs {
					dst.UVs = append(dst.UVs, src.Mesh.UVs[oldIdx])
				}
				if hasUV2s {
					dst.UV2s = append(dst.UV2s, src.Mesh.UV2s[oldIdx])
				}
				if hasTangents {
					dst.Tangents = append(dst.Tangents, pd.wTan[oldIdx])
				}
				if hasColors {
					dst.Colors = append(dst.Colors, src.Mesh.Colors[oldIdx])
				}
				if hasLinColors {
					dst.LinearColors = append(dst.LinearColors, src.Mesh.LinearColors[oldIdx])
				}
				if hasVertColors {
					dstVertColors = append(dstVertColors, src.VertexColors[oldIdx])
				}
			}
			dst.Indices = append(dst.Indices, uint32(ni))
		}
	}

	if hasVertColors && hasLinColors {
		dst.LinearColors = dstVertColors
	}

	return scenemodel.Part{
		Mesh:         dst,
		VertexColors: dstVertColors,
		Material:     src.Material,
		MaterialID:   src.MaterialID,
	}
}

func mislCompactLocalPart(src *scenemodel.Part, tris [][3]uint32, shift [3]float32) scenemodel.Part {
	nVerts := len(src.Mesh.Positions)
	remap := make([]int32, nVerts)
	for i := range remap {
		remap[i] = -1
	}

	hasNormals := len(src.Mesh.Normals) == nVerts
	hasUVs := len(src.Mesh.UVs) == nVerts
	hasUV2s := len(src.Mesh.UV2s) == nVerts
	hasTangents := len(src.Mesh.Tangents) == nVerts
	hasColors := len(src.Mesh.Colors) == nVerts
	hasLinColors := len(src.Mesh.LinearColors) == nVerts
	hasVertColors := len(src.VertexColors) == nVerts
	hasSkin := src.Skin != nil && len(src.Skin.Joints) == nVerts && len(src.Skin.Weights) == nVerts

	estVerts := min(nVerts, len(tris)*3)
	dst := render3d.Mesh{
		Positions: make([]math3d.Vec3, 0, estVerts),
		Indices:   make([]uint32, 0, len(tris)*3),
	}
	if hasNormals {
		dst.Normals = make([]math3d.Vec3, 0, estVerts)
	}
	if hasUVs {
		dst.UVs = make([]math3d.Vec2, 0, estVerts)
	}
	if hasUV2s {
		dst.UV2s = make([]math3d.Vec2, 0, estVerts)
	}
	if hasTangents {
		dst.Tangents = make([]math3d.Vec4, 0, estVerts)
	}
	if hasColors {
		dst.Colors = make([]core.Color, 0, estVerts)
	}
	if hasLinColors {
		dst.LinearColors = make([]math3d.Vec4, 0, estVerts)
	}
	var dstVertColors []math3d.Vec4
	if hasVertColors {
		dstVertColors = make([]math3d.Vec4, 0, estVerts)
	}
	var dstSkin *scenemodel.PartSkin
	if hasSkin {
		dstSkin = &scenemodel.PartSkin{
			Joints:  make([][4]uint16, 0, estVerts),
			Weights: make([]math3d.Vec4, 0, estVerts),
		}
	}

	for _, tri := range tris {
		for _, oldIdx := range tri {
			ni := remap[oldIdx]
			if ni < 0 {
				ni = int32(len(dst.Positions))
				remap[oldIdx] = ni
				p := src.Mesh.Positions[oldIdx]
				p.X -= shift[0]
				p.Y -= shift[1]
				p.Z -= shift[2]
				dst.Positions = append(dst.Positions, p)
				if hasNormals {
					dst.Normals = append(dst.Normals, src.Mesh.Normals[oldIdx])
				}
				if hasUVs {
					dst.UVs = append(dst.UVs, src.Mesh.UVs[oldIdx])
				}
				if hasUV2s {
					dst.UV2s = append(dst.UV2s, src.Mesh.UV2s[oldIdx])
				}
				if hasTangents {
					dst.Tangents = append(dst.Tangents, src.Mesh.Tangents[oldIdx])
				}
				if hasColors {
					dst.Colors = append(dst.Colors, src.Mesh.Colors[oldIdx])
				}
				if hasLinColors {
					dst.LinearColors = append(dst.LinearColors, src.Mesh.LinearColors[oldIdx])
				}
				if hasVertColors {
					dstVertColors = append(dstVertColors, src.VertexColors[oldIdx])
				}
				if hasSkin {
					dstSkin.Joints = append(dstSkin.Joints, src.Skin.Joints[oldIdx])
					dstSkin.Weights = append(dstSkin.Weights, src.Skin.Weights[oldIdx])
				}
			}
			dst.Indices = append(dst.Indices, uint32(ni))
		}
	}

	if hasVertColors && hasLinColors {
		dst.LinearColors = dstVertColors
	}

	return scenemodel.Part{
		Mesh:         dst,
		VertexColors: dstVertColors,
		Material:     src.Material,
		MaterialID:   src.MaterialID,
		Skin:         dstSkin,
	}
}

func mislNodeChainVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func mislTransformPart(node *scene3d.Node, p *scenemodel.Part) (positions []math3d.Vec3, normals []math3d.Vec3, tangents []math3d.Vec4, flipWinding bool) {
	nPos := len(p.Mesh.Positions)
	wm := math3d.Mat4Identity()
	if node != nil {
		wm = node.WorldMatrix()
	}
	if wm == math3d.Mat4Identity() {
		return p.Mesh.Positions, p.Mesh.Normals, p.Mesh.Tangents, false
	}

	flipWinding = mislMat3Det(wm) < 0
	nm := mislNormalMatrix3(wm)

	positions = make([]math3d.Vec3, nPos)
	for i, pos := range p.Mesh.Positions {
		positions[i] = wm.TransformPoint(pos)
	}

	if len(p.Mesh.Normals) == nPos {
		normals = make([]math3d.Vec3, nPos)
		for i, n := range p.Mesh.Normals {
			tn := mislMulMat3Vec3(nm, n)
			if tn.LenSq() > 1e-12 {
				normals[i] = tn.Norm()
			} else {
				normals[i] = math3d.Vec3{Y: 1}
			}
		}
	}

	if len(p.Mesh.Tangents) == nPos {
		tangents = make([]math3d.Vec4, nPos)
		wSign := float32(1)
		if flipWinding {
			wSign = -1
		}
		for i, t := range p.Mesh.Tangents {
			tv := mislMulMat4Upper3(wm, math3d.Vec3{X: t.X, Y: t.Y, Z: t.Z})
			if tv.LenSq() > 1e-12 {
				tv = tv.Norm()
			} else {
				tv = math3d.Vec3{X: 1}
			}
			tangents[i] = math3d.Vec4{X: tv.X, Y: tv.Y, Z: tv.Z, W: t.W * wSign}
		}
	}

	return positions, normals, tangents, flipWinding
}

func mislValidTriangles(indices []uint32, nPos int) [][3]uint32 {
	indexed := len(indices) >= 3
	triCount := len(indices) / 3
	if !indexed {
		triCount = nPos / 3
	}
	if triCount == 0 {
		return nil
	}
	tris := make([][3]uint32, 0, triCount)
	for t := range triCount {
		var i0, i1, i2 uint32
		if indexed {
			i0, i1, i2 = indices[3*t], indices[3*t+1], indices[3*t+2]
		} else {
			i0, i1, i2 = uint32(3*t), uint32(3*t+1), uint32(3*t+2)
		}
		if int(i0) >= nPos || int(i1) >= nPos || int(i2) >= nPos {
			continue
		}
		if i0 == i1 || i1 == i2 || i2 == i0 {
			continue
		}
		tris = append(tris, [3]uint32{i0, i1, i2})
	}
	return tris
}

func mislMat3Det(m math3d.Mat4) float32 {
	a, b, c := m[0], m[4], m[8]
	d, e, f := m[1], m[5], m[9]
	g, h, i := m[2], m[6], m[10]
	return a*(e*i-f*h) - b*(d*i-f*g) + c*(d*h-e*g)
}

func mislNormalMatrix3(m math3d.Mat4) [9]float32 {
	a, b, c := m[0], m[4], m[8]
	d, e, f := m[1], m[5], m[9]
	g, h, i := m[2], m[6], m[10]
	c00 := e*i - f*h
	c01 := -(d*i - f*g)
	c02 := d*h - e*g
	c10 := -(b*i - c*h)
	c11 := a*i - c*g
	c12 := -(a*h - b*g)
	c20 := b*f - c*e
	c21 := -(a*f - c*d)
	c22 := a*e - b*d
	det := a*c00 + b*c01 + c*c02
	if math.Abs(float64(det)) < 1e-12 {
		return [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}
	}
	inv := 1 / det
	return [9]float32{
		c00 * inv, c01 * inv, c02 * inv,
		c10 * inv, c11 * inv, c12 * inv,
		c20 * inv, c21 * inv, c22 * inv,
	}
}

func mislMulMat3Vec3(m [9]float32, v math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: m[0]*v.X + m[1]*v.Y + m[2]*v.Z,
		Y: m[3]*v.X + m[4]*v.Y + m[5]*v.Z,
		Z: m[6]*v.X + m[7]*v.Y + m[8]*v.Z,
	}
}

func mislMulMat4Upper3(m math3d.Mat4, v math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: m[0]*v.X + m[4]*v.Y + m[8]*v.Z,
		Y: m[1]*v.X + m[5]*v.Y + m[9]*v.Z,
		Z: m[2]*v.X + m[6]*v.Y + m[10]*v.Z,
	}
}

func mislSanitizeStem(s string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	res := strings.Trim(b.String(), "_-")
	if res == "" {
		return "model"
	}
	return res
}

func mislWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".kiln-islands-*.tmp")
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
