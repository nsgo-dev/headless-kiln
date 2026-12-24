package cmdw

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animwarp"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// WarpwinCommand authors motion-warping windows for vault, climb, mantle and attack clips.
var WarpwinCommand = &clikit.Command{
	Name:    "warpwin",
	Args:    "<anim.glb>",
	Summary: "Author motion-warping windows (Unreal Motion Warping, Unity MatchTarget) for vault, climb and attack clips from -window spans or contact and lunge detection, measuring each window's root-motion delta and target offset and writing them to glTF extras, a JSON sidecar and Unity or Unreal shaped JSON",
	Define:  warpwinDefine,
}

type warpwinClip struct {
	Name     string            `json:"name"`
	Index    int               `json:"index"`
	Duration float64           `json:"duration"`
	Root     string            `json:"root"`
	Windows  []animwarp.Window `json:"windows"`
}

type warpwinResult struct {
	clikit.Result
	Input   string        `json:"input"`
	Clips   []warpwinClip `json:"clips"`
	Notes   []string      `json:"notes,omitempty"`
	Output  string        `json:"output,omitempty"`
	Sidecar string        `json:"sidecar,omitempty"`
	Engine  []string      `json:"engineFiles,omitempty"`
	Plot    string        `json:"plot,omitempty"`
}

type warpwinList []string

