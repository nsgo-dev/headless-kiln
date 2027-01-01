package authormeshsplit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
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
	// MeshSplitPart emits one GLB per part kiln parts list shows, a primitive of a node's mesh, named after the node.
	MeshSplitPart MeshSplitMode = "part"
	// MeshSplitPrimitive emits the same GLBs as MeshSplitPart, numbered instead of named.
	MeshSplitPrimitive MeshSplitMode = "primitive"
	// MeshSplitNormals separates face sets grown across edges whose dihedral angle is at most AngleDeg (Blender Face Sets from Normals, then Face Set Extract), so a hard-surface model falls apart into its panels.
	MeshSplitNormals MeshSplitMode = "normals"

	// DefaultMeshSplitMinTris is the default minimum triangle count kept by SplitBuiltMesh.
	DefaultMeshSplitMinTris = 1
	// DefaultMeshSplitAngleDeg is the default face-set angle of MeshSplitNormals.
	DefaultMeshSplitAngleDeg = 30.0

	// DefaultMeshSplitWeldTol is the default distance in metres within which vertices count as one when MeshSplitLoose and MeshSplitNormals look for connected faces.
	DefaultMeshSplitWeldTol = 1e-5
)

// MeshSplitRecenter selects the point of its bounds each part's origin moves to.
type MeshSplitRecenter string

const (
	// MeshSplitRecenterNone leaves every part where it is in the model.
	MeshSplitRecenterNone MeshSplitRecenter = "none"
	// MeshSplitRecenterBottom puts the bottom centre of each part's bounds at the origin.
	MeshSplitRecenterBottom MeshSplitRecenter = "bottom"
	// MeshSplitRecenterCenter puts the centre of each part's bounds at the origin.
	MeshSplitRecenterCenter MeshSplitRecenter = "center"
)

// ParseMeshSplitRecenter parses a recentring mode; empty is none.
func ParseMeshSplitRecenter(s string) (MeshSplitRecenter, error) {
	switch m := MeshSplitRecenter(strings.ToLower(strings.TrimSpace(s))); m {
	case "":
		return MeshSplitRecenterNone, nil
	case MeshSplitRecenterNone, MeshSplitRecenterBottom, MeshSplitRecenterCenter:
		return m, nil
	default:
		return "", fmt.Errorf("unknown recentring %q (want none, bottom or center)", s)
	}
}

// ParseMeshSplitMode parses a separation mode string ("loose", "part", "material", "primitive", or "normals").
func ParseMeshSplitMode(s string) (MeshSplitMode, error) {
	switch MeshSplitMode(strings.ToLower(strings.TrimSpace(s))) {
	case "", MeshSplitLoose:
		return MeshSplitLoose, nil
	case MeshSplitPart:
		return MeshSplitPart, nil
	case MeshSplitMaterial:
		return MeshSplitMaterial, nil
	case MeshSplitPrimitive:
		return MeshSplitPrimitive, nil
	case MeshSplitNormals:
		return MeshSplitNormals, nil
	default:
		return "", fmt.Errorf("unknown split mode %q (want loose, part, material, primitive, or normals)", s)
	}
}

// MeshSplitOptions configures SplitBuiltMesh and SplitBuiltMeshFiles.
type MeshSplitOptions struct {
	// Mode selects the separation strategy (default MeshSplitLoose).
	Mode MeshSplitMode
	// Recenter moves each part written to its own file to the origin and records its original world offset (default MeshSplitRecenterNone).
	Recenter MeshSplitRecenter
	// MinTris drops parts with fewer than MinTris triangles (default DefaultMeshSplitMinTris).
	MinTris int
	// MinSize drops parts whose bounding-box diagonal is less than MinSize metres.
	MinSize float64
	// LargestOnly keeps only the part with the most triangles among those that pass MinTris and MinSize.
	LargestOnly bool
	// WeldTol is the distance in metres within which vertices count as one for MeshSplitLoose and MeshSplitNormals (default DefaultMeshSplitWeldTol).
	WeldTol float64
	// AngleDeg is the largest dihedral angle in degrees between two faces of one face set for MeshSplitNormals; 0 keeps only coplanar faces together.
	AngleDeg float64
	// Prefix is the filename prefix for emitted GLB parts (default "part" or input basename).
	Prefix string
	// Input is the input path recorded in manifest.json.
	Input string
	// Clips are the model's animations; a part keeps those that move it.
	Clips []scenemodel.GLBAnimation
}

