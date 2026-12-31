package sceneassembly

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// BakeMapSet selects which texture maps BakeMaps bakes onto the low-poly UV atlas.
type BakeMapSet struct {
	Normal       bool
	ObjectNormal bool
	WorldNormal  bool
	BentNormal   bool
	AO           bool
	Cavity       bool
	Curvature    bool
	Thickness    bool
	Height       bool
	Position     bool
	MaterialID   bool
	BaseColor    bool
	ORM          bool
	Emissive     bool
	Opacity      bool
	Combined     bool
	DiffuseLight bool
	Shadow       bool
}

// DefaultBakeMaps is the default map set baked by kiln bakemaps: tangent-space normal, AO, packed ORM, and base color.
var DefaultBakeMaps = BakeMapSet{
	Normal:    true,
	AO:        true,
	ORM:       true,
	BaseColor: true,
}

// AllBakeMaps enables every supported map type.
var AllBakeMaps = BakeMapSet{
	Normal:       true,
	ObjectNormal: true,
	WorldNormal:  true,
	BentNormal:   true,
	AO:           true,
	Cavity:       true,
	Curvature:    true,
	Thickness:    true,
	Height:       true,
	Position:     true,
	MaterialID:   true,
	BaseColor:    true,
	ORM:          true,
	Emissive:     true,
	Opacity:      true,
	Combined:     true,
	DiffuseLight: true,
	Shadow:       true,
}

// ParseBakeMaps parses a comma-separated list of map names (normal, object-normal, world-normal, bent-normal, ao, cavity, curvature, thickness, height, position, material-id/id, basecolor, orm, emissive, opacity, combined, diffuse-light, shadow, or all).
// An empty specification returns DefaultBakeMaps.
func ParseBakeMaps(spec string) (BakeMapSet, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return DefaultBakeMaps, nil
	}
	var set BakeMapSet
	anySet := false
	for _, raw := range strings.Split(spec, ",") {
		tok := strings.ToLower(strings.TrimSpace(raw))
		if tok == "" {
			continue
		}
		anySet = true
		switch tok {
		case "all":
			set = AllBakeMaps
		case "normal":
			set.Normal = true
		case "object-normal", "object_normal":
			set.ObjectNormal = true
		case "world-normal", "world_normal", "worldnormal":
			set.WorldNormal = true
		case "bent-normal", "bent_normal", "bentnormal":
			set.BentNormal = true
		case "ao":
			set.AO = true
		case "cavity":
			set.Cavity = true
		case "curvature":
			set.Curvature = true
		case "thickness":
			set.Thickness = true
		case "height", "displacement":
			set.Height = true
		case "position", "pos":
			set.Position = true
		case "material-id", "material_id", "id":
			set.MaterialID = true
		case "basecolor", "base-color", "albedo", "color":
			set.BaseColor = true
		case "orm":
			set.ORM = true
		case "emissive", "emission":
			set.Emissive = true
		case "opacity", "alpha":
			set.Opacity = true
		case "combined":
			set.Combined = true
		case "diffuse-light", "diffuse_light", "diffuselight", "diffuse":
			set.DiffuseLight = true
		case "shadow":
			set.Shadow = true
		default:
			return BakeMapSet{}, fmt.Errorf("unknown bake map %q (valid: normal, object-normal, world-normal, bent-normal, ao, cavity, curvature, thickness, height, position, material-id, id, basecolor, orm, emissive, opacity, combined, diffuse-light, shadow, all)", raw)
		}
	}
	if !anySet {
		return DefaultBakeMaps, nil
	}
	return set, nil
}

// Names returns the enabled map names in canonical deterministic order.
func (s BakeMapSet) Names() []string {
	var out []string
	if s.Normal {
		out = append(out, "normal")
	}
	if s.ObjectNormal {
		out = append(out, "object-normal")
	}
	if s.WorldNormal {
		out = append(out, "world-normal")
	}
	if s.BentNormal {
		out = append(out, "bent-normal")
	}
	if s.AO {
		out = append(out, "ao")
	}
	if s.Cavity {
		out = append(out, "cavity")
	}
	if s.Curvature {
		out = append(out, "curvature")
	}
	if s.Thickness {
		out = append(out, "thickness")
	}
	if s.Height {
		out = append(out, "height")
	}
	if s.Position {
		out = append(out, "position")
	}
	if s.MaterialID {
		out = append(out, "material-id")
	}
	if s.BaseColor {
		out = append(out, "basecolor")
	}
	if s.ORM {
		out = append(out, "orm")
	}
	if s.Emissive {
		out = append(out, "emissive")
	}
	if s.Opacity {
		out = append(out, "opacity")
	}
	if s.Combined {
		out = append(out, "combined")
	}
	if s.DiffuseLight {
		out = append(out, "diffuse-light")
	}
	if s.Shadow {
		out = append(out, "shadow")
	}
	return out
}

// Any reports whether at least one map is enabled.
func (s BakeMapSet) Any() bool {
	return s.Normal || s.ObjectNormal || s.WorldNormal || s.BentNormal || s.AO || s.Cavity || s.Curvature || s.Thickness || s.Height || s.Position || s.MaterialID || s.BaseColor || s.ORM || s.Emissive || s.Opacity || s.Combined || s.DiffuseLight || s.Shadow
}

// BakeMapsOptions configures BakeMaps.
type BakeMapsOptions struct {
	// Size is the texture width and height in texels (power of two in 64..MaxTextureSize; default 1024).
	Size int
	// Maps selects which PBR maps to bake (zero value uses DefaultBakeMaps).
	Maps BakeMapSet
	// AutoMaps adds the emissive map when a high-poly material gives off light and the opacity map when one draws its alpha, for a caller that left the map set at its default; otherwise such an input Maps leaves out is reported.
	AutoMaps bool
	// AA is the anti-aliasing sample count per texel: 1, 2, or 4 (default 1).
	AA int
	// CageOffset is the outward ray origin offset along smoothed low-poly normals in metres (<= 0 auto-computes 2% of high-poly bounding-box diagonal).
	CageOffset float64
	// MaxRayDist is the maximum inward ray search distance beyond the low-poly surface in metres (<= 0 auto-computes max(2*CageOffset, 5% of diagonal)).
	MaxRayDist float64
	// AOSamples is the deterministic cosine-weighted hemisphere ray count per texel for AO (default 32).
	AOSamples int
	// AODistance is the maximum AO ray length in metres (<= 0 auto-computes 15% of diagonal).
	AODistance float64
	// AOStrength is the glTF occlusionTexture.strength in [0, 1] (<= 0 defaults to 1.0).
	AOStrength float64
	// ThicknessDistance is the maximum inward ray length in metres for thickness maps (<= 0 auto-computes 50% of diagonal).
	ThicknessDistance float64
	// MatchByName matches low-poly parts to high-poly parts by base name (stripping _low/_high/_lp/_hp suffixes) to prevent cross-part ray bleeding.
	MatchByName bool
	// Margin is the UV island dilation bleed radius in texels (0 defaults to 4 unless MarginSet is true; valid 0..64).
	Margin int
	// MarginSet distinguishes an explicit Margin of 0 (no dilation) from the default.
	MarginSet bool
	// MarginType chooses how the margin is filled (empty selects BakeMarginExtend).
	MarginType BakeMarginType
	// BitDepth selects output bit depth: 8 (default, or 0) or 16 (populates Images16 with NRGBA64).
	BitDepth int
	// Cage is an optional custom cage scene whose visible parts have matching vertex count/order per part as the low-poly mesh.
	// When set, each texel casts its projection ray from the barycentrically interpolated cage point C inward toward the low-poly surface point P.
	Cage *scenemodel.Built
	// IDMode chooses what each flat colour of the material-id map stands for (empty selects BakeIDMaterial).
	IDMode BakeIDMode
	// BakeToVColor optionally samples the chosen baked map ("ao", "curvature", "thickness", or "combined") onto the low-poly mesh's COLOR_0 vertex colors.
	BakeToVColor string
	// Name is the base texture name prefix (default "baked").
	Name string
	// BevelRadius, when positive, rounds every hard edge of the surface the bake samples within this many metres in the normal maps, like Cycles' Bevel shader node: the bevelled normal bends the sampled one.
	BevelRadius float64
	// BevelSamples is the number of fixed-pattern rays per texel the bevel casts, 8..256 (0 selects 64).
	BevelSamples int
	// BevelSharpAngle limits the bevel to edges whose faces meet at more than this many degrees (0 rounds every edge).
	BevelSharpAngle float64
	// Tiling, when set, bakes a tileable texture onto a flat low-poly plane (BakeTilePlane): the high-poly geometry repeats by the tiling's periods, and a zero CageOffset or MaxRayDist reaches the highest and lowest high-poly detail off the plane.
	Tiling *BakeTiling
	// Sets, when set, bakes one map set and one low-poly material per texture set (BakeSetsMaterial or BakeSetsUDIM) instead of one atlas for the whole mesh.
	Sets BakeSetMode
	// SetSizes overrides Size for the texture sets it names.
	SetSizes map[string]int
	// Device is where the bake traces its rays: rendercore.DeviceCPU (or empty), DeviceGPU, which fails with rendercore.ErrNoHardwareGPU where no hardware GPU can run the traversal, or DeviceAuto, which then falls back to the CPU and records why in BakeMapsResult.Device. GPU maps match CPU ones on all but under 0.1% of covered texels, where the GPU's float32 traversal misses a grazing hit.
	Device string
}

