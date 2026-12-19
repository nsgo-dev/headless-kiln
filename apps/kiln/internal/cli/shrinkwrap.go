package cli

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authornormal"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/fbx/scenefbx"
)

var shrinkwrapCommand = &command{
	name:    "shrinkwrap",
	args:    "<source.glb> <target.glb>",
	summary: "Wrap a source mesh onto a target surface using a Blender-style Shrinkwrap modifier (nearest, project, outside, inside) with BVH acceleration, offset, blend and normal transfer",
	define:  defineShrinkwrap,
}

type shrinkwrapResult struct {
	result
	Source   string   `json:"source"`
	Target   string   `json:"target"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authornormal.ShrinkwrapReport
}

func defineShrinkwrap(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		modeStr         string
		axisStr         string
		bothSides       bool
		maxDist         float64
		offset          float64
		blend           float64
		transferNormals bool
		recalcNormals   bool
		hardAngleDeg    float64
		out             string
		asJSON          bool
	)
	fs.StringVar(&modeStr, "mode", string(authornormal.ShrinkwrapNearest), "wrap `mode`: nearest, project, outside or inside")
	fs.StringVar(&axisStr, "axis", string(authornormal.ShrinkwrapAxisNormal), "raycast `direction` for -mode project: +x, -x, +y, -y, +z, -z or normal")
	fs.BoolVar(&bothSides, "both-sides", false, "in -mode project, cast rays in both +axis and -axis directions and keep the nearest hit")
	fs.Float64Var(&maxDist, "max-dist", 0, "maximum snap or projection distance in `metres` (0 = unlimited)")
	fs.Float64Var(&offset, "offset", authornormal.DefaultShrinkwrapOffset, "surface standoff distance in `metres` along the target normal (positive = outward)")
	fs.Float64Var(&blend, "blend", authornormal.DefaultShrinkwrapBlend, "blend `factor` in [0, 1] between original and wrapped positions (1 = full conform)")
	fs.BoolVar(&transferNormals, "transfer-normals", false, "blend/copy target surface normals at hit points onto wrapped vertices")
	fs.BoolVar(&recalcNormals, "recalc-normals", false, "recompute smooth/creased normals and tangents after wrapping")
	fs.Float64Var(&hardAngleDeg, "hard-angle", authornormal.DefaultShrinkwrapHardAngleDeg, "dihedral crease angle threshold in `degrees` (0-180) for -recalc-normals")
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+meshFormatExts+" (default out/<source>-shrinkwrap.glb)")
	fbxSmoothing := defineFBXSmoothing(fs)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 2 {
			return usagef("shrinkwrap takes two mesh files (<source.glb> <target.glb>), got %d arguments", len(args))
		}
		srcPath, tgtPath := args[0], args[1]

		mode, err := authornormal.ParseShrinkwrapMode(modeStr)
		if err != nil {
			return usagef("-mode: %v", err)
		}
		axis, err := authornormal.ParseShrinkwrapAxis(axisStr)
		if err != nil {
			return usagef("-axis: %v", err)
		}
		if math.IsNaN(offset) || math.IsInf(offset, 0) {
			return usagef("-offset must be finite, got %v", offset)
		}
		if math.IsNaN(maxDist) || math.IsInf(maxDist, 0) || maxDist < 0 {
			return usagef("-max-dist must be >= 0, got %v", maxDist)
		}
		if math.IsNaN(blend) || math.IsInf(blend, 0) || blend < 0 || blend > 1 {
			return usagef("-blend must be in [0, 1], got %v", blend)
		}
		if math.IsNaN(hardAngleDeg) || math.IsInf(hardAngleDeg, 0) || hardAngleDeg < 0 || hardAngleDeg > 180 {
			return usagef("-hard-angle must be in [0, 180], got %v", hardAngleDeg)
		}

		stem := strings.TrimSuffix(filepath.Base(srcPath), filepath.Ext(srcPath))
		if !isMeshModel(srcPath) {
			stem = sceneBase(srcPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-shrinkwrap.glb")
		}
		format, ok := meshFormat(out)
		if !ok {
			return usagef("-o %q must end with %s", out, meshFormatExts)
		}

		doc := shrinkwrapResult{
			result: result{Version: jsonVersion, Command: "shrinkwrap"},
			Source: srcPath,
			Target: tgtPath,
			Format: format,
		}

		srcSc, srcDs, err := loadMeshInput(srcPath)
		if err != nil && srcSc == nil {
			return fmt.Errorf("source %s: %w", srcPath, err)
		}
		doc.Diagnostics = append(doc.Diagnostics, srcDs...)
		if diag.HasErrors(srcDs) || srcSc == nil || srcSc.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}

		tgtSc, tgtDs, err := loadMeshInput(tgtPath)
		if err != nil && tgtSc == nil {
			return fmt.Errorf("target %s: %w", tgtPath, err)
		}
		doc.Diagnostics = append(doc.Diagnostics, tgtDs...)
		if diag.HasErrors(tgtDs) || tgtSc == nil || tgtSc.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}

		rep, err := authornormal.ShrinkwrapBuilt(srcSc.Built, tgtSc.Built, authornormal.ShrinkwrapOptions{
			Mode:            mode,
			Axis:            axis,
			BothSides:       bothSides,
			MaxDist:         maxDist,
			Offset:          offset,
			Blend:           blend,
			BlendSet:        true,
			TransferNormals: transferNormals,
			RecalcNormals:   recalcNormals,
			HardAngleDeg:    hardAngleDeg,
			HardAngleSet:    true,
		})
		if err != nil {
			return err
		}
		doc.ShrinkwrapReport = rep

		var outBytes []byte
		var sidecars []sceneexportmesh.MeshFile
		switch format {
		case "glb":
			var modelAnims []scenemodel.GLBAnimation
			clips, _ := scenefbx.ModelClips(srcSc.Built, 30)
			for _, mc := range clips {
				modelAnims = append(modelAnims, mc.Animation)
			}
			outBytes, _, err = sceneexportglb.ExportGLB(srcSc.Built, modelAnims)
			if err != nil {
				return err
			}
		default:
			var eds []diag.Diagnostic
			outBytes, _, sidecars, eds, err = encodeMeshFile(srcSc.Built, format, srcPath, out, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: stem})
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
			fmt.Fprintf(a.stdout, "%s (%s, wrapped %d/%d, missed %d, mean %.6f m, max %.6f m, %d bytes)\n",
				out, rep.Mode, rep.VerticesWrapped, rep.VerticesTotal, rep.VerticesMissed, rep.MeanMoveDist, rep.MaxMoveDist, doc.Bytes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
