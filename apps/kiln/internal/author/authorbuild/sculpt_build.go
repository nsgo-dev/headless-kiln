package authorbuild

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/fnv"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenefactory"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepreflight"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenestable"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenesubway"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetemple"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetoyshop"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevetclinic"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewrinkle"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/glassdepth"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneclinic"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneeyes"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenefloristry"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// SculptOptions are the build settings of kiln sculpt's flags, which an assembly's sculpt part sets with build:, so the CLI and the library build a sculpt the same way.
type SculptOptions struct {
	Resolution    int
	Smooth        int
	Decimate      float64
	TargetTris    int
	UnwrapUV      bool
	Center        bool
	Ground        bool
	NormalizeSize float64
	// ColorTexture, NormalMap, AOMap and ORMMap are auto, off or a texture size, as their flags take them.
	ColorTexture string
	NormalMap    string
	AOMap        string
	ORMMap       string
	AORadius     float64
	// AOStrength is -1 for the file's aoStrength or 1.
	AOStrength   float64
	Pose         string
	PreviewShape string
	// Format is the output's format: .glb, .fbx, Collada and USD keep the sculpt's materials, baked base colour and normal maps and morph targets, and .glb and USD its baked occlusion and ORM maps.
	Format string
	// UVAtlas is the texture size the UV charts are packed for when UnwrapUV is set and no map bakes; 0 leaves it to the unwrapper.
	UVAtlas int
	// Vars replace the file's params and seed: kiln sculpt's -param and -seed, or an assembly part's params and the assembly's seed.
	Vars scenecore3.Vars
	// Name names the mesh of a file that sets no name.
	Name string
	// Draft samples every surface on half its grid, or on as much of it as its thinnest part needs: a build to look at, whose detail the baked maps still carry. Its diagnostics leave out those that only the full grid or maps of their full size can answer.
	Draft bool
	// Device is where the field is meshed, as kiln sculpt's -device takes it: cpu (or empty), bit-exact per GOARCH; gpu, sampling the field and placing the vertices with compute shaders on the hardware GPU (sceneclothedit2.SculptGPU); or auto, the GPU when there is one.
	Device string
	// Kept, when not nil, is where a build leaves its surfaces and what its bake measured on them ("surfaces", "texels" with the size of its maps, and "fur" with the number of a coat) to the next one, which takes them up when only colours, materials or paints differ and comes out the same as without.
	Kept func(kind string) scenesculpt.SculptKept
}

// DefaultSculptOptions are kiln sculpt's flag defaults.
func DefaultSculptOptions() SculptOptions {
	return SculptOptions{Smooth: 2, ColorTexture: "auto", NormalMap: "auto", AOMap: "auto", ORMMap: "auto", AOStrength: -1, Format: "glb"}
}

// AssemblySculptOptions are the kiln sculpt settings a sculpt part builds with: kiln sculpt's defaults, then the part's material, bakePBR and texSize, then its build.
func AssemblySculptOptions(part sceneassembly.AssemblyPart) SculptOptions {
	o := DefaultSculptOptions()
	texSize := part.TexSize
	if texSize == 0 {
		texSize = 512
	}
	if part.Material != "" {
		// The procedural material replaces the sculpt's own, so only its UVs are needed.
		o.ColorTexture, o.NormalMap, o.AOMap, o.ORMMap = "off", "off", "off", "off"
		o.UnwrapUV, o.UVAtlas = true, texSize
	}
	if part.BakePBR {
		size := strconv.Itoa(texSize)
		o.ColorTexture, o.NormalMap, o.AOMap, o.ORMMap = size, size, size, size
	}
	if bd := part.Build; bd != nil {
		o.Resolution, o.Decimate, o.TargetTris, o.AORadius, o.Pose = bd.Resolution, bd.Decimate, bd.TargetTris, bd.AORadius, bd.Pose
		if bd.Smooth != nil {
			o.Smooth = *bd.Smooth
		}
		if bd.AOStrength != nil {
			o.AOStrength = *bd.AOStrength
		}
		for _, m := range []struct {
			dst *string
			v   string
		}{{&o.ColorTexture, bd.ColorTexture}, {&o.NormalMap, bd.NormalMap}, {&o.AOMap, bd.AOMap}, {&o.ORMMap, bd.ORMMap}} {
			if m.v != "" {
				*m.dst = m.v
			}
		}
	}
	return o
}

// SculptBuild is a sculpt file built as kiln sculpt writes it: extracted, decimated, unwrapped, painted, baked, skinned and morphed.
type SculptBuild struct {
	Name    string
	Scene   *sceneclothedit1.Scene
	Field   *sceneclothedit2.SculptField
	Process scenemesh.MeshProcessReport
	Paint   scenesculpt.SculptPaint
	Morphs  *scenestable.SculptMorphs
	Own     *scenewrinkle.SculptOwnership
	// ShapeIdx is the index of PreviewShape among the file's shapes, or -1.
	ShapeIdx int
}

