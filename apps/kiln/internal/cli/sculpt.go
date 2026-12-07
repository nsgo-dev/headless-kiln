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

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

var sculptCommand = &command{
	name:    "sculpt",
	args:    "<file.sculpt.yaml>",
	summary: "Generate a watertight organic 3D mesh from a declarative SDF / metaball smooth-blend YAML file and export to .glb, .obj or .stl",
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

		mat, err := sculptMaterial(&sdoc)
		if err != nil {
			doc.Diagnostics = []diag.Diagnostic{scene.SculptDiagnostic(inPath, raw, err)}
			return a.finish(asJSON, &doc, &doc.result)
		}
		mesh, _, err := scene.BuildSculptMesh(&sdoc, resolution)
		if err != nil {
			doc.Diagnostics = []diag.Diagnostic{scene.SculptDiagnostic(inPath, raw, err)}
			return a.finish(asJSON, &doc, &doc.result)
		}

		sc := scene.WrapSculptAsScene(sdoc.Name, mesh, mat)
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

		var outBytes []byte
		switch format {
		case "glb":
			var buf bytes.Buffer
			if err := scenemodel.ExportGLB(sc.Built, &buf, scenemodel.ExportOptions{Flatten: true}); err != nil {
				return err
			}
			outBytes = buf.Bytes()
		case "obj":
			outBytes, _, err = scene.EncodeOBJ(sc.Built)
			if err != nil {
				return err
			}
		case "stl":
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

// sculptMaterial builds the sculpt's material from its color, roughness and metallic keys. A bad value is a *scene.SculptFieldError, so it is reported on its line like any other sculpt file problem rather than as a command-line usage error.
func sculptMaterial(sdoc *scene.SculptDoc) (scenemodel.Material, error) {
	mat := scenemodel.Material{
		BaseColor: math3d.Vec4{X: 0.72, Y: 0.70, Z: 0.68, W: 1},
		Roughness: 0.55,
		Metallic:  0.0,
	}
	if strings.TrimSpace(sdoc.Color) != "" {
		col, err := parseNamedHexColor("color", sdoc.Color)
		if err != nil {
			return mat, &scene.SculptFieldError{Field: "color", Msg: fmt.Sprintf("must be an sRGB '#rrggbb', got %q", sdoc.Color)}
		}
		mat.BaseColor = math3d.Vec4{
			X: srgbByteToLinear(col.R),
			Y: srgbByteToLinear(col.G),
			Z: srgbByteToLinear(col.B),
			W: 1,
		}
	}
	for _, f := range []struct {
		key string
		v   *float64
		dst *float32
	}{{"roughness", sdoc.Roughness, &mat.Roughness}, {"metallic", sdoc.Metallic, &mat.Metallic}} {
		if f.v == nil {
			continue
		}
		if !(*f.v >= 0 && *f.v <= 1) {
			return mat, &scene.SculptFieldError{Field: f.key, Msg: fmt.Sprintf("must be between 0 and 1, got %v", *f.v)}
		}
		*f.dst = float32(*f.v)
	}
	return mat, nil
}
