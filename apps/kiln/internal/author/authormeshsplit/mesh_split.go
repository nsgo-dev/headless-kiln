package authormeshsplit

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

// MeshSplitMode selects how SplitBuiltMesh separates an input model into parts.
type MeshSplitMode string

const (
	// MeshSplitLoose separates spatially disconnected triangle shells (Blender Separate by Loose Parts).
	MeshSplitLoose MeshSplitMode = "loose"
	// MeshSplitMaterial groups primitives by material slot name/index (Blender Separate by Material).
	MeshSplitMaterial MeshSplitMode = "material"
	// MeshSplitPrimitive emits one GLB per mesh primitive in the input.
	MeshSplitPrimitive MeshSplitMode = "primitive"
	// MeshSplitNormals separates face sets grown across edges whose dihedral angle is at most AngleDeg (Blender Face Sets from Normals, then Face Set Extract), so a hard-surface model falls apart into its panels.
	MeshSplitNormals MeshSplitMode = "normals"

	// DefaultMeshSplitMinTris is the default minimum triangle count kept by SplitBuiltMesh.
	DefaultMeshSplitMinTris = 1
	// DefaultMeshSplitAngleDeg is the default face-set angle of MeshSplitNormals.
	DefaultMeshSplitAngleDeg = 30.0

	msplitPosEps = 1e-5
)

// ParseMeshSplitMode parses a separation mode string ("loose", "material", "primitive", or "normals").
func ParseMeshSplitMode(s string) (MeshSplitMode, error) {
	switch MeshSplitMode(strings.ToLower(strings.TrimSpace(s))) {
	case "", MeshSplitLoose:
		return MeshSplitLoose, nil
	case MeshSplitMaterial:
		return MeshSplitMaterial, nil
	case MeshSplitPrimitive:
		return MeshSplitPrimitive, nil
	case MeshSplitNormals:
		return MeshSplitNormals, nil
	default:
		return "", fmt.Errorf("unknown split mode %q (want loose, material, primitive, or normals)", s)
	}
}

// MeshSplitOptions configures SplitBuiltMesh and SplitBuiltMeshToDir.
type MeshSplitOptions struct {
	// Mode selects the separation strategy (default MeshSplitLoose).
	Mode MeshSplitMode
	// Recenter shifts each extracted part's pivot to its bottom-center (X/Z=0, minY=0) and records its original world offset.
	Recenter bool
	// MinTris drops parts with fewer than MinTris triangles (default DefaultMeshSplitMinTris).
	MinTris int
	// AngleDeg is the largest dihedral angle in degrees between two faces of one face set for MeshSplitNormals; 0 keeps only coplanar faces together.
	AngleDeg float64
	// Prefix is the filename prefix for emitted GLB parts (default "part" or input basename).
	Prefix string
	// Input is the input path recorded in manifest.json.
	Input string
}

// DefaultMeshSplitOptions returns the default Blender-style mesh separation settings.
func DefaultMeshSplitOptions() MeshSplitOptions {
	return MeshSplitOptions{
		Mode:     MeshSplitLoose,
		Recenter: false,
		MinTris:  DefaultMeshSplitMinTris,
		AngleDeg: DefaultMeshSplitAngleDeg,
	}
}

// MeshSplitBounds records an axis-aligned bounding box in metres.
type MeshSplitBounds struct {
	Min [3]float64 `json:"min"`
	Max [3]float64 `json:"max"`
}

// MeshSplitPartInfo describes one emitted GLB part in manifest.json.
type MeshSplitPartInfo struct {
	Index          int             `json:"index"`
	Name           string          `json:"name"`
	File           string          `json:"file"`
	Material       string          `json:"material,omitempty"`
	Vertices       int             `json:"vertices"`
	Triangles      int             `json:"triangles"`
	OriginalOffset [3]float64      `json:"originalOffset"`
	Bounds         MeshSplitBounds `json:"bounds"`
}

// MeshSplitPart pairs an emitted part's manifest metadata with its self-contained Built scene.
type MeshSplitPart struct {
	Info  MeshSplitPartInfo
	Built *scenemodel.Built
}

