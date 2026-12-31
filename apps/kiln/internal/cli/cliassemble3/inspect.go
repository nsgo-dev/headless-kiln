package cliassemble3

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"math"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animconstraints"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clireport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/features"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneinspect"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenerig"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetemple"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetopology"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// inspectCommand reports what a scene built, measured on the CPU, with every diagnostic.
var InspectCommand = &cliassemble2.Command{
	Name:    "inspect",
	Args:    "<scene.yaml | file.cad.yaml | file.sculpt.yaml | file.assembly.yaml | model" + clicore.ModelArgExts + ">",
	Summary: "Report the built scene's counts, bounds, camera, lights, islands and, with -anim, its animation over every frame, with every diagnostic, and measure clearances, sections and wall thickness of a scene or model; CPU only unless -render",
	Define:  defineInspect,
}

// checkCommand runs every check that needs no rendering and reports only the findings.
var CheckCommand = &cliassemble2.Command{
	Name:    "check",
	Args:    "<scene.yaml | file.cad.yaml | file.sculpt.yaml | file.assembly.yaml | model" + clicore.ModelArgExts + " | file.animgraph.yaml | directory>...",
	Summary: "Check the scene and the -anim cutscene on the CPU (schema, lint, build, framing, animation sweep over every frame), a model's build findings, clearances, walls and budget, or an animation graph against its model, and print the findings; with several files or a directory, check each and report them together; exit 1 on any error",
	Define:  defineCheck,
}

// inspectResult is the JSON document kiln inspect -json writes.
type InspectResult struct {
	clicore.JSONResult
	Scene     inspectScene               `json:"scene"`
	Camera    *scenescatter.CameraInfo   `json:"camera,omitempty"`
	Nodes     []scenescatter.NodeInfo    `json:"nodes,omitempty"`
	Lights    []scenescatter.LightInfo   `json:"lights"`
	Islands   []scenescatter.Island      `json:"islands"`
	Lightmaps *scenescatter.LightmapInfo `json:"lightmaps,omitempty"`
	// Variants are a .glb or .gltf model's KHR_materials_variants, which kiln render -variant draws.
	Variants []authorbuild.MaterialVariantInfo `json:"variants,omitempty"`
	// Clips are the glTF animation clips of the models the scene loads, the names kiln render -clip and kiln clip take.
	Clips []clipInfo `json:"clips,omitempty"`
	// Skins has one record per skin of the scene, glTF and envelope alike; present with -skins.
	Skins []scenecore6.SkinInfo `json:"skins,omitempty"`
	// Animation is what the sweep over every frame measured; present with -anim.
	Animation *animimport.Analysis `json:"animation,omitempty"`
	// Tracks holds, for each -track id, its world position at every frame: tracks[id][n-1] is frame n.
	Tracks     map[string][]scenecore2.Vec           `json:"tracks,omitempty"`
	TrackStats map[string]trackStatsInfo             `json:"trackStats,omitempty"`
	Picks      []scenecore5.PickResult               `json:"picks,omitempty"`
	Measure    *scenecore5.MeasureResult             `json:"measure,omitempty"`
	Topology   map[string]scenetopology.TopologyInfo `json:"topology,omitempty"`
	// ModelTopology measures every visible mesh together as one surface, welded across parts and objects; present with -topology.
	ModelTopology *scenetopology.ModelTopology `json:"modelTopology,omitempty"`
	Contacts      *clispatial.ContactsInfo     `json:"contacts,omitempty"`
	Section       *clispatial.SectionInfo      `json:"section,omitempty"`
	// Thickness is each object's wall thickness, keyed by object id; present with -thickness.
	Thickness map[string]clicore.WallInfo `json:"thickness,omitempty"`
	// Print is the model's 3D printability against a process; present with -print.
	Print *climesh.PrintInfo `json:"print,omitempty"`
	// Features is each object's recognised geometry in the file's units; present with -features.
	Features *features.Report `json:"features,omitempty"`
	Render   *inspectRender   `json:"render,omitempty"`
}

// trackStatsInfo summarises displacement, root motion and peak velocity over a -track object's path.
type trackStatsInfo struct {
	StartPos       scenecore2.Vec `json:"startPos"`
	EndPos         scenecore2.Vec `json:"endPos"`
	NetDelta       scenecore2.Vec `json:"netDelta"`
	PlanarDistance float64        `json:"planarDistance"`
	LoopGap        float64        `json:"loopGap"`
	TotalDistance  float64        `json:"totalDistance"`
	MaxStep        float64        `json:"maxStep"`
	MaxSpeed       float64        `json:"maxSpeed"`
	PeakFrame      int            `json:"peakFrame,omitempty"`
}

// inspectScene says what was inspected and at which pose, with the scene's size.
type inspectScene struct {
	File string `json:"file"`
	Anim string `json:"anim,omitempty"`
	// Time is the pose time in seconds; Frame is the 1-based frame it came from when -frame was given.
	Time   float64 `json:"time"`
	Frame  int     `json:"frame,omitempty"`
	GOARCH string  `json:"goarch"`
	// FileBytes is the size of a model file; a scene has none.
	FileBytes   int64                `json:"fileBytes,omitempty"`
	Counts      *scenescatter.Counts `json:"counts,omitempty"`
	WorldBounds *scenecore4.Box      `json:"worldBounds,omitempty"`
	// Asset is what check -budget measures: the visible parts, of the .glb a model file builds.
	Asset *scenecore4.AssetStats `json:"asset,omitempty"`
}

// clipInfo is one glTF animation clip of a model: the scene object that loads the model, the clip's name (animation<N> for the Nth clip when the file names none), its length in seconds and how many channels it keys, node and KHR_animation_pointer alike.
type clipInfo struct {
	Model    string  `json:"model"`
	Name     string  `json:"name"`
	Duration float64 `json:"duration"`
	Channels int     `json:"channels"`
}

// modelClips lists the glTF animation clips of every model b loads, models by object ID, clips in file order.
func modelClips(b *scenemodel.Built) []clipInfo {
	if b == nil {
		return nil
	}
	var out []clipInfo
	for _, id := range slices.Sorted(maps.Keys(b.Models)) {
		m := b.Models[id]
		if m == nil || m.Doc == nil {
			continue
		}
		for i, an := range m.Doc.Animations {
			name := an.Name
			if name == "" {
				name = fmt.Sprintf("animation%d", i)
			}
			out = append(out, clipInfo{Model: id, Name: name, Duration: clicore.Round4(an.Duration), Channels: len(an.Channels) + len(an.Pointers)})
		}
	}
	return out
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
	clicore.DeviceDoc
	climesh.RenderStats
}

