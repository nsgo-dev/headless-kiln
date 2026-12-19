package cli

import (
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

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scenetopology"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sculpt/scenesculpt"
)

var sculptCommand = &command{
	name:    "sculpt",
	args:    "<file.sculpt.yaml>",
	summary: "Generate a watertight organic 3D mesh, optionally skinned to bones, from a declarative SDF / metaball smooth-blend YAML file and export to .glb, .obj, .stl, .3mf, .step, .fbx or USD",
	define:  defineSculpt,
}

type sculptResult struct {
	result
	Input string `json:"input"`
	// Params and Seed are the file's params and seed the mesh was built with, after -param and -seed.
	Params map[string]float64 `json:"params,omitempty"`
	Seed   int64              `json:"seed,omitempty"`
	File   string             `json:"file,omitempty"`
	// Sidecars are the files an .obj, .fbx or .usda output references, written beside it: an .obj's material library and base colour maps, and the baked maps of an .fbx or .usda.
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
	FeatureVertices int                                   `json:"featureVertices,omitempty"`
	UVCharts        int                                   `json:"uvCharts,omitempty"`
	Bounds          *scenecore4.Box                       `json:"bounds,omitempty"`
	Topology        map[string]scenetopology.TopologyInfo `json:"topology,omitempty"`
	// Materials lists the materials the mesh uses, with the triangles each covers: one per part in a .glb, .fbx or USD file, while the other formats stay one mesh.
	Materials []scenesculpt.SculptMaterialUse `json:"materials,omitempty"`
	// Paints lists every paint primitive (op: paint) with the final vertices it colours.
	Paints []scenesculpt.SculptPaintUse `json:"paints,omitempty"`
	// Snaps lists every anchor surface snapping moved (a primitive's pos, a capsule's a, a tube point's pos) with where it ended up in sculpt space and how far it moved, so a scene can place things against the surface.
	Snaps []scenesculpt.SculptSnapUse `json:"snaps,omitempty"`
	// Frames lists the sculpt's local frames in file order, each with its world transform in sculpt space (a column-major 4x4 matrix) with Pose, the -pose applied, if any.
	Frames []scenesculpt.SculptFrameInfo `json:"frames,omitempty"`
	Pose   string                        `json:"pose,omitempty"`
	// VertexColors reports whether the mesh carries blended per-vertex colours; it is false when they were baked into ColorTexture instead.
	VertexColors bool `json:"vertexColors"`
	// ColorTexture reports the base-colour texture the blended colours were baked into, with -color-texture.
	ColorTexture *scenesculpt.SculptColorTexture `json:"colorTexture,omitempty"`
	// NormalMap reports the tangent-space normal map the detail was baked into, with -normal-map.
	NormalMap *scenesculpt.SculptNormalMap `json:"normalMap,omitempty"`
	// AOMap reports the SDF ambient-occlusion map baked with -ao-map or packed into -orm-map.
	AOMap *scenesculpt.SculptAOMap `json:"aoMap,omitempty"`
	// ORMMap reports the packed occlusion/roughness/metallic map baked with -orm-map.
	ORMMap *scenesculpt.SculptORMMap `json:"ormMap,omitempty"`
	// Bones lists the skeleton the mesh is skinned to, in file order, with the vertices each bone influences; MaxInfluences is the most bones weighting one vertex.
	Bones         []scenesculpt.SculptBoneInfo `json:"bones,omitempty"`
	MaxInfluences int                          `json:"maxInfluences,omitempty"`
	// Owners lists every primitive (each copy of a repeated one) with the share of the final mesh's vertices it owns, the largest of its shape weights; a primitive owning none is also a sculpt-primitive-buried note.
	Owners []scenesculpt.SculptOwnerUse `json:"owners,omitempty"`
	// Shells lists the separate shells (groups with surface: separate), in group declaration order and then member order, each with its own grid, triangles and area; Resolution, Voxel and SampledTriangles above are the main solid's grid and every surface's triangles together, and MainSurface the main solid's own triangles and area when there are shells.
	Shells      []scenesculpt.SculptShellInfo  `json:"shells,omitempty"`
	MainSurface *scenesculpt.SculptSurfaceInfo `json:"mainSurface,omitempty"`
	// Shapes lists the file's shapes, in file order, each written as the morph target of its name: the vertices it moves and how far, and what kiln found wrong with it. PreviewShape is the shape the -preview shows at full weight.
	Shapes       []scenesculpt.SculptShapeInfo `json:"shapes,omitempty"`
	PreviewShape string                        `json:"previewShape,omitempty"`
}

