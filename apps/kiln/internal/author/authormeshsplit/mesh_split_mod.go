package authormeshsplit

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	msplModDefaultMode    = "loose"
	msplModDefaultMinTris = 1
	msplModWeldEps        = 1e-5
)

// MeshSplitModOptions configures SplitMeshBuilt and SplitMeshGLB.
type MeshSplitModOptions struct {
	// Mode selects how geometry is separated: "loose" (connected components),
	// "material" (per unique material), or "submesh" (per input primitive).
	Mode string
	// Prefix is the output filename prefix. When empty in SplitMeshGLB, it is
	// derived from the input filename stem; otherwise it defaults to "part".
	Prefix string
	// Recenter shifts each split part's pivot to X/Z center = 0 and Y-min = 0.
	Recenter bool
	// MinTris skips parts with fewer than MinTris triangles (default 1, >= 1).
	MinTris int
}

// DefaultMeshSplitModOptions returns the default options for SplitMeshBuilt and SplitMeshGLB.
func DefaultMeshSplitModOptions() MeshSplitModOptions {
	return MeshSplitModOptions{
		Mode:     msplModDefaultMode,
		Prefix:   "",
		Recenter: false,
		MinTris:  msplModDefaultMinTris,
	}
}

// ParseMeshSplitModMode validates and canonicalizes a meshsplit mode name.
func ParseMeshSplitModMode(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "loose":
		return "loose", nil
	case "material":
		return "material", nil
	case "submesh":
		return "submesh", nil
	default:
		return "", fmt.Errorf("unknown mode %q (want loose, material, or submesh)", s)
	}
}

