package clidraw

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var DqsCommand = &cliassemble2.Command{
	Name:    "dqs",
	Args:    "<rig.glb|.gltf|.usda|.usdz|.dae>",
	Summary: "Skin a model by dual quaternions, Blender's Armature modifier with Preserve Volume, so twisted and bent joints keep their volume: freeze one pose into a static mesh, or bake a whole clip's difference from linear blend skinning into per-frame morph targets that keep the skin",
	Define:  defineDQS,
}

type DqsResult struct {
	clicore.JSONResult
	Input  string `json:"input"`
	Output string `json:"output,omitempty"`
	Bytes  int    `json:"bytes,omitempty"`
	sceneclothproxy.DQSReport
}

func defineDQS(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out, clip, poseFile string
		vgroup, prefix      string
		timeSec, mix        float64
		frame, fps          int
		all, invertVG       bool
		asJSON              bool
	)
	fs.StringVar(&out, "o", "", "output `.glb` (default out/<name>-dqs.glb)")
	fs.StringVar(&clip, "clip", "", "embedded glTF clip `name` or 0-based index to pose from or, with -all, to bake (the only clip when omitted, required when there are several; the rest pose when there is none)")
	fs.Float64Var(&timeSec, "t", 0, "pose time in `seconds` within -clip; excludes -frame")
	fs.IntVar(&frame, "frame", 0, "1-based pose `frame` n at t=(n-1)/fps within -clip; excludes -t")
	fs.IntVar(&fps, "fps", animcore.DefaultFPS, fmt.Sprintf("frame `rate` (1-%d) for -frame and for the frames -all samples", animcore.MaxFPS))
	fs.StringVar(&poseFile, "pose", "", "*.pose.yaml `file` (from kiln pose save) to pose the rig with instead of -clip")
	fs.BoolVar(&all, "all", false, "bake each frame of -clip's difference from linear blend skinning into morph targets driven by a weights channel, keeping the skin, instead of freezing one pose")
	fs.StringVar(&prefix, "name", sceneclothproxy.DefaultDQSPrefix, "-all: morph target name `prefix`; targets are <prefix>.<clip>.<frame>")
	fs.Float64Var(&mix, "mix", 1, "`amount` in [0, 1] from linear blend (0) to dual quaternion skinning (1); Blender has no such control")
	fs.StringVar(&vgroup, "vgroup", "", "limit the effect per vertex by a `channel`: joint:<name> (its skin weight) or color:r|g|b|a")
	fs.BoolVar(&invertVG, "invert-vgroup", false, "invert the -vgroup weights")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("dqs takes one skinned .glb, .gltf, .usda, .usdz or .dae, got %d arguments", len(args))
		}
		in := args[0]
		if ext := strings.ToLower(filepath.Ext(in)); ext != ".glb" && ext != ".gltf" && !climesh.IsUSD(in) && !climesh.IsCollada(in) {
			return clicore.Usagef("dqs input %q must be a .glb, .gltf, .usda, .usdz or .dae", in)
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if set["t"] && set["frame"] {
			return clicore.Usagef("-t and -frame are mutually exclusive")
		}
		if poseFile != "" && (set["clip"] || set["t"] || set["frame"] || all) {
			return clicore.Usagef("-pose excludes -clip, -t, -frame and -all")
		}
		if all && (set["t"] || set["frame"]) {
			return clicore.Usagef("-all bakes the whole clip and takes neither -t nor -frame")
		}
		if set["name"] && !all {
			return clicore.Usagef("-name applies only with -all")
		}
		if math.IsNaN(timeSec) || math.IsInf(timeSec, 0) || timeSec < 0 {
			return clicore.Usagef("-t must be finite and >= 0, got %v", timeSec)
		}
		if set["frame"] && frame < 1 {
			return clicore.Usagef("-frame is 1-based, got %d", frame)
		}
		if fps < 1 || fps > animcore.MaxFPS {
			return clicore.Usagef("-fps must be between 1 and %d, got %d", animcore.MaxFPS, fps)
		}
		if strings.TrimSpace(prefix) == "" {
			return clicore.Usagef("-name must not be empty")
		}
		if invertVG && vgroup == "" {
			return clicore.Usagef("-invert-vgroup needs -vgroup")
		}
		opts := sceneclothproxy.DQSOptions{Mix: mix, VGroup: vgroup, InvertVGroup: invertVG}
		if err := sceneclothproxy.ValidateDQSOptions(opts); err != nil {
			return clicore.Usagef("%v", err)
		}
		if out == "" {
			out = filepath.Join("out", strings.TrimSuffix(filepath.Base(in), filepath.Ext(in))+"-dqs.glb")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}

		doc := DqsResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "dqs"}, Input: in}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		var pose sceneclothproxy.CorrectivePose
		if poseFile != "" {
			raw, err := os.ReadFile(poseFile)
			if err != nil {
				return fail(err)
			}
			if pose.Pose, err = scenelod.UnmarshalPoseYAML(raw); err != nil {
				return fail(fmt.Errorf("-pose %s: %w", poseFile, err))
			}
		}
		sc, ds, err := climesh.LoadMeshInput(in)
		if err != nil && sc == nil {
			return fail(err)
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		var anims []scenemodel.GLBAnimation
		if all {
			anims, doc.DQSReport, err = sceneclothproxy.DQSClip(sc.Built, clip, fps, prefix, opts)
		} else {
			pose.Clip, pose.Time = clip, timeSec
			if set["frame"] {
				pose.Time = float64(frame-1) / float64(fps)
			}
			doc.DQSReport, err = sceneclothproxy.DQSPose(sc.Built, pose, opts)
		}
		if err != nil {
			return fail(err)
		}
		outBytes, _, err := sceneexportglb.ExportGLB(sc.Built, anims)
		if err != nil {
			return fail(err)
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return fail(err)
		}
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return fail(err)
		}
		doc.Output, doc.Bytes = out, len(outBytes)
		if !asJSON {
			rep := doc.DQSReport
			what := "rest pose"
			switch {
			case all:
				what = fmt.Sprintf("clip %q, %d frames as morph targets", rep.Clip, rep.Frames)
			case poseFile != "":
				what = "pose " + poseFile
			case rep.Clip != "":
				what = fmt.Sprintf("clip %q at %.3fs", rep.Clip, rep.Time)
			}
			fmt.Fprintf(a.Stdout, "%s (%s; %d vertices, max change from linear blend %.4f, mean %.4f; %d bytes)\n", out, what, rep.Vertices, rep.MaxCorrection, rep.MeanCorrection, doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