// checkResult is the JSON document kiln check -json writes.
type CheckResult struct {
	clicore.JSONResult
	Scene string `json:"scene"`
	Anim  string `json:"anim,omitempty"`
	// Print is the measurement the -print diagnostics come from; present with -print.
	Print *climesh.PrintInfo `json:"print,omitempty"`
	// AnimContacts is what -anim-contacts found over every frame; present with -anim-contacts.
	AnimContacts *clispatial.AnimContactsInfo `json:"animContacts,omitempty"`
	// Collision is how the models' collision nodes cover what the scene draws; present when a model has some.
	Collision *clicore.CollisionReport `json:"collision,omitempty"`
	// AnimPenetration is the body capsules -anim-penetration fitted and what it found in each clip; present with -anim-penetration.
	AnimPenetration *animconstraints.PenetrationReport `json:"animPenetration,omitempty"`
	// BudgetScore is the score out of 100 of a model's -budget preset checks, budget limits and game-readiness checks alike: a passed check scores 1, a warning 0.6 and a failed check 0; present with a -budget preset on a model.
	BudgetScore *int `json:"budgetScore,omitempty"`
	// Fix is what -fix repaired and wrote; present with -fix.
	Fix *CheckFixResult `json:"fix,omitempty"`
	// CheckCoverage is what was checked and what was not; present on a model that loaded.
	clispatial.CheckCoverage
	// looked is what the last line of a passed check says was checked when CheckCoverage says nothing: a scene's or a graph's checks.
	looked []string
}