// SculptReport is what BuildSculpt records of a build for kiln sculpt's report; kiln sculpt -json documents each field.
type SculptReport struct {
	Diagnostics      []diag.Diagnostic
	Params           map[string]float64
	Seed             int64
	Pose             string
	Snaps            []scenesculpt.SculptSnapUse
	Frames           []scenesculpt.SculptFrameInfo
	Shells           []scenesculpt.SculptShellInfo
	MainSurface      *scenesculpt.SculptSurfaceInfo
	FeatureVertices  int
	Resolution       int
	Voxel            float64
	Materials        []scenesculpt.SculptMaterialUse
	Paints           []scenesculpt.SculptPaintUse
	VertexColors     bool
	ColorTexture     *scenesculpt.SculptColorTexture
	NormalMap        *scenesculpt.SculptNormalMap
	AOMap            *scenesculpt.SculptAOMap
	ORMMap           *scenesculpt.SculptORMMap
	LightMap         *scenesculpt.SculptLightMap
	BakedTexels      *scenesculpt.SculptBakeTexels
	Bones            []scenesculpt.SculptBoneInfo
	MaxInfluences    int
	Shapes           []scenesculpt.SculptShapeInfo
	Owners           []scenesculpt.SculptOwnerUse
	SampledTriangles int
	Triangles        int
	Vertices         int
	UVCharts         int
	Fur              []SculptFurInfo
	// Device is where the field was meshed.
	Device rendercore.DeviceInfo
}

// textureSizes validates the texture-size settings and returns them in texels (0 for auto and off) with the explicit size they share.
func (o SculptOptions) textureSizes() (sizes [4]int, explicit int, err error) {
	specs := [4]struct{ name, v string }{{"-color-texture", o.ColorTexture}, {"-normal-map", o.NormalMap}, {"-ao-map", o.AOMap}, {"-orm-map", o.ORMMap}}
	explicitName := ""
	for i, spec := range specs {
		if sizes[i], err = ParseTextureSize(spec.name, spec.v); err != nil {
			return sizes, 0, err
		}
		if sizes[i] == 0 {
			continue
		}
		if explicit > 0 && sizes[i] != explicit {
			return sizes, 0, authorcore.UsageErrf("%s %d and %s %d must be the same size: the baked textures share one UV atlas", explicitName, explicit, spec.name, sizes[i])
		}
		explicitName, explicit = spec.name, sizes[i]
	}
	for i, spec := range specs {
		if sizes[i] == 0 {
			continue
		}
		if i < 2 && !sculptKeepsNormalMaps(o.Format) {
			return sizes, 0, authorcore.UsageErrf("%s %s needs a .glb, .fbx, .dae or USD output; an .%s keeps no baked maps", spec.name, spec.v, o.Format)
		}
		if i >= 2 && !sceneexportmesh.FormatKeepsORMMaps(o.Format) {
			return sizes, 0, authorcore.UsageErrf("%s %s needs a .glb or USD output; an .%s keeps no occlusion or metallic-roughness map", spec.name, spec.v, o.Format)
		}
	}
	return sizes, explicit, nil
}

// sculptKeepsNormalMaps reports whether a sculpt written as format keeps baked base colour and normal maps: one that keeps them and splits the sculpt into one part per material, which an .obj, kept welded by index, does not.
func sculptKeepsNormalMaps(format string) bool {
	return sceneexportmesh.FormatKeepsNormalMaps(format) && format != "obj"
}

// Validate checks the settings as kiln sculpt checks its flags.
func (o SculptOptions) Validate() error {
	if o.Resolution != 0 && (o.Resolution < scenesculpt.SculptMinResolution || o.Resolution > scenesculpt.SculptMaxResolution) {
		return authorcore.UsageErrf("-resolution must be between %d and %d, got %d", scenesculpt.SculptMinResolution, scenesculpt.SculptMaxResolution, o.Resolution)
	}
	if o.Smooth < 0 || o.Smooth > 50 {
		return authorcore.UsageErrf("-smooth must be between 0 and 50, got %d", o.Smooth)
	}
	if o.Decimate != 0 && o.TargetTris != 0 {
		return authorcore.UsageErrf("-decimate and -target-tris cannot be used together")
	}
	if o.Decimate != 0 && (math.IsNaN(o.Decimate) || math.IsInf(o.Decimate, 0) || o.Decimate <= 0 || o.Decimate >= 1) {
		return authorcore.UsageErrf("-decimate must be in (0, 1), got %v", o.Decimate)
	}
	if o.TargetTris < 0 {
		return authorcore.UsageErrf("-target-tris must be non-negative, got %d", o.TargetTris)
	}
	if math.IsNaN(o.NormalizeSize) || math.IsInf(o.NormalizeSize, 0) || o.NormalizeSize < 0 {
		return authorcore.UsageErrf("-normalize-size must be non-negative, got %v", o.NormalizeSize)
	}
	if math.IsNaN(o.AORadius) || math.IsInf(o.AORadius, 0) || o.AORadius < 0 {
		return authorcore.UsageErrf("-ao-radius must be non-negative, got %v", o.AORadius)
	}
	if o.AOStrength != -1 && (math.IsNaN(o.AOStrength) || math.IsInf(o.AOStrength, 0) || o.AOStrength < 0 || o.AOStrength > 1) {
		return authorcore.UsageErrf("-ao-strength must be between 0 and 1 (or -1 for default), got %v", o.AOStrength)
	}
	if o.Device != "" {
		if _, err := rendercore.ParseDevice(o.Device); err != nil {
			return authorcore.UsageErrf("-device must be cpu, gpu or auto, got %q", o.Device)
		}
	}
	return nil
}