// DefaultMeshSplitOptions returns the default Blender-style mesh separation settings.
func DefaultMeshSplitOptions() MeshSplitOptions {
	return MeshSplitOptions{
		Mode:     MeshSplitLoose,
		Recenter: MeshSplitRecenterNone,
		MinTris:  DefaultMeshSplitMinTris,
		WeldTol:  DefaultMeshSplitWeldTol,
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
	Name           string          `json:"name,omitempty"`
	File           string          `json:"file,omitempty"`
	Material       string          `json:"material,omitempty"`
	Vertices       int             `json:"vertices"`
	Triangles      int             `json:"triangles"`
	OriginalOffset [3]float64      `json:"originalOffset"`
	Bounds         MeshSplitBounds `json:"bounds"`
	// Diagonal is the length of the bounds' diagonal in metres, what MinSize compares.
	Diagonal float64 `json:"diagonal"`
	// Skins and Clips count what the part keeps of the model's skeletons and animations.
	Skins int `json:"skins,omitempty"`
	Clips int `json:"clips,omitempty"`
}

// MeshSplitPiece pairs an emitted part's manifest metadata with its self-contained scene.
type MeshSplitPiece struct {
	Info MeshSplitPartInfo
	// Built is the part alone. A skinned, morphed or animated part keeps the model's nodes and stays where it is in the model until GLB moves it by -Info.OriginalOffset; any other has its world transform and the offset baked into the vertices.
	Built *scenemodel.Built
	// Clips are the model's animations that move the part.
	Clips []scenemodel.GLBAnimation
	// live says the part keeps the model's nodes.
	live bool
}

// GLB encodes the part.
func (p *MeshSplitPiece) GLB() ([]byte, error) {
	data, _, err := sceneexportglb.ExportGLB(p.Built, p.Clips)
	if err != nil || !p.live || p.Info.OriginalOffset == ([3]float64{}) {
		return data, err
	}
	// A rig's bones and bind matrices have to move with its vertices.
	o := p.Info.OriginalOffset
	data, _, err = scenecore8.TransformRig(data, scenecore3.RigTransform{Scale: 1, Rotation: [4]float64{0, 0, 0, 1}, Shift: [3]float64{-o[0], -o[1], -o[2]}})
	return data, err
}

// MeshSplitReport is written to <out-dir>/manifest.json and returned by SplitBuiltMesh and SplitBuiltMeshFiles.
type MeshSplitReport struct {
	Mode     MeshSplitMode `json:"mode"`
	AngleDeg float64       `json:"angleDeg,omitempty"`
	Input    string        `json:"input"`
	// Output is the one GLB that holds every kept part, when one was written.
	Output          string              `json:"output,omitempty"`
	PartsCount      int                 `json:"partsCount"`
	SkippedParts    int                 `json:"skippedParts"`
	TrianglesBefore int                 `json:"trianglesBefore"`
	TrianglesAfter  int                 `json:"trianglesAfter"`
	Parts           []MeshSplitPartInfo `json:"parts"`
	// Skipped are the parts MinTris, MinSize and LargestOnly left out, so a caller can see what a filter costs.
	Skipped []MeshSplitPartInfo `json:"skipped,omitempty"`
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
	if math.IsNaN(opts.MinSize) || math.IsInf(opts.MinSize, 0) || opts.MinSize < 0 {
		return fmt.Errorf("meshsplit: min-size must be finite and >= 0, got %v", opts.MinSize)
	}
	if opts.WeldTol == 0 {
		opts.WeldTol = DefaultMeshSplitWeldTol
	}
	if math.IsNaN(opts.WeldTol) || math.IsInf(opts.WeldTol, 0) || opts.WeldTol < 0 {
		return fmt.Errorf("meshsplit: weld-tol must be finite and > 0, got %v", opts.WeldTol)
	}
	if opts.Recenter, err = ParseMeshSplitRecenter(string(opts.Recenter)); err != nil {
		return fmt.Errorf("meshsplit: %w", err)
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
	drawable *scenemodel.Drawable
	part     int
	// source holds the index in the part's mesh of each of triangles.
	source []int
	// rest holds a skinned part's vertices where its joints put them at rest, which its node's transform does not, or nil.
	rest []math3d.Vec3
	// live says the part is skinned, morphed or moved by a clip, so baking its world transform would lose something.
	live       bool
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
	// faces are the corner counts of the polygons triangles make, one after the other, nil when all are triangles.
	faces       []uint32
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
	// faces are the corner counts of the mesh's polygons, and last the primitive and the polygon of it that the latest triangle is part of.
	faces []uint32
	last  [2]int
}

// addFace counts the triangle just added to the mesh, triangle ti of primitive pi, to the polygon it is part of.
func (bk *msplitBucket) addFace(pi, ti int, faceOf []int32) {
	if faceOf == nil {
		bk.faces = append(bk.faces, 3)
		return
	}
	of := [2]int{pi + 1, int(faceOf[ti])}
	if len(bk.faces) > 0 && bk.last == of {
		bk.faces[len(bk.faces)-1]++
		return
	}
	bk.faces, bk.last = append(bk.faces, 3), of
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
	slug      string
	order     int
	// tris lists the triangles the part takes from each primitive, by the index in its mesh.
	tris map[int][]int
	live bool
}

func (c *msplitCandidate) diagonal() float64 {
	s := c.bounds.Size()
	return math.Sqrt(float64(s.X)*float64(s.X) + float64(s.Y)*float64(s.Y) + float64(s.Z)*float64(s.Z))
}

// SplitBuiltMesh separates b into self-contained parts according to opts without mutating b.
func SplitBuiltMesh(b *scenemodel.Built, opts MeshSplitOptions) ([]MeshSplitPiece, MeshSplitReport, error) {
	pieces, _, report, err := msplitSplit(b, opts)
	return pieces, report, err
}

// msplitSplit is SplitBuiltMesh that also returns the triangles the kept parts take from each drawable's parts.
func msplitSplit(b *scenemodel.Built, opts MeshSplitOptions) ([]MeshSplitPiece, msplitTris, MeshSplitReport, error) {
	fail := func(err error) ([]MeshSplitPiece, msplitTris, MeshSplitReport, error) {
		return nil, nil, MeshSplitReport{}, err
	}
	if b == nil {
		return fail(errors.New("meshsplit: nil built scene"))
	}
	if err := msplitNormalizeOptions(&opts); err != nil {
		return fail(err)
	}

	prims, matSlots := msplitExtractWorldPrims(b, opts.Clips)
	if len(prims) == 0 {
		return fail(errors.New("meshsplit: model has no visible geometry to split"))
	}

	var candidates []*msplitCandidate
	switch opts.Mode {
	case MeshSplitLoose:
		candidates = msplitByLoose(prims, matSlots, opts.WeldTol)
	case MeshSplitMaterial:
		candidates = msplitByMaterial(prims, matSlots)
	case MeshSplitPart, MeshSplitPrimitive:
		candidates = msplitByPrimitive(prims, matSlots)
	case MeshSplitNormals:
		candidates = msplitByNormals(prims, matSlots, opts.AngleDeg, opts.WeldTol)
	}

	report := MeshSplitReport{Mode: opts.Mode, AngleDeg: opts.AngleDeg, Input: opts.Input, Parts: []MeshSplitPartInfo{}}
	for _, c := range candidates {
		msplitMeasure(c, prims)
		report.TrianglesBefore += c.triangles
	}
	if opts.Mode == MeshSplitLoose || opts.Mode == MeshSplitNormals {
		msplitSortLooseCandidates(candidates)
	}

	keep := make([]bool, len(candidates))
	largest := -1
	for i, c := range candidates {
		keep[i] = c.triangles >= opts.MinTris && c.diagonal() >= opts.MinSize
		if keep[i] && (largest < 0 || c.triangles > candidates[largest].triangles) {
			largest = i
		}
	}
	usedNames := make(map[string]int, len(candidates))
	kept := msplitTris{}
	var pieces []MeshSplitPiece
	for i, c := range candidates {
		info := MeshSplitPartInfo{
			Material:  c.matLabel,
			Vertices:  c.vertices,
			Triangles: c.triangles,
			Bounds:    msplitBounds(c.bounds),
			Diagonal:  c.diagonal(),
		}
		if !keep[i] || opts.LargestOnly && i != largest {
			info.Index = len(report.Skipped) + 1
			report.Skipped = append(report.Skipped, info)
			continue
		}
		info.Index = len(pieces) + 1
		info.Name = fmt.Sprintf("%s_%03d", opts.Prefix, info.Index)
		if opts.Mode == MeshSplitMaterial || opts.Mode == MeshSplitPart {
			slug := msplitSanitizeSlug(c.slug)
			if slug == "" {
				slug = fmt.Sprintf("%s_%03d", opts.Mode, info.Index)
			}
			info.Name = opts.Prefix + "_" + slug
			usedNames[info.Name]++
			if n := usedNames[info.Name]; n > 1 {
				info.Name = fmt.Sprintf("%s_%d", info.Name, n)
			}
		}

		if opts.Recenter != MeshSplitRecenterNone {
			box := c.bounds
			offset := [3]float64{(float64(box.Min.X) + float64(box.Max.X)) * 0.5, float64(box.Min.Y), (float64(box.Min.Z) + float64(box.Max.Z)) * 0.5}
			if opts.Recenter == MeshSplitRecenterCenter {
				offset[1] = (float64(box.Min.Y) + float64(box.Max.Y)) * 0.5
			}
			info.OriginalOffset = offset
		}
		piece := MeshSplitPiece{live: c.live}
		if c.live {
			tris := msplitTris{}
			tris.add(prims, c)
			built, err := msplitSubset(b, tris)
			if err != nil {
				return fail(fmt.Errorf("meshsplit: %s: %w", info.Name, err))
			}
			piece.Built = &scenemodel.Built{Layers: b.Layers, Objects: b.Objects, Drawables: built, Skins: b.Skins, Materials: b.Materials}
			skins := map[*scenemodel.Skin]bool{}
			for _, d := range built {
				piece.Built.Meshes += len(d.Parts)
				if d.Skin != nil {
					skins[d.Skin] = true
				}
			}
			piece.Clips = msplitClips(opts.Clips, built)
			info.Skins, info.Clips = len(skins), len(piece.Clips)
			for k, o := range info.OriginalOffset {
				info.Bounds.Min[k] -= o
				info.Bounds.Max[k] -= o
			}
		} else {
			box := c.bounds
			if o := info.OriginalOffset; o != ([3]float64{}) {
				box = msplitRecenterBuckets(c.buckets, o[0], o[1], o[2])
				info.Bounds = msplitBounds(box)
			}
			piece.Built = msplitBuildScene(info.Name, c.buckets, matSlots, box)
		}
		kept.add(prims, c)
		report.TrianglesAfter += c.triangles
		piece.Info = info
		pieces = append(pieces, piece)
		report.Parts = append(report.Parts, info)
	}
	report.PartsCount = len(pieces)
	report.SkippedParts = len(report.Skipped)
	return pieces, kept, report, nil
}

func msplitBounds(b math3d.AABB) MeshSplitBounds {
	return MeshSplitBounds{
		Min: [3]float64{float64(b.Min.X), float64(b.Min.Y), float64(b.Min.Z)},
		Max: [3]float64{float64(b.Max.X), float64(b.Max.Y), float64(b.Max.Z)},
	}
}

// msplitMeasure marks c live when one of its primitives is, and measures a skinned one's bounds where its joints put it.
func msplitMeasure(c *msplitCandidate, prims []*msplitWorldPrim) {
	skinned := false
	for pi := range c.tris {
		c.live = c.live || prims[pi].live
		skinned = skinned || prims[pi].rest != nil
	}
	if !skinned {
		return
	}
	c.bounds = math3d.AABBEmpty()
	for pi, tris := range c.tris {
		pr := prims[pi]
		at := pr.positions
		if pr.rest != nil {
			at = pr.rest
		}
		mesh := &pr.drawable.Parts[pr.part].Mesh
		for _, t := range tris {
			for k := range 3 {
				v := 3*t + k
				if len(mesh.Indices) >= 3 {
					v = int(mesh.Indices[v])
				}
				c.bounds = c.bounds.ExpandPoint(at[v])
			}
		}
	}
}

// msplitTris lists triangles by the drawable and part they come from.
type msplitTris map[*scenemodel.Drawable]map[int][]int

func (t msplitTris) add(prims []*msplitWorldPrim, c *msplitCandidate) {
	for pi, tris := range c.tris {
		pr := prims[pi]
		if t[pr.drawable] == nil {
			t[pr.drawable] = map[int][]int{}
		}
		t[pr.drawable][pr.part] = append(t[pr.drawable][pr.part], tris...)
	}
}

// msplitSubset returns copies of b's drawables that hold only the triangles tris lists, with their skins and morph targets. A part whose triangles all stay is kept whole, with its LODs, unless it has vertices no triangle uses, such as those of the other objects of an .obj.
func msplitSubset(b *scenemodel.Built, tris msplitTris) ([]*scenemodel.Drawable, error) {
	var out []*scenemodel.Drawable
	var meshID uint32
	for _, d := range b.Drawables {
		if len(tris[d]) == 0 {
			continue
		}
		dst := *d
		dst.Parts = nil
		var morphs [][]scenemodel.MorphTarget
		for pi := range d.Parts {
			keep := tris[d][pi]
			if len(keep) == 0 {
				continue
			}
			part, targets := d.Parts[pi], d.MorphTargets(pi)
			if len(keep) < scenecore2.TriangleCount(part.Mesh) || msplitUnused(part.Mesh) {
				slices.Sort(keep)
				var origin []int
				part, origin = scenescatter.ExtractSubMeshRemap(part, keep)
				meshID++
				part.MeshID = uint32(b.Meshes) + meshID
				targets = msplitMorphs(targets, origin)
			}
			dst.Parts = append(dst.Parts, part)
			morphs = append(morphs, targets)
		}
		if len(d.MorphTargetNames()) > 0 {
			for pi, targets := range morphs {
				if err := dst.SetMorphTargets(pi, targets); err != nil {
					return nil, err
				}
			}
			if w := d.MorphWeights(); len(w) == len(dst.MorphTargetNames()) && len(w) > 0 {
				if err := dst.SetMorphWeights(w); err != nil {
					return nil, err
				}
			}
		}
		out = append(out, &dst)
	}
	return out, nil
}

// msplitUnused reports whether m has a vertex none of its triangles uses.
func msplitUnused(m render3d.Mesh) bool {
	if len(m.Indices) < 3 {
		return len(m.Positions)%3 != 0
	}
	used, n := make([]bool, len(m.Positions)), 0
	for _, v := range m.Indices {
		if !used[v] {
			used[v] = true
			n++
		}
	}
	return n < len(used)
}

// msplitMorphs returns targets for the vertices origin lists, by their index in the whole mesh.
func msplitMorphs(targets []scenemodel.MorphTarget, origin []int) []scenemodel.MorphTarget {
	out := slices.Clone(targets)
	for i := range out {
		t := &out[i]
		t.Positions = msplitPick(t.Positions, origin)
		t.Normals = msplitPick(t.Normals, origin)
		t.Tangents = msplitPick(t.Tangents, origin)
		t.TexCoords = slices.Clone(t.TexCoords)
		for k := range t.TexCoords {
			t.TexCoords[k] = msplitPick(t.TexCoords[k], origin)
		}
		t.Colors = slices.Clone(t.Colors)
		for k := range t.Colors {
			t.Colors[k] = msplitPick(t.Colors[k], origin)
		}
	}
	return out
}

func msplitPick[T any](from []T, at []int) []T {
	if len(from) == 0 {
		return nil
	}
	out := make([]T, len(at))
	for i, v := range at {
		out[i] = from[v]
	}
	return out
}

// msplitClips returns the clips that move one of drawables: every clip that keys a node when one of them is skinned, and otherwise those that key one of their nodes or a parent of one. It leaves out the morph weights of nodes that are not among them, which an export could not write.
func msplitClips(clips []scenemodel.GLBAnimation, drawables []*scenemodel.Drawable) []scenemodel.GLBAnimation {
	morphed, moved, skinned := map[*scene3d.Node]bool{}, map[*scene3d.Node]bool{}, false
	for _, d := range drawables {
		morphed[d.Node] = len(d.MorphTargetNames()) > 0
		skinned = skinned || d.Skin != nil
		for n := d.Node; n != nil; n = n.Parent() {
			moved[n] = true
		}
	}
	var out []scenemodel.GLBAnimation
	for _, clip := range clips {
		channels := slices.DeleteFunc(slices.Clone(clip.Channels), func(c scenemodel.GLBChannel) bool {
			return c.Path == scenemodel.GLBPathWeights && !morphed[c.Node]
		})
		if slices.ContainsFunc(channels, func(c scenemodel.GLBChannel) bool { return skinned || moved[c.Node] }) {
			clip.Channels = channels
			out = append(out, clip)
		}
	}
	return out
}

// SplitBuiltMeshFiles splits b according to opts and writes each part as a self-contained GLB with a manifest.json into outDir, and every kept part together, where it is in the model, into the GLB outFile. An empty outDir or outFile writes none of it, so with both empty it only reports.
func SplitBuiltMeshFiles(b *scenemodel.Built, outDir, outFile string, opts MeshSplitOptions) (MeshSplitReport, error) {
	pieces, kept, report, err := msplitSplit(b, opts)
	if err != nil {
		return MeshSplitReport{}, err
	}
	if outFile != "" {
		if len(pieces) == 0 {
			return MeshSplitReport{}, fmt.Errorf("meshsplit: none of the %d parts passed the filters", report.SkippedParts)
		}
		whole := *b
		if whole.Drawables, err = msplitSubset(b, kept); err != nil {
			return MeshSplitReport{}, fmt.Errorf("meshsplit: %w", err)
		}
		whole.Meshes = 0
		for _, d := range whole.Drawables {
			whole.Meshes += len(d.Parts)
		}
		data, _, err := sceneexportglb.ExportGLB(&whole, msplitClips(opts.Clips, whole.Drawables))
		if err != nil {
			return MeshSplitReport{}, fmt.Errorf("meshsplit: export %s: %w", outFile, err)
		}
		if err := msplitWriteFileAtomic(outFile, data); err != nil {
			return MeshSplitReport{}, fmt.Errorf("meshsplit: write %s: %w", outFile, err)
		}
	}
	if outDir == "" {
		report.Output = outFile
		return report, nil
	}

	for i := range pieces {
		name := pieces[i].Info.Name + ".glb"
		data, err := pieces[i].GLB()
		if err != nil {
			return MeshSplitReport{}, fmt.Errorf("meshsplit: export %s: %w", name, err)
		}
		if err := msplitWriteFileAtomic(filepath.Join(outDir, name), data); err != nil {
			return MeshSplitReport{}, fmt.Errorf("meshsplit: write %s: %w", filepath.Join(outDir, name), err)
		}
		report.Parts[i].File = name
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
	report.Output = outFile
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
	sc, _, err := sceneclothedit1.LoadWrappedModel(wrapper, inPath, scenecore8.WrapModelYAML(mStem, mStem, filepath.Base(absModel)), scenecore2.LoadOptions{FS: os.DirFS(mDir)})
	if err != nil {
		return MeshSplitReport{}, fmt.Errorf("meshsplit: load %s: %w", inPath, err)
	}
	if opts.Input == "" {
		opts.Input = inPath
	}
	return SplitBuiltMeshFiles(sc.Built, outDir, "", opts)
}

// msplitExtractWorldPrims returns b's visible parts with their world transforms applied, and their materials; clips tell which of them move.
func msplitExtractWorldPrims(b *scenemodel.Built, clips []scenemodel.GLBAnimation) ([]*msplitWorldPrim, []msplitMaterialRef) {
	partGLTF := msplitResolveGLTFMaterials(b)
	matKeyToSlot := make(map[string]int)
	var matSlots []msplitMaterialRef
	var prims []*msplitWorldPrim
	keyed := map[*scene3d.Node]bool{}
	for _, clip := range clips {
		for _, c := range clip.Channels {
			keyed[c.Node] = true
		}
	}
	joints := map[*scenemodel.Skin][]math3d.Mat4{}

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
			tris, source := msplitValidTriangles(p.Mesh.Indices, nPos, flipWinding)
			if len(tris) == 0 {
				continue
			}
			live := len(d.MorphTargets(pi)) > 0
			for n := d.Node; n != nil && !live; n = n.Parent() {
				live = keyed[n]
			}
			var rest []math3d.Vec3
			if scenecore2.PartSkinned(d, p) && scenecore2.SkinLengthsMatch(p) {
				live = true
				rest = p.Mesh.Positions
				if !d.Skin.WorldSpace {
					if joints[d.Skin] == nil {
						joints[d.Skin] = scenecore2.SkinRestJointMatrices(d.Skin)
					}
					rest = make([]math3d.Vec3, nPos)
					for i, pos := range p.Mesh.Positions {
						rest[i] = scenecore2.BlendRestMatrix(p.Skin.Joints[i], p.Skin.Weights[i], joints[d.Skin]).TransformPoint(pos)
					}
				}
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
				drawable:    d,
				part:        pi,
				source:      source,
				faces:       meshfaces.Pick(p.Mesh.Faces, meshfaces.Triangles(&p.Mesh), source),
				rest:        rest,
				live:        live,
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

// msplitValidTriangles returns the triangles of indices that have three vertices, and where each is in indices.
func msplitValidTriangles(indices []uint32, nPos int, flipWinding bool) ([][3]uint32, []int) {
	indexed := len(indices) >= 3
	triCount := len(indices) / 3
	if !indexed {
		triCount = nPos / 3
	}
	if triCount == 0 {
		return nil, nil
	}
	tris := make([][3]uint32, 0, triCount)
	source := make([]int, 0, triCount)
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
		source = append(source, t)
	}
	return tris, source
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

func msplitByLoose(prims []*msplitWorldPrim, matSlots []msplitMaterialRef, weldTol float64) []*msplitCandidate {
	primOffsets, dsu := msplitWeld(prims, weldTol)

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

// msplitWeld assigns a flat global vertex ID to every vertex across all source primitives, then merges spatially coincident vertices (within tol metres) via a 3x3x3 grid and DSU, so hard-edged faces and UV seams stay connected.
func msplitWeld(prims []*msplitWorldPrim, tol float64) ([]int, *msplitDSU) {
	primOffsets := make([]int, len(prims))
	totalVerts := 0
	for pi, pr := range prims {
		primOffsets[pi] = totalVerts
		totalVerts += len(pr.positions)
	}
	dsu := msplitNewDSU(totalVerts)

	invEps := 1.0 / tol
	epsSq := tol * tol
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
							// A wide tolerance fills cells with vertices that are already one.
							if dsu.Find(gid) == dsu.Find(other) {
								continue
							}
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
		tris         map[int][]int
	}
	compOrder := make([]int, 0)
	comps := make(map[int]*compAcc)

	for pi, pr := range prims {
		faceOf := meshfaces.Of(pr.faces, len(pr.triangles))
		for ti, tri := range pr.triangles {
			root := key(pi, ti, tri)
			acc, ok := comps[root]
			if !ok {
				acc = &compAcc{
					bucketsByMat: make(map[int]*msplitBucket),
					remaps:       make(map[[2]int]uint32),
					tris:         make(map[int][]int),
				}
				comps[root] = acc
				compOrder = append(compOrder, root)
			}
			acc.tris[pi] = append(acc.tris[pi], pr.source[ti])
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
			bk.addFace(pi, ti, faceOf)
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
		c := msplitFinalizeCandidate(bks, matSlots, i)
		c.tris = acc.tris
		candidates = append(candidates, c)
	}
	return candidates
}

// msplitByNormals grows face sets across welded edges whose two faces' normals differ by at most angleDeg, so a crease sharper than the limit bounds a set; faces of different primitives join when they share a welded edge.
func msplitByNormals(prims []*msplitWorldPrim, matSlots []msplitMaterialRef, angleDeg, weldTol float64) []*msplitCandidate {
	primOffsets, weld := msplitWeld(prims, weldTol)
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
	tris := make(map[int]map[int][]int)

	for pi, pr := range prims {
		bk, ok := bySlot[pr.matSlot]
		if !ok {
			bk = &msplitBucket{matSlot: pr.matSlot}
			bySlot[pr.matSlot] = bk
			slotOrder = append(slotOrder, pr.matSlot)
			tris[pr.matSlot] = make(map[int][]int)
		}
		tris[pr.matSlot][pi] = pr.source
		remap := make(map[uint32]uint32, len(pr.positions))
		faceOf := meshfaces.Of(pr.faces, len(pr.triangles))
		for ti, tri := range pr.triangles {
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
			bk.addFace(pi, ti, faceOf)
		}
	}

	candidates := make([]*msplitCandidate, 0, len(slotOrder))
	for i, sid := range slotOrder {
		c := msplitFinalizeCandidate([]*msplitBucket{bySlot[sid]}, matSlots, i)
		c.slug = matSlots[sid].name
		c.tris = tris[sid]
		candidates = append(candidates, c)
	}
	return candidates
}

func msplitByPrimitive(prims []*msplitWorldPrim, matSlots []msplitMaterialRef) []*msplitCandidate {
	candidates := make([]*msplitCandidate, 0, len(prims))
	for i, pr := range prims {
		bk := &msplitBucket{matSlot: pr.matSlot}
		remap := make(map[uint32]uint32, len(pr.positions))
		faceOf := meshfaces.Of(pr.faces, len(pr.triangles))
		for ti, tri := range pr.triangles {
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
			bk.addFace(i, ti, faceOf)
		}
		c := msplitFinalizeCandidate([]*msplitBucket{bk}, matSlots, i)
		c.tris = map[int][]int{i: pr.source}
		if c.slug, _ = scenescatter.PartDisplayName(pr.drawable, pr.part); len(pr.drawable.Parts) > 1 {
			c.slug = fmt.Sprintf("%s_%d", c.slug, pr.part)
		}
		candidates = append(candidates, c)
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
		if slices.ContainsFunc(bk.faces, func(n uint32) bool { return n > 3 }) {
			bk.mesh.Faces = bk.faces
		}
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
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-split-*.tmp")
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