func defineInspect(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	c := clicore.AddCommon(fs, true, true)
	var (
		doRender, nodes, topology, skins bool
		featuresOn                       bool
		track                            string
		pickStr                          string
		measureStr                       string
		view                             string
		orbitStr                         string
		camPosStr                        string
		lookAtStr                        string
		focalLength                      float64
		isolateStr                       string
		hideStr                          string
	)
	fs.BoolVar(&doRender, "render", false, "also render one frame at -size and -ss: adds the render stats, each node's visibleAfterRender and the empty-render check. It costs as much as kiln render")
	fs.StringVar(&track, "track", "", "comma-separated object `ids` whose world position is reported at every frame of -anim")
	fs.BoolVar(&nodes, "nodes", false, "add one record per object: world transform, bounds, triangles and where it lands on screen")
	fs.BoolVar(&skins, "skins", false, "add one record per skin: its joints with their glTF names, the ids a cutscene names them by, parents, rest positions and weight shares, its parts, vertices, most influences per vertex and weight problems")
	fs.BoolVar(&topology, "topology", false, "audit world-space mesh topology, game-mesh health (quad pairing, poles, slivers, ACMR) and 3D-printability per object (surface area, signed volume, boundary, non-manifold and inconsistently wound edges, duplicate triangles, watertightness, inverted winding, connected shells), and of all visible meshes welded together as modelTopology, with degenerate triangles, non-finite vertices, the Euler characteristic and UVs outside 0..1")
	fs.StringVar(&pickStr, "pick", "", "semicolon-separated screen pixel coordinates `x,y[;x2,y2...]` in -size to raycast against exact mesh triangles")
	fs.StringVar(&measureStr, "measure", "", "two comma-separated object `idA,idB` whose closest world-space surface distance is measured")
	fs.StringVar(&view, "view", "", "standard viewpoint `preset` (front, back, right, left, top, bottom, iso, isometric or dimetric) instead of the scene camera; excludes -camera")
	fs.StringVar(&orbitStr, "orbit", "", "free orbit camera `az,el[,dist]` in degrees circling -look-at, else the scene centre, with the scene camera's field of view (40 degrees without one) unless -focal-length; excludes -camera and -view")
	fs.StringVar(&camPosStr, "cam-pos", "", "free camera world position `x,y,z` in metres; excludes -camera, -view and -orbit")
	fs.StringVar(&lookAtStr, "look-at", "", "aim the camera at world point `x,y,z` in metres; -orbit circles it")
	fs.Float64Var(&focalLength, "focal-length", 0, "override perspective camera lens focal length in `mm` (35mm full-frame equivalent)")
	fs.StringVar(&isolateStr, "isolate", "", "comma-separated object `ids` to isolate during inspection")
	fs.StringVar(&hideStr, "hide", "", "comma-separated object `ids` to hide during inspection")
	fs.BoolVar(&featuresOn, "features", false, "recognise each object's planar regions, cylindrical bores and bosses (axis, diameter, depth, through or blind), mirror symmetry planes, Euler characteristic, genus and bounds, in the file's declared units")
	var sf clispatial.SpatialFlags
	sf.DefineInspect(fs)
	var pf clispatial.PrintFlags
	pf.Define(fs, &sf)
	return func(args []string) error {
		if err := c.Validate(fs); err != nil {
			return err
		}
		if len(args) != 1 {
			return clicore.Usagef("inspect takes one scene or model file, got %d arguments", len(args))
		}
		if err := clibakemaps.RequireModelVars(sf.Vars, args[0]); err != nil {
			return err
		}
		if scenefbx.IsScene2DFile(args[0]) {
			return inspect2D(a, fs, c, doRender, track, args[0])
		}
		plane, err := sf.Validate()
		if err != nil {
			return err
		}
		ps, err := pf.Resolve(fs, &sf)
		if err != nil {
			return err
		}
		measureA, measureB, err := parseMeasurePair(measureStr)
		if err != nil {
			return err
		}
		if clispatial.IsModelFile(args[0]) {
			return cachedReport(a, fs, "inspect", args[0], c.Json, sf.Vars, func(a *cliassemble2.App) error {
				return inspectModel(a, fs, c, args[0], sf, plane, measureA, measureB, topology, featuresOn, isolateStr, hideStr, ps)
			})
		}
		if c.TSet && c.Anim == "" {
			return clicore.Usagef("-t needs -anim: without an animation nothing moves")
		}
		tracked, err := clicore.ParseIDs(track)
		if err != nil {
			return err
		}
		if len(tracked) > 0 && c.Anim == "" {
			return clicore.Usagef("-track needs -anim, whose frames it samples")
		}
		view = strings.ToLower(strings.TrimSpace(view))
		if view != "" {
			if !scenecore6.ValidView(view) {
				return clicore.Usagef("-view must be front, back, right, left, top, bottom, iso, isometric or dimetric, or use -orbit az,el for any other angle; got %q", view)
			}
			if c.Camera != "" {
				return clicore.Usagef("-view and -camera cannot be used together")
			}
		}
		camOpts := &climesh.OutputFlags{View: view, FocalLength: focalLength}
		if strings.TrimSpace(orbitStr) != "" {
			if c.Camera != "" {
				return clicore.Usagef("-orbit and -camera cannot be used together")
			}
			if view != "" {
				return clicore.Usagef("-orbit and -view cannot be used together")
			}
			az, el, dist, oerr := climesh.ParseOrbit(orbitStr)
			if oerr != nil {
				return oerr
			}
			camOpts.OrbitSet, camOpts.OrbitAz, camOpts.OrbitEl, camOpts.OrbitDist = true, az, el, dist
		}
		if strings.TrimSpace(camPosStr) != "" {
			if c.Camera != "" {
				return clicore.Usagef("-cam-pos and -camera cannot be used together")
			}
			if view != "" {
				return clicore.Usagef("-cam-pos and -view cannot be used together")
			}
			if camOpts.OrbitSet {
				return clicore.Usagef("-cam-pos and -orbit cannot be used together")
			}
			v, verr := climesh.ParseVec3Flag("-cam-pos", camPosStr)
			if verr != nil {
				return verr
			}
			camOpts.CamPosSet, camOpts.CamPos = true, v
		}
		if strings.TrimSpace(lookAtStr) != "" {
			v, verr := climesh.ParseVec3Flag("-look-at", lookAtStr)
			if verr != nil {
				return verr
			}
			camOpts.LookAtSet, camOpts.LookAt = true, v
		}
		if focalLength != 0 && (math.IsNaN(focalLength) || math.IsInf(focalLength, 0) || focalLength < 4 || focalLength > 1000) {
			return clicore.Usagef("-focal-length must be between 4 and 1000 mm, got %v", focalLength)
		}
		pickPts, err := parsePickPoints(pickStr, c.Size.W, c.Size.H)
		if err != nil {
			return err
		}
		scenePath := args[0]
		in, err := cliassemble2.LoadRenderInputs(scenePath, c)
		if err != nil {
			return err
		}
		doc := InspectResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "inspect", BuildCache: in.BuildCache, Diagnostics: in.Ds},
			Scene:      inspectScene{File: scenePath, Anim: c.Anim, Time: c.T, GOARCH: runtime.GOARCH},
			Lights:     []scenescatter.LightInfo{}, Islands: []scenescatter.Island{},
		}
		if in.Sc.Built == nil {
			return a.FinishReport(c.Json, &doc, &doc.JSONResult, nil)
		}
		isoIDs, err := climesh.ParseListFlag("-isolate", isolateStr)
		if err != nil {
			return err
		}
		hideIDs, err := climesh.ParseListFlag("-hide", hideStr)
		if err != nil {
			return err
		}
		restoreVis, err := scenecore6.ApplyVisibility(in.Sc.Built, isoIDs, hideIDs)
		if err != nil {
			return clicore.Usagef("%v", err)
		}
		defer restoreVis()
		opts := scenescatter.InspectOptions{Width: c.Size.W, Height: c.Size.H, ShadowRes: c.Shadow, Nodes: nodes}
		var t time.Duration
		if in.Clip != nil {
			if t, err = c.PoseTime(in.Clip); err != nil {
				return err
			}
			doc.Scene.Frame, doc.Scene.Time = c.Frame, t.Seconds()
			// Sweep poses every frame and puts the scene back, so the pose to inspect comes after it.
			analysis, sds := animimport.Sweep(in.Clip, tracked)
			doc.Diagnostics = append(doc.Diagnostics, sds...)
			doc.Animation = analysis
			doc.Tracks = roundTracks(analysis.Tracks)
			doc.TrackStats = computeTrackStats(analysis.Tracks, analysis.FPS, analysis.Loop)
			in.Clip.Pose(t)
			opts.AnimatedBy = in.Clip.AnimatedBy
			opts.Camera, opts.CameraTrack = CutsceneCamera(in.Clip, t)
		}
		if camOpts.View != "" || camOpts.OrbitSet || camOpts.CamPosSet || camOpts.LookAtSet || camOpts.FocalLength > 0 {
			if vcam, trk, ok := climesh.ResolveCamera(in.Sc, in.Clip, nil, t, float32(c.Size.W)/float32(c.Size.H), camOpts); ok {
				opts.Camera = vcam
				if trk != "" {
					opts.CameraTrack = trk
				} else if camOpts.View != "" {
					opts.CameraTrack = camOpts.View
				}
			}
		}
		rep, ids := sceneinspect.Inspect(in.Sc, opts)
		doc.Diagnostics = append(doc.Diagnostics, in.PoseFindings(ids)...)
		doc.Scene.Counts, doc.Scene.WorldBounds, doc.Scene.Asset = &rep.Counts, rep.WorldBounds, sceneprop.MeasureAsset(in.Sc)
		doc.Camera, doc.Nodes, doc.Lights, doc.Islands, doc.Lightmaps = rep.Camera, rep.Nodes, rep.Lights, rep.Islands, rep.Lightmaps
		doc.Clips = modelClips(in.Sc.Built)
		if len(pickPts) > 0 {
			cam := opts.Camera
			if cam == nil {
				cam, _ = in.Sc.Built.ActiveCamera(float32(c.Size.W) / float32(c.Size.H))
			}
			if cam == nil {
				doc.Diagnostics = append(doc.Diagnostics, climesh.NoCameraDiag(scenePath))
			} else {
				doc.Picks = scenetemple.PickPixels(in.Sc, cam, c.Size.W, c.Size.H, pickPts)
			}
		}
		if err := runSpatialInspect(&doc, in.Sc, sf, plane, measureA, measureB); err != nil {
			return err
		}
		if topology {
			doc.Topology, doc.ModelTopology = sceneclothedit2.AnalyzeTopology(in.Sc), scenetopology.AnalyzeModel(in.Sc.Built)
		}
		if ps != nil {
			run, err := clispatial.RunPrint(in.Sc, ps)
			if err != nil {
				return err
			}
			doc.Print = run.Info
		}
		if featuresOn {
			doc.Features = clicore.FeaturesOf(in.Sc, "m", 1)
		}
		if skins {
			doc.Skins = scenerig.Skins(in.Sc)
		}
		if doRender && rep.Camera != nil {
			if err := renderOnce(&doc, in, c, opts.Camera, scenePath, t); err != nil {
				return err
			}
		}
		diag.Sort(doc.Diagnostics)
		return a.FinishReport(c.Json, &doc, &doc.JSONResult, func(w io.Writer) { writeInspectSummary(w, &doc) })
	}
}

