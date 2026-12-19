package clirestored

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animconstraints"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var skinpruneCommand = &cliassemble2.Command{
	Name:    "skinprune",
	Args:    "<input.glb>",
	Summary: "Limit per-vertex bone influences, clean tiny skin weights, quantize and re-normalize a GLB",
	Define:  defineSkinPrune,
}

type skinpruneResult struct {
	clicore.JSONResult
	Input  string `json:"input"`
	Output string `json:"output,omitempty"`
	*animconstraints.SkinPruneReport
}

func defineSkinPrune(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		maxInfluences int
		threshold     float64
		quantize      int
		weightFormat  string
		out           string
		asJSON        bool
	)
	fs.IntVar(&maxInfluences, "max-influences", animconstraints.DefaultSkinPruneMaxInfluences, "maximum active bone influences per vertex `N` (1..4)")
	fs.Float64Var(&threshold, "threshold", animconstraints.DefaultSkinPruneThreshold, "drop weights below `threshold` while keeping the strongest bone")
	fs.IntVar(&quantize, "quantize", 0, "quantize weights to integer steps of 1/`N` (0 disables, e.g. 255 for 8-bit)")
	fs.StringVar(&weightFormat, "weight-format", animconstraints.SkinWeightFloat, "WEIGHTS_0 storage `format`: float, or normalized u8 or u16 summing exactly to 255 or 65535 per vertex, which also narrows JOINTS_0 to u8 when joint indices fit")
	fs.StringVar(&out, "o", "", "output `file` (.glb)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("skinprune takes one .glb file, got %d arguments", len(args))
		}
		inPath := args[0]
		if !strings.EqualFold(filepath.Ext(inPath), ".glb") {
			return clicore.Usagef("skinprune input %q must end with .glb", inPath)
		}
		if maxInfluences < 1 || maxInfluences > 4 {
			return clicore.Usagef("-max-influences must be between 1 and 4, got %d", maxInfluences)
		}
		if math.IsNaN(threshold) || math.IsInf(threshold, 0) || threshold < 0 || threshold > 1 {
			return clicore.Usagef("-threshold must be finite and in [0, 1], got %g", threshold)
		}
		if quantize < 0 {
			return clicore.Usagef("-quantize must be >= 0, got %d", quantize)
		}
		switch weightFormat {
		case animconstraints.SkinWeightFloat, animconstraints.SkinWeightU8, animconstraints.SkinWeightU16:
		default:
			return clicore.Usagef("-weight-format must be float, u8 or u16, got %q", weightFormat)
		}
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("skinprune requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}

		doc := skinpruneResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "skinprune"},
			Input:      inPath,
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		data, err := os.ReadFile(inPath)
		if err != nil {
			return fail(err)
		}

		opts := animconstraints.SkinPruneOptions{
			MaxInfluences: maxInfluences,
			Threshold:     threshold,
			Quantize:      quantize,
			WeightFormat:  weightFormat,
		}
		outBytes, rep, err := animconstraints.PruneSkinWeightsGLB(data, opts)
		if err != nil {
			return fail(err)
		}
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return fail(err)
		}

		doc.Output = out
		doc.SkinPruneReport = &rep
		if !asJSON {
			fmt.Fprintf(a.Stdout, "skinprune %s -> %s (primitives=%d, vertices=%d, pruned=%d, weights-dropped=%d, secondary-removed=%d, avg-influences=%.2f->%.2f, max-error=%.4f)\n",
				inPath, out, rep.PrimitivesProcessed, rep.VerticesProcessed, rep.VerticesPruned,
				rep.WeightsDropped, rep.SecondarySetsRemoved, rep.AvgInfluencesBefore, rep.AvgInfluencesAfter, rep.MaxWeightError)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
