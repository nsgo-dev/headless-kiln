package cli

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// sculptOptions are the build settings of kiln sculpt's flags, which an assembly's sculpt part sets with build:, so both build a sculpt the same way.
type sculptOptions struct {
	resolution    int
	smooth        int
	decimate      float64
	targetTris    int
	unwrapUV      bool
	center        bool
	ground        bool
	normalizeSize float64
	// colorTexture, normalMap, aoMap and ormMap are auto, off or a texture size, as their flags take them.
	colorTexture string
	normalMap    string
	aoMap        string
	ormMap       string
	aoRadius     float64
	// aoStrength is -1 for the file's aoStrength or 1.
	aoStrength   float64
	pose         string
	previewShape string
	// format is the output's format; only a .glb carries materials, baked maps and morph targets.
	format string
	// uvAtlas is the texture size the UV charts are packed for when unwrapUV is set and no map bakes; 0 leaves it to the unwrapper.
	uvAtlas int
	// vars replace the file's params and seed: kiln sculpt's -param and -seed, or an assembly part's params and the assembly's seed.
	vars scene.Vars
}

// defaultSculptOptions are kiln sculpt's flag defaults.
func defaultSculptOptions() sculptOptions {
	return sculptOptions{smooth: 2, colorTexture: "auto", normalMap: "auto", aoMap: "auto", ormMap: "auto", aoStrength: -1, format: "glb"}
}

// sculptBuild is a sculpt file built as kiln sculpt writes it: extracted, decimated, unwrapped, painted, baked, skinned and morphed.
type sculptBuild struct {
	name   string
	sc     *scene.Scene
	field  *scene.SculptField
	rep    scene.MeshProcessReport
	paint  scene.SculptPaint
	morphs *scene.SculptMorphs
	own    *scene.SculptOwnership
	// sampled is the triangles every surface extracted, or -1 when rep.BeforeTriangles counts them.
	sampled int
	// shapeIdx is the index of previewShape among the file's shapes, or -1.
	shapeIdx int
}

// textureSizes validates the texture-size settings and returns them in texels (0 for auto and off) with the explicit size they share.
func (o sculptOptions) textureSizes() (sizes [4]int, explicit int, err error) {
	specs := [4]struct{ name, v string }{{"-color-texture", o.colorTexture}, {"-normal-map", o.normalMap}, {"-ao-map", o.aoMap}, {"-orm-map", o.ormMap}}
	explicitName := ""
	for i, spec := range specs {
		if sizes[i], err = parseTextureSize(spec.name, spec.v); err != nil {
			return sizes, 0, err
		}
		if sizes[i] == 0 {
			continue
		}
		if explicit > 0 && sizes[i] != explicit {
			return sizes, 0, usagef("%s %d and %s %d must be the same size: the baked textures share one UV atlas", explicitName, explicit, spec.name, sizes[i])
		}
		explicitName, explicit = spec.name, sizes[i]
	}
	for i, spec := range specs {
		if sizes[i] > 0 && o.format != "glb" {
			return sizes, 0, usagef("%s %s needs a .glb output; an .%s carries no materials", spec.name, spec.v, o.format)
		}
	}
	return sizes, explicit, nil
}