// BakeMapsResult reports baking metrics and holds the baked 8-bit (and optionally 16-bit) images.
type BakeMapsResult struct {
	HighTriangles int                       `json:"highTriangles"`
	LowTriangles  int                       `json:"lowTriangles"`
	Size          int                       `json:"size"`
	Maps          []string                  `json:"maps"`
	UVCoverage    float64                   `json:"uvCoverage"`
	RayHitRate    float64                   `json:"rayHitRate"`
	Misses        int                       `json:"misses"`
	Covered       int                       `json:"-"`
	CageOffset    float64                   `json:"cageOffset"`
	MaxRayDist    float64                   `json:"maxRayDist"`
	CustomCage    bool                      `json:"customCage,omitempty"`
	BakeToVColor  string                    `json:"bakeToVColor,omitempty"`
	MeanAO        float64                   `json:"meanAO,omitempty"`
	BevelRadius   float64                   `json:"bevelRadius,omitempty"`
	Margin        int                       `json:"margin,omitempty"`
	MarginType    BakeMarginType            `json:"marginType,omitempty"`
	BitDepth      int                       `json:"bitDepth,omitempty"`
	Images        map[string]*image.NRGBA   `json:"-"`
	Images16      map[string]*image.NRGBA64 `json:"-"`
	// Sets holds each texture set of a BakeMapsOptions.Sets bake, whose images replace Images and Images16.
	Sets []BakeSetResult `json:"sets,omitempty"`
	// Diagnostics lists the high-poly inputs the baked maps and the low-poly material cannot carry.
	Diagnostics []diag.Diagnostic `json:"-"`
	// Device records where the bake traced its rays.
	Device rendercore.DeviceInfo `json:"-"`
}

// CountVisibleTriangles counts triangles across all visible drawables in b.
func CountVisibleTriangles(b *scenemodel.Built) int {
	if b == nil {
		return 0
	}
	total := 0
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			m := &d.Parts[pi].Mesh
			if len(m.Indices) >= 3 {
				total += len(m.Indices) / 3
			} else {
				total += len(m.Positions) / 3
			}
		}
	}
	return total
}

// BuildAutoLowPoly merges all visible triangles of high in world space into a single unified mesh,
// optionally runs QEM decimation (via targetTris or decimateRatio), and unwraps non-overlapping UV
// charts packed for atlasSize. The resulting scene has one drawable and one part sharing a single UV atlas.
// protect, resolved regions in high's rest world space (ResolveProtectRegions), weights the decimation toward them.
func BuildAutoLowPoly(high *scenemodel.Built, name string, targetTris int, decimateRatio float32, atlasSize int, protect []scenemesh.ProtectRegion) (*sceneclothedit1.Scene, scenemesh.MeshProcessReport, error) {
	if high == nil {
		return nil, scenemesh.MeshProcessReport{}, errors.New("auto low-poly: nil high-poly scene")
	}
	if name == "" {
		name = "baked"
	}
	var merged render3d.Mesh
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, d := range high.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			m := &d.Parts[pi].Mesh
			nVerts := len(m.Positions)
			if nVerts == 0 {
				continue
			}
			// Merge at rest, where the bake's BVH places the high-poly parts, so a skinned part lands where its joints put it.
			pl := NewBakePlacement(d, &d.Parts[pi], jms)
			var nMatShared [9]float64
			var hasNMatShared bool
			if pl.PerVtx == nil {
				nMatShared, hasNMatShared = scenecore1.WorldNormalMatrix(pl.World)
			}
			base := uint32(len(merged.Positions))
			hasNorm := len(m.Normals) == nVerts
			for i, p := range m.Positions {
				mi := pl.At(i)
				merged.Positions = append(merged.Positions, mi.TransformPoint(p))
				var n math3d.Vec3
				if hasNorm {
					nv := [3]float64{float64(m.Normals[i].X), float64(m.Normals[i].Y), float64(m.Normals[i].Z)}
					nMat, hasNMat := nMatShared, hasNMatShared
					if pl.PerVtx != nil {
						nMat, hasNMat = scenecore1.WorldNormalMatrix(mi)
					}
					if hasNMat {
						nv = scenecore1.MulMat3Vec(nMat, nv)
					}
					u := scenesculpt.Unit3(nv)
					n = math3d.Vec3{X: float32(u[0]), Y: float32(u[1]), Z: float32(u[2])}
				} else {
					n = math3d.Vec3{Y: 1}
				}
				merged.Normals = append(merged.Normals, n)
			}
			if len(m.Indices) >= 3 {
				for _, idx := range m.Indices {
					merged.Indices = append(merged.Indices, base+idx)
				}
			} else {
				for i := range nVerts / 3 * 3 {
					merged.Indices = append(merged.Indices, base+uint32(i))
				}
			}
		}
	}
	if len(merged.Indices) < 3 {
		return nil, scenemesh.MeshProcessReport{}, errors.New("auto low-poly: high-poly scene has no visible triangles")
	}

	root := scene3d.NewNode("main")
	objNode := scene3d.NewNode(name)
	_ = root.AddChild(objNode)
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{name: objNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   objNode,
			Object: name,
			Parts: []scenemodel.Part{{
				Mesh:   merged,
				MeshID: 0,
				Material: scenemodel.Material{
					BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
					Roughness: 0.5,
					Metallic:  0,
				},
				MaterialID: 0,
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}

	if atlasSize <= 0 {
		atlasSize = 1024
	}
	curTris := len(merged.Indices) / 3
	procOpts := scenemesh.MeshProcessOptions{}
	if targetTris > 0 && targetTris < curTris {
		procOpts.TargetTriangles = targetTris
	} else if decimateRatio > 0 && decimateRatio < 1 {
		procOpts.DecimateRatio = decimateRatio
	}
	rep, err := scenemeshops.ApplyMeshModifiersProtected(context.Background(), b, procOpts, protect)
	if err != nil {
		return nil, rep, fmt.Errorf("auto low-poly: %w", err)
	}
	if rep.UVAtlasSize, err = UnwrapForBake(b, high, atlasSize, 0); err != nil {
		return nil, rep, fmt.Errorf("auto low-poly: %w", err)
	}
	// Keep MeshIDs 0-based (0..N-1) and b.Meshes in sync for render.NewSession.
	b.Drawables[0].Parts[0].MeshID = 0
	b.Meshes = 1
	return &sceneclothedit1.Scene{Path: name + ".glb", Built: b}, rep, nil
}

// TransferBakeSkin binds the merged low-poly mesh of low (BuildAutoLowPoly's output, baked at rest) to the skin the visible parts of high deform with, giving each vertex the joints and weights of the nearest skinned high-poly triangle at rest, as an assembly part's transferSkinFrom does. It returns a scene that draws only low's mesh but keeps high's node tree and models, so an export carries the joints, their inverse bind matrices and the models' animations. It returns nil and no error when no visible part of high is skinned, and an error when they deform with more than one skin, since one merged mesh binds one skin.
func TransferBakeSkin(high, low *scenemodel.Built) (*scenemodel.Built, error) {
	if high == nil || low == nil {
		return nil, errors.New("bakemaps: both high-poly and low-poly scenes are required")
	}
	var visible []*scenemodel.Drawable
	var skins []*scenemodel.Skin
	seen := map[*scenemodel.Skin]bool{}
	for _, d := range high.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		visible = append(visible, d)
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if scenecore2.PartSkinned(d, p) && scenecore2.SkinLengthsMatch(p) && len(d.Skin.Joints) > 0 && !seen[d.Skin] {
				seen[d.Skin] = true
				skins = append(skins, d.Skin)
			}
		}
	}
	switch {
	case len(skins) == 0:
		return nil, nil
	case len(skins) > 1:
		return nil, fmt.Errorf("the high-poly input deforms with %d skins, but the merged low-poly mesh can bind only one", len(skins))
	}
	skin := skins[0]
	surf := BuildGarmentSurfaceBVH(visible)
	if !surf.HasSkin {
		return nil, errors.New("the high-poly input's skinned parts have no triangles to take joint weights from")
	}
	root := skin.Joints[0]
	if root == nil {
		return nil, fmt.Errorf("skin %q joint 0 has no node", skin.Name)
	}
	// The mesh joins the layer that holds the skeleton, where an export finds it; a scene without layers takes the skeleton's top node.
	layers := map[*scene3d.Node]bool{}
	for _, ln := range high.Layers {
		layers[ln] = true
	}
	for !layers[root] && root.Parent() != nil {
		root = root.Parent()
	}
	// Keep the baked mesh's node name apart from the high-poly nodes it now sits among.
	names := map[string]bool{}
	var collect func(n *scene3d.Node)
	collect = func(n *scene3d.Node) {
		names[n.Name] = true
		for _, c := range n.Children() {
			collect(c)
		}
	}
	collect(root)
	for _, d := range low.Drawables {
		if d != nil && d.Node != nil && names[d.Node.Name] {
			d.Node.Name += "_baked"
		}
	}
	if err := TransferSkinToDrawables(root, low.Drawables, skin, surf); err != nil {
		return nil, err
	}
	// The baked normal map was encoded against tangents in rest world space; regenerate them from the bind-space mesh the renderer skins back to rest.
	for _, d := range low.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if p.Material.NormalTexture != nil && len(p.Mesh.UVs) == len(p.Mesh.Positions) {
				if err := scenemesh.GltfTangents(&p.Mesh); err != nil {
					return nil, fmt.Errorf("bakemaps: skinned low-poly tangents: %w", err)
				}
			}
		}
	}
	out := &scenemodel.Built{
		Nodes3D:   high.Nodes3D,
		Drawables: low.Drawables,
		Models:    high.Models,
		Meshes:    low.Meshes,
		Materials: low.Materials,
	}
	if skin.WorldSpace {
		out.Skins = []*scenemodel.Skin{skin}
	}
	return out, nil
}