// MeshSplitReport is written to <out-dir>/manifest.json and returned by SplitBuiltMesh / SplitBuiltMeshToDir.
type MeshSplitReport struct {
	Mode         MeshSplitMode       `json:"mode"`
	AngleDeg     float64             `json:"angleDeg,omitempty"`
	Input        string              `json:"input"`
	PartsCount   int                 `json:"partsCount"`
	SkippedParts int                 `json:"skippedParts"`
	Parts        []MeshSplitPartInfo `json:"parts"`
}

func msplitNormalizeOptions(opts *MeshSplitOptions) error {
	mode, err := ParseMeshSplitMode(string(opts.Mode))
	if err != nil {
		return fmt.Errorf("meshsplit: %w", err)
	}
	opts.Mode = mode
	if opts.MinTris == 0 {
		opts.MinTris = DefaultMeshSplitMinTris
	}
	if opts.MinTris < 1 {
		return fmt.Errorf("meshsplit: min-tris must be >= 1, got %d", opts.MinTris)
	}
	if opts.Mode == MeshSplitNormals {
		if math.IsNaN(opts.AngleDeg) || opts.AngleDeg < 0 || opts.AngleDeg > 180 {
			return fmt.Errorf("meshsplit: angle must be in [0, 180] degrees, got %v", opts.AngleDeg)
		}
	} else {
		opts.AngleDeg = 0
	}
	opts.Prefix = strings.TrimSpace(opts.Prefix)
	if opts.Prefix == "" && opts.Input != "" {
		base := filepath.Base(opts.Input)
		opts.Prefix = strings.TrimSuffix(base, filepath.Ext(base))
	}
	opts.Prefix = msplitSanitizeSlug(opts.Prefix)
	if opts.Prefix == "" {
		opts.Prefix = "part"
	}
	return nil
}

type msplitMaterialRef struct {
	key  string
	name string
	mat  scenemodel.Material
}

type msplitWorldPrim struct {
	matSlot     int
	matName     string
	positions   []math3d.Vec3
	normals     []math3d.Vec3
	tangents    []math3d.Vec4
	uvs         []math3d.Vec2
	uv2s        []math3d.Vec2
	colors      []core.Color
	linColors   []math3d.Vec4
	vertColors  []math3d.Vec4
	triangles   [][3]uint32
	flipWinding bool
}

