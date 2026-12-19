package cli

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/fbx/scenefbx"
)

var triplanarCommand = &command{
	name:    "triplanar",
	args:    "<input.glb>",
	summary: "Project distortion-free world-scale triplanar (Blender Cube/Box) UVs onto a mesh",
	define:  defineTriplanar,
}

type triplanarResult struct {
	result
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authoruv.TriplanarUVReport
}

func defineTriplanar(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		out            string
		tileSize       float64
		rotateDeg      float64
		offsetStr      string
		channel        int
		normalize      bool
		recalcTangents bool
		asJSON         bool
	)
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+meshFormatExts+" (default out/<name>-triplanar.glb)")
	fbxSmoothing := defineFBXSmoothing(fs)
	fs.Float64Var(&tileSize, "tile-size", authoruv.DefaultTriplanarTileSize, "world-space `metres` per 0..1 UV tile (must be > 0)")
	fs.Float64Var(&rotateDeg, "rotate", 0, "UV rotation in `degrees`")
	fs.StringVar(&offsetStr, "offset", "0,0", "UV offset as `u,v`")
	fs.IntVar(&channel, "channel", 0, "target UV `channel`: 0 (TEXCOORD_0) or 1 (TEXCOORD_1)")
	fs.BoolVar(&normalize, "normalize", false, "remap projected UVs into [0, 1] while preserving aspect ratio")
	fs.BoolVar(&recalcTangents, "recalc-tangents", true, "regenerate glTF tangents so normal maps align with projected UVs")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("triplanar takes one input model file, got %d arguments", len(args))
		}
		if math.IsNaN(tileSize) || math.IsInf(tileSize, 0) || tileSize <= 0 {
			return usagef("-tile-size must be > 0, got %v", tileSize)
		}
		if math.IsNaN(rotateDeg) || math.IsInf(rotateDeg, 0) {
			return usagef("-rotate must be finite, got %v", rotateDeg)
		}
		offset, err := authoruv.ParseTriplanarUVOffset(offsetStr)
		if err != nil {
			return usagef("-offset: %v", err)
		}
		if channel != 0 && channel != 1 {
			return usagef("-channel must be 0 or 1, got %d", channel)
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !isMeshModel(inPath) {
			stem = sceneBase(inPath)
		}
		if strings.TrimSpace(out) == "" {
			out = filepath.Join("out", stem+"-triplanar.glb")
		}
		format, ok := meshFormat(out)
		if !ok {
			return usagef("-o %q must end with %s", out, meshFormatExts)
		}

		doc := triplanarResult{
			result: result{Version: jsonVersion, Command: "triplanar"},
			Input:  inPath,
			Format: format,
		}

		sc, ds, err := loadMeshInput(inPath)
		if err != nil && sc == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}

		rep, err := authoruv.ProjectBuiltTriplanarUV(sc.Built, authoruv.TriplanarUVOptions{
			TileSize:       tileSize,
			RotateDeg:      rotateDeg,
			Offset:         offset,
			Channel:        channel,
			Normalize:      normalize,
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
			outBytes, _, sidecars, eds, err = encodeMeshFile(sc.Built, format, inPath, out, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: stem})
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
			fmt.Fprintf(a.stdout,
				"%s (tile=%.3gm, ch=%d, verts %d->%d, tris %d [X:%d Y:%d Z:%d], uv [%.3f,%.3f]..[%.3f,%.3f], %d bytes)\n",
				out,
				rep.TileSize, rep.Channel,
				rep.VerticesBefore, rep.VerticesAfter,
				rep.Triangles, rep.XPlaneTris, rep.YPlaneTris, rep.ZPlaneTris,
				rep.UVBoundsMin[0], rep.UVBoundsMin[1],
				rep.UVBoundsMax[0], rep.UVBoundsMax[1],
				doc.Bytes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