// validate checks the settings as kiln sculpt checks its flags.
func (o sculptOptions) validate() error {
	if o.resolution != 0 && (o.resolution < scene.SculptMinResolution || o.resolution > scene.SculptMaxResolution) {
		return usagef("-resolution must be between %d and %d, got %d", scene.SculptMinResolution, scene.SculptMaxResolution, o.resolution)
	}
	if o.smooth < 0 || o.smooth > 50 {
		return usagef("-smooth must be between 0 and 50, got %d", o.smooth)
	}
	if o.decimate != 0 && o.targetTris != 0 {
		return usagef("-decimate and -target-tris cannot be used together")
	}
	if o.decimate != 0 && (math.IsNaN(o.decimate) || math.IsInf(o.decimate, 0) || o.decimate <= 0 || o.decimate >= 1) {
		return usagef("-decimate must be in (0, 1), got %v", o.decimate)
	}
	if o.targetTris < 0 {
		return usagef("-target-tris must be non-negative, got %d", o.targetTris)
	}
	if math.IsNaN(o.normalizeSize) || math.IsInf(o.normalizeSize, 0) || o.normalizeSize < 0 {
		return usagef("-normalize-size must be non-negative, got %v", o.normalizeSize)
	}
	if math.IsNaN(o.aoRadius) || math.IsInf(o.aoRadius, 0) || o.aoRadius < 0 {
		return usagef("-ao-radius must be non-negative, got %v", o.aoRadius)
	}
	if o.aoStrength != -1 && (math.IsNaN(o.aoStrength) || math.IsInf(o.aoStrength, 0) || o.aoStrength < 0 || o.aoStrength > 1) {
		return usagef("-ao-strength must be between 0 and 1 (or -1 for default), got %v", o.aoStrength)
	}
	return nil
}

