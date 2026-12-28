package cliassemble3

import (
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneboids"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var RigidbodyCommand = &cliassemble2.Command{
	Name:    "rigidbody",
	Args:    "<scene.yaml|model" + clicore.ModelArgExts + ">",
	Summary: "Simulate a Blender-style rigid body world and bake every active body's motion into an animation clip",
	Define:  defineRigidbody,
}

type RigidbodyResult struct {
	clicore.JSONResult
	Input      string                             `json:"input"`
	File       string                             `json:"file,omitempty"`
	Bytes      int                                `json:"bytes,omitempty"`
	Clip       string                             `json:"clip"`
	FPS        int                                `json:"fps"`
	Frames     int                                `json:"frames"`
	Substeps   int                                `json:"substeps"`
	Iterations int                                `json:"solverIterations"`
	Keys       int                                `json:"keys"`
	Active     int                                `json:"active"`
	Passive    int                                `json:"passive"`
	SettledAt  int                                `json:"settledAtFrame"`
	Decimated  *animrootmotion.AnimDecimateReport `json:"decimated,omitempty"`
	Bodies     []sceneboids.RigidBodyReport       `json:"bodies"`
	// Constraints, Broken and Breaks appear only when the world has constraints.
	Constraints []sceneboids.RigidConstraintReport `json:"constraints,omitempty"`
	Broken      int                                `json:"broken,omitempty"`
	Breaks      []sceneboids.RigidBreakFrame       `json:"breaks,omitempty"`
	// Fields appear only when force fields act on the world.
	Fields []scenesculpt.ForceField `json:"fields,omitempty"`
	// Contacts appear only with -contact-events.
	Contacts *sceneboids.RigidContactReport `json:"contacts,omitempty"`
	Sidecars []string                       `json:"sidecars,omitempty"`
}