// renderOnce renders the scene's current pose, at t of the cutscene when there is one, for kiln inspect -render and records the stats and which nodes survived culling.
func renderOnce(doc *InspectResult, in *climesh.RenderInputs, c *clicore.Common, overrideCam *scene3d.Camera, scenePath string, t time.Duration) error {
	sess, err := renderanime.NewSession(in.Sc.Built, climesh.WithParticles(c.RenderOptions(), in.Clip))
	if err != nil {
		return err
	}
	info := sess.DeviceInfo()
	cam := overrideCam
	if cam == nil {
		var ok bool
		cam, _, ok = climesh.FrameCamera(in.Clip, t, sess)
		if !ok {
			return errors.Join(errors.New("the scene has no camera"), sess.Close())
		}
	}
	img, st, ferr := sess.Frame(cam)
	if ferr != nil && !errors.Is(ferr, rendercore.ErrEmptyRender) {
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
		doc.Diagnostics = append(doc.Diagnostics, climesh.EmptyRenderDiag(scenePath, nil, st))
	}
	doc.Render = &inspectRender{
		Width: c.Size.W, Height: c.Size.H, SS: c.Ss, MSAA: st.MSAA, FXAA: st.FXAA, FogShadowSamples: st.FogShadowSamples,
		PixelSHA256: renderanime.PixelHash(img), MS: st.Elapsed.Milliseconds(),
		DeviceDoc:   clicore.DeviceDocOf(info),
		RenderStats: *climesh.StatsOf(st),
	}
	return nil
}