// BakeMaps projects high-poly geometry, normals, materials, AO, curvature, and height onto low's UV atlas,
// binds the baked PBR maps onto low's visible parts, and returns the baking statistics and images.
func BakeMaps(high, low *scenemodel.Built, opts BakeMapsOptions) (BakeMapsResult, error) {
	if high == nil || low == nil {
		return BakeMapsResult{}, errors.New("bakemaps: both high-poly and low-poly scenes are required")
	}
	if !opts.Maps.Any() {
		opts.Maps = DefaultBakeMaps
	}
	bakeVColor, err := ParseBakeVColorMap(opts.BakeToVColor)
	if err != nil {
		return BakeMapsResult{}, fmt.Errorf("bakemaps: %w", err)
	}
	switch bakeVColor {
	case "ao":
		opts.Maps.AO = true
	case "curvature":
		opts.Maps.Curvature = true
	case "thickness":
		opts.Maps.Thickness = true
	case "combined":
		opts.Maps.Combined = true
	}
	if opts.Size == 0 {
		opts.Size = 1024
	}
	if !scenecore5.IsValidBakeSize(opts.Size) {
		return BakeMapsResult{}, fmt.Errorf("bakemaps: size %d must be a power of two between 64 and %d", opts.Size, scenecore3.MaxTextureSize)
	}
	if opts.AA == 0 {
		opts.AA = 1
	}
	if opts.AA != 1 && opts.AA != 2 && opts.AA != 4 {
		return BakeMapsResult{}, fmt.Errorf("bakemaps: aa must be 1, 2, or 4, got %d", opts.AA)
	}
	if opts.AOSamples <= 0 {
		opts.AOSamples = 32
	}
	if opts.AOStrength <= 0 {
		opts.AOStrength = 1.0
	}
	opts.AOStrength = scenesculpt.ClampF64(opts.AOStrength, 0, 1)
	margin := opts.Margin
	if margin == 0 && !opts.MarginSet {
		margin = scenesculpt.ColorTextureDilation
	}
	if margin < 0 || margin > 64 {
		return BakeMapsResult{}, fmt.Errorf("bakemaps: margin must be between 0 and 64, got %d", margin)
	}
	marginType, err := ParseBakeMarginType(string(opts.MarginType))
	if err != nil {
		return BakeMapsResult{}, fmt.Errorf("bakemaps: %w", err)
	}
	bitDepth := opts.BitDepth
	if bitDepth == 0 {
		bitDepth = 8
	}
	if bitDepth != 8 && bitDepth != 16 {
		return BakeMapsResult{}, fmt.Errorf("bakemaps: bit depth must be 8 or 16, got %d", bitDepth)
	}
	if opts.Name == "" {
		opts.Name = "baked"
	}
	idMode, err := ParseBakeIDMode(string(opts.IDMode))
	if err != nil {
		return BakeMapsResult{}, fmt.Errorf("bakemaps: %w", err)
	}
	if opts.BevelRadius < 0 || math.IsNaN(opts.BevelRadius) || math.IsInf(opts.BevelRadius, 0) {
		return BakeMapsResult{}, fmt.Errorf("bakemaps: bevel radius must be a non-negative number, got %v", opts.BevelRadius)
	}
	if opts.BevelSamples == 0 {
		opts.BevelSamples = 64
	}
	if opts.BevelSamples < 8 || opts.BevelSamples > 256 {
		return BakeMapsResult{}, fmt.Errorf("bakemaps: bevel samples must be between 8 and 256, got %d", opts.BevelSamples)
	}
	if opts.BevelSharpAngle < 0 || opts.BevelSharpAngle >= 180 || math.IsNaN(opts.BevelSharpAngle) {
		return BakeMapsResult{}, fmt.Errorf("bakemaps: bevel sharp angle must be in [0, 180) degrees, got %v", opts.BevelSharpAngle)
	}
	if opts.Sets, err = ParseBakeSetMode(string(opts.Sets)); err != nil {
		return BakeMapsResult{}, fmt.Errorf("bakemaps: %w", err)
	}
	if opts.Sets != "" && (opts.Tiling != nil || opts.Cage != nil) {
		return BakeMapsResult{}, errors.New("bakemaps: texture sets cannot be baked with a tiling or a custom cage")
	}
	if opts.Sets == "" && len(opts.SetSizes) > 0 {
		return BakeMapsResult{}, errors.New("bakemaps: set sizes need texture sets")
	}
	for name, sz := range opts.SetSizes {
		if !scenecore5.IsValidBakeSize(sz) {
			return BakeMapsResult{}, fmt.Errorf("bakemaps: set %s size %d must be a power of two between 64 and %d", name, sz, scenecore3.MaxTextureSize)
		}
	}
	bevel := newBakeBevel(opts.BevelRadius, opts.BevelSamples, opts.BevelSharpAngle)

	bvh := buildHighPolyBVH(high, idMode)
	if len(bvh.Tris) == 0 {
		return BakeMapsResult{}, errors.New("bakemaps: high-poly scene has no visible triangles")
	}
	if tl := opts.Tiling; tl != nil {
		above, below := bakeTileReach(bvh, tl)
		floor := 0.01 * max(bvh.Diag, 1e-4)
		if opts.CageOffset <= 0 {
			opts.CageOffset = max(1.02*above, floor)
		}
		if opts.MaxRayDist <= 0 {
			opts.MaxRayDist = max(1.02*below, floor)
		}
		reach := opts.AODistance
		if reach <= 0 {
			reach = 0.15 * bvh.Diag
		}
		if opts.Maps.Thickness {
			td := opts.ThicknessDistance
			if td <= 0 {
				td = 0.5 * bvh.Diag
			}
			reach = max(reach, td)
		}
		bvh = tileBakeBVH(bvh, tl, bakeTileRings(tl.PeriodU, reach), bakeTileRings(tl.PeriodV, reach))
	}
	var partBVHs map[string]*BakeBVH
	if opts.MatchByName {
		partBVHs = buildPartBVHs(bvh)
	}
	gpuTracer, device, err := openBakeGPU(opts.Device, bakeGPUBVHs(bvh, partBVHs))
	if err != nil {
		return BakeMapsResult{}, fmt.Errorf("bakemaps: %w", err)
	}
	if gpuTracer != nil {
		defer gpuTracer.close()
	}
	diags := bvh.diags
	lowMat := bakeLowMaterial(bvh.mats)
	if lowMat.emissive && !opts.Maps.Emissive {
		if opts.AutoMaps {
			opts.Maps.Emissive = true
		} else {
			diags = append(diags, bakeMapMissing("emissive", "light the high-poly material gives off"))
		}
	}
	if lowMat.alphaMode != render3d.AlphaOpaque || lowMat.alphaHash {
		if !opts.Maps.Opacity {
			if opts.AutoMaps {
				opts.Maps.Opacity = true
			} else {
				diags = append(diags, bakeMapMissing("opacity", "base color alpha of the high-poly material"))
			}
		}
		if opts.Maps.Opacity && !opts.Maps.BaseColor {
			diags = append(diags, diag.Diagnostic{
				Severity: diag.Warning,
				Code:     diag.CodeBakeInputIgnored,
				Stage:    diag.StageBake,
				Message:  "the opacity map is written on its own, but the low-poly material draws alpha only from a base color map, so it stays opaque",
				Fix:      "add basecolor to -maps",
			})
		}
	}

	job := &bakeJob{
		high:       high,
		opts:       opts,
		bvh:        bvh,
		partBVHs:   partBVHs,
		bevel:      bevel,
		lowMat:     lowMat,
		diags:      diags,
		bakeVColor: bakeVColor,
		margin:     margin,
		marginType: marginType,
		bitDepth:   bitDepth,
		gpu:        gpuTracer,
	}
	var res BakeMapsResult
	if opts.Sets != "" {
		res, err = job.bakeSets(low)
	} else {
		res, err = job.Bake(low, nil)
	}
	res.Device = device
	return res, err
}

