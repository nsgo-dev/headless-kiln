package clicore

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// animGuides are the guides of the commands that rig, animate and simulate.
var animGuides = map[string]*clikit.Guide{
	"rig": {
		About: "Give an unskinned character a skeleton and skin weights, or repair the weights of a rigged one, so that kiln clip and kiln retarget animate it",
		Examples: []string{
			"kiln rig goblin.glb -preview weights.png -o goblin.rigged.glb",
			"kiln rig wolf.glb -template quadruped -front +x -o wolf.rigged.glb",
			"kiln rig hero.rigged.glb -limit-weights 4 -normalize-weights -o hero.clean.glb  # weights only",
			"kiln rigcheck goblin.rigged.glb                            # bends every joint and reports what tears",
		},
		Common: []string{
			"o",
			"template: skeleton to fit: humanoid, quadruped, bird, serpent, hexapod or spider",
			"front: axis the character faces: +z, -z, +x or -x", "up: axis it stands along",
			"landmark: place a joint the fit missed, name=x,y,z in metres (repeatable)",
			"preview: also render the weights to this PNG file, a colour for each bone", "view: side the -preview shows",
			"chains: bones for loose hair or a skirt: hair, skirt, none; auto adds a long skirt's and long hair's",
			"limit-weights: at most N bones a vertex, 4 for game engines",
			"smooth-weights: smoothing passes over the weights", "mirror-weights: copy one side's weights to the other across x, y or z",
			"transfer-weights: take skeleton and weights from this rigged model", "json",
		},
		Groups: []clikit.FlagGroup{
			{Title: "Weights", Flags: "rigid bind clean-weights normalize-weights smooth-factor lock-weights levels-weights levels-bones mirror-dir mirror-tolerance"},
			{Title: "Skeleton", Flags: "orient segments fingers compact-fingers compact-hair compact-skirt remap map-out voxels no-cache"},
			{Title: "Face", Flags: "face-bones face-shapes mouth-line"},
			{Title: "Template body", Flags: "body body-template body-front body-back body-hands body-keep-surface body-overlay cloth-from outfit outfit-fit"},
			{Title: "Preview", Flags: "size"},
		},
	},
	"clip": {
		About: "Make animation clips for a rigged model, or edit the clips it has. The operation comes first. Humanoid motions: walk, run, idle, attack, jump, hit, death, interact, climb, wave, sit, talk, dodge, block, crouch, vault, swim, carry, turn, start, stop and more; quadruped and creature for other rigs. Edits: layer, tween, events, springs, physics, constrain, aimoffset, face and more",
		Examples: []string{
			"kiln clip idle,walk,run,attack hero.glb -equip sword.glb -sheet clips.png -o hero-anim.glb   # rigs hero.glb if it has no bones, puts the sword in its hand and makes four clips",
			"kiln clip walk hero.glb -in-place -o hero.glb              # adds the clip walk to the rig",
			"kiln clip quadruped wolf.glb -gait trot -o wolf.glb",
			"kiln clip springs hero.glb -o hero.glb                     # makes long hair swing in every clip it has",
			"kiln clip tween hero.glb -spec bow.tween.yaml -o hero.glb   # your own poses; kiln spec tween",
			"kiln clip walk -h                                         # the flags one operation takes",
		},
		Common: []string{
			"o: the rig with the clip added, which may be the input",
			"name: name of the new clip", "clip: layer, springs and other edits: the clip to edit; springs: all without it",
			"in-place: keep the hips over one spot, for a game that moves the character",
			"fps", "travel-speed: speed over the ground in m/s", "gait: quadruped: walk, trot, canter, gallop",
			"side: left or right, for one-sided motions", "intensity: how large the motion is, 1 as made",
			"style: attack: slash, horizontal, backhand, overhead, thrust or combo", "sheet: also render the clip as tiles from three sides to this PNG file",
			"equip: a weapon or shield .glb to put in the hand first, sword.glb or shield.glb:LeftHand", "rig: the skeleton a model without one gets first, auto unless given",
			"map: a boneMap file, when the bones are not found by name", "spec: tween: the *.tween.yaml with the poses", "json",
		},
		Groups: []clikit.FlagGroup{
			{Title: "Motion", Flags: "weapon cadence stride cycles step-height arm-swing bounce sway flat-feet foot-roll steps angle duration distance dir from to land height load stroke water-height"},
			{Title: "Ground and obstacles", Flags: "ground ground-scene stairs platform-anim obstacle-height obstacle-depth from-navlink height-bucket"},
			{Title: "Layering", Flags: "overlay weight mask mask-children mode add-ref influence offset repeat hold ease-in ease-out overlay-events"},
			{Title: "Events", Flags: "add auto-footsteps feet remove clear shift list engine sync-markers sync-group curves"},
			{Title: "Constraints and time", Flags: "constraints rule curve points hitstop-at hitstop-hold"},
			{Title: "Aim offsets", Flags: "ref chain weights yaw pitch"},
			{Title: "Springs", Flags: "springs spring-loop"},
			{Title: "Physics", Flags: "strength only mass gravity ragdoll smooth-window margin blend"},
			{Title: "Face", Flags: "expressions livelink livelink-fps shape-map trim smooth"},
			{Title: "Pairs", Flags: "rig-a rig-b map-b o-b"},
			{Title: "Blending and matching", Flags: "clips db top at graph set state"},
			{Title: "Import settings", Flags: "ikrig-target"},
		},
	},
	"rigidbody": {
		About: "Drop, throw or explode a model's parts as rigid bodies and bake the motion into a clip",
		Examples: []string{
			"kiln rigidbody blocks.glb -ground -frames 120 -o blocks.sim.glb",
			"kiln rigidbody wall.glb -bodies wall.bodies.yaml -explode 0,1,0 -force 40 -o wall.sim.glb",
		},
		Common: []string{
			"o", "ground: add a floor at -ground-y", "frames", "fps", "clip: name of the new clip",
			"bodies: per-part settings, a *.bodies.yaml (kiln spec rigidbody)",
			"type: active, or passive for a fixed collider", "shape: collision shape: box, sphere, convex and others",
			"mass", "bounciness: how much they bounce, 0 to 1", "friction",
			"velocity: starting velocity x,y,z in m/s", "explode: centre x,y,z of an explosion of -force", "json",
		},
		Groups: []clikit.FlagGroup{
			{Title: "World", Flags: "gravity ground-y ground-surface field force substeps solver-iterations"},
			{Title: "Bodies", Flags: "angular-velocity linear-damping angular-damping collections deactivation source-clip"},
			{Title: "Links", Flags: "connect connect-pattern connect-threshold connect-tolerance"},
			{Title: "Contacts", Flags: "contact-events contact-max-per-frame contact-min-speed contact-window events-sidecar"},
			{Title: "Keys", Flags: "decimate decimate-rot"},
		},
	},
	"clothsim": {
		About: "Simulate cloth: a flag, banner, drape or curtain sheet, or a mesh of yours, still or animated, alone or over an animated body",
		Examples: []string{
			"kiln clothsim -preset flag -wind 6,0,1 -animate -loop -o flag.glb",
			"kiln clothsim -preset drape -collide table.glb -o cloth.glb",
			"kiln clothsim cape.glb -body hero.glb -clip run -pin top -animate -o cape.sim.glb",
		},
		Common: []string{
			"o", "preset: a sheet to start from: flag, banner, drape or curtain", "size: its width,height in metres", "resolution: its cells across and down",
			"animate: write the motion, not only the last frame", "loop: make the end meet the start", "frames", "fps",
			"wind: wind velocity x,y,z in m/s", "collide: a mesh the cloth lies on", "pin: vertices that stay put: top, left, right, corners and others",
			"body: animated character the cloth follows, with -clip", "clip", "json",
		},
		Groups: []clikit.FlagGroup{
			{Title: "Material", Flags: "stiffness damping thickness color shrink-min tear-threshold tear-max"},
			{Title: "Forces", Flags: "gravity turbulence floor-y warmup seed"},
			{Title: "Self collision", Flags: "self-collision self-distance self-friction self-impulse-clamp self-vgroup"},
			{Title: "Pressure", Flags: "pressure pressure-scale pressure-factor pressure-vgroup target-volume fluid-density internal-springs internal-spring-max-length internal-spring-max-diversion"},
			{Title: "Output", Flags: "format out-dir simbones pin-joint substeps device"},
		},
	},
	"smokesim": {
		About: "Simulate smoke or fire and bake it into a sprite sheet for game effects. For a quick procedural sheet use kiln gen tex flipbook",
		Examples: []string{
			"kiln smokesim -type fire -frames 32 -loop -o fire.png",
			"kiln smokesim -type both -burst 0.3 -resolution 96 -normals -motion-vectors -o blast.png",
		},
		Common: []string{
			"o", "type: smoke, fire or both", "frames", "fps", "cell-size: size of each picture in pixels", "cols",
			"resolution: cells along the longest side of the domain; higher is finer and slower",
			"loop: make the end meet the start", "burst: stop emitting after this many seconds", "domain", "smoke-color",
			"seed", "json",
		},
		Groups: []clikit.FlagGroup{
			{Title: "Emitter", Flags: "emitter emitter-pos emitter-size emitter-vel density temperature turbulence"},
			{Title: "Fire", Flags: "burn flame-rate flame-smoke flame-ignition flame-max-temp flame-intensity"},
			{Title: "Gas", Flags: "detail buoyancy-density buoyancy-heat dissipation vorticity boundary solver substeps pressure-iters warmup"},
			{Title: "Look", Flags: "view light absorption self-shadow"},
			{Title: "Companion maps", Flags: "normals motion-vectors motion-range sixway atlas-format loop-frames"},
			{Title: "Volumes and engines", Flags: "volume volume-every volume-format volume-res volume-velocity engine fog-fit fog-frame device"},
		},
	},
	"liquidsim": {
		About: "Simulate water or another liquid, with its spray, foam and bubbles, in a closed box and bake it into a .glb, one mesh a frame and a clip that shows them in turn, with a picture of six moments beside it. A node named domain is the box, liquid* is liquid at the start, inflow* keeps pouring and every other node is an obstacle",
		Examples: []string{
			"kiln liquidsim dam.scene.yaml -resolution 64 -scene -o dam.glb  # a dam break: a liquid box in a longer domain box, and posts",
			"kiln liquidsim glass.scene.yaml -resolution 64 -frames 96 -velocity 0,-0.5,0 -inflow-frames 72 -scene -o glass.glb  # a pour: an inflow over an open glass",
			"kiln liquidsim pool.scene.yaml -resolution 128 -o splash.glb  # a splash: a liquid* ball over a liquid* pool",
		},
		Common: []string{
			"o", "resolution: cells along the longest side: 64 shows the splash, 128 its sheets and crowns", "frames", "fps",
			"scene: keep the obstacles in the .glb", "foam: how much spray, foam and bubbles; 0 none", "sheet: where the picture goes; none for no picture",
			"viscosity: water 0, honey about 2e-3", "velocity: speed the liquid and the inflows start with", "inflow-frames", "json",
		},
		Groups: []clikit.FlagGroup{
			{Title: "Which node is what", Flags: "domain liquid inflow obstacle"},
			{Title: "Moving obstacles", Flags: "clip anim"},
			{Title: "Surface", Flags: "mesh-scale mesh-smoothing particle-radius"},
			{Title: "Solver", Flags: "gravity seed device"},
			{Title: "Level sets and points", Flags: "volume particles"},
		},
	},
	"audiobake": {
		About: "Drive a model's animation from a .wav: its loudness, beats or a frequency band become keys of a node, a morph or a glow; or write its beat times",
		Examples: []string{
			"kiln audiobake speaker.glb -sound song.wav -signal low -target cone/scale.y -min 1 -max 1.2 -o speaker.anim.glb",
			"kiln audiobake -sound song.wav -beats-out beats.json",
		},
		Common: []string{
			"sound: the .wav to read", "o",
			"signal: what to follow: envelope (loudness), onset (beats), low, mid, high or band",
			"target: what to key (repeatable): node/scale.y, node/translation.x, node/morph:name or a material",
			"min: value at silence", "max: value at full signal", "gain: multiplies the signal first",
			"clip: clip to write the keys into", "fps", "beats-out: write the beat times as JSON", "json",
		},
		Groups: []clikit.FlagGroup{
			{Title: "Signal", Flags: "attack release low-hz high-hz onset-threshold min-gap"},
			{Title: "Band", Flags: "bands map maps normalize accumulate additive square square-threshold threshold start end"},
			{Title: "Tempo", Flags: "beatmap format min-bpm max-bpm tempo-changes click"},
			{Title: "Notes", Flags: "notes chart note-strength quantize"},
		},
	},
}