type msplitBucket struct {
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

func (bk *msplitBucket) appendVert(src *msplitWorldPrim, vi uint32) uint32 {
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

type msplitCandidate struct {
	buckets   []*msplitBucket
	triangles int
	vertices  int
	bounds    math3d.AABB
	matLabel  string
	matSlug   string
	order     int
}

// SplitBuiltMesh separates b into self-contained parts according to opts without mutating b.
func SplitBuiltMesh(b *scenemodel.Built, opts MeshSplitOptions) ([]MeshSplitPart, MeshSplitReport, error) {
	if b == nil {
		return nil, MeshSplitReport{}, errors.New("meshsplit: nil built scene")
	}
	if err := msplitNormalizeOptions(&opts); err != nil {
		return nil, MeshSplitReport{}, err
	}

	prims, matSlots := msplitExtractWorldPrims(b)
	if len(prims) == 0 {
		return nil, MeshSplitReport{}, errors.New("meshsplit: model has no visible geometry to split")
	}

	var candidates []*msplitCandidate
	switch opts.Mode {
	case MeshSplitLoose:
		candidates = msplitByLoose(prims, matSlots)
	case MeshSplitMaterial:
		candidates = msplitByMaterial(prims, matSlots)
	case MeshSplitPrimitive:
		candidates = msplitByPrimitive(prims, matSlots)
	case MeshSplitNormals:
		candidates = msplitByNormals(prims, matSlots, opts.AngleDeg)
	}

	kept := make([]*msplitCandidate, 0, len(candidates))
	skipped := 0
	for _, c := range candidates {
		if c.triangles < opts.MinTris {
			skipped++
			continue
		}
		kept = append(kept, c)
	}

	if opts.Mode == MeshSplitLoose || opts.Mode == MeshSplitNormals {
		msplitSortLooseCandidates(kept)
	}

	usedNames := make(map[string]int, len(kept))
	parts := make([]MeshSplitPart, 0, len(kept))
	infos := make([]MeshSplitPartInfo, 0, len(kept))

	for i, c := range kept {
		idx := i + 1
		var partName string
		if opts.Mode == MeshSplitMaterial {
			slug := msplitSanitizeSlug(c.matSlug)
			if slug == "" {
				slug = fmt.Sprintf("material_%03d", idx)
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
			partName = fmt.Sprintf("%s_%03d", opts.Prefix, idx)
		}

		var origOffset [3]float64
		aabb := c.bounds
		if opts.Recenter {
			ox := (float64(aabb.Min.X) + float64(aabb.Max.X)) * 0.5
			oy := float64(aabb.Min.Y)
			oz := (float64(aabb.Min.Z) + float64(aabb.Max.Z)) * 0.5
			origOffset = [3]float64{ox, oy, oz}
			aabb = msplitRecenterBuckets(c.buckets, ox, oy, oz)
		}

		builtPart := msplitBuildScene(partName, c.buckets, matSlots, aabb)
		info := MeshSplitPartInfo{
			Index:          idx,
			Name:           partName,
			File:           partName + ".glb",
			Material:       c.matLabel,
			Vertices:       c.vertices,
			Triangles:      c.triangles,
			OriginalOffset: origOffset,
			Bounds: MeshSplitBounds{
				Min: [3]float64{float64(aabb.Min.X), float64(aabb.Min.Y), float64(aabb.Min.Z)},
				Max: [3]float64{float64(aabb.Max.X), float64(aabb.Max.Y), float64(aabb.Max.Z)},
			},
		}
		parts = append(parts, MeshSplitPart{Info: info, Built: builtPart})
		infos = append(infos, info)
	}

	report := MeshSplitReport{
		Mode:         opts.Mode,
		AngleDeg:     opts.AngleDeg,
		Input:        opts.Input,
		PartsCount:   len(parts),
		SkippedParts: skipped,
		Parts:        infos,
	}
	return parts, report, nil
}

// SplitBuiltMeshToDir splits b, exports each part as a self-contained GLB into outDir,
// and writes <outDir>/manifest.json atomically.
func SplitBuiltMeshToDir(b *scenemodel.Built, outDir string, opts MeshSplitOptions) (MeshSplitReport, error) {
	if strings.TrimSpace(outDir) == "" {
		return MeshSplitReport{}, errors.New("meshsplit: empty output directory")
	}
	parts, report, err := SplitBuiltMesh(b, opts)
	if err != nil {
		return MeshSplitReport{}, err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return MeshSplitReport{}, fmt.Errorf("meshsplit: create out-dir: %w", err)
	}

	for _, part := range parts {
		glbBytes, _, err := sceneexportglb.ExportGLB(part.Built, nil)
		if err != nil {
			return MeshSplitReport{}, fmt.Errorf("meshsplit: export %s: %w", part.Info.File, err)
		}
		dest := filepath.Join(outDir, part.Info.File)
		if err := msplitWriteFileAtomic(dest, glbBytes); err != nil {
			return MeshSplitReport{}, fmt.Errorf("meshsplit: write %s: %w", dest, err)
		}
	}

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(report); err != nil {
		return MeshSplitReport{}, fmt.Errorf("meshsplit: encode manifest: %w", err)
	}
	manifestPath := filepath.Join(outDir, "manifest.json")
	if err := msplitWriteFileAtomic(manifestPath, buf.Bytes()); err != nil {
		return MeshSplitReport{}, fmt.Errorf("meshsplit: write manifest: %w", err)
	}

	return report, nil
}

// SplitGLBFile loads a GLB (or supported mesh) file from inPath and splits it into outDir.
func SplitGLBFile(inPath, outDir string, opts MeshSplitOptions) (MeshSplitReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshSplitReport{}, errors.New("meshsplit: empty input path")
	}
	absModel, err := filepath.Abs(inPath)
	if err != nil {
		return MeshSplitReport{}, err
	}
	if _, err := os.Stat(absModel); err != nil {
		return MeshSplitReport{}, err
	}
	mDir := filepath.Dir(absModel)
	mStem := msplitSanitizeSlug(strings.TrimSuffix(filepath.Base(absModel), filepath.Ext(absModel)))
	if mStem == "" {
		mStem = "model"
	}
	wrapper := filepath.Join(mDir, "_kiln_split_wrapper.scene.yaml")
	sc, _, err := sceneclothedit1.LoadBytes(wrapper, scenecore8.WrapModelYAML(mStem, mStem, filepath.Base(absModel)), scenecore2.LoadOptions{FS: os.DirFS(mDir)})
	if err != nil || sc == nil || sc.Built == nil {
		if err != nil {
			return MeshSplitReport{}, fmt.Errorf("meshsplit: load %s: %w", inPath, err)
		}
		return MeshSplitReport{}, fmt.Errorf("meshsplit: failed to load %s", inPath)
	}
	if opts.Input == "" {
		opts.Input = inPath
	}
	return SplitBuiltMeshToDir(sc.Built, outDir, opts)
}

func msplitExtractWorldPrims(b *scenemodel.Built) ([]*msplitWorldPrim, []msplitMaterialRef) {
	partGLTF := msplitResolveGLTFMaterials(b)
	matKeyToSlot := make(map[string]int)
	var matSlots []msplitMaterialRef
	var prims []*msplitWorldPrim

	for _, d := range b.Drawables {
		if d == nil || (d.Node != nil && !msplitNodeChainVisible(d.Node)) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			nPos := len(p.Mesh.Positions)
			if nPos == 0 {
				continue
			}

			wPos, wNorm, wTan, flipWinding := msplitTransformPart(d.Node, p)
			tris := msplitValidTriangles(p.Mesh.Indices, nPos, flipWinding)
			if len(tris) == 0 {
				continue
			}

			key, name := msplitMaterialIdentity(p, partGLTF[p])
			slot, ok := matKeyToSlot[key]
			if !ok {
				mat := p.Material
				mat.Name = name
				slot = len(matSlots)
				matKeyToSlot[key] = slot
				matSlots = append(matSlots, msplitMaterialRef{
					key:  key,
					name: name,
					mat:  mat,
				})
			}

			prims = append(prims, &msplitWorldPrim{
				matSlot:     slot,
				matName:     matSlots[slot].name,
				positions:   wPos,
				normals:     wNorm,
				tangents:    wTan,
				uvs:         p.Mesh.UVs,
				uv2s:        p.Mesh.UV2s,
				colors:      p.Mesh.Colors,
				linColors:   p.Mesh.LinearColors,
				vertColors:  p.VertexColors,
				triangles:   tris,
				flipWinding: flipWinding,
			})
		}
	}
	return prims, matSlots
}

type msplitGLTFMatInfo struct {
	modelKey string
	matIdx   int
	name     string
}

func msplitResolveGLTFMaterials(b *scenemodel.Built) map[*scenemodel.Part]msplitGLTFMatInfo {
	out := make(map[*scenemodel.Part]msplitGLTFMatInfo)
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
				out[&d.Parts[pi]] = msplitGLTFMatInfo{
					modelKey: mk,
					matIdx:   mi,
					name:     strings.TrimSpace(m.Doc.Materials[mi].Name),
				}
			}
		}
	}
	return out
}

