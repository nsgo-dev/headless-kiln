package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

var sculptCommand = &command{
	name:    "sculpt",
	args:    "<file.sculpt.yaml>",
	summary: "Generate a watertight organic 3D mesh, optionally skinned to bones, from a declarative SDF / metaball smooth-blend YAML file and export to .glb, .obj, .stl, .3mf or .step",
	define:  defineSculpt,
}

type sculptResult struct {
	result
	Input string `json:"input"`
	File  string `json:"file,omitempty"`
	// Sidecars are the files an .obj output references, written beside it: its material library and base colour maps.
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Preview  string   `json:"preview,omitempty"`
	Fast     bool     `json:"fast,omitempty"`
	// Legend is the legend (the preview's name with .legend.json in place of its extension) written next to a -preview-by preview: the view, and each owner's id, name, line, colour, vertex share and screen centroid.
	Legend    string `json:"legend,omitempty"`
	Bytes     int    `json:"bytes,omitempty"`
	Triangles int    `json:"triangles"`
	Vertices  int    `json:"vertices"`
	// Resolution and Voxel are the grid the surface was sampled on: voxels along the longest side of the sampled box, and one voxel's edge in metres. SampledTriangles is the triangle count of the extracted surface, before -decimate, -target-tris or the file's triangles reduced it.
	Resolution       int     `json:"resolution"`
	Voxel            float64 `json:"voxel"`
	SampledTriangles int     `json:"sampledTriangles"`
	// FeatureVertices is how many extracted vertices dual contouring placed on a crease or corner of a sharp primitive, counted before decimation; absent without one.
	FeatureVertices int                           `json:"featureVertices,omitempty"`
	UVCharts        int                           `json:"uvCharts,omitempty"`
	Bounds          *scene.Box                    `json:"bounds,omitempty"`
	Topology        map[string]scene.TopologyInfo `json:"topology,omitempty"`
	// Materials lists the materials the mesh uses, with the triangles each covers: one per part in a .glb, while the other formats stay one mesh.
	Materials []scene.SculptMaterialUse `json:"materials,omitempty"`
	// Paints lists every paint primitive (op: paint) with the final vertices it colours.
	Paints []scene.SculptPaintUse `json:"paints,omitempty"`
	// Snaps lists every anchor surface snapping moved (a primitive's pos, a capsule's a, a tube point's pos) with where it ended up in sculpt space and how far it moved, so a scene can place things against the surface.
	Snaps []scene.SculptSnapUse `json:"snaps,omitempty"`
	// Frames lists the sculpt's local frames in file order, each with its world transform in sculpt space (a column-major 4x4 matrix) with Pose, the -pose applied, if any.
	Frames []scene.SculptFrameInfo `json:"frames,omitempty"`
	Pose   string                  `json:"pose,omitempty"`
	// VertexColors reports whether the mesh carries blended per-vertex colours; it is false when they were baked into ColorTexture instead.
	VertexColors bool `json:"vertexColors"`
	// ColorTexture reports the base-colour texture the blended colours were baked into, with -color-texture.
	ColorTexture *scene.SculptColorTexture `json:"colorTexture,omitempty"`
	// NormalMap reports the tangent-space normal map the detail was baked into, with -normal-map.
	NormalMap *scene.SculptNormalMap `json:"normalMap,omitempty"`
	// AOMap reports the SDF ambient-occlusion map baked with -ao-map or packed into -orm-map.
	AOMap *scene.SculptAOMap `json:"aoMap,omitempty"`
	// ORMMap reports the packed occlusion/roughness/metallic map baked with -orm-map.
	ORMMap *scene.SculptORMMap `json:"ormMap,omitempty"`
	// Bones lists the skeleton the mesh is skinned to, in file order, with the vertices each bone influences; MaxInfluences is the most bones weighting one vertex.
	Bones         []scene.SculptBoneInfo `json:"bones,omitempty"`
	MaxInfluences int                    `json:"maxInfluences,omitempty"`
	// Owners lists every primitive (each copy of a repeated one) with the share of the final mesh's vertices it owns, the largest of its shape weights; a primitive owning none is also a sculpt-primitive-buried note.
	Owners []scene.SculptOwnerUse `json:"owners,omitempty"`
	// Shells lists the separate shells (groups with surface: separate), in group declaration order and then member order, each with its own grid, triangles and area; Resolution, Voxel and SampledTriangles above are the main solid's grid and every surface's triangles together, and MainSurface the main solid's own triangles and area when there are shells.
	Shells      []scene.SculptShellInfo  `json:"shells,omitempty"`
	MainSurface *scene.SculptSurfaceInfo `json:"mainSurface,omitempty"`
	// Shapes lists the file's shapes, in file order, each written as the morph target of its name: the vertices it moves and how far, and what kiln found wrong with it. PreviewShape is the shape the -preview shows at full weight.
	Shapes       []scene.SculptShapeInfo `json:"shapes,omitempty"`
	PreviewShape string                  `json:"previewShape,omitempty"`
}

