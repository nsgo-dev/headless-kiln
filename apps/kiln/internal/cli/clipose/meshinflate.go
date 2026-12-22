package clipose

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var MeshinflateCommand = &cliassemble2.Command{
	Name:    "meshinflate",
	Args:    "<model.glb|.gltf|.obj|.stl|scene.yaml>",
	Summary: "Shrink or fatten meshes along welded vertex normals (Blender Alt+S)",
	Define:  defineMeshinflate,
}

type MeshinflateResult struct {
	clicore.JSONResult
	authorcore.MeshInflateReport
	Sidecars []string `json:"sidecars,omitempty"`
	// GroundOffsetY is how far -keep-grounded moved the result along Y, in metres.
	GroundOffsetY float64 `json:"groundOffsetY,omitempty"`
}

func defineMeshinflate(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	defaults := authorcore.DefaultMeshInflateOptions()
	var (
		amount           float64
		evenOffset       bool
		axesStr          string
		lockBase         bool
		clampRadius      float64
		recomputeNormals bool
		limitsStr        string
		limitAxisStr     string
		keepGrounded     bool
		outPath          string
		asJSON           bool
	)

	fs.Float64Var(&amount, "amount", defaults.Amount, "signed offset distance in `metres` along welded vertex normals (positive inflates, negative shrinks)")
	fs.BoolVar(&evenOffset, "even", defaults.EvenOffset, "enable even-offset corner compensation so sharp corners keep uniform thickness")
	fs.StringVar(&axesStr, "axes", defaults.Axes, "spatial `axes` mask: combination of x, y, z (case-insensitive)")
	fs.BoolVar(&lockBase, "lock-base", defaults.LockBase, "lock vertices near minY so grounded meshes stay flush on the base plane")
	fs.Float64Var(&clampRadius, "clamp", defaults.ClampRadius, "optional maximum displacement magnitude in `metres` (> 0; 0 disables clamping)")
	fs.BoolVar(&recomputeNormals, "recompute-normals", defaults.RecomputeNormals, "recompute smooth vertex normals after displacement")
	fs.StringVar(&limitsStr, "limits", "0,1", "normalized `min,max` span in [0, 1] along -limit-axis of the vertices to offset; the others stay put")
	fs.StringVar(&limitAxisStr, "limit-axis", "y", "`axis` of -limits: x, y or z")
	fs.BoolVar(&keepGrounded, "keep-grounded", false, "move the result along Y so its lowest vertex is back at the height the lowest vertex had")
	fs.StringVar(&outPath, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (required)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("meshinflate takes one model or scene file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clicore.Usagef("meshinflate needs -o <output.glb>")
		}
		format, ok := clibakemaps.MeshFormat(outPath)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", outPath, clibakemaps.MeshFormatExts)
		}
		if math.IsNaN(amount) || math.IsInf(amount, 0) {
			return clicore.Usagef("-amount must be finite, got %v", amount)
		}
		if math.IsNaN(clampRadius) || math.IsInf(clampRadius, 0) || clampRadius < 0 {
			return clicore.Usagef("-clamp must be finite and >= 0, got %v", clampRadius)
		}
		axes, err := authorcore.ParseMeshInflateAxes(axesStr)
		if err != nil {
			return clicore.Usagef("-axes: %v", err)
		}
		span, err := authorcore.ParseAxisSpan(limitAxisStr, limitsStr)
		if err != nil {
			return clicore.Usagef("-limits and -limit-axis: %v", err)
		}

		inPath := args[0]
		sc, err := loadMeshinflateInput(inPath)
		if err != nil {
			return err
		}

		var modelAnims []scenemodel.GLBAnimation
		clips, _ := scenefbx.ModelClips(sc.Built, 30)
		for _, mc := range clips {
			modelAnims = append(modelAnims, mc.Animation)
		}

		floorY, grounded := authorseamrepair.BuiltMinY(sc.Built)
		rep, err := authorcore.InflateMeshBuilt(sc.Built, authorcore.MeshInflateOptions{
			Amount:           amount,
			EvenOffset:       evenOffset,
			Axes:             axes,
			LockBase:         lockBase,
			ClampRadius:      clampRadius,
			RecomputeNormals: recomputeNormals,
			Span:             span,
		})
		if err != nil {
			return err
		}
		rep.Input = inPath
		rep.Output = outPath
		doc := MeshinflateResult{
			JSONResult:        clicore.JSONResult{Version: clicore.JsonVersion, Command: "meshinflate"},
			MeshInflateReport: rep,
		}
		if keepGrounded && grounded {
			doc.GroundOffsetY = authorseamrepair.GroundBuilt(sc.Built, floorY)
			doc.BoundsMin[1] += doc.GroundOffsetY
			doc.BoundsMax[1] += doc.GroundOffsetY
		}

		var (
			outBytes []byte
			sidecars []sceneexportmesh.MeshFile
		)
		if format == "glb" {
			if outBytes, _, err = sceneexportglb.ExportGLB(sc.Built, modelAnims); err != nil {
				return fmt.Errorf("meshinflate: export glb: %w", err)
			}
		} else {
			stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
			if !clicore.IsMeshModel(inPath) {
				stem = clicore.SceneBase(inPath)
			}
			var eds []diag.Diagnostic
			outBytes, _, sidecars, eds, err = clibakemaps.EncodeMeshFile(sc.Built, format, inPath, outPath, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: stem})
			if err != nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, eds...)
			diag.Sort(doc.Diagnostics)
			if diag.HasErrors(eds) {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return fmt.Errorf("meshinflate: mkdir: %w", err)
		}
		if err := mediaexr.WriteFile(outPath, outBytes); err != nil {
			return fmt.Errorf("meshinflate: write %s: %w", outPath, err)
		}
		if doc.Sidecars, err = clibakemaps.WriteMeshFiles(outPath, sidecars); err != nil {
			return err
		}

		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d prims, %d verts, %d unique, %d locked, amount=%.4g, even=%t, axes=%s, maxDisp=%.4g)\n",
				rep.Output, rep.PrimitivesProcessed, rep.VerticesProcessed, rep.UniquePositions,
				rep.VerticesLocked, rep.Amount, rep.EvenOffset, rep.Axes, rep.MaxDisplacement)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// loadMeshinflateInput loads a model file as its own scene, as kiln meshinflate always has, or a scene file.
func loadMeshinflateInput(inPath string) (*sceneclothedit1.Scene, error) {
	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return nil, fmt.Errorf("meshinflate: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return nil, fmt.Errorf("meshinflate: %w", err)
	}
	var (
		sc *sceneclothedit1.Scene
		ds []diag.Diagnostic
	)
	if clicore.IsMeshModel(inPath) {
		sc, ds, err = sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	} else {
		sc, ds, err = sceneclothedit1.Load(inPath, scenecore2.LoadOptions{})
	}
	if err != nil {
		return nil, fmt.Errorf("meshinflate: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return nil, fmt.Errorf("meshinflate: load %s: %s", inPath, d.Message)
			}
		}
		return nil, fmt.Errorf("meshinflate: load %s: empty scene", inPath)
	}
	return sc, nil
}
