package cliassemble2

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
)

var BooleanCommand = &Command{
	Name:    "boolean",
	Args:    "<base" + clicore.ModelArgExts + "|scene.yaml> <cutter>",
	Summary: "Run a Blender-style two-mesh boolean modifier (difference, union, intersect) with cutter placement, cut-face material transfer, auto-UV and creased outward normals",
	Define:  defineBoolean,
}

type BooleanResult struct {
	clicore.JSONResult
	Base     string   `json:"base"`
	Cutter   string   `json:"cutter"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authormeshislands.MeshBooleanReport
}

func defineBoolean(a *App, fs *flag.FlagSet) func(args []string) error {
	var (
		opStr         string
		offsetStr     string
		rotStr        string
		scaleStr      string
		cutMaterial   string
		cutColor      string
		autoUV        bool
		uvScale       float64
		recalcNormals bool
		hardAngleDeg  float64
		repair        bool
		out           string
		asJSON        bool
	)
	fs.StringVar(&opStr, "op", string(authormeshislands.MeshBooleanDifference), "boolean `operation`: difference (or subtract), union or intersect")
	fs.StringVar(&offsetStr, "offset", "", "cutter translation `x,y,z` in metres before applying the boolean")
	fs.StringVar(&rotStr, "rot", "", "cutter Euler rotation `rx,ry,rz` in degrees before applying the boolean")
	fs.StringVar(&scaleStr, "scale", "", "cutter scale `sx,sy,sz` or uniform float s before applying the boolean")
	fs.StringVar(&cutMaterial, "cut-material", "", "material slot `name` assigned to faces originating from the cutter surface")
	fs.StringVar(&cutColor, "cut-color", "", "sRGB hex color `#RRGGBB` for the cut-face material")
	fs.BoolVar(&autoUV, "auto-uv", true, "generate world-scale triplanar UVs on cut faces (and faces without UVs)")
	fs.Float64Var(&uvScale, "uv-scale", authormeshislands.DefaultBooleanUVScale, "world-scale triplanar UV tiling factor in `units/metre` for -auto-uv")
	fs.BoolVar(&recalcNormals, "recalc-normals", true, "recompute creased outward normals and glTF tangents on the result")
	fs.Float64Var(&hardAngleDeg, "hard-angle", authormeshislands.DefaultBooleanHardAngleDeg, "dihedral crease angle threshold in `degrees` (0-180) for -recalc-normals")
	fs.BoolVar(&repair, "repair", true, "weld, orient and close an input that is not watertight, and take one whose parts touch or overlap, such as the planks of a crate, apart into its closed shells to compute them one by one; a surface without volume that meets the cutter is left out")
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<base>-<op>.glb)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 2 {
			return clicore.Usagef("boolean takes two mesh files (<base.glb> <cutter.glb>), got %d arguments", len(args))
		}
		basePath := args[0]
		cutterPath := args[1]

		op, err := authormeshislands.ParseMeshBooleanOp(opStr)
		if err != nil {
			return clicore.Usagef("-op: %v", err)
		}

		var offset [3]float64
		if strings.TrimSpace(offsetStr) != "" {
			offset, err = authormeshislands.ParseBooleanVec3(offsetStr)
			if err != nil {
				return clicore.Usagef("-offset: %v", err)
			}
		}
		var rotDeg [3]float64
		if strings.TrimSpace(rotStr) != "" {
			rotDeg, err = authormeshislands.ParseBooleanVec3(rotStr)
			if err != nil {
				return clicore.Usagef("-rot: %v", err)
			}
		}
		scale := [3]float64{1, 1, 1}
		if strings.TrimSpace(scaleStr) != "" {
			scale, err = authormeshislands.ParseBooleanScale(scaleStr)
			if err != nil {
				return clicore.Usagef("-scale: %v", err)
			}
		}
		if strings.TrimSpace(cutColor) != "" {
			if _, err := authormeshislands.ParseBooleanHexColor(cutColor); err != nil {
				return clicore.Usagef("-cut-color: %v", err)
			}
		}
		if math.IsNaN(uvScale) || math.IsInf(uvScale, 0) || uvScale <= 0 {
			return clicore.Usagef("-uv-scale must be > 0, got %v", uvScale)
		}
		if math.IsNaN(hardAngleDeg) || math.IsInf(hardAngleDeg, 0) || hardAngleDeg < 0 || hardAngleDeg > 180 {
			return clicore.Usagef("-hard-angle must be in [0, 180], got %v", hardAngleDeg)
		}

		stem := clicore.SanitizeFilePart(strings.TrimSuffix(filepath.Base(basePath), filepath.Ext(basePath)))
		if out == "" {
			out = filepath.Join("out", stem+"-"+string(op)+".glb")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}

		doc := BooleanResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "boolean"},
			Base:       basePath,
			Cutter:     cutterPath,
			Format:     format,
		}

		baseSc, baseDs, err := climesh.LoadMeshInput(basePath)
		if err != nil && baseSc == nil {
			return fmt.Errorf("base %s: %w", basePath, err)
		}
		doc.Diagnostics = append(doc.Diagnostics, baseDs...)
		if diag.HasErrors(baseDs) || baseSc == nil || baseSc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		cutterSc, cutterDs, err := climesh.LoadMeshInput(cutterPath)
		if err != nil && cutterSc == nil {
			return fmt.Errorf("cutter %s: %w", cutterPath, err)
		}
		doc.Diagnostics = append(doc.Diagnostics, cutterDs...)
		if diag.HasErrors(cutterDs) || cutterSc == nil || cutterSc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		doc.Diagnostics = append(doc.Diagnostics, scenefbx.ModelRig(baseSc.Built).Dropped(basePath, "boolean", "cut the model before it is rigged and animated")...)
		doc.Diagnostics = append(doc.Diagnostics, clibakemaps.HiddenDropped(baseSc, basePath, "boolean")...)
		doc.Diagnostics = append(doc.Diagnostics, scenefbx.ModelRig(cutterSc.Built).Dropped(cutterPath, "boolean", "cut with a static model")...)
		doc.Diagnostics = append(doc.Diagnostics, clibakemaps.HiddenDropped(cutterSc, cutterPath, "boolean")...)
		resSc, rep, err := authormeshislands.ApplyMeshBoolean(baseSc, cutterSc, authormeshislands.MeshBooleanOptions{
			Op:            op,
			Offset:        offset,
			RotDeg:        rotDeg,
			Scale:         scale,
			CutMaterial:   cutMaterial,
			CutColor:      cutColor,
			AutoUV:        autoUV,
			UVScale:       uvScale,
			RecalcNormals: recalcNormals,
			HardAngleDeg:  hardAngleDeg,
			RepairInputs:  repair,
			Name:          stem,
		})
		if err != nil {
			return err
		}
		doc.MeshBooleanReport = rep
		if rep.OpenSurfacesLost > 0 {
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
				Severity: diag.Warning, Code: diag.CodeBooleanSurfaceDropped, Stage: diag.StageMesh, File: basePath,
				Message: fmt.Sprintf("%d open surfaces of the base have no volume to cut and were left out", rep.OpenSurfacesLost),
				Fix:     "give them a thickness with kiln solidify, or make the model one closed mesh with kiln remesh",
			})
		}

		var outBytes []byte
		var sidecars []sceneexportmesh.MeshFile
		switch format {
		case "glb":
			outBytes, err = sceneexportglb.EncodeGLBFull(resSc.Built, nil)
			if err != nil {
				return err
			}
		default:
			var eds []diag.Diagnostic
			outBytes, _, sidecars, eds, err = clibakemaps.EncodeMeshFile(resSc.Built, format, basePath, out, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: stem})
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
			fmt.Fprintf(a.Stdout, "%s (%s, %d triangles, %d cut-face triangles, volume=%.6g, watertight=%v, %d bytes)\n",
				out, rep.Op, rep.ResultTriangles, rep.CutFaceTriangles, rep.ResultVolume, rep.Watertight, doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