func defineCheck(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	c := clicore.AddCommon(fs, false, false)
	var (
		budgetPreset string
		limits       sceneprop.BudgetOptions
	)
	fs.StringVar(&budgetPreset, "budget", "", "per-asset platform budget `preset`, from the table kiln budgetfit fits to: "+budgetPresetHelp()+"; each also caps vertices at twice the triangles, requires UVs and checks -pbr-ranges, and on a model runs the platform's game-readiness checks (duplicate materials, unapplied transforms, UV0 outside 0..1, non-manifold edges and vertex-cache ACMR, skin weights) with a score out of 100. kiln perf -target holds a whole scene to a scene budget instead")
	fs.IntVar(&limits.MaxTriangles, "max-tris", 0, "fail if visible triangle count exceeds `N` (overrides -budget)")
	fs.IntVar(&limits.MaxVertices, "max-verts", 0, "fail if visible vertex count, after UV and normal seams split vertices, exceeds `N` (overrides -budget)")
	fs.IntVar(&limits.MaxMaterials, "max-materials", 0, "fail if distinct material count exceeds `N` (overrides -budget)")
	fs.IntVar(&limits.MaxDrawCalls, "max-draw-calls", 0, "fail if visible mesh parts, one draw call each, exceed `N` (overrides -budget)")
	fs.IntVar(&limits.MaxBones, "max-bones", 0, "fail if total skin bone count exceeds `N` (overrides -budget)")
	fs.IntVar(&limits.MaxSkinJoints, "max-skin-joints", 0, "fail if a skin has more than `N` joints, the bones one draw deforms with, as NSGo Game's 128-joint palette and mobile renderers limit them (overrides -budget)")
	fs.IntVar(&limits.MaxTextureSize, "max-texture-size", 0, "fail if a texture's longer side exceeds `texels` (overrides -budget)")
	fs.Float64Var(&limits.MaxTextureMB, "max-texture-mb", 0, "fail if the textures' estimated GPU memory, block-compressed (BC7 or ASTC 4x4, a byte per texel) with full mip chains, exceeds `MiB` (overrides -budget)")
	fs.Float64Var(&limits.MaxTexelSpread, "max-texel-spread", 0, "fail if the highest texel density of a textured part is more than `ratio` times the lowest")
	fs.BoolVar(&limits.RequireUV, "require-uv", false, "fail if any visible mesh part lacks UV coordinates")
	fs.BoolVar(&limits.RequireWatertight, "require-watertight", false, "fail if any visible mesh is non-watertight or has inverted winding")
	fs.BoolVar(&limits.RequireWholeWatertight, "require-whole-watertight", false, "fail unless all visible meshes, welded together by position, close into watertight surfaces with consistent winding, as a body split into parts by material does; -require-watertight judges each object alone")
	fs.BoolVar(&limits.NoNonManifold, "no-nonmanifold", false, "fail if more than two triangles share an edge of the visible meshes welded together by position")
	fs.BoolVar(&limits.NoDegenerate, "no-degenerate", false, "fail if a triangle has an area under 1e-10 m2 or corners that weld together within 1e-5 m, or if a vertex is not finite; without it a finished model, such as a .glb, gets a warning for them")
	fs.BoolVar(&limits.RequireUnitUV, "require-unit-uv", false, "fail if a vertex has a UV0 outside [0,1]")
	fs.BoolVar(&limits.RequireGrounded, "require-grounded", false, "fail if asset bottom minY deviates from y=0 by more than 0.01 m")
	fs.Float64Var(&limits.MaxFileMB, "max-file-mb", 0, "fail if a model's .glb, or the .glb another model exports as, is larger than `MiB` (overrides -budget)")
	fs.Float64Var(&limits.MaxVRAMMB, "max-vram-mb", 0, "fail if a model's geometry and mipmapped RGBA8 textures take more than `MiB` of GPU memory (overrides -budget)")
	fs.IntVar(&limits.MaxInfluences, "max-influences", 0, "fail if a vertex of a model's skin has more than `N` bone influences (overrides -budget)")
	var fix checkFix
	fs.BoolVar(&fix.on, "fix", false, "with -budget, repair what a model's game-readiness checks can (bake unapplied transforms, merge duplicate materials and, over the draw-call budget, compatible rigid parts, limit and normalize skin weights, project missing UV0, lift surfaces off those of another material they share a plane with), write the model to -o and check it")
	fs.StringVar(&fix.out, "o", "", "with -fix, the `file` (.glb) the repaired model is written to")
	fs.BoolVar(&limits.PBRRanges, "pbr-ranges", false, "warn on materials whose mean base colour is outside the PBR albedo range (sRGB 30 to 240) or whose metalness is mostly neither 0 nor 1")
	var animContacts bool
	var animGround, animPlatform string
	fs.StringVar(&animPlatform, "anim-platform", "", "with -anim-contacts, measure sliding and penetration relative to a moving rigid mesh by object ID")
	fs.StringVar(&animGround, "anim-ground", "", "with -anim-contacts, measure foot sliding and penetration against the upper surface of a static scene mesh by object ID")
	fs.BoolVar(&animContacts, "anim-contacts", false, "with -anim, pose every frame and warn on objects that intersect though apart at rest, dip under y=0, slide while planted on it, or jump between frames, and on skin that collapses around a twisted joint or passes through itself, and on cloth3d folds that cross themselves at simulation ticks between or on output frames")
	var pen penetrationCheck
	pen.Define(fs)
	var lm lightmapGate
	fs.IntVar(&lm.res, "lightmap-res", 0, "hold a model's meshes, or a scene's lightmap-static objects, to a lightmap of `N` texels per side (8-4096) in TEXCOORD_1: gutters, charts sharing texels, charts outside [0,1] and charts under a texel (0 disables)")
	fs.IntVar(&lm.minGutter, "min-gutter-px", authorcore.DefaultLightmapMinGutterPx, "with -lightmap-res, the fewest `texels` no chart samples bilinearly between two charts")
	var colliderTol float64
	fs.Float64Var(&colliderTol, "collider-tolerance", 0, "how far, in `metres`, a model's collision node may reach past its visual mesh before a collider-overshoots warning (0: 5% of the model's longest side)")
	var coplanar bool
	fs.BoolVar(&coplanar, "coplanar", false, "also report coplanar-overlap z-fighting between a scene's objects; a model is always checked")
	var sf clispatial.SpatialFlags
	sf.DefineCheck(fs)
	var pf clispatial.PrintFlags
	pf.Define(fs, &sf)
	report := clireport.Define(fs)
	checkFile := func(a *cliassemble2.App, path string) error {
		if animPlatform != "" && animGround != "" {
			return clicore.Usagef("choose either -anim-platform or -anim-ground")
		}
		if (animGround != "" || animPlatform != "") && (!animContacts || c.Anim == "" || clispatial.IsModelFile(path) || scenefbx.IsScene2DFile(path) || animclipedit.IsGraphFile(path)) {
			return clicore.Usagef("-anim-ground or -anim-platform needs a 3D scene, -anim and -anim-contacts")
		}
		if err := clibakemaps.RequireModelVars(sf.Vars, path); err != nil {
			return err
		}
		penRun, err := pen.Run(fs, path)
		if err != nil {
			return err
		}
		if sf.Palette != "" && !clicore.IsCADFile(path) && !clibakemaps.IsSculptFile(path) && !clicore.IsAssemblyFile(path) {
			return clicore.Usagef("-palette checks the colours of a *.cad.yaml, *.sculpt.yaml or *.assembly.yaml file, and %s is not one; check a *.texture.yaml with kiln texture -palette", path)
		}
		if scenefbx.IsScene2DFile(path) {
			return check2D(a, fs, c, path)
		}
		if animclipedit.IsGraphFile(path) {
			return checkGraph(a, fs, c, path)
		}
		if _, err := sf.Validate(); err != nil {
			return err
		}
		ps, err := pf.Resolve(fs, &sf)
		if err != nil {
			return err
		}
		if math.IsNaN(colliderTol) || math.IsInf(colliderTol, 0) || colliderTol < 0 {
			return clicore.Usagef("-collider-tolerance must be a non-negative number of metres, got %v", colliderTol)
		}
		if err := lm.Validate(fs); err != nil {
			return err
		}
		if limits.Invalid() {
			return clicore.Usagef("budget limits (-max-tris, -max-verts, -max-materials, -max-draw-calls, -max-bones, -max-skin-joints, -max-texture-size, -max-texture-mb, -max-texel-spread, -max-file-mb, -max-vram-mb, -max-influences) must be non-negative")
		}
		var bOpts sceneprop.BudgetOptions
		if strings.TrimSpace(budgetPreset) != "" {
			var berr error
			bOpts, berr = authorglb.BudgetPreset(budgetPreset)
			if berr != nil {
				return clicore.Usagef("-budget: %v", berr)
			}
		}
		bOpts = bOpts.Merge(limits)
		if limits.GLBLimits() && !clispatial.IsModelFile(path) {
			return clicore.Usagef("-max-file-mb, -max-vram-mb and -max-influences measure a model's .glb, and %s is not a model", path)
		}
		if err := fix.Validate(path, bOpts); err != nil {
			return err
		}
		// Share internal/author.Check with pkg/kiln.Check for everything not requiring CLI-only flags (-asset-root, -print, -anim-contacts, or model -budget) or a model only the CLI converts (an .fbx, USD, Collada, Alembic, 3MF, .vox, .ply or .map file), which checkModel loads as kiln inspect does.
		if (c.AssetRoot == "" || clispatial.IsModelFile(path)) && !animContacts && ps == nil && (!bOpts.Active() || !clispatial.IsModelFile(path)) && !clicore.IsConvertedModel(path) {
			if clispatial.IsModelFile(path) {
				if err := clispatial.RejectSceneFlags(fs, path); err != nil {
					return err
				}
			}
			res, err := authorglb.Check(context.Background(), path, authorglb.CheckOptions{
				Camera:            c.Camera,
				Width:             c.Size.W,
				Height:            c.Size.H,
				ShadowRes:         c.Shadow,
				Anim:              c.Anim,
				FPS:               c.Fps,
				Loop:              c.Loop,
				Params:            sf.Vars.Params,
				Seed:              sf.Vars.Seed.Ptr(),
				MinClearance:      sf.MinClearance,
				MinWall:           sf.MinWall,
				Palette:           sf.Palette,
				ColliderTolerance: colliderTol,
				Budget:            bOpts,
				LightmapRes:       lm.res,
				MinGutterPx:       lm.minGutter,
				Coplanar:          coplanar,
			})
			if err != nil {
				if ue, ok := errors.AsType[*authorcore.UsageError](err); ok {
					return clicore.Usagef("%s", ue.Msg)
				}
				return err
			}
			doc := CheckResult{
				JSONResult:  clicore.JSONResult{Version: clicore.JsonVersion, Command: "check", Diagnostics: res.Diagnostics},
				Scene:       path,
				Anim:        c.Anim,
				Collision:   res.Collision,
				BudgetScore: res.BudgetScore,
			}
			if res.ModelBuilt {
				doc.CheckCoverage = clispatial.ModelCoverage(path, bOpts)
			} else if !clispatial.IsModelFile(path) {
				doc.looked = clispatial.SceneChecks(c.Anim != "", coplanar, bOpts)
			}
			penRun.Add(&doc)
			return doc.finish(a, c.Json, bOpts.Profile)
		}
		if clispatial.IsModelFile(path) {
			return checkModel(a, fs, c, path, sf, ps, bOpts, fix, colliderTol, lm, penRun)
		}
		if animContacts && c.Anim == "" {
			return clicore.Usagef("-anim-contacts needs -anim, the cutscene to sweep")
		}
		scenePath := path
		in, err := cliassemble2.LoadRenderInputs(scenePath, c)
		if err != nil {
			return err
		}
		doc := CheckResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "check", BuildCache: in.BuildCache, Diagnostics: in.Ds}, Scene: scenePath, Anim: c.Anim}
		if in.Sc.Built != nil {
			opts := scenescatter.InspectOptions{Width: c.Size.W, Height: c.Size.H, ShadowRes: c.Shadow}
			if in.Clip != nil {
				_, sds := animimport.Sweep(in.Clip, nil)
				doc.Diagnostics = append(doc.Diagnostics, sds...)
				if animContacts {
					info, cds, err := clispatial.AnimContactFindings(in.Clip, in.Sc, animGround, animPlatform)
					if err != nil {
						return err
					}
					doc.AnimContacts = info
					doc.Diagnostics = append(doc.Diagnostics, cds...)
				}
				// The framing checks look at the first frame, through the camera it renders through.
				in.Clip.Pose(0)
				opts.Camera, opts.CameraTrack = CutsceneCamera(in.Clip, 0)
				opts.AnimatedBy = in.Clip.AnimatedBy
			}
			doc.looked = clispatial.SceneChecks(in.Clip != nil, coplanar, bOpts)
			_, ids := sceneinspect.Inspect(in.Sc, opts)
			doc.Diagnostics = append(doc.Diagnostics, in.PoseFindings(ids)...)
			if bOpts.Active() {
				doc.Diagnostics = append(doc.Diagnostics, sceneprop.CheckBudget(in.Sc, bOpts)...)
			}
			ds, info, err := clispatial.ModelFindings(scenePath, in.Sc, clispatial.SceneLocator(in.Sc), sf, ps)
			if err != nil {
				return err
			}
			doc.Diagnostics, doc.Print = append(doc.Diagnostics, ds...), info
			doc.Diagnostics = append(doc.Diagnostics, lm.Findings(scenePath, in.Sc, true)...)
			cds, cr := clicore.ColliderFindings(scenePath, in.Sc, colliderTol)
			doc.Diagnostics, doc.Collision = append(doc.Diagnostics, cds...), cr
			if coplanar {
				doc.Diagnostics = append(doc.Diagnostics, authorglb.CoplanarFindings(scenePath, in.Sc, authorglb.SpatialLocator(clispatial.SceneLocator(in.Sc)))...)
			}
			diag.Sort(doc.Diagnostics)
		}
		return doc.finish(a, c.Json, bOpts.Profile)
	}
	checkOne := func(a *cliassemble2.App, path string) error {
		return cachedReport(a, fs, "check", path, c.Json, sf.Vars, func(a *cliassemble2.App) error { return checkFile(a, path) })
	}
	return func(args []string) error {
		if err := c.Validate(fs); err != nil {
			return err
		}
		if err := report.Validate(c.Json); err != nil {
			return clicore.Usagef("%v", err)
		}
		files, many, err := clispatial.CheckFiles(args)
		if err != nil {
			return err
		}
		// -report sees the result the run ends with: the file's, or with many files the merged one
		stdout := a.Stdout
		var last *clicore.JSONResult
		if report.Active() {
			a.Stdout = report.Stdout(stdout, a.Stderr)
			a.OnResult = func(r *clicore.JSONResult) { last = r }
		}
		if many && fix.on {
			return clicore.Usagef("-fix repairs one model, and check was given %d files", len(files))
		}
		if !many {
			err = checkOne(a, files[0])
		} else {
			err = checkMany(a, c, files, checkOne)
		}
		if last != nil {
			if werr := report.Write(stdout, &clireport.Run{Command: "check", Inputs: files, Findings: clireport.Diagnostics(last.Diagnostics)}); werr != nil {
				return werr
			}
		}
		return err
	}
}

