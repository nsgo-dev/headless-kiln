package climatops

import (
	"context"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var LowpolyCommand = &cliassemble2.Command{
	Name:    "lowpoly",
	Args:    "<input" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Convert a mesh into stylized flat-shaded low-poly game art with QEM decimation, facet jitter and baked per-face COLOR_0 vertex colors",
	Define:  defineLowPoly,
}

type LowpolyResult struct {
	clicore.JSONResult
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authoruv.LowPolyReport
}

func defineLowPoly(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		targetTris     int
		ratio          float64
		jitter         float64
		flatShade      bool
		colorVar       float64
		roughness      float64
		paletteTint    string
		gradientTop    string
		gradientBottom string
		seed           int64
		out            string
		asJSON         bool
	)
	fs.IntVar(&targetTris, "target-tris", 0, "target triangle budget `N` (>0 overrides -ratio); a model of many separate pieces can stop above it, which a warning then says")
	fs.Float64Var(&ratio, "ratio", authoruv.DefaultLowPolyRatio, "triangle retention `ratio` in (0, 1] when -target-tris is not set")
	fs.Float64Var(&jitter, "jitter", authoruv.DefaultLowPolyJitter, "organic vertex perturbation `factor` scaled by local edge length (boundary and y=0 vertices stay pinned)")
	fs.BoolVar(&flatShade, "flat-shade", authoruv.DefaultLowPolyFlatShade, "split shared vertices per triangle and assign exact geometric face normals")
	fs.Float64Var(&colorVar, "color-var", authoruv.DefaultLowPolyColorVar, "per-face lightness and warmth variation `strength` in [0, 1] baked into COLOR_0")
	fs.Float64Var(&roughness, "roughness", authoruv.DefaultLowPolyRoughness, "matte stylized PBR `roughness` in [0, 1]")
	fs.StringVar(&paletteTint, "palette-tint", "", "optional `#RRGGBB` palette tint multiplied into baked face colors")
	fs.StringVar(&gradientTop, "gradient-top", "", "optional `#RRGGBB` vertical gradient color at the top of the model")
	fs.StringVar(&gradientBottom, "gradient-bottom", "", "optional `#RRGGBB` vertical gradient color at the bottom of the model")
	fs.Int64Var(&seed, "seed", authoruv.DefaultLowPolySeed, "deterministic RNG `seed` for facet jitter and per-face color variation")
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>-lowpoly.glb)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("lowpoly takes one model or scene file, got %d arguments", len(args))
		}
		if targetTris < 0 {
			return clicore.Usagef("-target-tris must be >= 0, got %d", targetTris)
		}
		if targetTris == 0 && (math.IsNaN(ratio) || math.IsInf(ratio, 0) || ratio <= 0 || ratio > 1) {
			return clicore.Usagef("-ratio must be in (0, 1], got %v", ratio)
		}
		if math.IsNaN(jitter) || math.IsInf(jitter, 0) || jitter < 0 {
			return clicore.Usagef("-jitter must be >= 0, got %v", jitter)
		}
		if math.IsNaN(colorVar) || math.IsInf(colorVar, 0) || colorVar < 0 || colorVar > 1 {
			return clicore.Usagef("-color-var must be in [0, 1], got %v", colorVar)
		}
		if math.IsNaN(roughness) || math.IsInf(roughness, 0) || roughness < 0 || roughness > 1 {
			return clicore.Usagef("-roughness must be in [0, 1], got %v", roughness)
		}
		if strings.TrimSpace(paletteTint) != "" {
			if _, err := sceneproctex.ParseHexColorRGB(paletteTint); err != nil {
				return clicore.Usagef("-palette-tint: %v", err)
			}
		}
		if strings.TrimSpace(gradientTop) != "" {
			if _, err := sceneproctex.ParseHexColorRGB(gradientTop); err != nil {
				return clicore.Usagef("-gradient-top: %v", err)
			}
		}
		if strings.TrimSpace(gradientBottom) != "" {
			if _, err := sceneproctex.ParseHexColorRGB(gradientBottom); err != nil {
				return clicore.Usagef("-gradient-bottom: %v", err)
			}
		}

		setFlags := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			setFlags[f.Name] = true
		})

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-lowpoly.glb")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}

		doc := LowpolyResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "lowpoly"},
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

		opts := authoruv.LowPolyOptions{
			TargetTriangles: targetTris,
			Ratio:           ratio,
			RatioSet:        setFlags["ratio"],
			Jitter:          jitter,
			FlatShade:       flatShade,
			FlatShadeSet:    true,
			ColorVar:        colorVar,
			ColorVarSet:     true,
			Roughness:       roughness,
			RoughnessSet:    true,
			PaletteTint:     paletteTint,
			GradientTop:     gradientTop,
			GradientBottom:  gradientBottom,
			Seed:            seed,
			SeedSet:         true,
		}

		rep, err := authoruv.StylizedLowPolyBuilt(context.Background(), sc.Built, opts)
		if err != nil {
			return err
		}
		doc.LowPolyReport = rep
		target := targetTris
		if target == 0 {
			target = int(math.Round(ratio * float64(rep.BeforeTriangles)))
		}
		if d := clikit.TargetMissed(inPath, rep.AfterTriangles, target, "merge or drop small pieces, take the model further with kiln meshdecimate -pin-boundaries=false first, or rebuild it as one surface with kiln remesh"); d != nil {
			doc.Diagnostics = append(doc.Diagnostics, *d)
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
			doc.Diagnostics = append(doc.Diagnostics, scenefbx.ShapesDropped(sc.Built, modelAnims, inPath, "lowpoly")...)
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
			fmt.Fprintf(a.Stdout, "lowpoly: %s -> %s (%d -> %d tris, %.1f%% reduction, %d verts, %d colors)\n",
				inPath, out, rep.BeforeTriangles, rep.AfterTriangles, rep.ReductionPercent, rep.AfterVertices, rep.DistinctColors)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