func defineSculpt(a *app, fs *flag.FlagSet) func(args []string) error {
	prevSz := size{W: 480, H: 480}
	def := defaultSculptOptions()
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
		vars          modelVars
	)
	fs.Var(&vars.params, "param", paramUsage)
	fs.Var(&vars.seed, "seed", seedUsage)
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+meshFormatExts+" (default out/<name>.glb)")
	fbxSmoothing := defineFBXSmoothing(fs)
	fs.StringVar(&preview, "preview", "", "optional studio MatCap/clay preview PNG `file` to render immediately")
	fs.BoolVar(&fast, "fast", false, "use the multi-core CPU fast preview rasterizer for -preview")
	fs.StringVar(&previewBy, "preview-by", "", "colour the -preview by the `owner` of each vertex, primitive, group, material or bone, from a fixed palette, and write a legend next to it, its name ending .legend.json in place of .png, naming each colour with its source line, vertex share and place in the image")
	fs.StringVar(&view, "view", "", "look at the -preview from the `preset` front, back, right (or side), left, top, bottom (orthographic) or iso, or from az,el in degrees (azimuth 0 = +Z, 90 = +X; elevation -89 to 89), instead of the studio camera at 32,22")
	fs.Var(&prevSz, "size", "preview PNG size `WxH` (used with -preview)")
	fs.StringVar(&previewShape, "preview-shape", "", "draw the -preview with the shape `name` from the file's shapes at full weight; the file still writes every shape at weight 0")
	fs.StringVar(&pose, "pose", "", "apply the pose `name` from the file's poses, which replaces the pos and rot of the frames it lists")
	fs.IntVar(&resolution, "resolution", 0, "override voxel grid `resolution` along the longest axis (12-1024; 0 uses file value or 48)")
	fs.IntVar(&smoothIters, "smooth", def.Smooth, "post-extraction Taubin smoothing iterations `N` (0-50) of the main surface; a separate group's shells take the group's smooth")
	fs.Float64Var(&decimate, "decimate", 0, "optional QEM decimation target triangle `ratio` in (0, 1), instead of the file's triangles (excludes -target-tris)")
	fs.IntVar(&targetTris, "target-tris", 0, "optional QEM decimation target triangle count `N`, overriding the file's triangles (excludes -decimate)")
	fs.BoolVar(&unwrapUV, "unwrap-uv", false, "generate non-overlapping planar UV charts on the sculpted mesh")
	fs.BoolVar(&center, "center", false, "center sculpted geometry at X=0, Z=0 (and Y=0 unless -ground)")
	fs.BoolVar(&ground, "ground", false, "shift sculpted geometry vertically so minY == 0")
	fs.Float64Var(&normalizeSize, "normalize-size", 0, "uniformly scale sculpted geometry so its largest dimension equals `metres`")
	fs.StringVar(&colorTexture, "color-texture", def.ColorTexture, "bake the blended colours into a base-colour texture of `size` texels, sampling the sculpt per texel so colour edges stay crisp: auto (512, or up to 2048 while the UV charts do not fit, only when a baked AO or ORM map darkens the colours with aoDarken), off (keep them as vertex colours), or a power of two from 64 to 4096 (forces -unwrap-uv; bakes only when the colours differ)")
	fs.StringVar(&normalMap, "normal-map", def.NormalMap, "bake the surface detail the mesh does not hold, the `layer: normal` detail layers and any finer than the grid, into a tangent-space normal map of `size` texels: auto (1024, or 2048 when the UV charts do not fit or 1024 gives a normal layer fewer than 2 texels across its finest octave, for a .glb, .fbx or USD sculpt with a normal detail layer), off, or a power of two from 64 to 4096 (forces -unwrap-uv; shares the UV atlas and size with -color-texture)")
	fs.StringVar(&aoMap, "ao-map", def.AOMap, "bake deterministic SDF ambient occlusion into an occlusion map (or into the R channel of -orm-map) of `size` texels: auto (512, or up to 2048 while the UV charts do not fit, for a .glb or USD sculpt that sets aoRadius, aoStrength or aoDarken, or when -orm-map bakes), off, or a power of two from 64 to 4096 (forces -unwrap-uv; shares the UV atlas and size with the other baked maps)")
	fs.StringVar(&ormMap, "orm-map", def.ORMMap, "bake a packed occlusion/roughness/metallic (ORM) map of `size` texels, blending per-material roughness and metallic smoothly across colorBlend with optional curvature modulation: auto (512, or up to 2048 while the UV charts do not fit, for a .glb or USD sculpt that sets curvatureRoughness), off, or a power of two from 64 to 4096 (forces -unwrap-uv; shares the UV atlas and size with the other baked maps)")
	fs.Float64Var(&aoRadius, "ao-radius", 0, "override SDF ambient-occlusion marching radius in `metres` (0 uses the file's aoRadius or an automatic radius from the sculpt's size)")
	fs.Float64Var(&aoStrength, "ao-strength", def.AOStrength, "override glTF occlusionTexture `strength` in [0, 1] (-1 uses the file's aoStrength or 1)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if len(args) != 1 {
			return usagef("sculpt takes one *.sculpt.yaml file, got %d arguments", len(args))
		}
		opts := sculptOptions{
			Resolution: resolution, Smooth: smoothIters, Decimate: decimate, TargetTris: targetTris,
			UnwrapUV: unwrapUV, Center: center, Ground: ground, NormalizeSize: normalizeSize,
			ColorTexture: colorTexture, NormalMap: normalMap, AOMap: aoMap, ORMMap: ormMap,
			AORadius: aoRadius, AOStrength: aoStrength, Pose: pose, PreviewShape: previewShape,
			Vars: vars.sceneVars(),
		}
		if err := opts.Validate(); err != nil {
			if ue, ok := errors.AsType[*authorcore.UsageError](err); ok {
				return usagef("%s", ue.Msg)
			}
			return err
		}
		switch previewBy {
		case "", scenesculpt.SculptOwnerPrimitive, scenesculpt.SculptOwnerGroup, scenesculpt.SculptOwnerMaterial, scenesculpt.SculptOwnerBone:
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

		inPath := args[0]
		raw, err := os.ReadFile(inPath)
		if err != nil {
			return err
		}
		doc := sculptResult{
			result: result{Version: jsonVersion, Command: "sculpt"},
			Input:  inPath,
		}
		if out == "" {
			out = filepath.Join("out", sculptStem(inPath)+".glb")
		}
		format, ok := meshFormat(out)
		if !ok {
			return usagef("-o %q must end with %s", out, meshFormatExts)
		}
		opts.Format = format
		if doc.Diagnostics, err = paletteLock(inPath); err != nil || diag.HasErrors(doc.Diagnostics) {
			if err != nil {
				return err
			}
			return a.finish(asJSON, &doc, &doc.result)
		}
		b, err := buildSculpt(inPath, raw, opts, &doc)
		if err != nil {
			return err
		}
		if b == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}
		sc, field, rep, paint, own := b.Scene, b.Field, b.Process, b.Paint, b.Own

		var outBytes []byte
		var sidecars []sceneexportmesh.MeshFile
		switch format {
		case "glb":
			if outBytes, err = authorglb.EncodeSculptGLB(sc); err != nil {
				return err
			}
		default:
			doc.Diagnostics = append(doc.Diagnostics, sculptFormatDrops(sc, field, format, paint)...)
			var eds []diag.Diagnostic
			outBytes, _, sidecars, eds, err = encodeMeshFile(sc.Built, format, inPath, out, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: b.Name, MaterialNames: sculptMaterialNames(sc, paint)})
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
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return err
		}
		if doc.Sidecars, err = writeMeshFiles(out, sidecars); err != nil {
			return err
		}

		doc.File = out
		doc.Format = format
		doc.Bytes = len(outBytes)
		doc.Topology = sceneclothedit2.AnalyzeTopology(sc)
		if wb, ok, _ := scenecore8.TargetBounds(sc.Built, ""); ok {
			doc.Bounds = &scenecore4.Box{
				Min: scenecore2.Vec{round4(wb.Min.X), round4(wb.Min.Y), round4(wb.Min.Z)},
				Max: scenecore2.Vec{round4(wb.Max.X), round4(wb.Max.Y), round4(wb.Max.Z)},
			}
			if preview != "" {
				// Owners are read at rest, where the field the mesh came from has them.
				var ids [][]int32
				var legend []scenesculpt.SculptLegendEntry
				if previewBy != "" {
					if ids, legend, err = own.View(sc, field, rep.Transform, raw, previewBy); err != nil {
						return err
					}
				}
				if b.ShapeIdx >= 0 {
					// The camera frames the mesh at rest, so previews of different shapes line up.
					b.Morphs.Apply(sc, b.ShapeIdx, 1)
					doc.PreviewShape = previewShape
				}
				aspect := float32(prevSz.W) / float32(prevSz.H)
				cam := scenecore7.OrbitCamera(wb, 32, 22, 0, 38, aspect)
				switch {
				case viewPreset != "":
					if cam, err = scenecore7.ViewCamera(wb, viewPreset, aspect); err != nil {
						return err
					}
				case view != "":
					cam = scenecore7.OrbitCamera(wb, viewAz, viewEl, 0, 38, aspect)
				}
				var img *image.RGBA
				if previewBy == "" {
					if fast {
						img, _, _ = renderanime.FastPreview(sc.Built, cam, renderlookdev.FastPreviewOptions{
							W:       prevSz.W,
							H:       prevSz.H,
							Shading: rendercore.ShadingMatcap,
							Matcap:  renderlookdev.MatcapClay,
						})
						doc.Fast = true
					} else {
						img, _ = renderlookdev.RenderMatcap(sc.Built, cam, prevSz.W, prevSz.H, image.Rect(0, 0, prevSz.W, prevSz.H), renderlookdev.MatcapClay)
					}
				} else {
					img, _ = renderlookdev.RenderTinted(sc.Built, cam, prevSz.W, prevSz.H, image.Rect(0, 0, prevSz.W, prevSz.H), func(_, p, _ int, idx [3]int) [3]uint8 {
						return scenesculpt.SculptOwnerRGB(int(majorityOwner(ids[p], idx)))
					})
					placeLegend(sc, cam, prevSz, ids, legend)
					doc.Legend = strings.TrimSuffix(preview, filepath.Ext(preview)) + ".legend.json"
					lb, err := json.MarshalIndent(sculptLegend{By: previewBy, View: view, Preview: preview, Width: prevSz.W, Height: prevSz.H, Owners: legend}, "", "  ")
					if err != nil {
						return err
					}
					if err := mediaexr.WriteFile(doc.Legend, append(lb, '\n')); err != nil {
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
			return scenecore4.ViewRight, 0, 0, nil
		}
		if !scenecore6.ValidView(s) {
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
	By      string                          `json:"by"`
	View    string                          `json:"view,omitempty"`
	Preview string                          `json:"preview"`
	Width   int                             `json:"width"`
	Height  int                             `json:"height"`
	Owners  []scenesculpt.SculptLegendEntry `json:"owners"`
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
func placeLegend(sc *sceneclothedit1.Scene, cam *scene3d.Camera, sz size, ids [][]int32, legend []scenesculpt.SculptLegendEntry) {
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
func sculptMaterialNames(sc *sceneclothedit1.Scene, paint scenesculpt.SculptPaint) map[uint32]string {
	if paint.GLBMaterialNames == nil || len(sc.Built.Drawables) != 1 || len(sc.Built.Drawables[0].Parts) != len(paint.Materials) {
		return nil
	}
	names := map[uint32]string{}
	for i, p := range sc.Built.Drawables[0].Parts {
		names[p.MaterialID] = paint.Materials[i].Name
	}
	return names
}

// sculptFormatDrops warns, with export-attribute-dropped, about the blended vertex colours, the several materials, the baked occlusion and ORM settings and the skin a sculpt has that a format other than .glb cannot carry.
func sculptFormatDrops(sc *sceneclothedit1.Scene, field *sceneclothedit2.SculptField, format string, paint scenesculpt.SculptPaint) []diag.Diagnostic {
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
	for _, dr := range sceneexportmesh.MeshFormatDrops(sc.Built, format) {
		add(dr.Object, dr.What)
	}
	if len(paint.Materials) > 1 && (!sceneexportmesh.FormatKeepsMaterials(format) || sculptMaterialNames(sc, paint) == nil) {
		names := make([]string, len(paint.Materials))
		for i, m := range paint.Materials {
			names[i] = m.Name
		}
		add(sc.Built.Drawables[0].Object, "the materials "+strings.Join(names, ", ")+"; the surface is written as one mesh")
	}
	var pbrMaps []string
	if field != nil && !sceneexportmesh.FormatKeepsORMMaps(format) && field.HasAOSettings() {
		pbrMaps = append(pbrMaps, "ambient occlusion")
	}
	if field != nil && !sceneexportmesh.FormatKeepsORMMaps(format) && field.HasORMSettings() {
		pbrMaps = append(pbrMaps, "metallic-roughness (ORM)")
	}
	if len(pbrMaps) > 0 {
		add(sc.Built.Drawables[0].Object, "the baked "+strings.Join(pbrMaps, " and ")+" map settings")
	}
	return out
}
