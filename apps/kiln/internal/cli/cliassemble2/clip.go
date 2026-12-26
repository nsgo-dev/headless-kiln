package cliassemble2

import (
	"flag"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animconstraints"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

var ClipCommand = &Command{
	Name:    "clip",
	OutExts: []string{".glb", ".json", ".yaml", ".tres"},
	Args:    "quadruped|creature|walk|run|idle|idle_alt|attack|attack1|attack2|jump|hit|stagger|knockdown|getup|stun|cast|crouch|dodge|block|strafe_l|strafe_r|death|interact|climb|sit|wave|cheer|talk|sleep|patrol_look|guard_salute|pickup_ground|vault|mantle|ledge_hang|shimmy|swim|tread|crawl|prone|carry|push|pull|turn|start|stop|pivot|mirror|loop|join|layer|curve|tween|constrain|speedcurve|database|search|events|import-settings|blend2d|aimoffset|springs|graph|face|depenetrate|physics <model.glb>, or pair handshake|high_five|hug|takedown|throw|lift -rig-a <a.glb>",
	Summary: "Make walk, run, idle, attack and other clips for a humanoid, quadruped or creature rig, or edit, mirror, loop, layer and join clips: bake facial expressions or an Apple ARKit face capture recorded with Live Link Face, generate a quadruped rig's walk, trot, canter, transverse or rotary gallop with planted paws and a footstep event per paw, or its idle, a serpent's undulation, a hexapod's tripod or a spider's tetrapod or wave gait with planted feet, a bird's flap, glide or hop, or their idles, generate a humanoid rig's walk or run with footstep events, its idle, idle_alt, crouch, sit, talk, sleep or patrol_look with planted feet, its attacks, jump, hit reactions (a hit, stagger, knockdown, getup and stun, from the front, back, left or right), cast, dodge, block, strafe_l, strafe_r, death, interact, climb, wave, cheer, guard_salute or pickup_ground with gameplay clip events, its vault, mantle, ledge_hang or shimmy over an obstacle of a given height and depth with root motion, hands IK-planted on the top edge and hand and foot contact events, one clip per height from kiln navlink's links, its swim (freestyle or breaststroke) and tread at a water height, crawl on hands and knees and prone army crawl with the hands, forearms and knees planted, and carry, push and pull walks holding a box or an object's face, with root motion, its locomotion transitions (turns in place, starts and stops between standing and a walk or run, and plant-and-turn pivots) with footsteps, wrists, eyes, jaw and blink keyed along on a full VRM skeleton, mirror or loop a clip, crossfade two clips with their events, layer clips with NLA replace/additive blending and bone masks, apply F-Curve modifiers (stepped holds, fractal noise, smoothing, rotation limits, RDP keyframe decimation, quaternion flip filter, cycles and time envelopes), build pose-to-pose keyframe clips with Blender easing curves, evaluate and bake Blender-style bone constraints (copy, limit, track, stretch to, child of, transformation, follow path, clamp to, pivot, shrinkwrap, floor and two-bone IK), remap timing with non-uniform speed curves and hitstop holds, build a Motion Matching pose/trajectory feature database or search lowest-cost transition frames between clips, inspect or edit clip gameplay events and auto-detect footsteps, write each clip's loop and root motion and a humanoid's avatar into Unity, Unreal, Godot or NSGo Game import settings, synthesize 2D locomotion blend-space clips from 2-4 weighted input clips, solve an aim offset's grid of yaw and pitch additive poses with its engine blend space, bake its hair and skirt springs into a clip, move forearms, hands and shins that pass into the body back out of it with two-bone IK, correct a clip toward physics (ballistic flights, held angular momentum, balance over the support polygon and planted contacts) against a mass model fitted to the skin, play an NSGo Game animation graph with its machine events and morph weights, or generate a paired animation of two characters, a handshake, high five, hug, takedown, throw or lift, as two clips of the same length with their hands held on each other by IK, the shared events on the same frames and the sync offset that aligns B to A, as a named glTF animation a cutscene's gltfClip plays, with the hair and skirt chains' swing simulated into it",
	Define:  defineClip,
}

func defineClip(a *App, fs *flag.FlagSet) func(args []string) error {
	var (
		out, name, src, mapFile, trim     string
		trimStart, trimEnd                float64
		graphFile, state, expressions     string
		liveLink, shapeMap                string
		liveLinkFPS                       float64
		groundScene, ground, platformAnim string
		springs, springLoop               string
		mask, limitRot, cyclesStr         string
		maskChildren                      bool
		sets                              clicore.GraphSettings
		fps, cycles                       int
		g                                 animcore.GaitOptions
		e                                 animclipedit.EditOptions
		nla                               animcore.NLAOptions
		influence                         string
		fc                                animbvh.FCurveOptions
		tf                                clispatial.TweenFlags
		cf                                clispatial.ConstrainFlags
		rmf                               clispatial.RootMotionFlags
		mmf                               motionMatchFlags
		evf                               clipEventsFlags
		aof                               aimOffsetFlags
		lf                                locomotionFlags
		trf                               traversalFlags
		pf                                physicsFlags
		prf                               clispatial.PairFlags
		importEngines                     string
		ikTarget                          string
		penMargin                         float64
		asJSON                            bool
	)
	fs.StringVar(&expressions, "expressions", "", "bake morph.<name> tracks from an animation YAML `file` over the output, or alone with clip face")
	fs.StringVar(&liveLink, "livelink", "", "face: an Apple ARKit face capture `file` (.csv) as Unreal's Live Link Face app records it, keying each blend shape column onto the morph target of that name and the head and eye yaw, pitch and roll (radians) onto the Head, LeftEye and RightEye joints")
	fs.Float64Var(&liveLinkFPS, "livelink-fps", animbvh.DefaultLiveLinkFPS, "face: the `rate` the -livelink recording was made at, which its timecodes' frame field counts")
	fs.StringVar(&shapeMap, "shape-map", "", "face: morph targets the -livelink columns drive where the mesh does not use ARKit's names, `column=target,...` or a YAML or JSON file mapping columns to targets")
	fs.StringVar(&out, "o", "", "output `file` (.glb): the rig with the clip added, which may be the input (default <input stem>.clips.glb); database writes a .json, and events -engine the engine's .yaml, .json or .tres")
	fs.StringVar(&name, "name", "", "`name` of the written clip, replacing one of that name (default the operation's name for a generated clip, the -state or graph for graph, else the edited clip's)")
	fs.StringVar(&src, "clip", "", "mirror, loop, join, layer, curve, constrain, speedcurve, springs: the rig's clip `name` to edit, or its 0-based index")
	fs.StringVar(&nla.Overlay, "overlay", "", "layer: overlay clip `name` or 0-based index layered onto -clip")
	fs.StringVar(&nla.Mode, "mode", animcore.NLAModeReplace, "layer: Blender NLA blend `mode`, replace, add, combine (location adds, scale multiplies, rotation post-multiplies: additive layers), subtract or multiply")
	fs.StringVar(&nla.AddRef, "add-ref", animcore.NLAAddRefFirst, "layer (-mode add, subtract, combine): reference pose the overlay is measured against, `first` (overlay frame 0) or rest (rig rest pose); combine defaults to rest")
	fs.StringVar(&mask, "mask", "", "layer, curve: bone mask preset (upper_body, lower_body, arms, head, spine, all) or comma-separated bone `names`")
	fs.BoolVar(&maskChildren, "mask-children", true, "layer, curve: expand explicit bones in -mask to their hierarchy descendants")
	fs.Float64Var(&nla.Offset, "offset", 0, "layer: overlay start time in `seconds`")
	fs.Float64Var(&nla.Weight, "weight", 1, "layer: layer influence in `0..1`")
	fs.Float64Var(&nla.EaseIn, "ease-in", 0, "layer: overlay ease-in duration in `seconds`")
	fs.Float64Var(&nla.EaseOut, "ease-out", 0, "layer: overlay ease-out duration in `seconds`")
	fs.IntVar(&nla.Repeat, "repeat", 1, "layer: number of consecutive overlay `repeats`")
	fs.StringVar(&influence, "influence", "", "layer: animated layer influence, `time:value,...` keys (or ;-separated) in output seconds and 0..1, linear between keys and held outside them, in place of -weight, -ease-in and -ease-out")
	fs.IntVar(&fc.Step, "step", 0, "curve: quantize sampling to `N`-frame holds with STEP interpolation")
	fs.Float64Var(&fc.Noise, "noise", 0, "curve: deterministic fractal noise `amplitude` (degrees for rotation, scaled metres for root/translating bones)")
	fs.Float64Var(&fc.NoiseFreq, "noise-freq", 2, "curve: fractal noise frequency in `Hz`")
	fs.Int64Var(&fc.NoiseSeed, "noise-seed", 0, "curve: deterministic noise `seed`")
	fs.IntVar(&fc.Smooth, "smooth", 0, "curve, face: Gaussian smoothing `iterations` over sampled channels (face: over every resampled -livelink column)")
	fs.IntVar(&fc.SmoothWindow, "smooth-window", 5, "curve, face: Gaussian smoothing kernel width in `frames`")
	fs.Float64Var(&fc.Simplify, "simplify", 0, "curve: Ramer-Douglas-Peucker keyframe decimation `tolerance` (degrees for rotation, units for translation/scale/morph)")
	fs.StringVar(&limitRot, "limit-rot", "", "curve: clamp masked bones' Euler XYZ angles to `minX,maxX,minY,maxY,minZ,maxZ` degrees")
	tf.Register(fs)
	cf.Register(fs)
	rmf.Register(fs)
	mmf.Register(fs)
	evf.Register(fs)
	aof.Register(fs)
	lf.Register(fs)
	trf.Register(fs, &g)
	pf.Register(fs)
	prf.Register(fs)
	fs.StringVar(&importEngines, "engine", "", "import-settings: "+clibakemaps.ImportEnginesUsage+"; events: write the clips' events for an engine's importer to -o instead of editing them: unity (a ModelImporter clipAnimations fragment for the model's .meta), unreal (a sidecar JSON and the editor Python script that applies it) or godot (an AnimationLibrary .tres), for every clip or the -clip one; aimoffset: the one engine the clips and blend space are written for: nsgo (default, <stem>.aimoffset.animgraph.yaml), unreal (<stem>.aimoffset.py, building an Aim Offset), unity (<stem>.aimoffset.unity.yaml, an additive layer's 2D Freeform Cartesian blend tree) or godot (<stem>.aimoffset.tres, an AnimationNodeBlendSpace2D)")
	fs.StringVar(&ikTarget, "ikrig-target", "", "import-settings -engine unreal: the target IK Rig `asset` the IK Retargeter maps a humanoid or quadruped onto (default "+animimport.UnrealMannequinIKRig+", the UE5 mannequin's, for a humanoid; a quadruped gets no retargeter without one)")
	fs.StringVar(&e.Anchor, "anchor", "hips", "join or loop: align `hips`, a planted foot (left or right), or auto-detect support. For join, velocity blends horizontal hip velocities. A travelling loop can adjust the supporting leg from its preceding swing")
	fs.Float64Var(&e.Match, "match", 0, "join: search up to `seconds` into the next clip for the closest pose and motion, trimming earlier keys and events")
	fs.StringVar(&e.Next, "next", "", "join: second clip `name` on the same rig, or its 0-based index")
	fs.StringVar(&mapFile, "map", "auto", "bone map: auto, or a boneMap YAML `file` mapping humanoid roles to the rig's bones (quadruped: NSGo Game's quadruped roles and Tail chain, with profile: quadruped; creature: the bird, serpent, hexapod or spider profile kiln rig -map-out writes)")
	fs.IntVar(&fps, "fps", 30, "keyframes `N` per second; a cycle or idle is rounded to whole frames of it so it loops on a frame")
	fs.StringVar(&cyclesStr, "cycles", "", "walk, run, carry, push, pull: `N` cycles of two steps (default 1); swim, crawl, prone: N stroke or crawl cycles (default 1); quadruped: N gait cycles, one footfall of each paw (default 1); creature: N wavelengths, steps of every leg, wingbeats or hops (default 1); curve: F-Curve cycle mode, repeat, repeat-offset or mirrored")
	fs.StringVar(&platformAnim, "platform-anim", "", "walk, run: timeline cutscene `file` carrying the rig with the rigid motion of -ground")
	fs.BoolVar(&g.Stairs, "stairs", false, "walk, run: fit footfalls to level treads and clear risers on -ground")
	fs.StringVar(&groundScene, "ground-scene", "", "walk, run: rest terrain scene `file` in rig coordinates, with -ground")
	fs.StringVar(&ground, "ground", "", "walk, run: visible support mesh `id` in -ground-scene, incompatible with -in-place; physics: the ground's height in metres, which no foot or hand passes below (default where the feet stand at rest)")
	fs.Float64Var(&g.TravelSpeed, "travel-speed", 0, "walk, run, carry, push, pull, and the gait of start, stop and pivot: target ground speed in `m/s` before in-place removal, instead of -stride; optionally set -cadence; swim, crawl, prone: the speed, setting the cycle's length for the default stride; quadruped: the speed, which -gait auto picks the gait for; creature: the speed (default from the body length, leg reach or wingspan)")
	fs.Float64Var(&g.Stride, "stride", 0, "walk, run, and the gait of start, stop and pivot: `metres` one foot travels per cycle (default 1.3 leg lengths walking, 1.9 running; carry, push and pull shorter, and shorter again under -load); swim, crawl, prone: metres the body travels per cycle (default 1.8 leg lengths swimming freestyle, 1.2 breaststroke, 0.42 crawling, 0.3 prone); quadruped: metres the body travels per cycle (default 2.3 leg lengths times the gait's Froude number to the power 0.3); creature: metres per cycle, a serpent's wavelength (default 0.6 body lengths)")
	fs.Float64Var(&g.Cadence, "cadence", 0, "walk, run, carry, push, pull, and the gait of start, stop and pivot: `steps` per minute (default 110 walking and 165 running for 0.9 m legs, scaling with the square root of leg length)")
	fs.Float64Var(&g.StepHeight, "step-height", 0, "walk, run, carry, push, pull, and the gait of start, stop and pivot: `metres` a swinging foot lifts (default 0.08 leg lengths walking, 0.22 running); quadruped: metres a paw lifts (default 0.1 leg lengths walking to 0.2 galloping); creature: metres a hexapod's or spider's foot lifts (default 0.25 leg reaches) or a bird's hop rises (default 0.3 leg lengths)")
	fs.Float64Var(&g.Bounce, "bounce", 0, "walk, run, and the gait of start, stop and pivot: `metres` the hips rise and fall either side of their mean (default 0.02 leg lengths walking, 0.04 running); quadruped: the body's (default 0.012 leg lengths walking to 0.055 galloping); creature: the body's, a hop's crouch")
	fs.Float64Var(&g.ArmSwing, "arm-swing", 0, "walk, run, and the gait of start, stop and pivot: `degrees` the arms swing either side of hanging (default 18 walking, 32 running)")
	fs.Float64Var(&g.FootRoll, "foot-roll", 0, "walk, run, and the gait of start, stop and pivot: `degrees` the heel rises as the foot peels off its toe, after striking with its heel and rolling flat (default 30 walking, 40 running; the heel strike is half of it walking and a quarter running)")
	fs.BoolVar(&g.FlatFeet, "flat-feet", false, "walk, run, and the gait of start, stop and pivot: keep each foot flat for its whole contact instead of rolling it heel to toe")
	fs.BoolVar(&g.InPlace, "in-place", false, "walk, run, strafe_l, strafe_r, swim, crawl, prone, carry, push, pull, quadruped, creature: keep the hips over the origin, the planted feet sliding back, for sprites and engines that move the character themselves; jump, dodge, stagger, knockdown: stay at the origin")
	fs.Float64Var(&g.Duration, "duration", 4, "idle, quadruped and creature -gait idle: `seconds`, holding two breaths and one weight shift; creature -gait glide: seconds; idle_alt, stun, crouch, sit, talk, sleep, patrol_look, tread: loop seconds; attack, attack1, attack2, hit, stagger, knockdown, getup, cast, dodge, block, strafe_l, strafe_r, death, interact, climb, wave, cheer, guard_salute, pickup_ground, vault, mantle, ledge_hang, shimmy: seconds (scaled with the square root of leg length); jump: seconds in all, the ground phases stretched around the flight; graph: seconds the graph plays")
	fs.Float64Var(&g.Intensity, "intensity", 1, "attack, attack1, attack2, jump, hit, stagger, stun, cast, crouch, dodge, block, strafe_l, strafe_r, death, interact, climb, sit, wave, cheer, talk, sleep, patrol_look, guard_salute, pickup_ground: `factor` scaling how far the body moves from standing")
	fs.StringVar(&g.Side, "side", "", "attack, attack1, attack2, dodge, block, interact, wave, guard_salute, pickup_ground: `left` or right (default right, left for attack2's overhead chop); shimmy: the way it moves along the ledge (default right); quadruped: the leading side of a canter or gallop, whose fore paw lands last (default right); jump -land one: the foot that lands first (default right)")
	fs.StringVar(&g.Dir, "dir", "front", "hit, stagger, knockdown: the side the blow comes from, `front`, back, left or right, which the body recoils, stumbles or falls away from; getup: the -dir of the knockdown it rises from, back getting up from lying on the face and the others from lying on the back")
	fs.StringVar(&g.Land, "land", "both", "jump: `both` feet land together, or one, the -side foot first and the other a few frames later")
	fs.Float64Var(&g.Height, "height", 0, "jump: `metres` the hips rise above where they leave the ground (default 0.35 leg lengths), setting the time in the air")
	fs.Float64Var(&g.Distance, "distance", 0, "jump, dodge: `metres` forward the motion travels (default 0.8 leg lengths jumping, 0.9 dodging); stagger, knockdown: metres the blow carries the body away from it (default 0.55 leg lengths staggering, 0.45 knocked down); shimmy: metres along the ledge one hand-over-hand move takes (default 0.3 leg lengths)")
	fs.StringVar(&graphFile, "graph", "", "graph: the NSGo Game animation graph `file` (*.animgraph.yaml) to play on the rig, whose clips, masks and parameters are checked against it")
	fs.StringVar(&state, "state", "", "graph: start every machine layer that has the state `name` in it, instead of at its entry")
	fs.Var(&sets, "set", "graph: give a parameter a value, `name=value`, repeatable: a number, from:to for a float ramped over -duration (a sweep across a blend space), true or false for a bool, or the seconds at which a trigger fires")
	fs.Float64Var(&g.WaterHeight, "water-height", 0, "swim, tread: `metres` above the ground of the water's surface, which the swimming body lies just below and the treading chin just above (default 0.9 leg lengths swimming, a little over the standing head treading)")
	fs.StringVar(&g.Stroke, "stroke", animbvh.StrokeFreestyle, "swim: `freestyle`, alternate arm strokes rolling the body with a flutter kick and a breath to the right, or breaststroke, a symmetric pull, whip kick and glide")
	fs.Float64Var(&g.Load, "load", 0.5, "carry, push, pull: how heavy the box or the object is, `0` (weightless) to 1, leaning the body back under a box, into a push or away from a pull, and shortening and slowing the steps")
	fs.Float64Var(&g.Sway, "sway", 0, "idle, and the idle turn, start, stop and pivot stand in: `metres` the hips shift side to side (default 0.025 leg lengths)")
	fs.StringVar(&trim, "trim", "", "face: `start,end` seconds of the -livelink recording to keep, from its first frame (default all of it)")
	fs.Float64Var(&e.Blend, "blend", 0, "loop or join: `seconds` to ease into the first pose or overlap with the next clip (default a quarter of the shorter length); depenetrate: whole frames to ease each correction in and out over (default 3); physics: whole frames each correction eases in and out over (default 6)")
	fs.Float64Var(&penMargin, "margin", animconstraints.DefaultPenetrationMargin, "depenetrate: clearance in `metres` each forearm, hand and shin keeps from the capsules fitted around the body's rest skin")
	fs.StringVar(&springs, "springs", animbvh.SpringsBake, "the springs of the rig's VRMC_springBone setup, which kiln rig -chains writes for its hair and skirt chains: `bake` simulates their swing over the clip and keys it in, colliding with the legs, hips, head, neck and chest; live keys only the skirt helpers' following of the thighs and leaves the chains to an engine's springs; off leaves them as the clip keys them")
	fs.StringVar(&springLoop, "spring-loop", "auto", "-springs bake: `auto`, yes or no: whether the clip is a cycle, whose springs are played over until they swing the same way each time so it still loops; auto takes walk, run, idle, idle_alt, stun, crouch, strafe_l, strafe_r, climb, sit, talk, sleep, patrol_look, swim, tread, crawl, prone, carry, push, pull and loop as cycles, the one-shot actions not, and other clips by whether their last pose is their first")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		ops := slices.Sorted(func(yield func(string) bool) {
			for op := range clispatial.ClipFlags {
				if !yield(op) {
					return
				}
			}
		})
		if len(args) != 2 {
			return clicore.Usagef("clip takes an operation (%s) and a rig .glb, got %q", strings.Join(ops, ", "), args)
		}
		op, in := args[0], args[1]
		if msg, ok := clispatial.ClipRemoved[op]; ok {
			return clicore.Usagef("%s", msg)
		}
		allowed, ok := clispatial.ClipFlags[op]
		if !ok {
			return clicore.Usagef("unknown clip operation %q: want %s", op, strings.Join(ops, ", "))
		}
		var wrong []string
		var travelSpeedSet, durationSet, fpsSet, addRefSet bool
		var envelopeSet, captureSet []string
		fs.Visit(func(f *flag.Flag) {
			if op == clispatial.ClipFace && f.Name != "livelink" && slices.Contains(clispatial.ClipFlags[clispatial.ClipFace], f.Name) {
				captureSet = append(captureSet, "-"+f.Name)
			}
			if f.Name == "add-ref" {
				addRefSet = true
			}
			if f.Name == "weight" || f.Name == "ease-in" || f.Name == "ease-out" {
				envelopeSet = append(envelopeSet, "-"+f.Name)
			}
			if f.Name == "travel-speed" {
				travelSpeedSet = true
			}
			if f.Name == "duration" {
				durationSet = true
			}
			if f.Name == "fps" {
				fpsSet = true
			}
			if op == clispatial.ClipFace && (f.Name == "springs" || f.Name == "spring-loop") {
				wrong = append(wrong, "-"+f.Name)
			}
			if !slices.Contains(clispatial.ClipCommon, f.Name) && !slices.Contains(allowed, f.Name) {
				wrong = append(wrong, "-"+f.Name)
			}
		})
		if len(wrong) > 0 {
			return clicore.Usagef("clip %s does not take %s", op, strings.Join(wrong, ", "))
		}
		if op == animclipedit.ClipDatabase || op == animclipedit.ClipSearch {
			return mmf.Run(a, op, in, out, mapFile, fps, asJSON)
		}
		if op == clibakemaps.ClipImportSettings {
			return runClipImportSettings(a, fs, in, importEngines, ikTarget, asJSON)
		}
		if op == clispatial.ClipAimOffset {
			return aof.Run(a, fs, in, out, mapFile, importEngines, asJSON)
		}
		if op == clispatial.ClipDepenetrate {
			return runDepenetrate(a, fs, in, out, mapFile, mmf.clips, penMargin, e.Blend, fps, asJSON)
		}
		if op == clispatial.ClipPhysics {
			return pf.run(a, fs, in, out, mapFile, mmf.clips, ground, e.Blend, fps, asJSON)
		}
		if op == clispatial.ClipPair {
			doc, summary, err := prf.Run(fs, in, out, name, mapFile, fps, g.Duration, durationSet, springs, springLoop)
			if err != nil {
				return err
			}
			if !asJSON && doc.Error == "" && summary != "" {
				fmt.Fprintln(a.Stdout, summary)
			}
			return a.Finish(asJSON, doc, &doc.JSONResult)
		}
		if op == animimport.ClipEvents || op == animimport.ClipBlend2D {
			evf.export = importEngines
			return evf.Run(a, fs, op, in, out, name, src, mmf.clips, mapFile, fps, g.Duration, durationSet, asJSON)
		}
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return clicore.Usagef("%q must be a .glb, which clip adds the clip to", in)
		}
		if out == "" {
			out = strings.TrimSuffix(in, filepath.Ext(in)) + ".clips.glb"
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}
		if springs != animbvh.SpringsBake && springs != animbvh.SpringsLive && springs != animbvh.SpringsOff {
			return clicore.Usagef("-springs must be bake, live or off, got %q", springs)
		}
		if springLoop != "auto" && springLoop != "yes" && springLoop != "no" {
			return clicore.Usagef("-spring-loop must be auto, yes or no, got %q", springLoop)
		}
		if op == clispatial.ClipSprings && springs == animbvh.SpringsOff {
			return clicore.Usagef("clip springs bakes or clears the springs, so it takes -springs bake or live")
		}
		if fps < 1 || fps > 240 {
			return clicore.Usagef("-fps must be 1 to 240, got %d", fps)
		}
		if platformAnim != "" && ground == "" {
			return clicore.Usagef("-platform-anim requires -ground-scene and -ground")
		}
		if g.Stairs && ground == "" {
			return clicore.Usagef("-stairs requires -ground-scene and -ground")
		}
		if (groundScene == "") != (ground == "") || (ground != "" && g.InPlace) {
			return clicore.Usagef("-ground-scene and -ground must be used together without -in-place")
		}
		gen := slices.Contains(clispatial.ClipGenerated, op) || slices.Contains(clispatial.ClipLocomotion, op)
		graph := op == clispatial.ClipGraph
		if graph && graphFile == "" {
			return clicore.Usagef("clip graph needs -graph, the animation graph to play")
		}
		if op == clispatial.ClipFace && expressions == "" && liveLink == "" {
			return clicore.Usagef("clip face needs -expressions or -livelink")
		}
		if liveLink == "" && len(captureSet) > 0 {
			return clicore.Usagef("clip face takes %s only with -livelink", strings.Join(captureSet, ", "))
		}
		if !(liveLinkFPS > 0) || liveLinkFPS > 1000 {
			return clicore.Usagef("-livelink-fps must be above 0 and at most 1000, got %v", liveLinkFPS)
		}
		quad := op == clispatial.ClipQuadruped
		if quad && !slices.Contains(animclipedit.QuadrupedGaits, lf.gait) {
			return clicore.Usagef("clip quadruped -gait must be %s, got %q", strings.Join(animclipedit.QuadrupedGaits, ", "), lf.gait)
		}
		if quad && lf.gait == animclipedit.QuadAuto && !travelSpeedSet {
			return clicore.Usagef("clip quadruped -gait auto picks the gait for -travel-speed, so it needs one")
		}
		creature := op == clispatial.ClipCreature
		creatureGait := ""
		if creature && clicore.FlagSet(fs, "gait") {
			if !slices.Contains(animclipedit.CreatureGaits, lf.gait) {
				return clicore.Usagef("clip creature -gait must be %s, got %q", strings.Join(animclipedit.CreatureGaits, ", "), lf.gait)
			}
			creatureGait = lf.gait
		}
		if !gen && !graph && !quad && !creature && op != clispatial.ClipFace && op != animbvh.EditTween && src == "" {
			return clicore.Usagef("clip %s needs -clip, the clip to edit", op)
		}
		if e.Match < 0 || math.IsNaN(e.Match) || math.IsInf(e.Match, 0) {
			return clicore.Usagef("-match must be finite and nonnegative")
		}
		if e.Anchor != "auto" && e.Anchor != "hips" && e.Anchor != "left" && e.Anchor != "right" {
			if op != animclipedit.EditJoin || e.Anchor != "velocity" {
				return clicore.Usagef("-anchor must be auto, hips, left, right or (join only) velocity")
			}
		}
		if op == animclipedit.EditJoin && e.Next == "" {
			return clicore.Usagef("clip join needs -next, the second clip")
		}
		isLayer := op == animcore.EditLayer
		isCurve := op == animbvh.EditCurve
		if isLayer {
			if nla.Overlay == "" {
				return clicore.Usagef("clip %s needs -overlay, the overlay clip", op)
			}
			if !slices.Contains(animcore.NLAModes, nla.Mode) {
				return clicore.Usagef("-mode must be %s, got %q", strings.Join(animcore.NLAModes, ", "), nla.Mode)
			}
			if nla.AddRef != animcore.NLAAddRefFirst && nla.AddRef != animcore.NLAAddRefRest {
				return clicore.Usagef("-add-ref must be first or rest, got %q", nla.AddRef)
			}
			if !addRefSet && nla.Mode == animcore.NLAModeCombine {
				nla.AddRef = animcore.NLAAddRefRest
			}
			if influence != "" {
				if len(envelopeSet) > 0 {
					return clicore.Usagef("-influence replaces %s", strings.Join(envelopeSet, ", "))
				}
				keys, err := animbvh.ParseNLAInfluence(influence)
				if err != nil {
					return clicore.Usagef("-influence: %v", err)
				}
				nla.Influence = keys
			}
			if nla.Weight < 0 || nla.Weight > 1 || math.IsNaN(nla.Weight) || math.IsInf(nla.Weight, 0) {
				return clicore.Usagef("-weight must be in 0..1, got %g", nla.Weight)
			}
			if nla.Offset < 0 || math.IsNaN(nla.Offset) || math.IsInf(nla.Offset, 0) {
				return clicore.Usagef("-offset must be finite and nonnegative, got %g", nla.Offset)
			}
			if nla.EaseIn < 0 || math.IsNaN(nla.EaseIn) || math.IsInf(nla.EaseIn, 0) {
				return clicore.Usagef("-ease-in must be finite and nonnegative, got %g", nla.EaseIn)
			}
			if nla.EaseOut < 0 || math.IsNaN(nla.EaseOut) || math.IsInf(nla.EaseOut, 0) {
				return clicore.Usagef("-ease-out must be finite and nonnegative, got %g", nla.EaseOut)
			}
			if nla.Repeat < 1 {
				return clicore.Usagef("-repeat must be at least 1, got %d", nla.Repeat)
			}
		}
		if isCurve {
			if fc.Step < 0 {
				return clicore.Usagef("-step must not be negative, got %d", fc.Step)
			}
			if fc.Noise < 0 || math.IsNaN(fc.Noise) || math.IsInf(fc.Noise, 0) {
				return clicore.Usagef("-noise must be finite and nonnegative, got %g", fc.Noise)
			}
			if fc.NoiseFreq <= 0 || math.IsNaN(fc.NoiseFreq) || math.IsInf(fc.NoiseFreq, 0) {
				return clicore.Usagef("-noise-freq must be positive and finite, got %g", fc.NoiseFreq)
			}
			if fc.Smooth < 0 {
				return clicore.Usagef("-smooth must not be negative, got %d", fc.Smooth)
			}
			if fc.SmoothWindow < 1 {
				return clicore.Usagef("-smooth-window must be at least 1, got %d", fc.SmoothWindow)
			}
			if fc.Simplify < 0 || math.IsNaN(fc.Simplify) || math.IsInf(fc.Simplify, 0) {
				return clicore.Usagef("-simplify must be finite and nonnegative, got %g", fc.Simplify)
			}
			if limitRot != "" {
				lim, err := animbvh.ParseRotLimits(limitRot)
				if err != nil {
					return clicore.Usagef("%v", err)
				}
				fc.LimitRot = &lim
			}
			fc.FixFlips = rmf.FixFlips
			if err := tf.ValidateCurve(&fc, cyclesStr); err != nil {
				return err
			}
			if fc.Step <= 1 && fc.Noise == 0 && fc.Smooth == 0 && fc.Simplify == 0 && fc.LimitRot == nil && !fc.FixFlips && fc.Cycles == "" && len(fc.Envelope) == 0 {
				return clicore.Usagef("clip curve needs at least one modifier (-step > 1, -noise, -smooth, -simplify, -limit-rot, -fix-flips, -cycles or -envelope)")
			}
		}
		if op == animbvh.EditTween {
			if err := tf.ValidateTween(); err != nil {
				return err
			}
		}
		if op == animconstraints.EditConstrain {
			if err := cf.Validate(); err != nil {
				return err
			}
		}
		if err := rmf.Validate(op); err != nil {
			return err
		}
		if math.IsNaN(e.Blend) || math.IsInf(e.Blend, 0) {
			return clicore.Usagef("-blend must be finite")
		}
		cycles = 1
		if op == animcore.GaitWalk || op == animcore.GaitRun || quad || creature || (slices.Contains(animbvh.MoveKinds, op) && op != animbvh.GaitTread) || slices.Contains(animbvh.HeldKinds, op) {
			if cyclesStr != "" {
				v, err := strconv.Atoi(cyclesStr)
				if err != nil || v < 1 || v > 100 {
					return clicore.Usagef("-cycles must be 1 to 100, got %q", cyclesStr)
				}
				cycles = v
			}
		}
		for _, v := range []struct {
			flag string
			val  float64
		}{{"stride", g.Stride}, {"cadence", g.Cadence}, {"step-height", g.StepHeight}, {"bounce", g.Bounce}, {"arm-swing", g.ArmSwing}, {"foot-roll", g.FootRoll}, {"sway", g.Sway}, {"height", g.Height}, {"distance", g.Distance}, {"blend", e.Blend}} {
			if v.val < 0 {
				return clicore.Usagef("-%s must not be negative, got %g", v.flag, v.val)
			}
		}
		if travelSpeedSet && (!(g.TravelSpeed > 0) || math.IsInf(g.TravelSpeed, 0) || g.Stride != 0 || math.IsNaN(g.Cadence) || math.IsInf(g.Cadence, 0)) {
			return clicore.Usagef("-travel-speed needs a positive finite speed, a finite cadence and no -stride")
		}
		if g.Duration <= 0 {
			return clicore.Usagef("-duration must be positive")
		}
		if g.FootRoll >= 80 {
			return clicore.Usagef("-foot-roll must be under 80 degrees, got %g", g.FootRoll)
		}
		if g.Intensity <= 0 || g.Intensity > 2 {
			return clicore.Usagef("-intensity must be above 0 and at most 2, got %g", g.Intensity)
		}
		if g.Side != "" && g.Side != "left" && g.Side != "right" {
			return clicore.Usagef("-side must be left or right, got %q", g.Side)
		}
		if !slices.Contains(animbvh.HitDirs, g.Dir) {
			return clicore.Usagef("-dir must be front, back, left or right, got %q", g.Dir)
		}
		if !slices.Contains(animbvh.SwimStrokes, g.Stroke) {
			return clicore.Usagef("-stroke must be freestyle or breaststroke, got %q", g.Stroke)
		}
		if !(g.Load >= 0 && g.Load <= 1) {
			return clicore.Usagef("-load must be 0 to 1, got %g", g.Load)
		}
		if !(g.WaterHeight >= 0) || math.IsInf(g.WaterHeight, 0) {
			return clicore.Usagef("-water-height must be finite and not negative, got %g", g.WaterHeight)
		}
		if g.Land != "one" && g.Land != "both" {
			return clicore.Usagef("-land must be one or both, got %q", g.Land)
		}
		if op == animcore.GaitJump && g.Land == "both" {
			side := false
			fs.Visit(func(f *flag.Flag) { side = side || f.Name == "side" })
			if side {
				return clicore.Usagef("clip jump takes -side only with -land one, whose leading foot it picks")
			}
		}
		if gen && op != animcore.GaitWalk && op != animcore.GaitRun && op != animcore.GaitIdle {
			// An action's length defaults from the rig, and idle_alt's to its own, not the idle's 4 s.
			set := false
			fs.Visit(func(f *flag.Flag) { set = set || f.Name == "duration" })
			if !set {
				g.Duration = 0
			}
		}
		if trim != "" {
			parts := strings.Split(trim, ",")
			var err error
			if len(parts) == 2 {
				if trimStart, err = strconv.ParseFloat(strings.TrimSpace(parts[0]), 64); err == nil {
					trimEnd, err = strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
				}
			}
			if len(parts) != 2 || err != nil || trimStart < 0 || trimEnd <= trimStart {
				return clicore.Usagef("-trim must be start,end seconds with 0 <= start < end, got %q", trim)
			}
		}
		if err := trf.Validate(fs, op, name); err != nil {
			return err
		}
		if trf.fromNavlink != "" {
			return trf.Run(a, fs, op, in, out, mapFile, fps, g, springs, springLoop, asJSON)
		}
		if slices.Contains(clispatial.ClipLocomotion, op) {
			return lf.Run(a, fs, op, in, out, name, mapFile, fps, g, mmf.from, mmf.to, springs, springLoop, asJSON)
		}
		doc := clispatial.ClipResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "clip"}, Op: op, Input: in}
		fail := func(err error) error {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}
		bm, d, err := clispatial.LoadBoneMap(mapFile)
		if d != nil {
			doc.Diagnostics = append(doc.Diagnostics, *d)
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		if err != nil {
			return fail(err)
		}
		glb, err := os.ReadFile(in)
		if err != nil {
			return fail(err)
		}
		model, err := gltf.Load(glb, nil)
		if err != nil {
			return fail(fmt.Errorf("load %s: %w", in, err))
		}
		if name == "" {
			switch {
			case quad && lf.gait != animclipedit.QuadAuto:
				name = lf.gait
			case gen || op == clispatial.ClipFace:
				name = op
			case op == animclipedit.EditJoin:
				name = clipLabel(model, src) + "_" + clipLabel(model, e.Next)
			case isLayer:
				name = clipLabel(model, src) + "_" + clipLabel(model, nla.Overlay)
			case graph && state != "":
				name = state
			case graph:
				name = op
			case op == animbvh.EditTween:
			default:
				name = clipLabel(model, src)
			}
		}
		var an scenecore4.GLBNodeAnimation
		var summary string
		switch {
		case op == clispatial.ClipFace:
			springs = animbvh.SpringsOff
			if liveLink != "" {
				data, err := os.ReadFile(liveLink)
				if err != nil {
					return fail(err)
				}
				take, err := animbvh.ParseLiveLinkCSV(data, liveLinkFPS)
				if err != nil {
					return fail(fmt.Errorf("%s: %w", liveLink, err))
				}
				sm, err := clispatial.ParseShapeMap(shapeMap)
				if err != nil {
					return fail(fmt.Errorf("-shape-map: %w", err))
				}
				var rep animbvh.LiveLinkReport
				an, rep, err = animbvh.LiveLinkClip(model, take, animbvh.LiveLinkOptions{FPS: fps, Start: trimStart, End: trimEnd, Smooth: fc.Smooth, SmoothWindow: fc.SmoothWindow, ShapeMap: sm, Map: bm})
				if err != nil {
					return fail(fmt.Errorf("%s: %w", liveLink, err))
				}
				doc.LiveLink = &rep
				summary = fmt.Sprintf("%.4g s, %d frames, %d shapes, %d bones", rep.Duration, rep.Keys, len(rep.Shapes), len(rep.Bones))
				if len(rep.Unmatched) > 0 {
					summary += fmt.Sprintf(", unmatched: %s", strings.Join(rep.Unmatched, " "))
				}
				if len(rep.MissingBones) > 0 {
					summary += fmt.Sprintf(", no joint for: %s", strings.Join(rep.MissingBones, " "))
				}
			}
		case graph:
			data, err := os.ReadFile(graphFile)
			if err != nil {
				return fail(err)
			}
			gr, gdoc, ds := animclipedit.CheckGraph(graphFile, data, in)
			if gr == nil {
				doc.Diagnostics = append(doc.Diagnostics, ds...)
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			var rep animclipedit.GraphReport
			an, rep, err = animclipedit.GraphClip(gdoc, gr, animclipedit.GraphOptions{State: state, Set: sets, Duration: g.Duration, FPS: fps})
			if err != nil {
				return fail(err)
			}
			rep.Graph = graphFile
			doc.Graph = &rep
			summary = fmt.Sprintf("%.4g s, %d frames", rep.Duration, rep.Frames)
			for _, layer := range slices.Sorted(maps.Keys(rep.States)) {
				summary += fmt.Sprintf(", %s: %s", layer, strings.Join(rep.States[layer], " > "))
			}
		case quad:
			var rep animclipedit.QuadrupedReport
			an, rep, err = animclipedit.Quadruped(model, animclipedit.QuadrupedOptions{Gait: lf.gait, Map: bm, FPS: fps, Cycles: cycles, Stride: g.Stride, TravelSpeed: g.TravelSpeed, StepHeight: g.StepHeight, Bounce: g.Bounce, InPlace: g.InPlace, Duration: g.Duration, Lead: g.Side})
			if err != nil {
				return fail(err)
			}
			doc.Quadruped = &rep
			if name == "" {
				name = rep.Gait
			}
			summary = fmt.Sprintf("%.4g s, %d frames, plant error %.2g m", rep.Duration, rep.Frames, rep.PlantError)
			if rep.Gait != animclipedit.QuadIdle {
				summary += fmt.Sprintf(", stride %.4g m, %.4g m/s, duty %.3g, %d footsteps", rep.Stride, rep.Speed, rep.Duty, len(rep.Events))
			}
		case creature:
			var rep animclipedit.CreatureReport
			an, rep, err = animclipedit.Creature(model, animclipedit.CreatureOptions{Gait: creatureGait, Map: bm, FPS: fps, Cycles: cycles, Stride: g.Stride, TravelSpeed: g.TravelSpeed, StepHeight: g.StepHeight, Bounce: g.Bounce, InPlace: g.InPlace, Duration: g.Duration})
			if err != nil {
				return fail(err)
			}
			doc.Creature = &rep
			if name == "" {
				name = rep.Gait
			}
			summary = fmt.Sprintf("%s %s, %.4g s, %d frames", rep.Body, rep.Gait, rep.Duration, rep.Frames)
			if rep.Stride > 0 {
				summary += fmt.Sprintf(", stride %.4g m, %.4g m/s", rep.Stride, rep.Speed)
			}
			if rep.Duty > 0 {
				summary += fmt.Sprintf(", duty %.3g, plant error %.2g m, %d footsteps", rep.Duty, rep.PlantError, len(rep.Events))
			}
			if rep.Gait == animclipedit.CreatureUndulate {
				summary += fmt.Sprintf(", tail swing %.3g m, slip %.2g m", rep.Amplitude, rep.Slip)
			}
			if rep.Frequency > 0 {
				summary += fmt.Sprintf(", %.3g wingbeats/s", rep.Frequency)
			}
		case gen:
			g.Kind, g.Map, g.FPS, g.Cycles = op, bm, fps, cycles
			if ground != "" {
				sc, ds, err := sceneclothedit1.Load(groundScene, scenecore2.LoadOptions{})
				doc.Diagnostics = append(doc.Diagnostics, ds...)
				if err != nil {
					return fail(err)
				}
				if diag.HasErrors(ds) {
					return a.Finish(asJSON, &doc, &doc.JSONResult)
				}
				mesh := sceneclothedit3.ObjectWorldMesh(sc, ground)
				surface := clispatial.NewAnimFrameMesh(mesh).Mesh()
				if surface.Empty() {
					return fail(fmt.Errorf("-ground %q must name a visible object with triangles", ground))
				}
				g.Ground = surface.HeightAt
				if platformAnim != "" {
					motion, ds, err := animimport.Load(platformAnim, sc, animimport.Options{FPS: fps})
					doc.Diagnostics = append(doc.Diagnostics, ds...)
					if err != nil {
						return fail(err)
					}
					if diag.HasErrors(ds) || motion == nil {
						return a.Finish(asJSON, &doc, &doc.JSONResult)
					}
					defer motion.Reset()
					motion.Reset()
					support, err := clispatial.NewPlatform(sc, mesh)
					if err != nil {
						return fail(err)
					}
					g.Platform = support.Sampler(sc, motion)
				}
			}
			var rep animcore.GaitReport
			an, rep, err = animbvh.Gait(model, g)
			if err != nil {
				return fail(err)
			}
			doc.Gait = &rep
			summary = fmt.Sprintf("%.4g s, %d frames, plant error %.2g m", rep.Duration, rep.Frames, rep.PlantError)
			for _, e := range rep.Events {
				summary += fmt.Sprintf(", %s at %.4g s", e.Name, e.Time)
			}
			if op == animcore.GaitJump {
				summary += fmt.Sprintf(", %.4g m high, %.4g m forward", rep.Height, rep.Distance)
			}
			if rep.ObstacleHeight > 0 {
				summary += clispatial.TraversalSummary(rep)
			}
			if rep.Stride > 0 && (slices.Contains(animbvh.MoveKinds, op) || slices.Contains(animbvh.HeldKinds, op)) {
				summary += fmt.Sprintf(", stride %.4g m", rep.Stride)
				if !rep.InPlace {
					summary += fmt.Sprintf(", %.4g m/s", rep.Speed)
				}
			}
			if rep.WaterHeight > 0 {
				summary += fmt.Sprintf(", water %.4g m", rep.WaterHeight)
			}
			if op == animcore.GaitWalk || op == animcore.GaitRun {
				summary += fmt.Sprintf(", stride %.4g m, %.4g steps/min", rep.Stride, rep.Cadence)
				if !rep.InPlace {
					summary += fmt.Sprintf(", %.4g m/s", rep.Speed)
				}
			}
		case isLayer:
			nla.Base, nla.Mask, nla.MaskChildren, nla.Map, nla.FPS = src, mask, maskChildren, bm, fps
			var rep animcore.NLAReport
			an, rep, err = animrootmotion.LayerClips(model, nla)
			if err != nil {
				return fail(err)
			}
			doc.NLA = &rep
			summary = fmt.Sprintf("%s %s onto %s (%s, weight %.3g), %.4g s, %d frames", op, rep.Overlay, rep.Base, rep.Mode, rep.Weight, rep.Duration, rep.Frames)
			if len(rep.Influence) > 0 {
				summary = fmt.Sprintf("%s %s onto %s (%s, influence curve of %d keys peaking at %.3g), %.4g s, %d frames", op, rep.Overlay, rep.Base, rep.Mode, len(rep.Influence), rep.Weight, rep.Duration, rep.Frames)
			}
			for _, ev := range rep.Events {
				summary += fmt.Sprintf(", %s at %.4g s", ev.Name, ev.Time)
			}
		case isCurve:
			fc.Clip, fc.Mask, fc.MaskChildren, fc.Map, fc.FPS = src, mask, maskChildren, bm, fps
			var rep animbvh.FCurveReport
			an, rep, err = animrootmotion.ApplyFCurve(model, fc)
			if err != nil {
				return fail(err)
			}
			doc.FCurve = &rep
			summary = fmt.Sprintf("curve of %s, %.4g s, %d frames, keys %d -> %d", rep.Source, rep.Duration, rep.Frames, rep.KeysBefore, rep.KeysAfter)
			for _, ev := range rep.Events {
				summary += fmt.Sprintf(", %s at %.4g s", ev.Name, ev.Time)
			}
		case op == animbvh.EditTween:
			an, name, summary, err = tf.Run(model, name, bm, fps, fpsSet, &doc)
			if err != nil {
				return fail(err)
			}
		case op == animconstraints.EditConstrain:
			an, summary, err = cf.Run(model, src, bm, fps, &doc)
			if err != nil {
				return fail(err)
			}
		case op == animrootmotion.EditSpeedCurve:
			an, summary, err = rmf.RunSpeedCurve(model, src, g.Duration, durationSet, fps, &doc)
			if err != nil {
				return fail(err)
			}
		default:
			e.Op, e.Clip, e.Map, e.FPS = op, src, bm, fps
			if op == clispatial.ClipSprings {
				e.Op = animclipedit.EditResample
			}
			var rep animclipedit.EditReport
			an, rep, err = animclipedit.EditClip(model, e)
			if err != nil {
				return fail(err)
			}
			rep.Op = op
			if op == animclipedit.EditJoin {
				src += " and " + e.Next
				if e.Match > 0 {
					src += fmt.Sprintf(" from %.6g s", rep.NextStart)
				}
			}
			doc.Edit = &rep
			summary = fmt.Sprintf("%s of %s, %.4g s, %d frames", op, src, rep.Duration, rep.Frames)
			for _, e := range rep.Events {
				summary += fmt.Sprintf(", %s at %.4g s", e.Name, e.Time)
			}
		}
		an.Name = name
		if springs != animbvh.SpringsOff {
			loop := springLoop == "yes"
			if springLoop == "auto" {
				switch op {
				case clispatial.ClipQuadruped, clispatial.ClipCreature, animcore.GaitWalk, animcore.GaitRun, animcore.GaitIdle, animcore.GaitIdleAlt, animbvh.GaitCrouch, animbvh.GaitStrafeL, animbvh.GaitStrafeR, animbvh.GaitClimb, animbvh.GaitStun, animbvh.GaitSit, animbvh.GaitTalk, animbvh.GaitSleep, animbvh.GaitPatrolLook, animbvh.GaitShimmy, animbvh.GaitSwim, animbvh.GaitTread, animbvh.GaitCrawl, animbvh.GaitProne, animbvh.GaitCarry, animbvh.GaitPush, animbvh.GaitPull, animclipedit.EditLoop:
					loop = g.Ground == nil
				case animcore.GaitAttack, animcore.GaitAttack1, animcore.GaitAttack2, animcore.GaitJump, animcore.GaitHit, animbvh.GaitStagger, animbvh.GaitKnockdown, animbvh.GaitGetup, animcore.GaitCast, animbvh.GaitDodge, animbvh.GaitBlock, animbvh.GaitDeath, animbvh.GaitInteract, animbvh.GaitWave, animbvh.GaitCheer, animbvh.GaitGuardSalute, animbvh.GaitPickupGround, animbvh.GaitVault, animbvh.GaitMantle, animbvh.GaitLedgeHang:
				default:
					loop = animbvh.ClipLoops(model, an)
				}
			}
			var rep *animbvh.SpringReport
			var ds []diag.Diagnostic
			an, rep, ds, err = clispatial.BakeClipSprings(model, an, loop, bm, springs, in, op == clispatial.ClipSprings)
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			if err != nil {
				return fail(err)
			}
			doc.Springs = rep
			switch {
			case rep == nil && op == clispatial.ClipSprings:
				return fail(fmt.Errorf("clip springs: %s has no VRMC_springBone setup; rig it with kiln rig -chains hair,skirt", in))
			case rep != nil && springs == animbvh.SpringsLive:
				summary += fmt.Sprintf(", %d spring chains left live", rep.Chains)
			case rep != nil:
				summary += fmt.Sprintf(", %d spring chains baked (swing %.3g deg", rep.Chains, rep.Swing)
				if rep.Loop {
					summary += fmt.Sprintf(", loop seam %.2g deg", rep.Seam)
				}
				summary += ")"
			}
		}
		if expressions != "" {
			data, err := os.ReadFile(expressions)
			if err != nil {
				return fail(err)
			}
			count, err := animcore.BakeExpressions(model, &an, data, fps)
			if err != nil {
				return fail(fmt.Errorf("%s: %w", expressions, err))
			}
			if op == clispatial.ClipFace && liveLink == "" {
				summary = fmt.Sprintf("%.4g s, %d frames", an.Times[len(an.Times)-1], len(an.Times))
			}
			summary += fmt.Sprintf(", %d expression tracks", count)
			doc.Expressions = count
		}
		if doc.Graph != nil {
			doc.Graph.RestoreCurves(&an, model, doc.Springs != nil, expressions != "")
		}
		outBytes, replaced, err := scenecore6.AppendGLBAnimations(glb, []scenecore4.GLBNodeAnimation{an})
		if err != nil {
			return fail(err)
		}
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return fail(err)
		}
		doc.Output, doc.Clip, doc.Replaced = out, name, replaced
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s: %s)\n", out, name, summary)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// clipLabel is what a clip made from the one selector picks in doc is named after: its name, or anim_<index> for an unnamed one.
func clipLabel(doc *gltf.Document, selector string) string {
	if ai := animcore.FindClipIndex(doc, selector); ai >= 0 {
		return animslice.ClipOrIndexName(doc.Animations[ai].Name, ai)
	}
	return selector
}