// BuildSculpt builds the sculpt file inPath, whose contents are raw, with o as kiln sculpt writes it, recording what kiln sculpt reports in doc: extracted, smoothed and decimated to the file's triangles, unwrapped, painted, baked, with its materials merged, skinned and morphed. It returns nil without an error when doc holds an error diagnostic; a setting kiln sculpt's flags refuse is a *UsageError.
func BuildSculpt(ctx context.Context, inPath string, raw []byte, o SculptOptions, doc *SculptReport) (*SculptBuild, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := o.Validate(); err != nil {
		return nil, err
	}
	texSizes, explicitSize, err := o.textureSizes()
	if err != nil {
		return nil, err
	}
	colorTexSize, normalMapSize, aoMapSize, ormMapSize := texSizes[0], texSizes[1], texSizes[2], texSizes[3]
	format := o.Format

	parsed, diags := sceneparams.ParseSculptVars(inPath, raw, o.Vars)
	if len(diags) > 0 {
		doc.Diagnostics = diags
		return nil, nil
	}
	doc.Params, doc.Seed = parsed.Params, parsed.Seed
	sdoc := *parsed
	if sdoc.Name == "" {
		sdoc.Name = o.Name
	}
	b := &SculptBuild{Name: sdoc.Name, ShapeIdx: -1}

	sdoc.Pose = o.Pose
	doc.Pose = o.Pose
	field, err := sceneclothedit2.CompileSculptCtx(ctx, &sdoc, o.Resolution)
	if err != nil {
		if isCanceled(err) {
			return nil, err
		}
		doc.Diagnostics = sceneclothedit2.SculptErrorDiagnostics(ctx, inPath, raw, &sdoc, o.Resolution, err)
		return nil, nil
	}
	b.Field = field
	wearNamedFur(field, sdoc.Triangles)
	hw, info, err := rendercore.OpenComputeDevice(o.Device)
	if err != nil {
		return nil, err
	}
	if hw != nil {
		defer hw.Close()
		if s, serr := sceneclothedit2.NewSculptGPU(hw); serr != nil {
			if o.Device == rendercore.DeviceGPU {
				return nil, fmt.Errorf("%w: %v", rendercore.ErrNoHardwareGPU, serr)
			}
			info = rendercore.CPUDeviceInfo(o.Device, serr.Error())
		} else {
			// The build's field outlives the device, so it goes back to the CPU before the device closes.
			defer s.Close()
			field.SetGPU(s)
			defer field.SetGPU(nil)
		}
	}
	doc.Device = info
	shapes, err := scenestable.CompileSculptShapes(&sdoc, o.Resolution, field)
	if err != nil {
		if isCanceled(err) {
			return nil, err
		}
		doc.Diagnostics = []diag.Diagnostic{scenesculpt.SculptDiagnostic(inPath, raw, err)}
		return nil, nil
	}
	if o.PreviewShape != "" {
		var names []string
		for i, s := range shapes {
			names = append(names, s.Name)
			if s.Name == o.PreviewShape {
				b.ShapeIdx = i
			}
		}
		if b.ShapeIdx < 0 {
			if len(names) == 0 {
				return nil, authorcore.UsageErrf("-preview-shape %q: %s declares no shapes", o.PreviewShape, inPath)
			}
			return nil, authorcore.UsageErrf("-preview-shape %q: %s has no such shape; its shapes are %s", o.PreviewShape, inPath, strings.Join(names, ", "))
		}
	}
	doc.Snaps = field.Snaps()
	doc.Frames = field.Frames()
	thin, err := sceneclothedit2.SculptThinDiagnosticsCtx(ctx, inPath, raw, field)
	if err != nil {
		return nil, err
	}
	doc.Diagnostics = append(doc.Diagnostics, thin...)
	doc.Diagnostics = append(doc.Diagnostics, sceneclothedit2.SculptColorBlendDiagnostics(inPath, raw, field)...)
	doc.Diagnostics = append(doc.Diagnostics, sceneclothedit2.SculptGroupDiagnostics(inPath, raw, field)...)
	doc.Diagnostics = append(doc.Diagnostics, sceneclothedit2.SculptNoteDiagnostics(inPath, raw, field)...)
	doc.Diagnostics = append(doc.Diagnostics, sceneclothedit2.SculptRoundDiagnostics(inPath, raw, field)...)
	doc.Diagnostics = append(doc.Diagnostics, scenevetclinic.SculptDetailDiagnostics(inPath, raw, field)...)
	doc.Diagnostics = append(doc.Diagnostics, formspec.AngleUnits(inPath, raw, "sculpt")...)
	if o.Draft {
		field.Coarsen()
	}
	// The file's triangles budget applies unless a setting sets the decimation.
	decimate, targetTris := o.Decimate, o.TargetTris
	if targetTris == 0 && decimate == 0 {
		targetTris = sdoc.Triangles
	}
	eyes := field.Eyes()
	// The painted eyes take up to an eighth of the budget to close with, and do with longer edges where that is too little.
	coarse := 1.0
	if want := sceneeyes.FoldTriangles * eyes.Painted(); !o.Draft && targetTris > 0 && want > 0 {
		got := min(want, targetTris/8)
		targetTris -= got
		coarse = math.Sqrt(float64(want) / float64(max(got, 1)))
	}
	surf, err := extractSculpt(ctx, &sdoc, field, o, info, decimate, targetTris)
	if err != nil {
		if isCanceled(err) {
			return nil, err
		}
		doc.Diagnostics = append(doc.Diagnostics, scenesculpt.SculptDiagnostic(inPath, raw, err))
		return nil, nil
	}
	if field.HasShells() {
		doc.Shells = surf.Shells
		doc.MainSurface = surf.Main
		doc.Diagnostics = append(doc.Diagnostics, sceneclothedit2.LoweredDiagnostics(inPath, raw, field)...)
		doc.Diagnostics = append(doc.Diagnostics, scenesculpt.SculptShellDiagnostics(inPath, raw, surf.Shells)...)
	}
	doc.Diagnostics = append(doc.Diagnostics, scenefloristry.StrayDiagnostics(inPath, raw, field, surf.Strays)...)
	extraction := surf.Extraction
	if !o.Draft {
		// A painted eye closes with the face under it, which needs triangles enough to fold.
		if added := sceneeyes.Refine(&surf.Mesh, &surf.Tags, func(tag int32, p [3]float64) (float64, bool) {
			edge, ok := eyes.FoldEdge(tag, p)
			return coarse * edge, ok
		}); added > 0 && surf.name != "" {
			// What is measured on the surfaces is kept under their name.
			h := fnv.New64a()
			_ = binary.Write(h, binary.LittleEndian, surf.Mesh.Positions[len(surf.Mesh.Positions)-added:])
			surf.name += fmt.Sprintf(" eyes %x", h.Sum64())
		}
	}
	b.Scene = surf.scene(sdoc.Name, field)
	sc := b.Scene
	doc.FeatureVertices = extraction.FeatureVertices
	doc.Diagnostics = append(doc.Diagnostics, scenefactory.SculptSharpDiagnostics(inPath, raw, field, extraction)...)
	doc.Resolution = field.Resolution()
	// Six significant digits, so a sub-millimetre sculpt's voxel keeps its precision instead of rounding to 0.
	doc.Voxel, _ = strconv.ParseFloat(strconv.FormatFloat(field.Voxel(), 'g', 6, 64), 64)

	// Decide which PBR maps bake onto the shared UV atlas.
	keepsORM := sceneexportmesh.FormatKeepsORMMaps(format)
	// A material's surface lives in the maps, so it bakes all of them that are not off.
	looks := field.HasLooks()
	// A sculpt with a gradient or a glow carries all its paints change in maps, so their edges cut across triangles instead of following them, and the parts they would split draw as one.
	ramps := field.HasGradients() && sculptKeepsNormalMaps(format) && o.ColorTexture != "off"
	bakeLight := ramps && field.HasLight()
	bakeORM := keepsORM && (ormMapSize > 0 || (o.ORMMap == "auto" && (field.HasORMSettings() || looks || ramps && field.GlossVaries())))
	bakeAO := keepsORM && (aoMapSize > 0 || (o.AOMap == "auto" && (field.HasAOSettings() || bakeORM)))
	aoDarkenColors := (bakeAO || bakeORM) && field.HasAODarken() && o.ColorTexture != "off"

	// The colours are baked only when they differ (or when aoDarken modulates them); auto bakes them for aoDarken and surfaces, and below for a fine paint, since NSGo Game draws vertex colours on every part, skinned ones included.
	bakeColors := false
	switch {
	case o.ColorTexture == "auto" && (aoDarkenColors || ramps || looks && sculptKeepsNormalMaps(format)):
		bakeColors = true
	case colorTexSize > 0 && (field.ColorsVary() || aoDarkenColors || looks):
		bakeColors = true
	case colorTexSize > 0:
		doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
			Severity: diag.Info,
			Code:     diag.CodeSculptColorTextureSkipped,
			Stage:    diag.StageExport,
			File:     inPath,
			Object:   sdoc.Name,
			Message:  fmt.Sprintf("%s: every primitive has the same colour, so -color-texture %d baked no texture; the material's base colour carries it, and the UVs were still unwrapped", sdoc.Name, colorTexSize),
		})
	}
	// The normal map bakes with an explicit size, or by default when a detail layer exists only for it.
	bakeNormals := sculptKeepsNormalMaps(format) && (normalMapSize > 0 || (o.NormalMap == "auto" && (field.HasNormalLayers() || looks)))
	if bakeNormals {
		scenevetclinic.SculptDetailBaked(doc.Diagnostics)
	}

	// A paint finer than the triangles that ship would smear across them or fall between them, so auto bakes the colours when there is one.
	fineWidth, paintDensity, bakePaint := 0.0, 0.0, false
	if sculptKeepsNormalMaps(format) && o.ColorTexture != "off" {
		if width := field.PaintWidth(); width > 0 {
			fineWidth, paintDensity = paintEdges*surf.Edge, paintTexels/width
			if ramps {
				paintDensity = sharpPaintTexels / width
				fineWidth *= 2
			}
			if !bakeColors && o.ColorTexture == "auto" && width < fineWidth {
				bakeColors = true
				// Nobody asked for a texture then, so a mesh of too many charts to hold keeps its vertex colours.
				bakePaint = explicitSize == 0 && !o.UnwrapUV && !bakeNormals && !bakeAO && !bakeORM
			}
			if (bakeNormals || bakeAO || bakeORM) && !ramps {
				// Those maps cost far more per texel, and their size is theirs to choose.
				paintDensity = 0
			}
		}
	}

	// bakeSize is the smallest texture the charts are packed for and bakeMax the largest: auto grows until the charts fit, and bakeSpill the largest an explicit size gives way to where they do not.
	bakeSize, bakeMax, bakeSpill := 0, 0, 0
	// minDensity is the texels per sculpt metre auto asks of the atlas, so the finest normal layer keeps two texels across its finest octave, or the narrowest stripe its edges, when 2048 allows.
	minDensity := 0.0
	switch {
	case !bakeColors && !bakeNormals && !bakeAO && !bakeORM && !bakeLight:
		if o.UnwrapUV && o.UVAtlas > 0 {
			bakeSize, bakeMax = o.UVAtlas, max(o.UVAtlas, 2048)
		}
	case o.Draft && explicitSize == draftAtlas:
		bakeSize, bakeMax, bakeSpill = explicitSize, 2*explicitSize, scenecore3.MaxTextureSize
		across := float64(field.Bounds().Size().Len())
		minDensity = draftTexels / across
		if !field.OnGPU() {
			// A stripe of colour whose edges the smaller maps would fray keeps the larger ones, for it reads as a fault of the model.
			least := draftTexelsCPU / across
			if width := field.StripeWidth(); width > 0 {
				least = max(least, stripeTexels/width)
			}
			minDensity = min(minDensity, least)
		}
	case explicitSize > 0:
		bakeSize, bakeMax, bakeSpill = explicitSize, explicitSize, scenecore3.MaxTextureSize
	case bakeNormals:
		bakeSize, bakeMax = 1024, 2048
		minDensity = max(field.NormalLayerDensity(), field.LookDensity())
	case field.HasPanelShade():
		bakeSize, bakeMax = 1024, 2048
	default:
		bakeSize, bakeMax = 512, 2048
		// Whether the charts fit says nothing of what the maps must show: a mesh of fewer, larger charts would get the smaller texture, and its stripes would blur.
		if width := field.StripeWidth(); width > 0 {
			minDensity = stripeTexels / width
		}
	}

	// The triangles those paints colour get more texels than the rest of the surface, so a face is sharp without a texture that is large for all of it.
	var fine func(m *render3d.Mesh, transform math3d.Mat4) []bool
	if bakeColors && fineWidth > 0 {
		fine = func(m *render3d.Mesh, transform math3d.Mat4) []bool {
			inv, ok := transform.Inverse()
			if !ok {
				return nil
			}
			return field.PaintedTriangles(m, inv, fineWidth)
		}
	}

	rep, err := scenemeshops.ApplyMeshModifiersCtx(ctx, sc.Built, scenemesh.MeshProcessOptions{
		// The baked texture needs UVs, unwrapped here, before PaintSculpt splits the part by material, so every part indexes one atlas, packed to fill the texture so every chart keeps its own texels. The triangles budget has decimated the mesh by now, so the charts are cut on the triangles that ship.
		UnwrapUV:                o.UnwrapUV || explicitSize > 0 || bakeSize > 0,
		UnwrapAtlasSize:         bakeSize,
		UnwrapAtlasMax:          bakeMax,
		UnwrapAtlasSpill:        bakeSpill,
		UnwrapAtlasGap:          field.AtlasGap(),
		UnwrapMinTexelsPerUnit:  minDensity,
		UnwrapOptional:          bakePaint,
		UnwrapFine:              fine,
		UnwrapFineTexelsPerUnit: paintDensity,
		Center:                  o.Center,
		Ground:                  o.Ground,
		NormalizeSize:           float32(o.NormalizeSize),
	})
	if ae, ok := errors.AsType[*scenemesh.AtlasTooSmallError](err); ok {
		doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
			Severity: diag.Error,
			Code:     diag.CodeSculptColorTextureSize,
			Stage:    diag.StageExport,
			File:     inPath,
			Object:   sdoc.Name,
			Message:  fmt.Sprintf("%s: the sculpt's %d UV charts do not fit a %d-texel texture with room between them, so their baked maps would bleed into each other", sdoc.Name, ae.Charts, ae.Size),
			Fix:      "use a larger -color-texture, -normal-map, -ao-map or -orm-map, or -decimate or -target-tris to cut the number of charts",
		})
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if explicitSize > 0 && rep.UVAtlasSize > explicitSize {
		doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
			Severity: diag.Warning,
			Code:     diag.CodeSculptColorTextureSize,
			Stage:    diag.StageExport,
			File:     inPath,
			Object:   sdoc.Name,
			Message:  fmt.Sprintf("%s: the sculpt's %d UV charts do not fit the %d-texel texture asked for with room between them, so its maps are %d texels", sdoc.Name, rep.UVCharts, explicitSize, rep.UVAtlasSize),
			Fix:      fmt.Sprintf("nothing to do, or cut the number of charts with -decimate or -target-tris, which lets them fit %d again", explicitSize),
		})
	}
	if bakePaint && rep.UVAtlasSize == 0 {
		bakeColors = false
	}
	b.Process = rep
	// Colours and materials are evaluated on the final vertices, after the modifiers that move and re-create them. Formats that keep several materials split the mesh into one part per material, as .glb does; .obj, kept for printing and other tools that need a mesh watertight by index, stays one welded mesh like the formats that keep no materials.
	paint, err := sceneclinic.PaintSculptCtx(ctx, sc, field, rep.Transform, sceneexportmesh.FormatKeepsMaterials(format) && format != "obj")
	if err != nil {
		return nil, err
	}
	paint.Textured = bakeColors
	b.Paint = paint
	doc.Materials = paint.Materials
	doc.Paints = paint.Paints
	doc.Diagnostics = append(doc.Diagnostics, scenesculpt.SculptPaintDiagnostics(inPath, raw, paint)...)
	doc.VertexColors = paint.VertexColors
	// One bake makes every map it can, since each texel's place on the detailed surface and its blend of the materials serve them all.
	// The colours of a sculpt with gradients bake on their own where nothing darkens them, which smooths every edge in them.
	modulateBase := bakeColors && (bakeAO || bakeORM || looks) && (!ramps || looks || aoDarkenColors)
	if bakeColors && !modulateBase {
		ct, err := scenetoyshop.BakeSculptColorsCtx(ctx, sc, field, rep.Transform, rep.UVAtlasSize)
		if err != nil {
			return nil, err
		}
		doc.ColorTexture = &ct
		doc.VertexColors = false
	}
	if bakeLight {
		lm, err := scenetoyshop.BakeSculptLightCtx(ctx, sc, field, rep.Transform, rep.UVAtlasSize)
		if err != nil {
			return nil, err
		}
		doc.LightMap = &lm
	}
	var nm scenesculpt.SculptNormalMap
	if bakeAO || bakeORM || bakeNormals || modulateBase {
		var keptTexels, keptLooks scenesculpt.SculptKept
		if surf.name != "" {
			keptTexels, keptLooks = o.Kept(fmt.Sprintf("texels %d", rep.UVAtlasSize)), o.Kept(fmt.Sprintf("looks %d", rep.UVAtlasSize))
		}
		pbrRes, err := scenetemple.BakeSculptPBRCtx(ctx, sc, field, rep.Transform, scenesculpt.SculptPBRBakeOptions{
			Size:              rep.UVAtlasSize,
			BakeAO:            bakeAO,
			BakeORM:           bakeORM,
			ModulateBaseColor: modulateBase,
			BakeNormals:       bakeNormals,
			AORadius:          o.AORadius,
			AOStrength:        o.AOStrength,
			SetAOStrength:     o.AOStrength >= 0,
			Kept:              keptTexels,
			Surfaces:          surf.name,
			Looks:             keptLooks,
		})
		if err != nil {
			return nil, err
		}
		doc.AOMap = pbrRes.AO
		doc.ORMMap = pbrRes.ORM
		doc.BakedTexels = pbrRes.Texels
		if pbrRes.ColorTexture != nil {
			doc.ColorTexture = pbrRes.ColorTexture
			doc.VertexColors = false
		}
		if pbrRes.Normal != nil {
			nm = *pbrRes.Normal
		}
		if o.Draft {
			doc.Diagnostics = append(doc.Diagnostics, draftDetail(field, &nm, pbrRes.Texel, rep.UVAtlasSize, inPath, sdoc.Name)...)
		}
	}
	switch {
	case bakeNormals:
		doc.NormalMap = &nm
		if nm.Covered > 0 && float64(nm.Misses) > 0.01*float64(nm.Covered) {
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
				Severity: diag.Warning,
				Code:     diag.CodeSculptNormalMapMiss,
				Stage:    diag.StageExport,
				File:     inPath,
				Object:   sdoc.Name,
				Message:  fmt.Sprintf("%s: %d of the normal map's %d covered texels (%.1f%%) found no detailed surface within %.3g m along the mesh normal, so they show the nearest surface's normal instead, which can be the wrong side of a thin part", sdoc.Name, nm.Misses, nm.Covered, 100*float64(nm.Misses)/float64(nm.Covered), nm.Cage),
				Fix:      "decimate less (a larger triangles budget or -target-tris), or raise resolution, so the mesh stays closer to the detailed surface",
			})
		}
		doc.Diagnostics = append(doc.Diagnostics, coarseNormals(&nm, inPath, sdoc.Name, raw, field.Tag)...)
	case field.HasNormalLayers():
		why := "-normal-map off"
		if !sculptKeepsNormalMaps(format) {
			why = "an ." + format + " keeps no normal map"
		}
		doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
			Severity: diag.Warning,
			Code:     diag.CodeSculptDetailUnbaked,
			Stage:    diag.StageExport,
			File:     inPath,
			Object:   sdoc.Name,
			Message:  fmt.Sprintf("%s: the sculpt has detail layers with layer: normal, but %s, so the output shows none of them", sdoc.Name, why),
			Fix:      "write a .glb, .fbx, .dae or USD file with -normal-map auto or a size, or make the layers layer: mesh",
		})
	}
	// Once the maps are baked, the parts split by material may draw alike; merging them leaves one primitive per distinct material for the weights, shapes and owners below to read.
	if format == "glb" {
		scenepreflight.MergeSculptMaterials(sc, &b.Paint)
	}
	glassdepth.Apply(sc.Built)
	// Bone weights are evaluated on the final, painted parts, like the colours, and the joints are placed through the same transform as the vertices.
	if field.HasBones() {
		skin, err := scenesubway.SkinSculptCtx(ctx, sc, field, rep.Transform)
		if err != nil {
			return nil, err
		}
		doc.Bones = skin.Bones
		doc.MaxInfluences = skin.MaxInfluences
		for _, d := range scenesubway.SkinCheckDiagnostics(sc) {
			d.File = inPath
			doc.Diagnostics = append(doc.Diagnostics, d)
		}
	}
	// The shapes' morph targets follow the final vertices, as the colours and weights do.
	if len(shapes) > 0 {
		if b.Morphs, err = scenestable.MorphSculptCtx(ctx, sc, field, shapes, rep.Transform, raw); err != nil {
			return nil, err
		}
		shapeCrossings(sc, b.Morphs)
		doc.Shapes = b.Morphs.Shapes
		doc.Diagnostics = append(doc.Diagnostics, scenesculpt.SculptShapeDiagnostics(inPath, raw, b.Morphs.Shapes)...)
		if n := scenesculpt.AuthoredShapes(b.Morphs.Shapes); n > 0 && !sceneexportmesh.FormatKeepsMorphs(format) {
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
				Severity: diag.Warning,
				Code:     diag.CodeSculptShapeDropped,
				Stage:    diag.StageExport,
				File:     inPath,
				Object:   sdoc.Name,
				Message:  fmt.Sprintf("%s: an .%s keeps no morph targets, so the file leaves out the sculpt's %d shapes", sdoc.Name, format, n),
				Fix:      "write a .glb, .fbx, .dae or USD file to keep them",
			})
		}
	}
	// Ownership is read on the final mesh, so a fragment or a buried primitive is what the file holds.
	if b.Own, err = scenewrinkle.AnalyzeSculptOwnersCtx(ctx, sc, field, rep.Transform, raw); err != nil {
		return nil, err
	}
	if err := UseSculptShapes(ctx, b.Own, sc, field, shapes, b.Morphs, rep.Transform); err != nil {
		return nil, err
	}
	doc.Owners = b.Own.Owners
	doc.Diagnostics = b.Own.Diagnostics(inPath, raw, field, doc.Diagnostics)
	doc.SampledTriangles = surf.SampledTriangles
	doc.Triangles = rep.AfterTriangles
	doc.Vertices = rep.AfterVertices
	doc.UVCharts = rep.UVCharts
	// The fur comes last: the counts and the owners above are the surface's own.
	var fds []diag.Diagnostic
	if doc.Fur, fds, err = growSculptFur(ctx, sc, field, rep.Transform, format, inPath, sdoc.Name, o.Kept); err != nil {
		return nil, err
	}
	doc.Diagnostics = append(doc.Diagnostics, fds...)
	if o.Draft {
		doc.Diagnostics = slices.DeleteFunc(doc.Diagnostics, func(d diag.Diagnostic) bool { return slices.Contains(fullOnly, d.Code) })
	}
	return b, nil
}

