package climatops

import (
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

var GripCommand = &cliassemble2.Command{
	Name:    "grip",
	Args:    "<rig.glb>",
	Summary: "Pose a humanoid's fingers as a *.pose.yaml hand pose: curl them round a held prop (a .glb, put in the palm by its socket_grip node, or a node of the rig) until they touch it, or set a preset (fist, relaxed, point, pinch, pistol, rifle_foregrip, sword, torch); optionally hold the pose over a clip as an override layer; it adds no prop to the rig, which kiln socket -attach prop.glb:RightHand does, at the same place in the palm",
	Define:  defineGrip,
}

type gripResult struct {
	clicore.JSONResult
	Input     string                 `json:"input"`
	Output    string                 `json:"output,omitempty"`
	Prop      string                 `json:"prop,omitempty"`
	Placement *animbvh.GripPlacement `json:"placement,omitempty"`
	Clip      string                 `json:"clip,omitempty"`
	GLB       string                 `json:"glb,omitempty"`
	*animbvh.GripReport
}

func defineGrip(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	var (
		out, hand, preset, prop, clip, glbOut, name string
		skin, maxCurl                               float64
		inPlace, asJSON                             bool
	)
	fs.StringVar(&out, "o", "", "output `file` (.pose.yaml) (default <stem>.<preset or grip>-<hand>.pose.yaml)")
	fs.StringVar(&hand, "hand", "right", "the `hand` to pose: left, right, or both (presets only)")
	fs.StringVar(&preset, "preset", "", fmt.Sprintf("a hand shape without a prop, by `name`: %s", strings.Join(animbvh.HandPresets, ", ")))
	fs.StringVar(&prop, "prop", "", "the held `prop`: a .glb file, put in the palm by its socket_grip node or, without one, by its handle unless it already lies in the hand, or the name of a node of the rig")
	fs.BoolVar(&inPlace, "in-place", false, "keep a prop .glb where it is instead of putting it in the palm")
	fs.Float64Var(&skin, "skin", animbvh.DefaultGripSkin, "the gap in `metres` the fingers stop at from the prop")
	fs.Float64Var(&maxCurl, "max-curl", 1, "scale each finger joint's range of curl by `factor` (0-2]")
	fs.StringVar(&name, "name", "", "the pose's `name` (default the preset, or grip)")
	fs.StringVar(&clip, "clip", "", "also hold the hand pose over the rig's `clip`, a name or 0-based index, replacing its finger curves, and write the rig to -glb")
	fs.StringVar(&glbOut, "glb", "", "output `file` (.glb) of -clip (default <stem>.grip.glb)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 || !strings.EqualFold(filepath.Ext(args[0]), ".glb") {
			return clicore.Usagef("grip takes one rig .glb, got %q", args)
		}
		if (preset == "") == (prop == "") {
			return clicore.Usagef("grip needs either -preset or -prop")
		}
		if preset != "" && !slices.Contains(animbvh.HandPresets, preset) {
			return clicore.Usagef("-preset must be one of %s, got %q", strings.Join(animbvh.HandPresets, ", "), preset)
		}
		var hands []int
		switch hand {
		case "left":
			hands = []int{0}
		case "right":
			hands = []int{1}
		case "both":
			if prop != "" {
				return clicore.Usagef("-hand both poses presets; a prop is held in one hand")
			}
			hands = []int{0, 1}
		default:
			return clicore.Usagef("-hand must be left, right or both, got %q", hand)
		}
		if math.IsNaN(skin) || skin < 0 {
			return clicore.Usagef("-skin must be >= 0, got %g", skin)
		}
		if math.IsNaN(maxCurl) || maxCurl <= 0 || maxCurl > 2 {
			return clicore.Usagef("-max-curl must be in (0, 2], got %g", maxCurl)
		}
		if inPlace && !isGLBPath(prop) {
			return clicore.Usagef("-in-place needs a -prop .glb file")
		}
		if glbOut != "" && clip == "" {
			return clicore.Usagef("-glb writes -clip; give -clip")
		}
		in := args[0]
		stem := strings.TrimSuffix(in, filepath.Ext(in))
		label := preset
		if label == "" {
			label = "grip"
		}
		if name == "" {
			name = label
		}
		if out == "" {
			out = fmt.Sprintf("%s.%s-%s.pose.yaml", stem, label, hand)
		}
		if !strings.HasSuffix(out, ".pose.yaml") {
			return clicore.Usagef("-o must end in .pose.yaml, got %q", out)
		}
		if clip != "" {
			if glbOut == "" {
				glbOut = stem + ".grip.glb"
			}
			if !strings.EqualFold(filepath.Ext(glbOut), ".glb") {
				return clicore.Usagef("-glb must end in .glb, got %q", glbOut)
			}
		}
		doc := gripResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "grip", Diagnostics: []diag.Diagnostic{}}, Input: in, Prop: prop}
		fail := func(err error) error {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}
		raw, err := os.ReadFile(in)
		if err != nil {
			return fail(err)
		}
		rig, err := modelfile.Load(raw, nil)
		if err != nil {
			return fail(fmt.Errorf("grip: %w", err))
		}
		o := animbvh.GripOptions{Hands: hands, Preset: preset, Skin: skin, MaxCurl: maxCurl, Name: name, Source: filepath.Base(in)}
		if prop != "" {
			if isGLBPath(prop) {
				praw, err := os.ReadFile(prop)
				if err != nil {
					return fail(err)
				}
				pdoc, err := modelfile.Load(praw, nil)
				if err != nil {
					return fail(fmt.Errorf("grip: prop: %w", err))
				}
				tris, socket := animbvh.PropTriangles(pdoc, -1)
				if socket == nil && !inPlace && !animbvh.InHand(rig, hands[0], tris) {
					// A prop that lies away from the hand is a model of its own, held by its handle.
					held := animbvh.HeldSocket(tris)
					socket = &held
				}
				if socket != nil && !inPlace {
					placed, place, err := animbvh.PlaceGripProp(rig, hands[0], tris, *socket, skin)
					if err != nil {
						return fail(err)
					}
					tris, doc.Placement = placed, &place
				}
				o.Prop = tris
			} else {
				ni := slices.IndexFunc(rig.Nodes, func(n gltf.Node) bool { return n.Name == prop })
				if ni < 0 {
					return fail(fmt.Errorf("grip: the rig has no node %q", prop))
				}
				o.Prop, _ = animbvh.PropTriangles(rig, ni)
			}
			if len(o.Prop) == 0 {
				return fail(fmt.Errorf("grip: the prop %q has no triangles", prop))
			}
		}
		asset, rep, err := animbvh.HandPose(rig, o)
		if err != nil {
			return fail(err)
		}
		doc.GripReport = &rep
		encoded, err := scenelod.MarshalPoseYAML(asset)
		if err != nil {
			return fail(err)
		}
		if clip != "" {
			an, _, err := animbvh.OverrideClip(rig, clip, asset)
			if err != nil {
				return fail(err)
			}
			data, _, err := scenecore6.AppendGLBAnimations(raw, []scenecore4.GLBNodeAnimation{an})
			if err != nil {
				return fail(err)
			}
			if err := mediaexr.WriteFile(glbOut, data); err != nil {
				return fail(err)
			}
			doc.Clip, doc.GLB = clip, glbOut
		}
		if err := mediaexr.WriteFile(out, encoded); err != nil {
			return fail(err)
		}
		doc.Output = out
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			fmt.Fprintf(w, "%s: %d finger joints", out, rep.Bones)
			if doc.GLB != "" {
				fmt.Fprintf(w, ", held over clip %q in %s", clip, doc.GLB)
			}
			fmt.Fprintln(w)
			for _, h := range rep.Hands {
				for _, f := range h.Fingers {
					curl := make([]string, len(f.Curl))
					for i, c := range f.Curl {
						curl[i] = fmt.Sprintf("%.1f", c)
					}
					fmt.Fprintf(w, "  %-5s %-6s curl %s deg", h.Side, f.Finger, strings.Join(curl, "/"))
					if f.Contact {
						fmt.Fprintf(w, ", touches at %s, %.1f mm off", f.Joint, 1000**f.Gap)
					} else if prop != "" {
						fmt.Fprint(w, ", no contact")
					}
					fmt.Fprintln(w)
				}
			}
			if p := doc.Placement; p != nil {
				fmt.Fprintf(w, "prop origin at %g,%g,%g rotated %g,%g,%g,%g (handle radius %.1f mm)\n", p.Translation[0], p.Translation[1], p.Translation[2], p.Rotation[0], p.Rotation[1], p.Rotation[2], p.Rotation[3], 1000*p.Radius)
			}
		})
	}
}

func isGLBPath(p string) bool { return strings.EqualFold(filepath.Ext(p), ".glb") }
