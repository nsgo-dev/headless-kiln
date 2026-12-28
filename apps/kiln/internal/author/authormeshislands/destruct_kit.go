package authormeshislands

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormorph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshrepair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DestructOuterMaterialName is the GLB material slot assigned to exterior prop faces.
	DestructOuterMaterialName = "destruct_outer"
	// DestructInnerMaterialName is the GLB material slot assigned to Voronoi interior cut faces.
	DestructInnerMaterialName = "destruct_inner"
	// DefaultDestructChunks is the default Voronoi chunk count for a destructible kit.
	DefaultDestructChunks = 12
	// DefaultDestructRadialBias is the default impact-point clustering strength in [0, 1].
	DefaultDestructRadialBias = 0.7
	// DefaultDestructSeed is the default deterministic PRNG seed.
	DefaultDestructSeed int64 = 1
	// DestructManifestVersion is the schema version written to destruct.json.
	DestructManifestVersion = 1
)

// DestructMaterialPreset defines physical simulation properties and default cross-section
// appearance for a game-engine destructible material class.
type DestructMaterialPreset struct {
	Name           string  `json:"name"`
	DensityKgM3    float64 `json:"densityKgM3"`
	Restitution    float64 `json:"restitution"`
	Friction       float64 `json:"friction"`
	BreakThreshold float64 `json:"breakThreshold"`

	outerColor     color.RGBA
	outerRoughness float32
	OuterMetallic  float32 `json:"-" yaml:"-" xml:"-"`
	InnerColor     color.RGBA
	InnerRoughness float32 `json:"-" yaml:"-" xml:"-"`
}

// DestructMaterialNames lists all built-in destructible material presets in deterministic order.
var DestructMaterialNames = []string{
	"wood",
	"stone",
	"glass",
	"metal",
	"ceramic",
	"concrete",
}

var destructMaterialPresets = map[string]DestructMaterialPreset{
	"wood": {
		Name:           "wood",
		DensityKgM3:    650,
		Restitution:    0.25,
		Friction:       0.55,
		BreakThreshold: 45,
		outerColor:     color.RGBA{R: 0x9c, G: 0x6f, B: 0x44, A: 0xff},
		outerRoughness: 0.72,
		OuterMetallic:  0.0,
		InnerColor:     color.RGBA{R: 0xd9, G: 0xb5, B: 0x89, A: 0xff},
		InnerRoughness: 0.88,
	},
	"stone": {
		Name:           "stone",
		DensityKgM3:    2600,
		Restitution:    0.15,
		Friction:       0.75,
		BreakThreshold: 180,
		outerColor:     color.RGBA{R: 0x88, G: 0x86, B: 0x82, A: 0xff},
		outerRoughness: 0.82,
		OuterMetallic:  0.0,
		InnerColor:     color.RGBA{R: 0xb5, G: 0xb0, B: 0xa6, A: 0xff},
		InnerRoughness: 0.90,
	},
	"glass": {
		Name:           "glass",
		DensityKgM3:    2500,
		Restitution:    0.10,
		Friction:       0.30,
		BreakThreshold: 8,
		outerColor:     color.RGBA{R: 0xcc, G: 0xe4, B: 0xec, A: 0xff},
		outerRoughness: 0.12,
		OuterMetallic:  0.0,
		InnerColor:     color.RGBA{R: 0xe2, G: 0xf2, B: 0xf7, A: 0xff},
		InnerRoughness: 0.18,
	},
	"metal": {
		Name:           "metal",
		DensityKgM3:    7850,
		Restitution:    0.35,
		Friction:       0.42,
		BreakThreshold: 320,
		outerColor:     color.RGBA{R: 0x7c, G: 0x84, B: 0x8c, A: 0xff},
		outerRoughness: 0.38,
		OuterMetallic:  0.85,
		InnerColor:     color.RGBA{R: 0xb8, G: 0xc0, B: 0xc8, A: 0xff},
		InnerRoughness: 0.45,
	},
	"ceramic": {
		Name:           "ceramic",
		DensityKgM3:    2300,
		Restitution:    0.12,
		Friction:       0.50,
		BreakThreshold: 18,
		outerColor:     color.RGBA{R: 0xc4, G: 0x79, B: 0x58, A: 0xff},
		outerRoughness: 0.45,
		OuterMetallic:  0.0,
		InnerColor:     color.RGBA{R: 0xd8, G: 0xc6, B: 0xb4, A: 0xff},
		InnerRoughness: 0.85,
	},
	"concrete": {
		Name:           "concrete",
		DensityKgM3:    2400,
		Restitution:    0.12,
		Friction:       0.80,
		BreakThreshold: 140,
		outerColor:     color.RGBA{R: 0x96, G: 0x94, B: 0x8e, A: 0xff},
		outerRoughness: 0.88,
		OuterMetallic:  0.0,
		InnerColor:     color.RGBA{R: 0xb8, G: 0xb4, B: 0xaa, A: 0xff},
		InnerRoughness: 0.92,
	},
}