// draftAtlas is the explicit texture size that a Draft build doubles where its charts would leave fewer than draftTexels texels along the model's diagonal: a close-up of kiln review, 270 pixels across an eighth of it on each side, then shows a texel on two pixels at most. Without a GPU, where the larger maps take a minute rather than a second, its close-ups are 200 pixels across and draftTexelsCPU is enough.
const (
	draftAtlas     = 1024
	draftTexels    = 576.0
	draftTexelsCPU = 440.0
	// stripeTexels is how many texels the narrowest stripe of a trim keeps in such a draft, and in maps of colour and shade alone whose size is auto.
	stripeTexels = 4
)

// draftFull is the size the maps of a full build grow to for fine detail.
const draftFull = 2048

// draftDetail says which fine detail the maps of a draft, size texels wide and each texel of them texel wide on the sculpt, leave out and a full build shows, so that nobody takes it for missing.
func draftDetail(field *sceneclothedit2.SculptField, nm *scenesculpt.SculptNormalMap, texel float64, size int, inPath, name string) []diag.Diagnostic {
	if size <= 0 || size >= draftFull || texel <= 0 {
		return nil
	}
	lost := field.LostDetail(texel, texel*float64(size)/draftFull, nm.Layers)
	if len(lost) == 0 {
		return nil
	}
	return []diag.Diagnostic{{
		Severity: diag.Info,
		Code:     diag.CodeSculptDraftDetail,
		Stage:    diag.StageExport,
		File:     inPath,
		Object:   name,
		Message:  fmt.Sprintf("the draft's maps are too coarse for %s, which the full build shows", strings.Join(lost, ", and ")),
	}}
}