// lightmapGate is kiln check -lightmap-res and -min-gutter-px.
type lightmapGate struct{ res, minGutter int }

func (g lightmapGate) Validate(fs *flag.FlagSet) error {
	if g.res != 0 && (g.res < 8 || g.res > authorcore.MaxLightmapCheckResolution) {
		return clicore.Usagef("-lightmap-res must be between 8 and %d, got %d", authorcore.MaxLightmapCheckResolution, g.res)
	}
	if g.minGutter < 0 {
		return clicore.Usagef("-min-gutter-px must be >= 0, got %d", g.minGutter)
	}
	if g.res == 0 && clicore.FlagSet(fs, "min-gutter-px") {
		return clicore.Usagef("-min-gutter-px needs -lightmap-res")
	}
	return nil
}

// findings holds sc to the lightmap gate: a scene's lightmap-static objects, placed on their lines, or every mesh of a model.
func (g lightmapGate) Findings(path string, sc *sceneclothedit1.Scene, isScene bool) []diag.Diagnostic {
	if g.res == 0 || sc == nil {
		return nil
	}
	if !isScene {
		return authorglb.LightmapUVFindings(path, sc.Built, g.res, g.minGutter, nil, nil)
	}
	return authorglb.LightmapUVFindings(path, sc.Built, g.res, g.minGutter, sceneinspect.LightmapStaticObjects(sc), func(o string) (string, int, int) { return sc.Locate(o, "") })
}

