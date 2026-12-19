package cli

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authorseamrepair"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/fbx/scenefbx"
)

var displaceCommand = &command{
	name:    "displace",
	args:    "<model.glb|.gltf|.obj|.stl|scene.yaml>",
	summary: "Displace mesh vertices with procedural 3D noise (fbm, ridged, voronoi, wave, cellular) or a PNG heightmap texture while keeping UV seams watertight",
	define:  defineDisplace,
}

type displaceResult struct {
	result
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authorseamrepair.DisplaceReport
}

func defineDisplace(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		noiseStr      string
		texturePath   string
		strength      float64
		midlevel      float64
		scale         float64
		octaves       int
		uvScale       float64
		directionStr  string
		pinBoundaries bool
		recalcNormals bool
		hardAngleDeg  float64
		seed          int64
		out           string
		asJSON        bool
	)
	fs.StringVar(&noiseStr, "noise", string(authorseamrepair.DisplaceNoiseFBM), "procedural 3D noise `mode`: fbm, ridged, voronoi, wave or cellular")
	fs.StringVar(&texturePath, "texture", "", "external PNG heightmap `file` sampled in UV space (TEXCOORD_0, Rec.709 luminance); mutually exclusive with -noise")
	fs.Float64Var(&strength, "strength", authorseamrepair.DefaultDisplaceStrength, "displacement amplitude in `metres`")
	fs.Float64Var(&midlevel, "midlevel", authorseamrepair.DefaultDisplaceMidlevel, "neutral height `value` in [0, 1] producing zero displacement (< carves inward, > pushes outward)")
	fs.Float64Var(&scale, "scale", authorseamrepair.DefaultDisplaceScale, "spatial `frequency` for procedural 3D noise (> 0)")
	fs.IntVar(&octaves, "octaves", authorseamrepair.DefaultDisplaceOctaves, "octave `count` for procedural 3D noise (1-16)")
	fs.Float64Var(&uvScale, "uv-scale", authorseamrepair.DefaultDisplaceUVScale, "UV tiling `scale` for -texture heightmap sampling (> 0)")
	fs.StringVar(&directionStr, "direction", string(authorseamrepair.DisplaceDirNormal), "displacement `direction`: normal, x, y, z or radial")
	fs.BoolVar(&pinBoundaries, "pin-boundaries", false, "keep open mesh boundary edges fixed at their original positions")
	fs.BoolVar(&recalcNormals, "recalc-normals", true, "recompute unit normals and glTF tangents after displacement")
	fs.Float64Var(&hardAngleDeg, "hard-angle", authorseamrepair.DefaultDisplaceHardAngleDeg, "dihedral crease angle threshold in `degrees` (0-180) for -recalc-normals")
	fs.Int64Var(&seed, "seed", authorseamrepair.DefaultDisplaceSeed, "deterministic `seed` for procedural 3D noise")
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+meshFormatExts+" (default out/<name>-displace.glb)")
	fbxSmoothing := defineFBXSmoothing(fs)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("displace takes one model or scene file, got %d arguments", len(args))
		}

		setFlags := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			setFlags[f.Name] = true
		})

		if setFlags["noise"] && strings.TrimSpace(texturePath) != "" {
			return usagef("-noise and -texture are mutually exclusive")
		}

		noiseMode, err := authorseamrepair.ParseDisplaceNoise(noiseStr)
		if err != nil {
			return usagef("-noise: %v", err)
		}
		dir, err := authorseamrepair.ParseDisplaceDirection(directionStr)
		if err != nil {
			return usagef("-direction: %v", err)
		}
		if math.IsNaN(strength) || math.IsInf(strength, 0) {
			return usagef("-strength must be finite, got %v", strength)
		}
		if math.IsNaN(midlevel) || math.IsInf(midlevel, 0) || midlevel < 0 || midlevel > 1 {
			return usagef("-midlevel must be in [0, 1], got %v", midlevel)
		}
		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return usagef("-scale must be > 0, got %v", scale)
		}
		if octaves < 1 || octaves > 16 {
			return usagef("-octaves must be between 1 and 16, got %d", octaves)
		}
		if math.IsNaN(uvScale) || math.IsInf(uvScale, 0) || uvScale <= 0 {
			return usagef("-uv-scale must be > 0, got %v", uvScale)
		}
		if math.IsNaN(hardAngleDeg) || math.IsInf(hardAngleDeg, 0) || hardAngleDeg < 0 || hardAngleDeg > 180 {
			return usagef("-hard-angle must be in [0, 180], got %v", hardAngleDeg)
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !isMeshModel(inPath) {
			stem = sceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-displace.glb")
		}
		format, ok := meshFormat(out)
		if !ok {
			return usagef("-o %q must end with %s", out, meshFormatExts)
		}

		doc := displaceResult{
			result: result{Version: jsonVersion, Command: "displace"},
			Input:  inPath,
			Format: format,
		}

		sc, ds, err := loadMeshInput(inPath)
		if err != nil && sc == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}

		rep, err := authorseamrepair.DisplaceBuilt(sc.Built, authorseamrepair.DisplaceOptions{
			Noise:            noiseMode,
			TexturePath:      texturePath,
			Strength:         strength,
			StrengthSet:      true,
			Midlevel:         midlevel,
			MidlevelSet:      true,
			Scale:            scale,
			ScaleSet:         true,
			Octaves:          octaves,
			UVScale:          uvScale,
			UVScaleSet:       true,
			Direction:        dir,
			PinBoundaries:    pinBoundaries,
			RecalcNormals:    recalcNormals,
			RecalcNormalsSet: true,
			HardAngleDeg:     hardAngleDeg,
			HardAngleSet:     true,
			Seed:             seed,
			SeedSet:          true,
		})
		if err != nil {
			return err
		}
		doc.DisplaceReport = rep

		var outBytes []byte
		var sidecars []sceneexportmesh.MeshFile
		switch format {
		case "glb":
			var modelAnims []scenemodel.GLBAnimation
			clips, _ := scenefbx.ModelClips(sc.Built, 30)
			for _, mc := range clips {
				modelAnims = append(modelAnims, mc.Animation)
			}
			outBytes, _, err = sceneexportglb.ExportGLB(sc.Built, modelAnims)
			if err != nil {
				return err
			}
		default:
			var eds []diag.Diagnostic
			outBytes, _, sidecars, eds, err = encodeMeshFile(sc.Built, format, inPath, out, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: stem})
			if err != nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, eds...)
			diag.Sort(doc.Diagnostics)
			if diag.HasErrors(eds) {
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
		doc.Bytes = len(outBytes)

		if !asJSON {
			fmt.Fprintf(a.stdout,
				"%s (source=%s dir=%s moved=%d/%d offset=[%.4f, %.4f] mean=%.4fm, %d bytes)\n",
				out, rep.Source, rep.Direction, rep.VerticesMoved, rep.VerticesTotal, rep.MinOffset, rep.MaxOffset, rep.MeanAbsOffset, doc.Bytes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
