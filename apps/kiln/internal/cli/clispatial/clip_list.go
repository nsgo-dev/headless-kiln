package clispatial

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// Bodies a rig can have besides animclipedit's creature bodies.
const (
	BodyHumanoid  = "humanoid"
	BodyQuadruped = "quadruped"
)

// ClipStep is one clip of a list: the operation that makes it, its -gait when that is quadruped or creature, and the name it is written under when that is not the operation's own.
type ClipStep struct {
	Op, Gait, Name string
}

// Label is what the clip is called in a list and in the names of its files.
func (s ClipStep) Label() string {
	switch {
	case s.Name != "":
		return s.Name
	case s.Gait != "":
		return s.Gait
	}
	return s.Op
}

// clipSynonyms are other words for a clip, by the word asked for.
var clipSynonyms = map[string]string{
	"die": "death", "dead": "death", "dying": "death", "swing": "attack", "slash": "attack", "strike": "attack", "stab": "attack", "punch": "attack", "sprint": "run", "jog": "run", "standing": "stand", "contrapposto": "stand", "breathe": "idle", "breathing": "idle",
	"rest": "idle", "sneak": "crouch", "roll": "dodge", "evade": "dodge", "greet": "wave", "greeting": "wave", "hurt": "hit", "damage": "hit", "flinch": "hit", "spell": "cast", "magic": "cast", "parry": "block", "strafe": "strafe_l", "pickup": "pickup_ground",
	"grab": "pickup_ground", "speak": "talk", "victory": "cheer", "celebrate": "cheer", "fall": "knockdown", "dizzy": "stun", "fly": "flap", "flying": "flap", "slither": "undulate", "float": "sway", "tentacles": "sway", "salute": "guard_salute", "lie": "sleep", "look": "patrol_look",
}

// UnknownClip is the usage error for a clip name kiln clip does not have: the names it may have meant, and where the rest are listed.
func UnknownClip(name string) error {
	low := strings.ToLower(name)
	var names []string
	for op := range ClipFlags {
		names = append(names, op)
	}
	names = append(names, animclipedit.QuadrupedGaits...)
	names = append(names, animclipedit.CreatureGaits...)
	slices.Sort(names)
	names = slices.Compact(names)
	var near []string
	offer := func(s string) {
		if s != "" && !slices.Contains(near, s) && len(near) < 4 {
			near = append(near, s)
		}
	}
	offer(clipSynonyms[low])
	offer(formspec.Nearest(low, names))
	offer(clipSynonyms[formspec.Nearest(low, slices.Sorted(maps.Keys(clipSynonyms)))])
	for _, n := range names {
		if len(low) > 2 && (strings.Contains(n, low) || len(n) > 2 && strings.Contains(low, n)) {
			offer(n)
		}
	}
	if len(near) == 0 {
		near = []string{animcore.GaitIdle, animcore.GaitWalk, animcore.GaitRun, animcore.GaitAttack}
	}
	return clicore.Usagef("there is no clip %q; did you mean %s? kiln clip -h lists every clip", name, strings.Join(near, ", "))
}

// clipMakes reports whether op generates a humanoid's clip.
func clipMakes(op string) bool {
	return slices.Contains(ClipGenerated, op) || slices.Contains(ClipLocomotion, op)
}

// GeneratesClip reports whether op makes a new clip rather than edits one.
func GeneratesClip(op string) bool {
	return op == ClipQuadruped || op == ClipCreature || clipMakes(op)
}

// isGait reports whether name is a gait of a quadruped or another creature.
func isGait(name string) bool {
	return name != animclipedit.QuadAuto && slices.Contains(animclipedit.QuadrupedGaits, name) || slices.Contains(animclipedit.CreatureGaits, name)
}

// RigBody returns the body of doc's rig: BodyHumanoid, BodyQuadruped or a creature body, animclipedit.CreatureLimbs for bones of no body kiln knows, and "" without a skin.
func RigBody(doc *gltf.Document) string {
	if len(doc.Skins) == 0 {
		return ""
	}
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		return ""
	}
	if animclipedit.IsQuadruped(rig) {
		return BodyQuadruped
	}
	bones := animcore.InferredBoneMap(doc, rig).Bones
	human := true
	for _, role := range []string{"Hips", "LeftUpperLeg", "LeftLowerLeg", "RightUpperLeg", "RightLowerLeg"} {
		human = human && bones[role] != ""
	}
	body := animclipedit.CreatureBody(rig)
	if human && (body == animclipedit.CreatureLimbs || body == animclipedit.CreatureSerpent || bones["LeftUpperArm"] != "") {
		return BodyHumanoid
	}
	return body
}

// UnriggedBody is the body the clips names are for, on a model without a skeleton: the first whose clips they all are.
func UnriggedBody(names []string) string {
	all := func(ok func(string) bool) bool {
		return !slices.ContainsFunc(names, func(n string) bool { return !ok(n) })
	}
	if all(clipMakes) {
		return BodyHumanoid
	}
	if all(func(n string) bool { return n == animcore.GaitRun || slices.Contains(animclipedit.QuadrupedGaits, n) }) {
		return BodyQuadruped
	}
	for _, body := range []string{animclipedit.CreatureHexapod, animclipedit.CreatureSpider, animclipedit.CreatureBird, animclipedit.CreatureSerpent} {
		if all(func(n string) bool {
			return slices.Contains(animclipedit.CreatureBodyGaits[body], n)
		}) {
			return body
		}
	}
	return ""
}