// buildSculpt builds the sculpt file inPath, whose contents are raw, with o, recording what kiln sculpt reports in doc. It returns nil without an error when doc holds an error diagnostic.
func buildSculpt(inPath string, raw []byte, o sculptOptions, doc *sculptResult) (*sculptBuild, error) {
	if err := o.validate(); err != nil {
		return nil, err
	}
	texSizes, explicitSize, err := o.textureSizes()
	if err != nil {
		return nil, err
	}
	colorTexSize, normalMapSize, aoMapSize, ormMapSize := texSizes[0], texSizes[1], texSizes[2], texSizes[3]
	format := o.format

	parsed, diags := scene.ParseSculptVars(inPath, raw, o.vars)
	if len(diags) > 0 {
		doc.Diagnostics = diags
		return nil, nil
	}
	doc.Params, doc.Seed = parsed.Params, parsed.Seed
	sdoc := *parsed
	if sdoc.Name == "" {
		sdoc.Name = sanitizeFilePart(sculptStem(inPath))
	}
	b := &sculptBuild{name: sdoc.Name, sampled: -1, shapeIdx: -1}

	sdoc.Pose = o.pose
	doc.Pose = o.pose
	field, err := scene.CompileSculpt(&sdoc, o.resolution)
	if err != nil {
		doc.Diagnostics = []diag.Diagnostic{scene.SculptDiagnostic(inPath, raw, err)}
		return nil, nil
	}
	b.field = field
	shapes, err := scene.CompileSculptShapes(&sdoc, o.resolution, field)
	if err != nil {
		doc.Diagnostics = []diag.Diagnostic{scene.SculptDiagnostic(inPath, raw, err)}
		return nil, nil
	}
	if o.previewShape != "" {
		var names []string
		for i, s := range shapes {
			names = append(names, s.Name)
			if s.Name == o.previewShape {
				b.shapeIdx = i
			}
		}
		if b.shapeIdx < 0 {
			if len(names) == 0 {
				return nil, usagef("-preview-shape %q: %s declares no shapes", o.previewShape, inPath)
			}
			return nil, usagef("-preview-shape %q: %s has no such shape; its shapes are %s", o.previewShape, inPath, strings.Join(names, ", "))
		}
	}
	doc.Snaps = field.Snaps()
	doc.Frames = field.Frames()
	doc.Diagnostics = append(doc.Diagnostics, scene.SculptThinDiagnostics(inPath, raw, field)...)
	doc.Diagnostics = append(doc.Diagnostics, scene.SculptColorBlendDiagnostics(inPath, raw, field)...)
	doc.Diagnostics = append(doc.Diagnostics, scene.SculptGroupDiagnostics(inPath, raw, field)...)
	doc.Diagnostics = append(doc.Diagnostics, scene.SculptDetailDiagnostics(inPath, raw, field)...)
	// The file's triangles budget applies unless a setting sets the decimation.
	decimate, targetTris := o.decimate, o.targetTris
	if targetTris == 0 && decimate == 0 {
		targetTris = sdoc.Triangles
	}
	var extraction scene.SculptExtraction
	// The modifiers below smooth and decimate only a sculpt without separate shells, whose shells BuildSculptShellScene has smoothed and decimated one by one.
	smoothAll, decimateAll, targetAll := o.smooth, decimate, targetTris
	if field.HasShells() {
		var surf scene.SculptSurfaces
		b.sc, surf, err = scene.BuildSculptShellScene(sdoc.Name, field, scene.SculptSurfaceOptions{Smooth: o.smooth, DecimateRatio: float32(decimate), TargetTriangles: targetTris})
		if err != nil {
			doc.Diagnostics = append(doc.Diagnostics, scene.SculptDiagnostic(inPath, raw, err))
			return nil, nil
		}
		doc.Shells = surf.Shells
		doc.MainSurface = surf.Main
		extraction = surf.Extraction
		doc.Diagnostics = append(doc.Diagnostics, scene.SculptShellDiagnostics(inPath, raw, surf.Shells)...)
		b.sampled = surf.SampledTriangles
		smoothAll, decimateAll, targetAll = 0, 0, 0
	} else {
		mesh, _, ext, err := field.PolygonizeStats()
		if err != nil {
			doc.Diagnostics = append(doc.Diagnostics, scene.SculptDiagnostic(inPath, raw, err))
			return nil, nil
		}
		extraction = ext
		b.sc = scene.WrapSculptAsScene(sdoc.Name, []scenemodel.Part{{Mesh: mesh, Material: field.BaseMaterial()}})
	}
	sc := b.sc
	doc.FeatureVertices = extraction.FeatureVertices
	doc.Diagnostics = append(doc.Diagnostics, scene.SculptSharpDiagnostics(inPath, raw, field, extraction)...)
	doc.Resolution = field.Resolution()
	// Six significant digits, so a sub-millimetre sculpt's voxel keeps its precision instead of rounding to 0.
	doc.Voxel, _ = strconv.ParseFloat(strconv.FormatFloat(field.Voxel(), 'g', 6, 64), 64)

	// Decide which PBR maps bake onto the shared UV atlas.
	bakeORM := format == "glb" && (ormMapSize > 0 || (o.ormMap == "auto" && field.HasORMSettings()))
	bakeAO := format == "glb" && (aoMapSize > 0 || (o.aoMap == "auto" && (field.HasAOSettings() || bakeORM)))
	aoDarkenColors := format == "glb" && (bakeAO || bakeORM) && field.HasAODarken() && o.colorTexture != "off"

	// The colours are baked only when they differ (or when aoDarken modulates them); auto bakes them only for aoDarken, since NSGo Game draws vertex colours on every part, skinned ones included.
	bakeColors := false
	switch {
	case o.colorTexture == "auto" && aoDarkenColors:
		bakeColors = true
	case colorTexSize > 0 && (field.ColorsVary() || aoDarkenColors):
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
	bakeNormals := format == "glb" && (normalMapSize > 0 || (o.normalMap == "auto" && field.HasNormalLayers()))

	// bakeSize is the smallest texture the charts are packed for and bakeMax the largest: auto grows until the charts fit, an explicit size is kept or refused.
	bakeSize, bakeMax := 0, 0
	// minDensity is the texels per sculpt metre auto asks of the atlas, so the finest normal layer keeps two texels across its finest octave when 2048 allows.
	minDensity := 0.0
	switch {
	case !bakeColors && !bakeNormals && !bakeAO && !bakeORM:
		if o.unwrapUV && o.uvAtlas > 0 {
			bakeSize, bakeMax = o.uvAtlas, max(o.uvAtlas, 2048)
		}
	case explicitSize > 0:
		bakeSize, bakeMax = explicitSize, explicitSize
	case bakeNormals:
		bakeSize, bakeMax = 1024, 2048
		minDensity = field.NormalLayerDensity()
	default:
		bakeSize, bakeMax = 512, 2048
	}

	rep, err := scene.ApplyMeshModifiers(sc.Built, scene.MeshProcessOptions{
		DecimateRatio:   float32(decimateAll),
		TargetTriangles: targetAll,
		Organic: scene.OrganicDeformOptions{
			SmoothIterations: smoothAll,
			// A sharp primitive's creases come out as split normals, which smoothing keeps; a sculpt with shells has smoothed each surface already, keeping its creases the same way.
			KeepCreases: field.HasSharp(),
		},
		// The baked texture needs UVs, unwrapped here, before PaintSculpt splits the part by material, so every part indexes one atlas, packed to fill the texture so every chart keeps its own texels. Unwrapping is quadratic in chart size upstream (https://github.com/nsgo-dev/nsgo-game/issues/3616), so it runs after the triangles budget has decimated the mesh.
		UnwrapUV:               o.unwrapUV || explicitSize > 0 || bakeSize > 0,
		UnwrapAtlasSize:        bakeSize,
		UnwrapAtlasMax:         bakeMax,
		UnwrapMinTexelsPerUnit: minDensity,
		Center:                 o.center,
		Ground:                 o.ground,
		NormalizeSize:          float32(o.normalizeSize),
	})
	if ae, ok := errors.AsType[*scene.AtlasTooSmallError](err); ok {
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
	b.rep = rep
	// Colours and materials are evaluated on the final vertices, after the modifiers that move and re-create them. Only .glb carries materials; the other formats stay one welded mesh so the file is watertight by index.
	paint, err := scene.PaintSculpt(sc, field, rep.Transform, format == "glb")
	if err != nil {
		return nil, err
	}
	b.paint = paint
	doc.Materials = paint.Materials
	doc.Paints = paint.Paints
	doc.Diagnostics = append(doc.Diagnostics, scene.SculptPaintDiagnostics(inPath, raw, paint)...)
	doc.VertexColors = paint.VertexColors
	modulateBase := bakeColors && aoDarkenColors
	if bakeColors && !modulateBase {
		ct, err := scene.BakeSculptColors(sc, field, rep.Transform, rep.UVAtlasSize)
		if err != nil {
			return nil, err
		}
		doc.ColorTexture = &ct
		doc.VertexColors = false
	}
	if bakeAO || bakeORM || modulateBase {
		pbrRes, err := scene.BakeSculptPBR(sc, field, rep.Transform, scene.SculptPBRBakeOptions{
			Size:              rep.UVAtlasSize,
			BakeAO:            bakeAO,
			BakeORM:           bakeORM,
			ModulateBaseColor: modulateBase,
			AORadius:          o.aoRadius,
			AOStrength:        o.aoStrength,
			SetAOStrength:     o.aoStrength >= 0,
		})
		if err != nil {
			return nil, err
		}
		doc.AOMap = pbrRes.AO
		doc.ORMMap = pbrRes.ORM
		if pbrRes.ColorTexture != nil {
			doc.ColorTexture = pbrRes.ColorTexture
			doc.VertexColors = false
		}
	}
	switch {
	case bakeNormals:
		nm, err := scene.BakeSculptNormals(sc, field, rep.Transform, rep.UVAtlasSize)
		if err != nil {
			return nil, err
		}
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
		for _, l := range nm.Layers {
			if l.Texels >= scene.SculptNormalMinTexels {
				continue
			}
			line, col := scene.SculptFieldLine(raw, l.Path)
			// The texels across a layer grow with the map's size, so the fix names the smallest size up to the largest map that carries it.
			fix := fmt.Sprintf("raise the layer's scale or lower its octaves, since even a %d-texel map gives its finest octave fewer than %d texels on this surface, or make it layer: mesh at a resolution that samples it", scene.MaxTextureSize, scene.SculptNormalMinTexels)
			for size := nm.Size * 2; size <= scene.MaxTextureSize; size *= 2 {
				if l.Texels*float64(size)/float64(nm.Size) >= scene.SculptNormalMinTexels {
					fix = fmt.Sprintf("use -normal-map %d, or raise the layer's scale or lower its octaves", size)
					break
				}
			}
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
				Severity: diag.Warning,
				Code:     diag.CodeSculptNormalMapCoarse,
				Stage:    diag.StageExport,
				File:     inPath,
				Line:     line,
				Column:   col,
				Field:    l.Path,
				Object:   sdoc.Name,
				Message:  fmt.Sprintf("%s: the %d-texel normal map spans this layer's finest octave (%.3g m) with %.2g texels on the surface it moves, fewer than the %d it needs, so the map aliases the layer into noise", l.Path, nm.Size, l.Finest, l.Texels, scene.SculptNormalMinTexels),
				Fix:      fix,
			})
		}
	case field.HasNormalLayers():
		why := "-normal-map off"
		if format != "glb" {
			why = "an ." + format + " carries no normal map"
		}
		doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
			Severity: diag.Warning,
			Code:     diag.CodeSculptDetailUnbaked,
			Stage:    diag.StageExport,
			File:     inPath,
			Object:   sdoc.Name,
			Message:  fmt.Sprintf("%s: the sculpt has detail layers with layer: normal, but %s, so the output shows none of them", sdoc.Name, why),
			Fix:      "write a .glb with -normal-map auto or a size, or make the layers layer: mesh",
		})
	}
	// Once the maps are baked, the parts split by material may draw alike; merging them leaves one primitive per distinct material for the weights, shapes and owners below to read.
	if format == "glb" {
		scene.MergeSculptMaterials(sc, &b.paint)
	}
	// Bone weights are evaluated on the final, painted parts, like the colours, and the joints are placed through the same transform as the vertices.
	if field.HasBones() {
		skin, err := scene.SkinSculpt(sc, field, rep.Transform)
		if err != nil {
			return nil, err
		}
		doc.Bones = skin.Bones
		doc.MaxInfluences = skin.MaxInfluences
		for _, d := range scene.SkinCheckDiagnostics(sc) {
			d.File = inPath
			doc.Diagnostics = append(doc.Diagnostics, d)
		}
	}
	// The shapes' morph targets follow the final vertices, as the colours and weights do.
	if len(shapes) > 0 {
		if b.morphs, err = scene.MorphSculpt(sc, field, shapes, rep.Transform, raw); err != nil {
			return nil, err
		}
		sculptShapeCrossings(sc, b.morphs)
		doc.Shapes = b.morphs.Shapes
		doc.Diagnostics = append(doc.Diagnostics, scene.SculptShapeDiagnostics(inPath, raw, b.morphs.Shapes)...)
		if format != "glb" {
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
				Severity: diag.Warning,
				Code:     diag.CodeSculptShapeDropped,
				Stage:    diag.StageExport,
				File:     inPath,
				Object:   sdoc.Name,
				Message:  fmt.Sprintf("%s: an .%s carries no morph targets, so the file leaves out the sculpt's %d shapes", sdoc.Name, format, len(shapes)),
				Fix:      "write a .glb to keep them",
			})
		}
	}
	// Ownership is read on the final mesh, so a fragment or a buried primitive is what the file holds.
	if b.own, err = scene.AnalyzeSculptOwners(sc, field, rep.Transform, raw); err != nil {
		return nil, err
	}
	doc.Owners = b.own.Owners
	doc.Diagnostics = b.own.Diagnostics(inPath, raw, field, doc.Diagnostics)
	doc.SampledTriangles = rep.BeforeTriangles
	if b.sampled >= 0 {
		doc.SampledTriangles = b.sampled
	}
	doc.Triangles = rep.AfterTriangles
	doc.Vertices = rep.AfterVertices
	doc.UVCharts = rep.UVCharts
	return b, nil
}