func msplitMaterialIdentity(p *scenemodel.Part, gi msplitGLTFMatInfo) (key, name string) {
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

func msplitNodeChainVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func msplitTransformPart(node *scene3d.Node, p *scenemodel.Part) (positions []math3d.Vec3, normals []math3d.Vec3, tangents []math3d.Vec4, flipWinding bool) {
	nPos := len(p.Mesh.Positions)
	wm := math3d.Mat4Identity()
	if node != nil {
		wm = node.WorldMatrix()
	}
	if wm == math3d.Mat4Identity() {
		return p.Mesh.Positions, p.Mesh.Normals, p.Mesh.Tangents, false
	}

	flipWinding = msplitMat3Det(wm) < 0
	nm := msplitNormalMatrix3(wm)

	positions = make([]math3d.Vec3, nPos)
	for i, pos := range p.Mesh.Positions {
		positions[i] = wm.TransformPoint(pos)
	}

	if len(p.Mesh.Normals) == nPos {
		normals = make([]math3d.Vec3, nPos)
		for i, n := range p.Mesh.Normals {
			tn := msplitMulMat3Vec3(nm, n)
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
			tv := msplitMulMat4Upper3(wm, math3d.Vec3{X: t.X, Y: t.Y, Z: t.Z})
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

func msplitValidTriangles(indices []uint32, nPos int, flipWinding bool) [][3]uint32 {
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

type msplitDSU struct {
	parent []int
	rank   []uint8
}

func msplitNewDSU(n int) *msplitDSU {
	p := make([]int, n)
	for i := range n {
		p[i] = i
	}
	return &msplitDSU{parent: p, rank: make([]uint8, n)}
}

func (d *msplitDSU) Find(x int) int {
	for d.parent[x] != x {
		d.parent[x] = d.parent[d.parent[x]]
		x = d.parent[x]
	}
	return x
}

func (d *msplitDSU) Union(a, b int) {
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

type msplitGridCell struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

func msplitByLoose(prims []*msplitWorldPrim, matSlots []msplitMaterialRef) []*msplitCandidate {
	primOffsets, dsu := msplitWeld(prims)

	// Connect triangle corners in the same DSU to flood-fill loose triangle shells.
	for pi, pr := range prims {
		off := primOffsets[pi]
		for _, tri := range pr.triangles {
			g0 := off + int(tri[0])
			g1 := off + int(tri[1])
			g2 := off + int(tri[2])
			dsu.Union(g0, g1)
			dsu.Union(g1, g2)
		}
	}

	return msplitGroupTriangles(prims, matSlots, func(pi, _ int, tri [3]uint32) int {
		return dsu.Find(primOffsets[pi] + int(tri[0]))
	})
}

// msplitWeld assigns a flat global vertex ID to every vertex across all source primitives, then merges spatially coincident vertices (within msplitPosEps) via a 3x3x3 grid and DSU, so hard-edged faces and UV seams stay connected.
func msplitWeld(prims []*msplitWorldPrim) ([]int, *msplitDSU) {
	primOffsets := make([]int, len(prims))
	totalVerts := 0
	for pi, pr := range prims {
		primOffsets[pi] = totalVerts
		totalVerts += len(pr.positions)
	}
	dsu := msplitNewDSU(totalVerts)

	invEps := 1.0 / msplitPosEps
	epsSq := msplitPosEps * msplitPosEps
	grid := make(map[msplitGridCell][]int, totalVerts)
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
						cell := msplitGridCell{X: gx + dx, Y: gy + dy, Z: gz + dz}
						for _, other := range grid[cell] {
							op := allPos[other]
							ex := float64(pos.X) - float64(op.X)
							ey := float64(pos.Y) - float64(op.Y)
							ez := float64(pos.Z) - float64(op.Z)
							if ex*ex+ey*ey+ez*ez <= epsSq {
								dsu.Union(gid, other)
							}
						}
					}
				}
			}
			center := msplitGridCell{X: gx, Y: gy, Z: gz}
			grid[center] = append(grid[center], gid)
		}
	}
	return primOffsets, dsu
}

// msplitGroupTriangles buckets every triangle by the component key returns for it, in first-seen order, and gives each component one bucket per material slot.
func msplitGroupTriangles(prims []*msplitWorldPrim, matSlots []msplitMaterialRef, key func(pi, ti int, tri [3]uint32) int) []*msplitCandidate {
	type compAcc struct {
		bucketsByMat map[int]*msplitBucket
		remaps       map[[2]int]uint32 // [primIdx, localVertIdx] -> bucket vert idx
	}
	compOrder := make([]int, 0)
	comps := make(map[int]*compAcc)

	for pi, pr := range prims {
		for ti, tri := range pr.triangles {
			root := key(pi, ti, tri)
			acc, ok := comps[root]
			if !ok {
				acc = &compAcc{
					bucketsByMat: make(map[int]*msplitBucket),
					remaps:       make(map[[2]int]uint32),
				}
				comps[root] = acc
				compOrder = append(compOrder, root)
			}
			bk, ok := acc.bucketsByMat[pr.matSlot]
			if !ok {
				bk = &msplitBucket{matSlot: pr.matSlot}
				acc.bucketsByMat[pr.matSlot] = bk
			}
			var outTri [3]uint32
			for k := range 3 {
				vi := tri[k]
				rk := [2]int{pi, int(vi)}
				dst, exists := acc.remaps[rk]
				if !exists {
					dst = bk.appendVert(pr, vi)
					acc.remaps[rk] = dst
				}
				outTri[k] = dst
			}
			bk.mesh.Indices = append(bk.mesh.Indices, outTri[0], outTri[1], outTri[2])
		}
	}

	candidates := make([]*msplitCandidate, 0, len(compOrder))
	for i, root := range compOrder {
		acc := comps[root]
		slotIDs := make([]int, 0, len(acc.bucketsByMat))
		for sid := range acc.bucketsByMat {
			slotIDs = append(slotIDs, sid)
		}
		sort.Ints(slotIDs)
		bks := make([]*msplitBucket, 0, len(slotIDs))
		for _, sid := range slotIDs {
			bks = append(bks, acc.bucketsByMat[sid])
		}
		candidates = append(candidates, msplitFinalizeCandidate(bks, matSlots, i))
	}
	return candidates
}

// msplitByNormals grows face sets across welded edges whose two faces' normals differ by at most angleDeg, so a crease sharper than the limit bounds a set; faces of different primitives join when they share a welded edge.
func msplitByNormals(prims []*msplitWorldPrim, matSlots []msplitMaterialRef, angleDeg float64) []*msplitCandidate {
	primOffsets, weld := msplitWeld(prims)
	// The slack keeps float noise on coplanar faces from splitting them at -angle 0.
	cosLimit := math.Cos(angleDeg*math.Pi/180) - 1e-9

	triOffsets := make([]int, len(prims))
	totalTris := 0
	for pi, pr := range prims {
		triOffsets[pi] = totalTris
		totalTris += len(pr.triangles)
	}
	normals := make([][3]float64, totalTris)
	degenerate := make([]bool, totalTris)
	faces := msplitNewDSU(totalTris)
	edgeFaces := make(map[[2]int][]int, totalTris*3/2)

	for pi, pr := range prims {
		for ti, tri := range pr.triangles {
			f := triOffsets[pi] + ti
			p0, p1, p2 := pr.positions[tri[0]], pr.positions[tri[1]], pr.positions[tri[2]]
			ux, uy, uz := float64(p1.X)-float64(p0.X), float64(p1.Y)-float64(p0.Y), float64(p1.Z)-float64(p0.Z)
			vx, vy, vz := float64(p2.X)-float64(p0.X), float64(p2.Y)-float64(p0.Y), float64(p2.Z)-float64(p0.Z)
			n := [3]float64{uy*vz - uz*vy, uz*vx - ux*vz, ux*vy - uy*vx}
			if l := math.Sqrt(n[0]*n[0] + n[1]*n[1] + n[2]*n[2]); l > 1e-18 {
				normals[f] = [3]float64{n[0] / l, n[1] / l, n[2] / l}
			} else {
				degenerate[f] = true
			}

			var w [3]int
			for k := range 3 {
				w[k] = weld.Find(primOffsets[pi] + int(tri[k]))
			}
			for k := range 3 {
				a, b := w[k], w[(k+1)%3]
				if a == b {
					continue
				}
				if a > b {
					a, b = b, a
				}
				ek := [2]int{a, b}
				for _, g := range edgeFaces[ek] {
					// A sliver with no normal joins its neighbours instead of isolating itself.
					if degenerate[f] || degenerate[g] {
						faces.Union(f, g)
						continue
					}
					na, nb := normals[f], normals[g]
					if na[0]*nb[0]+na[1]*nb[1]+na[2]*nb[2] >= cosLimit {
						faces.Union(f, g)
					}
				}
				edgeFaces[ek] = append(edgeFaces[ek], f)
			}
		}
	}

	return msplitGroupTriangles(prims, matSlots, func(pi, ti int, _ [3]uint32) int {
		return faces.Find(triOffsets[pi] + ti)
	})
}

func msplitByMaterial(prims []*msplitWorldPrim, matSlots []msplitMaterialRef) []*msplitCandidate {
	bySlot := make(map[int]*msplitBucket)
	slotOrder := make([]int, 0, len(matSlots))

	for _, pr := range prims {
		bk, ok := bySlot[pr.matSlot]
		if !ok {
			bk = &msplitBucket{matSlot: pr.matSlot}
			bySlot[pr.matSlot] = bk
			slotOrder = append(slotOrder, pr.matSlot)
		}
		remap := make(map[uint32]uint32, len(pr.positions))
		for _, tri := range pr.triangles {
			var outTri [3]uint32
			for k := range 3 {
				vi := tri[k]
				dst, exists := remap[vi]
				if !exists {
					dst = bk.appendVert(pr, vi)
					remap[vi] = dst
				}
				outTri[k] = dst
			}
			bk.mesh.Indices = append(bk.mesh.Indices, outTri[0], outTri[1], outTri[2])
		}
	}

	candidates := make([]*msplitCandidate, 0, len(slotOrder))
	for i, sid := range slotOrder {
		c := msplitFinalizeCandidate([]*msplitBucket{bySlot[sid]}, matSlots, i)
		c.matSlug = matSlots[sid].name
		candidates = append(candidates, c)
	}
	return candidates
}

func msplitByPrimitive(prims []*msplitWorldPrim, matSlots []msplitMaterialRef) []*msplitCandidate {
	candidates := make([]*msplitCandidate, 0, len(prims))
	for i, pr := range prims {
		bk := &msplitBucket{matSlot: pr.matSlot}
		remap := make(map[uint32]uint32, len(pr.positions))
		for _, tri := range pr.triangles {
			var outTri [3]uint32
			for k := range 3 {
				vi := tri[k]
				dst, exists := remap[vi]
				if !exists {
					dst = bk.appendVert(pr, vi)
					remap[vi] = dst
				}
				outTri[k] = dst
			}
			bk.mesh.Indices = append(bk.mesh.Indices, outTri[0], outTri[1], outTri[2])
		}
		candidates = append(candidates, msplitFinalizeCandidate([]*msplitBucket{bk}, matSlots, i))
	}
	return candidates
}

func msplitFinalizeCandidate(buckets []*msplitBucket, matSlots []msplitMaterialRef, order int) *msplitCandidate {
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
	return &msplitCandidate{
		buckets:   buckets,
		triangles: tris,
		vertices:  verts,
		bounds:    aabb,
		matLabel:  strings.Join(names, ","),
		order:     order,
	}
}

func msplitSortLooseCandidates(cs []*msplitCandidate) {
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

func msplitRecenterBuckets(buckets []*msplitBucket, ox, oy, oz float64) math3d.AABB {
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

func msplitBuildScene(partName string, buckets []*msplitBucket, matSlots []msplitMaterialRef, aabb math3d.AABB) *scenemodel.Built {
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

func msplitSanitizeSlug(s string) string {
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

func msplitWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".kiln-split-*.tmp")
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

func msplitMat3Det(m math3d.Mat4) float32 {
	a, b, c := m[0], m[4], m[8]
	d, e, f := m[1], m[5], m[9]
	g, h, i := m[2], m[6], m[10]
	return a*(e*i-f*h) - b*(d*i-f*g) + c*(d*h-e*g)
}

func msplitNormalMatrix3(m math3d.Mat4) [9]float32 {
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

func msplitMulMat3Vec3(m [9]float32, v math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: m[0]*v.X + m[1]*v.Y + m[2]*v.Z,
		Y: m[3]*v.X + m[4]*v.Y + m[5]*v.Z,
		Z: m[6]*v.X + m[7]*v.Y + m[8]*v.Z,
	}
}

func msplitMulMat4Upper3(m math3d.Mat4, v math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: m[0]*v.X + m[4]*v.Y + m[8]*v.Z,
		Y: m[1]*v.X + m[5]*v.Y + m[9]*v.Z,
		Z: m[2]*v.X + m[6]*v.Y + m[10]*v.Z,
	}
}