// LookupDestructMaterial resolves a built-in material preset name (case-insensitive).
func LookupDestructMaterial(name string) (DestructMaterialPreset, error) {
	key := strings.ToLower(strings.TrimSpace(name))
	if key == "" {
		key = "wood"
	}
	p, ok := destructMaterialPresets[key]
	if !ok {
		return DestructMaterialPreset{}, fmt.Errorf("unknown destructible material %q (want one of %s)", name, strings.Join(DestructMaterialNames, ", "))
	}
	return p, nil
}

// DestructKitOptions configures BuildDestructibleKit and BuildDestructibleKitFromFile.
type DestructKitOptions struct {
	// Name is the asset stem recorded in destruct.json (defaults to "prop").
	Name string
	// Chunks is the target Voronoi chunk count (>= 1; 0 defaults to DefaultDestructChunks).
	Chunks int
	// Material selects one of DestructMaterialNames (empty defaults to "wood").
	Material string
	// Impact optionally specifies the world-space impact point in metres.
	Impact *cadcore.Vec3
	// RadialBias controls how strongly finer shards concentrate near Impact, in [0, 1].
	RadialBias float64
	// ExplodePreview optionally shifts fractured chunk nodes outward along ExplosionDir in metres.
	ExplodePreview float64
	// InnerColor overrides the interior cross-section sRGB base color when non-nil.
	InnerColor *color.RGBA
	// InnerRoughness overrides the interior cross-section PBR roughness in [0, 1] when non-nil.
	InnerRoughness *float64
	// OuterMaterial overrides the exterior PBR material when non-nil.
	OuterMaterial *scenemodel.Material
	// Seed controls deterministic Voronoi point placement.
	Seed int64
	// Repair automatically repairs non-watertight input meshes when loading from file.
	Repair bool
	// Margin is the gap in metres left between neighbouring chunks at every level, so rigid bodies do not interpenetrate on spawn; 0 keeps them touching.
	Margin float64
	// Density overrides the material preset's density in kg/m^3 when above 0.
	Density float64
	// MeshExt is the extension the manifest names the intact and fractured meshes with, such as obj for intact.obj; empty is glb. The kit still encodes GLBs; IntactScene and FracturedScene let the caller write another format.
	MeshExt string

	// Levels is the depth of the fracture hierarchy: level 1 fractures the prop, each further level fractures every chunk of the level above. 0 keeps the single-level kit and its manifest unchanged; any of the options below also switches to the hierarchy, with Levels at least 1.
	Levels int
	// LevelPieces is the Voronoi piece count per level; empty uses Chunks for level 1 and DefaultDestructLevelPieces below it.
	LevelPieces []int
	// Anchor selects the chunks that stay static; nil anchors none.
	Anchor *DestructAnchor
	// Connectivity records each chunk's neighbours at its level and the bonds between them. Exports turn it on.
	Connectivity bool
	// BondStrength is a fixed break force in newtons for every bond; 0 scales it with the bond's area (DestructBondStressPa).
	BondStrength float64
	// DamageThresholds holds one damage threshold per level for the engines that read them (Unreal's Geometry Collection).
	DamageThresholds []float64
	// Exports lists the engines to write import files for: unreal, unity, godot or nsgo.
	Exports []string
}

// DestructChunkRecord holds per-chunk rigid-body physics, bounds and VFX anchor metadata.
type DestructChunkRecord struct {
	Name            string     `json:"name"`
	Volume          float64    `json:"volume"`
	MassKg          float64    `json:"massKg"`
	CenterOfMass    [3]float64 `json:"centerOfMass"`
	NodePosition    [3]float64 `json:"nodePosition"`
	AABBMin         [3]float64 `json:"aabbMin"`
	AABBMax         [3]float64 `json:"aabbMax"`
	InertiaDiag     [3]float64 `json:"inertiaDiag"`
	ExplosionDir    [3]float64 `json:"explosionDir"`
	DebrisVFXAnchor [3]float64 `json:"debrisVFXAnchor"`
	Triangles       int        `json:"triangles"`
	Vertices        int        `json:"vertices"`
	Watertight      bool       `json:"watertight"`

	Level      int                 `json:"level,omitempty"`
	Parent     string              `json:"parent,omitempty"`
	Anchored   *bool               `json:"anchored,omitempty"`
	Neighbours []DestructNeighbour `json:"neighbours,omitempty"`
}