// BodyClips are the names of the clips a rig of body takes.
func BodyClips(body string) []string {
	switch body {
	case BodyHumanoid, "":
		return append(slices.Clone(ClipGenerated), ClipLocomotion...)
	case BodyQuadruped:
		return append([]string{animcore.GaitRun}, animclipedit.QuadrupedGaits[:len(animclipedit.QuadrupedGaits)-1]...)
	}
	return animclipedit.CreatureBodyGaits[body]
}

// ResolveClip is the step that makes the clip name on a rig of body, "" when that is not known: a humanoid's walk is clip walk, a quadruped's clip quadruped -gait walk and a spider's clip creature -gait tetrapod.
func ResolveClip(name, body string) (ClipStep, error) {
	if !clipMakes(name) && !isGait(name) {
		if _, ok := ClipFlags[name]; ok {
			return ClipStep{}, clicore.Usagef("clip %s edits clips, so it does not go in a list of clips to make", name)
		}
		return ClipStep{}, UnknownClip(name)
	}
	switch body {
	case BodyHumanoid, "":
		if clipMakes(name) {
			return ClipStep{Op: name}, nil
		}
	case BodyQuadruped:
		if name == animcore.GaitRun {
			return ClipStep{Op: ClipQuadruped, Gait: animclipedit.QuadGallop, Name: name}, nil
		}
		if slices.Contains(animclipedit.QuadrupedGaits, name) {
			return ClipStep{Op: ClipQuadruped, Gait: name}, nil
		}
	default:
		gaits := animclipedit.CreatureBodyGaits[body]
		if slices.Contains(gaits, name) || name == animclipedit.CreatureSway {
			return ClipStep{Op: ClipCreature, Gait: name}, nil
		}
		if body == animclipedit.CreatureLimbs && clipMakes(name) {
			// Its own error says which bones are missing.
			return ClipStep{Op: name}, nil
		}
		if name == animcore.GaitWalk && len(gaits) > 0 && body != animclipedit.CreatureLimbs && body != animclipedit.CreatureBird {
			return ClipStep{Op: ClipCreature, Gait: gaits[0], Name: name}, nil
		}
	}
	what := "a " + body
	switch body {
	case "":
		what = "not a humanoid"
	case animclipedit.CreatureLimbs:
		what = "a body of free bone chains"
	}
	return ClipStep{}, clicore.Usagef("the rig is %s, which has no clip %s; it takes %s", what, name, strings.Join(BodyClips(body), ", "))
}

// ClipNames splits a comma-separated list of clips, without empty and repeated ones.
func ClipNames(list string) []string {
	var out []string
	for _, n := range strings.Split(list, ",") {
		if n = strings.TrimSpace(n); n != "" && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

// StepTakes reports whether step takes the flag name.
func StepTakes(s ClipStep, name string) bool {
	return slices.Contains(ClipCommon, name) || slices.Contains(ClipFlags[s.Op], name)
}

// ClipLoop is whether the generated clip op is a cycle, which plays again from its start; known is false for an edit, whose clip decides.
func ClipLoop(s string) (loop, known bool) {
	switch s {
	case ClipQuadruped, ClipCreature, animcore.GaitWalk, animcore.GaitRun, animcore.GaitIdle, animcore.GaitIdleAlt, animbvh.GaitGuard, animbvh.GaitCrouch, animbvh.GaitStrafeL, animbvh.GaitStrafeR, animbvh.GaitClimb, animbvh.GaitStun, animbvh.GaitStand, animbvh.GaitSit, animbvh.GaitTalk, animbvh.GaitSleep, animbvh.GaitPatrolLook, animbvh.GaitShimmy, animbvh.GaitSwim, animbvh.GaitTread, animbvh.GaitCrawl, animbvh.GaitProne, animbvh.GaitCarry, animbvh.GaitPush, animbvh.GaitPull:
		return true, true
	}
	return false, clipMakes(s)
}

// HeldModel is one -equip: a model and the bone it goes to, empty for the right hand.
type HeldModel struct {
	Path, Target string
}

// HeldModels is the -equip flag, repeatable.
type HeldModels []HeldModel

func (h *HeldModels) String() string {
	if h == nil {
		return ""
	}
	var out []string
	for _, m := range *h {
		s := m.Path
		if m.Target != "" {
			s += ":" + m.Target
		}
		out = append(out, s)
	}
	return strings.Join(out, ",")
}

func (h *HeldModels) Set(s string) error {
	m := HeldModel{Path: strings.TrimSpace(s)}
	if i := strings.Index(strings.ToLower(s), ".glb:"); i > 0 {
		m.Path, m.Target = strings.TrimSpace(s[:i+4]), strings.TrimSpace(s[i+5:])
	}
	if !strings.HasSuffix(strings.ToLower(m.Path), ".glb") {
		return fmt.Errorf("want a .glb file, or one and the bone that holds it, sword.glb:LeftHand, got %q", s)
	}
	*h = append(*h, m)
	return nil
}
