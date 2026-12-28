package cliassemble3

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

var TriplanarCommand = &cliassemble2.Command{
	Name:    "triplanar",
	Args:    "<input" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Project distortion-free world-scale triplanar (Blender Cube/Box) UVs onto a mesh",
	Define:  defineTriplanar,
}

type TriplanarResult struct {
	clicore.JSONResult
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authoruv.TriplanarUVReport
}

func defineTriplanar(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out            string
		tileSize       float64
		rotateDeg      float64
		offsetStr      string
		channel        int
		normalize      bool
		keepAspect     bool
		local          bool
		outward        bool
		recalcTangents bool
		asJSON         bool
	)
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>-triplanar.glb)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.Float64Var(&tileSize, "tile-size", authoruv.DefaultTriplanarTileSize, "world-space `metres` per 0..1 UV tile (must be > 0)")
	fs.Float64Var(&rotateDeg, "rotate", 0, "UV rotation in `degrees`")
	fs.StringVar(&offsetStr, "offset", "0,0", "UV offset as `u,v`")
	fs.IntVar(&channel, "channel", 0, "target UV `channel`: 0 (TEXCOORD_0) or 1 (TEXCOORD_1)")
	fs.BoolVar(&normalize, "normalize", false, "remap projected UVs into [0, 1] while preserving aspect ratio")
	fs.BoolVar(&keepAspect, "keep-aspect", true, "preserve the aspect ratio with -normalize (false fills [0, 1] on each axis)")
	fs.BoolVar(&local, "local", false, "project each mesh in its own space instead of world space, ignoring its node's transform")
	fs.BoolVar(&outward, "outward", false, "lay out each face's UVs as seen from outside it, so the X and Y faces do not mirror their texture as Blender's Cube Projection does")
	fs.BoolVar(&recalcTangents, "recalc-tangents", true, "regenerate glTF tangents so normal maps align with projected UVs")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("triplanar takes one input model file, got %d arguments", len(args))
		}
		if math.IsNaN(tileSize) || math.IsInf(tileSize, 0) || tileSize <= 0 {
			return clicore.Usagef("-tile-size must be > 0, got %v", tileSize)
		}
		if math.IsNaN(rotateDeg) || math.IsInf(rotateDeg, 0) {
			return clicore.Usagef("-rotate must be finite, got %v", rotateDeg)
		}
		offset, err := authoruv.ParseTriplanarUVOffset(offsetStr)
		if err != nil {
			return clicore.Usagef("-offset: %v", err)
		}
		if channel != 0 && channel != 1 {
			return clicore.Usagef("-channel must be 0 or 1, got %d", channel)
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if strings.TrimSpace(out) == "" {
			out = filepath.Join("out", stem+"-triplanar.glb")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}

		doc := TriplanarResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "triplanar"},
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

		rep, err := authoruv.ProjectBuiltTriplanarUV(sc.Built, authoruv.TriplanarUVOptions{
			TileSize:       tileSize,
			RotateDeg:      rotateDeg,
			Offset:         offset,
			Channel:        channel,
			Normalize:      normalize,
			Stretch:        !keepAspect,
			Local:          local,
			Outward:        outward,
			RecalcTangents: recalcTangents,
		})
		if err != nil {
			return err
		}
		doc.TriplanarUVReport = rep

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
				"%s (tile=%.3gm, ch=%d, verts %d->%d, tris %d [X:%d Y:%d Z:%d], uv [%.3f,%.3f]..[%.3f,%.3f], %d bytes)\n",
				out,
				rep.TileSize, rep.Channel,
				rep.VerticesBefore, rep.VerticesAfter,
				rep.Triangles, rep.XPlaneTris, rep.YPlaneTris, rep.ZPlaneTris,
				rep.UVBoundsMin[0], rep.UVBoundsMin[1],
				rep.UVBoundsMax[0], rep.UVBoundsMax[1],
				doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