func defineRigidbody(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	var (
		bodiesPath   string
		out          string
		clipName     string
		sourceClip   string
		bodyType     string
		shape        string
		mass         float64
		friction     float64
		bounciness   float64
		linDamp      float64
		angDamp      float64
		velStr       string
		angVelStr    string
		gravityStr   string
		fps          int
		frames       int
		substeps     int
		iterations   int
		ground       bool
		groundY      float64
		deactivation bool
		explodeStr   string
		force        float64
		decimate     float64
		decimateRot  float64
		asJSON       bool
		connect      string
		connectThr   float64
		connectPat   string
		connectTol   float64
		fields       cliuv.ForceFieldFlags
		collStr      string
		contactEvs   bool
		contactSpeed float64
		contactWin   float64
		contactMax   int
		groundSurf   string
		eventsFor    string
	)
	fs.StringVar(&bodiesPath, "bodies", "", "YAML or JSON `file` of per-node rules: a bodies list of {match: <glob on node names>, type, shape, mass, friction, bounciness, linearDamping, angularDamping, velocity, angularVelocity, animated, deactivation, collections, surface}, later rules winning over earlier ones and over the flags, and a constraints list of {a, b: <globs>, type, pivot, axis, angle, distance, linear, angular, springs, velocity, angularVelocity, maxImpulse, maxAngularImpulse, breakable, threshold, disableCollisions}; a .blend input without -bodies takes its rigid body world, its bodies, constraints, frame rate, frame range, substeps, solver iterations and gravity standing for the flags not given, and other objects left out")
	fs.StringVar(&out, "o", "", "output `file` (.glb): the input with the baked clip added (default out/<name>-rigidbody.glb)")
	fs.StringVar(&clipName, "clip", "rigidbody", "`name` of the baked clip, one the input does not have; -source-clip picks the input's clip")
	fs.StringVar(&sourceClip, "source-clip", "", "input clip `name` or 0-based index that animated passive bodies follow (the only clip when omitted; required when the input has several)")
	fs.StringVar(&bodyType, "type", sceneboids.RigidBodyActive, "default body `type`: active (simulated and keyed), passive (a collider, static or animated) or none (left out)")
	fs.StringVar(&shape, "shape", sceneboids.RigidShapeConvex, "default collision `shape` fitted in each node's frame: box, sphere, capsule, convex, compound (one convex hull per drawing child, as Blender's Compound Parent) or mesh (passive only)")
	fs.Float64Var(&mass, "mass", sceneboids.DefaultRigidMass, "default mass in `kg` (> 0)")
	fs.Float64Var(&friction, "friction", sceneboids.DefaultRigidFriction, "default Coulomb friction `coefficient` (>= 0); a contact uses the geometric mean of both bodies'")
	fs.Float64Var(&bounciness, "bounciness", 0, "default restitution `e` in [0, 1]; a contact uses the larger of both bodies'")
	fs.Float64Var(&linDamp, "linear-damping", sceneboids.DefaultRigidLinearDamping, "default `fraction` of linear velocity lost per second, in [0, 1]")
	fs.Float64Var(&angDamp, "angular-damping", sceneboids.DefaultRigidAngularDamping, "default `fraction` of angular velocity lost per second, in [0, 1]")
	fs.StringVar(&velStr, "velocity", "0,0,0", "default initial velocity `x,y,z` in m/s")
	fs.StringVar(&angVelStr, "angular-velocity", "0,0,0", "default initial angular velocity `x,y,z` in rad/s")
	fs.StringVar(&gravityStr, "gravity", "0,-9.81,0", "world gravity `x,y,z` in m/s^2")
	fs.IntVar(&fps, "fps", sceneboids.DefaultRigidFPS, "frame `rate` of the baked clip, in frames per second")
	fs.IntVar(&frames, "frames", sceneboids.DefaultRigidFrames, "frames `N` to simulate; the clip keys frames 0 to N")
	fs.IntVar(&substeps, "substeps", sceneboids.DefaultRigidSubsteps, "simulation substeps `N` per frame")
	fs.IntVar(&iterations, "solver-iterations", sceneboids.DefaultRigidIterations, "constraint solver iterations `N` per substep")
	fs.BoolVar(&ground, "ground", false, "add an invisible static ground plane at -ground-y")
	fs.Float64Var(&groundY, "ground-y", 0, "height of the -ground plane in `metres`")
	fs.StringVar(&collStr, "collections", "1", "default collision `collections`, comma-separated numbers from 1 to 20: two bodies collide only when they share one, as Blender's Collision Collections; the -ground plane collides with all")
	fs.BoolVar(&deactivation, "deactivation", true, "let resting bodies fall asleep (Blender's Enable Deactivation)")
	fs.StringVar(&explodeStr, "explode", "", "explosion centre `x,y,z` in metres: each active body gets -force away from it at frame 0")
	fs.Float64Var(&force, "force", 0, "explosion impulse in `N*s`, divided by the squared distance beyond 1 m (needs -explode)")
	fs.Float64Var(&decimate, "decimate", 0, "drop keys a linear blend reproduces within this translation `tolerance` in metres (0 keeps every frame)")
	fs.Float64Var(&decimateRot, "decimate-rot", 0.25, "rotation tolerance in `degrees` for -decimate")
	fs.StringVar(&connect, "connect", "", "link every pair of touching active bodies, such as kiln destruct chunks, with a constraint of this `type`: "+strings.Join(sceneboids.RigidConstraintTypes, ", ")+" (Blender's Connect)")
	fs.Float64Var(&connectThr, "connect-threshold", sceneboids.DefaultRigidBreakThreshold, "breaking `impulse` in N*s of each -connect link per substep; 0 makes them unbreakable")
	fs.StringVar(&connectPat, "connect-pattern", sceneboids.RigidConnectAll, "-connect `pattern`: all links every touching pair, nearest only the shortest links that still join each touching cluster")
	fs.Float64Var(&connectTol, "connect-tolerance", sceneboids.DefaultRigidConnectTolerance, "widest gap in `metres` between two colliders that -connect still treats as touching")
	fs.Var(&fields, "field", cliuv.ForceFieldUsage+"; pushes every active body at its centre of mass, and a -bodies file takes the same keys in a fields list; a .blend input without -bodies adds its force fields, weighed by its rigid body world's effector weights")
	fs.BoolVar(&contactEvs, "contact-events", false, "add a contact clip event each time two bodies, one of them active, begin touching, for impact sounds and debris: the surface pair as payload (Unity's string), the approach speed as its float, and the bodies, surface types, speed, impulse, point and normal as data; a passive mesh body makes none")
	fs.Float64Var(&contactSpeed, "contact-min-speed", sceneboids.DefaultRigidContactMinSpeed, "-contact-events: slowest approach `speed` in m/s along the contact normal that makes an event")
	fs.Float64Var(&contactWin, "contact-window", sceneboids.DefaultRigidContactWindow, "-contact-events: `seconds` within which a pair's next contact begin folds into its last event instead of making another")
	fs.IntVar(&contactMax, "contact-max-per-frame", sceneboids.DefaultRigidContactMaxPerFrame, "-contact-events: most new events `N` a frame keeps, the fastest; 0 keeps all")
	fs.StringVar(&groundSurf, "ground-surface", "default", "-contact-events: surface type `name` of the -ground plane; a body's comes from a bodies rule's surface or its materials' kiln surfacetype tags")
	fs.StringVar(&eventsFor, "events-sidecar", "", "also write the output's clip events for an engine's importer, as clip events -engine does: `unity` (<stem>.events.unity.yaml), unreal (<stem>.events.unreal.json and .py) or godot (<stem>.events.tres)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("rigidbody takes one scene or model file, got %d arguments", len(args))
		}
		inPath := args[0]
		if !slices.Contains(sceneboids.RigidBodyTypes, bodyType) {
			return clicore.Usagef("-type must be one of %s, got %q", strings.Join(sceneboids.RigidBodyTypes, ", "), bodyType)
		}
		if !slices.Contains(sceneboids.RigidBodyShapes, shape) {
			return clicore.Usagef("-shape must be one of %s, got %q", strings.Join(sceneboids.RigidBodyShapes, ", "), shape)
		}
		if bodyType == sceneboids.RigidBodyActive && shape == sceneboids.RigidShapeMesh {
			return clicore.Usagef("-shape mesh is for passive bodies only")
		}
		finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
		switch {
		case !finite(mass) || mass <= 0:
			return clicore.Usagef("-mass must be > 0, got %v", mass)
		case !finite(friction) || friction < 0:
			return clicore.Usagef("-friction must be >= 0, got %v", friction)
		case !finite(bounciness) || bounciness < 0 || bounciness > 1:
			return clicore.Usagef("-bounciness must be in [0, 1], got %v", bounciness)
		case !finite(linDamp) || linDamp < 0 || linDamp > 1:
			return clicore.Usagef("-linear-damping must be in [0, 1], got %v", linDamp)
		case !finite(angDamp) || angDamp < 0 || angDamp > 1:
			return clicore.Usagef("-angular-damping must be in [0, 1], got %v", angDamp)
		case fps <= 0 || fps > 1000:
			return clicore.Usagef("-fps must be in [1, 1000], got %d", fps)
		case frames <= 0 || frames > 100000:
			return clicore.Usagef("-frames must be in [1, 100000], got %d", frames)
		case substeps <= 0 || substeps > 1000:
			return clicore.Usagef("-substeps must be in [1, 1000], got %d", substeps)
		case iterations <= 0 || iterations > 1000:
			return clicore.Usagef("-solver-iterations must be in [1, 1000], got %d", iterations)
		case !finite(groundY):
			return clicore.Usagef("-ground-y must be finite, got %v", groundY)
		case !finite(force):
			return clicore.Usagef("-force must be finite, got %v", force)
		case !finite(decimate) || decimate < 0:
			return clicore.Usagef("-decimate must be >= 0, got %v", decimate)
		case !finite(decimateRot) || decimateRot <= 0:
			return clicore.Usagef("-decimate-rot must be > 0, got %v", decimateRot)
		case strings.TrimSpace(clipName) == "":
			return clicore.Usagef("-clip must not be empty")
		case !contactEvs && (contactSpeed != sceneboids.DefaultRigidContactMinSpeed || contactWin != sceneboids.DefaultRigidContactWindow || contactMax != sceneboids.DefaultRigidContactMaxPerFrame || groundSurf != "default"):
			return clicore.Usagef("-contact-min-speed, -contact-window, -contact-max-per-frame and -ground-surface need -contact-events")
		case !finite(contactSpeed) || contactSpeed < 0:
			return clicore.Usagef("-contact-min-speed must be >= 0, got %v", contactSpeed)
		case !finite(contactWin) || contactWin < 0:
			return clicore.Usagef("-contact-window must be >= 0, got %v", contactWin)
		case contactMax < 0:
			return clicore.Usagef("-contact-max-per-frame must be >= 0, got %d", contactMax)
		}
		if err := sceneboids.ValidateRigidSurface(groundSurf); err != nil {
			return clicore.Usagef("-ground-surface: %v", err)
		}
		if eventsFor != "" {
			if err := clicore.CheckEngine("events-sidecar", eventsFor); err != nil {
				return err
			}
		}
		var contacts *sceneboids.RigidContactOptions
		if contactEvs {
			contacts = &sceneboids.RigidContactOptions{MinSpeed: contactSpeed, Window: contactWin, MaxPerFrame: contactMax, GroundSurface: groundSurf}
		}
		vel, err := parseRigidVec("-velocity", velStr)
		if err != nil {
			return err
		}
		angVel, err := parseRigidVec("-angular-velocity", angVelStr)
		if err != nil {
			return err
		}
		gravity, err := parseRigidVec("-gravity", gravityStr)
		if err != nil {
			return err
		}
		collections, err := parseRigidCollections(collStr)
		if err != nil {
			return err
		}
		var conn *sceneboids.RigidConnect
		switch {
		case connect != "" && !slices.Contains(sceneboids.RigidConstraintTypes, connect):
			return clicore.Usagef("-connect must be one of %s, got %q", strings.Join(sceneboids.RigidConstraintTypes, ", "), connect)
		case connect == "" && (connectThr != sceneboids.DefaultRigidBreakThreshold || connectPat != sceneboids.RigidConnectAll || connectTol != sceneboids.DefaultRigidConnectTolerance):
			return clicore.Usagef("-connect-threshold, -connect-pattern and -connect-tolerance need -connect")
		case !slices.Contains(sceneboids.RigidConnectPatterns, connectPat):
			return clicore.Usagef("-connect-pattern must be one of %s, got %q", strings.Join(sceneboids.RigidConnectPatterns, ", "), connectPat)
		case !finite(connectThr) || connectThr < 0:
			return clicore.Usagef("-connect-threshold must be >= 0, got %v", connectThr)
		case !finite(connectTol) || connectTol < 0:
			return clicore.Usagef("-connect-tolerance must be >= 0, got %v", connectTol)
		case connect != "":
			conn = &sceneboids.RigidConnect{Type: connect, Threshold: connectThr, Pattern: connectPat, Tolerance: connectTol}
		}
		var explode *[3]float64
		if strings.TrimSpace(explodeStr) != "" {
			c, err := parseRigidVec("-explode", explodeStr)
			if err != nil {
				return err
			}
			if force == 0 {
				return clicore.Usagef("-explode needs a non-zero -force")
			}
			explode = &c
		} else if force != 0 {
			return clicore.Usagef("-force needs -explode")
		}

		stem := clicore.SanitizeFilePart(strings.TrimSuffix(strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath)), ".scene"))
		if out == "" {
			out = filepath.Join("out", stem+"-rigidbody.glb")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o must end in .glb, got %q", out)
		}

		var spec sceneboids.RigidBodySpec
		if bodiesPath != "" {
			data, err := os.ReadFile(bodiesPath)
			if err != nil {
				return err
			}
			if spec, err = sceneboids.ParseRigidBodySpec(data); err != nil {
				return clicore.Usagef("-bodies %s: %v", bodiesPath, err)
			}
		}
		// A .blend file's rigid body world stands for -bodies, and its settings for the flags not given.
		var blendNotes []string
		if bodiesPath == "" && strings.EqualFold(filepath.Ext(inPath), ".blend") {
			br, err := blendRigidWorld(inPath)
			if err != nil {
				return err
			}
			if br != nil {
				spec, blendNotes = br.spec, br.notes
				set := br.settings
				given := map[string]bool{}
				fs.Visit(func(f *flag.Flag) { given[f.Name] = true })
				if !given["fps"] {
					fps = set.FPS
				}
				if !given["frames"] {
					frames = set.Frames
				}
				if !given["substeps"] {
					substeps = set.Substeps
				}
				if !given["solver-iterations"] {
					iterations = set.Iterations
				}
				if !given["gravity"] {
					gravity = set.Gravity
				}
				if !given["type"] {
					bodyType = sceneboids.RigidBodyNone
				}
			}
		}
		flagFields, err := fields.Parse()
		if err != nil {
			return err
		}
		allFields := append(spec.Fields, flagFields...)

		doc := RigidbodyResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "rigidbody", Diagnostics: []diag.Diagnostic{}},
			Input:      inPath,
			Clip:       clipName,
			FPS:        fps,
			Frames:     frames,
			Substeps:   substeps,
			Iterations: iterations,
			Bodies:     []sceneboids.RigidBodyReport{},
			Fields:     allFields,
		}
		for _, n := range blendNotes {
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: "blend-rigid-body", File: inPath, Message: n})
		}
		fail := func(err error) error {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}

		sc, ds, _, err := clibakemaps.LoadBakeInput(inPath)
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if err != nil {
			return fail(err)
		}
		if diag.HasErrors(ds) {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		bake, err := sceneboids.BakeRigidBodies(sc, sceneboids.RigidBodyOptions{
			Defaults: sceneboids.RigidBodySettings{
				Type:            bodyType,
				Shape:           shape,
				Mass:            mass,
				Friction:        friction,
				Bounciness:      bounciness,
				LinearDamping:   linDamp,
				AngularDamping:  angDamp,
				Velocity:        vel,
				AngularVelocity: angVel,
				Deactivation:    deactivation,
				Collections:     collections,
			},
			Rules:       spec.Bodies,
			Constraints: spec.Constraints,
			Connect:     conn,
			Fields:      allFields,
			Gravity:     gravity,
			FPS:         fps,
			Frames:      frames,
			Substeps:    substeps,
			Iterations:  iterations,
			Ground:      ground,
			GroundY:     groundY,
			Explode:     explode,
			Force:       force,
			SourceClip:  sourceClip,
			ClipName:    clipName,
			Contacts:    contacts,
		})
		if err != nil {
			return fail(err)
		}
		doc.Bodies = bake.Bodies
		doc.Active, doc.Passive = bake.Active, bake.Passive
		doc.SettledAt = bake.SettledAt
		doc.Keys = len(bake.Animation.Times)
		doc.Constraints, doc.Broken, doc.Breaks = bake.Constraints, bake.Broken, bake.Breaks
		doc.Contacts = bake.Contacts

		var anims []scenemodel.GLBAnimation
		clips, _ := scenefbx.ModelClips(sc.Built, fps)
		for _, mc := range clips {
			if mc.Animation.Name == clipName {
				return fail(fmt.Errorf("the input already has a clip named %q; choose another -clip, or name the clip the bodies follow with -source-clip", clipName))
			}
			anims = append(anims, mc.Animation)
		}
		anims = append(anims, bake.Animation)
		glb, _, err := sceneexportglb.ExportGLB(sc.Built, anims)
		if err != nil {
			return fail(err)
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return fail(err)
		}
		if decimate > 0 {
			rep, err := decimateRigidClip(glb, out, clipName, decimate, decimateRot)
			if err != nil {
				return fail(err)
			}
			doc.Decimated = &rep
			doc.Bytes = rep.OutputBytes
		} else {
			if err := mediaexr.WriteFile(out, glb); err != nil {
				return fail(err)
			}
			doc.Bytes = len(glb)
		}
		if eventsFor != "" {
			files, err := clicore.WriteEngineEvents(eventsFor, animimport.EngineClipsFromAnimations(anims), animimport.EngineEventsOptions{Model: filepath.Base(out), FPS: float64(fps)}, clicore.EngineEventsPath(out, eventsFor))
			if err != nil {
				return fail(err)
			}
			doc.Sidecars = files
		}
		doc.File = out
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			settled := "still moving at the end"
			if bake.SettledAt >= 0 {
				settled = fmt.Sprintf("all asleep from frame %d", bake.SettledAt)
			}
			fmt.Fprintf(w, "baked %d active and %d passive bodies over %d frames at %d fps (%s) -> %s clip %q (%d bytes)\n",
				bake.Active, bake.Passive, frames, fps, settled, out, clipName, doc.Bytes)
			if len(bake.Constraints) > 0 {
				fmt.Fprintf(w, "%d constraints, %d broken\n", len(bake.Constraints), bake.Broken)
				for _, br := range bake.Breaks {
					names := make([]string, len(br.Constraints))
					for i, c := range br.Constraints {
						r := bake.Constraints[c]
						names[i] = fmt.Sprintf("%s (%s-%s)", r.Name, r.A, r.B)
					}
					fmt.Fprintf(w, "  frame %d: %d broke: %s\n", br.Frame, br.Count, strings.Join(names, ", "))
				}
			}
			if c := bake.Contacts; c != nil {
				fmt.Fprintf(w, "%d contact events (%d slower than -contact-min-speed, %d coalesced, %d past -contact-max-per-frame)\n", len(c.Events), c.Slow, c.Coalesced, c.Dropped)
			}
			for _, f := range doc.Sidecars {
				fmt.Fprintln(w, f)
			}
		})
	}
}