// DestructManifest is the complete engine-ready JSON manifest written to destruct.json.
type DestructManifest struct {
	Version                int                    `json:"version"`
	Name                   string                 `json:"name"`
	IntactFile             string                 `json:"intactFile"`
	FracturedFile          string                 `json:"fracturedFile"`
	MaterialPreset         DestructMaterialPreset `json:"materialPreset"`
	ChunkCount             int                    `json:"chunkCount"`
	TotalVolume            float64                `json:"totalVolume"`
	TotalMassKg            float64                `json:"totalMassKg"`
	RecommendedSwapImpulse float64                `json:"recommendedSwapImpulse"`
	ImpactPoint            *[3]float64            `json:"impactPoint,omitempty"`
	RadialBias             float64                `json:"radialBias,omitempty"`
	ExplodePreview         float64                `json:"explodePreview,omitempty"`
	Seed                   int64                  `json:"seed"`
	InnerColor             string                 `json:"innerColor"`
	InnerRoughness         float64                `json:"innerRoughness"`
	IntactBoundsMin        [3]float64             `json:"intactBoundsMin"`
	IntactBoundsMax        [3]float64             `json:"intactBoundsMax"`
	IntactCenterOfMass     [3]float64             `json:"intactCenterOfMass"`
	Watertight             bool                   `json:"watertight"`
	Chunks                 []DestructChunkRecord  `json:"chunks"`

	Levels            int       `json:"levels,omitempty"`
	LevelChunkCounts  []int     `json:"levelChunkCounts,omitempty"`
	Anchor            string    `json:"anchor,omitempty"`
	BondStressPa      float64   `json:"bondStressPa,omitempty"`
	BondStrengthFixed float64   `json:"bondStrengthFixed,omitempty"`
	DamageThresholds  []float64 `json:"damageThresholds,omitempty"`
	ExportFiles       []string  `json:"exportFiles,omitempty"`
}

// DestructKitResult holds the generated intact GLB, fractured GLB and destruct.json manifest.
type DestructKitResult struct {
	IntactGLB    []byte
	FracturedGLB []byte
	// IntactScene and FracturedScene are the scenes the two GLBs encode, for writing them in another mesh format.
	IntactScene    *sceneclothedit1.Scene
	FracturedScene *sceneclothedit1.Scene
	ManifestJSON   []byte
	Manifest       DestructManifest
	// Exports holds the engine import files Exports asked for, named relative to the kit's directory.
	Exports []DestructExportFile
	// OpenSurfacesLost counts the surfaces of the input that enclose no volume, such as a flat card, which cannot be fractured and are in neither mesh.
	OpenSurfacesLost int
	// PartsNotUnited is set when the parts of the input that overlap could not be fractured as one solid and were fractured one by one, so the volume and mass of the chunks count the overlaps once for each part.
	PartsNotUnited bool
}

// DestructSolids are the closed outward solids a prop is made of.
type DestructSolids struct {
	// United holds the solids with those that overlap made one where they can be.
	United []*cadcore.PolyMesh
	// Parts holds them as they were modelled, when that is different: the way to fracture a prop whose union is too intricate to cut.
	Parts []*cadcore.PolyMesh
	// SurfacesLost counts the surfaces that enclose no volume, such as a flat card, and are left out.
	SurfacesLost int
}

// BuildDestructibleKitFromFile loads a prop mesh file (.glb, .gltf, .obj, .stl),
// repairs it if needed when opts.Repair is true, and builds the complete destructible kit.
func BuildDestructibleKitFromFile(inPath string, opts DestructKitOptions) (*DestructKitResult, error) {
	solids, err := LoadDestructSolids(inPath, opts.Repair)
	if err != nil {
		return nil, err
	}
	if opts.Name == "" {
		base := filepath.Base(inPath)
		opts.Name = strings.TrimSuffix(base, filepath.Ext(base))
	}
	if opts.OuterMaterial == nil && strings.EqualFold(filepath.Ext(inPath), ".glb") {
		opts.OuterMaterial = extractPrimaryGLBMaterial(inPath)
	}
	if opts.Anchor != nil && opts.Anchor.Node != "" && opts.Anchor.NodeBounds == nil {
		bb, err := destructNodeBounds(inPath, opts.Anchor.Node)
		if err != nil {
			return nil, err
		}
		opts.Anchor.NodeBounds = &bb
	}
	kit, err := buildDestructibleKit(solids.United, opts)
	if err != nil && solids.Parts != nil {
		if kit, err = buildDestructibleKit(solids.Parts, opts); err == nil {
			kit.PartsNotUnited = true
		}
	}
	if err != nil {
		return nil, fmt.Errorf("%w; if its parts overlap or fold into themselves, rebuild it as one solid with kiln remesh first", err)
	}
	kit.OpenSurfacesLost = solids.SurfacesLost
	return kit, nil
}