// bakeJob is one bake's checked options and high-poly state, which every texture set of the bake shares.
type bakeJob struct {
	high       *scenemodel.Built
	opts       BakeMapsOptions
	bvh        *BakeBVH
	partBVHs   map[string]*BakeBVH
	bevel      *bakeBevel
	lowMat     bakeLowMaterialInputs
	diags      []diag.Diagnostic
	bakeVColor string
	margin     int
	marginType BakeMarginType
	bitDepth   int
	// gpu traces the bake's rays on the hardware GPU; nil traces them on the CPU.
	gpu *bakeGPU
}

// bake bakes the visible low-poly parts of set, or all of them when set is nil, onto one atlas and binds the maps to them. A set's low-poly material takes its alpha mode and sidedness from the high-poly materials its texels sample rather than from every high-poly material.
func (j *bakeJob) Bake(low *scenemodel.Built, set *bakeSet) (BakeMapsResult, error) {
	high, opts, bvh, partBVHs, bevel, lowMat, diags := j.high, j.opts, j.bvh, j.partBVHs, j.bevel, j.lowMat, j.diags
	bakeVColor, margin, marginType, bitDepth := j.bakeVColor, j.margin, j.marginType, j.bitDepth
	want16 := bitDepth == 16
	if set != nil {
		opts.Size = set.size
		opts.Name = set.texName
	}

	// Collect all visible low-poly parts and prepare normals + glTF tangents.
	type lowPartRef struct {
		part   *scenemodel.Part
		bvh    *BakeBVH
		world  math3d.Mat4
		nMat   [9]float64
		hasNM  bool
		detNeg bool
	}
	var lowParts []lowPartRef
	var lowMeshes []render3d.Mesh
	var lowWorlds []math3d.Mat4
	lowTris := 0
	needTangents := opts.Maps.Normal || opts.Maps.BentNormal

	lowJMs := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, d := range low.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		targetBVH := bvh
		if opts.MatchByName && partBVHs != nil {
			if matched := partBVHs[bakePartBaseName(bakeDrawableName(d))]; matched != nil && len(matched.TriIndices) > 0 {
				targetBVH = matched
			}
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			n := len(p.Mesh.Positions)
			if n == 0 || (set != nil && !set.parts[p]) {
				continue
			}
			if len(p.Mesh.UVs) != n {
				return BakeMapsResult{}, fmt.Errorf("bakemaps: low-poly %s part %d has no UVs (%d UVs for %d vertices); pass -unwrap-uv or supply a UV-mapped low-poly mesh", d.Object, pi, len(p.Mesh.UVs), n)
			}
			if len(p.Mesh.Normals) != n {
				EnsureFlatNormals(&p.Mesh)
			}
			if needTangents {
				if err := scenemesh.GltfTangents(&p.Mesh); err != nil {
					return BakeMapsResult{}, fmt.Errorf("bakemaps: low-poly %s part %d tangents: %w", d.Object, pi, err)
				}
			}
			// A skinned part is baked where its joints put it at rest, from a rest-pose copy of its mesh, while the maps and tangents stay on its bind-space mesh, which the renderer skins back to that pose.
			pl := NewBakePlacement(d, p, lowJMs)
			mesh := p.Mesh
			world := pl.World
			if pl.PerVtx != nil {
				mesh = RestPoseMesh(p.Mesh, pl.PerVtx)
				world = math3d.Mat4Identity()
			}
			nMat, hasNM := scenecore1.WorldNormalMatrix(world)
			lowParts = append(lowParts, lowPartRef{
				part:   p,
				bvh:    targetBVH,
				world:  world,
				nMat:   nMat,
				hasNM:  hasNM,
				detNeg: Mat4LinearDet(world) < 0,
			})
			lowMeshes = append(lowMeshes, mesh)
			lowWorlds = append(lowWorlds, world)
			if len(p.Mesh.Indices) >= 3 {
				lowTris += len(p.Mesh.Indices) / 3
			} else {
				lowTris += n / 3
			}
		}
	}
	if len(lowParts) == 0 {
		return BakeMapsResult{}, errors.New("bakemaps: low-poly scene has no visible parts")
	}

	cageData, err := extractBakeCage(opts.Cage, lowMeshes)
	if err != nil {
		return BakeMapsResult{}, err
	}

	diagLen := max(bvh.Diag, 1e-4)
	cageOffset := opts.CageOffset
	if cageOffset <= 0 {
		cageOffset = 0.02 * diagLen
		if cageData == nil {
			cageOffset = min(cageOffset, bakeCageReach(high, low, diagLen))
		}
	}
	maxRayDistExplicit := opts.MaxRayDist > 0
	maxRayDist := opts.MaxRayDist
	if maxRayDist <= 0 {
		maxRayDist = max(2.0*cageOffset, 0.05*diagLen)
	}
	aoDist := opts.AODistance
	if aoDist <= 0 {
		aoDist = 0.15 * diagLen
	}
	aoEps := max(1e-5*diagLen, 1e-6)
	heightRange := max(cageOffset, maxRayDist)
	thicknessDist := opts.ThicknessDistance
	if thicknessDist <= 0 {
		thicknessDist = 0.5 * diagLen
	}
	cavityDist := max(min(0.025*diagLen, 0.25*aoDist), 4*aoEps)
	bboxMin := bvh.MinB
	bboxSize := scenecore3.Sub3(bvh.MaxB, bvh.MinB)

	cageNormals := computeSmoothedCageNormals(lowMeshes, lowWorlds, diagLen)
	size := opts.Size
	owner, tris := scenesculpt.RasterizeAtlas(size, lowMeshes)

	needWorldNormal := opts.Maps.WorldNormal
	needCombined := opts.Maps.Combined
	needDiffuseLight := opts.Maps.DiffuseLight
	needShadow := opts.Maps.Shadow
	needLighting := needCombined || needDiffuseLight || needShadow
	needAO := opts.Maps.AO || opts.Maps.ORM || needCombined || needDiffuseLight
	needBaseColor := opts.Maps.BaseColor
	needORM := opts.Maps.ORM
	needNormal := opts.Maps.Normal
	needObjNormal := opts.Maps.ObjectNormal
	needBentNormal := opts.Maps.BentNormal
	needCavity := opts.Maps.Cavity
	needCurv := opts.Maps.Curvature
	needThickness := opts.Maps.Thickness
	needHeight := opts.Maps.Height
	needPos := opts.Maps.Position
	needMatID := opts.Maps.MaterialID
	needEmissive := opts.Maps.Emissive
	needOpacity := opts.Maps.Opacity
	needShade := needBaseColor || needORM || needAO || needNormal || needObjNormal || needWorldNormal || needEmissive || needOpacity || needCombined || needDiffuseLight

	var lightRig bakeLightingRig
	if needLighting {
		lightRig = buildBakeLightingRig(high, diagLen)
	}

	var normalBuf, objNormalBuf, worldNormalBuf, bentNormalBuf, aoBuf, cavityBuf, curvBuf, thicknessBuf, heightBuf, posBuf, matIDBuf, baseBuf, ormBuf, emissiveBuf, opacityBuf, combinedBuf, diffLightBuf, shadowBuf []float32
	if needNormal {
		normalBuf = make([]float32, size*size*3)
	}
	if needObjNormal {
		objNormalBuf = make([]float32, size*size*3)
	}
	if needWorldNormal {
		worldNormalBuf = make([]float32, size*size*3)
	}
	if needBentNormal {
		bentNormalBuf = make([]float32, size*size*3)
	}
	if opts.Maps.AO {
		aoBuf = make([]float32, size*size*3)
	}
	if needCavity {
		cavityBuf = make([]float32, size*size*3)
	}
	if needCurv {
		curvBuf = make([]float32, size*size*3)
	}
	if needThickness {
		thicknessBuf = make([]float32, size*size*3)
	}
	if needHeight {
		heightBuf = make([]float32, size*size*3)
	}
	if needPos {
		posBuf = make([]float32, size*size*3)
	}
	if needMatID {
		matIDBuf = make([]float32, size*size*3)
	}
	if needBaseColor {
		baseBuf = make([]float32, size*size*3)
	}
	if needORM {
		ormBuf = make([]float32, size*size*3)
	}
	if needEmissive {
		emissiveBuf = make([]float32, size*size*3)
	}
	if needOpacity {
		opacityBuf = make([]float32, size*size*3)
	}
	if needCombined {
		combinedBuf = make([]float32, size*size*3)
	}
	if needDiffuseLight {
		diffLightBuf = make([]float32, size*size*3)
	}
	if needShadow {
		shadowBuf = make([]float32, size*size*3)
	}

	aaOffsets := bakeAAOffsets(opts.AA)
	rowMisses := make([]int, size)
	rowHits := make([]int, size)
	// rowMats records, per atlas row, the high-poly materials a set's texels sample.
	var rowMats [][]bool
	if set != nil {
		rowMats = make([][]bool, size)
		for y := range rowMats {
			rowMats[y] = make([]bool, len(bvh.mats))
		}
	}

	// bakeTexel bakes the covered texel (x, y), its ray queries answered by tr, marks the high-poly materials it samples in mats unless that is nil, and reports whether every ray it cast missed.
	bakeTexel := func(x, y int, tr *bakeTracer, mats []bool) bool {
		fs := float64(size)
		o := y*size + x
		own := owner[o]
		var t scenesculpt.AtlasTri
		centroidOnly := false
		if own < 0 {
			t = tris[-own-2]
			centroidOnly = true
		} else {
			t = tris[own]
		}
		lp := &lowParts[t.Mesh]
		m := &lowMeshes[t.Mesh]
		cn := cageNormals[t.Mesh]

		var px, py [3]float64
		var area float64
		if !centroidOnly {
			px, py, area = scenesculpt.AtlasTriUV(fs, m, t)
		}

		var tsNrmSum, osNrmSum, wsNrmSum, bentSum, posSum, baseSum, emissiveSum, combinedSum, diffLightSum, idColor [3]float64
		var aoSum, roughSum, metalSum, cavitySum, curvSum, thicknessSum, heightSum, opacitySum, shadowSum float64
		hasID := false
		sampleCount := 0
		texelMissed := true
		activeBVH := lp.bvh

		for si, off := range aaOffsets {
			var bw [3]float64
			if centroidOnly {
				if si > 0 {
					break
				}
				bw = [3]float64{1.0 / 3.0, 1.0 / 3.0, 1.0 / 3.0}
			} else {
				bw = AtlasBaryClamped(px, py, area, float64(x)+off[0], float64(y)+off[1])
			}

			var posL, nrmL, tanL, cageDir [3]float64
			var tw float64
			for k := range 3 {
				vi := t.Idx[k]
				w := bw[k]
				p := m.Positions[vi]
				n := m.Normals[vi]
				posL[0] += w * float64(p.X)
				posL[1] += w * float64(p.Y)
				posL[2] += w * float64(p.Z)
				nrmL[0] += w * float64(n.X)
				nrmL[1] += w * float64(n.Y)
				nrmL[2] += w * float64(n.Z)
				c := cn[vi]
				cageDir[0] += w * c[0]
				cageDir[1] += w * c[1]
				cageDir[2] += w * c[2]
				if needTangents && vi < len(m.Tangents) {
					tg := m.Tangents[vi]
					tanL[0] += w * float64(tg.X)
					tanL[1] += w * float64(tg.Y)
					tanL[2] += w * float64(tg.Z)
					tw += w * float64(tg.W)
				}
			}

			wpV := lp.world.TransformPoint(math3d.Vec3{X: float32(posL[0]), Y: float32(posL[1]), Z: float32(posL[2])})
			posW := [3]float64{float64(wpV.X), float64(wpV.Y), float64(wpV.Z)}

			nrmW := nrmL
			if lp.hasNM {
				nrmW = scenecore1.MulMat3Vec(lp.nMat, nrmL)
			}
			nrmW = scenesculpt.Unit3(nrmW)
			if scenecore3.Dot3(cageDir, cageDir) > 1e-18 {
				cageDir = scenesculpt.Unit3(cageDir)
			} else {
				cageDir = nrmW
			}

			// Cage projection: start from custom cage point C (or smoothed-normal offset) and shoot inward.
			rayOrig, rayDir, outwardDir, cageDist, tMax := cageRayForSample(
				cageData, t.Mesh, t.Idx, bw, posW, cageDir, cageOffset, maxRayDist, maxRayDistExplicit,
			)

			hit, ok := tr.closest(activeBVH, rayOrig, rayDir, 0, tMax, true, outwardDir)
			if !ok {
				hit, ok = tr.closest(activeBVH, rayOrig, rayDir, 0, tMax, false, outwardDir)
			}
			var signedDist float64
			if ok {
				signedDist = cageDist - hit.T
				texelMissed = false
			} else {
				hit, ok = activeBVH.closestPoint(posW)
				if !ok {
					continue
				}
				signedDist = scenecore3.Dot3(scenecore3.Sub3(hit.Pos, posW), outwardDir)
			}

			tri := &activeBVH.Tris[hit.TriIdx]
			if mats != nil {
				mats[tri.matIdx] = true
			}
			w0 := 1.0 - hit.U - hit.V
			nh := scenesculpt.Unit3([3]float64{
				w0*tri.n0[0] + hit.U*tri.n1[0] + hit.V*tri.n2[0],
				w0*tri.n0[1] + hit.U*tri.n1[1] + hit.V*tri.n2[1],
				w0*tri.n0[2] + hit.U*tri.n1[2] + hit.V*tri.n2[2],
			})
			if scenecore3.Dot3(nh, nh) < 1e-12 {
				nh = tri.Fn
			}

			var hs bakeHitSample
			if needShade {
				hs = activeBVH.shade(tri, w0, hit.U, hit.V, nh)
				if bevel != nil {
					if bn, bent := bevel.Normal(activeBVH, hit.Pos, tri.Fn); bent {
						hs.normal = rotateBetween(tri.Fn, bn, hs.normal)
					}
				}
			}
			var tt, bt [3]float64
			if needTangents {
				tanW := MulLinearMat4Vec(lp.world, tanL)
				tt = scenesculpt.Unit3(scenecore3.Sub3(tanW, scenesculpt.Scale3(nrmW, scenecore3.Dot3(nrmW, tanW))))
				bt = scenecore3.Cross3(nrmW, tt)
				signW := tw
				if lp.detNeg {
					signW = -signW
				}
				if signW < 0 {
					bt = scenesculpt.Scale3(bt, -1)
				}
			}
			if needNormal {
				tsNrmSum[0] += scenecore3.Dot3(hs.normal, tt)
				tsNrmSum[1] += scenecore3.Dot3(hs.normal, bt)
				tsNrmSum[2] += scenecore3.Dot3(hs.normal, nrmW)
			}
			if needObjNormal {
				osNrmSum[0] += hs.normal[0]
				osNrmSum[1] += hs.normal[1]
				osNrmSum[2] += hs.normal[2]
			}
			if needWorldNormal {
				wsNrmSum[0] += hs.normal[0]
				wsNrmSum[1] += hs.normal[1]
				wsNrmSum[2] += hs.normal[2]
			}
			aoVal := 1.0
			if needBentNormal {
				var bentW [3]float64
				aoVal, bentW = traceHitAOAndBent(tr, activeBVH, hit.Pos, nh, tri.Fn, aoDist, aoEps, opts.AOSamples, x, y, si)
				aoVal *= hs.occl
				if needAO {
					aoSum += aoVal
				}
				bentSum[0] += scenecore3.Dot3(bentW, tt)
				bentSum[1] += scenecore3.Dot3(bentW, bt)
				bentSum[2] += scenecore3.Dot3(bentW, nrmW)
			} else if needAO {
				aoVal = traceHitAO(tr, activeBVH, hit.Pos, nh, tri.Fn, aoDist, aoEps, opts.AOSamples, x, y, si) * hs.occl
				aoSum += aoVal
			}
			if needLighting {
				dirDiff, shVis := evalBakeDirectLight(tr, bvh, &lightRig, hit.Pos, hs.normal, tri.Fn, aoEps)
				if needShadow {
					shadowSum += shVis
				}
				if needDiffuseLight {
					dl := evalBakeDiffuseLight(dirDiff, lightRig.ambientColor, aoVal)
					diffLightSum[0] += dl[0]
					diffLightSum[1] += dl[1]
					diffLightSum[2] += dl[2]
				}
				if needCombined {
					cb := evalBakeCombined(dirDiff, lightRig.ambientColor, hs.base, hs.emissive, aoVal, hs.metal)
					combinedSum[0] += cb[0]
					combinedSum[1] += cb[1]
					combinedSum[2] += cb[2]
				}
			}
			var interpCurv float64
			if needCurv || needCavity {
				interpCurv = w0*tri.curv[0] + hit.U*tri.curv[1] + hit.V*tri.curv[2]
			}
			if needCavity {
				cavitySum += traceHitCavity(tr, activeBVH, hit.Pos, nh, tri.Fn, interpCurv, cavityDist, aoEps, opts.AOSamples, x, y, si)
			}
			if needCurv {
				curvSum += scenesculpt.ClampF64(0.5+0.5*interpCurv, 0, 1)
			}
			if needThickness {
				thicknessSum += traceHitThickness(tr, activeBVH, hit.Pos, nh, tri.Fn, thicknessDist, aoEps, opts.AOSamples, x, y, si)
			}
			if needHeight {
				h := scenesculpt.ClampF64(0.5+0.5*(signedDist/heightRange), 0, 1)
				heightSum += h
			}
			if needPos {
				for k := range 3 {
					if bboxSize[k] > 1e-12 {
						posSum[k] += scenesculpt.ClampF64((hit.Pos[k]-bboxMin[k])/bboxSize[k], 0, 1)
					} else {
						posSum[k] += 0.5
					}
				}
			}
			if needMatID && !hasID {
				idColor = MaterialIDColor(tri.id)
				hasID = true
			}
			if needBaseColor {
				baseSum[0] += hs.base[0]
				baseSum[1] += hs.base[1]
				baseSum[2] += hs.base[2]
			}
			if needORM {
				roughSum += hs.rough
				metalSum += hs.metal
			}
			if needEmissive {
				emissiveSum[0] += hs.emissive[0]
				emissiveSum[1] += hs.emissive[1]
				emissiveSum[2] += hs.emissive[2]
			}
			if needOpacity {
				opacitySum += hs.alpha
			}
			sampleCount++
		}

		if sampleCount == 0 {
			return texelMissed
		}
		invS := 1.0 / float64(sampleCount)
		if needNormal {
			tn := scenesculpt.Unit3(tsNrmSum)
			if scenecore3.Dot3(tn, tn) < 1e-12 {
				tn = [3]float64{0, 0, 1}
			}
			normalBuf[3*o], normalBuf[3*o+1], normalBuf[3*o+2] = float32(tn[0]), float32(tn[1]), float32(tn[2])
		}
		if needObjNormal {
			on := scenesculpt.Unit3(osNrmSum)
			if scenecore3.Dot3(on, on) < 1e-12 {
				on = [3]float64{0, 0, 1}
			}
			objNormalBuf[3*o], objNormalBuf[3*o+1], objNormalBuf[3*o+2] = float32(on[0]), float32(on[1]), float32(on[2])
		}
		if needWorldNormal {
			wn := scenesculpt.Unit3(wsNrmSum)
			if scenecore3.Dot3(wn, wn) < 1e-12 {
				wn = [3]float64{0, 0, 1}
			}
			worldNormalBuf[3*o], worldNormalBuf[3*o+1], worldNormalBuf[3*o+2] = float32(wn[0]), float32(wn[1]), float32(wn[2])
		}
		if needBentNormal {
			bn := scenesculpt.Unit3(bentSum)
			if scenecore3.Dot3(bn, bn) < 1e-12 {
				bn = [3]float64{0, 0, 1}
			}
			bentNormalBuf[3*o], bentNormalBuf[3*o+1], bentNormalBuf[3*o+2] = float32(bn[0]), float32(bn[1]), float32(bn[2])
		}
		if opts.Maps.AO {
			a := float32(aoSum * invS)
			aoBuf[3*o], aoBuf[3*o+1], aoBuf[3*o+2] = a, a, a
		}
		if needCavity {
			cv := float32(cavitySum * invS)
			cavityBuf[3*o], cavityBuf[3*o+1], cavityBuf[3*o+2] = cv, cv, cv
		}
		if needCurv {
			c := float32(curvSum * invS)
			curvBuf[3*o], curvBuf[3*o+1], curvBuf[3*o+2] = c, c, c
		}
		if needThickness {
			th := float32(thicknessSum * invS)
			thicknessBuf[3*o], thicknessBuf[3*o+1], thicknessBuf[3*o+2] = th, th, th
		}
		if needHeight {
			h := float32(heightSum * invS)
			heightBuf[3*o], heightBuf[3*o+1], heightBuf[3*o+2] = h, h, h
		}
		if needPos {
			posBuf[3*o] = float32(posSum[0] * invS)
			posBuf[3*o+1] = float32(posSum[1] * invS)
			posBuf[3*o+2] = float32(posSum[2] * invS)
		}
		if needMatID && hasID {
			matIDBuf[3*o] = float32(idColor[0])
			matIDBuf[3*o+1] = float32(idColor[1])
			matIDBuf[3*o+2] = float32(idColor[2])
		}
		if needBaseColor {
			baseBuf[3*o] = float32(baseSum[0] * invS)
			baseBuf[3*o+1] = float32(baseSum[1] * invS)
			baseBuf[3*o+2] = float32(baseSum[2] * invS)
		}
		if needORM {
			aoVal := float32(aoSum * invS)
			ormBuf[3*o] = aoVal
			ormBuf[3*o+1] = float32(roughSum * invS)
			ormBuf[3*o+2] = float32(metalSum * invS)
		}
		if needEmissive {
			emissiveBuf[3*o] = float32(emissiveSum[0] * invS)
			emissiveBuf[3*o+1] = float32(emissiveSum[1] * invS)
			emissiveBuf[3*o+2] = float32(emissiveSum[2] * invS)
		}
		if needOpacity {
			a := float32(opacitySum * invS)
			opacityBuf[3*o], opacityBuf[3*o+1], opacityBuf[3*o+2] = a, a, a
		}
		if needCombined {
			combinedBuf[3*o] = float32(combinedSum[0] * invS)
			combinedBuf[3*o+1] = float32(combinedSum[1] * invS)
			combinedBuf[3*o+2] = float32(combinedSum[2] * invS)
		}
		if needDiffuseLight {
			diffLightBuf[3*o] = float32(diffLightSum[0] * invS)
			diffLightBuf[3*o+1] = float32(diffLightSum[1] * invS)
			diffLightBuf[3*o+2] = float32(diffLightSum[2] * invS)
		}
		if needShadow {
			sh := float32(shadowSum * invS)
			shadowBuf[3*o], shadowBuf[3*o+1], shadowBuf[3*o+2] = sh, sh, sh
		}
		return texelMissed
	}

	if j.gpu != nil {
		misses, hits, mats, err := j.gpu.bake(size, owner, bakeTexel, len(bvh.mats), rowMats != nil)
		if err != nil {
			return BakeMapsResult{}, err
		}
		rowMisses[0], rowHits[0] = misses, hits
		if rowMats != nil {
			rowMats[0] = mats
		}
	} else {
		scenesculpt.Parallel(size, func(y int) {
			tr := &bakeTracer{}
			var mats []bool
			if rowMats != nil {
				mats = rowMats[y]
			}
			for x := range size {
				if owner[y*size+x] == scenesculpt.AtlasUncovered {
					continue
				}
				if bakeTexel(x, y, tr, mats) {
					rowMisses[y]++
				} else {
					rowHits[y]++
				}
			}
		})
	}

	if rowMats != nil {
		var sampled []bakeMaterial
		for mi := range bvh.mats {
			for y := range rowMats {
				if rowMats[y][mi] {
					sampled = append(sampled, bvh.mats[mi])
					break
				}
			}
		}
		lowMat = bakeLowMaterial(sampled)
		set.mat = lowMat
	}

	// Compute deterministic statistics over covered texels before dilation alters buffers.
	covered := 0
	sumAO := 0.0
	for o, own := range owner {
		if own == scenesculpt.AtlasUncovered {
			continue
		}
		covered++
		if needORM {
			sumAO += float64(ormBuf[3*o])
		} else if opts.Maps.AO {
			sumAO += float64(aoBuf[3*o])
		}
	}
	totalMisses, totalHits := 0, 0
	for y := range size {
		totalMisses += rowMisses[y]
		totalHits += rowHits[y]
	}
	hitRate := 1.0
	if covered > 0 {
		hitRate = float64(totalHits) / float64(covered)
	}

	images := make(map[string]*image.NRGBA)
	var images16 map[string]*image.NRGBA64
	if want16 {
		images16 = make(map[string]*image.NRGBA64)
	}
	store := func(name string, img8 *image.NRGBA, img16 *image.NRGBA64) {
		images[name] = img8
		if want16 && img16 != nil {
			images16[name] = img16
		}
	}

	if marginType == BakeMarginAdjacent && margin > 0 {
		plan := PlanAdjacentMargin(size, lowMeshes, owner, tris, margin)
		for _, buf := range [][]float32{normalBuf, objNormalBuf, worldNormalBuf, bentNormalBuf, aoBuf, cavityBuf, curvBuf, thicknessBuf, heightBuf, posBuf, baseBuf, ormBuf, emissiveBuf, opacityBuf, combinedBuf, diffLightBuf, shadowBuf} {
			plan.Apply(buf, false)
		}
		plan.Apply(matIDBuf, true)
		owner = plan.owner
	}

	if needNormal {
		img, img16 := FinishNormalAtlasPair(size, normalBuf, owner, margin, want16)
		store("normal", img, img16)
		tex := &scenemodel.Texture{
			Name:    opts.Name + "_normal",
			Image:   img,
			Sampler: render3d.SamplerLinearClamp(),
			Mipmaps: true,
		}
		for _, lp := range lowParts {
			lp.part.Material.NormalTexture = tex
			sceneuvsets.UseFirst(&lp.part.Material, sceneuvsets.Normal)
			lp.part.Material.NormalScale = 1
		}
	}
	if needObjNormal {
		img, img16 := FinishNormalAtlasPair(size, objNormalBuf, owner, margin, want16)
		store("object-normal", img, img16)
	}
	if needWorldNormal {
		img, img16 := FinishNormalAtlasPair(size, worldNormalBuf, owner, margin, want16)
		store("world-normal", img, img16)
	}
	if needBentNormal {
		img, img16 := FinishNormalAtlasPair(size, bentNormalBuf, owner, margin, want16)
		store("bent-normal", img, img16)
	}
	if opts.Maps.AO {
		aoImg, aoImg16 := FinishLinearAtlasPair(size, aoBuf, owner, [3]float64{1, 1, 1}, margin, want16)
		store("ao", aoImg, aoImg16)
		if !needORM {
			aoTex := &scenemodel.Texture{
				Name:    opts.Name + "_ao",
				Image:   aoImg,
				Sampler: render3d.SamplerLinearClamp(),
				Mipmaps: true,
			}
			for _, lp := range lowParts {
				lp.part.Material.OcclusionTexture = aoTex
				sceneuvsets.UseFirst(&lp.part.Material, sceneuvsets.Occlusion)
				lp.part.Material.OcclusionStrength = float32(opts.AOStrength)
			}
		}
	}
	if needCavity {
		img, img16 := FinishLinearAtlasPair(size, cavityBuf, owner, [3]float64{1, 1, 1}, margin, want16)
		store("cavity", img, img16)
	}
	if needCurv {
		img, img16 := FinishLinearAtlasPair(size, curvBuf, owner, [3]float64{0.5, 0.5, 0.5}, margin, want16)
		store("curvature", img, img16)
	}
	if needThickness {
		img, img16 := FinishLinearAtlasPair(size, thicknessBuf, owner, [3]float64{1, 1, 1}, margin, want16)
		store("thickness", img, img16)
	}
	if needHeight {
		img, img16 := FinishLinearAtlasPair(size, heightBuf, owner, [3]float64{0.5, 0.5, 0.5}, margin, want16)
		store("height", img, img16)
	}
	if needPos {
		img, img16 := FinishLinearAtlasPair(size, posBuf, owner, [3]float64{0.5, 0.5, 0.5}, margin, want16)
		store("position", img, img16)
	}
	if needMatID {
		img, img16 := finishIDAtlasPair(size, matIDBuf, owner, margin, want16)
		store("material-id", img, img16)
	}
	var opacityImg *image.NRGBA
	var opacityImg16 *image.NRGBA64
	if needOpacity {
		opacityImg, opacityImg16 = FinishLinearAtlasPair(size, opacityBuf, owner, [3]float64{1, 1, 1}, margin, want16)
		store("opacity", opacityImg, opacityImg16)
	}
	if needBaseColor {
		baseImg, baseImg16 := FinishSRGBAtlasPair(size, baseBuf, owner, margin, want16)
		if opacityImg != nil {
			// glTF reads alpha from the base color map's alpha channel.
			for o := range size * size {
				baseImg.Pix[4*o+3] = opacityImg.Pix[4*o]
			}
			if want16 && baseImg16 != nil && opacityImg16 != nil {
				for o := range size * size {
					baseImg16.Pix[8*o+6] = opacityImg16.Pix[8*o]
					baseImg16.Pix[8*o+7] = opacityImg16.Pix[8*o+1]
				}
			}
		}
		store("basecolor", baseImg, baseImg16)
		baseTex := &scenemodel.Texture{
			Name:    opts.Name + "_baseColor",
			Image:   baseImg,
			Sampler: render3d.SamplerLinearClamp(),
			Mipmaps: true,
		}
		for _, lp := range lowParts {
			lp.part.Material.BaseColorTexture = baseTex
			sceneuvsets.UseFirst(&lp.part.Material, sceneuvsets.BaseColor)
			lp.part.Material.BaseColor = math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
			lp.part.VertexColors = nil
			lp.part.Mesh.Colors = nil
			if opacityImg != nil {
				lp.part.Material.AlphaMode = lowMat.alphaMode
				lp.part.Material.AlphaCutoff = float32(lowMat.alphaCutoff)
				lp.part.Material.AlphaHash = lowMat.alphaHash
			}
		}
	}
	if lowMat.doubleSided {
		for _, lp := range lowParts {
			lp.part.Material.DoubleSided = true
		}
	}
	if needORM {
		ormImg, ormImg16 := FinishLinearAtlasPair(size, ormBuf, owner, [3]float64{1, 0.55, 0}, margin, want16)
		store("orm", ormImg, ormImg16)
		ormTex := &scenemodel.Texture{
			Name:    opts.Name + "_orm",
			Image:   ormImg,
			Sampler: render3d.SamplerLinearClamp(),
			Mipmaps: true,
		}
		for _, lp := range lowParts {
			lp.part.Material.MetallicRoughnessTexture = ormTex
			sceneuvsets.UseFirst(&lp.part.Material, sceneuvsets.MetallicRoughness, sceneuvsets.Occlusion)
			lp.part.Material.RoughnessTexture = nil
			lp.part.Material.Roughness = 1
			lp.part.Material.Metallic = 1
			lp.part.Material.OcclusionTexture = ormTex
			lp.part.Material.OcclusionStrength = float32(opts.AOStrength)
		}
	}

	if needEmissive {
		emissiveImg, emissiveImg16, factor := FinishEmissiveAtlasPair(size, emissiveBuf, owner, margin, want16)
		store("emissive", emissiveImg, emissiveImg16)
		if factor > 0 {
			emTex := &scenemodel.Texture{
				Name:    opts.Name + "_emissive",
				Image:   emissiveImg,
				Sampler: render3d.SamplerLinearClamp(),
				Mipmaps: true,
			}
			for _, lp := range lowParts {
				lp.part.Material.EmissiveTexture = emTex
				sceneuvsets.UseFirst(&lp.part.Material, sceneuvsets.Emissive)
				lp.part.Material.Emissive = math3d.Vec3{X: factor, Y: factor, Z: factor}
			}
		}
	}
	if needCombined {
		img, img16 := FinishSRGBAtlasPair(size, combinedBuf, owner, margin, want16)
		store("combined", img, img16)
	}
	if needDiffuseLight {
		img, img16 := FinishLinearAtlasPair(size, diffLightBuf, owner, [3]float64{0.5, 0.5, 0.5}, margin, want16)
		store("diffuse-light", img, img16)
	}
	if needShadow {
		img, img16 := FinishLinearAtlasPair(size, shadowBuf, owner, [3]float64{1, 1, 1}, margin, want16)
		store("shadow", img, img16)
	}

	if bakeVColor != "" {
		var vcolBuf []float32
		switch bakeVColor {
		case "ao":
			vcolBuf = aoBuf
		case "curvature":
			vcolBuf = curvBuf
		case "thickness":
			vcolBuf = thicknessBuf
		case "combined":
			vcolBuf = combinedBuf
		}
		parts := make([]*scenemodel.Part, len(lowParts))
		for i, lp := range lowParts {
			parts[i] = lp.part
		}
		applyBakeToVertexColors(parts, size, vcolBuf)
	}

	res := BakeMapsResult{
		HighTriangles: len(bvh.Tris),
		LowTriangles:  lowTris,
		Size:          size,
		Maps:          opts.Maps.Names(),
		UVCoverage:    math.Round(float64(covered)/float64(size*size)*1e4) / 1e4,
		RayHitRate:    math.Round(hitRate*1e4) / 1e4,
		Misses:        totalMisses,
		Covered:       covered,
		CageOffset:    math.Round(cageOffset*1e6) / 1e6,
		MaxRayDist:    math.Round(maxRayDist*1e6) / 1e6,
		CustomCage:    cageData != nil,
		BakeToVColor:  bakeVColor,
		BevelRadius:   opts.BevelRadius,
		Margin:        margin,
		BitDepth:      bitDepth,
		Images:        images,
		Images16:      images16,
		Diagnostics:   diags,
	}
	if marginType != BakeMarginExtend {
		res.MarginType = marginType
	}
	if (opts.Maps.AO || opts.Maps.ORM) && covered > 0 {
		res.MeanAO = math.Round((sumAO/float64(covered))*1e4) / 1e4
	}
	return res, nil
}