// writeInspectSummary writes the text form of an inspect report: a few lines of facts before the diagnostics.
func writeInspectSummary(w io.Writer, doc *InspectResult) {
	if n := doc.Scene.Counts; n != nil {
		fmt.Fprintf(w, "scene: %d objects, %d drawables, %d triangles, %d lights, %d cameras", n.Objects, n.Drawables, n.Triangles, n.Lights, n.Cameras)
		if n.Emitters > 0 {
			fmt.Fprintf(w, ", %d particles3d emitters", n.Emitters)
		}
		fmt.Fprintln(w)
	}
	if b := doc.Scene.WorldBounds; b != nil {
		fmt.Fprintf(w, "bounds: %s to %s\n", clicore.FmtVec(b.Min), clicore.FmtVec(b.Max))
	}
	if as := doc.Scene.Asset; as != nil {
		fmt.Fprintf(w, "asset: %d triangles, %d vertices, %d materials, %d draw calls, %d bones, %d morphs, %d textures", as.Triangles, as.Vertices, as.Materials, as.DrawCalls, as.Bones, as.Morphs, len(as.Textures))
		if len(as.Textures) > 0 {
			fmt.Fprintf(w, " (%.1f MiB block-compressed, %.1f MiB RGBA8)", float64(as.CompressedTextureBytes)/(1<<20), float64(as.TextureBytes)/(1<<20))
		}
		if as.TexelSpread > 0 {
			fmt.Fprintf(w, ", texel density spread %gx", as.TexelSpread)
		}
		fmt.Fprintln(w)
		if len(as.MaterialNames) > 0 {
			fmt.Fprintf(w, "  materials: %s\n", strings.Join(as.MaterialNames, ", "))
		}
		for _, t := range as.Textures {
			fmt.Fprintf(w, "  texture %s: %dx%d %s\n", t.Name, t.Width, t.Height, strings.Join(t.Slots, ", "))
		}
	}
	for _, cl := range doc.Clips {
		fmt.Fprintf(w, "clip %s: %g s, %d channels\n", cl.Name, cl.Duration, cl.Channels)
	}
	if cam := doc.Camera; cam != nil {
		fmt.Fprintf(w, "camera: %s at %s looking %s\n", cam.Object, clicore.FmtVec(cam.Position), clicore.FmtVec(cam.Forward))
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
	if doc.Scene.Counts != nil {
		floating := 0
		for _, is := range doc.Islands {
			if !is.Grounded {
				floating++
			}
		}
		fmt.Fprintf(w, "islands: %d, %d not grounded\n", len(doc.Islands), floating)
	}
	if lm := doc.Lightmaps; lm != nil {
		fmt.Fprintf(w, "lightmaps: %d atlas(es), %d object(s), probe grid %v\n", lm.Atlases, len(lm.LightmappedObjects), lm.ProbeGrid)
	}
	for _, v := range doc.Variants {
		fmt.Fprintf(w, "variant %d %s: %d primitives, materials %s\n", v.Index, v.Name, v.Primitives, strings.Join(v.Materials, ", "))
	}
	for _, sk := range doc.Skins {
		fmt.Fprintf(w, "skin %s %q: %d joints, %d parts, %d vertices, up to %d influences per vertex, %d invalid weights, %d with influences past the fourth dropped\n", sk.Object, sk.Name, len(sk.Joints), sk.Parts, sk.Vertices, sk.MaxInfluences, sk.Weights.Invalid+sk.Weights.LengthMismatch, sk.Weights.Dropped)
		for _, j := range sk.Joints {
			fmt.Fprintf(w, "  joint %d %s: parent %d, rest %s, %d vertices, weight share %g\n", j.Index, j.ID, j.Parent, clicore.FmtVec(j.RestPos), j.Vertices, j.WeightShare)
		}
	}
	for _, p := range doc.Picks {
		if p.Hit {
			fmt.Fprintf(w, "pick (%d,%d): %s at %s normal %s (dist %g m)\n", p.X, p.Y, p.Object, clicore.FmtVec(*p.Pos), clicore.FmtVec(*p.Normal), p.Distance)
		} else {
			fmt.Fprintf(w, "pick (%d,%d): miss\n", p.X, p.Y)
		}
	}
	if m := doc.Measure; m != nil {
		switch {
		case m.Intersecting && m.Penetration > 0:
			fmt.Fprintf(w, "measure %s -> %s: 0 m (intersecting, %g m deep, at %s)\n", m.A, m.B, m.Penetration, clicore.FmtVec(m.PointA))
		case m.Intersecting:
			fmt.Fprintf(w, "measure %s -> %s: 0 m (intersecting, at %s)\n", m.A, m.B, clicore.FmtVec(m.PointA))
		default:
			fmt.Fprintf(w, "measure %s -> %s: %g m (touching %v, delta %s)\n", m.A, m.B, m.Distance, m.Touching, clicore.FmtVec(m.Delta))
		}
	}
	if mt := doc.ModelTopology; mt != nil {
		fmt.Fprintf(w, "topology (all meshes welded): %d vertices (%d unique, %d not finite), %d triangles (%d degenerate, %d duplicate), %d edges (%d boundary, %d non-manifold, %d inconsistent), watertight %v, manifold %v, shells %d, euler %d, area %g m2, vol %g m3, %d UVs outside 0..1\n",
			mt.Vertices, mt.UniqueVertices, mt.NonFiniteVertices, mt.Triangles, mt.DegenerateTriangles, mt.DuplicateTriangles, mt.Edges, mt.BoundaryEdges, mt.NonManifoldEdges, mt.InconsistentEdges, mt.Watertight, mt.Manifold, mt.Shells, mt.EulerCharacteristic, mt.SurfaceArea, mt.Volume, mt.UVsOutsideUnit)
	}
	for _, id := range clicore.SortedKeys(doc.Topology) {
		tp := doc.Topology[id]
		fmt.Fprintf(w, "topology %s: area %g m2, vol %g m3, boundary %d, non-manifold %d, watertight %v, inverted %v, shells %d\n",
			id, tp.SurfaceArea, tp.Volume, tp.BoundaryEdges, tp.NonManifoldEdges, tp.Watertight, tp.InvertedWinding, tp.Shells)
		if tp.InconsistentEdges > 0 || tp.DuplicateTriangles > 0 {
			fmt.Fprintf(w, "  %d inconsistently wound edges, %d duplicate triangles\n", tp.InconsistentEdges, tp.DuplicateTriangles)
		}
		if gt := tp.GameTopology; gt != nil {
			fmt.Fprintf(w, "  game: %d quads, %d tris (quadRatio %g), poles %d, slivers %d, acmr %g\n",
				gt.Quads, gt.RemainingTris, gt.QuadRatio, gt.HighValencePoles, gt.SliverTriangles, gt.ACMR)
		}
		for k, sh := range tp.ShellList {
			fmt.Fprintf(w, "  shell %d: %d triangles, bounds %s..%s, centroid %s\n", k, sh.Triangles, clicore.FmtVec(sh.Bounds.Min), clicore.FmtVec(sh.Bounds.Max), clicore.FmtVec(sh.Centroid))
		}
	}
	writeSpatialSummary(w, doc)
	climesh.WritePrintSummary(w, doc.Print)
	clicore.WriteFeaturesSummary(w, doc.Features)
	if an := doc.Animation; an != nil {
		fmt.Fprintf(w, "animation: %g s, %d frames at %d fps, loop %v\n", an.Length, an.Frames, an.FPS, an.Loop)
	}
	for _, id := range clicore.SortedKeys(doc.Tracks) {
		pts := doc.Tracks[id]
		if len(pts) > 0 {
			fmt.Fprintf(w, "track %s: frame 1 %s, frame %d %s\n", id, clicore.FmtVec(pts[0]), len(pts), clicore.FmtVec(pts[len(pts)-1]))
		}
	}
	if r := doc.Render; r != nil {
		fmt.Fprintf(w, "render: %dx%d ss %d, %d of %d items visible, %d triangles, %d ms\n", r.Width, r.Height, r.SS, r.VisibleItems, r.TotalItems, r.Triangles, r.MS)
	}
}

// cutsceneCamera returns the cutscene camera the pose at t is seen through and its track's label, or nil when the scene's camera is.
func CutsceneCamera(clip *animimport.Clip, t time.Duration) (*scene3d.Camera, string) {
	if cam, ok := clip.Camera(t); ok {
		return cam, clip.CameraTrack(t)
	}
	return nil, ""
}

// roundTracks rounds every tracked position to 4 decimals, as every float of the inspect report is.
func roundTracks(tracks map[string][][3]float32) map[string][]scenecore2.Vec {
	if len(tracks) == 0 {
		return nil
	}
	out := make(map[string][]scenecore2.Vec, len(tracks))
	for id, pts := range tracks {
		v := make([]scenecore2.Vec, len(pts))
		for i, p := range pts {
			for k := range p {
				v[i][k] = clicore.Round4(p[k])
			}
		}
		out[id] = v
	}
	return out
}

func parsePickPoints(s string, w, h int) ([][2]int, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	var pts [][2]int
	for _, tok := range strings.Split(s, ";") {
		tok = strings.TrimSpace(tok)
		if tok == "" {
			continue
		}
		xy := strings.Split(tok, ",")
		if len(xy) != 2 {
			return nil, clicore.Usagef("-pick expects x,y[;x2,y2...], got %q", s)
		}
		x, err1 := strconv.Atoi(strings.TrimSpace(xy[0]))
		y, err2 := strconv.Atoi(strings.TrimSpace(xy[1]))
		if err1 != nil || err2 != nil || x < 0 || x >= w || y < 0 || y >= h {
			return nil, clicore.Usagef("-pick pixel %q must be integers inside %dx%d", tok, w, h)
		}
		pts = append(pts, [2]int{x, y})
	}
	if len(pts) == 0 {
		return nil, clicore.Usagef("-pick %q names no pixel", s)
	}
	return pts, nil
}

func parseMeasurePair(s string) (string, string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", "", nil
	}
	parts := strings.Split(s, ",")
	if len(parts) != 2 {
		return "", "", clicore.Usagef("-measure expects two object ids idA,idB, got %q", s)
	}
	a, b := strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
	if a == "" || b == "" {
		return "", "", clicore.Usagef("-measure expects two non-empty object ids idA,idB, got %q", s)
	}
	return a, b, nil
}