// decimateRigidClip writes glb to out with the clip's keys thinned by anim.DecimateAnimGLB, which reads and writes files.
func decimateRigidClip(glb []byte, out, clip string, posTol, rotTolDeg float64) (animrootmotion.AnimDecimateReport, error) {
	tmp, err := os.CreateTemp(filepath.Dir(out), ".rigidbody-*.glb")
	if err != nil {
		return animrootmotion.AnimDecimateReport{}, err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(glb); err != nil {
		tmp.Close()
		return animrootmotion.AnimDecimateReport{}, err
	}
	if err := tmp.Close(); err != nil {
		return animrootmotion.AnimDecimateReport{}, err
	}
	rep, err := animrootmotion.DecimateAnimGLB(tmp.Name(), out, animrootmotion.AnimDecimateOptions{
		Clip:      clip,
		PosTol:    posTol,
		PosTolSet: true,
		RotTolDeg: rotTolDeg,
		RotTolSet: true,
	})
	rep.Input = ""
	return rep, err
}

func parseRigidCollections(s string) ([]int, error) {
	var out []int
	for f := range strings.SplitSeq(s, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(f))
		if err != nil {
			return nil, clicore.Usagef("-collections expects comma-separated numbers, got %q", s)
		}
		out = append(out, n)
	}
	if err := sceneboids.ValidateRigidCollections(out); err != nil {
		return nil, clicore.Usagef("-collections: %v", err)
	}
	return out, nil
}

func parseRigidVec(name, s string) ([3]float64, error) {
	v, err := clispatial.ParseFloatList(s)
	if err != nil || len(v) != 3 {
		return [3]float64{}, clicore.Usagef("%s expects x,y,z, got %q", name, s)
	}
	for _, c := range v {
		if math.IsNaN(c) || math.IsInf(c, 0) {
			return [3]float64{}, clicore.Usagef("%s must be finite, got %q", name, s)
		}
	}
	return [3]float64{v[0], v[1], v[2]}, nil
}