// MeshSplitModPart describes one split output part.
type MeshSplitModPart struct {
	Index     int        `json:"index"`
	Name      string     `json:"name"`
	Filename  string     `json:"filename"`
	Material  string     `json:"material,omitempty"`
	Triangles int        `json:"triangles"`
	Vertices  int        `json:"vertices"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
	FileBytes int        `json:"fileBytes,omitempty"`
}

// MeshSplitModReport summarizes a SplitMeshBuilt or SplitMeshGLB run.
type MeshSplitModReport struct {
	InputPath      string             `json:"inputPath,omitempty"`
	OutDir         string             `json:"outDir,omitempty"`
	Mode           string             `json:"mode"`
	InputTriangles int                `json:"inputTriangles"`
	PartCount      int                `json:"partCount"`
	SkippedParts   int                `json:"skippedParts"`
	Parts          []MeshSplitModPart `json:"parts"`
}

func msplModNormalizeOptions(opts *MeshSplitModOptions) error {
	mode, err := ParseMeshSplitModMode(opts.Mode)
	if err != nil {
		return fmt.Errorf("meshsplit: %w", err)
	}
	opts.Mode = mode
	if opts.MinTris == 0 {
		opts.MinTris = msplModDefaultMinTris
	}
	if opts.MinTris < 1 {
		return fmt.Errorf("meshsplit: min-tris must be >= 1, got %d", opts.MinTris)
	}
	opts.Prefix = msplModSanitize(opts.Prefix)
	if opts.Prefix == "" {
		opts.Prefix = "part"
	}
	return nil
}

type msplModMatSlot struct {
	key  string
	name string
	mat  scenemodel.Material
}

type msplModWorldPrim struct {
	matSlot    int
	matName    string
	positions  []math3d.Vec3
	normals    []math3d.Vec3
	tangents   []math3d.Vec4
	uvs        []math3d.Vec2
	uv2s       []math3d.Vec2
	colors     []core.Color
	linColors  []math3d.Vec4
	vertColors []math3d.Vec4
	triangles  [][3]uint32
}

type msplModBucket struct {
	matSlot      int
	mesh         render3d.Mesh
	vertexColors []math3d.Vec4
	hasNormals   bool
	hasTangents  bool
	hasUVs       bool
	hasUV2s      bool
	hasColors    bool
	hasLinColors bool
	hasVertColor bool
}

func (bk *msplModBucket) appendVert(src *msplModWorldPrim, vi uint32) uint32 {
	idx := int(vi)
	prev := len(bk.mesh.Positions)
	dst := uint32(prev)
	bk.mesh.Positions = append(bk.mesh.Positions, src.positions[idx])

	hasN := len(src.normals) == len(src.positions)
	if hasN && !bk.hasNormals {
		bk.hasNormals = true
		bk.mesh.Normals = make([]math3d.Vec3, prev, prev+1)
		for i := range prev {
			bk.mesh.Normals[i] = math3d.Vec3{Y: 1}
		}
	}
	if bk.hasNormals {
		if hasN {
			bk.mesh.Normals = append(bk.mesh.Normals, src.normals[idx])
		} else {
			bk.mesh.Normals = append(bk.mesh.Normals, math3d.Vec3{Y: 1})
		}
	}

	hasT := len(src.tangents) == len(src.positions)
	if hasT && !bk.hasTangents {
		bk.hasTangents = true
		bk.mesh.Tangents = make([]math3d.Vec4, prev, prev+1)
		for i := range prev {
			bk.mesh.Tangents[i] = math3d.Vec4{X: 1, W: 1}
		}
	}
	if bk.hasTangents {
		if hasT {
			bk.mesh.Tangents = append(bk.mesh.Tangents, src.tangents[idx])
		} else {
			bk.mesh.Tangents = append(bk.mesh.Tangents, math3d.Vec4{X: 1, W: 1})
		}
	}

	hasUV := len(src.uvs) == len(src.positions)
	if hasUV && !bk.hasUVs {
		bk.hasUVs = true
		bk.mesh.UVs = make([]math3d.Vec2, prev, prev+1)
	}
	if bk.hasUVs {
		if hasUV {
			bk.mesh.UVs = append(bk.mesh.UVs, src.uvs[idx])
		} else {
			bk.mesh.UVs = append(bk.mesh.UVs, math3d.Vec2{})
		}
	}

	hasUV2 := len(src.uv2s) == len(src.positions)
	if hasUV2 && !bk.hasUV2s {
		bk.hasUV2s = true
		bk.mesh.UV2s = make([]math3d.Vec2, prev, prev+1)
	}
	if bk.hasUV2s {
		if hasUV2 {
			bk.mesh.UV2s = append(bk.mesh.UV2s, src.uv2s[idx])
		} else {
			bk.mesh.UV2s = append(bk.mesh.UV2s, math3d.Vec2{})
		}
	}

	hasC := len(src.colors) == len(src.positions)
	if hasC && !bk.hasColors {
		bk.hasColors = true
		bk.mesh.Colors = make([]core.Color, prev, prev+1)
		for i := range prev {
			bk.mesh.Colors[i] = 0xFFFFFFFF
		}
	}
	if bk.hasColors {
		if hasC {
			bk.mesh.Colors = append(bk.mesh.Colors, src.colors[idx])
		} else {
			bk.mesh.Colors = append(bk.mesh.Colors, 0xFFFFFFFF)
		}
	}

	hasLC := len(src.linColors) == len(src.positions)
	if hasLC && !bk.hasLinColors {
		bk.hasLinColors = true
		bk.mesh.LinearColors = make([]math3d.Vec4, prev, prev+1)
		for i := range prev {
			bk.mesh.LinearColors[i] = math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
		}
	}
	if bk.hasLinColors {
		if hasLC {
			bk.mesh.LinearColors = append(bk.mesh.LinearColors, src.linColors[idx])
		} else {
			bk.mesh.LinearColors = append(bk.mesh.LinearColors, math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1})
		}
	}

	hasVC := len(src.vertColors) == len(src.positions)
	if hasVC && !bk.hasVertColor {
		bk.hasVertColor = true
		bk.vertexColors = make([]math3d.Vec4, prev, prev+1)
		for i := range prev {
			bk.vertexColors[i] = math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
		}
	}
	if bk.hasVertColor {
		if hasVC {
			bk.vertexColors = append(bk.vertexColors, src.vertColors[idx])
		} else {
			bk.vertexColors = append(bk.vertexColors, math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1})
		}
	}

	return dst
}

type msplModCandidate struct {
	buckets   []*msplModBucket
	triangles int
	vertices  int
	bounds    math3d.AABB
	matName   string
	matKey    string
	order     int
}

// SplitMeshBuilt separates a built scene into self-contained parts according to
// opts without mutating b.
func SplitMeshBuilt(b *scenemodel.Built, opts MeshSplitModOptions) ([]*scenemodel.Built, MeshSplitModReport, error) {
	if b == nil {
		return nil, MeshSplitModReport{}, errors.New("meshsplit: nil built scene")
	}
	if err := msplModNormalizeOptions(&opts); err != nil {
		return nil, MeshSplitModReport{}, err
	}

	prims, matSlots, inputTris := msplModExtractWorldPrims(b)
	if len(prims) == 0 || inputTris == 0 {
		return nil, MeshSplitModReport{}, errors.New("meshsplit: model has no visible geometry to split")
	}

	var candidates []*msplModCandidate
	switch opts.Mode {
	case "loose":
		candidates = msplModByLoose(prims, matSlots)
	case "material":
		candidates = msplModByMaterial(prims, matSlots)
	case "submesh":
		candidates = msplModBySubmesh(prims, matSlots)
	}

	kept := make([]*msplModCandidate, 0, len(candidates))
	skipped := 0
	for _, c := range candidates {
		if c.triangles < opts.MinTris {
			skipped++
			continue
		}
		kept = append(kept, c)
	}

	switch opts.Mode {
	case "loose":
		msplModSortLoose(kept)
	case "material":
		msplModSortMaterial(kept)
	}

	usedNames := make(map[string]int, len(kept))
	builtParts := make([]*scenemodel.Built, 0, len(kept))
	partInfos := make([]MeshSplitModPart, 0, len(kept))

	for i, c := range kept {
		var partName string
		if opts.Mode == "material" {
			slug := msplModSanitize(c.matName)
			if slug == "" {
				slug = fmt.Sprintf("material_%03d", i)
			}
			base := opts.Prefix + "_" + slug
			if n := usedNames[base]; n > 0 {
				usedNames[base] = n + 1
				partName = fmt.Sprintf("%s_%d", base, n+1)
			} else {
				usedNames[base] = 1
				partName = base
			}
		} else {
			partName = fmt.Sprintf("%s_%03d", opts.Prefix, i)
		}

		aabb := c.bounds
		if opts.Recenter {
			ox := (float64(aabb.Min.X) + float64(aabb.Max.X)) * 0.5
			oy := float64(aabb.Min.Y)
			oz := (float64(aabb.Min.Z) + float64(aabb.Max.Z)) * 0.5
			aabb = msplModRecenterBuckets(c.buckets, ox, oy, oz)
		}

		built := msplModBuildScene(partName, c.buckets, matSlots, aabb)
		builtParts = append(builtParts, built)
		partInfos = append(partInfos, MeshSplitModPart{
			Index:     i,
			Name:      partName,
			Filename:  partName + ".glb",
			Material:  c.matName,
			Triangles: c.triangles,
			Vertices:  c.vertices,
			BoundsMin: [3]float64{float64(aabb.Min.X), float64(aabb.Min.Y), float64(aabb.Min.Z)},
			BoundsMax: [3]float64{float64(aabb.Max.X), float64(aabb.Max.Y), float64(aabb.Max.Z)},
		})
	}

	report := MeshSplitModReport{
		Mode:           opts.Mode,
		InputTriangles: inputTris,
		PartCount:      len(partInfos),
		SkippedParts:   skipped,
		Parts:          partInfos,
	}
	return builtParts, report, nil
}

// SplitMeshGLB loads a GLB file from inPath, splits it according to opts, and
// writes each resulting part as an individual GLB file into outDir.
func SplitMeshGLB(inPath, outDir string, opts MeshSplitModOptions) (MeshSplitModReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshSplitModReport{}, errors.New("meshsplit: empty input path")
	}
	if strings.TrimSpace(outDir) == "" {
		return MeshSplitModReport{}, errors.New("meshsplit: empty output directory")
	}
	if strings.TrimSpace(opts.Prefix) == "" {
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		opts.Prefix = msplModSanitize(stem)
	}
	if err := msplModNormalizeOptions(&opts); err != nil {
		return MeshSplitModReport{}, err
	}

	absModel, err := filepath.Abs(inPath)
	if err != nil {
		return MeshSplitModReport{}, fmt.Errorf("meshsplit: resolve input: %w", err)
	}
	if _, err := os.Stat(absModel); err != nil {
		return MeshSplitModReport{}, fmt.Errorf("meshsplit: stat input: %w", err)
	}

	mDir := filepath.Dir(absModel)
	mStem := msplModSanitize(strings.TrimSuffix(filepath.Base(absModel), filepath.Ext(absModel)))
	if mStem == "" {
		mStem = "model"
	}
	wrapper := filepath.Join(mDir, "_kiln_meshsplit_wrapper.scene.yaml")
	sc, _, err := sceneclothedit1.LoadBytes(wrapper, scenecore8.WrapModelYAML(mStem, mStem, filepath.Base(absModel)), scenecore2.LoadOptions{FS: os.DirFS(mDir)})
	if err != nil || sc == nil || sc.Built == nil {
		if err != nil {
			return MeshSplitModReport{}, fmt.Errorf("meshsplit: load %s: %w", inPath, err)
		}
		return MeshSplitModReport{}, fmt.Errorf("meshsplit: failed to load %s", inPath)
	}

	builtParts, report, err := SplitMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshSplitModReport{}, err
	}

	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return MeshSplitModReport{}, fmt.Errorf("meshsplit: create out-dir: %w", err)
	}

	for i, part := range builtParts {
		glbBytes, _, err := sceneexportglb.ExportGLB(part, nil)
		if err != nil {
			return MeshSplitModReport{}, fmt.Errorf("meshsplit: export %s: %w", report.Parts[i].Filename, err)
		}
		dest := filepath.Join(outDir, report.Parts[i].Filename)
		if err := msplModWriteFileAtomic(dest, glbBytes); err != nil {
			return MeshSplitModReport{}, fmt.Errorf("meshsplit: write %s: %w", dest, err)
		}
		report.Parts[i].FileBytes = len(glbBytes)
	}

	report.InputPath = inPath
	report.OutDir = outDir
	return report, nil
}

type msplModGLTFMatInfo struct {
	modelKey string
	matIdx   int
	name     string
}

func msplModResolveGLTFMaterials(b *scenemodel.Built) map[*scenemodel.Part]msplModGLTFMatInfo {
	out := make(map[*scenemodel.Part]msplModGLTFMatInfo)
	if b == nil || len(b.Models) == 0 {
		return out
	}
	byNode := make(map[*scene3d.Node]*scenemodel.Drawable, len(b.Drawables))
	for _, d := range b.Drawables {
		if d != nil && d.Node != nil {
			byNode[d.Node] = d
		}
	}
	modelKeys := make([]string, 0, len(b.Models))
	for k := range b.Models {
		modelKeys = append(modelKeys, k)
	}
	sort.Strings(modelKeys)

	for _, mk := range modelKeys {
		m := b.Models[mk]
		if m == nil || m.Doc == nil {
			continue
		}
		for ni, n := range m.Nodes {
			if n == nil || ni >= len(m.Doc.Nodes) {
				continue
			}
			d := byNode[n]
			if d == nil {
				continue
			}
			meshIdx := m.Doc.Nodes[ni].Mesh
			if meshIdx < 0 || meshIdx >= len(m.Doc.Meshes) {
				continue
			}
			var mats []int
			for _, prim := range m.Doc.Meshes[meshIdx].Primitives {
				if prim.Mode == gltf.ModeTriangles || prim.Mode == gltf.ModeTriangleStrip || prim.Mode == gltf.ModeTriangleFan {
					mats = append(mats, prim.Material)
				}
			}
			if len(mats) != len(d.Parts) {
				continue
			}
			for pi, mi := range mats {
				if mi < 0 || mi >= len(m.Doc.Materials) {
					continue
				}
				out[&d.Parts[pi]] = msplModGLTFMatInfo{
					modelKey: mk,
					matIdx:   mi,
					name:     strings.TrimSpace(m.Doc.Materials[mi].Name),
				}
			}
		}
	}
	return out
}

func msplModMaterialIdentity(p *scenemodel.Part, gi msplModGLTFMatInfo) (key, name string) {
	if n := strings.TrimSpace(p.Material.Name); n != "" {
		return "name:" + n, n
	}
	if gi.name != "" {
		return "name:" + gi.name, gi.name
	}
	if gi.modelKey != "" {
		return fmt.Sprintf("gltf:%s:%d", gi.modelKey, gi.matIdx), fmt.Sprintf("material_%d", gi.matIdx)
	}
	return fmt.Sprintf("id:%d", p.MaterialID), fmt.Sprintf("material_%d", p.MaterialID)
}

func msplModNodeChainVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func msplModExtractWorldPrims(b *scenemodel.Built) ([]*msplModWorldPrim, []msplModMatSlot, int) {
	partGLTF := msplModResolveGLTFMaterials(b)
	matKeyToSlot := make(map[string]int)
	var matSlots []msplModMatSlot
	var prims []*msplModWorldPrim
	totalTris := 0

	for _, d := range b.Drawables {
		if d == nil || (d.Node != nil && !msplModNodeChainVisible(d.Node)) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			nPos := len(p.Mesh.Positions)
			if nPos == 0 {
				continue
			}
			wPos, wNorm, wTan, flipWinding := msplModTransformPart(d.Node, p)
			tris := msplModValidTriangles(p.Mesh.Indices, nPos, flipWinding)
			if len(tris) == 0 {
				continue
			}

			key, name := msplModMaterialIdentity(p, partGLTF[p])
			slot, ok := matKeyToSlot[key]
			if !ok {
				mat := p.Material
				mat.Name = name
				slot = len(matSlots)
				matKeyToSlot[key] = slot
				matSlots = append(matSlots, msplModMatSlot{
					key:  key,
					name: name,
					mat:  mat,
				})
			}

			totalTris += len(tris)
			prims = append(prims, &msplModWorldPrim{
				matSlot:    slot,
				matName:    matSlots[slot].name,
				positions:  wPos,
				normals:    wNorm,
				tangents:   wTan,
				uvs:        p.Mesh.UVs,
				uv2s:       p.Mesh.UV2s,
				colors:     p.Mesh.Colors,
				linColors:  p.Mesh.LinearColors,
				vertColors: p.VertexColors,
				triangles:  tris,
			})
		}
	}
	return prims, matSlots, totalTris
}

func msplModTransformPart(node *scene3d.Node, p *scenemodel.Part) (positions []math3d.Vec3, normals []math3d.Vec3, tangents []math3d.Vec4, flipWinding bool) {
	nPos := len(p.Mesh.Positions)
	wm := math3d.Mat4Identity()
	if node != nil {
		wm = node.WorldMatrix()
	}
	if wm == math3d.Mat4Identity() {
		return p.Mesh.Positions, p.Mesh.Normals, p.Mesh.Tangents, false
	}

	flipWinding = msplModMat3Det(wm) < 0
	nm := msplModNormalMatrix3(wm)

	positions = make([]math3d.Vec3, nPos)
	for i, pos := range p.Mesh.Positions {
		positions[i] = wm.TransformPoint(pos)
	}

	if len(p.Mesh.Normals) == nPos {
		normals = make([]math3d.Vec3, nPos)
		for i, n := range p.Mesh.Normals {
			tn := msplModMulMat3Vec3(nm, n)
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
			tv := msplModMulMat4Upper3(wm, math3d.Vec3{X: t.X, Y: t.Y, Z: t.Z})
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

func msplModValidTriangles(indices []uint32, nPos int, flipWinding bool) [][3]uint32 {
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
		if flipWinding {
			i1, i2 = i2, i1
		}
		tris = append(tris, [3]uint32{i0, i1, i2})
	}
	return tris
}

type msplModDSU struct {
	parent []int
	rank   []uint8
}

func msplModNewDSU(n int) *msplModDSU {
	p := make([]int, n)
	for i := range n {
		p[i] = i
	}
	return &msplModDSU{parent: p, rank: make([]uint8, n)}
}

func (d *msplModDSU) Find(x int) int {
	for d.parent[x] != x {
		d.parent[x] = d.parent[d.parent[x]]
		x = d.parent[x]
	}
	return x
}

func (d *msplModDSU) Union(a, b int) {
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

type msplModGridCell struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type msplModPrimVert struct {
	primIdx int
	vertIdx uint32
}

func msplModByLoose(prims []*msplModWorldPrim, matSlots []msplModMatSlot) []*msplModCandidate {
	primOffsets := make([]int, len(prims))
	totalVerts := 0
	for pi, pr := range prims {
		primOffsets[pi] = totalVerts
		totalVerts += len(pr.positions)
	}
	dsu := msplModNewDSU(totalVerts)

	invEps := 1.0 / msplModWeldEps
	epsSq := msplModWeldEps * msplModWeldEps
	grid := make(map[msplModGridCell][]int, totalVerts)
	allPos := make([]math3d.Vec3, totalVerts)

	for pi, pr := range prims {
		off := primOffsets[pi]
		for vi, pos := range pr.positions {
			gid := off + vi
			allPos[gid] = pos
			gx := int64(math.Floor(float64(pos.X) * invEps))
			gy := int64(math.Floor(float64(pos.Y) * invEps))
			gz := int64(math.Floor(float64(pos.Z) * invEps))
			for dx := int64(-1); dx <= 1; dx++ {
				for dy := int64(-1); dy <= 1; dy++ {
					for dz := int64(-1); dz <= 1; dz++ {
						cell := msplModGridCell{X: gx + dx, Y: gy + dy, Z: gz + dz}
						for _, other := range grid[cell] {
							op := allPos[other]
							ddx := float64(pos.X - op.X)
							ddy := float64(pos.Y - op.Y)
							ddz := float64(pos.Z - op.Z)
							if ddx*ddx+ddy*ddy+ddz*ddz <= epsSq {
								dsu.Union(gid, other)
							}
						}
					}
				}
			}
			home := msplModGridCell{X: gx, Y: gy, Z: gz}
			grid[home] = append(grid[home], gid)
		}
		for _, tri := range pr.triangles {
			g0 := off + int(tri[0])
			g1 := off + int(tri[1])
			g2 := off + int(tri[2])
			dsu.Union(g0, g1)
			dsu.Union(g1, g2)
		}
	}

	type compBuilder struct {
		order       int
		bucketByMat map[int]*msplModBucket
		bucketOrder []int
		vertMap     map[int]map[msplModPrimVert]uint32
	}

	comps := make(map[int]*compBuilder)
	var compOrder []int

	for pi, pr := range prims {
		off := primOffsets[pi]
		for _, tri := range pr.triangles {
			root := dsu.Find(off + int(tri[0]))
			cb := comps[root]
			if cb == nil {
				cb = &compBuilder{
					order:       len(compOrder),
					bucketByMat: make(map[int]*msplModBucket),
					vertMap:     make(map[int]map[msplModPrimVert]uint32),
				}
				comps[root] = cb
				compOrder = append(compOrder, root)
			}
			bk := cb.bucketByMat[pr.matSlot]
			if bk == nil {
				bk = &msplModBucket{matSlot: pr.matSlot}
				cb.bucketByMat[pr.matSlot] = bk
				cb.bucketOrder = append(cb.bucketOrder, pr.matSlot)
				cb.vertMap[pr.matSlot] = make(map[msplModPrimVert]uint32)
			}
			vm := cb.vertMap[pr.matSlot]
			for _, vi := range tri {
				key := msplModPrimVert{primIdx: pi, vertIdx: vi}
				dst, ok := vm[key]
				if !ok {
					dst = bk.appendVert(pr, vi)
					vm[key] = dst
				}
				bk.mesh.Indices = append(bk.mesh.Indices, dst)
			}
		}
	}

	out := make([]*msplModCandidate, 0, len(compOrder))
	for _, root := range compOrder {
		cb := comps[root]
		buckets := make([]*msplModBucket, 0, len(cb.bucketOrder))
		for _, ms := range cb.bucketOrder {
			buckets = append(buckets, cb.bucketByMat[ms])
		}
		out = append(out, msplModFinalizeCandidate(buckets, matSlots, cb.order))
	}
	return out
}

func msplModByMaterial(prims []*msplModWorldPrim, matSlots []msplModMatSlot) []*msplModCandidate {
	bucketByMat := make(map[int]*msplModBucket, len(matSlots))
	vertMapByMat := make(map[int]map[msplModPrimVert]uint32, len(matSlots))
	var matOrder []int

	for pi, pr := range prims {
		bk := bucketByMat[pr.matSlot]
		if bk == nil {
			bk = &msplModBucket{matSlot: pr.matSlot}
			bucketByMat[pr.matSlot] = bk
			vertMapByMat[pr.matSlot] = make(map[msplModPrimVert]uint32)
			matOrder = append(matOrder, pr.matSlot)
		}
		vm := vertMapByMat[pr.matSlot]
		for _, tri := range pr.triangles {
			for _, vi := range tri {
				key := msplModPrimVert{primIdx: pi, vertIdx: vi}
				dst, ok := vm[key]
				if !ok {
					dst = bk.appendVert(pr, vi)
					vm[key] = dst
				}
				bk.mesh.Indices = append(bk.mesh.Indices, dst)
			}
		}
	}

	out := make([]*msplModCandidate, 0, len(matOrder))
	for idx, ms := range matOrder {
		c := msplModFinalizeCandidate([]*msplModBucket{bucketByMat[ms]}, matSlots, idx)
		c.matName = matSlots[ms].name
		c.matKey = matSlots[ms].key
		out = append(out, c)
	}
	return out
}

func msplModBySubmesh(prims []*msplModWorldPrim, matSlots []msplModMatSlot) []*msplModCandidate {
	out := make([]*msplModCandidate, 0, len(prims))
	for pi, pr := range prims {
		bk := &msplModBucket{matSlot: pr.matSlot}
		vm := make(map[uint32]uint32, len(pr.positions))
		for _, tri := range pr.triangles {
			for _, vi := range tri {
				dst, ok := vm[vi]
				if !ok {
					dst = bk.appendVert(pr, vi)
					vm[vi] = dst
				}
				bk.mesh.Indices = append(bk.mesh.Indices, dst)
			}
		}
		c := msplModFinalizeCandidate([]*msplModBucket{bk}, matSlots, pi)
		c.matName = matSlots[pr.matSlot].name
		c.matKey = matSlots[pr.matSlot].key
		out = append(out, c)
	}
	return out
}

func msplModFinalizeCandidate(buckets []*msplModBucket, matSlots []msplModMatSlot, order int) *msplModCandidate {
	aabb := math3d.AABBEmpty()
	tris := 0
	verts := 0
	names := make([]string, 0, len(buckets))
	seenName := make(map[string]bool, len(buckets))
	for _, bk := range buckets {
		verts += len(bk.mesh.Positions)
		tris += len(bk.mesh.Indices) / 3
		for _, pos := range bk.mesh.Positions {
			aabb = aabb.ExpandPoint(pos)
		}
		n := matSlots[bk.matSlot].name
		if n != "" && !seenName[n] {
			seenName[n] = true
			names = append(names, n)
		}
	}
	return &msplModCandidate{
		buckets:   buckets,
		triangles: tris,
		vertices:  verts,
		bounds:    aabb,
		matName:   strings.Join(names, ","),
		order:     order,
	}
}

func msplModSortLoose(cs []*msplModCandidate) {
	center := func(b math3d.AABB) [3]float64 {
		return [3]float64{
			(float64(b.Min.X) + float64(b.Max.X)) * 0.5,
			(float64(b.Min.Y) + float64(b.Max.Y)) * 0.5,
			(float64(b.Min.Z) + float64(b.Max.Z)) * 0.5,
		}
	}
	sort.Slice(cs, func(i, j int) bool {
		a, b := cs[i], cs[j]
		if a.triangles != b.triangles {
			return a.triangles > b.triangles
		}
		ca, cb := center(a.bounds), center(b.bounds)
		for axis := range 3 {
			if ca[axis] != cb[axis] {
				return ca[axis] < cb[axis]
			}
		}
		if a.vertices != b.vertices {
			return a.vertices > b.vertices
		}
		return a.order < b.order
	})
}

func msplModSortMaterial(cs []*msplModCandidate) {
	sort.Slice(cs, func(i, j int) bool {
		a, b := cs[i], cs[j]
		if a.matName != b.matName {
			return a.matName < b.matName
		}
		if a.matKey != b.matKey {
			return a.matKey < b.matKey
		}
		return a.order < b.order
	})
}

func msplModRecenterBuckets(buckets []*msplModBucket, ox, oy, oz float64) math3d.AABB {
	fx, fy, fz := float32(ox), float32(oy), float32(oz)
	aabb := math3d.AABBEmpty()
	for _, bk := range buckets {
		for i := range bk.mesh.Positions {
			p := bk.mesh.Positions[i]
			p.X -= fx
			p.Y -= fy
			p.Z -= fz
			bk.mesh.Positions[i] = p
			aabb = aabb.ExpandPoint(p)
		}
	}
	return aabb
}

func msplModBuildScene(partName string, buckets []*msplModBucket, matSlots []msplModMatSlot, aabb math3d.AABB) *scenemodel.Built {
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(partName)
	_ = root.AddChild(node)

	parts := make([]scenemodel.Part, 0, len(buckets))
	var nextID uint32 = 1
	for _, bk := range buckets {
		if len(bk.mesh.Positions) == 0 || len(bk.mesh.Indices) < 3 {
			continue
		}
		if len(bk.vertexColors) == len(bk.mesh.Positions) && len(bk.mesh.LinearColors) == len(bk.mesh.Positions) {
			bk.mesh.LinearColors = bk.vertexColors
		}
		parts = append(parts, scenemodel.Part{
			MeshID:       nextID,
			MaterialID:   nextID,
			Mesh:         bk.mesh,
			Material:     matSlots[bk.matSlot].mat,
			VertexColors: bk.vertexColors,
		})
		nextID++
	}
	if len(parts) > 0 {
		node.SetLocalBounds(aabb)
	}

	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{partName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: partName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}
}

func msplModSanitize(s string) string {
	var b strings.Builder
	prevUnderscore := false
	for _, r := range strings.TrimSpace(s) {
		ok := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_'
		if ok {
			b.WriteRune(r)
			prevUnderscore = r == '_'
		} else if !prevUnderscore && b.Len() > 0 {
			b.WriteByte('_')
			prevUnderscore = true
		}
	}
	return strings.Trim(b.String(), "_-")
}

func msplModWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".kiln-meshsplit-*.tmp")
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

func msplModMat3Det(m math3d.Mat4) float32 {
	a, b, c := m[0], m[4], m[8]
	d, e, f := m[1], m[5], m[9]
	g, h, i := m[2], m[6], m[10]
	return a*(e*i-f*h) - b*(d*i-f*g) + c*(d*h-e*g)
}

func msplModNormalMatrix3(m math3d.Mat4) [9]float32 {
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

func msplModMulMat3Vec3(m [9]float32, v math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: m[0]*v.X + m[1]*v.Y + m[2]*v.Z,
		Y: m[3]*v.X + m[4]*v.Y + m[5]*v.Z,
		Z: m[6]*v.X + m[7]*v.Y + m[8]*v.Z,
	}
}

func msplModMulMat4Upper3(m math3d.Mat4, v math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: m[0]*v.X + m[4]*v.Y + m[8]*v.Z,
		Y: m[1]*v.X + m[5]*v.Y + m[9]*v.Z,
		Z: m[2]*v.X + m[6]*v.Y + m[10]*v.Z,
	}
}
