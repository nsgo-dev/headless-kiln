package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/game/pkg/scene3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// inspectCommand reports what a scene built, measured on the CPU, with every diagnostic.
var inspectCommand = &command{
	name:    "inspect",
	args:    "<scene.yaml>",
	summary: "Report the built scene's counts, bounds, camera, lights, islands and, with -anim, its animation over every frame, with every diagnostic; CPU only unless -render",
	define:  defineInspect,
}

// checkCommand runs every check that needs no rendering and reports only the findings.
var checkCommand = &command{
	name:    "check",
	args:    "<scene.yaml>",
	summary: "Check the scene and the -anim cutscene on the CPU (schema, lint, build, framing, animation sweep over every frame) and print the findings; exit 1 on any error",
	define:  defineCheck,
}

// inspectResult is the JSON document kiln inspect -json writes.
type inspectResult struct {
	result
	Scene   inspectScene      `json:"scene"`
	Camera  *scene.CameraInfo `json:"camera,omitempty"`
	Nodes   []scene.NodeInfo  `json:"nodes,omitempty"`
	Lights    []scene.LightInfo   `json:"lights"`
	Islands   []scene.Island      `json:"islands"`
	Lightmaps *scene.LightmapInfo `json:"lightmaps,omitempty"`
	// Animation is what the sweep over every frame measured; present with -anim.
	Animation *anim.Analysis `json:"animation,omitempty"`
	// Tracks holds, for each -track id, its world position at every frame: tracks[id][n-1] is frame n.
	Tracks map[string][]scene.Vec `json:"tracks,omitempty"`
	Render *inspectRender         `json:"render,omitempty"`
}

// inspectScene says what was inspected and at which pose, with the scene's size.
type inspectScene struct {
	File string `json:"file"`
	Anim string `json:"anim,omitempty"`
	// Time is the pose time in seconds; Frame is the 1-based frame it came from when -frame was given.
	Time        float64       `json:"time"`
	Frame       int           `json:"frame,omitempty"`
	GOARCH      string        `json:"goarch"`
	Counts      *scene.Counts `json:"counts,omitempty"`
	WorldBounds *scene.Box    `json:"worldBounds,omitempty"`
}

// inspectRender is what kiln inspect -render measured on one rendered frame.
type inspectRender struct {
	Width            int    `json:"width"`
	Height           int    `json:"height"`
	SS               int    `json:"ss"`
	MSAA             int    `json:"msaa"`
	FXAA             bool   `json:"fxaa"`
	FogShadowSamples int    `json:"fogShadowSamples"`
	PixelSHA256      string `json:"pixelSha256"`
	MS               int64  `json:"ms"`
	renderStats
}

// checkResult is the JSON document kiln check -json writes.
type checkResult struct {
	result
	Scene string `json:"scene"`
	Anim  string `json:"anim,omitempty"`
}

func defineInspect(a *app, fs *flag.FlagSet) func(args []string) error {
	c := addCommon(fs, true, true)
	var (
		doRender, nodes bool
		track           string
	)
	fs.BoolVar(&doRender, "render", false, "also render one frame at -size and -ss: adds the render stats, each node's visibleAfterRender and the empty-render check. It costs as much as kiln render")
	fs.StringVar(&track, "track", "", "comma-separated object `ids` whose world position is reported at every frame of -anim")
	fs.BoolVar(&nodes, "nodes", false, "add one record per object: world transform, bounds, triangles and where it lands on screen")
	return func(args []string) error {
		if err := c.validate(fs); err != nil {
			return err
		}
		if len(args) != 1 {
			return usagef("inspect takes one scene file, got %d arguments", len(args))
		}
		if c.tSet && c.anim == "" {
			return usagef("-t needs -anim: without an animation nothing moves")
		}
		tracked, err := parseIDs(track)
		if err != nil {
			return err
		}
		if len(tracked) > 0 && c.anim == "" {
			return usagef("-track needs -anim, whose frames it samples")
		}
		scenePath := args[0]
		in, err := loadRenderInputs(scenePath, c)
		if err != nil {
			return err
		}
		doc := inspectResult{
			result: result{Version: jsonVersion, Command: "inspect", Diagnostics: in.ds},
			Scene:  inspectScene{File: scenePath, Anim: c.anim, Time: c.t, GOARCH: runtime.GOARCH},
			Lights: []scene.LightInfo{}, Islands: []scene.Island{},
		}
		if in.sc.Built == nil {
			return a.finishReport(c.json, &doc, &doc.result, nil)
		}
		opts := scene.InspectOptions{Width: c.size.W, Height: c.size.H, ShadowRes: c.shadow, Nodes: nodes}
		var t time.Duration
		if in.clip != nil {
			if t, err = c.poseTime(in.clip); err != nil {
				return err
			}
			doc.Scene.Frame, doc.Scene.Time = c.frame, t.Seconds()
			// Sweep poses every frame and puts the scene back, so the pose to inspect comes after it.
			analysis, sds := anim.Sweep(in.clip, tracked)
			doc.Diagnostics = append(doc.Diagnostics, sds...)
			doc.Animation = analysis
			doc.Tracks = roundTracks(analysis.Tracks)
			in.clip.Pose(t)
			opts.AnimatedBy = in.clip.AnimatedBy
			opts.Camera, opts.CameraTrack = cutsceneCamera(in.clip, t)
		}
		rep, ids := scene.Inspect(in.sc, opts)
		doc.Diagnostics = append(doc.Diagnostics, in.poseFindings(ids)...)
		doc.Scene.Counts, doc.Scene.WorldBounds = &rep.Counts, rep.WorldBounds
		doc.Camera, doc.Nodes, doc.Lights, doc.Islands, doc.Lightmaps = rep.Camera, rep.Nodes, rep.Lights, rep.Islands, rep.Lightmaps
		if doRender && rep.Camera != nil {
			if err := renderOnce(&doc, in, c, scenePath, t); err != nil {
				return err
			}
		}
		diag.Sort(doc.Diagnostics)
		return a.finishReport(c.json, &doc, &doc.result, func(w io.Writer) { writeInspectSummary(w, &doc) })
	}
}

