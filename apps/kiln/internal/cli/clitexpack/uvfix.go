package clitexpack

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var UvfixCommand = &cliassemble2.Command{
	Name:    "uvfix",
	Args:    "<input.glb>",
	Summary: "Transform, flip-V, tile, rotate, swap, or unit-square normalize UV coordinates on a mesh",
	Define:  defineUVFix,
}

type UvfixResult struct {
	clicore.JSONResult
	Input string `json:"input"`
	File  string `json:"file,omitempty"`
	Bytes int    `json:"bytes,omitempty"`
	authoruv.UVTransformReport
}

func defineUVFix(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		channel        int
		flipV          bool
		flipU          bool
		scaleStr       string
		offsetStr      string
		rotateDeg      float64
		pivotStr       string
		normalize      bool
		margin         float64
		keepAspect     bool
		material       int
		clamp          bool
		swapChannels   bool
		copyToUV2      bool
		recalcTangents bool
		out            string
		asJSON         bool
	)

	fs.IntVar(&channel, "channel", 0, "target UV `channel`: 0 (TEXCOORD_0) or 1 (TEXCOORD_1)")
	fs.BoolVar(&flipV, "flip-v", false, "mirror V coordinates (v' = 1 - v) for OpenGL/DirectX/glTF/OBJ conversion")
	fs.BoolVar(&flipU, "flip-u", false, "mirror U coordinates (u' = 1 - u)")
	fs.StringVar(&scaleStr, "scale", "1,1", "UV scale as `s` or `su,sv` around pivot (default pivot 0,0)")
	fs.StringVar(&offsetStr, "offset", "0,0", "UV translation as `du,dv`")
	fs.Float64Var(&rotateDeg, "rotate", 0, "UV rotation in `degrees` counter-clockwise around pivot (default pivot 0.5,0.5)")
	fs.StringVar(&pivotStr, "pivot", "", "explicit `u,v` pivot for -scale and -rotate (default 0,0 for scale and 0.5,0.5 for rotate)")
	fs.BoolVar(&normalize, "normalize", false, "uniformly remap UV bounds into [margin, 1-margin] preserving aspect ratio")
	fs.Float64Var(&margin, "margin", 0, "uniform border `inset` in [0, 0.5) used with -normalize")
	fs.BoolVar(&keepAspect, "keep-aspect", true, "preserve the UV aspect ratio with -normalize (false fills [margin, 1-margin] on each axis)")
	fs.IntVar(&material, "material", -1, "transform only the primitives with this material `index` (-1 transforms all)")
	fs.BoolVar(&clamp, "clamp", false, "clamp all target UVs into [0, 1]")
	fs.BoolVar(&swapChannels, "swap-channels", false, "swap TEXCOORD_0 and TEXCOORD_1 on every mesh primitive")
	fs.BoolVar(&copyToUV2, "copy-to-uv2", false, "copy transformed TEXCOORD_0 into TEXCOORD_1")
	fs.BoolVar(&recalcTangents, "recalc-tangents", true, "recompute glTF tangents whenever TEXCOORD_0 is modified")
	fs.StringVar(&out, "o", "", "output GLB `file` (required, must end with .glb)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("uvfix takes one input GLB file, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("uvfix requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}
		if channel != 0 && channel != 1 {
			return clicore.Usagef("-channel must be 0 or 1, got %d", channel)
		}
		scale, err := authoruv.ParseUVScale(scaleStr)
		if err != nil {
			return clicore.Usagef("-scale: %v", err)
		}
		offset, err := authoruv.ParseUVVec2(offsetStr)
		if err != nil {
			return clicore.Usagef("-offset: %v", err)
		}
		if math.IsNaN(rotateDeg) || math.IsInf(rotateDeg, 0) {
			return clicore.Usagef("-rotate must be finite, got %v", rotateDeg)
		}
		var pivot [2]float64
		hasPivot := strings.TrimSpace(pivotStr) != ""
		if hasPivot {
			pivot, err = authoruv.ParseUVVec2(pivotStr)
			if err != nil {
				return clicore.Usagef("-pivot: %v", err)
			}
		}
		if math.IsNaN(margin) || math.IsInf(margin, 0) || margin < 0 || margin >= 0.5 {
			return clicore.Usagef("-margin must be in [0, 0.5), got %v", margin)
		}
		if material < -1 {
			return clicore.Usagef("-material must be >= -1, got %d", material)
		}

		inputPath := args[0]
		sc, ds, err := climesh.LoadMeshInput(inputPath)
		if err != nil && sc == nil {
			return err
		}
		doc := UvfixResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "uvfix", Diagnostics: ds},
			Input:      inputPath,
		}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		opts := authoruv.UVTransformOptions{
			Channel:        channel,
			FlipV:          flipV,
			FlipU:          flipU,
			Scale:          scale,
			HasScale:       true,
			Offset:         offset,
			RotateDeg:      rotateDeg,
			Pivot:          pivot,
			HasPivot:       hasPivot,
			Normalize:      normalize,
			Margin:         margin,
			Stretch:        !keepAspect,
			HasMaterial:    material >= 0,
			MaterialIndex:  max(material, 0),
			Clamp:          clamp,
			SwapChannels:   swapChannels,
			CopyToUV2:      copyToUV2,
			RecalcTangents: recalcTangents,
		}
		rep, err := authoruv.TransformBuiltUV(sc.Built, opts)
		if err != nil {
			return err
		}

		var modelAnims []scenemodel.GLBAnimation
		if modelClips, err := scenefbx.ModelClips(sc.Built, 30); err == nil {
			for _, mc := range modelClips {
				modelAnims = append(modelAnims, mc.Animation)
			}
		}

		outBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
		if err != nil {
			return fmt.Errorf("uvfix export: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return err
		}

		doc.File = out
		doc.Bytes = len(outBytes)
		doc.UVTransformReport = rep

		if !asJSON {
			fmt.Fprintf(a.Stdout,
				"%s (ch=%d verts=%d bounds=[%.4f,%.4f..%.4f,%.4f]->[%.4f,%.4f..%.4f,%.4f] outOfUnit=%d->%d, %d bytes)\n",
				out,
				rep.Channel, rep.VerticesUpdated,
				rep.BoundsBeforeMin[0], rep.BoundsBeforeMin[1], rep.BoundsBeforeMax[0], rep.BoundsBeforeMax[1],
				rep.BoundsAfterMin[0], rep.BoundsAfterMin[1], rep.BoundsAfterMax[0], rep.BoundsAfterMax[1],
				rep.OutOfUnitBefore, rep.OutOfUnitAfter,
				len(outBytes),
			)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
