package cli

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var uvxformCommand = &command{
	name:    "uvxform",
	args:    "<input.glb>",
	summary: "Translate, scale/tile, rotate, flip, normalize or clamp UV coordinates on a GLB with optional material filtering",
	define:  uvxfDefine,
}

type uvxfResult struct {
	result
	author.UVXformReport
}

func uvxfDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		channel        int
		offsetStr      string
		scaleStr       string
		pivotStr       string
		rotateDeg      float64
		flipU          bool
		flipV          bool
		normalize      bool
		clamp          bool
		materialIdx    int
		recalcTangents bool
		out            string
		asJSON         bool
	)

	fs.IntVar(&channel, "channel", 0, "UV `channel` to transform: 0 (TEXCOORD_0) or 1 (TEXCOORD_1)")
	fs.StringVar(&offsetStr, "offset", "0,0", "UV translation as `u,v`")
	fs.StringVar(&scaleStr, "scale", "1,1", "UV scale/tiling as `su,sv` or uniform `s` around -pivot")
	fs.StringVar(&pivotStr, "pivot", "0.5,0.5", "UV pivot `u,v` for -flip-u, -flip-v, -scale and -rotate")
	fs.Float64Var(&rotateDeg, "rotate", 0, "counter-clockwise UV rotation in `degrees` around -pivot")
	fs.BoolVar(&flipU, "flip-u", false, "mirror U coordinates around -pivot (2*pivotU - u)")
	fs.BoolVar(&flipV, "flip-v", false, "mirror V coordinates around -pivot (2*pivotV - v)")
	fs.BoolVar(&normalize, "normalize", false, "remap UV bounding box into [0, 1] before applying transforms")
	fs.BoolVar(&clamp, "clamp", false, "clamp output UV coordinates into [0, 1] after transforms")
	fs.IntVar(&materialIdx, "material", -1, "restrict transform to primitives with this material `index` (-1 transforms all primitives)")
	fs.BoolVar(&recalcTangents, "recalc-tangents", true, "recompute glTF tangents on transformed primitives when -channel is 0")
	fs.StringVar(&out, "o", "", "output GLB `file` (required, must end with .glb)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("uvxform takes one input GLB file, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return usagef("-o is required")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o %q must end with .glb", out)
		}
		if channel != 0 && channel != 1 {
			return usagef("-channel must be 0 or 1, got %d", channel)
		}
		if materialIdx < -1 {
			return usagef("-material must be >= -1, got %d", materialIdx)
		}
		offU, offV, err := author.ParseUVXformPair(offsetStr)
		if err != nil {
			return usagef("-offset: %v", err)
		}
		scaleU, scaleV, err := author.ParseUVXformScale(scaleStr)
		if err != nil {
			return usagef("-scale: %v", err)
		}
		pivU, pivV, err := author.ParseUVXformPair(pivotStr)
		if err != nil {
			return usagef("-pivot: %v", err)
		}
		if math.IsNaN(rotateDeg) || math.IsInf(rotateDeg, 0) {
			return usagef("-rotate must be finite, got %v", rotateDeg)
		}

		opts := author.UVXformOptions{
			Channel:        channel,
			OffsetU:        offU,
			OffsetV:        offV,
			ScaleU:         scaleU,
			ScaleV:         scaleV,
			PivotU:         pivU,
			PivotV:         pivV,
			RotateDeg:      rotateDeg,
			FlipU:          flipU,
			FlipV:          flipV,
			Normalize:      normalize,
			Clamp:          clamp,
			MaterialIndex:  materialIdx,
			RecalcTangents: recalcTangents,
		}

		rep, err := author.TransformUVsGLB(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := uvxfResult{
			result:        result{Version: jsonVersion, Command: "uvxform"},
			UVXformReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (ch=%d prims=%d verts=%d bounds=[%.4g,%.4g..%.4g,%.4g]->[%.4g,%.4g..%.4g,%.4g])\n",
				rep.Output,
				rep.Channel,
				rep.PrimitivesTransformed,
				rep.VerticesTransformed,
				rep.BoundsBefore.MinU, rep.BoundsBefore.MinV, rep.BoundsBefore.MaxU, rep.BoundsBefore.MaxV,
				rep.BoundsAfter.MinU, rep.BoundsAfter.MinV, rep.BoundsAfter.MaxU, rep.BoundsAfter.MaxV)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