// renderOnce renders the scene's current pose, at t of the cutscene when there is one, for kiln inspect -render and records the stats and which nodes survived culling.
func renderOnce(doc *inspectResult, in *renderInputs, c *common, scenePath string, t time.Duration) error {
	sess, err := render.NewSession(in.sc.Built, c.renderOptions())
	if err != nil {
		return err
	}
	cam, _, ok := frameCamera(in.clip, t, sess)
	if !ok {
		return errors.Join(errors.New("the scene has no camera"), sess.Close())
	}
	img, st, ferr := sess.Frame(cam)
	if ferr != nil && !errors.Is(ferr, render.ErrEmptyRender) {
		return errors.Join(ferr, sess.Close())
	}
	for i := range doc.Nodes {
		v := sess.Visible(doc.Nodes[i].ID)
		doc.Nodes[i].VisibleAfterRender = &v
	}
	if err := sess.Close(); err != nil {
		return err
	}
	if ferr != nil {
		doc.Diagnostics = append(doc.Diagnostics, emptyRenderDiag(scenePath, nil, st))
	}
	doc.Render = &inspectRender{
		Width: c.size.W, Height: c.size.H, SS: c.ss, MSAA: st.MSAA, FXAA: st.FXAA, FogShadowSamples: st.FogShadowSamples,
		PixelSHA256: render.PixelHash(img), MS: st.Elapsed.Milliseconds(),
		renderStats: *statsOf(st),
	}
	return nil
}

func defineCheck(a *app, fs *flag.FlagSet) func(args []string) error {
	c := addCommon(fs, false, false)
	return func(args []string) error {
		if err := c.validate(fs); err != nil {
			return err
		}
		if len(args) != 1 {
			return usagef("check takes one scene file, got %d arguments", len(args))
		}
		scenePath := args[0]
		in, err := loadRenderInputs(scenePath, c)
		if err != nil {
			return err
		}
		doc := checkResult{result: result{Version: jsonVersion, Command: "check", Diagnostics: in.ds}, Scene: scenePath, Anim: c.anim}
		if in.sc.Built != nil {
			opts := scene.InspectOptions{Width: c.size.W, Height: c.size.H, ShadowRes: c.shadow}
			if in.clip != nil {
				_, sds := anim.Sweep(in.clip, nil)
				doc.Diagnostics = append(doc.Diagnostics, sds...)
				// The framing checks look at the first frame, through the camera it renders through.
				in.clip.Pose(0)
				opts.Camera, opts.CameraTrack = cutsceneCamera(in.clip, 0)
			}
			_, ids := scene.Inspect(in.sc, opts)
			doc.Diagnostics = append(doc.Diagnostics, in.poseFindings(ids)...)
			diag.Sort(doc.Diagnostics)
		}
		return a.finishReport(c.json, &doc, &doc.result, nil)
	}
}

