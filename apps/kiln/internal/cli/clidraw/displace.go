package clidraw

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorseamrepair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var DisplaceCommand = &cliassemble2.Command{
	Name:    "displace",
	Args:    "<model" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Displace mesh vertices with procedural 3D noise (fbm, ridged, voronoi, wave, cellular) or a PNG heightmap texture while keeping UV seams watertight",
	Define:  defineDisplace,
}

type DisplaceResult struct {
	clicore.JSONResult
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authorseamrepair.DisplaceReport
	// GroundOffsetY is how far -keep-grounded moved the result along Y, in metres.
	GroundOffsetY float64 `json:"groundOffsetY,omitempty"`
}

func defineDisplace(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		noiseStr      string
		texturePath   string
		strength      float64
		midlevel      float64
		scale         float64
		octaves       int
		uvScale       float64
		directionStr  string
		channelStr    string
		wrap          bool
		pinBoundaries bool
		pinBottom     bool
		pinMargin     float64
		recalcNormals bool
		hardAngleDeg  float64
		limitsStr     string
		limitAxisStr  string
		keepGrounded  bool
		seed          int64
		out           string
		asJSON        bool
	)
	fs.StringVar(&noiseStr, "noise", string(authorseamrepair.DisplaceNoiseFBM), "procedural 3D noise `mode`: fbm, ridged, voronoi, wave, cellular or turbulence")
	fs.StringVar(&texturePath, "texture", "", "external PNG heightmap `file` sampled in UV space (TEXCOORD_0, Rec.709 luminance); mutually exclusive with -noise")
	fs.Float64Var(&strength, "strength", authorseamrepair.DefaultDisplaceStrength, "displacement amplitude in `metres`")
	fs.Float64Var(&midlevel, "midlevel", authorseamrepair.DefaultDisplaceMidlevel, "neutral height `value` in [0, 1] producing zero displacement (< carves inward, > pushes outward)")
	fs.Float64Var(&scale, "scale", authorseamrepair.DefaultDisplaceScale, "spatial `frequency` for procedural 3D noise (> 0)")
	fs.IntVar(&octaves, "octaves", authorseamrepair.DefaultDisplaceOctaves, "octave `count` for procedural 3D noise (1-16)")
	fs.Float64Var(&uvScale, "uv-scale", authorseamrepair.DefaultDisplaceUVScale, "UV tiling `scale` for -texture heightmap sampling (> 0)")
	fs.StringVar(&channelStr, "channel", string(authorseamrepair.DisplaceChannelLuma), "-texture heightmap `channel`: luma, r, g, b or a")
	fs.BoolVar(&wrap, "wrap", true, "tile the -texture heightmap across UVs outside [0, 1] (false clamps them to its edges)")
	fs.StringVar(&directionStr, "direction", string(authorseamrepair.DisplaceDirNormal), "displacement `direction`: normal, x, y, z or radial")
	fs.BoolVar(&pinBoundaries, "pin-boundaries", false, "keep open mesh boundary edges fixed at their original positions")
	fs.BoolVar(&pinBottom, "pin-bottom", false, "keep the base on the ground: ramp displacement in over the lowest -pin-margin of the height and move no vertex below the lowest Y")
	fs.Float64Var(&pinMargin, "pin-margin", authorseamrepair.DefaultDisplacePinMargin, fmt.Sprintf("height `fraction` (%g-%g) of the -pin-bottom ramp", authorseamrepair.MinDisplacePinMargin, authorseamrepair.MaxDisplacePinMargin))
	fs.BoolVar(&recalcNormals, "recalc-normals", true, "recompute unit normals and glTF tangents after displacement")
	fs.Float64Var(&hardAngleDeg, "hard-angle", authorseamrepair.DefaultDisplaceHardAngleDeg, "dihedral crease angle threshold in `degrees` (0-180) for -recalc-normals")
	fs.Int64Var(&seed, "seed", authorseamrepair.DefaultDisplaceSeed, "deterministic `seed` for procedural 3D noise")
	fs.StringVar(&limitsStr, "limits", "0,1", "normalized `min,max` span in [0, 1] along -limit-axis of the vertices to displace; the others stay put")
	fs.StringVar(&limitAxisStr, "limit-axis", "y", "`axis` of -limits: x, y or z")
	fs.BoolVar(&keepGrounded, "keep-grounded", false, "move the result along Y so its lowest vertex is back at the height the lowest vertex had")
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>-displace.glb)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("displace takes one model or scene file, got %d arguments", len(args))
		}

		setFlags := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			setFlags[f.Name] = true
		})

		if setFlags["noise"] && strings.TrimSpace(texturePath) != "" {
			return clicore.Usagef("-noise and -texture are mutually exclusive")
		}

		noiseMode, err := authorseamrepair.ParseDisplaceNoise(noiseStr)
		if err != nil {
			return clicore.Usagef("-noise: %v", err)
		}
		dir, err := authorseamrepair.ParseDisplaceDirection(directionStr)
		if err != nil {
			return clicore.Usagef("-direction: %v", err)
		}
		if math.IsNaN(strength) || math.IsInf(strength, 0) {
			return clicore.Usagef("-strength must be finite, got %v", strength)
		}
		if math.IsNaN(midlevel) || math.IsInf(midlevel, 0) || midlevel < 0 || midlevel > 1 {
			return clicore.Usagef("-midlevel must be in [0, 1], got %v", midlevel)
		}
		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clicore.Usagef("-scale must be > 0, got %v", scale)
		}
		if octaves < 1 || octaves > 16 {
			return clicore.Usagef("-octaves must be between 1 and 16, got %d", octaves)
		}
		if math.IsNaN(uvScale) || math.IsInf(uvScale, 0) || uvScale <= 0 {
			return clicore.Usagef("-uv-scale must be > 0, got %v", uvScale)
		}
		channel, err := authorseamrepair.ParseDisplaceChannel(channelStr)
		if err != nil {
			return clicore.Usagef("-channel: %v", err)
		}
		if strings.TrimSpace(texturePath) == "" && (setFlags["channel"] || setFlags["wrap"]) {
			return clicore.Usagef("-channel and -wrap sample a -texture heightmap")
		}
		if math.IsNaN(pinMargin) || pinMargin < authorseamrepair.MinDisplacePinMargin || pinMargin > authorseamrepair.MaxDisplacePinMargin {
			return clicore.Usagef("-pin-margin must be in [%g, %g], got %v", authorseamrepair.MinDisplacePinMargin, authorseamrepair.MaxDisplacePinMargin, pinMargin)
		}
		if math.IsNaN(hardAngleDeg) || math.IsInf(hardAngleDeg, 0) || hardAngleDeg < 0 || hardAngleDeg > 180 {
			return clicore.Usagef("-hard-angle must be in [0, 180], got %v", hardAngleDeg)
		}
		span, err := authorcore.ParseAxisSpan(limitAxisStr, limitsStr)
		if err != nil {
			return clicore.Usagef("-limits and -limit-axis: %v", err)
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-displace.glb")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}

		doc := DisplaceResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "displace"},
			Input:      inPath,
			Format:     format,
		}

		sc, ds, err := climesh.LoadMeshInput(inPath)
		if err != nil && sc == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		floorY, grounded := authorseamrepair.BuiltMinY(sc.Built)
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
			Channel:          channel,
			ClampUV:          !wrap,
			Direction:        dir,
			PinBoundaries:    pinBoundaries,
			PinBottom:        pinBottom,
			PinMargin:        pinMargin,
			RecalcNormals:    recalcNormals,
			RecalcNormalsSet: true,
			HardAngleDeg:     hardAngleDeg,
			HardAngleSet:     true,
			Seed:             seed,
			SeedSet:          true,
			Span:             span,
		})
		if err != nil {
			return err
		}
		doc.DisplaceReport = rep
		if keepGrounded && grounded {
			doc.GroundOffsetY = authorseamrepair.GroundBuilt(sc.Built, floorY)
			doc.Bounds.Min[1] += doc.GroundOffsetY
			doc.Bounds.Max[1] += doc.GroundOffsetY
		}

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
			outBytes, _, sidecars, eds, err = clibakemaps.EncodeMeshFile(sc.Built, format, inPath, out, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: stem})
			if err != nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, eds...)
			diag.Sort(doc.Diagnostics)
			if diag.HasErrors(eds) {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
		}

		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return err
		}
		if doc.Sidecars, err = clibakemaps.WriteMeshFiles(out, sidecars); err != nil {
			return err
		}

		doc.File = out
		doc.Bytes = len(outBytes)

		if !asJSON {
			fmt.Fprintf(a.Stdout,
				"%s (source=%s dir=%s moved=%d/%d offset=[%.4f, %.4f] mean=%.4fm, %d bytes)\n",
				out, rep.Source, rep.Direction, rep.VerticesMoved, rep.VerticesTotal, rep.MinOffset, rep.MaxOffset, rep.MeanAbsOffset, doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