func (l *warpwinList) String() string     { return strings.Join(*l, " ") }
func (l *warpwinList) Set(s string) error { *l = append(*l, s); return nil }

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func warpwinDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		windows, targets                          warpwinList
		clip, rootNode, auto, effectors, effector string
		out, sidecar, engines, plot               string
		fps, minHeight, lungeSpeed                float64
		asJSON                                    bool
	)
	fs.Var(&windows, "window", "a warp window `name:start:end[:mode]`, repeatable: times in seconds or frames at -fps with an f suffix; mode is translation, rotation, both (default), scale-xy (ground plane only) or scale-z (height only), joined with + such as scale-xy+rotation")
	fs.StringVar(&auto, "auto", "", "detect windows: `contact` (a vault, climb or mantle: up to each moment hands or feet plant on a raised surface while the body travels on) or lunge (an attack's burst of root speed before impact), comma-separated for both")
	fs.StringVar(&clip, "clip", "", "animation clip `name` or 0-based index (every clip when listing; required with -window or -auto on a file of several clips)")
	fs.StringVar(&rootNode, "root-node", "", "root or hips node `name` whose motion is root motion (default: the highest animated node with a translation channel, preferring root, then hips or pelvis)")
	fs.Float64Var(&fps, "fps", 60, "sampling `rate` of the clip, and of f-suffixed -window times")
	fs.StringVar(&effectors, "effectors", "", "-auto contact: comma-separated `joints` that can plant (default: the rig's hands and feet)")
	fs.Float64Var(&minHeight, "min-height", 0.3, "-auto contact: how far a plant must be above the lowest point the effectors reach, in `meters`, to count as on a raised surface")
	fs.Float64Var(&lungeSpeed, "lunge-speed", 1.5, "-auto lunge: the least peak ground `speed` of the root, in m/s")
	fs.StringVar(&effector, "effector", "", "-window and -auto lunge: the `joint` whose position at a window's end is its target offset, such as the striking hand (default: the root itself)")
	fs.StringVar(&out, "o", "", "write a copy of the input with the windows in the clip's glTF extras.motion_warp to this `file` (.glb)")
	fs.StringVar(&sidecar, "sidecar", "", "write every clip's windows to this JSON `file`")
	fs.StringVar(&engines, "engine", "", "also write `nsgo` (an NSGo Game events sidecar of ranged motion_warp events), unity (MotionWarpBegin and MotionWarpEnd AnimationEvents with Animator.MatchTarget arguments) or unreal (AnimNotifyState_MotionWarping notify states) shaped JSON beside -sidecar or -o as <stem>.warp.<engine>.json, comma-separated for more than one")
	fs.StringVar(&plot, "plot", "", "draw the clip's root trajectory from above, authored and warped toward each -target, with the windows highlighted, to this `file` (.png)")
	fs.Var(&targets, "target", "-plot: a warp target `name:x,y,z[,yaw]` in the clip's space, meters and degrees, repeatable; each draws one warped playback")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("warpwin takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return clikit.Usagef("warpwin input %q must be a .glb file", in)
		}
		if fps <= 0 || fps > 1000 {
			return clikit.Usagef("-fps must be in (0, 1000], got %g", fps)
		}
		kinds := splitList(auto)
		for _, k := range kinds {
			if k != animwarp.AutoContact && k != animwarp.AutoLunge {
				return clikit.Usagef("-auto must be contact or lunge, got %q", k)
			}
		}
		engineList := splitList(engines)
		for _, e := range engineList {
			if !slices.Contains(animwarp.Engines, e) {
				return clikit.Usagef("-engine must be nsgo, unity or unreal, got %q", e)
			}
		}
		if out != "" && !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o %q must end with .glb", out)
		}
		if plot != "" && !strings.EqualFold(filepath.Ext(plot), ".png") {
			return clikit.Usagef("-plot %q must end with .png", plot)
		}
		if len(engineList) > 0 && out == "" && sidecar == "" {
			return clikit.Usagef("-engine writes beside -sidecar or -o; give one")
		}
		if len(targets) > 0 && plot == "" {
			return clikit.Usagef("-target is for -plot")
		}
		authoring := len(windows) > 0 || len(kinds) > 0
		if out != "" && !authoring {
			return clikit.Usagef("-o writes new windows; give -window or -auto")
		}
		specs := make([]animwarp.Spec, 0, len(windows))
		for _, s := range windows {
			sp, err := animwarp.ParseSpec(s, fps)
			if err != nil {
				return clikit.Usagef("-window: %v", err)
			}
			specs = append(specs, sp)
		}
		scenarios := make([]animwarp.Scenario, 0, len(targets))
		for _, s := range targets {
			sc, err := parseTarget(s)
			if err != nil {
				return clikit.Usagef("-target: %v", err)
			}
			scenarios = append(scenarios, sc)
		}

		doc := warpwinResult{Result: clikit.Result{Version: clikit.JSONVersion, Command: "warpwin"}, Input: in, Clips: []warpwinClip{}}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.Result)
		}
		glb, err := os.ReadFile(in)
		if err != nil {
			return fail(err)
		}
		model, err := gltf.Load(glb, nil)
		if err != nil {
			return fail(fmt.Errorf("load %s: %w", in, err))
		}
		if len(model.Animations) == 0 {
			return fail(errors.New("the model has no animations"))
		}
		var indices []int
		if clip != "" {
			ai := animcore.FindAnimationIndex(model, clip)
			if ai < 0 {
				if n, err := strconv.Atoi(clip); err == nil && n >= 0 && n < len(model.Animations) {
					ai = n
				}
			}
			if ai < 0 {
				return fail(fmt.Errorf("clip %q not found (available: %s)", clip, strings.Join(animcore.AvailableClipNames(model), ", ")))
			}
			indices = []int{ai}
		} else {
			if authoring && len(model.Animations) > 1 {
				return clikit.Usagef("the model has %d clips; name the one to author with -clip (%s)", len(model.Animations), strings.Join(animcore.AvailableClipNames(model), ", "))
			}
			for i := range model.Animations {
				indices = append(indices, i)
			}
		}
		if plot != "" && len(indices) != 1 {
			return clikit.Usagef("-plot draws one clip; name it with -clip")
		}
		opts := animwarp.DetectOptions{Effectors: splitList(effectors), MinHeight: minHeight, LungeSpeed: lungeSpeed, Effector: effector}
		var eff []string
		if effector != "" {
			eff = []string{effector}
		}
		var loaded []*animwarp.Clip
		var problems []error
		for _, ai := range indices {
			c, err := animwarp.LoadClip(model, ai, rootNode, fps)
			if err != nil {
				return fail(err)
			}
			loaded = append(loaded, c)
			var ws []animwarp.Window
			if authoring {
				for _, sp := range specs {
					w, err := c.WindowFromSpec(sp, eff)
					if err != nil {
						return fail(err)
					}
					ws = append(ws, w)
				}
				for _, k := range kinds {
					detect := c.DetectContact
					if k == animwarp.AutoLunge {
						detect = c.DetectLunge
					}
					found, notes, err := detect(opts)
					if err != nil {
						return fail(err)
					}
					ws = append(ws, found...)
					doc.Notes = append(doc.Notes, notes...)
				}
				if len(ws) == 0 {
					return fail(fmt.Errorf("clip %q: -auto %s found no windows", c.Name, auto))
				}
			} else {
				cw, err := animwarp.ParseExtras(model.Animations[ai].Extras)
				if err != nil {
					return fail(fmt.Errorf("clip %q: %w", c.Name, err))
				}
				if cw != nil {
					ws = cw.Windows
				}
			}
			animwarp.SortWindows(ws)
			if err := animwarp.Validate(ws, c.Duration, c.Track); err != nil {
				problems = append(problems, fmt.Errorf("clip %q: %w", c.Name, err))
			}
			if ws == nil {
				ws = []animwarp.Window{}
			}
			doc.Clips = append(doc.Clips, warpwinClip{Name: c.Name, Index: ai, Duration: animcore.R6(c.Duration), Root: c.Root, Windows: ws})
		}
		if err := errors.Join(problems...); err != nil {
			return fail(err)
		}

		sc := animwarp.Sidecar{Model: filepath.Base(in)}
		for _, c := range doc.Clips {
			if len(c.Windows) > 0 {
				sc.Clips = append(sc.Clips, animwarp.SidecarClip{Name: c.Name, Duration: c.Duration, Root: c.Root, Windows: c.Windows})
			}
		}
		if out != "" {
			c := doc.Clips[0]
			sc.Model = filepath.Base(out)
			res, err := animwarp.SetExtrasGLB(glb, c.Index, &animwarp.ClipWarp{Version: animwarp.Version, Root: c.Root, Windows: c.Windows})
			if err != nil {
				return fail(err)
			}
			if err := mediaexr.WriteFile(out, res); err != nil {
				return fail(err)
			}
			doc.Output = out
		}
		if sidecar != "" {
			raw, err := animwarp.EncodeSidecar(sc)
			if err != nil {
				return fail(err)
			}
			if err := mediaexr.WriteFile(sidecar, raw); err != nil {
				return fail(err)
			}
			doc.Sidecar = sidecar
		}
		for _, e := range engineList {
			base := sidecar
			if base == "" {
				base = out
			}
			stem := strings.TrimSuffix(base, filepath.Ext(base))
			stem = strings.TrimSuffix(stem, ".warp")
			path := stem + ".warp." + e + ".json"
			raw, err := animwarp.EncodeEngine(e, sc)
			if err != nil {
				return fail(err)
			}
			if err := mediaexr.WriteFile(path, raw); err != nil {
				return fail(err)
			}
			doc.Engine = append(doc.Engine, path)
		}
		if plot != "" {
			c := doc.Clips[0]
			for _, s := range scenarios {
				if !hasTarget(c.Windows, s.Window) {
					return fail(fmt.Errorf("-target %q names no window of clip %q", s.Window, c.Name))
				}
			}
			img := animwarp.Plot(loaded[0], c.Windows, scenarios, fps, 1280, 720)
			if err := mediaexr.WritePNG(plot, img); err != nil {
				return fail(err)
			}
			doc.Plot = plot
		}
		if !asJSON {
			printWarpwin(a, &doc)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func hasTarget(ws []animwarp.Window, name string) bool {
	for _, w := range ws {
		if w.Target == name {
			return true
		}
	}
	return false
}

func parseTarget(s string) (animwarp.Scenario, error) {
	name, coords, ok := strings.Cut(s, ":")
	name = strings.TrimSpace(name)
	if !ok || name == "" {
		return animwarp.Scenario{}, fmt.Errorf("%q: want name:x,y,z[,yaw]", s)
	}
	parts := strings.Split(coords, ",")
	if len(parts) != 3 && len(parts) != 4 {
		return animwarp.Scenario{}, fmt.Errorf("%q: want name:x,y,z[,yaw]", s)
	}
	var v [4]float64
	for i, p := range parts {
		f, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return animwarp.Scenario{}, fmt.Errorf("%q: %q is not a number", s, p)
		}
		v[i] = f
	}
	return animwarp.Scenario{Window: name, Target: animwarp.Transform{Pos: [3]float64{v[0], v[1], v[2]}, Yaw: v[3] * math.Pi / 180}}, nil
}

func printWarpwin(a *clikit.IO, doc *warpwinResult) {
	for _, c := range doc.Clips {
		fmt.Fprintf(a.Stdout, "%s (%.3fs, root %s): %d window(s)\n", c.Name, c.Duration, c.Root, len(c.Windows))
		for _, w := range c.Windows {
			d, o := w.RootDelta, w.TargetOffset
			fmt.Fprintf(a.Stdout, "  %-12s %.3f-%.3fs  warp %-9s %-7s delta (%.3f, %.3f, %.3f) yaw %.1f  offset (%.3f, %.3f, %.3f)\n",
				w.Target, w.Start, w.End, strings.Join(w.Warp, "+"), w.Source,
				d.Translation[0], d.Translation[1], d.Translation[2], d.YawDegrees, o[0], o[1], o[2])
		}
	}
	for _, n := range doc.Notes {
		fmt.Fprintf(a.Stderr, "note: %s\n", n)
	}
	for _, f := range append([]string{doc.Output, doc.Sidecar, doc.Plot}, doc.Engine...) {
		if f != "" {
			fmt.Fprintf(a.Stdout, "wrote %s\n", f)
		}
	}
}
