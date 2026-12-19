package cli

import (
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authorsolidify"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/fbx/scenefbx"
)

var foliageCommand = &command{
	name:    "foliage",
	args:    "<input.glb|.gltf|.obj|.stl|scene.yaml>",
	summary: "Bake foliage wind vertex colors (COLOR_0), leaf island pivots (TEXCOORD_1) and spherical canopy normals",
	define:  defineFoliage,
}

type foliageResult struct {
	result
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	// PivotTextures are the Pivot Painter 2 pivot-position and X-vector EXR files.
	PivotTextures []string `json:"pivotTextures,omitempty"`
	authorsolidify.FoliageWindReport
}

func defineFoliage(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		swayPower        float64
		bendPower        float64
		seed             int64
		bakePivot        bool
		pivotModeStr     string
		sphericalNormals bool
		pivotPainter     bool
		normalBlend      float64
		out              string
		asJSON           bool
	)
	fs.Float64Var(&swayPower, "sway-power", authorsolidify.DefaultFoliageSwayPower, "vertical root-to-canopy sway exponent `p` for COLOR_0.R (R = h^p)")
	fs.Float64Var(&bendPower, "bend-power", authorsolidify.DefaultFoliageBendPower, "radial trunk-to-tip branch bend exponent `p` for COLOR_0.G (G = r^p)")
	fs.Int64Var(&seed, "seed", 0, "deterministic `seed` for per-island phase offsets in COLOR_0.B")
	fs.BoolVar(&bakePivot, "bake-pivot", false, "encode each connected leaf island's pivot position into TEXCOORD_1")
	fs.StringVar(&pivotModeStr, "pivot-mode", string(authorsolidify.FoliagePivotXZ), "TEXCOORD_1 pivot encoding `mode`: xz (normalized local XZ) or height-radius")
	fs.BoolVar(&pivotPainter, "pivot-painter", false, "write Pivot Painter 2 textures (<out>-pivot-pos.exr, <out>-xvector.exr) for the trunk/branch/leaf hierarchy and each vertex's element texel in TEXCOORD_1; .glb only")
	fs.BoolVar(&sphericalNormals, "spherical-normals", false, "blend vertex normals toward outward radial normals from the canopy center")
	fs.Float64Var(&normalBlend, "normal-blend", authorsolidify.DefaultFoliageNormalBlend, "blend weight `factor` (0-1) for -spherical-normals")
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+meshFormatExts+" (default out/<name>-foliage.glb)")
	fbxSmoothing := defineFBXSmoothing(fs)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("foliage takes one input mesh or scene file, got %d arguments", len(args))
		}
		inPath := args[0]

		if math.IsNaN(swayPower) || math.IsInf(swayPower, 0) || swayPower <= 0 {
			return usagef("-sway-power must be positive, got %v", swayPower)
		}
		if math.IsNaN(bendPower) || math.IsInf(bendPower, 0) || bendPower <= 0 {
			return usagef("-bend-power must be positive, got %v", bendPower)
		}
		pivotMode, err := authorsolidify.ParseFoliagePivotMode(pivotModeStr)
		if err != nil {
			return usagef("-pivot-mode: %v", err)
		}
		if pivotPainter && bakePivot {
			return usagef("-pivot-painter and -bake-pivot both write TEXCOORD_1; pick one")
		}
		if math.IsNaN(normalBlend) || math.IsInf(normalBlend, 0) || normalBlend < 0 || normalBlend > 1 {
			return usagef("-normal-blend must be between 0 and 1, got %v", normalBlend)
		}

		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !isMeshModel(inPath) {
			stem = sceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-foliage.glb")
		}
		format, ok := meshFormat(out)
		if !ok {
			return usagef("-o %q must end with %s", out, meshFormatExts)
		}
		if pivotPainter && format != "glb" {
			return usagef("-pivot-painter needs a .glb -o to keep TEXCOORD_1, got %q", out)
		}

		doc := foliageResult{
			result: result{Version: jsonVersion, Command: "foliage"},
			Input:  inPath,
			Format: format,
		}

		inScene, ids, err := loadMeshInput(inPath)
		if err != nil && inScene == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ids...)
		if diag.HasErrors(ids) || inScene == nil || inScene.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}

		rep, err := authorsolidify.BakeFoliageWind(inScene.Built, authorsolidify.FoliageWindOptions{
			SwayPower:        swayPower,
			BendPower:        bendPower,
			Seed:             seed,
			BakePivot:        bakePivot,
			PivotMode:        pivotMode,
			SphericalNormals: sphericalNormals,
			NormalBlend:      normalBlend,
			HasNormalBlend:   true,
			PivotPainter:     pivotPainter,
		})
		if err != nil {
			return err
		}

		rep.RootY = sig6(rep.RootY)
		rep.CanopyTopY = sig6(rep.CanopyTopY)
		rep.MaxRadius = sig6(rep.MaxRadius)
		rep.TrunkAxisXZ = [2]float64{sig6(rep.TrunkAxisXZ[0]), sig6(rep.TrunkAxisXZ[1])}
		for k := range 3 {
			rep.BoundsMin[k] = sig6(rep.BoundsMin[k])
			rep.BoundsMax[k] = sig6(rep.BoundsMax[k])
			rep.CanopyCenter[k] = sig6(rep.CanopyCenter[k])
		}
		for k := range 4 {
			rep.Channels[k].Min = sig6(rep.Channels[k].Min)
			rep.Channels[k].Mean = sig6(rep.Channels[k].Mean)
			rep.Channels[k].Max = sig6(rep.Channels[k].Max)
		}
		if pp := rep.PivotPainter; pp != nil {
			for i := range pp.Elements {
				el := &pp.Elements[i]
				el.Extent = sig6(el.Extent)
				for k := range 3 {
					el.Pivot[k] = sig6(el.Pivot[k])
					el.XAxis[k] = sig6(el.XAxis[k])
				}
			}
		}
		doc.FoliageWindReport = rep

		var outBytes []byte
		var sidecars []sceneexportmesh.MeshFile
		switch format {
		case "glb":
			var modelAnims []scenemodel.GLBAnimation
			clips, _ := scenefbx.ModelClips(inScene.Built, 30)
			for _, mc := range clips {
				modelAnims = append(modelAnims, mc.Animation)
			}
			outBytes, _, err = sceneexportglb.ExportGLB(inScene.Built, modelAnims)
			if err != nil {
				return err
			}
		default:
			var eds []diag.Diagnostic
			outBytes, _, sidecars, eds, err = encodeMeshFile(inScene.Built, format, inPath, out, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: stem})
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
		if pp := rep.PivotPainter; pp != nil {
			base := strings.TrimSuffix(out, filepath.Ext(out))
			for _, tex := range []struct {
				path string
				img  *mediaexr.LinearImage
			}{{base + "-pivot-pos.exr", pp.PivotPos}, {base + "-xvector.exr", pp.XVector}} {
				if err := mediaexr.WriteEXR(tex.path, tex.img); err != nil {
					return err
				}
				doc.PivotTextures = append(doc.PivotTextures, tex.path)
			}
		}

		doc.File = out
		doc.Bytes = len(outBytes)

		return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
			fmt.Fprintf(w, "%s (%d vertices, %d islands, y=[%.3g, %.3g], %d bytes)\n",
				out, rep.TotalVertices, rep.IslandCount, rep.RootY, rep.CanopyTopY, doc.Bytes)
			names := [4]string{"R(sway)", "G(bend)", "B(phase)", "A(flutter)"}
			for k, name := range names {
				st := rep.Channels[k]
				fmt.Fprintf(w, "  %-10s min=%.3f mean=%.3f max=%.3f\n", name, st.Min, st.Mean, st.Max)
			}
			if pp := rep.PivotPainter; pp != nil {
				fmt.Fprintf(w, "  pivot painter: %d elements, depth %d, %dx%d texels: %s\n",
					len(pp.Elements), pp.MaxDepth, pp.Width, pp.Height, strings.Join(doc.PivotTextures, ", "))
			}
		})
	}
}
