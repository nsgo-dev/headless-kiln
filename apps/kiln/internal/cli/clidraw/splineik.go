package clidraw

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
)

var SplineikCommand = &cliassemble2.Command{
	Name:    "splineik",
	Args:    "<input.glb>",
	Summary: "Bake a Blender-style Spline IK constraint, a bone chain (tail, tentacle, rope, snake, cable) following a curve, into a .glb clip",
	Define:  splineikDefine,
}

type splineikResult struct {
	clicore.JSONResult
	*animrootmotion.SplineIKReport
}

// splineikList parses comma-separated numbers, one per curve point.
func splineikList(name, s string, n int) ([]float64, error) {
	parts := strings.Split(s, ",")
	if len(parts) != n {
		return nil, fmt.Errorf("-%s has %d values for %d curve points", name, len(parts), n)
	}
	out := make([]float64, n)
	for i, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil {
			return nil, fmt.Errorf("-%s: %q is not a number", name, p)
		}
		out[i] = v
	}
	return out, nil
}

func splineikDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		tip, curveFile, points, hooks, spline, twist, radius string
		fit, yScale, xzScale, influence                      string
		count, frames, fps                                   int
		even, useRadius, asJSON                              bool
		clip, newClip, out                                   string
	)
	fs.StringVar(&tip, "chain", "", "tip `joint` of the chain, Blender's owner bone; its tail ends the chain")
	fs.IntVar(&count, "count", 0, "bones in the chain from the tip towards the root, Blender's chain count (`N`, 0 = to the root joint)")
	fs.StringVar(&curveFile, "curve", "", "world-space curve `file` in kiln curve's YAML (points with pos, tilt, radius and handles, spline, closed, sag, twist)")
	fs.StringVar(&points, "points", "", "world-space curve control `points` as x,y,z;x,y,z;..., instead of -curve")
	fs.StringVar(&hooks, "hooks", "", "comma-separated `nodes`, one per curve point, whose positions in the clip move the points as Blender's hooks do; alone they make the points")
	fs.StringVar(&spline, "spline", "", "curve interpolation `type`: catmull-rom (default), bezier, polyline or nurbs")
	fs.StringVar(&twist, "twist", "", "per-point tilt in `degrees`, comma-separated, rolling the bones about the curve")
	fs.StringVar(&radius, "radius", "", "per-point radius `factors`, comma-separated, for -use-curve-radius")
	fs.StringVar(&fit, "fit", animrootmotion.SplineIKFitCurve, "`mode`: curve scales the chain to span the whole curve, chain keeps its length")
	fs.BoolVar(&even, "even", false, "space the joints evenly instead of by bone length")
	fs.StringVar(&yScale, "y-scale", animrootmotion.SplineIKYScaleFit, "bone Y scale `mode`: fit stretches each bone to its joints, none keeps the rest scale, bone-original the clip's")
	fs.StringVar(&xzScale, "xz-scale", animrootmotion.SplineIKXZScaleNone, "bone X and Z scale `mode`: none (rest), bone-original (the clip's), inverse or volume-preserve of the Y stretch")
	fs.BoolVar(&useRadius, "use-curve-radius", false, "scale the bones' X and Z by the curve's point radius")
	fs.StringVar(&influence, "influence", "1", "blend over the clip's pose, a `number` in [0, 1] or t:v,t:v keys")
	fs.StringVar(&clip, "clip", "", "animation `clip` name or 0-based index to sample and write (the only clip when omitted; required when the model has several)")
	fs.StringVar(&newClip, "new-clip", "", "create a clip of this `name` from the rest pose instead, with -frames samples at -fps")
	fs.IntVar(&frames, "frames", 0, "sample `count` of a -new-clip clip")
	fs.IntVar(&fps, "fps", 30, "samples per `second` added to the clip's key times (0 to 240; 0 samples at key times only), also the rate of -new-clip")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("splineik takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return clicore.Usagef("splineik input %q must be a .glb file", in)
		}
		if out == "" || !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("splineik requires -o <output.glb>")
		}
		if tip == "" {
			return clicore.Usagef("splineik needs -chain <tip joint>")
		}
		if fps < 0 || fps > animcore.MaxFPS {
			return clicore.Usagef("-fps must be between 0 and %d, got %d", animcore.MaxFPS, fps)
		}
		if newClip != "" {
			if clip != "" {
				return clicore.Usagef("use -clip or -new-clip, not both")
			}
			if frames < 1 || fps < 1 {
				return clicore.Usagef("-new-clip needs -frames >= 1 and -fps >= 1")
			}
		} else if frames != 0 {
			return clicore.Usagef("-frames applies only to -new-clip")
		}
		for _, m := range [][]string{{"fit", fit, animrootmotion.SplineIKFitChain, animrootmotion.SplineIKFitCurve}, {"y-scale", yScale, animrootmotion.SplineIKYScaleNone, animrootmotion.SplineIKYScaleFit, animrootmotion.SplineIKYScaleOriginal}, {"xz-scale", xzScale, animrootmotion.SplineIKXZScaleNone, animrootmotion.SplineIKXZScaleOriginal, animrootmotion.SplineIKXZScaleInverse, animrootmotion.SplineIKXZScaleVolume}} {
			if !slices.Contains(m[2:], m[1]) {
				return clicore.Usagef("-%s must be one of %s, got %q", m[0], strings.Join(m[2:], ", "), m[1])
			}
		}
		if curveFile != "" && points != "" {
			return clicore.Usagef("use -curve or -points, not both")
		}
		if curveFile == "" && points == "" && hooks == "" {
			return clicore.Usagef("splineik needs a curve: -curve <file>, -points or -hooks")
		}
		if hooks != "" && points != "" {
			return clicore.Usagef("-hooks place the points; use them alone or with -curve, not with -points")
		}

		var spec scenescatter.CurveMeshSpec
		var err error
		switch {
		case curveFile != "":
			data, err := os.ReadFile(curveFile)
			if err != nil {
				return clicore.Usagef("-curve: %v", err)
			}
			if spec, err = scenescatter.ParseCurveSpec(data); err != nil {
				return clicore.Usagef("%s: %v", curveFile, err)
			}
		case points != "":
			if spec.Points, err = scenescatter.ParseCurvePointsFlag(points); err != nil {
				return clicore.Usagef("-points: %v", err)
			}
		}
		var hookNodes []string
		if hooks != "" {
			for h := range strings.SplitSeq(hooks, ",") {
				hookNodes = append(hookNodes, strings.TrimSpace(h))
			}
			if len(spec.Points) == 0 {
				spec.Points = make([]scenescatter.CurveControlPoint, len(hookNodes))
			}
		}
		if spline != "" {
			if err := clikit.CheckValue("spline", spline, curveSplines...); err != nil {
				return err
			}
			spec.Spline = spline
		}
		if twist != "" {
			vals, err := splineikList("twist", twist, len(spec.Points))
			if err != nil {
				return clicore.Usagef("%v", err)
			}
			for i, v := range vals {
				spec.Points[i].TiltDeg = v
			}
		}
		if radius != "" {
			vals, err := splineikList("radius", radius, len(spec.Points))
			if err != nil {
				return clicore.Usagef("%v", err)
			}
			for i, v := range vals {
				spec.Points[i].Radius = &v
			}
		}
		inf, err := animrootmotion.ParseSplineIKInfluence(influence)
		if err != nil {
			return clicore.Usagef("-influence: %v", err)
		}

		doc := splineikResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "splineik"}}
		rep, err := animrootmotion.ApplySplineIKFile(in, out, animrootmotion.SplineIKOptions{
			Clip: clip, NewClip: newClip, Frames: frames, FPS: fps, Tip: tip, Count: count, Curve: spec, Hooks: hookNodes,
			Fit: fit, Even: even, YScale: yScale, XZScale: xzScale, UseCurveRadius: useRadius, Influence: inf,
		})
		if err != nil {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}
		doc.SplineIKReport = &rep
		if !asJSON {
			fmt.Fprintf(a.Stdout, "splineik: clip=%q bones=%v frames=%d duration=%.3fs\n", rep.Clip, rep.Bones, rep.Frames, rep.Duration)
			fmt.Fprintf(a.Stdout, "  fit=%s y-scale=%s xz-scale=%s: chain %.4g m on a curve of %.4g..%.4g m, scaled %.4g..%.4g, %d frames solved, %d past the end\n", rep.Fit, rep.YScale, rep.XZScale, rep.ChainLength, rep.CurveLength[0], rep.CurveLength[1], rep.ChainScale[0], rep.ChainScale[1], rep.FramesSolved, rep.PastEnd)
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