// LoadDestructSolids loads a triangle mesh file as the closed outward solids it is made of: one, or for a prop whose parts touch or overlap, such as the planks of a crate, its parts. With repair an open part is closed first, and a surface that encloses no volume even then is left out; without it the whole file must be closed.
func LoadDestructSolids(path string, repair bool) (*DestructSolids, error) {
	verts, tris, err := sceneclothedit3.LoadMeshTriangles(path)
	if err != nil {
		return nil, err
	}
	closed := func(t cadcore.TopologyReport) bool {
		return t.Watertight && t.NonManifoldEdges == 0 && t.OrientationErrors == 0 && t.Volume > 0
	}
	m := destructTrianglesToPolyMesh(verts, tris)
	topo := m.CheckTopology()
	if closed(topo) && topo.Shells == 1 {
		return &DestructSolids{United: []*cadcore.PolyMesh{m}}, nil
	}
	if !closed(topo) && !repair {
		return nil, fmt.Errorf("%s is not a closed outward solid (boundary=%d, nonManifold=%d, orientErr=%d, volume=%.6g); leave out -repair=false to have it closed",
			path, topo.BoundaryEdges, topo.NonManifoldEdges, topo.OrientationErrors, topo.Volume)
	}
	soup := booleanSoup{verts: verts, tris: tris, mats: make([]string, len(tris)), diag: m.Bounds().Size().Len()}
	if !closed(topo) {
		res := meshrepair.Repair(verts, tris, meshrepair.Tolerance(soup.diag))
		fixed := destructTrianglesToPolyMesh(res.Verts, repairedTris(res))
		if t := fixed.CheckTopology(); closed(t) && t.Shells == 1 {
			return &DestructSolids{United: []*cadcore.PolyMesh{fixed}}, nil
		}
	}
	shells, sheets := soup.split("")
	if len(shells) == 0 {
		return nil, fmt.Errorf("%s encloses no volume (boundary=%d, nonManifold=%d, orientErr=%d); rebuild it as a solid with kiln remesh, or give it thickness with kiln solidify, first",
			path, topo.BoundaryEdges, topo.NonManifoldEdges, topo.OrientationErrors)
	}
	for _, s := range shells {
		for i := range s.Faces {
			s.Faces[i].Material = ""
		}
	}
	out := &DestructSolids{United: uniteShells(nil, shells), SurfacesLost: len(sheets)}
	if len(out.United) < len(shells) {
		out.Parts = shells
	}
	return out, nil
}

func destructTrianglesToPolyMesh(verts [][3]float64, tris [][3]int32) *cadcore.PolyMesh {
	m := cadcore.NewPolyMesh()
	for _, v := range verts {
		m.AddVert(cadcore.Vec3{X: v[0], Y: v[1], Z: v[2]})
	}
	for _, t := range tris {
		m.AddFace([]int{int(t[0]), int(t[1]), int(t[2])}, "", false)
	}
	return m
}

// BuildDestructibleKit generates an intact GLB (origin preserved), a COM-centered multi-node
// Voronoi fractured GLB with distinct outer/inner material slots and planar-projected cut-face UVs,
// and a complete physics/VFX JSON manifest.
func BuildDestructibleKit(m *cadcore.PolyMesh, opts DestructKitOptions) (*DestructKitResult, error) {
	if m == nil || len(m.Faces) == 0 {
		return nil, fmt.Errorf("destruct: input mesh is empty")
	}
	return buildDestructibleKit([]*cadcore.PolyMesh{m}, opts)
}

