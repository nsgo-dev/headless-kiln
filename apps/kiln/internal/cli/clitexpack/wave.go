package clitexpack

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

var WaveCommand = &cliassemble2.Command{
	Name:    "wave",
	Args:    "<model" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Deform meshes with a Blender-style Wave modifier (radial ripples, linear swells, steepened Gerstner ocean waves, or crossed waves) while keeping UV seams watertight",
	Define:  defineWave,
}

type WaveResult struct {
	clicore.JSONResult
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authorseamrepair.WaveReport
	// GroundOffsetY is how far -keep-grounded moved the result along Y, in metres.
	GroundOffsetY float64 `json:"groundOffsetY,omitempty"`
}

func defineWave(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		modeStr       string
		amplitude     float64
		wavelength    float64
		phase         float64
		damping       float64
		falloffRadius float64
		steepness     float64
		axisStr       string
		dirStr        string
		dirAngleDeg   float64
		originStr     string
		pinBoundaries bool
		recalcNormals bool
		hardAngleDeg  float64
		limitsStr     string
		limitAxisStr  string
		keepGrounded  bool
		out           string
		asJSON        bool
	)
	fs.StringVar(&modeStr, "mode", string(authorseamrepair.WaveModeRadial), "wave propagation `mode`: radial, linear, gerstner or crossed (two linear waves at right angles)")
	fs.Float64Var(&amplitude, "amplitude", authorseamrepair.DefaultWaveAmplitude, "peak wave height in `metres`")
	fs.Float64Var(&wavelength, "wavelength", authorseamrepair.DefaultWaveWavelength, "distance between consecutive crests in `metres` (> 0)")
	fs.Float64Var(&phase, "phase", authorseamrepair.DefaultWavePhase, "phase offset in `radians` for stepping wave frames")
	fs.Float64Var(&damping, "damping", authorseamrepair.DefaultWaveDamping, "exponential distance decay `rate` (>= 0, exp(-damping*d))")
	fs.Float64Var(&falloffRadius, "falloff-radius", authorseamrepair.DefaultWaveFalloffRadius, "smoothstep cutoff `radius` in metres (>= 0, 0 = unlimited)")
	fs.Float64Var(&steepness, "steepness", authorseamrepair.DefaultWaveSteepness, "horizontal crest-pinching `steepness` in [0, 1] for -mode gerstner")
	fs.StringVar(&axisStr, "axis", string(authorseamrepair.WaveAxisY), "displacement `axis`: y, x, z or normal")
	fs.StringVar(&dirStr, "dir", "+x", "travel `direction` for linear, gerstner and crossed modes (+x, -x, z, -z, xz or x,y,z)")
	fs.Float64Var(&dirAngleDeg, "dir-angle", 0, "travel `angle` in degrees within the plane perpendicular to -axis (overrides -dir)")
	fs.StringVar(&originStr, "origin", "", "optional wave source `x,y,z` in metres (default mesh bounding-box center)")
	fs.BoolVar(&pinBoundaries, "pin-boundaries", false, "keep open mesh boundary edges fixed at their original positions")
	fs.BoolVar(&recalcNormals, "recalc-normals", true, "recompute unit normals and glTF tangents after deformation")
	fs.Float64Var(&hardAngleDeg, "hard-angle", authorseamrepair.DefaultWaveHardAngleDeg, "dihedral crease angle threshold in `degrees` (0-180) for -recalc-normals")
	fs.StringVar(&limitsStr, "limits", "0,1", "normalized `min,max` span in [0, 1] along -limit-axis of the vertices to move; the others stay put")
	fs.StringVar(&limitAxisStr, "limit-axis", "y", "`axis` of -limits: x, y or z")
	fs.BoolVar(&keepGrounded, "keep-grounded", false, "move the result along Y so its lowest vertex is back at the height the lowest vertex had")
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>-wave.glb)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("wave takes one model or scene file, got %d arguments", len(args))
		}

		setFlags := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			setFlags[f.Name] = true
		})

		mode, err := authorseamrepair.ParseWaveMode(modeStr)
		if err != nil {
			return clicore.Usagef("-mode: %v", err)
		}
		axis, err := authorseamrepair.ParseWaveAxis(axisStr)
		if err != nil {
			return clicore.Usagef("-axis: %v", err)
		}
		if math.IsNaN(amplitude) || math.IsInf(amplitude, 0) {
			return clicore.Usagef("-amplitude must be finite, got %v", amplitude)
		}
		if math.IsNaN(wavelength) || math.IsInf(wavelength, 0) || wavelength <= 0 {
			return clicore.Usagef("-wavelength must be > 0, got %v", wavelength)
		}
		if math.IsNaN(phase) || math.IsInf(phase, 0) {
			return clicore.Usagef("-phase must be finite, got %v", phase)
		}
		if math.IsNaN(damping) || math.IsInf(damping, 0) || damping < 0 {
			return clicore.Usagef("-damping must be >= 0, got %v", damping)
		}
		if math.IsNaN(falloffRadius) || math.IsInf(falloffRadius, 0) || falloffRadius < 0 {
			return clicore.Usagef("-falloff-radius must be >= 0, got %v", falloffRadius)
		}
		if math.IsNaN(steepness) || math.IsInf(steepness, 0) || steepness < 0 || steepness > 1 {
			return clicore.Usagef("-steepness must be in [0, 1], got %v", steepness)
		}
		if setFlags["dir-angle"] {
			if math.IsNaN(dirAngleDeg) || math.IsInf(dirAngleDeg, 0) {
				return clicore.Usagef("-dir-angle must be finite, got %v", dirAngleDeg)
			}
		} else if _, err := authorseamrepair.ParseWaveDir(dirStr); err != nil {
			return clicore.Usagef("-dir: %v", err)
		}
		var origin [3]float64
		originSet := false
		if strings.TrimSpace(originStr) != "" {
			origin, err = authorseamrepair.ParseWaveOrigin(originStr)
			if err != nil {
				return clicore.Usagef("-origin: %v", err)
			}
			originSet = true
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
			out = filepath.Join("out", stem+"-wave.glb")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}

		doc := WaveResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "wave"},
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
		rep, err := authorseamrepair.WaveBuilt(sc.Built, authorseamrepair.WaveOptions{
			Mode:             mode,
			Amplitude:        amplitude,
			AmplitudeSet:     true,
			Wavelength:       wavelength,
			WavelengthSet:    true,
			Phase:            phase,
			Damping:          damping,
			FalloffRadius:    falloffRadius,
			Steepness:        steepness,
			SteepnessSet:     true,
			Axis:             axis,
			Dir:              dirStr,
			DirAngleDeg:      dirAngleDeg,
			DirAngleSet:      setFlags["dir-angle"],
			Origin:           origin,
			OriginSet:        originSet,
			PinBoundaries:    pinBoundaries,
			RecalcNormals:    recalcNormals,
			RecalcNormalsSet: true,
			HardAngleDeg:     hardAngleDeg,
			HardAngleSet:     true,
			Span:             span,
		})
		if err != nil {
			return err
		}
		doc.WaveReport = rep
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
				"%s (mode=%s axis=%s amp=%.4fm wl=%.4fm moved=%d/%d offset=[%.4f, %.4f], %d bytes)\n",
				out, rep.Mode, rep.Axis, rep.Amplitude, rep.Wavelength, rep.VerticesMoved, rep.VerticesTotal, rep.MinOffset, rep.MaxOffset, doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
