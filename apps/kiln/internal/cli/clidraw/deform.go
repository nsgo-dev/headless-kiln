package clidraw

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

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

var DeformCommand = &cliassemble2.Command{
	Name:    "deform",
	Args:    "<model.glb|.gltf|.obj|.stl|scene.yaml>",
	Summary: "Apply direct Blender-style SimpleDeform and Displace modifiers (bend, taper, twist, inflate, spherify, wave, noise) with recomputed normals and tangents",
	Define:  defineDeform,
}

type DeformResult struct {
	clicore.JSONResult
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authorseamrepair.SimpleDeformReport
}

func defineDeform(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out          string
		opStr        string
		axisStr      string
		angle        float64
		factor       float64
		radius       float64
		amplitude    float64
		frequency    float64
		phase        float64
		seed         int64
		limitsStr    string
		creaseAngle  float64
		keepGrounded bool
		asJSON       bool
	)
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>-<op>.glb)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.StringVar(&opStr, "op", "", "deformation `operation`: bend, taper, twist, inflate, spherify, wave or noise (required)")
	fs.StringVar(&axisStr, "axis", string(authorseamrepair.DeformAxisY), "primary deformation `axis`: x, y or z")
	fs.Float64Var(&angle, "angle", 0, "angle in `degrees` for bend (default 45) and twist (default 90)")
	fs.Float64Var(&factor, "factor", 0, "strength `factor` for taper (default 0.5; >0 narrows top, <0 flares), inflate (default 0.1) and spherify (default 1.0 in [0, 1])")
	fs.Float64Var(&radius, "radius", 0, "target sphere `radius` in metres for spherify (0 uses the mesh bounding sphere radius)")
	fs.Float64Var(&amplitude, "amplitude", authorseamrepair.DefaultDeformAmplitude, "displacement `amplitude` in metres for wave and noise")
	fs.Float64Var(&frequency, "frequency", authorseamrepair.DefaultDeformFrequency, "spatial `frequency` in cycles per metre for wave and noise")
	fs.Float64Var(&phase, "phase", 0, "phase offset in `radians` for wave")
	fs.Int64Var(&seed, "seed", authorseamrepair.DefaultDeformSeed, "deterministic RNG `seed` for noise")
	fs.StringVar(&limitsStr, "limits", "0,1", "normalized `min,max` span in [0, 1] along -axis to restrict deformation")
	fs.Float64Var(&creaseAngle, "crease-angle", authorseamrepair.DefaultDeformCreaseDeg, "dihedral angle threshold in `degrees` (0-180) for recomputing smooth/creased vertex normals")
	fs.BoolVar(&keepGrounded, "keep-grounded", false, "re-seat the deformed mesh's minimum Y back to its original floor height")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("deform takes one model or scene file, got %d arguments", len(args))
		}
		if strings.TrimSpace(opStr) == "" {
			return clicore.Usagef("deform requires -op (bend, taper, twist, inflate, spherify, wave or noise)")
		}
		op, err := authorseamrepair.ParseDeformOp(opStr)
		if err != nil {
			return clicore.Usagef("-op: %v", err)
		}
		axis, err := authorseamrepair.ParseDeformAxis(axisStr)
		if err != nil {
			return clicore.Usagef("-axis: %v", err)
		}
		limits, err := authorseamrepair.ParseDeformLimits(limitsStr)
		if err != nil {
			return clicore.Usagef("-limits: %v", err)
		}
		if math.IsNaN(creaseAngle) || math.IsInf(creaseAngle, 0) || creaseAngle < 0 || creaseAngle > 180 {
			return clicore.Usagef("-crease-angle must be in [0, 180], got %v", creaseAngle)
		}

		setFlags := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			setFlags[f.Name] = true
		})

		opts := authorseamrepair.SimpleDeformOptions{
			Op:             op,
			Axis:           axis,
			Angle:          angle,
			AngleSet:       setFlags["angle"],
			Factor:         factor,
			FactorSet:      setFlags["factor"],
			Radius:         radius,
			Amplitude:      amplitude,
			AmplitudeSet:   setFlags["amplitude"],
			Frequency:      frequency,
			FrequencySet:   setFlags["frequency"],
			Phase:          phase,
			Seed:           seed,
			Limits:         limits,
			LimitsSet:      true,
			CreaseAngleDeg: creaseAngle,
			CreaseAngleSet: true,
			KeepGrounded:   keepGrounded,
		}

		if op == authorseamrepair.DeformSpherify && opts.FactorSet && (math.IsNaN(factor) || math.IsInf(factor, 0) || factor < 0 || factor > 1) {
			return clicore.Usagef("-factor for spherify must be in [0, 1], got %v", factor)
		}
		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < 0 {
			return clicore.Usagef("-radius must be >= 0, got %v", radius)
		}
		if math.IsNaN(frequency) || math.IsInf(frequency, 0) || frequency < 0 {
			return clicore.Usagef("-frequency must be >= 0, got %v", frequency)
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", fmt.Sprintf("%s-%s.glb", stem, op))
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}

		doc := DeformResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "deform"},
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

		rep, err := authorseamrepair.DeformBuilt(sc.Built, opts)
		if err != nil {
			return err
		}
		doc.SimpleDeformReport = rep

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
				"%s (op=%s axis=%s verts=%d tris=%d max-disp=%.4fm mean-disp=%.4fm, %d bytes)\n",
				out, rep.Op, rep.Axis, rep.Vertices, rep.Triangles, rep.MaxDisplacement, rep.MeanDisplacement, doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
