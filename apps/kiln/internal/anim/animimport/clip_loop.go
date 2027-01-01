package animimport

import (
	"encoding/json"
	"slices"
	"strings"
	"unicode"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// oneShotWords are words in the name of a clip that plays once, although it may start and end in the same stance.
var oneShotWords = []string{"attack", "attack1", "attack2", "attack3", "slash", "strike", "stab", "thrust", "punch", "kick", "shoot", "fire", "throw", "cast", "hit", "hurt", "damage", "flinch", "stagger", "knockdown", "getup", "death", "die", "dead", "jump", "land", "dodge", "roll", "vault", "mantle", "interact", "pickup", "salute", "reload", "equip", "cheer", "start", "stop", "pivot", "turn"}

// clipLoops decides whether clip a repeats, for every engine alike: seamless says its last pose is its first, and it does unless the clip's own "loop" extra, which kiln clip writes, says no, or it has none and its name is that of an action played once.
func clipLoops(a gltf.Animation, seamless bool) bool {
	if !seamless {
		return false
	}
	var extras struct {
		Loop *bool `json:"loop"`
	}
	if len(a.Extras) > 0 && json.Unmarshal(a.Extras, &extras) == nil && extras.Loop != nil {
		return *extras.Loop
	}
	words := strings.FieldsFunc(strings.ToLower(a.Name), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	if slices.ContainsFunc(words, func(w string) bool { return strings.HasPrefix(w, "loop") || w == "cycle" }) {
		return true
	}
	return !slices.ContainsFunc(words, func(w string) bool { return slices.Contains(oneShotWords, w) })
}

// seamlessClip reports whether the clip name of glb ends in the pose it starts in, travel and heading aside, with what rootmotion found of its hips, nil without any.
func seamlessClip(glb []byte, name string) (bool, *animrootmotion.RootMotionCurveManifest, error) {
	o := animrootmotion.DefaultRootMotionExtOptions()
	o.Mode, o.Clip = animrootmotion.RootMotionExtCurve, name
	if _, m, err := animrootmotion.ProcessGLBRootMotion(glb, o); err == nil {
		return m.IsCyclicLoop, &m, nil
	}
	rep, err := CheckAnimLoop(glb, AnimLoopOptions{Clip: name})
	if err != nil {
		return false, nil, err
	}
	return rep.MaxPosSeamErrBefore <= animcore.DefaultLoopPosTol && rep.MaxRotSeamDegBefore <= animcore.DefaultLoopRotTolDeg, nil, nil
}

// MarkLoops sets the loop of each of clips that glb has a clip of the same name for, as import settings decide it, and leaves the others to the engine's default.
func MarkLoops(glb []byte, clips []EngineClip) error {
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return err
	}
	for i := range clips {
		same := func(a gltf.Animation) bool { return a.Name == clips[i].Name }
		k := slices.IndexFunc(doc.Animations, same)
		if k < 0 || clips[i].Name == "" || clips[i].Import != nil {
			continue
		}
		seamless, _, err := seamlessClip(glb, clips[i].Name)
		if err != nil {
			continue
		}
		loop := clipLoops(doc.Animations[k], seamless)
		clips[i].Loop = &loop
	}
	return nil
}
