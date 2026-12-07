package cli

import (
	"bytes"
	"flag"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

var sculptCommand = &command{
	name:    "sculpt",
	args:    "<file.sculpt.yaml>",
	summary: "Generate a watertight organic 3D mesh, optionally skinned to bones, from a declarative SDF / metaball smooth-blend YAML file and export to .glb, .obj or .stl",
	define:  defineSculpt,
}

type sculptResult struct {
	result
	Input     string                        `json:"input"`
	File      string                        `json:"file,omitempty"`
	Format    string                        `json:"format,omitempty"`
	Preview   string                        `json:"preview,omitempty"`
	Bytes     int                           `json:"bytes,omitempty"`
	Triangles int                           `json:"triangles"`
	Vertices  int                           `json:"vertices"`
	UVCharts  int                           `json:"uvCharts,omitempty"`
	Bounds    *scene.Box                    `json:"bounds,omitempty"`
	Topology  map[string]scene.TopologyInfo `json:"topology,omitempty"`
	// Materials lists the materials the mesh uses, with the triangles each covers: one per part in a .glb, while an .obj or .stl stays one mesh.
	Materials []scene.SculptMaterialUse `json:"materials,omitempty"`
	// VertexColors reports whether the mesh carries blended per-vertex colours.
	VertexColors bool `json:"vertexColors"`
	// Bones lists the skeleton the mesh is skinned to, in file order, with the vertices each bone influences; MaxInfluences is the most bones weighting one vertex.
	Bones         []scene.SculptBoneInfo `json:"bones,omitempty"`
	MaxInfluences int                    `json:"maxInfluences,omitempty"`
}

func defineSculpt(a *app, fs *flag.FlagSet) func(args []string) error {
	prevSz := size{W: 480, H: 480}
	var (
		out           string
		preview       string
		resolution    int
		smoothIters   int
		decimate      float64
		targetTris    int
		unwrapUV      bool
		center        bool
		ground        bool
		normalizeSize float64
		asJSON        bool
	)
	fs.StringVar(&out, "o", "", "output mesh `file` ending in .glb, .obj or .stl (default out/<name>.glb)")
	fs.StringVar(&preview, "preview", "", "optional studio MatCap/clay preview PNG `file` to render immediately")
	fs.Var(&prevSz, "size", "preview PNG size `WxH` (used with -preview)")
	fs.IntVar(&resolution, "resolution", 0, "override voxel grid `resolution` along the longest axis (12-160; 0 uses file value or 48)")
	fs.IntVar(&smoothIters, "smooth", 2, "post-extraction Taubin smoothing iterations `N` (0-50)")
	fs.Float64Var(&decimate, "decimate", 0, "optional QEM decimation target triangle `ratio` in (0, 1) (excludes -target-tris)")
	fs.IntVar(&targetTris, "target-tris", 0, "optional QEM decimation target triangle count `N` (excludes -decimate)")
	fs.BoolVar(&unwrapUV, "unwrap-uv", false, "generate non-overlapping planar UV charts on the sculpted mesh")
	fs.BoolVar(&center, "center", false, "center sculpted geometry at X=0, Z=0 (and Y=0 unless -ground)")
	fs.BoolVar(&ground, "ground", false, "shift sculpted geometry vertically so minY == 0")
	fs.Float64Var(&normalizeSize, "normalize-size", 0, "uniformly scale sculpted geometry so its largest dimension equals `metres`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if len(args) != 1 {
			return usagef("sculpt takes one *.sculpt.yaml file, got %d arguments", len(args))
		}
		if resolution != 0 && (resolution < 12 || resolution > 160) {
			return usagef("-resolution must be between 12 and 160, got %d", resolution)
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
		ext := strings.ToLower(filepath.Ext(out))
		var format string
		switch ext {
		case ".glb":
			format = "glb"
		case ".obj":
			format = "obj"
		case ".stl":
			format = "stl"
		default:
			return usagef("-o %q must end with .glb, .obj or .stl", out)
		}

		field, err := scene.CompileSculpt(&sdoc, resolution)
		if err != nil {
			doc.Diagnostics = []diag.Diagnostic{scene.SculptDiagnostic(inPath, raw, err)}
			return a.finish(asJSON, &doc, &doc.result)
		}
		mesh, _, err := field.Polygonize()
		if err != nil {
			doc.Diagnostics = []diag.Diagnostic{scene.SculptDiagnostic(inPath, raw, err)}
			return a.finish(asJSON, &doc, &doc.result)
		}

		sc := scene.WrapSculptAsScene(sdoc.Name, []scenemodel.Part{{Mesh: mesh, Material: field.BaseMaterial()}})
		rep, err := scene.ApplyMeshModifiers(sc.Built, scene.MeshProcessOptions{
			DecimateRatio:   float32(decimate),
			TargetTriangles: targetTris,
			Organic: scene.OrganicDeformOptions{
				SmoothIterations: smoothIters,
			},
			UnwrapUV:      unwrapUV,
			Center:        center,
			Ground:        ground,
			NormalizeSize: float32(normalizeSize),
		})
		if err != nil {
			return err
		}
		// Colours and materials are evaluated on the final vertices, after the modifiers that move and re-create them. Only .glb carries materials; .obj and .stl stay one welded mesh so the file is watertight by index.
		paint, err := scene.PaintSculpt(sc, field, rep.Transform, format == "glb")
		if err != nil {
			return err
		}
		doc.Materials = paint.Materials
		doc.VertexColors = paint.VertexColors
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

		var outBytes []byte
		switch format {
		case "glb":
			if scene.NeedsFullGLBExport(sc.Built) {
				// Workaround for https://github.com/nsgo-dev/nsgo-game/issues/3594: upstream's exporter writes no glTF skins.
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
		case "obj":
			doc.Diagnostics = append(doc.Diagnostics, sculptFormatDrops(sc, format, paint)...)
			outBytes, _, err = scene.EncodeOBJ(sc.Built)
			if err != nil {
				return err
			}
		case "stl":
			doc.Diagnostics = append(doc.Diagnostics, sculptFormatDrops(sc, format, paint)...)
			outBytes, _, err = scene.EncodeSTL(sc.Built)
			if err != nil {
				return err
			}
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := media.WriteFile(out, outBytes); err != nil {
			return err
		}

		doc.File = out
		doc.Format = format
		doc.Bytes = len(outBytes)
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
				cam := scene.OrbitCamera(wb, 32, 22, 0, 38, float32(prevSz.W)/float32(prevSz.H))
				img, _ := render.RenderMatcap(sc.Built, cam, prevSz.W, prevSz.H, image.Rect(0, 0, prevSz.W, prevSz.H), render.MatcapClay)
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
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

// sculptFormatDrops warns, with export-attribute-dropped, about the blended vertex colours, the several materials and the skin a sculpt has that an .obj or .stl output cannot carry.
func sculptFormatDrops(sc *scene.Scene, format string, paint scene.SculptPaint) []diag.Diagnostic {
	var out []diag.Diagnostic
	add := func(object, what string) {
		out = append(out, diag.Diagnostic{
			Severity: diag.Warning,
			Code:     diag.CodeExportAttributeDropped,
			Stage:    diag.StageExport,
			Object:   object,
			Message:  fmt.Sprintf("%s: the %s output drops %s", object, format, what),
			Fix:      "write .glb to keep the sculpt's colours, materials and bones",
		})
	}
	for _, dr := range scene.MeshFormatDrops(sc.Built) {
		add(dr.Object, dr.What)
	}
	if len(paint.Materials) > 1 {
		names := make([]string, len(paint.Materials))
		for i, m := range paint.Materials {
			names[i] = m.Name
		}
		add(sc.Built.Drawables[0].Object, "the materials "+strings.Join(names, ", ")+"; the surface is written as one mesh")
	}
	return out
}
