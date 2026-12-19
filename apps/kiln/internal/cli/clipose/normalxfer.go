package clipose

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authornormal"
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

var NormalxferCommand = &cliassemble2.Command{
	Name:    "normalxfer",
	Args:    "<model.glb|.gltf|.obj|.stl|scene.yaml>",
	Summary: "Transfer or generate custom split vertex normals from a source proxy mesh (nearest-surface, nearest-vertex) or stylized foliage projection (radial, hemisphere) with tangent recalculation",
	Define:  defineNormalXfer,
}

type NormalxferResult struct {
	clicore.JSONResult
	Input    string   `json:"input"`
	Source   string   `json:"source,omitempty"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authornormal.NormalTransferReport
}

func defineNormalXfer(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		sourcePath     string
		modeStr        string
		blend          float64
		maxDist        float64
		centerStr      string
		upBias         float64
		recalcTangents bool
		out            string
		asJSON         bool
	)
	fs.StringVar(&sourcePath, "source", "", "source proxy mesh `file` for nearest-surface or nearest-vertex normal transfer")
	fs.StringVar(&modeStr, "mode", "", "normal transfer `mode`: nearest-surface, nearest-vertex, radial or hemisphere (default nearest-surface with -source, else radial)")
	fs.Float64Var(&blend, "blend", authornormal.DefaultNormalTransferBlend, "spherical blend `factor` in [0, 1] between original and transferred normals (1 = full transfer)")
	fs.Float64Var(&maxDist, "max-dist", 0, "maximum distance in `metres` from the source proxy beyond which vertices keep their original normals (0 = unlimited)")
	fs.StringVar(&centerStr, "center", "", "optional `x,y,z` center override for radial or hemisphere mode (defaults to bounding-box center, or bottom-center for hemisphere)")
	fs.Float64Var(&upBias, "up-bias", authornormal.DefaultNormalTransferUpBias, "upward +Y `bias` for hemisphere foliage shading mode")
	fs.BoolVar(&recalcTangents, "recalc-tangents", true, "recompute glTF tangents so normal maps align with the new custom normals")
	fs.StringVar(&out, "o", "", "required output mesh `file` ending in "+clibakemaps.MeshFormatExts)
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("normalxfer takes one model or scene file, got %d arguments", len(args))
		}

		sourcePath = strings.TrimSpace(sourcePath)
		hasSource := sourcePath != ""

		mode, err := authornormal.ParseNormalTransferMode(modeStr, hasSource)
		if err != nil {
			return clicore.Usagef("-mode: %v", err)
		}
		if mode.NeedsSource() && !hasSource {
			return clicore.Usagef("-mode %s requires -source <proxy.glb>", mode)
		}
		if math.IsNaN(blend) || math.IsInf(blend, 0) || blend < 0 || blend > 1 {
			return clicore.Usagef("-blend must be in [0, 1], got %v", blend)
		}
		if math.IsNaN(maxDist) || math.IsInf(maxDist, 0) || maxDist < 0 {
			return clicore.Usagef("-max-dist must be >= 0, got %v", maxDist)
		}
		if math.IsNaN(upBias) || math.IsInf(upBias, 0) {
			return clicore.Usagef("-up-bias must be finite, got %v", upBias)
		}

		var (
			center    [3]float64
			centerSet bool
		)
		if strings.TrimSpace(centerStr) != "" {
			c, err := parseNormalXferCenter(centerStr)
			if err != nil {
				return clicore.Usagef("-center: %v", err)
			}
			center = c
			centerSet = true
		}

		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("-o is required")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}

		doc := NormalxferResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "normalxfer"},
			Input:      inPath,
			Source:     sourcePath,
			Format:     format,
		}

		tgtSc, tgtDs, err := climesh.LoadMeshInput(inPath)
		if err != nil && tgtSc == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, tgtDs...)
		if diag.HasErrors(tgtDs) || tgtSc == nil || tgtSc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		var srcBuilt *scenemodel.Built
		if mode.NeedsSource() {
			srcSc, srcDs, err := climesh.LoadMeshInput(sourcePath)
			if err != nil && srcSc == nil {
				return fmt.Errorf("source %s: %w", sourcePath, err)
			}
			doc.Diagnostics = append(doc.Diagnostics, srcDs...)
			if diag.HasErrors(srcDs) || srcSc == nil || srcSc.Built == nil {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			srcBuilt = srcSc.Built
		}

		rep, err := authornormal.NormalTransferBuilt(tgtSc.Built, srcBuilt, authornormal.NormalTransferOptions{
			Mode:              mode,
			Blend:             blend,
			BlendSet:          true,
			MaxDist:           maxDist,
			Center:            center,
			CenterSet:         centerSet,
			UpBias:            upBias,
			UpBiasSet:         true,
			RecalcTangents:    recalcTangents,
			RecalcTangentsSet: true,
		})
		if err != nil {
			return err
		}
		doc.NormalTransferReport = rep

		var outBytes []byte
		var sidecars []sceneexportmesh.MeshFile
		switch format {
		case "glb":
			var modelAnims []scenemodel.GLBAnimation
			clips, _ := scenefbx.ModelClips(tgtSc.Built, 30)
			for _, mc := range clips {
				modelAnims = append(modelAnims, mc.Animation)
			}
			outBytes, _, err = sceneexportglb.ExportGLB(tgtSc.Built, modelAnims)
			if err != nil {
				return err
			}
		default:
			var eds []diag.Diagnostic
			outBytes, _, sidecars, eds, err = clibakemaps.EncodeMeshFile(tgtSc.Built, format, inPath, out, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: stem})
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
			fmt.Fprintf(a.Stdout, "%s (%s, transferred %d/%d, skipped %d, mean %.2f deg, max %.2f deg, %d bytes)\n",
				out, rep.Mode, rep.VerticesTransferred, rep.VerticesTotal, rep.VerticesSkipped, rep.MeanAngleDeltaDeg, rep.MaxAngleDeltaDeg, doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

func parseNormalXferCenter(s string) ([3]float64, error) {
	parts := strings.Split(s, ",")
	if len(parts) != 3 {
		return [3]float64{}, fmt.Errorf("want x,y,z, got %q", s)
	}
	var out [3]float64
	for i, part := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(part), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return [3]float64{}, fmt.Errorf("invalid coordinate %q in %q", part, s)
		}
		out[i] = v
	}
	return out, nil
}