func computeTrackStats(tracks map[string][][3]float32, fps int, loop bool) map[string]trackStatsInfo {
	if len(tracks) == 0 || fps <= 0 {
		return nil
	}
	out := make(map[string]trackStatsInfo, len(tracks))
	for id, pts := range tracks {
		var total, maxStep float64
		peakFrame := 0
		stepDist := func(a, b [3]float32) float64 {
			dx := float64(b[0] - a[0])
			dy := float64(b[1] - a[1])
			dz := float64(b[2] - a[2])
			return math.Sqrt(dx*dx + dy*dy + dz*dz)
		}
		for i := 1; i < len(pts); i++ {
			d := stepDist(pts[i-1], pts[i])
			total += d
			if d > maxStep {
				maxStep = d
				peakFrame = i + 1
			}
		}
		if loop && len(pts) >= 2 {
			d := stepDist(pts[len(pts)-1], pts[0])
			total += d
			if d > maxStep {
				maxStep = d
				peakFrame = 1
			}
		}
		var startV, endV, netV scenecore2.Vec
		var planar, loopGap float64
		if len(pts) > 0 {
			p0, pN := pts[0], pts[len(pts)-1]
			startV = scenecore2.Vec{clicore.Round4(p0[0]), clicore.Round4(p0[1]), clicore.Round4(p0[2])}
			endV = scenecore2.Vec{clicore.Round4(pN[0]), clicore.Round4(pN[1]), clicore.Round4(pN[2])}
			dx, dy, dz := float64(pN[0]-p0[0]), float64(pN[1]-p0[1]), float64(pN[2]-p0[2])
			netV = scenecore2.Vec{clicore.Round4(float32(dx)), clicore.Round4(float32(dy)), clicore.Round4(float32(dz))}
			planar = math.Hypot(dx, dz)
			loopGap = math.Sqrt(dx*dx + dy*dy + dz*dz)
		}
		out[id] = trackStatsInfo{
			StartPos:       startV,
			EndPos:         endV,
			NetDelta:       netV,
			PlanarDistance: clicore.Round4(float32(planar)),
			LoopGap:        clicore.Round4(float32(loopGap)),
			TotalDistance:  clicore.Round4(float32(total)),
			MaxStep:        clicore.Round4(float32(maxStep)),
			MaxSpeed:       clicore.Round4(float32(maxStep * float64(fps))),
			PeakFrame:      peakFrame,
		}
	}
	return out
}
