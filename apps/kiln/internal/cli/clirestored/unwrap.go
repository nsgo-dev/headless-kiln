package clirestored

import (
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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var unwrapCommand = &cliassemble2.Command{
	Name:    "unwrap",
	Args:    "<input" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Project Blender-style cylindrical, spherical, or planar UVs with automatic seam-crossing unwrapping",
	Define:  defineUnwrap,
}

type UnwrapResult struct {
	clicore.JSONResult
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authoruv.UVUnwrapReport
}

func defineUnwrap(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		mode           string
		axis           string
		seamAngleDeg   float64
		tileStr        string
		tileSize       float64
		channel        int
		recalcTangents bool
		out            string
		asJSON         bool
	)
	fs.StringVar(&mode, "mode", authoruv.UVUnwrapModeCylinder, "UV projection `mode`: cylinder, sphere, or planar")
	fs.StringVar(&axis, "axis", authoruv.UVUnwrapAxisY, "projection `axis`: y, x, or z; -mode planar looks along it from its positive end, so faces turned the other way show an image mirrored")
	fs.Float64Var(&seamAngleDeg, "seam-angle", 0, "seam azimuth rotation around -axis in `degrees` (cylinder/sphere)")
	fs.StringVar(&tileStr, "tile", "1,1", "UV repeat multiplier as `u,v` or single float")
	fs.Float64Var(&tileSize, "tile-size", 0, "world-space `metres` per 1.0 UV tile for cylinder V and planar U/V (0 normalizes to [0, 1])")
	fs.IntVar(&channel, "channel", 0, "target UV `channel`: 0 (TEXCOORD_0) or 1 (TEXCOORD_1)")
	fs.BoolVar(&recalcTangents, "recalc-tangents", true, "regenerate glTF tangents when -channel is 0")
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (required)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("unwrap takes one input model file, got %d arguments", len(args))
		}
		normMode := strings.ToLower(strings.TrimSpace(mode))
		switch normMode {
		case authoruv.UVUnwrapModeCylinder, authoruv.UVUnwrapModeSphere, authoruv.UVUnwrapModePlanar:
		default:
			return clicore.Usagef("-mode must be cylinder, sphere, or planar, got %q", mode)
		}
		normAxis := strings.ToLower(strings.TrimSpace(axis))
		switch normAxis {
		case authoruv.UVUnwrapAxisX, authoruv.UVUnwrapAxisY, authoruv.UVUnwrapAxisZ:
		default:
			return clicore.Usagef("-axis must be x, y, or z, got %q", axis)
		}
		if math.IsNaN(seamAngleDeg) || math.IsInf(seamAngleDeg, 0) {
			return clicore.Usagef("-seam-angle must be finite, got %v", seamAngleDeg)
		}
		tile, err := authoruv.ParseUVUnwrapTile(tileStr)
		if err != nil {
			return clicore.Usagef("-tile: %v", err)
		}
		if math.IsNaN(tileSize) || math.IsInf(tileSize, 0) || tileSize < 0 {
			return clicore.Usagef("-tile-size must be >= 0, got %v", tileSize)
		}
		if channel != 0 && channel != 1 {
			return clicore.Usagef("-channel must be 0 or 1, got %d", channel)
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

		doc := UnwrapResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "unwrap"},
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

		rep, err := authoruv.UnwrapBuiltUV(sc.Built, authoruv.UVUnwrapOptions{
			Mode:           normMode,
			Axis:           normAxis,
			SeamAngleDeg:   seamAngleDeg,
			Tile:           tile,
			TileSize:       tileSize,
			Channel:        channel,
			RecalcTangents: recalcTangents,
		})
		if err != nil {
			return err
		}
		doc.UVUnwrapReport = rep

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
				"%s (mode=%s, axis=%s, ch=%d, verts %d->%d, tris %d, seam-fixed %d, uv [%.3f,%.3f]..[%.3f,%.3f], %d bytes)\n",
				out,
				rep.Mode, rep.Axis, rep.Channel,
				rep.VerticesBefore, rep.VerticesAfter,
				rep.Triangles, rep.SeamTrianglesFixed,
				rep.UVBoundsMin[0], rep.UVBoundsMin[1],
				rep.UVBoundsMax[0], rep.UVBoundsMax[1],
				doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