// finishReport ends inspect and check: with -json it writes doc, whose embedded result is r, as finish does; without it, it writes summary (when set) and then every diagnostic, one line each, to stdout, since the findings are the command's output. r.Error goes to stderr either way. It returns errReported when any diagnostic is an error or r.Error is set.
func (a *app) finishReport(asJSON bool, doc any, r *result, summary func(io.Writer)) error {
	if asJSON {
		return a.finish(true, doc, r)
	}
	if r.Diagnostics == nil {
		r.Diagnostics = []diag.Diagnostic{}
	}
	failed := diag.HasErrors(r.Diagnostics) || r.Error != ""
	r.OK = !failed
	if summary != nil {
		summary(a.stdout)
	}
	for _, d := range r.Diagnostics {
		fmt.Fprintln(a.stdout, d.String())
	}
	if r.Error != "" {
		fmt.Fprintf(a.stderr, "kiln %s: %s\n", r.Command, r.Error)
	}
	if failed {
		return errReported
	}
	return nil
}

// writeInspectSummary writes the text form of an inspect report: a few lines of facts before the diagnostics.
func writeInspectSummary(w io.Writer, doc *inspectResult) {
	if n := doc.Scene.Counts; n != nil {
		fmt.Fprintf(w, "scene: %d objects, %d drawables, %d triangles, %d lights, %d cameras\n", n.Objects, n.Drawables, n.Triangles, n.Lights, n.Cameras)
	}
	if b := doc.Scene.WorldBounds; b != nil {
		fmt.Fprintf(w, "bounds: %s to %s\n", fmtVec(b.Min), fmtVec(b.Max))
	}
	if cam := doc.Camera; cam != nil {
		fmt.Fprintf(w, "camera: %s at %s looking %s\n", cam.Object, fmtVec(cam.Position), fmtVec(cam.Forward))
	}
	for _, l := range doc.Lights {
		line := fmt.Sprintf("light: %s %s", l.ID, l.Kind)
		if l.ShadowActive {
			line += fmt.Sprintf(", shadow map %d px", l.ShadowMapPx)
			if l.ShadowTexelWorld > 0 {
				line += fmt.Sprintf(" at %g m per texel", l.ShadowTexelWorld)
			}
		}
		fmt.Fprintln(w, line)
	}
	floating := 0
	for _, is := range doc.Islands {
		if !is.Grounded {
			floating++
		}
	}
	fmt.Fprintf(w, "islands: %d, %d not grounded\n", len(doc.Islands), floating)
	if lm := doc.Lightmaps; lm != nil {
		fmt.Fprintf(w, "lightmaps: %d atlas(es), %d object(s), probe grid %v\n", lm.Atlases, len(lm.LightmappedObjects), lm.ProbeGrid)
	}
	if an := doc.Animation; an != nil {
		fmt.Fprintf(w, "animation: %g s, %d frames at %d fps, loop %v\n", an.Length, an.Frames, an.FPS, an.Loop)
	}
	for _, id := range sortedKeys(doc.Tracks) {
		pts := doc.Tracks[id]
		if len(pts) > 0 {
			fmt.Fprintf(w, "track %s: frame 1 %s, frame %d %s\n", id, fmtVec(pts[0]), len(pts), fmtVec(pts[len(pts)-1]))
		}
	}
	if r := doc.Render; r != nil {
		fmt.Fprintf(w, "render: %dx%d ss %d, %d of %d items visible, %d triangles, %d ms\n", r.Width, r.Height, r.SS, r.VisibleItems, r.TotalItems, r.Triangles, r.MS)
	}
}

// cutsceneCamera returns the cutscene camera the pose at t is seen through and its track's label, or nil when the scene's camera is.
func cutsceneCamera(clip *anim.Clip, t time.Duration) (*scene3d.Camera, string) {
	if cam, ok := clip.Camera(t); ok {
		return cam, clip.CameraTrack(t)
	}
	return nil, ""
}

// parseIDs splits a comma-separated list of object ids, dropping blanks and repeats.
func parseIDs(s string) ([]string, error) {
	var ids []string
	for part := range strings.SplitSeq(s, ",") {
		id := strings.TrimSpace(part)
		if id == "" {
			continue
		}
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	if s != "" && len(ids) == 0 {
		return nil, usagef("-track %q names no object", s)
	}
	return ids, nil
}

// roundTracks rounds every tracked position to 4 decimals, as every float of the inspect report is.
func roundTracks(tracks map[string][][3]float32) map[string][]scene.Vec {
	if len(tracks) == 0 {
		return nil
	}
	out := make(map[string][]scene.Vec, len(tracks))
	for id, pts := range tracks {
		v := make([]scene.Vec, len(pts))
		for i, p := range pts {
			for k := range p {
				v[i][k] = round4(p[k])
			}
		}
		out[id] = v
	}
	return out
}

func round4(v float32) float64 {
	r := math.Round(float64(v)*1e4) / 1e4
	if r == 0 {
		return 0
	}
	return r
}

func fmtVec(v scene.Vec) string {
	return fmt.Sprintf("[%g, %g, %g]", v[0], v[1], v[2])
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