// fullOnly are the findings of a build that only its full grid and maps of their full size can answer, which a Draft one leaves out.
var fullOnly = []string{diag.CodeSculptSharpUnused, diag.CodeSculptNormalMapMiss, diag.CodeSculptNormalMapCoarse, diag.CodeSculptColorTextureSize}

// paintTexels is how many texels -color-texture auto wants across the narrowest paint, and paintEdges how many of the shipped mesh's edges must fit across a paint for vertex colours to draw it.
const (
	paintTexels = 6
	// sharpPaintTexels is paintTexels for a sculpt whose maps carry its light: a close look at an eye then meets smooth edges.
	sharpPaintTexels = 12
	paintEdges       = 8
)

// shippedEdge is about how long an edge of b's mesh is once it is decimated to target triangles, or to ratio of its own (0 for neither): the edge of an equilateral triangle of the mean area.
func shippedEdge(b *scenemodel.Built, ratio float64, target int) float64 {
	area, tris := 0.0, 0
	for _, d := range b.Drawables {
		for _, p := range d.Parts {
			m := &p.Mesh
			tris += len(m.Indices) / 3
			for t := 0; t+2 < len(m.Indices); t += 3 {
				a := m.Positions[m.Indices[t]]
				area += float64(m.Positions[m.Indices[t+1]].Sub(a).Cross(m.Positions[m.Indices[t+2]].Sub(a)).Len()) / 2
			}
		}
	}
	if ratio > 0 {
		tris = int(float64(tris) * ratio)
	}
	if target > 0 {
		tris = min(tris, target)
	}
	return math.Sqrt(area / float64(max(tris, 1)) * 4 / math.Sqrt(3))
}

// isCanceled reports whether err is a cancelled or expired context, which a build returns rather than reports as a diagnostic.
func isCanceled(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

// ParseTextureSize validates the value v of a texture-size setting named name (-color-texture, -normal-map, -ao-map or -orm-map) and returns its size in texels, or 0 for auto and off.
func ParseTextureSize(name, v string) (int, error) {
	switch v {
	case "auto", "off":
		return 0, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || !scenecore5.IsValidBakeSize(n) {
		return 0, authorcore.UsageErrf("%s must be auto, off or a power of two from 64 to %d, got %q", name, scenecore3.MaxTextureSize, v)
	}
	return n, nil
}
