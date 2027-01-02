package cliassemble2

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/autorig"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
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
	Args:    "quadruped|creature|walk|run|idle|idle_alt|guard|attack|attack1|attack2|jump|hit|stagger|knockdown|getup|stun|cast|crouch|dodge|block|strafe_l|strafe_r|death|interact|climb|stand|sit|wave|cheer|talk|sleep|patrol_look|guard_salute|pickup_ground|vault|mantle|ledge_hang|shimmy|swim|tread|crawl|prone|carry|push|pull|turn|start|stop|pivot|layer|tween|constrain|speedcurve|database|search|events|import-settings|blend2d|aimoffset|springs|graph|face|depenetrate|physics <model.glb>, or pair handshake|high_five|hug|takedown|throw|lift -rig-a <a.glb>",
	Summary: "Make walk, run, idle, attack and other clips for a humanoid, quadruped or creature rig, or layer, retime and otherwise edit clips: bake facial expressions or an Apple ARKit face capture recorded with Live Link Face, generate a quadruped rig's walk, trot, canter, transverse or rotary gallop with planted paws and a footstep event per paw, or its idle, a serpent's undulation, a hexapod's tripod or a spider's tetrapod or wave gait with planted feet, a bird's flap, glide or hop, the take-off and landing of one with feathered wings that fold, or their idles, generate a humanoid rig's walk or run with footstep events, its idle, idle_alt, crouch, stand, sit, talk, sleep or patrol_look with planted feet, its attacks, jump, hit reactions (a hit, stagger, knockdown, getup and stun, from the front, back, left or right), cast, dodge, block, strafe_l, strafe_r, death, interact, climb, wave, cheer, guard_salute or pickup_ground with gameplay clip events, its vault, mantle, ledge_hang or shimmy over an obstacle of a given height and depth with root motion, hands IK-planted on the top edge and hand and foot contact events, one clip per height from kiln navlink's links, its swim (freestyle or breaststroke) and tread at a water height, crawl on hands and knees and prone army crawl with the hands, forearms and knees planted, and carry, push and pull walks holding a box or an object's face, with root motion, its locomotion transitions (turns in place, starts and stops between standing and a walk or run, and plant-and-turn pivots) with footsteps, wrists, eyes, jaw and blink keyed along on a full VRM skeleton, layer clips or mix two with NLA replace/additive blending and bone masks, build pose-to-pose keyframe clips with Blender easing curves, evaluate and bake Blender-style bone constraints (copy, limit, track, stretch to, child of, transformation, follow path, clamp to, pivot, shrinkwrap, floor and two-bone IK), remap timing with non-uniform speed curves and hitstop holds (for one constant speed or a set length use kiln animspeed), build a Motion Matching pose/trajectory feature database or search lowest-cost transition frames between clips, inspect or edit clip gameplay events and auto-detect footsteps, write each clip's loop and root motion and a humanoid's avatar into Unity, Unreal, Godot or NSGo Game import settings, synthesize 2D locomotion blend-space clips from 2-4 weighted input clips, solve an aim offset's grid of yaw and pitch additive poses with its engine blend space, bake its hair and skirt springs into a clip, move forearms, hands and shins that pass into the body back out of it with two-bone IK, correct a clip toward physics (ballistic flights, held angular momentum, balance over the support polygon and planted contacts) against a mass model fitted to the skin, play an NSGo Game animation graph with its machine events and morph weights, or generate a paired animation of two characters, a handshake, high five, hug, takedown, throw or lift, as two clips of the same length with their hands held on each other by IK, the shared events on the same frames and the sync offset that aligns B to A, as a named glTF animation a cutscene's gltfClip plays, with the hair and skirt chains' swing simulated into it",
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
		mask, cyclesStr                   string
		maskChildren                      bool
		sets                              clicore.GraphSettings
		fps, cycles, smooth, smoothWindow int
		g                                 animcore.GaitOptions
		blend                             float64
		nla                               animcore.NLAOptions
		influence                         string
		overlayEvents                     bool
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
		sheet                             string
		hold                              clispatial.HeldModels
		rigAs                             string
		asJSON                            bool
	)
	fs.StringVar(&expressions, "expressions", "", "bake morph.<name> tracks from an animation YAML `file` over the output, or with clip face alone or over -clip")
	fs.StringVar(&liveLink, "livelink", "", "face: an Apple ARKit face capture `file` (.csv) as Unreal's Live Link Face app records it, keying each blend shape column onto the morph target of that name and the head and eye yaw, pitch and roll (radians) onto the Head, LeftEye and RightEye joints")
	fs.Float64Var(&liveLinkFPS, "livelink-fps", animbvh.DefaultLiveLinkFPS, "face: the `rate` the -livelink recording was made at, which its timecodes' frame field counts")
	fs.StringVar(&shapeMap, "shape-map", "", "face: morph targets the -livelink columns drive where the mesh does not use ARKit's names, `column=target,...` or a YAML or JSON file mapping columns to targets")
	fs.StringVar(&out, "o", "", "output `file` (.glb): the rig with the clip added, which may be the input (default <input stem>.clips.glb); database writes a .json, and events -engine the engine's .yaml, .json or .tres")
	fs.StringVar(&name, "name", "", "`name` of the written clip, replacing one of that name (default the operation's name for a generated clip, the -state or graph for graph, else the edited clip's)")
	fs.StringVar(&src, "clip", "", "layer, constrain, speedcurve, springs: the rig's clip `name` to edit, or its 0-based index, springs without it taking every clip and giving long hair without joints its chains first; face: the clip to bake -expressions over instead of a clip of its own")
	fs.StringVar(&nla.Overlay, "overlay", "", "layer: overlay clip `name` or 0-based index layered onto -clip")
	fs.StringVar(&nla.Mode, "mode", animcore.NLAModeReplace, "layer: Blender NLA blend `mode`, replace, add, combine (location adds, scale multiplies, rotation post-multiplies: additive layers), subtract or multiply")
	fs.StringVar(&nla.AddRef, "add-ref", animcore.NLAAddRefFirst, "layer (-mode add, subtract, combine): reference pose the overlay is measured against, `first` (overlay frame 0) or rest (rig rest pose); combine defaults to rest. With -mode add, delta takes an overlay that is a delta already, as kiln animadd extracts one, whose scales are factors")
	fs.StringVar(&mask, "mask", "", "layer: bone mask preset (upper_body, lower_body, arms, head, spine, all) or comma-separated bone `names`, or globs of node names (*Arm*), which take the nodes they match without their descendants")
	fs.BoolVar(&maskChildren, "mask-children", true, "layer: expand explicit bones in -mask to their hierarchy descendants")
	fs.Float64Var(&nla.Offset, "offset", 0, "layer: overlay start time in `seconds`")
	fs.Float64Var(&nla.Weight, "weight", 1, "layer: layer influence in `0..1`, 0.5 with -mode replace mixing the two clips evenly; -mode add takes up to 2, which exaggerates the overlay")
	fs.Float64Var(&nla.EaseIn, "ease-in", 0, "layer: overlay ease-in duration in `seconds`")
	fs.Float64Var(&nla.EaseOut, "ease-out", 0, "layer: overlay ease-out duration in `seconds`")
	fs.IntVar(&nla.Repeat, "repeat", 1, "layer: number of consecutive overlay `repeats`; 0 loops the overlay until the -clip one ends")
	fs.BoolVar(&nla.Hold, "hold", false, "layer: keep the last pose of an overlay shorter than -clip in force until the clip ends, instead of handing back to it")
	fs.BoolVar(&overlayEvents, "overlay-events", true, "layer: add the overlay's clip events to those of -clip")
	fs.StringVar(&influence, "influence", "", "layer: animated layer influence, `time:value,...` keys (or ;-separated) in output seconds and 0..1, linear between keys and held outside them, in place of -weight, -ease-in and -ease-out")
	fs.IntVar(&smooth, "smooth", 0, "face: Gaussian smoothing `iterations` over every resampled -livelink column")
	fs.IntVar(&smoothWindow, "smooth-window", 5, "face: Gaussian smoothing kernel width in `frames`")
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
	fs.StringVar(&mapFile, "map", "auto", "bone map: auto, or a boneMap YAML `file` mapping humanoid roles to the rig's bones (quadruped: NSGo Game's quadruped roles and Tail chain, with profile: quadruped; creature: the bird, serpent, hexapod or spider profile kiln rig -map-out writes)")
	fs.IntVar(&fps, "fps", 30, "keyframes `N` per second; a cycle or idle is rounded to whole frames of it so it loops on a frame; quadruped: a multiple of 30 that gives a small animal's quick swings 8 keys when unset")
	fs.StringVar(&cyclesStr, "cycles", "", "walk, run, carry, push, pull: `N` cycles of two steps (default 1); swim, crawl, prone: N stroke or crawl cycles (default 1); quadruped: N gait cycles, one footfall of each paw (default 1); creature: N wavelengths, steps of every leg, wingbeats or hops (default 1)")
	fs.StringVar(&platformAnim, "platform-anim", "", "walk, run: timeline cutscene `file` carrying the rig with the rigid motion of -ground")
	fs.BoolVar(&g.Stairs, "stairs", false, "walk, run: fit footfalls to level treads and clear risers on -ground")
	fs.StringVar(&groundScene, "ground-scene", "", "walk, run: rest terrain scene `file` in rig coordinates, with -ground")
	fs.StringVar(&ground, "ground", "", "walk, run: visible support mesh `id` in -ground-scene, incompatible with -in-place; physics: the ground's height in metres, which no foot or hand passes below (default where the feet stand at rest)")
	fs.Float64Var(&g.TravelSpeed, "travel-speed", 0, "walk, run, carry, push, pull, start, stop, pivot: target ground speed in `m/s` before in-place removal, instead of -stride; optionally set -cadence; swim, crawl, prone: the speed, setting the cycle's length for the default stride; quadruped: the speed, which -gait auto picks the gait for; creature: the speed (default from the body length, leg reach or wingspan)")
	fs.Float64Var(&g.Stride, "stride", 0, "walk, run, carry, push, pull, start, stop, pivot: `metres` one foot travels per cycle (default 1.4 leg lengths walking, 2.9 running, shorter where a robe closed below the knees would not let the legs so far apart; carry, push and pull shorter, and shorter again under -load); swim, crawl, prone: metres the body travels per cycle (default 1.8 leg lengths swimming freestyle, 1.2 breaststroke, 0.42 crawling, 0.3 prone); quadruped: metres the body travels per cycle (default 2.3 leg lengths times the gait's Froude number to the power 0.3); creature: metres per cycle, a serpent's wavelength (default 0.6 body lengths)")
	fs.Float64Var(&g.Cadence, "cadence", 0, "walk, run, carry, push, pull, start, stop, pivot: `steps` per minute (default 110 walking, at most 120, and 165 running for 0.9 m legs, scaling with the square root of leg length)")
	fs.Float64Var(&g.StepHeight, "step-height", 0, "walk, run, carry, push, pull, start, stop, pivot: `metres` a swinging foot lifts (default what the leg's own swing gives: a low toe walking, the heel up behind the body running); quadruped: metres a paw lifts (default 0.1 leg lengths walking to 0.2 galloping); creature: metres a hexapod's or spider's foot lifts (default 0.25 leg reaches) or a bird's hop rises (default 0.3 leg lengths)")
	fs.Float64Var(&g.Bounce, "bounce", 0, "walk, run, start, stop, pivot: `metres` the hips rise and fall either side of their mean (default what the stride asks for, the leg nearly straight over a walking foot and pushing off straight into the flight of a run); quadruped: the body's (default 0.012 leg lengths walking to 0.055 galloping); creature: the body's, a hop's crouch")
	fs.Float64Var(&g.ArmSwing, "arm-swing", 0, "walk, run, start, stop, pivot: `degrees` the arms swing either side of hanging (default 20 walking, 42 running)")
	fs.Float64Var(&g.FootRoll, "foot-roll", 0, "walk, run, start, stop, pivot: `degrees` the heel rises as the foot peels off its toe, after striking with its heel and rolling flat (default 45 walking, running as far as the leg needs to push off straight, at most 60; the heel strike is a third of it walking, and slight running)")
	fs.BoolVar(&g.FlatFeet, "flat-feet", false, "walk, run, start, stop, pivot: keep each foot flat for its whole contact instead of rolling it heel to toe")
	fs.BoolVar(&g.InPlace, "in-place", false, "walk, run, strafe_l, strafe_r, swim, crawl, prone, carry, push, pull, quadruped, creature: keep the hips over the origin, the planted feet sliding back, for sprites and engines that move the character themselves; jump, dodge, stagger, knockdown: stay at the origin")
	fs.Float64Var(&g.Duration, "duration", 4, "idle, quadruped and creature -gait idle: `seconds`, holding two breaths and one weight shift; creature -gait glide: seconds; idle_alt, stun, crouch, stand, sit, talk, sleep, patrol_look, tread: loop seconds; guard: seconds of one breath and a sway; attack, attack1, attack2, hit, stagger, knockdown, getup, cast, dodge, block, strafe_l, strafe_r, death, interact, climb, wave, cheer, guard_salute, pickup_ground, vault, mantle, ledge_hang, shimmy: seconds (scaled with the square root of leg length); jump: seconds in all, the ground phases stretched around the flight; graph, blend2d: seconds it plays; pair: seconds the pair lasts (default the move's own); speedcurve: seconds the clip lasts afterwards (default its own length)")
	fs.Float64Var(&g.Intensity, "intensity", 1, "attack, attack1, attack2, guard, jump, hit, stagger, stun, cast, crouch, dodge, block, strafe_l, strafe_r, death, interact, climb, stand, sit, wave, cheer, talk, sleep, patrol_look, guard_salute, pickup_ground: `factor` scaling how far the body moves from standing")
	fs.StringVar(&g.Side, "side", "", "guard, attack, attack1, attack2: the hand that strikes, `left` or right (default the one that holds a weapon, else right, and left for attack2); dodge, block, interact, pickup_ground: left or right (default right); stand: the leg the weight is on (default right); wave, guard_salute: left or right (default the hand that holds nothing, else right); shimmy: the way it moves along the ledge (default right); quadruped: the leading side of a canter or gallop, whose fore paw lands last (default right); jump -land one: the foot that lands first (default right)")
	fs.StringVar(&g.Weapon, "weapon", "auto", "guard, attack, attack1, attack2: the `kind` of weapon the hand strikes with, "+strings.Join(animbvh.StrikeWeapons, ", ")+": auto measures the model hung from or skinned to the hand, and an empty hand swings as if it held a one-handed sword, for a weapon the game attaches; two-hand and spear put the other hand on the grip")
	fs.StringVar(&g.Style, "style", "", "attack, attack1, attack2: how it `strikes`, "+strings.Join(animbvh.StrikeStyles, ", ")+": a diagonal cut down from the weapon's shoulder, a level cut, one back from the other side, a chop from overhead, a lunge with the point (a straight punch unarmed) or three strikes in a row (default slash for attack, thrust with a spear or unarmed, horizontal for attack1 and overhead for attack2)")
	fs.StringVar(&sheet, "sheet", "", "a generated clip, and tween, layer, graph and constrain: also write its moments to this .png `file`, each a labelled tile seen from the side, the front and three quarters: an attack's guard, wind-up, cut, hit, follow-through and recovery, else eight spread over the clip")
	fs.Var(&hold, "equip", "a generated clip: first put this `model.glb` in the right hand, or model.glb:bone in another, as kiln socket -attach does: the clips carry it by its handle, off the body and the ground, and the fingers close round it; repeatable, and left out when the hand already holds it")
	fs.StringVar(&rigAs, "rig", "auto", "a generated clip: the skeleton a model without one gets first, as kiln rig -template does it: `auto`, by the clips asked for (a humanoid's fingers too, with -equip), "+strings.Join(autorig.Templates, ", ")+", or none to refuse such a model")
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
	fs.Float64Var(&blend, "blend", 0, "depenetrate: whole `frames` to ease each correction in and out over (default 3); physics: whole frames each correction eases in and out over (default 6)")
	fs.Float64Var(&penMargin, "margin", animconstraints.DefaultPenetrationMargin, "depenetrate: clearance in `metres` each forearm, hand and shin keeps from the capsules fitted around the body's rest skin")
	fs.StringVar(&springs, "springs", animbvh.SpringsBake, "the springs of the rig's VRMC_springBone setup, which kiln rig -chains writes for its hair and skirt chains: `bake` simulates their swing over the clip and keys it in, the skirt clear of the legs and hips, and the hair, as strands that keep their length and stream with the wind of a run, clear of the head, neck, trunk and arms; live keys only the skirt helpers' following of the thighs and leaves the chains to an engine's springs; off leaves them as the clip keys them; for bones without that setup use kiln spring")
	fs.StringVar(&springLoop, "spring-loop", "auto", "-springs bake: `auto`, yes or no: whether the clip is a cycle, whose springs are played over until they swing the same way each time so it still loops; auto takes walk, run, idle, idle_alt, guard, stun, crouch, strafe_l, strafe_r, climb, stand, sit, talk, sleep, patrol_look, swim, tread, crawl, prone, carry, push and pull as cycles, the one-shot actions not, and other clips by whether their last pose is their first")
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
			return clicore.Usagef("clip takes a clip or an operation, such as walk or idle,walk,run,attack, and a rig .glb, got %q; kiln clip -h lists them", args)
		}
		op, in := args[0], args[1]
		if msg, ok := clispatial.ClipRemoved[op]; ok {
			return clicore.Usagef("%s", msg)
		}
		allowed, ok := clispatial.ClipFlags[op]
		if !ok {
			if len(args) > 1 && slices.Contains(ops, args[1]) {
				return clicore.Usagef("the operation comes before the model: kiln clip %s %s", args[1], op)
			}
			if args[1] == op || !strings.EqualFold(filepath.Ext(args[1]), ".glb") && strings.EqualFold(filepath.Ext(op), ".glb") {
				return clispatial.UnknownClip(args[1])
			}
		}
		if list, err := planClipList(fs, op, in, lf.gait, hold, rigAs); err != nil {
			return err
		} else if list != nil {
			return list.run(a, fs, op, in, out, sheet, asJSON)
		}
		var wrong []string
		var travelSpeedSet, durationSet, fpsSet, addRefSet bool
		var envelopeSet, captureSet []string
		fs.Visit(func(f *flag.Flag) {
			if op == clispatial.ClipFace && f.Name != "livelink" && f.Name != "clip" && slices.Contains(clispatial.ClipFlags[clispatial.ClipFace], f.Name) {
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
			return runDepenetrate(a, fs, in, out, mapFile, mmf.clips, penMargin, blend, fps, asJSON)
		}
		if op == clispatial.ClipPhysics {
			return pf.run(a, fs, in, out, mapFile, mmf.clips, ground, blend, fps, asJSON)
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
		if op == clispatial.ClipSprings && src == "" {
			return runAllSprings(a, in, out, name, mapFile, sheet, fps, springs, springLoop, asJSON)
		}
		if sheet != "" && !strings.EqualFold(filepath.Ext(sheet), ".png") {
			return clicore.Usagef("-sheet %q must end with .png", sheet)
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
		if op == clispatial.ClipFace && src != "" && liveLink != "" {
			return clicore.Usagef("clip face bakes -expressions over -clip; to put a -livelink take over a clip, write it first and run kiln clip layer -mode add -add-ref rest")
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
		// once says the clip is an action, which does not repeat.
		once := creatureGait == animclipedit.CreatureTakeOff || creatureGait == animclipedit.CreatureLand
		if !gen && !graph && !quad && !creature && op != clispatial.ClipFace && op != animbvh.EditTween && src == "" {
			return clicore.Usagef("clip %s needs -clip, the clip to edit", op)
		}
		isLayer := op == animcore.EditLayer
		if isLayer {
			if nla.Overlay == "" {
				return clicore.Usagef("clip %s needs -overlay, the overlay clip", op)
			}
			if !slices.Contains(animcore.NLAModes, nla.Mode) {
				return clicore.Usagef("-mode must be %s, got %q", strings.Join(animcore.NLAModes, ", "), nla.Mode)
			}
			if nla.AddRef != animcore.NLAAddRefFirst && nla.AddRef != animcore.NLAAddRefRest && nla.AddRef != animcore.NLAAddRefDelta {
				return clicore.Usagef("-add-ref must be first, rest or delta, got %q", nla.AddRef)
			}
			if nla.AddRef == animcore.NLAAddRefDelta && nla.Mode != animcore.NLAModeAdd {
				return clicore.Usagef("-add-ref delta adds the overlay as it is, so it takes -mode add, got %q", nla.Mode)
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
			maxWeight := 1.0
			if nla.Mode == animcore.NLAModeAdd {
				maxWeight = animcore.NLAMaxWeight
			}
			if nla.Weight < 0 || nla.Weight > maxWeight || math.IsNaN(nla.Weight) || math.IsInf(nla.Weight, 0) {
				return clicore.Usagef("-weight must be in 0..%g for -mode %s, got %g", maxWeight, nla.Mode, nla.Weight)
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
			if nla.Repeat < 0 {
				return clicore.Usagef("-repeat must be at least 1, or 0 to loop the overlay until the clip ends, got %d", nla.Repeat)
			}
			nla.Loop = nla.Repeat == 0
			if nla.Hold && (nla.Loop || nla.EaseOut > 0) {
				return clicore.Usagef("-hold keeps the overlay's last pose, so it takes neither -repeat 0 nor -ease-out")
			}
			nla.BaseEventsOnly = !overlayEvents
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
		if math.IsNaN(blend) || math.IsInf(blend, 0) {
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
		}{{"stride", g.Stride}, {"cadence", g.Cadence}, {"step-height", g.StepHeight}, {"bounce", g.Bounce}, {"arm-swing", g.ArmSwing}, {"foot-roll", g.FootRoll}, {"sway", g.Sway}, {"height", g.Height}, {"distance", g.Distance}, {"blend", blend}} {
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
		if !slices.Contains(animbvh.StrikeWeapons, g.Weapon) {
			return clicore.Usagef("-weapon must be %s, got %q", strings.Join(animbvh.StrikeWeapons, ", "), g.Weapon)
		}
		if g.Style != "" && !slices.Contains(animbvh.StrikeStyles, g.Style) {
			return clicore.Usagef("-style must be %s, got %q", strings.Join(animbvh.StrikeStyles, ", "), g.Style)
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
		model, err := modelfile.Load(glb, nil)
		if err != nil {
			return fail(fmt.Errorf("load %s: %w", in, err))
		}
		if name == "" {
			switch {
			case quad && lf.gait != animclipedit.QuadAuto:
				name = lf.gait
			case gen || op == clispatial.ClipFace && src == "":
				name = op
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
				an, rep, err = animbvh.LiveLinkClip(model, take, animbvh.LiveLinkOptions{FPS: fps, Start: trimStart, End: trimEnd, Smooth: smooth, SmoothWindow: smoothWindow, ShapeMap: sm, Map: bm})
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
			} else if src != "" {
				var rep animclipedit.EditReport
				if an, rep, err = animclipedit.EditClip(model, animclipedit.EditOptions{Op: animclipedit.EditResample, Clip: src, Map: bm, FPS: fps}); err != nil {
					return fail(err)
				}
				rep.Op = op
				doc.Edit = &rep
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
			// 0 keys a small animal's quick gait finer.
			rate := 0
			if fpsSet {
				rate = fps
			}
			var rep animclipedit.QuadrupedReport
			an, rep, err = animclipedit.Quadruped(model, animclipedit.QuadrupedOptions{Gait: lf.gait, Map: bm, FPS: rate, Cycles: cycles, Stride: g.Stride, TravelSpeed: g.TravelSpeed, StepHeight: g.StepHeight, Bounce: g.Bounce, InPlace: g.InPlace, Duration: g.Duration, Lead: g.Side})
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
			if creatureGait == animclipedit.CreatureSway && !durationSet {
				g.Duration = 0
			}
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
			if rep.Limbs > 0 {
				summary += fmt.Sprintf(", %d limbs", rep.Limbs)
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
				summary += fmt.Sprintf(", hips %.3g m low", rep.HipDrop)
			}
			if op == animcore.GaitRun {
				summary += fmt.Sprintf(", knee %.0f deg at push-off", rep.PushKnee)
				if rep.PushKnee < clispatial.RunPushKnee {
					doc.Diagnostics = append(doc.Diagnostics, clispatial.BentRunDiag(in, rep.PushKnee))
				}
			}
			for _, c := range rep.Carry {
				summary += clispatial.CarrySummary(c)
				if d, ok := clispatial.CarryClipsDiag(in, op, c); ok {
					doc.Diagnostics = append(doc.Diagnostics, d)
				}
			}
			if rep.Strike != nil {
				summary += clispatial.StrikeSummary(rep.Strike)
				if d, ok := clispatial.WeaponClipsDiag(in, rep.Strike); ok {
					doc.Diagnostics = append(doc.Diagnostics, d)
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
			var rep animclipedit.EditReport
			an, rep, err = animclipedit.EditClip(model, animclipedit.EditOptions{Op: animclipedit.EditResample, Clip: src, Map: bm, FPS: fps})
			if err != nil {
				return fail(err)
			}
			rep.Op = op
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
				var known bool
				if loop, known = clispatial.ClipLoop(op); once {
					loop = false
				} else if !known {
					loop = animbvh.ClipLoops(model, an)
				} else if g.Ground != nil {
					loop = false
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
				return fail(fmt.Errorf("clip springs: %s has no VRMC_springBone setup; rig it with kiln rig -chains hair,skirt, or leave -clip out to give its long hair chains and bake every clip", in))
			case rep != nil:
				summary += ", " + clispatial.SpringsLine(rep, springs == animbvh.SpringsLive)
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
		if loop, known := clispatial.ClipLoop(op); known {
			loop = loop && g.Ground == nil && !once
			an.Loop, doc.Loop = &loop, &loop
		}
		outBytes, replaced, err := scenecore6.AppendGLBAnimations(glb, []scenecore4.GLBNodeAnimation{an})
		if err != nil {
			return fail(err)
		}
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return fail(err)
		}
		if sheet != "" {
			seconds := float64(an.Times[len(an.Times)-1])
			if err := clipSheet(out, name, sheet, clispatial.ClipSheetMoments(doc.Gait, seconds, animbvh.ClipLoops(model, an)), doc.Gait); err != nil {
				return fail(err)
			}
			doc.Sheet = sheet
			summary += ", sheet " + sheet
		}
		doc.Output, doc.Clip, doc.Replaced = out, name, replaced
		if a.ClipLine != nil {
			*a.ClipLine = name + ": " + summary
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s: %s)\n", out, name, summary)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// runAllSprings is clip springs without -clip: every clip of the rig gets its springs, and long loose hair without joints gets those first.
func runAllSprings(a *App, in, out, name, mapFile, sheet string, fps int, springs, springLoop string, asJSON bool) error {
	if name != "" || sheet != "" {
		return clicore.Usagef("clip springs takes -name and -sheet with the one clip -clip names; without -clip it bakes every clip under its own name")
	}
	doc := clispatial.ClipResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "clip"}, Op: clispatial.ClipSprings, Input: in}
	bm, d, err := clispatial.LoadBoneMap(mapFile)
	if d != nil {
		doc.Diagnostics = append(doc.Diagnostics, *d)
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
	var glb []byte
	if err == nil {
		glb, err = os.ReadFile(in)
	}
	if err == nil {
		glb, err = clispatial.BakeAllSprings(glb, in, bm, fps, springs, springLoop, &doc)
	}
	if err == nil {
		err = mediaexr.WriteFile(out, glb)
	}
	if err != nil {
		return a.Fail(asJSON, &doc, &doc.JSONResult, err)
	}
	doc.Output = out
	if !asJSON {
		head := fmt.Sprintf("%s: %d clips", out, len(doc.Clips))
		if len(doc.Clips) == 1 {
			head = out + ": 1 clip"
		}
		if h := doc.Hair; h != nil {
			head += fmt.Sprintf(", %d new hair chains moving %d vertices", len(h.Chains), h.Vertices)
		}
		fmt.Fprintln(a.Stdout, head)
		for _, c := range doc.Clips {
			fmt.Fprintln(a.Stdout, "  "+c.Clip+": "+clispatial.SpringsLine(c.Springs, springs == animbvh.SpringsLive))
		}
	}
	return a.Finish(asJSON, &doc, &doc.JSONResult)
}

// clipSheet writes the sheet of the clip name of the model at path to file, a right-handed strike seen from the right.
func clipSheet(path, name, file string, moments []animcore.StrikeMoment, rep *animcore.GaitReport) error {
	sc, _, _, err := LoadModelScene(path, "", 1, clicore.ModelVars{})
	if err != nil {
		return err
	}
	if sc == nil {
		return fmt.Errorf("clip: -sheet: %s cannot be rendered", path)
	}
	_, clip, _, err := LoadModelClip(path, sc, name, animimport.Options{FPS: animcore.DefaultFPS, Aspect: 1})
	if err != nil {
		return err
	}
	if clip == nil {
		return fmt.Errorf("clip: -sheet: clip %q of %s cannot be played", name, path)
	}
	img, err := clispatial.ClipSheet(sc, clip, moments, rep != nil && rep.Side == "left")
	if err != nil {
		return err
	}
	return climesh.WritePNGFile(file, img)
}

// clipLabel is what a clip made from the one selector picks in doc is named after: its name, or anim_<index> for an unnamed one.
func clipLabel(doc *gltf.Document, selector string) string {
	if ai := animcore.FindClipIndex(doc, selector); ai >= 0 {
		return animslice.ClipOrIndexName(doc.Animations[ai].Name, ai)
	}
	return selector
}

// RigModel gives the model at in the skeleton kiln rig -template template fits, with finger bones when fingers is set, and writes it to out. The package of kiln rig, which builds on this one, sets it.
var RigModel func(a *App, in, out, template string, fingers bool) ([]diag.Diagnostic, error)

// clipList is a run of kiln clip that makes several clips, or first rigs the model or puts something in its hands.
type clipList struct {
	steps    []clispatial.ClipStep
	template string
	hold     clispatial.HeldModels
}

// planClipList returns the steps of a call whose operation is a list of clips, a gait's name or a humanoid's clip on another rig, or that needs a skeleton or a weapon first, and nil for one plain operation.
func planClipList(fs *flag.FlagSet, op, in, gait string, hold clispatial.HeldModels, rigAs string) (*clipList, error) {
	names := clispatial.ClipNames(op)
	gaits := clispatial.ClipNames(gait)
	byGait := op == clispatial.ClipQuadruped || op == clispatial.ClipCreature
	if byGait {
		names = nil
		if clicore.FlagSet(fs, "gait") {
			names = gaits
		}
	}
	if !byGait {
		if len(names) == 0 {
			return nil, clispatial.UnknownClip(op)
		}
		if _, ok := clispatial.ClipFlags[op]; ok && !clispatial.GeneratesClip(op) {
			if len(hold) > 0 || clicore.FlagSet(fs, "rig") {
				return nil, clicore.Usagef("clip %s edits clips; -equip and -rig go with the clips kiln clip makes, such as walk", op)
			}
			return nil, nil
		}
		for _, n := range names {
			if _, err := clispatial.ResolveClip(n, clispatial.BodyHumanoid); err != nil {
				if _, _, ok := bodyWith(n); !ok {
					return nil, err
				}
			}
		}
	}
	if rigAs != "auto" && rigAs != "none" && !slices.Contains(autorig.Templates, rigAs) {
		return nil, clicore.Usagef("-rig must be auto, %s or none, got %q", strings.Join(autorig.Templates, ", "), rigAs)
	}
	if !strings.EqualFold(filepath.Ext(in), ".glb") {
		return nil, clicore.Usagef("%q must be a .glb, which clip adds the clips to; kiln rig %s -o rig.glb makes one", in, in)
	}
	glb, err := os.ReadFile(in)
	if err != nil {
		// The operation reports it, as JSON when that is asked for.
		return nil, nil
	}
	model, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, nil
	}
	l := &clipList{hold: hold}
	body := clispatial.RigBody(model)
	if body == "" && len(model.Skins) == 0 {
		if rigAs == "none" {
			return nil, clicore.Usagef("%s has no skeleton; rig it first with kiln rig %s -o rig.glb", in, in)
		}
		if body = rigAs; body == "auto" {
			if body = clispatial.UnriggedBody(names); body == "" && op == clispatial.ClipQuadruped {
				body = clispatial.BodyQuadruped
			}
		}
		if body == "" {
			return nil, clicore.Usagef("%s has no skeleton, and %s does not say which it needs; give -rig %s", in, op, strings.Join(autorig.Templates, ", "))
		}
		l.template = body
	}
	if clicore.FlagSet(fs, "map") {
		// The map says what the bones are, whatever their names.
		body = clispatial.BodyHumanoid
		if op == clispatial.ClipQuadruped {
			body = clispatial.BodyQuadruped
		}
	}
	if op == clispatial.ClipCreature && len(names) == 0 && body == clispatial.BodyHumanoid {
		return nil, clicore.Usagef("the rig is a humanoid, which clip walk, idle and the like animate; clip creature -gait sway moves its limbs like an octopus'")
	}
	if byGait {
		if len(names) == 0 {
			l.steps = []clispatial.ClipStep{{Op: op}}
		}
		for _, n := range names {
			l.steps = append(l.steps, clispatial.ClipStep{Op: op, Gait: n})
		}
	} else {
		for _, n := range names {
			s, err := clispatial.ResolveClip(n, body)
			if err != nil {
				return nil, err
			}
			l.steps = append(l.steps, s)
		}
	}
	if len(l.steps) == 1 && l.template == "" && len(hold) == 0 && l.steps[0].Op == op {
		return nil, nil
	}
	return l, nil
}

// bodyWith returns a step that makes the clip name and the body it is for.
func bodyWith(name string) (clispatial.ClipStep, string, bool) {
	for _, body := range []string{clispatial.BodyQuadruped, animclipedit.CreatureHexapod, animclipedit.CreatureSpider, animclipedit.CreatureBird, animclipedit.CreatureSerpent, animclipedit.CreatureLimbs} {
		if s, err := clispatial.ResolveClip(name, body); err == nil {
			return s, body, true
		}
	}
	return clispatial.ClipStep{}, "", false
}

// run rigs the model, puts what it holds in its hands and makes each clip, and writes the result to out only when all of it worked.
func (l *clipList) run(a *App, fs *flag.FlagSet, op, in, out, sheet string, asJSON bool) error {
	if out == "" {
		out = strings.TrimSuffix(in, filepath.Ext(in)) + ".clips.glb"
	}
	if !strings.EqualFold(filepath.Ext(out), ".glb") {
		return clicore.Usagef("-o %q must end with .glb", out)
	}
	if sheet != "" && !strings.EqualFold(filepath.Ext(sheet), ".png") {
		return clicore.Usagef("-sheet %q must end with .png", sheet)
	}
	if len(l.steps) > 1 && clicore.FlagSet(fs, "name") {
		return clicore.Usagef("-name names one clip, and %s makes %d", op, len(l.steps))
	}
	var flags []*flag.Flag
	var lost []string
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "o", "json", "sheet", "gait", "equip", "rig":
			return
		}
		if !slices.ContainsFunc(l.steps, func(s clispatial.ClipStep) bool { return clispatial.StepTakes(s, f.Name) }) {
			lost = append(lost, "-"+f.Name)
		}
		flags = append(flags, f)
	})
	if len(lost) > 0 {
		return clicore.Usagef("clip %s does not take %s", op, strings.Join(lost, ", "))
	}
	doc := clispatial.ClipResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "clip"}, Op: op, Input: in}
	fail := func(err error) error { return a.Fail(asJSON, &doc, &doc.JSONResult, err) }
	add := func(ds []diag.Diagnostic) {
		for _, d := range ds {
			if !slices.ContainsFunc(doc.Diagnostics, func(o diag.Diagnostic) bool { return o.Code == d.Code && o.Message == d.Message }) {
				doc.Diagnostics = append(doc.Diagnostics, d)
			}
		}
	}
	dir, err := os.MkdirTemp("", "kiln-clip-*")
	if err != nil {
		return fail(err)
	}
	defer os.RemoveAll(dir)
	work := filepath.Join(dir, filepath.Base(in))
	from := in
	if l.template != "" {
		if RigModel == nil {
			return fail(fmt.Errorf("%s has no skeleton; rig it first with kiln rig", in))
		}
		fingers := len(l.hold) > 0 && l.template == clispatial.BodyHumanoid
		ds, err := RigModel(a, in, work, l.template, fingers)
		if err != nil && fingers {
			// A hand modelled as a fist has no fingers to find.
			ds, err = RigModel(a, in, work, l.template, false)
		}
		if err != nil {
			return fail(fmt.Errorf("rig %s: %w", in, err))
		}
		add(ds)
		from, doc.Rigged = work, l.template
	}
	if len(l.hold) > 0 {
		glb, err := os.ReadFile(from)
		if err != nil {
			return fail(err)
		}
		held, reps, err := clispatial.HoldModels(glb, l.hold)
		if err != nil {
			return fail(err)
		}
		if err := mediaexr.WriteFile(work, held); err != nil {
			return fail(err)
		}
		from, doc.Held = work, reps
	}
	var lines []string
	for _, s := range l.steps {
		args := []string{"-json", "-o", work}
		if s.Gait != "" {
			args = append(args, "-gait="+s.Gait)
		}
		if s.Name != "" && !clicore.FlagSet(fs, "name") {
			args = append(args, "-name="+s.Name)
		}
		for _, f := range flags {
			if clispatial.StepTakes(s, f.Name) {
				args = append(args, "-"+f.Name+"="+f.Value.String())
			}
		}
		if sheet != "" {
			file := sheet
			if len(l.steps) > 1 {
				file = strings.TrimSuffix(sheet, filepath.Ext(sheet)) + "-" + s.Label() + ".png"
			}
			args = append(args, "-sheet="+file)
		}
		one, line, err := clipStep(a, append(args, s.Op, from))
		if err != nil {
			return fail(fmt.Errorf("clip %s: %w", s.Label(), err))
		}
		for i := range one.Diagnostics {
			if one.Diagnostics[i].File == from {
				one.Diagnostics[i].File = in
			}
		}
		add(one.Diagnostics)
		if one.Error != "" || diag.HasErrors(one.Diagnostics) {
			doc.Error = one.Error
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		one.JSONResult, one.Input, one.Output = clicore.JSONResult{}, "", ""
		doc.Clips, lines = append(doc.Clips, one), append(lines, line)
		from = work
	}
	glb, err := os.ReadFile(work)
	if err != nil {
		return fail(err)
	}
	if err := mediaexr.WriteFile(out, glb); err != nil {
		return fail(err)
	}
	doc.Output = out
	if !asJSON {
		head := fmt.Sprintf("%s: %d clips", out, len(lines))
		if len(lines) == 1 {
			head = out + ": 1 clip"
		}
		if doc.Rigged != "" {
			head += ", rigged as a " + doc.Rigged
		}
		for _, h := range doc.Held {
			head += ", " + h.Summary()
		}
		fmt.Fprintln(a.Stdout, head)
		for _, line := range lines {
			fmt.Fprintln(a.Stdout, "  "+line)
		}
	}
	return a.Finish(asJSON, &doc, &doc.JSONResult)
}

// clipStep runs kiln clip with args in this process and returns its report and what it would have printed of the clip.
func clipStep(a *App, args []string) (clispatial.ClipResult, string, error) {
	var doc clispatial.ClipResult
	var buf bytes.Buffer
	var line string
	inner := *a
	inner.Stdout, inner.Stderr, inner.OnResult = &buf, io.Discard, nil
	inner.ClipLine = &line
	fs := flag.NewFlagSet("kiln clip", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	run := defineClip(&inner, fs)
	if err := fs.Parse(args); err != nil {
		return doc, "", err
	}
	err := run(fs.Args())
	if jerr := json.Unmarshal(buf.Bytes(), &doc); jerr != nil {
		if err == nil {
			err = jerr
		}
		return doc, "", err
	}
	return doc, line, nil
}
