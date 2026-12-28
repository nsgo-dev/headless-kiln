package cliassetgraph

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
)

var animbakeCommand = &cliassemble2.Command{
	Name:    "animcompress",
	Args:    "<model" + clicore.ModelArgExts + ">",
	Summary: "Compress the animation clips of a .glb: drop keys within an error tolerance and collapse static tracks, after resampling with -fps; for a key on every frame use kiln animresample",
	Define:  defineAnimBake,
}

type AnimbakeResult struct {
	clicore.JSONResult
	Input  string `json:"input"`
	Output string `json:"output,omitempty"`
	*animcore.AnimCompressReport
	// Decimate reports -error-space object, which decimates instead of compressing.
	Decimate *animrootmotion.AnimDecimateReport `json:"decimate,omitempty"`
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
		channels    string
		errorSpace  string
		shell       float64
		objTol      float64
		boneTol     string
		quantize    bool
		asJSON      bool
	)
	fs.StringVar(&out, "o", "", "output `file` (.glb), which may be the input (default <input stem>.compressed.glb)")
	fs.Float64Var(&fps, "fps", 0, "resample to this uniform rate in `Hz` (e.g. 30 or 24) before dropping keys; 0 keeps original timestamps, and kiln animresample -fps resamples without dropping keys")
	fs.Float64Var(&posTol, "pos-tol", animcore.DefaultCompressPosTol, "maximum translation error in `metres` for Douglas-Peucker keyframe decimation")
	fs.Float64Var(&rotTol, "rot-tol", animcore.DefaultCompressRotTolDeg, "maximum rotation error in `degrees` for SLERP Douglas-Peucker keyframe decimation")
	fs.Float64Var(&scaleTol, "scale-tol", animcore.DefaultCompressScaleTol, "maximum scale error `tolerance` for Douglas-Peucker keyframe decimation")
	fs.Float64Var(&weightTol, "weight-tol", animcore.DefaultCompressWeightTol, "maximum morph weight error `tolerance` for Douglas-Peucker keyframe decimation")
	fs.BoolVar(&stripStatic, "strip-static", true, "collapse constant tracks down to a single 1-frame keyframe")
	fs.BoolVar(&dropRest, "drop-rest", false, "drop constant tracks whose value matches the node's rest pose within tolerance")
	fs.StringVar(&clipList, "clip", "", "optional comma-separated clip `names` or 0-based indices to compress (default all clips)")
	fs.StringVar(&channels, "channels", "all", "comma-separated target `paths` to compress: all, translation, rotation, scale, weights; channels of other paths keep their keys")
	fs.StringVar(&errorSpace, "error-space", "local", "error `space`: local bounds each channel by -pos-tol, -rot-tol and -scale-tol; object bounds translation, rotation and scale keys by how far they move virtual vertices around each joint and its descendants, keeps -weight-tol for morph weights and keeps cubic-spline channels, and excludes -fps, -drop-rest and -channels")
	fs.Float64Var(&shell, "shell", 0.03, "-error-space object: distance in `meters` of the virtual vertices from each joint")
	fs.Float64Var(&objTol, "tol", 5e-4, "-error-space object: vertex error tolerance in `meters` for bones -bone-tol does not match")
	fs.StringVar(&boneTol, "bone-tol", "", "-error-space object: tolerance overrides as comma-separated `pattern=meters` pairs, case-insensitive globs where the first match wins, such as 'Head=0.0003,*Finger*=0.002'")
	fs.BoolVar(&quantize, "quantize", false, "then store rotation keys as normalized int16 quaternions and morph weight keys as normalized 16-bit integers (core glTF, no extension); translation, scale and cubic-spline rotation keys stay float")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("animcompress takes one animated .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		src, done, err := a.KitIO().ModelGLB("animcompress", in)
		if err != nil {
			return err
		}
		defer done()
		if out == "" {
			out = strings.TrimSuffix(in, filepath.Ext(in)) + ".compressed.glb"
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
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		object := false
		switch errorSpace {
		case "local":
			if set["shell"] || set["tol"] || set["bone-tol"] {
				return clicore.Usagef("-shell, -tol and -bone-tol require -error-space object")
			}
		case "object":
			object = true
			if fps > 0 || dropRest || set["channels"] {
				return clicore.Usagef("-error-space object cannot be combined with -fps, -drop-rest or -channels")
			}
		default:
			return clicore.Usagef("-error-space must be local or object, got %q", errorSpace)
		}
		if math.IsNaN(shell) || math.IsInf(shell, 0) || shell < 0 {
			return clicore.Usagef("-shell must be finite and >= 0, got %v", shell)
		}
		if math.IsNaN(objTol) || math.IsInf(objTol, 0) || objTol < 0 {
			return clicore.Usagef("-tol must be finite and >= 0, got %v", objTol)
		}
		boneTols, err := animrootmotion.ParseAnimDecimateBoneTols(boneTol)
		if err != nil {
			return clicore.Usagef("-bone-tol: %v", err)
		}

		doc := AnimbakeResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "animcompress"},
			Input:      in,
		}
		fail := func(err error) error {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}

		glb, err := os.ReadFile(src)
		if err != nil {
			return fail(err)
		}

		if object {
			outGLB, drep, err := animrootmotion.DecimateAnimGLBBytes(glb, animrootmotion.AnimDecimateOptions{
				Clips:            clips,
				PosTol:           posTol,
				PosTolSet:        true,
				RotTolDeg:        rotTol,
				RotTolSet:        true,
				ScaleTol:         scaleTol,
				ScaleTolSet:      true,
				WeightTol:        weightTol,
				WeightTolSet:     true,
				CollapseConstant: stripStatic,
				ErrorSpace:       errorSpace,
				Shell:            shell,
				ShellSet:         true,
				Tol:              objTol,
				TolSet:           true,
				BoneTols:         boneTols,
			})
			if err != nil {
				return fail(err)
			}
			return animbakeFinish(a, asJSON, &doc, out, outGLB, quantize, func() {
				drep.Input, drep.Output = in, out
				doc.Decimate = &drep
				if asJSON {
					return
				}
				fmt.Fprintf(a.Stdout, "animcompress: error-space=object clips=%d keyframes=%d->%d (%.1f%%) bytes=%d->%d (%.1f%%)\n",
					drep.ClipsProcessed, drep.OriginalKeyframes, drep.OutputKeyframes, drep.ReductionPct,
					drep.OriginalBytes, drep.OutputBytes, drep.BytesReductionPct)
				for _, c := range drep.Clips {
					bone := c.MaxObjectErrorBone
					if bone == "" {
						bone = "-"
					}
					fmt.Fprintf(a.Stdout, "  clip %q: keys=%d->%d bytes~%d->%d maxObjectError=%.6gm bone=%s\n",
						c.Clip, c.OriginalKeyframes, c.OutputKeyframes, c.EstimatedBytesBefore, c.EstimatedBytesAfter, c.MaxObjectError, bone)
				}
			})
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
			Channels:    strings.Split(channels, ","),
		})
		if err != nil {
			return fail(err)
		}
		return animbakeFinish(a, asJSON, &doc, out, outGLB, quantize, func() {
			doc.AnimCompressReport = &rep
			if asJSON {
				return
			}
			fmt.Fprintf(a.Stdout, "animcompress: clips=%d keyframes=%d->%d (%.1f%%) bytes=%d->%d (%.1f%%) pruned=%d maxPos=%.5gm maxRot=%.4gdeg\n",
				len(rep.Clips), rep.KeyframesBefore, rep.KeyframesAfter, rep.ReductionPercent,
				rep.BytesBefore, rep.BytesAfter, rep.ByteReductionPercent,
				rep.ChannelsPruned, rep.MaxPosError, rep.MaxRotErrorDeg)
			for _, c := range rep.Clips {
				fmt.Fprintf(a.Stdout, "  clip %q: %.3fs keys=%d->%d (%.1f%%) ch=%d->%d pruned=%d maxPos=%.5gm maxRot=%.4gdeg\n",
					c.Name, c.Duration, c.KeyframesBefore, c.KeyframesAfter, c.ReductionPercent,
					c.ChannelsBefore, c.ChannelsAfter, c.ChannelsPruned, c.MaxPosError, c.MaxRotErrorDeg)
			}
		})
	}
}

// animbakeFinish quantizes outGLB when asked, writes it to out, lets report fill doc and print its lines, and finishes the command.
func animbakeFinish(a *cliassemble2.App, asJSON bool, doc *AnimbakeResult, out string, outGLB []byte, quantize bool, report func()) error {
	fail := func(err error) error {
		return a.Fail(asJSON, doc, &doc.JSONResult, err)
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
	report()
	if !asJSON {
		if q := doc.Quantize; q != nil {
			fmt.Fprintf(a.Stdout, "  quantized: rotations=%d weights=%d float=%d bytes=%d->%d maxRot=%.4gdeg maxWeight=%.3g\n",
				q.Rotations, q.Weights, q.FloatRotations+q.FloatWeights, q.BytesBefore, q.BytesAfter, q.MaxRotErrorDeg, q.MaxWeightError)
		}
		fmt.Fprintf(a.Stdout, "wrote %s\n", out)
	}
	return a.Finish(asJSON, doc, &doc.JSONResult)
}