// buildDestructibleKit is BuildDestructibleKit for a prop of one or more closed solids.
func buildDestructibleKit(solids []*cadcore.PolyMesh, opts DestructKitOptions) (*DestructKitResult, error) {
	if opts.Chunks == 0 {
		opts.Chunks = DefaultDestructChunks
	}
	if opts.Chunks < 1 {
		return nil, fmt.Errorf("destruct: chunks must be >= 1, got %d", opts.Chunks)
	}
	if math.IsNaN(opts.RadialBias) || math.IsInf(opts.RadialBias, 0) || opts.RadialBias < 0 || opts.RadialBias > 1 {
		return nil, fmt.Errorf("destruct: radial-bias must be in [0, 1], got %v", opts.RadialBias)
	}
	if math.IsNaN(opts.ExplodePreview) || math.IsInf(opts.ExplodePreview, 0) || opts.ExplodePreview < 0 {
		return nil, fmt.Errorf("destruct: explode-preview must be >= 0, got %v", opts.ExplodePreview)
	}
	if math.IsNaN(opts.Margin) || math.IsInf(opts.Margin, 0) || opts.Margin < 0 {
		return nil, fmt.Errorf("destruct: margin must be >= 0, got %v", opts.Margin)
	}
	if math.IsNaN(opts.Density) || math.IsInf(opts.Density, 0) || opts.Density < 0 {
		return nil, fmt.Errorf("destruct: density must be >= 0, got %v", opts.Density)
	}

	preset, err := LookupDestructMaterial(opts.Material)
	if err != nil {
		return nil, err
	}
	if opts.Density > 0 {
		preset.DensityKgM3 = opts.Density
	}

	innerColor := preset.InnerColor
	if opts.InnerColor != nil {
		innerColor = *opts.InnerColor
	}
	innerRoughness := float64(preset.InnerRoughness)
	if opts.InnerRoughness != nil {
		r := *opts.InnerRoughness
		if math.IsNaN(r) || math.IsInf(r, 0) || r < 0 || r > 1 {
			return nil, fmt.Errorf("destruct: inner-roughness must be in [0, 1], got %v", r)
		}
		innerRoughness = r
	}

	outerMat := scenemodel.Material{
		BaseColor: DestructSRGBToLinear(preset.outerColor),
		Roughness: preset.outerRoughness,
		Metallic:  preset.OuterMetallic,
	}
	if opts.OuterMaterial != nil {
		outerMat = *opts.OuterMaterial
	}
	innerMat := scenemodel.Material{
		BaseColor: DestructSRGBToLinear(innerColor),
		Roughness: float32(innerRoughness),
		Metallic:  preset.OuterMetallic * 0.5,
	}

	name := strings.TrimSpace(opts.Name)
	if name == "" {
		name = "prop"
	}

	if opts.hierarchical() {
		return buildDestructHierarchy(solids, opts, destructLooks{
			name:           name,
			preset:         preset,
			outerMat:       outerMat,
			innerMat:       innerMat,
			innerColor:     innerColor,
			innerRoughness: innerRoughness,
		})
	}

	// Fracture with Explode=0 so each shard's Position starts at its rest-pose CenterOfMass;
	// we compute explosion directions relative to Impact (or intact COM) and apply ExplodePreview ourselves.
	fres, err := cadcore.FractureSolids(solids, cadcore.FractureOptions{
		Pieces:        opts.Chunks,
		Seed:          opts.Seed,
		Impact:        opts.Impact,
		ImpactBias:    opts.RadialBias,
		Margin:        opts.Margin,
		InnerMaterial: DestructInnerMaterialName,
	})
	if err != nil {
		return nil, err
	}

	m := joinSolids(solids)
	intactBounds := fres.InputBounds
	intactCOM := destructPolyMeshCOM(m, intactBounds.Center())
	uvOrigin := intactBounds.Center()
	propDiag := intactBounds.Size().Len()
	if propDiag < 1e-6 {
		propDiag = 1.0
	}
	uvScale := 1.0 / propDiag

	// 1. Build intact.glb preserving the input mesh origin (0, 0, 0).
	intactScene := buildIntactDestructScene(name, m, outerMat, uvOrigin, uvScale)
	intactGLB, err := sceneexportglb.EncodeGLBFull(intactScene.Built, nil)
	if err != nil {
		return nil, fmt.Errorf("destruct: encode intact.glb: %w", err)
	}

	// 2. Compute per-chunk physics, explosion direction, debris VFX anchor and fractured node transforms.
	explosionOrigin := intactCOM
	if opts.Impact != nil {
		explosionOrigin = *opts.Impact
	}

	chunks := make([]DestructChunkRecord, 0, len(fres.Shards))
	nodePositions := make([]cadcore.Vec3, 0, len(fres.Shards))
	allWatertight := true

	for i, sh := range fres.Shards {
		if !sh.Watertight {
			allWatertight = false
		}
		chunkName := fmt.Sprintf("chunk_%03d", i)
		massKg := sh.Volume * preset.DensityKgM3
		localBounds := sh.Mesh.Bounds()
		worldAABBMin := localBounds.Min.Add(sh.CenterOfMass)
		worldAABBMax := localBounds.Max.Add(sh.CenterOfMass)
		inertia := computeBoxInertiaDiag(massKg, localBounds)

		expDir := sh.CenterOfMass.Sub(explosionOrigin)
		if expDir.LenSq() < 1e-18 {
			expDir = destructFallbackDir(i)
		} else {
			expDir = expDir.Norm()
		}

		nodePos := sh.CenterOfMass
		if opts.ExplodePreview > 0 {
			nodePos = sh.CenterOfMass.Add(expDir.Scale(opts.ExplodePreview))
		}
		nodePositions = append(nodePositions, nodePos)

		vfxAnchor := computeDebrisVFXAnchor(sh.Mesh, sh.CenterOfMass, DestructInnerMaterialName)

		chunks = append(chunks, DestructChunkRecord{
			Name:            chunkName,
			Volume:          authormeshchest.Sig6(sh.Volume),
			MassKg:          authormeshchest.Sig6(massKg),
			CenterOfMass:    Vec3Arr6(sh.CenterOfMass),
			NodePosition:    Vec3Arr6(nodePos),
			AABBMin:         Vec3Arr6(worldAABBMin),
			AABBMax:         Vec3Arr6(worldAABBMax),
			InertiaDiag:     [3]float64{authormeshchest.Sig6(inertia[0]), authormeshchest.Sig6(inertia[1]), authormeshchest.Sig6(inertia[2])},
			ExplosionDir:    Vec3Arr6(expDir),
			DebrisVFXAnchor: Vec3Arr6(vfxAnchor),
			Triangles:       sh.Triangles,
			Vertices:        sh.Vertices,
			Watertight:      sh.Watertight,
		})
	}

	// 3. Build fractured.glb with COM-centered chunk_000..chunk_NNN nodes, outer/inner slots, and planar UVs.
	fracturedScene := buildFracturedDestructScene(name, fres.Shards, chunks, nodePositions, outerMat, innerMat, uvOrigin, uvScale)
	fracturedGLB, err := sceneexportglb.EncodeGLBFull(fracturedScene.Built, nil)
	if err != nil {
		return nil, fmt.Errorf("destruct: encode fractured.glb: %w", err)
	}

	totalMassKg := fres.TotalVolume * preset.DensityKgM3
	swapImpulse := preset.BreakThreshold * math.Sqrt(max(totalMassKg, 0.01))

	var impactArr *[3]float64
	radialBiasOut := 0.0
	if opts.Impact != nil {
		a := Vec3Arr6(*opts.Impact)
		impactArr = &a
		radialBiasOut = authormorph.Round6(opts.RadialBias)
	}

	manifest := DestructManifest{
		Version:                DestructManifestVersion,
		Name:                   name,
		IntactFile:             "intact." + opts.meshExt(),
		FracturedFile:          "fractured." + opts.meshExt(),
		MaterialPreset:         preset,
		ChunkCount:             len(chunks),
		TotalVolume:            authormeshchest.Sig6(fres.TotalVolume),
		TotalMassKg:            authormeshchest.Sig6(totalMassKg),
		RecommendedSwapImpulse: authormeshchest.Sig6(swapImpulse),
		ImpactPoint:            impactArr,
		RadialBias:             radialBiasOut,
		ExplodePreview:         authormorph.Round6(opts.ExplodePreview),
		Seed:                   opts.Seed,
		InnerColor:             fmt.Sprintf("#%02x%02x%02x", innerColor.R, innerColor.G, innerColor.B),
		InnerRoughness:         authormorph.Round6(innerRoughness),
		IntactBoundsMin:        Vec3Arr6(intactBounds.Min),
		IntactBoundsMax:        Vec3Arr6(intactBounds.Max),
		IntactCenterOfMass:     Vec3Arr6(intactCOM),
		Watertight:             allWatertight,
		Chunks:                 chunks,
	}

	manifestJSON, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("destruct: marshal manifest: %w", err)
	}
	manifestJSON = append(manifestJSON, '\n')

	return &DestructKitResult{
		IntactGLB:      intactGLB,
		FracturedGLB:   fracturedGLB,
		IntactScene:    intactScene,
		FracturedScene: fracturedScene,
		ManifestJSON:   manifestJSON,
		Manifest:       manifest,
	}, nil
}