// bakeLowMaterialInputs is what the low-poly material takes from all the high-poly materials together.
type bakeLowMaterialInputs struct {
	emissive    bool
	alphaMode   render3d.AlphaMode
	alphaCutoff float64
	alphaHash   bool
	doubleSided bool
}

// bakeLowMaterial merges the high-poly materials into the one alpha mode, emission and sidedness the low-poly material can have: blending if any material blends, else a cutout at the first cutout material's cutoff, alpha hashing if any material hashes, and double-sided if any is.
func bakeLowMaterial(mats []bakeMaterial) bakeLowMaterialInputs {
	var out bakeLowMaterialInputs
	cutoffSet := false
	for i := range mats {
		m := &mats[i]
		out.emissive = out.emissive || m.hasEmissive()
		out.alphaHash = out.alphaHash || m.alphaHash
		out.doubleSided = out.doubleSided || m.doubleSided
		switch m.alphaMode {
		case render3d.AlphaBlend:
			out.alphaMode = render3d.AlphaBlend
		case render3d.AlphaMask:
			if out.alphaMode == render3d.AlphaOpaque {
				out.alphaMode = render3d.AlphaMask
			}
			if !cutoffSet {
				out.alphaCutoff = m.alphaCutoff
				cutoffSet = true
			}
		}
	}
	if out.alphaMode == render3d.AlphaBlend {
		out.alphaHash = false
	}
	return out
}

