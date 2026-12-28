package clirestored

import (
	"flag"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
)

var SimbonesCommand = &cliassemble2.Command{
	Name:    "simbones",
	Args:    "<animated" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Convert vertex animation, such as a clothsim, softbody or meshcache morph-target bake, into a skinned mesh driven by N fitted rigid bones (skinning decomposition, as Houdini's Skinning Converter and Dem Bones) for engines that play skeletons but not vertex animation",
	Define:  defineSimBones,
}

type SimbonesResult struct {
	clicore.JSONResult
	Input string `json:"input"`
	File  string `json:"file,omitempty"`
	Bytes int    `json:"bytes,omitempty"`
	*sceneclothproxy.SimBonesReport
}

func defineSimBones(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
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
	fs.StringVar(&o.Clip, "clip", "", "embedded clip `name` or 0-based index to convert (the only clip when omitted; required when the model has several)")
	fs.StringVar(&o.ObjectID, "object", "", "object `id` (and descendants) to convert instead of the whole scene")
	fs.StringVar(&out, "o", "", "output `.glb` (default out/<name>-simbones.glb)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("simbones takes one animated model or scene file, got %d arguments", len(args))
		}
		if o.Iterations < 1 || o.Iterations > sceneclothproxy.MaxSimBonesIterations {
			return clicore.Usagef("-iterations must be between 1 and %d, got %d", sceneclothproxy.MaxSimBonesIterations, o.Iterations)
		}
		if out != "" && !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o must end in .glb, got %q", out)
		}
		o.Clip, o.ObjectID = strings.TrimSpace(o.Clip), strings.TrimSpace(o.ObjectID)
		inPath := args[0]
		sc, ds, stem, err := clibakemaps.LoadBakeInput(inPath)
		if ds == nil {
			ds = []diag.Diagnostic{}
		}
		fail := func(err error) error {
			if asJSON {
				_ = clicore.WriteJSON(a.Stdout, clicore.JSONResult{Version: clicore.JsonVersion, Command: "simbones", OK: false, Error: err.Error(), Diagnostics: ds})
				return clicore.ErrReported
			}
			return err
		}
		if err != nil {
			return fail(err)
		}
		if diag.HasErrors(ds) {
			doc := SimbonesResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "simbones", Diagnostics: ds}, Input: inPath}
			return a.FinishReport(asJSON, &doc, &doc.JSONResult, nil)
		}
		res, err := sceneclothproxy.BakeSimBones(sc.Built, o)
		if err != nil {
			return fail(err)
		}
		if out == "" {
			out = filepath.Join("out", clicore.SanitizeFilePart(stem)+"-simbones.glb")
		}
		if err := mediaexr.WriteFile(out, res.GLB); err != nil {
			return fail(err)
		}
		r := res.Report
		if asJSON {
			return clicore.WriteJSON(a.Stdout, SimbonesResult{
				JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "simbones", OK: true, Diagnostics: ds},
				Input:      inPath, File: out, Bytes: len(res.GLB), SimBonesReport: &r,
			})
		}
		fmt.Fprintf(a.Stdout, "wrote %s (clip=%q, %d verts, %d frames @ %d fps, %d bones, %.2f influences/vertex, rms %.4g max %.4g of diagonal %.4g)\n",
			out, r.Clip, r.Vertices, r.Frames, r.FPS, r.Bones, r.MeanInfluence, r.RMSError, r.MaxError, r.Diagonal)
		return nil
	}
}
