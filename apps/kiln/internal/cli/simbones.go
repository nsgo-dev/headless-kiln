package cli

import (
	"flag"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothproxy"
)

var simbonesCommand = &command{
	name:    "simbones",
	args:    "<animated.glb|.gltf|scene.yaml>",
	summary: "Convert vertex animation, such as a clothbake, softbody or meshcache morph-target bake, into a skinned mesh driven by N fitted rigid bones (skinning decomposition, as Houdini's Skinning Converter and Dem Bones) for engines that play skeletons but not vertex animation",
	define:  defineSimBones,
}

type simbonesResult struct {
	result
	Input string `json:"input"`
	File  string `json:"file,omitempty"`
	Bytes int    `json:"bytes,omitempty"`
	*sceneclothproxy.SimBonesReport
}

func defineSimBones(a *app, fs *flag.FlagSet) func([]string) error {
	var (
		o      sceneclothproxy.SimBonesOptions
		out    string
		asJSON bool
	)
	fs.IntVar(&o.Bones, "bones", sceneclothproxy.DefaultSimBonesBones, fmt.Sprintf("joints `N` to fit (1-%d, at most the vertex count); more follow finer motion", sceneclothproxy.MaxSimBonesBones))
	fs.IntVar(&o.Influences, "influences", sceneclothproxy.DefaultSimBonesInfluences, "most joints `N` moving one vertex (1-4); 1 is rigid pieces, as fracture chunks")
	fs.IntVar(&o.Iterations, "iterations", sceneclothproxy.DefaultSimBonesIterations, fmt.Sprintf("weight and joint refinement `passes` (1-%d)", sceneclothproxy.MaxSimBonesIterations))
	fs.IntVar(&o.FPS, "fps", sceneclothproxy.DefaultVATFPS, "sampling and keyframe rate in `fps` (1-240)")
	fs.IntVar(&o.Frames, "frames", 0, "sampled frame count `N` spanning the clip (0 derives it from duration * fps)")
	fs.StringVar(&o.Clip, "clip", "", "embedded clip `name` to convert (default the first)")
	fs.StringVar(&o.ObjectID, "object", "", "object `id` (and descendants) to convert instead of the whole scene")
	fs.StringVar(&out, "o", "", "output `.glb` (default out/<name>-simbones.glb)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("simbones takes one animated model or scene file, got %d arguments", len(args))
		}
		if o.Iterations < 1 || o.Iterations > sceneclothproxy.MaxSimBonesIterations {
			return usagef("-iterations must be between 1 and %d, got %d", sceneclothproxy.MaxSimBonesIterations, o.Iterations)
		}
		if out != "" && !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o must end in .glb, got %q", out)
		}
		o.Clip, o.ObjectID = strings.TrimSpace(o.Clip), strings.TrimSpace(o.ObjectID)
		inPath := args[0]
		sc, ds, stem, err := loadBakeInput(inPath)
		if ds == nil {
			ds = []diag.Diagnostic{}
		}
		fail := func(err error) error {
			if asJSON {
				_ = writeJSON(a.stdout, result{Version: jsonVersion, Command: "simbones", OK: false, Error: err.Error(), Diagnostics: ds})
				return errReported
			}
			return err
		}
		if err != nil {
			return fail(err)
		}
		if diag.HasErrors(ds) {
			doc := simbonesResult{result: result{Version: jsonVersion, Command: "simbones", Diagnostics: ds}, Input: inPath}
			return a.finishReport(asJSON, &doc, &doc.result, nil)
		}
		res, err := sceneclothproxy.BakeSimBones(sc.Built, o)
		if err != nil {
			return fail(err)
		}
		if out == "" {
			out = filepath.Join("out", sanitizeFilePart(stem)+"-simbones.glb")
		}
		if err := mediaexr.WriteFile(out, res.GLB); err != nil {
			return fail(err)
		}
		r := res.Report
		if asJSON {
			return writeJSON(a.stdout, simbonesResult{
				result: result{Version: jsonVersion, Command: "simbones", OK: true, Diagnostics: ds},
				Input:  inPath, File: out, Bytes: len(res.GLB), SimBonesReport: &r,
			})
		}
		fmt.Fprintf(a.stdout, "wrote %s (clip=%q, %d verts, %d frames @ %d fps, %d bones, %.2f influences/vertex, rms %.4g max %.4g of diagonal %.4g)\n",
			out, r.Clip, r.Vertices, r.Frames, r.FPS, r.Bones, r.MeanInfluence, r.RMSError, r.MaxError, r.Diagonal)
		return nil
	}
}