// bakeMapMissing reports a high-poly input an explicit map set leaves out.
func bakeMapMissing(name, what string) diag.Diagnostic {
	return diag.Diagnostic{
		Severity: diag.Warning,
		Code:     diag.CodeBakeInputIgnored,
		Stage:    diag.StageBake,
		Message:  fmt.Sprintf("-maps has no %s map, so the baked maps leave out the %s", name, what),
		Fix:      fmt.Sprintf("add %s to -maps, or leave -maps at its default", name),
	}
}

// finishEmissiveAtlas encodes the linear emission in lin as an sRGB atlas and returns the emissive factor that restores it: a texture holds at most 1, so emission brighter than that is scaled into the texture and the factor carries the scale. The factor is 0 when nothing in the atlas gives off light.
func finishEmissiveAtlas(size int, lin []float32, owner []int32) (*image.NRGBA, float32) {
	var peak float32
	for o, own := range owner {
		if own == scenesculpt.AtlasUncovered {
			continue
		}
		peak = max(peak, lin[3*o], lin[3*o+1], lin[3*o+2])
	}
	factor := float32(1)
	if peak > 1 {
		factor = peak
		inv := 1 / peak
		for i := range lin {
			lin[i] *= inv
		}
	}
	img, _ := scenesculpt.FinishAtlas(size, lin, owner)
	if peak <= 0 {
		return img, 0
	}
	return img, factor
}

