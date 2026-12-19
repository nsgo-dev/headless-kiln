package cliassetgraph

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
)

var animbakeCommand = &cliassemble2.Command{
	Name:    "animbake",
	Args:    "<model.glb>",
	Summary: "Compress and optimize skeletal and morph animations in a .glb via uniform resampling, Douglas-Peucker/SLERP keyframe decimation, and static-track pruning",
	Define:  defineAnimBake,
}

type AnimbakeResult struct {
	clicore.JSONResult
	Input  string `json:"input"`
	Output string `json:"output,omitempty"`
	*animcore.AnimCompressReport
	// Quantize reports the outputs -quantize stored as integers, after compression.
	Quantize *scenecore2.AnimQuantizeReport `json:"quantize,omitempty"`
}

func defineAnimBake(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out         string
		fps         float64
		posTol      float64
		rotTol      float64
		scaleTol    float64
		weightTol   float64
		stripStatic bool
		dropRest    bool
		clipList    string
		quantize    bool
		asJSON      bool
	)
	fs.StringVar(&out, "o", "", "output `file` (.glb), which may be the input (default <input stem>.baked.glb)")
	fs.Float64Var(&fps, "fps", 0, "optional target uniform sample rate in `Hz` (e.g. 30 or 24); 0 keeps original timestamps")
	fs.Float64Var(&posTol, "pos-tol", animcore.DefaultCompressPosTol, "maximum translation error in `metres` for Douglas-Peucker keyframe decimation")
	fs.Float64Var(&rotTol, "rot-tol", animcore.DefaultCompressRotTolDeg, "maximum rotation error in `degrees` for SLERP Douglas-Peucker keyframe decimation")
	fs.Float64Var(&scaleTol, "scale-tol", animcore.DefaultCompressScaleTol, "maximum scale error `tolerance` for Douglas-Peucker keyframe decimation")
	fs.Float64Var(&weightTol, "weight-tol", animcore.DefaultCompressWeightTol, "maximum morph weight error `tolerance` for Douglas-Peucker keyframe decimation")
	fs.BoolVar(&stripStatic, "strip-static", true, "collapse constant tracks down to a single 1-frame keyframe")
	fs.BoolVar(&dropRest, "drop-rest", false, "drop constant tracks whose value matches the node's rest pose within tolerance")
	fs.StringVar(&clipList, "clip", "", "optional comma-separated clip `names` to compress (default all clips)")
	fs.BoolVar(&quantize, "quantize", false, "then store rotation keys as normalized int16 quaternions and morph weight keys as normalized 16-bit integers (core glTF, no extension); translation, scale and cubic-spline rotation keys stay float")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("animbake takes one animated .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return clicore.Usagef("animbake input %q must be a .glb file", in)
		}
		if out == "" {
			out = strings.TrimSuffix(in, filepath.Ext(in)) + ".baked.glb"
		} else if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}
		if fps < 0 || math.IsNaN(fps) || math.IsInf(fps, 0) {
			return clicore.Usagef("-fps must be finite and >= 0, got %v", fps)
		}
		for _, tc := range []struct {
			name string
			val  float64
		}{
			{"-pos-tol", posTol},
			{"-rot-tol", rotTol},
			{"-scale-tol", scaleTol},
			{"-weight-tol", weightTol},
		} {
			if tc.val < 0 || math.IsNaN(tc.val) || math.IsInf(tc.val, 0) {
				return clicore.Usagef("%s must be finite and >= 0, got %v", tc.name, tc.val)
			}
		}

		var clips []string
		if strings.TrimSpace(clipList) != "" {
			for _, tok := range strings.Split(clipList, ",") {
				name := strings.TrimSpace(tok)
				if name != "" {
					clips = append(clips, name)
				}
			}
		}

		doc := AnimbakeResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "animbake"},
			Input:      in,
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		glb, err := os.ReadFile(in)
		if err != nil {
			return fail(err)
		}

		outGLB, rep, err := animcore.CompressGLBAnimations(glb, animcore.AnimCompressOptions{
			FPS:         fps,
			PosTol:      posTol,
			RotTolDeg:   rotTol,
			ScaleTol:    scaleTol,
			WeightTol:   weightTol,
			StripStatic: stripStatic,
			DropRest:    dropRest,
			Clips:       clips,
		})
		if err != nil {
			return fail(err)
		}
		if quantize {
			qrep, qerr := scenecore2.AnimQuantizeReport{}, error(nil)
			if outGLB, qrep, qerr = scenecore8.QuantizeAnimationGLB(outGLB); qerr != nil {
				return fail(qerr)
			}
			doc.Quantize = &qrep
		}
		if err := mediaexr.WriteFile(out, outGLB); err != nil {
			return fail(err)
		}

		doc.Output = out
		doc.AnimCompressReport = &rep

		if !asJSON {
			fmt.Fprintf(a.Stdout, "animbake: clips=%d keyframes=%d->%d (%.1f%%) bytes=%d->%d (%.1f%%) pruned=%d maxPos=%.5gm maxRot=%.4gdeg\n",
				len(rep.Clips), rep.KeyframesBefore, rep.KeyframesAfter, rep.ReductionPercent,
				rep.BytesBefore, rep.BytesAfter, rep.ByteReductionPercent,
				rep.ChannelsPruned, rep.MaxPosError, rep.MaxRotErrorDeg)
			for _, c := range rep.Clips {
				fmt.Fprintf(a.Stdout, "  clip %q: %.3fs keys=%d->%d (%.1f%%) ch=%d->%d pruned=%d maxPos=%.5gm maxRot=%.4gdeg\n",
					c.Name, c.Duration, c.KeyframesBefore, c.KeyframesAfter, c.ReductionPercent,
					c.ChannelsBefore, c.ChannelsAfter, c.ChannelsPruned, c.MaxPosError, c.MaxRotErrorDeg)
			}
			if q := doc.Quantize; q != nil {
				fmt.Fprintf(a.Stdout, "  quantized: rotations=%d weights=%d float=%d bytes=%d->%d maxRot=%.4gdeg maxWeight=%.3g\n",
					q.Rotations, q.Weights, q.FloatRotations+q.FloatWeights, q.BytesBefore, q.BytesAfter, q.MaxRotErrorDeg, q.MaxWeightError)
			}
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