// joinSolids returns the solids as one mesh.
func joinSolids(solids []*cadcore.PolyMesh) *cadcore.PolyMesh {
	if len(solids) == 1 {
		return solids[0]
	}
	m := cadcore.NewPolyMesh()
	for _, s := range solids {
		m.Merge(s)
	}
	return m
}

// meshExt returns the extension of the kit's mesh files, glb by default.
func (o DestructKitOptions) meshExt() string {
	if o.MeshExt == "" {
		return "glb"
	}
	return o.MeshExt
}

func buildIntactDestructScene(name string, m *cadcore.PolyMesh, outerMat scenemodel.Material, uvOrigin cadcore.Vec3, uvScale float64) *sceneclothedit1.Scene {
	root := scene3d.NewNode("main")
	n := scene3d.NewNode("intact")
	_ = root.AddChild(n)

	parts := TriangulateWithPlanarUVs(m, cadcore.Vec3{}, uvOrigin, uvScale, DestructOuterMaterialName)
	const outerMatID uint32 = 1

	d := &scenemodel.Drawable{
		Node:   n,
		Object: "intact",
		Parts:  make([]scenemodel.Part, 0, len(parts)),
	}
	var meshID uint32
	for _, tp := range parts {
		meshID++
		d.Parts = append(d.Parts, scenemodel.Part{
			Mesh:       tp.Mesh,
			MeshID:     meshID,
			Material:   outerMat,
			MaterialID: outerMatID,
		})
	}

	matNames := map[uint32]string{
		outerMatID: DestructOuterMaterialName,
	}
	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"intact": n},
		Drawables: []*scenemodel.Drawable{d},
		Meshes:    int(meshID),
		Materials: len(matNames),
	}
	scenelod.NameMaterials(b, matNames)
	return &sceneclothedit1.Scene{
		Path:          name + "-intact.glb",
		Built:         b,
		MaterialNames: matNames,
	}
}

