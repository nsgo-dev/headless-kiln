package meshn

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshobservatory"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshnormalizeCommand = &clikit.Command{
	Name:    "meshnormalize",
	Args:    "<input.glb>",
	Summary: "Sanitize and normalize GLB mesh geometry, normals, tangents, skin weights, UVs, and degenerate triangles",
	Define:  mnrmDefine,
}

type mnrmResult struct {
	clikit.Result
	authormeshobservatory.MeshNormalizeReport
}

func mnrmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshobservatory.DefaultMeshNormalizeOptions()
	var (
		dropDegenerates  bool
		areaEps          float64
		fixNormals       bool
		fixTangents      bool
		normalizeWeights bool
		clampUVs         bool
		fixNaN           bool
		outPath          string
		asJSON           bool
	)

	fs.BoolVar(&dropDegenerates, "drop-degenerates", defaults.DropDegenerates, "remove triangles with repeated indices or area below -area-eps")
	fs.Float64Var(&areaEps, "area-eps", defaults.AreaEps, "degenerate triangle area threshold (>= 0)")
	fs.BoolVar(&fixNormals, "fix-normals", defaults.FixNormals, "normalize non-unit normals and replace zero or NaN normals with face normals")
	fs.BoolVar(&fixTangents, "fix-tangents", defaults.FixTangents, "orthonormalize existing TANGENT vectors against normals and enforce w in {-1, +1}")
	fs.BoolVar(&normalizeWeights, "normalize-weights", defaults.NormalizeWeights, "normalize WEIGHTS_0 skinning weights to sum to 1.0")
	fs.BoolVar(&clampUVs, "clamp-uvs", defaults.ClampUVs, "clamp TEXCOORD_0 coordinates into [0, 1]")
	fs.BoolVar(&fixNaN, "fix-nan", defaults.FixNaN, "replace NaN and Inf position or attribute values with 0.0")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshnormalize takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshnormalize needs -o <output.glb>")
		}
		if math.IsNaN(areaEps) || math.IsInf(areaEps, 0) || areaEps < 0 {
			return clikit.Usagef("-area-eps must be finite and >= 0, got %v", areaEps)
		}

		opts := authormeshobservatory.MeshNormalizeOptions{
			DropDegenerates:  dropDegenerates,
			AreaEps:          areaEps,
			FixNormals:       fixNormals,
			FixTangents:      fixTangents,
			NormalizeWeights: normalizeWeights,
			ClampUVs:         clampUVs,
			FixNaN:           fixNaN,
		}

		rep, err := authormeshobservatory.NormalizeMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mnrmResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "meshnormalize"},
			MeshNormalizeReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d prims, tris %d->%d, degen=%d, norms=%d, tans=%d, weights=%d, uvs=%d, nans=%d)\n",
				rep.Output, rep.PrimitivesProcessed, rep.TrianglesBefore, rep.TrianglesAfter,
				rep.DegeneratesRemoved, rep.NormalsFixed, rep.TangentsFixed,
				rep.WeightsNormalized, rep.UVsClamped, rep.NaNsFixed)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