func defineSculpt(a *app, fs *flag.FlagSet) func(args []string) error {
	prevSz := size{W: 480, H: 480}
	var (
		out           string
		preview       string
		previewBy     string
		fast          bool
		view          string
		resolution    int
		smoothIters   int
		decimate      float64
		targetTris    int
		unwrapUV      bool
		center        bool
		ground        bool
		normalizeSize float64
		colorTexture  string
		normalMap     string
		aoMap         string
		ormMap        string
		aoRadius      float64
		aoStrength    float64
		asJSON        bool
		pose          string
		previewShape  string
	)
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+meshFormatExts+" (default out/<name>.glb)")
	fs.StringVar(&preview, "preview", "", "optional studio MatCap/clay preview PNG `file` to render immediately")
	fs.BoolVar(&fast, "fast", false, "use the multi-core CPU fast preview rasterizer for -preview")
	fs.StringVar(&previewBy, "preview-by", "", "colour the -preview by the `owner` of each vertex, primitive, group, material or bone, from a fixed palette, and write a legend next to it, its name ending .legend.json in place of .png, naming each colour with its source line, vertex share and place in the image")
	fs.StringVar(&view, "view", "", "look at the -preview from the `preset` front, back, right (or side), left, top, bottom (orthographic) or iso, or from az,el in degrees (azimuth 0 = +Z, 90 = +X; elevation -89 to 89), instead of the studio camera at 32,22")
	fs.Var(&prevSz, "size", "preview PNG size `WxH` (used with -preview)")
	fs.StringVar(&previewShape, "preview-shape", "", "draw the -preview with the shape `name` from the file's shapes at full weight; the file still writes every shape at weight 0")
	fs.StringVar(&pose, "pose", "", "apply the pose `name` from the file's poses, which replaces the pos and rot of the frames it lists")
	fs.IntVar(&resolution, "resolution", 0, "override voxel grid `resolution` along the longest axis (12-1024; 0 uses file value or 48)")
	fs.IntVar(&smoothIters, "smooth", 2, "post-extraction Taubin smoothing iterations `N` (0-50) of the main surface; a separate group's shells take the group's smooth")
	fs.Float64Var(&decimate, "decimate", 0, "optional QEM decimation target triangle `ratio` in (0, 1), instead of the file's triangles (excludes -target-tris)")
	fs.IntVar(&targetTris, "target-tris", 0, "optional QEM decimation target triangle count `N`, overriding the file's triangles (excludes -decimate)")
	fs.BoolVar(&unwrapUV, "unwrap-uv", false, "generate non-overlapping planar UV charts on the sculpted mesh")
	fs.BoolVar(&center, "center", false, "center sculpted geometry at X=0, Z=0 (and Y=0 unless -ground)")
	fs.BoolVar(&ground, "ground", false, "shift sculpted geometry vertically so minY == 0")
	fs.Float64Var(&normalizeSize, "normalize-size", 0, "uniformly scale sculpted geometry so its largest dimension equals `metres`")
	fs.StringVar(&colorTexture, "color-texture", "auto", "bake the blended colours into a base-colour texture of `size` texels, sampling the sculpt per texel so colour edges stay crisp: auto (512, or up to 2048 while the UV charts do not fit, only when a baked AO or ORM map darkens the colours with aoDarken), off (keep them as vertex colours), or a power of two from 64 to 2048 (forces -unwrap-uv; bakes only when the colours differ)")
	fs.StringVar(&normalMap, "normal-map", "auto", "bake the surface detail the mesh does not hold, the `layer: normal` detail layers and any finer than the grid, into a tangent-space normal map of `size` texels: auto (1024, or 2048 when the UV charts do not fit or 1024 gives a normal layer fewer than 2 texels across its finest octave, for a .glb sculpt with a normal detail layer), off, or a power of two from 64 to 2048 (forces -unwrap-uv; shares the UV atlas and size with -color-texture)")
	fs.StringVar(&aoMap, "ao-map", "auto", "bake deterministic SDF ambient occlusion into an occlusion map (or into the R channel of -orm-map) of `size` texels: auto (512, or up to 2048 while the UV charts do not fit, for a .glb sculpt that sets aoRadius, aoStrength or aoDarken, or when -orm-map bakes), off, or a power of two from 64 to 2048 (forces -unwrap-uv; shares the UV atlas and size with the other baked maps)")
	fs.StringVar(&ormMap, "orm-map", "auto", "bake a packed occlusion/roughness/metallic (ORM) map of `size` texels, blending per-material roughness and metallic smoothly across colorBlend with optional curvature modulation: auto (512, or up to 2048 while the UV charts do not fit, for a .glb sculpt that sets curvatureRoughness), off, or a power of two from 64 to 2048 (forces -unwrap-uv; shares the UV atlas and size with the other baked maps)")
	fs.Float64Var(&aoRadius, "ao-radius", 0, "override SDF ambient-occlusion marching radius in `metres` (0 uses the file's aoRadius or an automatic radius from the sculpt's size)")
	fs.Float64Var(&aoStrength, "ao-strength", -1, "override glTF occlusionTexture `strength` in [0, 1] (-1 uses the file's aoStrength or 1)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if len(args) != 1 {
			return usagef("sculpt takes one *.sculpt.yaml file, got %d arguments", len(args))
		}
		if resolution != 0 && (resolution < scene.SculptMinResolution || resolution > scene.SculptMaxResolution) {
			return usagef("-resolution must be between %d and %d, got %d", scene.SculptMinResolution, scene.SculptMaxResolution, resolution)
		}
		if smoothIters < 0 || smoothIters > 50 {
			return usagef("-smooth must be between 0 and 50, got %d", smoothIters)
		}
		if decimate != 0 && targetTris != 0 {
			return usagef("-decimate and -target-tris cannot be used together")
		}
		if decimate != 0 && (math.IsNaN(decimate) || math.IsInf(decimate, 0) || decimate <= 0 || decimate >= 1) {
			return usagef("-decimate must be in (0, 1), got %v", decimate)
		}
		if targetTris < 0 {
			return usagef("-target-tris must be non-negative, got %d", targetTris)
		}
		if math.IsNaN(normalizeSize) || math.IsInf(normalizeSize, 0) || normalizeSize < 0 {
			return usagef("-normalize-size must be non-negative, got %v", normalizeSize)
		}
		switch previewBy {
		case "", scene.SculptOwnerPrimitive, scene.SculptOwnerGroup, scene.SculptOwnerMaterial, scene.SculptOwnerBone:
		default:
			return usagef("-preview-by must be primitive, group, material or bone, got %q", previewBy)
		}
		if previewBy != "" && preview == "" {
			return usagef("-preview-by colours the -preview, so it needs -preview <file>")
		}
		if previewShape != "" && preview == "" {
			return usagef("-preview-shape changes the -preview, so it needs -preview <file>")
		}
		var viewPreset string
		var viewAz, viewEl float32
		if view != "" {
			if preview == "" {
				return usagef("-view turns the -preview, so it needs -preview <file>")
			}
			var err error
			if viewPreset, viewAz, viewEl, err = parseSculptView(view); err != nil {
				return err
			}
		}
		colorTexSize, err := parseTextureSize("-color-texture", colorTexture)
		if err != nil {
			return err
		}
		normalMapSize, err := parseTextureSize("-normal-map", normalMap)
		if err != nil {
			return err
		}
		aoMapSize, err := parseTextureSize("-ao-map", aoMap)
		if err != nil {
			return err
		}
		ormMapSize, err := parseTextureSize("-orm-map", ormMap)
		if err != nil {
			return err
		}
		if math.IsNaN(aoRadius) || math.IsInf(aoRadius, 0) || aoRadius < 0 {
			return usagef("-ao-radius must be non-negative, got %v", aoRadius)
		}
		if aoStrength != -1 && (math.IsNaN(aoStrength) || math.IsInf(aoStrength, 0) || aoStrength < 0 || aoStrength > 1) {
			return usagef("-ao-strength must be between 0 and 1 (or -1 for default), got %v", aoStrength)
		}
		explicitName, explicitSize := "", 0
		for _, spec := range []struct {
			name string
			size int
		}{
			{"-color-texture", colorTexSize},
			{"-normal-map", normalMapSize},
			{"-ao-map", aoMapSize},
			{"-orm-map", ormMapSize},
		} {
			if spec.size == 0 {
				continue
			}
			if explicitSize > 0 && spec.size != explicitSize {
				return usagef("%s %d and %s %d must be the same size: the baked textures share one UV atlas", explicitName, explicitSize, spec.name, spec.size)
			}
			explicitName, explicitSize = spec.name, spec.size
		}

		inPath := args[0]
		raw, err := os.ReadFile(inPath)
		if err != nil {
			return err
		}
		doc := sculptResult{
			result: result{Version: jsonVersion, Command: "sculpt"},
			Input:  inPath,
		}
		parsed, diags := scene.ParseSculpt(inPath, raw)
		if len(diags) > 0 {
			doc.Diagnostics = diags
			return a.finish(asJSON, &doc, &doc.result)
		}
		sdoc := *parsed
		stem := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(inPath), ".yaml"), ".yml")
		stem = strings.TrimSuffix(stem, ".sculpt")
		if sdoc.Name == "" {
			sdoc.Name = sanitizeFilePart(stem)
		}
		if out == "" {
			out = filepath.Join("out", stem+".glb")
		}
		format, ok := meshFormat(out)
		if !ok {
			return usagef("-o %q must end with %s", out, meshFormatExts)
		}
		if colorTexSize > 0 && format != "glb" {
			return usagef("-color-texture %s needs a .glb output; an .%s carries no materials", colorTexture, format)
		}
		if normalMapSize > 0 && format != "glb" {
			return usagef("-normal-map %s needs a .glb output; an .%s carries no materials", normalMap, format)
		}
		if aoMapSize > 0 && format != "glb" {
			return usagef("-ao-map %s needs a .glb output; an .%s carries no materials", aoMap, format)
		}
		if ormMapSize > 0 && format != "glb" {
			return usagef("-orm-map %s needs a .glb output; an .%s carries no materials", ormMap, format)
		}

		sdoc.Pose = pose
		doc.Pose = pose
		field, err := scene.CompileSculpt(&sdoc, resolution)
		if err != nil {
			doc.Diagnostics = []diag.Diagnostic{scene.SculptDiagnostic(inPath, raw, err)}
			return a.finish(asJSON, &doc, &doc.result)
		}
		shapes, err := scene.CompileSculptShapes(&sdoc, resolution, field)
		if err != nil {
			doc.Diagnostics = []diag.Diagnostic{scene.SculptDiagnostic(inPath, raw, err)}
			return a.finish(asJSON, &doc, &doc.result)
		}
		previewShapeIdx := -1
		if previewShape != "" {
			var names []string
			for i, s := range shapes {
				names = append(names, s.Name)
				if s.Name == previewShape {
					previewShapeIdx = i
				}
			}
			if previewShapeIdx < 0 {
				if len(names) == 0 {
					return usagef("-preview-shape %q: %s declares no shapes", previewShape, inPath)
				}
				return usagef("-preview-shape %q: %s has no such shape; its shapes are %s", previewShape, inPath, strings.Join(names, ", "))
			}
		}
		doc.Snaps = field.Snaps()
		doc.Frames = field.Frames()
		doc.Diagnostics = append(doc.Diagnostics, scene.SculptThinDiagnostics(inPath, raw, field)...)
		doc.Diagnostics = append(doc.Diagnostics, scene.SculptColorBlendDiagnostics(inPath, raw, field)...)
		doc.Diagnostics = append(doc.Diagnostics, scene.SculptGroupDiagnostics(inPath, raw, field)...)
		doc.Diagnostics = append(doc.Diagnostics, scene.SculptDetailDiagnostics(inPath, raw, field)...)
		// The file's triangles budget applies unless a flag sets the decimation.
		if targetTris == 0 && decimate == 0 {
			targetTris = sdoc.Triangles
		}
		var sc *scene.Scene
		var extraction scene.SculptExtraction
		// sampled is the triangles every surface extracted, and the modifiers below smooth and decimate only a sculpt without separate shells, whose shells BuildSculptShellScene has smoothed and decimated one by one.
		sampled := -1
		smoothAll, decimateAll, targetAll := smoothIters, decimate, targetTris
		if field.HasShells() {
			var surf scene.SculptSurfaces
			sc, surf, err = scene.BuildSculptShellScene(sdoc.Name, field, scene.SculptSurfaceOptions{Smooth: smoothIters, DecimateRatio: float32(decimate), TargetTriangles: targetTris})
			if err != nil {
				doc.Diagnostics = append(doc.Diagnostics, scene.SculptDiagnostic(inPath, raw, err))
				return a.finish(asJSON, &doc, &doc.result)
			}
			doc.Shells = surf.Shells
			doc.MainSurface = surf.Main
			extraction = surf.Extraction
			doc.Diagnostics = append(doc.Diagnostics, scene.SculptShellDiagnostics(inPath, raw, surf.Shells)...)
			sampled = surf.SampledTriangles
			smoothAll, decimateAll, targetAll = 0, 0, 0
		} else {
			mesh, _, ext, err := field.PolygonizeStats()
			if err != nil {
				doc.Diagnostics = append(doc.Diagnostics, scene.SculptDiagnostic(inPath, raw, err))
				return a.finish(asJSON, &doc, &doc.result)
			}
			extraction = ext
			sc = scene.WrapSculptAsScene(sdoc.Name, []scenemodel.Part{{Mesh: mesh, Material: field.BaseMaterial()}})
		}
		doc.FeatureVertices = extraction.FeatureVertices
		doc.Diagnostics = append(doc.Diagnostics, scene.SculptSharpDiagnostics(inPath, raw, field, extraction)...)
		doc.Resolution = field.Resolution()
		// Six significant digits, so a sub-millimetre sculpt's voxel keeps its precision instead of rounding to 0.
		doc.Voxel, _ = strconv.ParseFloat(strconv.FormatFloat(field.Voxel(), 'g', 6, 64), 64)

		// Decide which PBR maps bake onto the shared UV atlas.
		bakeORM := format == "glb" && (ormMapSize > 0 || (ormMap == "auto" && field.HasORMSettings()))
		bakeAO := format == "glb" && (aoMapSize > 0 || (aoMap == "auto" && (field.HasAOSettings() || bakeORM)))
		aoDarkenColors := format == "glb" && (bakeAO || bakeORM) && field.HasAODarken() && colorTexture != "off"

		// The colours are baked only when they differ (or when aoDarken modulates them); auto bakes them only for aoDarken, since NSGo Game draws vertex colours on every part, skinned ones included.
		bakeColors := false
		switch {
		case colorTexture == "auto" && aoDarkenColors:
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
		bakeNormals := format == "glb" && (normalMapSize > 0 || (normalMap == "auto" && field.HasNormalLayers()))

		// bakeSize is the smallest texture the charts are packed for and bakeMax the largest: auto grows until the charts fit, an explicit size is kept or refused.
		bakeSize, bakeMax := 0, 0
		// minDensity is the texels per sculpt metre auto asks of the atlas, so the finest normal layer keeps two texels across its finest octave when 2048 allows.
		minDensity := 0.0
		if bakeColors || bakeNormals || bakeAO || bakeORM {
			switch {
			case explicitSize > 0:
				bakeSize, bakeMax = explicitSize, explicitSize
			case bakeNormals:
				bakeSize, bakeMax = 1024, 2048
				minDensity = field.NormalLayerDensity()
			default:
				bakeSize, bakeMax = 512, 2048
			}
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
			UnwrapUV:               unwrapUV || explicitSize > 0 || bakeSize > 0,
			UnwrapAtlasSize:        bakeSize,
			UnwrapAtlasMax:         bakeMax,
			UnwrapMinTexelsPerUnit: minDensity,
			Center:                 center,
			Ground:                 ground,
			NormalizeSize:          float32(normalizeSize),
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
			return a.finish(asJSON, &doc, &doc.result)
		}
		if err != nil {
			return err
		}
		// Colours and materials are evaluated on the final vertices, after the modifiers that move and re-create them. Only .glb carries materials; the other formats stay one welded mesh so the file is watertight by index.
		paint, err := scene.PaintSculpt(sc, field, rep.Transform, format == "glb")
		if err != nil {
			return err
		}
		doc.Materials = paint.Materials
		doc.Paints = paint.Paints
		doc.Diagnostics = append(doc.Diagnostics, scene.SculptPaintDiagnostics(inPath, raw, paint)...)
		doc.VertexColors = paint.VertexColors
		modulateBase := bakeColors && aoDarkenColors
		if bakeColors && !modulateBase {
			ct, err := scene.BakeSculptColors(sc, field, rep.Transform, rep.UVAtlasSize)
			if err != nil {
				return err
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
				AORadius:          aoRadius,
				AOStrength:        aoStrength,
				SetAOStrength:     aoStrength >= 0,
			})
			if err != nil {
				return err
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
				return err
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
				// The texels across a layer grow with the map's size, so the fix names the smallest size up to 2048 that carries it.
				fix := fmt.Sprintf("raise the layer's scale or lower its octaves, since even a 2048-texel map gives its finest octave fewer than %d texels on this surface, or make it layer: mesh at a resolution that samples it", scene.SculptNormalMinTexels)
				for size := nm.Size * 2; size <= 2048; size *= 2 {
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
		// Bone weights are evaluated on the final, painted parts, like the colours, and the joints are placed through the same transform as the vertices.
		if field.HasBones() {
			skin, err := scene.SkinSculpt(sc, field, rep.Transform)
			if err != nil {
				return err
			}
			doc.Bones = skin.Bones
			doc.MaxInfluences = skin.MaxInfluences
			for _, d := range scene.SkinCheckDiagnostics(sc) {
				d.File = inPath
				doc.Diagnostics = append(doc.Diagnostics, d)
			}
		}
		// The shapes' morph targets follow the final vertices, as the colours and weights do.
		var morphs *scene.SculptMorphs
		if len(shapes) > 0 {
			if morphs, err = scene.MorphSculpt(sc, field, shapes, rep.Transform, raw); err != nil {
				return err
			}
			sculptShapeCrossings(sc, morphs)
			doc.Shapes = morphs.Shapes
			doc.Diagnostics = append(doc.Diagnostics, scene.SculptShapeDiagnostics(inPath, raw, morphs.Shapes)...)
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
		own, err := scene.AnalyzeSculptOwners(sc, field, rep.Transform, raw)
		if err != nil {
			return err
		}
		doc.Owners = own.Owners
		doc.Diagnostics = own.Diagnostics(inPath, raw, field, doc.Diagnostics)

		var outBytes []byte
		var sidecars []scene.MeshFile
		switch format {
		case "glb":
			if scene.NeedsFullGLBExport(sc.Built) {
				// The same exporter as kiln export for skins and PBR maps; see scene.NeedsFullGLBExport.
				if outBytes, err = scene.EncodeGLBFull(sc.Built, nil); err != nil {
					return err
				}
			} else {
				var buf bytes.Buffer
				if err := scenemodel.ExportGLB(sc.Built, &buf, scenemodel.ExportOptions{Flatten: true}); err != nil {
					return err
				}
				outBytes = buf.Bytes()
			}
			if paint.GLBMaterialNames != nil {
				if outBytes, err = scene.RenameGLBMaterials(outBytes, paint.GLBMaterialNames); err != nil {
					return err
				}
			}
			if morphs != nil {
				if outBytes, err = scene.AppendGLBMorphTargets(outBytes, morphs.Names, morphs.Targets); err != nil {
					return err
				}
			}
		default:
			doc.Diagnostics = append(doc.Diagnostics, sculptFormatDrops(sc, field, format, paint)...)
			var eds []diag.Diagnostic
			outBytes, _, sidecars, eds, err = encodeMeshFile(sc.Built, format, inPath, out, scene.SolidOptions{Name: sdoc.Name, MaterialNames: sculptMaterialNames(sc, paint)})
			if err != nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, eds...)
			if diag.HasErrors(eds) {
				diag.Sort(doc.Diagnostics)
				return a.finish(asJSON, &doc, &doc.result)
			}
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := media.WriteFile(out, outBytes); err != nil {
			return err
		}
		if doc.Sidecars, err = writeMeshFiles(out, sidecars); err != nil {
			return err
		}

		doc.File = out
		doc.Format = format
		doc.Bytes = len(outBytes)
		doc.SampledTriangles = rep.BeforeTriangles
		if sampled >= 0 {
			doc.SampledTriangles = sampled
		}
		doc.Triangles = rep.AfterTriangles
		doc.Vertices = rep.AfterVertices
		doc.UVCharts = rep.UVCharts
		doc.Topology = scene.AnalyzeTopology(sc)
		if wb, ok, _ := scene.TargetBounds(sc.Built, ""); ok {
			doc.Bounds = &scene.Box{
				Min: scene.Vec{round4(wb.Min.X), round4(wb.Min.Y), round4(wb.Min.Z)},
				Max: scene.Vec{round4(wb.Max.X), round4(wb.Max.Y), round4(wb.Max.Z)},
			}
			if preview != "" {
				// Owners are read at rest, where the field the mesh came from has them.
				var ids [][]int32
				var legend []scene.SculptLegendEntry
				if previewBy != "" {
					if ids, legend, err = own.View(sc, field, rep.Transform, raw, previewBy); err != nil {
						return err
					}
				}
				if previewShapeIdx >= 0 {
					// The camera frames the mesh at rest, so previews of different shapes line up.
					morphs.Apply(sc, previewShapeIdx, 1)
					doc.PreviewShape = previewShape
				}
				aspect := float32(prevSz.W) / float32(prevSz.H)
				cam := scene.OrbitCamera(wb, 32, 22, 0, 38, aspect)
				switch {
				case viewPreset != "":
					if cam, err = scene.ViewCamera(wb, viewPreset, aspect); err != nil {
						return err
					}
				case view != "":
					cam = scene.OrbitCamera(wb, viewAz, viewEl, 0, 38, aspect)
				}
				var img *image.RGBA
				if previewBy == "" {
					if fast {
						img, _, _ = render.FastPreview(sc.Built, cam, render.FastPreviewOptions{
							W:       prevSz.W,
							H:       prevSz.H,
							Shading: render.ShadingMatcap,
							Matcap:  render.MatcapClay,
						})
						doc.Fast = true
					} else {
						img, _ = render.RenderMatcap(sc.Built, cam, prevSz.W, prevSz.H, image.Rect(0, 0, prevSz.W, prevSz.H), render.MatcapClay)
					}
				} else {
					img, _ = render.RenderTinted(sc.Built, cam, prevSz.W, prevSz.H, image.Rect(0, 0, prevSz.W, prevSz.H), func(_, p, _ int, idx [3]int) [3]uint8 {
						return scene.SculptOwnerRGB(int(majorityOwner(ids[p], idx)))
					})
					placeLegend(sc, cam, prevSz, ids, legend)
					doc.Legend = strings.TrimSuffix(preview, filepath.Ext(preview)) + ".legend.json"
					lb, err := json.MarshalIndent(sculptLegend{By: previewBy, View: view, Preview: preview, Width: prevSz.W, Height: prevSz.H, Owners: legend}, "", "  ")
					if err != nil {
						return err
					}
					if err := media.WriteFile(doc.Legend, append(lb, '\n')); err != nil {
						return err
					}
				}
				if err := writePNGFile(preview, img); err != nil {
					return err
				}
				doc.Preview = preview
			}
		}

		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%d triangles, %d bytes)\n", out, doc.Triangles, doc.Bytes)
			if doc.Preview != "" {
				fmt.Fprintln(a.stdout, doc.Preview)
			}
			if doc.Legend != "" {
				fmt.Fprintln(a.stdout, doc.Legend)
			}
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

// parseSculptView reads a sculpt -view: a viewpoint preset, side naming the right view, or az,el in degrees for the studio camera's orbit.
func parseSculptView(s string) (preset string, az, el float32, err error) {
	if !strings.Contains(s, ",") {
		if s == "side" {
			return scene.ViewRight, 0, 0, nil
		}
		if !scene.ValidView(s) {
			return "", 0, 0, usagef("-view must be front, back, right, side, left, top, bottom, iso or az,el in degrees, got %q", s)
		}
		return s, 0, 0, nil
	}
	parts := strings.Split(s, ",")
	if len(parts) != 2 {
		return "", 0, 0, usagef("-view expects a preset or az,el in degrees, got %q", s)
	}
	a, e1 := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	e, e2 := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if e1 != nil || e2 != nil || math.IsNaN(a) || math.IsInf(a, 0) || math.IsNaN(e) || math.IsInf(e, 0) {
		return "", 0, 0, usagef("-view angles must be finite numbers, got %q", s)
	}
	if e < -89 || e > 89 {
		return "", 0, 0, usagef("-view elevation must be between -89 and 89 degrees, got %v", e)
	}
	return "", float32(a), float32(e), nil
}

// sculptLegend is the <preview>.legend.json of a -preview-by preview.
type sculptLegend struct {
	By      string                    `json:"by"`
	View    string                    `json:"view,omitempty"`
	Preview string                    `json:"preview"`
	Width   int                       `json:"width"`
	Height  int                       `json:"height"`
	Owners  []scene.SculptLegendEntry `json:"owners"`
}

// majorityOwner is the owner of a triangle whose vertices idx have the owners ids: the one two vertices share, else the first vertex's, so the preview's colour boundaries follow triangle edges.
func majorityOwner(ids []int32, idx [3]int) int32 {
	a, b, c := ids[idx[0]], ids[idx[1]], ids[idx[2]]
	if b == c && a != b {
		return b
	}
	return a
}

// placeLegend sets each legend entry's screen centroid: the mean position, in pixels of the sz preview through cam, of the vertices it owns that lie in front of the camera, rounded to a tenth of a pixel.
func placeLegend(sc *scene.Scene, cam *scene3d.Camera, sz size, ids [][]int32, legend []scene.SculptLegendEntry) {
	type acc struct {
		x, y float64
		n    int
	}
	sums := map[int32]*acc{}
	vp := cam.ViewProj()
	d := sc.Built.Drawables[0]
	wm := d.Node.WorldMatrix()
	for p := range d.Parts {
		for v, pos := range d.Parts[p].Mesh.Positions {
			c := vp.MulVec4(wm.TransformPoint(pos).Vec4(1))
			if c.W <= 1e-6 {
				continue
			}
			a := sums[ids[p][v]]
			if a == nil {
				a = &acc{}
				sums[ids[p][v]] = a
			}
			a.x += (float64(c.X/c.W) + 1) * 0.5 * float64(sz.W)
			a.y += (1 - float64(c.Y/c.W)) * 0.5 * float64(sz.H)
			a.n++
		}
	}
	for k := range legend {
		if a := sums[int32(legend[k].ID)]; a != nil && a.n > 0 {
			legend[k].ScreenCentroid = [2]float64{math.Round(a.x/float64(a.n)*10) / 10, math.Round(a.y/float64(a.n)*10) / 10}
		}
	}
}

// sculptMaterialNames names the materials of a sculpt PaintSculpt split into one part per material after the sculpt's materials, or is nil when it did not split it.
func sculptMaterialNames(sc *scene.Scene, paint scene.SculptPaint) map[uint32]string {
	if paint.GLBMaterialNames == nil || len(sc.Built.Drawables) != 1 || len(sc.Built.Drawables[0].Parts) != len(paint.Materials) {
		return nil
	}
	names := map[uint32]string{}
	for i, p := range sc.Built.Drawables[0].Parts {
		names[p.MaterialID] = paint.Materials[i].Name
	}
	return names
}

// sculptFormatDrops warns, with export-attribute-dropped, about the blended vertex colours, the several materials, the baked PBR settings and the skin a sculpt has that an .obj, .stl, .3mf or .step output cannot carry.
func sculptFormatDrops(sc *scene.Scene, field *scene.SculptField, format string, paint scene.SculptPaint) []diag.Diagnostic {
	var out []diag.Diagnostic
	add := func(object, what string) {
		out = append(out, diag.Diagnostic{
			Severity: diag.Warning,
			Code:     diag.CodeExportAttributeDropped,
			Stage:    diag.StageExport,
			Object:   object,
			Message:  fmt.Sprintf("%s: the %s output drops %s", object, format, what),
			Fix:      "write .glb to keep the sculpt's colours, materials, baked maps and bones",
		})
	}
	for _, dr := range scene.MeshFormatDrops(sc.Built, format) {
		add(dr.Object, dr.What)
	}
	if len(paint.Materials) > 1 && (format != "obj" || sculptMaterialNames(sc, paint) == nil) {
		names := make([]string, len(paint.Materials))
		for i, m := range paint.Materials {
			names[i] = m.Name
		}
		add(sc.Built.Drawables[0].Object, "the materials "+strings.Join(names, ", ")+"; the surface is written as one mesh")
	}
	var pbrMaps []string
	if field != nil && field.HasAOSettings() {
		pbrMaps = append(pbrMaps, "ambient occlusion")
	}
	if field != nil && field.HasORMSettings() {
		pbrMaps = append(pbrMaps, "metallic-roughness (ORM)")
	}
	if len(pbrMaps) > 0 {
		add(sc.Built.Drawables[0].Object, "the baked "+strings.Join(pbrMaps, " and ")+" map settings")
	}
	return out
}

// parseTextureSize validates the value v of a texture-size flag (-color-texture, -normal-map, -ao-map or -orm-map) and returns its size in texels, or 0 for auto and off.
func parseTextureSize(name, v string) (int, error) {
	switch v {
	case "auto", "off":
		return 0, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 64 || n > 2048 || n&(n-1) != 0 {
		return 0, usagef("%s must be auto, off or a power of two from 64 to 2048, got %q", name, v)
	}
	return n, nil
}