func buildFracturedDestructScene(
	name string,
	shards []cadcore.FractureShard,
	chunks []DestructChunkRecord,
	nodePositions []cadcore.Vec3,
	outerMat, innerMat scenemodel.Material,
	uvOrigin cadcore.Vec3,
	uvScale float64,
) *sceneclothedit1.Scene {
	root := scene3d.NewNode("main")

	const (
		outerMatID uint32 = 1
		innerMatID uint32 = 2
	)

	objects := make(map[string]*scene3d.Node, len(shards))
	drawables := make([]*scenemodel.Drawable, 0, len(shards))
	matNames := make(map[uint32]string, 2)
	var meshID uint32
	hasOuter := false
	hasInner := false

	for i, sh := range shards {
		chunkName := chunks[i].Name
		pos := nodePositions[i]
		n := scene3d.NewNode(chunkName)
		n.SetPosition(math3d.Vec3{
			X: float32(pos.X),
			Y: float32(pos.Y),
			Z: float32(pos.Z),
		})
		_ = root.AddChild(n)
		objects[chunkName] = n

		// Project UVs in rest-pose world space (local vertex + COM) so opposing cut faces
		// across neighboring chunks share seamless planar UV coordinates.
		tris := TriangulateWithPlanarUVs(sh.Mesh, sh.CenterOfMass, uvOrigin, uvScale, DestructOuterMaterialName)
		d := &scenemodel.Drawable{
			Node:   n,
			Object: chunkName,
			Parts:  make([]scenemodel.Part, 0, len(tris)),
		}
		for _, tp := range tris {
			meshID++
			mat := outerMat
			matID := outerMatID
			if tp.Material == DestructInnerMaterialName {
				mat = innerMat
				matID = innerMatID
				hasInner = true
			} else {
				hasOuter = true
			}
			d.Parts = append(d.Parts, scenemodel.Part{
				Mesh:       tp.Mesh,
				MeshID:     meshID,
				Material:   mat,
				MaterialID: matID,
			})
		}
		drawables = append(drawables, d)
	}

	if hasOuter {
		matNames[outerMatID] = DestructOuterMaterialName
	}
	if hasInner {
		matNames[innerMatID] = DestructInnerMaterialName
	}

	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   objects,
		Drawables: drawables,
		Meshes:    int(meshID),
		Materials: len(matNames),
	}
	scenelod.NameMaterials(b, matNames)
	return &sceneclothedit1.Scene{
		Path:          name + "-fractured.glb",
		Built:         b,
		MaterialNames: matNames,
	}
}

// triangulateWithPlanarUVs triangulates m and assigns deterministic planar-projected UVs
// to every vertex based on its rest-pose world position and surface normal.
func TriangulateWithPlanarUVs(m *cadcore.PolyMesh, worldOffset, uvOrigin cadcore.Vec3, uvScale float64, defaultMat string) []cadcore.TriangulatedPart {
	parts := m.Triangulate(defaultMat)
	for pi := range parts {
		mesh := &parts[pi].Mesh
		uvs := make([]math3d.Vec2, len(mesh.Positions))
		for i, p := range mesh.Positions {
			pWorld := cadcore.Vec3{
				X: float64(p.X) + worldOffset.X,
				Y: float64(p.Y) + worldOffset.Y,
				Z: float64(p.Z) + worldOffset.Z,
			}
			var n cadcore.Vec3
			if i < len(mesh.Normals) {
				n = cadcore.Vec3{
					X: float64(mesh.Normals[i].X),
					Y: float64(mesh.Normals[i].Y),
					Z: float64(mesh.Normals[i].Z),
				}
			}
			if n.LenSq() < 1e-12 {
				n = cadcore.Vec3{Y: 1}
			} else {
				n = n.Norm()
			}
			uAxis, vAxis := planarUVBasis(n)
			rel := pWorld.Sub(uvOrigin)
			uvs[i] = math3d.Vec2{
				X: float32(0.5 + rel.Dot(uAxis)*uvScale),
				Y: float32(0.5 + rel.Dot(vAxis)*uvScale),
			}
		}
		mesh.UVs = uvs
	}
	return parts
}

func planarUVBasis(n cadcore.Vec3) (cadcore.Vec3, cadcore.Vec3) {
	ref := cadcore.Vec3{X: 1, Y: 0, Z: 0}
	if math.Abs(n.X) > 0.9 {
		ref = cadcore.Vec3{X: 0, Y: 1, Z: 0}
	}
	u := ref.Cross(n).Norm()
	v := n.Cross(u).Norm()
	return u, v
}

// computeBoxInertiaDiag computes the box-approximated principal moments of inertia
// around the chunk's center of mass: I_x = (m/12)*(dy^2 + dz^2), etc.
func computeBoxInertiaDiag(massKg float64, localBounds cadcore.BBox) [3]float64 {
	sz := localBounds.Size()
	dx := max(sz.X, 1e-6)
	dy := max(sz.Y, 1e-6)
	dz := max(sz.Z, 1e-6)
	c := massKg / 12.0
	return [3]float64{
		c * (dy*dy + dz*dz),
		c * (dx*dx + dz*dz),
		c * (dx*dx + dy*dy),
	}
}