// restPoseMesh returns a copy of m with every vertex mapped by its rest matrix mats[i]: positions, normals by the inverse transpose, and tangents by the linear part with the handedness flipped where the matrix mirrors, as the renderer skins them.
func RestPoseMesh(m render3d.Mesh, mats []math3d.Mat4) render3d.Mesh {
	out := render3d.Mesh{UVs: m.UVs, Indices: m.Indices}
	out.Positions = make([]math3d.Vec3, len(m.Positions))
	for i, p := range m.Positions {
		out.Positions[i] = mats[i].TransformPoint(p)
	}
	if len(m.Normals) == len(m.Positions) {
		out.Normals = make([]math3d.Vec3, len(m.Normals))
		for i, n := range m.Normals {
			v := [3]float64{float64(n.X), float64(n.Y), float64(n.Z)}
			if nm, ok := scenecore1.WorldNormalMatrix(mats[i]); ok {
				v = scenecore1.MulMat3Vec(nm, v)
			}
			v = scenesculpt.Unit3(v)
			out.Normals[i] = math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
		}
	}
	if len(m.Tangents) == len(m.Positions) {
		out.Tangents = make([]math3d.Vec4, len(m.Tangents))
		for i, t := range m.Tangents {
			v := MulLinearMat4Vec(mats[i], [3]float64{float64(t.X), float64(t.Y), float64(t.Z)})
			w := t.W
			if Mat4LinearDet(mats[i]) < 0 {
				w = -w
			}
			out.Tangents[i] = math3d.Vec4{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2]), W: w}
		}
	}
	return out
}

