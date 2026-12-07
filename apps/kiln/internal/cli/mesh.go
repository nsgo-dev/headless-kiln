package cli

import (
	"bytes"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

var meshCommand = &command{
	name:    "mesh",
	args:    "<scene.yaml|model.glb|.gltf|.obj|.stl>",
	summary: "Run geometry modifiers (Loop subdivision, QEM decimation, auto-UV unwrap, center, ground, normalize-size) and export to .glb, .obj or .stl",
	define:  defineMesh,
}

type meshResult struct {
	result
	Input  string `json:"input"`
	File   string `json:"file,omitempty"`
	Format string `json:"format,omitempty"`
	Bytes  int    `json:"bytes,omitempty"`
	scene.MeshProcessReport
	Bounds   *scene.Box                    `json:"bounds,omitempty"`
	Topology map[string]scene.TopologyInfo `json:"topology,omitempty"`
}

func defineMesh(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		out           string
		onlyStr       string
		subdivide     int
		decimate      float64
		targetTris    int
		maxError      float64
		unwrapUV      bool
		center        bool
		ground        bool
		normalizeSize float64
		asJSON        bool
	)
	fs.StringVar(&out, "o", "", "output mesh `file` ending in .glb, .obj or .stl (default out/<name>-processed.glb)")
	fs.StringVar(&onlyStr, "only", "", "comma-separated object `ids` (and descendants) to process from a scene file")
	fs.IntVar(&subdivide, "subdivide", 0, fmt.Sprintf("Loop subdivision levels `N` (1-%d)", render3d.MaxSubdivideLevels))
	fs.Float64Var(&decimate, "decimate", 0, "QEM decimation target triangle `ratio` in (0, 1) (excludes -target-tris)")
	fs.IntVar(&targetTris, "target-tris", 0, "QEM decimation target triangle count `N` per mesh part (excludes -decimate)")
	fs.Float64Var(&maxError, "max-error", 0, "maximum object-space geometric error in `metres` during decimation (0 unlimited)")
	fs.BoolVar(&unwrapUV, "unwrap-uv", false, "generate non-overlapping planar UV charts and replace UVs/UV2s")
	fs.BoolVar(&center, "center", false, "center world-space geometry at X=0, Z=0 (and Y=0 unless -ground)")
	fs.BoolVar(&ground, "ground", false, "shift world-space geometry vertically so minY == 0")
	fs.Float64Var(&normalizeSize, "normalize-size", 0, "uniformly scale geometry so its largest dimension equals `metres`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if len(args) != 1 {
			return usagef("mesh takes one scene or model file, got %d arguments", len(args))
		}
		if subdivide < 0 || subdivide > render3d.MaxSubdivideLevels {
			return usagef("-subdivide must be between 0 and %d, got %d", render3d.MaxSubdivideLevels, subdivide)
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
		if math.IsNaN(maxError) || math.IsInf(maxError, 0) || maxError < 0 {
			return usagef("-max-error must be non-negative, got %v", maxError)
		}
		if math.IsNaN(normalizeSize) || math.IsInf(normalizeSize, 0) || normalizeSize < 0 {
			return usagef("-normalize-size must be non-negative, got %v", normalizeSize)
		}

		inPath := args[0]
		inExt := strings.ToLower(filepath.Ext(inPath))
		if out == "" {
			stem := sceneBase(inPath)
			if inExt == ".glb" || inExt == ".gltf" || inExt == ".obj" || inExt == ".stl" {
				stem = strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
			}
			out = filepath.Join("out", stem+"-processed.glb")
		}
		outExt := strings.ToLower(filepath.Ext(out))
		var format string
		switch outExt {
		case ".glb":
			format = "glb"
		case ".obj":
			format = "obj"
		case ".stl":
			format = "stl"
		default:
			return usagef("-o %q must end with .glb, .obj or .stl", out)
		}

		var (
			sc  *scene.Scene
			ds  []diag.Diagnostic
			err error
		)
		switch inExt {
		case ".glb", ".gltf", ".obj", ".stl":
			if strings.TrimSpace(onlyStr) != "" {
				return usagef("-only applies only to *.scene.yaml inputs")
			}
			absModel, aerr := filepath.Abs(inPath)
			if aerr != nil {
				return aerr
			}
			if _, serr := os.Stat(absModel); serr != nil {
				return serr
			}
			mDir := filepath.Dir(absModel)
			stem := sanitizeFilePart(strings.TrimSuffix(filepath.Base(absModel), filepath.Ext(absModel)))
			wrapperYAML := fmt.Sprintf("version: 4\nname: %s\nlayers:\n  - name: main\n    objects:\n      - id: %s\n        model: %q\n", stem, stem, filepath.Base(absModel))
			sc, ds, err = scene.LoadBytes(filepath.Join(mDir, "_kiln_mesh_wrapper.scene.yaml"), []byte(wrapperYAML), scene.LoadOptions{FS: os.DirFS(mDir)})
		default:
			sc, ds, err = scene.Load(inPath, scene.LoadOptions{})
		}
		if err != nil && sc == nil {
			return err
		}

		doc := meshResult{
			result: result{Version: jsonVersion, Command: "mesh", Diagnostics: ds},
			Input:  inPath,
			Format: format,
		}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}

		onlyIDs, err := parseListFlag("-only", onlyStr)
		if err != nil {
			return err
		}
		restoreVis, err := scene.ApplyVisibility(sc.Built, onlyIDs, nil)
		if err != nil {
			return usagef("%v", err)
		}
		defer restoreVis()

		procRep, err := scene.ApplyMeshModifiers(sc.Built, scene.MeshProcessOptions{
			SubdivideLevels: subdivide,
			DecimateRatio:   float32(decimate),
			TargetTriangles: targetTris,
			MaxError:        float32(maxError),
			UnwrapUV:        unwrapUV,
			Center:          center,
			Ground:          ground,
			NormalizeSize:   float32(normalizeSize),
		})
		if err != nil {
			return err
		}
		doc.MeshProcessReport = procRep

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
		doc.Bytes = len(outBytes)
		if wb, ok, _ := scene.TargetBounds(sc.Built, ""); ok {
			bMin := scene.Vec{round4(wb.Min.X), round4(wb.Min.Y), round4(wb.Min.Z)}
			bMax := scene.Vec{round4(wb.Max.X), round4(wb.Max.Y), round4(wb.Max.Z)}
			doc.Bounds = &scene.Box{Min: bMin, Max: bMax}
		}
		doc.Topology = scene.AnalyzeTopology(sc)

		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%d -> %d triangles, %d bytes)\n", out, procRep.BeforeTriangles, procRep.AfterTriangles, doc.Bytes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