// computeDebrisVFXAnchor returns the world-space area-weighted centroid of a chunk's interior
// cut faces so dust, splinter and spark VFX spawn directly on the fracture seam.
// Falls back to com when the chunk has no interior cut faces (e.g. single-chunk mode).
func computeDebrisVFXAnchor(sh *cadcore.PolyMesh, com cadcore.Vec3, innerMat string) cadcore.Vec3 {
	var areaSum float64
	var weighted cadcore.Vec3
	for _, f := range sh.Faces {
		if f.Material != innerMat || len(f.Verts) < 3 {
			continue
		}
		v0 := sh.Verts[f.Verts[0]]
		for k := 1; k+1 < len(f.Verts); k++ {
			v1 := sh.Verts[f.Verts[k]]
			v2 := sh.Verts[f.Verts[k+1]]
			area := 0.5 * v1.Sub(v0).Cross(v2.Sub(v0)).Len()
			if area <= 1e-18 {
				continue
			}
			cent := v0.Add(v1).Add(v2).Scale(1.0 / 3.0)
			weighted = weighted.Add(cent.Scale(area))
			areaSum += area
		}
	}
	if areaSum <= 1e-18 {
		return com
	}
	return com.Add(weighted.Scale(1.0 / areaSum))
}

func destructPolyMeshCOM(m *cadcore.PolyMesh, fallback cadcore.Vec3) cadcore.Vec3 {
	ref := m.Bounds().Center()
	var totalVol float64
	var weighted cadcore.Vec3
	for _, f := range m.Faces {
		if len(f.Verts) < 3 {
			continue
		}
		v0 := m.Verts[f.Verts[0]].Sub(ref)
		for k := 1; k+1 < len(f.Verts); k++ {
			v1 := m.Verts[f.Verts[k]].Sub(ref)
			v2 := m.Verts[f.Verts[k+1]].Sub(ref)
			v6 := v0.Dot(v1.Cross(v2))
			totalVol += v6
			weighted = weighted.Add(v0.Add(v1).Add(v2).Scale(v6))
		}
	}
	if math.Abs(totalVol) < 1e-24 {
		return fallback
	}
	return ref.Add(weighted.Scale(1.0 / (4.0 * totalVol)))
}

func destructFallbackDir(idx int) cadcore.Vec3 {
	phi := math.Pi * (3 - math.Sqrt(5))
	y := 1 - 2*float64((idx%17)+1)/18.0
	r := math.Sqrt(max(0, 1-y*y))
	theta := phi * float64(idx+1)
	return cadcore.Vec3{X: math.Cos(theta) * r, Y: y, Z: math.Sin(theta) * r}.Norm()
}

func DestructSRGBToLinear(c color.RGBA) math3d.Vec4 {
	conv := func(u uint8) float32 {
		v := float64(u) / 255.0
		if v <= 0.04045 {
			return float32(v / 12.92)
		}
		return float32(math.Pow((v+0.055)/1.055, 2.4))
	}
	return math3d.Vec4{
		X: conv(c.R),
		Y: conv(c.G),
		Z: conv(c.B),
		W: float32(c.A) / 255.0,
	}
}

func Vec3Arr6(v cadcore.Vec3) [3]float64 {
	return [3]float64{authormeshchest.R6(v.X), authormeshchest.R6(v.Y), authormeshchest.R6(v.Z)}
}

// extractPrimaryGLBMaterial reads the first PBR material from a .glb file's JSON chunk,
// returning nil if the file cannot be parsed or defines no materials.
func extractPrimaryGLBMaterial(path string) *scenemodel.Material {
	data, err := os.ReadFile(path)
	if err != nil || len(data) < 20 {
		return nil
	}
	if binary.LittleEndian.Uint32(data[0:4]) != 0x46546C67 {
		return nil
	}
	chunkLen := int(binary.LittleEndian.Uint32(data[12:16]))
	chunkType := binary.LittleEndian.Uint32(data[16:20])
	if chunkType != 0x4E4F534A || 20+chunkLen > len(data) {
		return nil
	}
	var doc struct {
		Materials []struct {
			PBR *struct {
				BaseColorFactor []float64 `json:"baseColorFactor"`
				MetallicFactor  *float64  `json:"metallicFactor"`
				RoughnessFactor *float64  `json:"roughnessFactor"`
			} `json:"pbrMetallicRoughness"`
		} `json:"materials"`
	}
	if err := json.Unmarshal(data[20:20+chunkLen], &doc); err != nil || len(doc.Materials) == 0 {
		return nil
	}
	pbr := doc.Materials[0].PBR
	if pbr == nil {
		return nil
	}
	mat := scenemodel.Material{
		BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
		Roughness: 1.0,
		Metallic:  1.0,
	}
	if len(pbr.BaseColorFactor) >= 4 {
		mat.BaseColor = math3d.Vec4{
			X: float32(pbr.BaseColorFactor[0]),
			Y: float32(pbr.BaseColorFactor[1]),
			Z: float32(pbr.BaseColorFactor[2]),
			W: float32(pbr.BaseColorFactor[3]),
		}
	}
	if pbr.RoughnessFactor != nil {
		mat.Roughness = float32(*pbr.RoughnessFactor)
	}
	if pbr.MetallicFactor != nil {
		mat.Metallic = float32(*pbr.MetallicFactor)
	}
	return &mat
}