// finishNormalAtlas dilates lin (3-component unit vectors in [-1, 1]) by 4 texels and encodes to NRGBA with neutral (128, 128, 255) fill.
func finishNormalAtlas(size int, lin []float32, owner []int32) *image.NRGBA {
	cov := scenesculpt.DilateAtlas(size, lin, owner)
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	enc := func(v float32) uint8 { return uint8(math.Round(scenesculpt.ClampF64(float64(v)*0.5+0.5, 0, 1) * 255)) }
	for o := range cov {
		p := img.Pix[4*o : 4*o+4 : 4*o+4]
		if cov[o] {
			p[0], p[1], p[2] = enc(lin[3*o]), enc(lin[3*o+1]), enc(lin[3*o+2])
		} else {
			p[0], p[1], p[2] = 128, 128, 255
		}
		p[3] = 255
	}
	return img
}

// bakeAAOffsets returns deterministic sub-texel offsets in [0, 1]^2 for AA levels 1, 2, or 4.
func bakeAAOffsets(aa int) [][2]float64 {
	switch aa {
	case 2:
		return [][2]float64{{0.25, 0.75}, {0.75, 0.25}}
	case 4:
		// 2x2 rotated grid supersampling (RGSS).
		return [][2]float64{{0.375, 0.125}, {0.875, 0.375}, {0.125, 0.625}, {0.625, 0.875}}
	default:
		return [][2]float64{{0.5, 0.5}}
	}
}

// atlasBaryClamped returns barycentric coordinates of (cx, cy) in triangle (px, py), clamped to the triangle
// so AA subsamples near UV chart edges stay cleanly on the owning triangle.
func AtlasBaryClamped(px, py [3]float64, area, cx, cy float64) [3]float64 {
	w0 := ((px[1]-cx)*(py[2]-cy) - (py[1]-cy)*(px[2]-cx)) / area
	w1 := ((px[2]-cx)*(py[0]-cy) - (py[2]-cy)*(px[0]-cx)) / area
	w2 := 1.0 - w0 - w1
	if w0 >= 0 && w1 >= 0 && w2 >= 0 {
		return [3]float64{w0, w1, w2}
	}
	w0 = max(w0, 0)
	w1 = max(w1, 0)
	w2 = max(w2, 0)
	s := w0 + w1 + w2
	if s > 1e-12 {
		return [3]float64{w0 / s, w1 / s, w2 / s}
	}
	return [3]float64{1.0 / 3.0, 1.0 / 3.0, 1.0 / 3.0}
}

// TraceHitAO traces deterministic cosine-weighted hemisphere rays against bvh from hitPos along normal nh.
func TraceHitAO(bvh *BakeBVH, hitPos, nh, geomN [3]float64, aoDist, eps float64, samples, x, y, sub int) float64 {
	return traceHitAO(&bakeTracer{}, bvh, hitPos, nh, geomN, aoDist, eps, samples, x, y, sub)
}

// traceHitAO is TraceHitAO with its rays answered by tr.
func traceHitAO(tr *bakeTracer, bvh *BakeBVH, hitPos, nh, geomN [3]float64, aoDist, eps float64, samples, x, y, sub int) float64 {
	if samples <= 0 {
		return 1.0
	}
	// Offset origin slightly along the geometric normal to prevent self-intersection on curved/faceted meshes.
	orig := [3]float64{
		hitPos[0] + eps*geomN[0],
		hitPos[1] + eps*geomN[1],
		hitPos[2] + eps*geomN[2],
	}
	rays := tr.rays(samples)
	fillHemisphereRays(rays, orig, nh, geomN, hashTexelAngle(x, y, sub), eps, aoDist, true)
	tr.trace(bvh, rays)
	invN := 1.0 / float64(samples)
	occluded := 0
	for i := range rays {
		if rays[i].ok {
			occluded++
		}
	}
	return scenesculpt.ClampF64(1.0-float64(occluded)*invN, 0, 1)
}

func radicalInverseBase2(bits uint32) float64 {
	bits = (bits << 16) | (bits >> 16)
	bits = ((bits & 0x55555555) << 1) | ((bits & 0xAAAAAAAA) >> 1)
	bits = ((bits & 0x33333333) << 2) | ((bits & 0xCCCCCCCC) >> 2)
	bits = ((bits & 0x0F0F0F0F) << 4) | ((bits & 0xF0F0F0F0) >> 4)
	bits = ((bits & 0x00FF00FF) << 8) | ((bits & 0xFF00FF00) >> 8)
	return float64(bits) * 2.3283064365386963e-10 // / 2^32
}

// hashTexelAngle returns a deterministic Cranley-Patterson rotation angle in [0, 2*pi) for texel (x, y, sub).
func hashTexelAngle(x, y, sub int) float64 {
	h := uint32(x)*0x27d4eb2d ^ uint32(y)*0x165667b1 ^ uint32(sub)*0x9e3779b9
	h ^= h >> 15
	h *= 0x85ebca6b
	h ^= h >> 13
	h *= 0xc2b2ae35
	h ^= h >> 16
	return float64(h) * (2.0 * math.Pi / 4294967296.0)
}

func EnsureFlatNormals(m *render3d.Mesh) {
	n := len(m.Positions)
	m.Normals = make([]math3d.Vec3, n)
	indexed := len(m.Indices) >= 3
	nTris := n / 3
	if indexed {
		nTris = len(m.Indices) / 3
	}
	for t := range nTris {
		var i0, i1, i2 int
		if indexed {
			i0, i1, i2 = int(m.Indices[3*t]), int(m.Indices[3*t+1]), int(m.Indices[3*t+2])
		} else {
			i0, i1, i2 = 3*t, 3*t+1, 3*t+2
		}
		if i0 >= n || i1 >= n || i2 >= n {
			continue
		}
		fn := m.Positions[i1].Sub(m.Positions[i0]).Cross(m.Positions[i2].Sub(m.Positions[i0]))
		if fn.LenSq() > 1e-12 {
			fn = fn.Norm()
		} else {
			fn = math3d.Vec3{Y: 1}
		}
		m.Normals[i0] = m.Normals[i0].Add(fn)
		m.Normals[i1] = m.Normals[i1].Add(fn)
		m.Normals[i2] = m.Normals[i2].Add(fn)
	}
	for i := range m.Normals {
		if m.Normals[i].LenSq() > 1e-12 {
			m.Normals[i] = m.Normals[i].Norm()
		} else {
			m.Normals[i] = math3d.Vec3{Y: 1}
		}
	}
}
