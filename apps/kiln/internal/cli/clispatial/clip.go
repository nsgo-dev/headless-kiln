package clispatial

import (
	"errors"
	"fmt"
	"os"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animconstraints"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animphysics"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// clipFlags are the flags each clip operation takes, besides -o, -name, -fps and -json.
var ClipFlags = map[string][]string{
	animcore.GaitWalk:        {"map", "cycles", "stride", "travel-speed", "cadence", "step-height", "bounce", "arm-swing", "foot-roll", "flat-feet", "in-place", "ground-scene", "ground", "stairs", "platform-anim"},
	animcore.GaitRun:         {"map", "cycles", "stride", "travel-speed", "cadence", "step-height", "bounce", "arm-swing", "foot-roll", "flat-feet", "in-place", "ground-scene", "ground", "stairs", "platform-anim"},
	animcore.GaitIdle:        {"map", "duration", "sway"},
	animcore.GaitIdleAlt:     {"map", "duration"},
	animcore.GaitAttack:      {"map", "duration", "intensity", "side", "weapon", "style"},
	animcore.GaitAttack1:     {"map", "duration", "intensity", "side", "weapon", "style"},
	animcore.GaitAttack2:     {"map", "duration", "intensity", "side", "weapon", "style"},
	animbvh.GaitGuard:        {"map", "duration", "intensity", "side", "weapon"},
	animcore.GaitJump:        {"map", "duration", "intensity", "height", "distance", "in-place", "land", "side"},
	animcore.GaitHit:         {"map", "duration", "intensity", "dir"},
	animbvh.GaitStagger:      {"map", "duration", "intensity", "dir", "distance", "in-place"},
	animbvh.GaitKnockdown:    {"map", "duration", "dir", "distance", "in-place"},
	animbvh.GaitGetup:        {"map", "duration", "dir"},
	animbvh.GaitStun:         {"map", "duration", "intensity"},
	animcore.GaitCast:        {"map", "duration", "intensity"},
	animbvh.GaitCrouch:       {"map", "duration", "intensity"},
	animbvh.GaitDodge:        {"map", "duration", "intensity", "side", "distance", "in-place"},
	animbvh.GaitBlock:        {"map", "duration", "intensity", "side"},
	animbvh.GaitStrafeL:      {"map", "duration", "intensity", "in-place"},
	animbvh.GaitStrafeR:      {"map", "duration", "intensity", "in-place"},
	animbvh.GaitDeath:        {"map", "duration", "intensity"},
	animbvh.GaitInteract:     {"map", "duration", "intensity", "side"},
	animbvh.GaitClimb:        {"map", "duration", "intensity"},
	animbvh.GaitSit:          {"map", "duration", "intensity"},
	animbvh.GaitWave:         {"map", "duration", "intensity", "side"},
	animbvh.GaitCheer:        {"map", "duration", "intensity"},
	animbvh.GaitTalk:         {"map", "duration", "intensity"},
	animbvh.GaitSleep:        {"map", "duration", "intensity"},
	animbvh.GaitPatrolLook:   {"map", "duration", "intensity"},
	animbvh.GaitGuardSalute:  {"map", "duration", "intensity", "side"},
	animbvh.GaitPickupGround: {"map", "duration", "intensity", "side"},
	ClipQuadruped:            {"map", "gait", "cycles", "stride", "travel-speed", "step-height", "bounce", "in-place", "duration", "side"},
	ClipCreature:             {"map", "gait", "cycles", "stride", "travel-speed", "step-height", "bounce", "in-place", "duration"},
	animcore.EditLayer:       {"clip", "overlay", "mode", "add-ref", "mask", "mask-children", "map", "offset", "weight", "ease-in", "ease-out", "repeat", "hold", "overlay-events", "influence"},
	ClipSprings:              {"clip", "map"},
	ClipFace:                 {"clip", "livelink", "livelink-fps", "shape-map", "map", "trim", "smooth", "smooth-window"},
	ClipGraph:                {"graph", "state", "set", "duration"},
}

// clipGenerated are the clip operations that generate a clip rather than edit one.
var ClipGenerated = []string{
	animcore.GaitWalk, animcore.GaitRun, animcore.GaitIdle, animcore.GaitIdleAlt,
	animbvh.GaitGuard, animcore.GaitAttack, animcore.GaitAttack1, animcore.GaitAttack2, animcore.GaitJump, animcore.GaitHit, animcore.GaitCast,
	animbvh.GaitStagger, animbvh.GaitKnockdown, animbvh.GaitGetup, animbvh.GaitStun,
	animbvh.GaitCrouch, animbvh.GaitDodge, animbvh.GaitBlock, animbvh.GaitStrafeL, animbvh.GaitStrafeR, animbvh.GaitDeath, animbvh.GaitInteract, animbvh.GaitClimb,
	animbvh.GaitSit, animbvh.GaitWave, animbvh.GaitCheer, animbvh.GaitTalk, animbvh.GaitSleep, animbvh.GaitPatrolLook, animbvh.GaitGuardSalute, animbvh.GaitPickupGround,
}

func init() {
	for _, op := range append([]string{ClipQuadruped, ClipCreature}, ClipGenerated...) {
		ClipFlags[op] = append(ClipFlags[op], "sheet", "equip", "rig")
	}
	for _, op := range []string{animcore.EditLayer, ClipGraph} {
		ClipFlags[op] = append(ClipFlags[op], "sheet")
	}
}

// clipGraph is the clip operation that samples an animation graph, clipSprings the one that only bakes a clip's springs, clipQuadruped the one that generates a quadruped's gaits and clipCreature a bird's, serpent's, hexapod's or spider's.
const (
	ClipQuadruped = "quadruped"
	ClipCreature  = "creature"
	ClipFace      = "face"
	ClipGraph     = "graph"
	ClipSprings   = "springs"
)

// ClipRemoved maps each removed clip operation to the message running it fails with: what to run instead.
var ClipRemoved = map[string]string{
	"mix":        "clip mix was merged into clip layer: run kiln clip layer with the same flags",
	"reverse":    "clip reverse was removed: run kiln animreverse <model.glb> -clip <clip> -name <new clip> -append -replace -o <out.glb>, which keeps the clip's own keys; -append=false reverses the clip itself, and kiln clip springs -clip <new clip> bakes a rig's springs into the result",
	"retime":     "clip retime was removed: run kiln animspeed <model.glb> -clip <clip> -speed <factor> -name <new clip> -append -replace -o <out.glb>, and for -trim start,end then kiln animtrim <out.glb> -clip <new clip> -start <start/factor> -end <end/factor> -o <out.glb>; they keep the clip's own keys, so use kiln animresample -fps to sample it at a rate, and kiln clip springs -clip <new clip> to bake a rig's springs into the result",
	"rootmotion": "clip rootmotion was merged into kiln rootmotion: run kiln rootmotion <model.glb> -clip <clip> -fps 30 -o <out.glb>, with -mode inplace for -mode in-place, -mode extract -target-root <bone> for -mode extract -root-bone <bone> (kiln rootmotion's -root-bone names the hips, which -map found), -lock-yaw for -bake-yaw and no flag for -fix-flips, as it always unwraps quaternion flips; it rewrites the clip instead of writing a -name copy, so clone the clip first with kiln animcopy -clone <clip>=<copy> to keep it, and bake a rig's springs into the result with kiln clip springs -clip <clip>",
}

// clipCommon are the flags every clip operation takes.
var ClipCommon = []string{"o", "name", "fps", "json", "springs", "spring-loop", "expressions"}

type ClipResult struct {
	clicore.JSONResult
	Op     string `json:"op"`
	Input  string `json:"input"`
	Output string `json:"output,omitempty"`
	Clip   string `json:"clip,omitempty"`
	// Loop is whether the clip is a cycle, as its "loop" extra says to the engine import files.
	Loop *bool `json:"loop,omitempty"`
	// Clips are the reports of the clips of a list, in its order, Rigged the skeleton the model was given first and Held what was put in its hands.
	Clips  []ClipResult `json:"clips,omitempty"`
	Rigged string       `json:"rigged,omitempty"`
	Held   []HeldReport `json:"held,omitempty"`
	// Hair is the joints clip springs gave long hair that had none.
	Hair *HairAdded `json:"hair,omitempty"`
	// Sheet is the picture of the clip's moments -sheet wrote.
	Sheet string `json:"sheet,omitempty"`
	// Sidecars are the files clip events -engine writes beside -o.
	Sidecars []string `json:"sidecars,omitempty"`
	// SyncMarkers is how many foot-plant sync markers clip events -engine -sync-markers wrote.
	SyncMarkers  *int                               `json:"syncMarkers,omitempty"`
	Replaced     []string                           `json:"replaced,omitempty"`
	Expressions  int                                `json:"expressions,omitempty"`
	Gait         *animcore.GaitReport               `json:"gait,omitempty"`
	Quadruped    *animclipedit.QuadrupedReport      `json:"quadruped,omitempty"`
	Creature     *animclipedit.CreatureReport       `json:"creature,omitempty"`
	Edit         *animclipedit.EditReport           `json:"edit,omitempty"`
	NLA          *animcore.NLAReport                `json:"nla,omitempty"`
	Tween        *animbvh.TweenReport               `json:"tween,omitempty"`
	Constrain    *animconstraints.ConstrainReport   `json:"constrain,omitempty"`
	SpeedCurve   *animrootmotion.SpeedCurveReport   `json:"speedCurve,omitempty"`
	MotionDB     *animclipedit.MotionDatabaseReport `json:"motionDatabase,omitempty"`
	MotionSearch *animclipedit.MotionSearchReport   `json:"motionSearch,omitempty"`
	Events       *animimport.ClipEventsReport       `json:"events,omitempty"`
	Blend2D      *animimport.Blend2DReport          `json:"blend2d,omitempty"`
	AimOffset    *AimOffsetReport                   `json:"aimOffset,omitempty"`
	// Transitions are the turn, start, stop or pivot clips generated, in the order -angle gives them.
	Transitions []TransitionReport `json:"transitions,omitempty"`
	// Traversals are the vault or mantle clips -from-navlink generated, one per height, with the links each serves.
	Traversals []TraversalReport `json:"traversals,omitempty"`
	// Import is what clip import-settings found and wrote.
	Import *clibakemaps.ImportSettingsReport `json:"import,omitempty"`
	Graph  *animclipedit.GraphReport         `json:"graph,omitempty"`
	// Springs is what the spring bake simulated, absent when the rig has no chains or -springs is off.
	Springs *animbvh.SpringReport `json:"springs,omitempty"`
	// Depenetrate is what clip depenetrate found and corrected in each clip.
	Depenetrate *animconstraints.PenetrationReport `json:"depenetrate,omitempty"`
	// Physics is the mass model clip physics measured each clip with, and what it found and corrected.
	Physics *animphysics.Report `json:"physics,omitempty"`
	// LiveLink is what clip face -livelink matched in the face capture.
	LiveLink *animbvh.LiveLinkReport `json:"liveLink,omitempty"`
	// Pair is what clip pair generated: the alignment of B to A, the shared events and each hand contact.
	Pair *animbvh.PairReport `json:"pair,omitempty"`
}

// FaceSummary is what the eyes of a clip kiln generated do by themselves, as the end of its line.
func (r *ClipResult) FaceSummary() string {
	switch {
	case r.Gait != nil:
		return r.Gait.Face.Summary()
	case r.Quadruped != nil:
		return r.Quadruped.Face.Summary()
	case r.Creature != nil:
		return r.Creature.Face.Summary()
	case r.Tween != nil:
		return r.Tween.Face.Summary()
	}
	return ""
}

// bakeClipSprings simulates the rig's springs into an, or keys them live, as -springs asks, returning warnings for a rig whose spring setup is missing or from an older kiln rig; required makes a missing setup an error.
func BakeClipSprings(model *gltf.Document, an scenecore4.GLBNodeAnimation, loop bool, bm *anim3d.BoneMap, springs, in string, required bool) (scenecore4.GLBNodeAnimation, *animbvh.SpringReport, []diag.Diagnostic, error) {
	var ds []diag.Diagnostic
	an, rep, err := animbvh.BakeSprings(model, an, animbvh.SpringOptions{Loop: loop, Map: bm, Live: springs == animbvh.SpringsLive})
	if errors.Is(err, animbvh.ErrNoSpringSetup) && !required {
		ds = append(ds, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeExportAttributeDropped, Stage: diag.StageExport, File: in,
			Message: "the hair and skirt chains hang still in the clip: " + err.Error(), Fix: "rig the model again with kiln rig -chains hair,skirt, or pass -springs off"})
		err = nil
	}
	if err != nil {
		return an, rep, ds, err
	}
	if rep != nil && rep.Outdated {
		ds = append(ds, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeExportAttributeDropped, Stage: diag.StageExport, File: in,
			Message: "the rig's spring setup, chains and hair weights are from an older kiln rig, so the hair and skirt swing as they did then", Fix: "rig the model again with kiln rig -chains hair,skirt"})
	}
	return an, rep, ds, nil
}

// loadBoneMap reads a boneMap file, or returns nil for auto, with a load error located in the file as a diagnostic.
func LoadBoneMap(file string) (*anim3d.BoneMap, *diag.Diagnostic, error) {
	if file == "" || file == "auto" {
		return nil, nil, nil
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, nil, err
	}
	bm, err := anim3d.DecodeBoneMap(data)
	if err != nil {
		if d, ok := diag.FromLoadErr(err, diag.StageParse); ok {
			d.File = file
			return nil, &d, nil
		}
		return nil, nil, fmt.Errorf("%s: %w", file, err)
	}
	return &bm, nil, nil
}
