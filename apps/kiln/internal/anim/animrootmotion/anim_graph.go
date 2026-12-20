package animrootmotion

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// State-machine template presets for BuildAnimGraph.
const (
	AnimGraphTemplateFull       = "full"
	AnimGraphTemplateLocomotion = "locomotion"
	AnimGraphTemplateCombat     = "combat"

	// DefaultAnimGraphLoopTol is the default maximum start-vs-end pose delta
	// (max of joint rotation in radians and non-root translation in metres)
	// allowed for cyclic clips before flagging a loop discontinuity.
	DefaultAnimGraphLoopTol = 0.05
)

// ValidAnimGraphTemplate normalizes and validates a -template value.
func ValidAnimGraphTemplate(s string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", AnimGraphTemplateFull:
		return AnimGraphTemplateFull, true
	case AnimGraphTemplateLocomotion:
		return AnimGraphTemplateLocomotion, true
	case AnimGraphTemplateCombat:
		return AnimGraphTemplateCombat, true
	default:
		return "", false
	}
}

// AnimGraphClipSource is one loaded glTF/GLB file passed into BuildAnimGraph.
type AnimGraphClipSource struct {
	Path     string
	Document *gltf.Document
}

// AnimGraphOptions configures BuildAnimGraph.
type AnimGraphOptions struct {
	// Template selects which states/parameters to wire: full (default), locomotion or combat.
	Template string
	// LoopTol is the maximum allowed start-vs-end pose delta for cyclic clips (default 0.05).
	LoopTol float64
}

// AnimGraphDocument is the engine-neutral game animation state machine and clip-set audit
// exported by kiln animgraph.
type AnimGraphDocument struct {
	Version     int                   `json:"version"`
	Template    string                `json:"template"`
	Entry       string                `json:"entry"`
	Parameters  []AnimGraphParameter  `json:"parameters"`
	BoneMasks   map[string][]string   `json:"boneMasks,omitempty"`
	BlendSpaces []AnimGraphBlendSpace `json:"blendSpaces,omitempty"`
	States      []AnimGraphState      `json:"states"`
	Transitions []AnimGraphTransition `json:"transitions"`
	Clips       []AnimGraphClipAudit  `json:"clips"`
	Validation  AnimGraphValidation   `json:"validation"`
}

// AnimGraphParameter declares one state-machine input parameter.
type AnimGraphParameter struct {
	Name    string `json:"name"`
	Type    string `json:"type"` // "float", "bool", or "trigger"
	Default any    `json:"default"`
}

// AnimGraphBlendSpace is a 1D or 2D locomotion blend tree.
type AnimGraphBlendSpace struct {
	Name    string                 `json:"name"`
	Type    string                 `json:"type"` // "1d" or "2d"
	Param   string                 `json:"param,omitempty"`
	ParamX  string                 `json:"paramX,omitempty"`
	ParamY  string                 `json:"paramY,omitempty"`
	Samples []AnimGraphBlendSample `json:"samples"`
}

// AnimGraphBlendSample places one clip inside a 1D or 2D blend space.
type AnimGraphBlendSample struct {
	Clip      string  `json:"clip"`
	Role      string  `json:"role"`
	Threshold float64 `json:"threshold,omitempty"`
	X         float64 `json:"x,omitempty"`
	Y         float64 `json:"y,omitempty"`
}

// AnimGraphState is one node in the generated animation state machine.
type AnimGraphState struct {
	Name          string               `json:"name"`
	Kind          string               `json:"kind"` // "blendspace" or "clip"
	Clip          string               `json:"clip,omitempty"`
	BlendSpace    string               `json:"blendSpace,omitempty"`
	Role          string               `json:"role"`
	Loop          bool                 `json:"loop"`
	BlendSec      float64              `json:"blendSec"`
	ExitTime      float64              `json:"exitTime,omitempty"`
	Interruptible bool                 `json:"interruptible"`
	BoneMask      string               `json:"boneMask"`
	Duration      float64              `json:"duration,omitempty"`
	Events        []animcore.GaitEvent `json:"events,omitempty"`
}

// AnimGraphTransition is a directed edge between animation states.
type AnimGraphTransition struct {
	From        string  `json:"from"`
	To          string  `json:"to"`
	Condition   string  `json:"condition,omitempty"`
	BlendSec    float64 `json:"blendSec"`
	HasExitTime bool    `json:"hasExitTime"`
	ExitTime    float64 `json:"exitTime,omitempty"`
	Priority    int     `json:"priority"`
}

// AnimGraphClipAudit summarizes measurements and compatibility checks for one animation clip.
type AnimGraphClipAudit struct {
	ID               string               `json:"id"`
	ClipName         string               `json:"clipName"`
	SourceFile       string               `json:"sourceFile"`
	Role             string               `json:"role"`
	Cyclic           bool                 `json:"cyclic"`
	Duration         float64              `json:"duration"`
	JointCount       int                  `json:"jointCount"`
	BoneNames        []string             `json:"boneNames"`
	LoopError        float64              `json:"loopError"`
	LoopRotErrorDeg  float64              `json:"loopRotErrorDeg"`
	LoopPosError     float64              `json:"loopPosError"`
	SeamlessLoop     bool                 `json:"seamlessLoop"`
	RootDisplacement [3]float64           `json:"rootDisplacement"`
	RootSpeed        float64              `json:"rootSpeed"`
	HasRootMotion    bool                 `json:"hasRootMotion"`
	Events           []animcore.GaitEvent `json:"events,omitempty"`
	MissingBones     []string             `json:"missingBones,omitempty"`
	ExtraBones       []string             `json:"extraBones,omitempty"`
}

// AnimGraphValidation aggregates all cross-clip and per-clip audit issues.
type AnimGraphValidation struct {
	Valid               bool             `json:"valid"`
	ErrorCount          int              `json:"errorCount"`
	WarningCount        int              `json:"warningCount"`
	LoopTolerance       float64          `json:"loopTolerance"`
	ReferenceClip       string           `json:"referenceClip,omitempty"`
	ReferenceJointCount int              `json:"referenceJointCount"`
	Issues              []AnimGraphIssue `json:"issues"`
}

// AnimGraphIssue is one validation finding from auditing a clip set.
type AnimGraphIssue struct {
	Severity string `json:"severity"` // "error" or "warning"
	Code     string `json:"code"`     // "skeleton-mismatch", "loop-discontinuity", "root-motion-parity", "empty-clip"
	Clip     string `json:"clip,omitempty"`
	Message  string `json:"message"`
}

// ClassifyClipRole infers a canonical gameplay animation role from a clip name
// and optional fallback source filename stem.
func ClassifyClipRole(clipName, fileStem string) string {
	if role := classifyRoleToken(clipName); role != "custom" {
		return role
	}
	if fileStem != "" {
		if role := classifyRoleToken(fileStem); role != "custom" {
			return role
		}
	}
	return "custom"
}

func classifyRoleToken(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return "custom"
	}
	// Strip namespace/armature prefixes like "Armature|walk" or "rig:idle".
	if idx := strings.LastIndexAny(s, "|:/\\"); idx >= 0 && idx+1 < len(s) {
		s = s[idx+1:]
	}
	replacer := strings.NewReplacer("-", "_", ".", "_", " ", "_")
	s = replacer.Replace(s)
	// Strip common leading prefixes.
	for _, pref := range []string{"anim_", "clip_", "char_", "hero_", "player_", "chr_"} {
		s = strings.TrimPrefix(s, pref)
	}
	s = strings.Trim(s, "_")
	if s == "" {
		return "custom"
	}

	// Exact matches first.
	switch s {
	case "idle", "stand", "standing", "breathing_idle":
		return "idle"
	case "idle_alt", "idle2", "idle_2", "idle_var":
		return "idle_alt"
	case "walk", "walking":
		return "walk"
	case "run", "running", "jog", "jogging":
		return "run"
	case "sprint", "sprinting":
		return "sprint"
	case "strafe_l", "strafe_left", "left_strafe", "walk_left", "walk_l":
		return "strafe_l"
	case "strafe_r", "strafe_right", "right_strafe", "walk_right", "walk_r":
		return "strafe_r"
	case "crouch", "crouching", "crouch_idle", "crouch_walk", "sneak":
		return "crouch"
	case "climb", "climbing", "ladder":
		return "climb"
	case "jump", "jumping", "leap":
		return "jump"
	case "fall", "falling", "in_air":
		return "fall"
	case "land", "landing":
		return "land"
	case "attack", "slash", "swing", "strike", "melee":
		return "attack"
	case "attack1", "attack_1", "slash1", "slash_1", "light_attack", "combo1", "combo_1":
		return "attack1"
	case "attack2", "attack_2", "slash2", "slash_2", "heavy_attack", "combo2", "combo_2":
		return "attack2"
	case "cast", "casting", "spell", "magic":
		return "cast"
	case "dodge", "dodging", "roll", "evade", "dash":
		return "dodge"
	case "block", "blocking", "guard", "parry", "shield":
		return "block"
	case "hit", "hurt", "damage", "flinch", "stagger", "hit_react":
		return "hit"
	case "interact", "use", "pickup", "open":
		return "interact"
	case "death", "die", "dead", "dying", "ko":
		return "death"
	}

	// Substring / compound patterns ordered from most specific to general.
	switch {
	case strings.Contains(s, "strafe") && (strings.HasSuffix(s, "_l") || strings.Contains(s, "left")):
		return "strafe_l"
	case strings.Contains(s, "strafe") && (strings.HasSuffix(s, "_r") || strings.Contains(s, "right")):
		return "strafe_r"
	case strings.Contains(s, "idle_alt") || strings.Contains(s, "idle2") || strings.Contains(s, "idle_2"):
		return "idle_alt"
	case strings.Contains(s, "crouch") || strings.Contains(s, "sneak"):
		return "crouch"
	case strings.Contains(s, "climb") || strings.Contains(s, "ladder"):
		return "climb"
	case strings.Contains(s, "sprint"):
		return "sprint"
	case strings.Contains(s, "walk"):
		return "walk"
	case strings.Contains(s, "run") || strings.Contains(s, "jog"):
		return "run"
	case strings.Contains(s, "idle"):
		return "idle"
	case strings.Contains(s, "jump") || strings.Contains(s, "leap"):
		return "jump"
	case strings.Contains(s, "fall"):
		return "fall"
	case strings.Contains(s, "land"):
		return "land"
	case strings.Contains(s, "attack2") || strings.Contains(s, "attack_2") || strings.Contains(s, "heavy_attack"):
		return "attack2"
	case strings.Contains(s, "attack1") || strings.Contains(s, "attack_1") || strings.Contains(s, "light_attack"):
		return "attack1"
	case strings.Contains(s, "attack") || strings.Contains(s, "slash") || strings.Contains(s, "strike") || strings.Contains(s, "punch"):
		return "attack"
	case strings.Contains(s, "cast") || strings.Contains(s, "spell"):
		return "cast"
	case strings.Contains(s, "dodge") || strings.Contains(s, "evade") || strings.Contains(s, "roll"):
		return "dodge"
	case strings.Contains(s, "block") || strings.Contains(s, "guard") || strings.Contains(s, "parry"):
		return "block"
	case strings.Contains(s, "hit") || strings.Contains(s, "hurt") || strings.Contains(s, "damage") || strings.Contains(s, "flinch"):
		return "hit"
	case strings.Contains(s, "interact") || strings.Contains(s, "pickup"):
		return "interact"
	case strings.Contains(s, "death") || strings.Contains(s, "die") || strings.Contains(s, "dead"):
		return "death"
	default:
		return "custom"
	}
}

func isCyclicRole(role string) bool {
	switch role {
	case "idle", "idle_alt", "walk", "run", "sprint", "crouch", "strafe_l", "strafe_r", "climb":
		return true
	default:
		return false
	}
}

func defaultRoleSpeed(role string) float64 {
	switch role {
	case "idle":
		return 0
	case "walk":
		return 1.4
	case "run":
		return 3.5
	case "sprint":
		return 5.5
	case "strafe_l", "strafe_r":
		return 1.2
	default:
		return 1.0
	}
}

// BuildAnimGraph audits every animation clip across sources for skeleton compatibility,
// loop continuity and root-motion parity, and builds a deterministic game animation
// state machine with locomotion blend spaces, action/combat states, bone masks and transitions.
func BuildAnimGraph(sources []AnimGraphClipSource, opts AnimGraphOptions) (AnimGraphDocument, error) {
	tmpl, ok := ValidAnimGraphTemplate(opts.Template)
	if !ok {
		return AnimGraphDocument{}, fmt.Errorf("animgraph: unknown template %q (want full, locomotion or combat)", opts.Template)
	}
	loopTol := opts.LoopTol
	if loopTol == 0 {
		loopTol = DefaultAnimGraphLoopTol
	}
	if loopTol < 0 || math.IsNaN(loopTol) || math.IsInf(loopTol, 0) {
		return AnimGraphDocument{}, fmt.Errorf("animgraph: loop tolerance must be finite and nonnegative, got %v", opts.LoopTol)
	}
	if len(sources) == 0 {
		return AnimGraphDocument{}, errors.New("animgraph: at least one glTF/GLB input is required")
	}

	var clips []AnimGraphClipAudit
	usedIDs := map[string]bool{}
	var refDoc *gltf.Document
	var refRig *anim3d.Rig
	var refClipID string
	var refBones []string

	for _, src := range sources {
		if src.Document == nil {
			return AnimGraphDocument{}, fmt.Errorf("animgraph: %s has nil document", src.Path)
		}
		if len(src.Document.Animations) == 0 {
			continue
		}
		baseName := filepath.Base(src.Path)
		stem := strings.TrimSuffix(baseName, filepath.Ext(baseName))

		rig, rigErr := anim3d.NewRigAllSkins(src.Document)
		var rp *animclipedit.RigPose
		var chainJoints map[int]bool
		hipsIdx := -1
		if rigErr == nil && rig != nil && rig.JointCount() > 0 {
			rp = animclipedit.NewRigPose(rig)
			chainJoints = map[int]bool{}
			for _, ch := range animbvh.RigChains(rig) {
				for _, j := range ch.Joints {
					chainJoints[j] = true
				}
			}
			hipsIdx = findHipsJoint(src.Document, rig, rp, nil)
		}

		for ai, gltfAnim := range src.Document.Animations {
			rawName := strings.TrimSpace(gltfAnim.Name)
			clipName := rawName
			if clipName == "" {
				if len(src.Document.Animations) == 1 && stem != "" {
					clipName = stem
				} else {
					clipName = fmt.Sprintf("%s_%d", stem, ai)
				}
			}

			id := clipName
			if usedIDs[id] {
				if stem != "" && !usedIDs[stem] && len(src.Document.Animations) == 1 {
					id = stem
				} else {
					for suffix := 2; ; suffix++ {
						cand := fmt.Sprintf("%s_%d", clipName, suffix)
						if !usedIDs[cand] {
							id = cand
							break
						}
					}
				}
			}
			usedIDs[id] = true

			role := ClassifyClipRole(rawName, stem)
			cyclic := isCyclicRole(role)

			audit, err := inspectSingleClip(src.Document, rig, rp, chainJoints, hipsIdx, ai, id, clipName, baseName, role, cyclic, loopTol)
			if err != nil {
				return AnimGraphDocument{}, fmt.Errorf("animgraph: %s (%s): %w", src.Path, clipName, err)
			}
			clips = append(clips, audit)

			if refClipID == "" && len(audit.BoneNames) > 0 {
				refClipID = audit.ID
				refBones = slices.Clone(audit.BoneNames)
				refDoc = src.Document
				if rigErr == nil {
					refRig = rig
				}
			}
		}
	}

	if len(clips) == 0 {
		return AnimGraphDocument{}, errors.New("animgraph: no animation clips found in the input files")
	}
	if refClipID == "" {
		refClipID = clips[0].ID
		refBones = slices.Clone(clips[0].BoneNames)
		refDoc = sources[0].Document
	}

	// Cross-clip validation: skeleton compatibility, loop continuity, empty clips, root-motion parity.
	validation := AnimGraphValidation{
		Valid:               true,
		LoopTolerance:       animcore.R6(loopTol),
		ReferenceClip:       refClipID,
		ReferenceJointCount: len(refBones),
		Issues:              []AnimGraphIssue{},
	}
	refSet := make(map[string]bool, len(refBones))
	for _, b := range refBones {
		refSet[b] = true
	}

	var rmLocomotion, inPlaceLocomotion []string
	for i := range clips {
		c := &clips[i]
		if c.Duration <= 0 {
			validation.Issues = append(validation.Issues, AnimGraphIssue{
				Severity: "error",
				Code:     "empty-clip",
				Clip:     c.ID,
				Message:  fmt.Sprintf("clip %q has zero duration", c.ID),
			})
		}

		// Skeleton compatibility against reference clip.
		clipSet := make(map[string]bool, len(c.BoneNames))
		for _, b := range c.BoneNames {
			clipSet[b] = true
		}
		var missing, extra []string
		for _, b := range refBones {
			if !clipSet[b] {
				missing = append(missing, b)
			}
		}
		for _, b := range c.BoneNames {
			if !refSet[b] {
				extra = append(extra, b)
			}
		}
		slices.Sort(missing)
		slices.Sort(extra)
		c.MissingBones = missing
		c.ExtraBones = extra
		if len(missing) > 0 || len(extra) > 0 {
			var parts []string
			if len(missing) > 0 {
				parts = append(parts, fmt.Sprintf("missing %d joint(s): %s", len(missing), summarizeNames(missing, 5)))
			}
			if len(extra) > 0 {
				parts = append(parts, fmt.Sprintf("extra %d joint(s): %s", len(extra), summarizeNames(extra, 5)))
			}
			validation.Issues = append(validation.Issues, AnimGraphIssue{
				Severity: "error",
				Code:     "skeleton-mismatch",
				Clip:     c.ID,
				Message:  fmt.Sprintf("clip %q skeleton does not match reference %q (%s)", c.ID, refClipID, strings.Join(parts, "; ")),
			})
		}

		// Loop continuity for cyclic clips.
		if c.Cyclic && c.LoopError > loopTol {
			validation.Issues = append(validation.Issues, AnimGraphIssue{
				Severity: "error",
				Code:     "loop-discontinuity",
				Clip:     c.ID,
				Message:  fmt.Sprintf("cyclic clip %q (%s) has start-to-end pose error %.4f > tolerance %.4f (rot %.2f deg, pos %.4f m)", c.ID, c.Role, c.LoopError, loopTol, c.LoopRotErrorDeg, c.LoopPosError),
			})
		}

		// Track locomotion root-motion parity.
		switch c.Role {
		case "walk", "run", "sprint", "strafe_l", "strafe_r":
			if c.HasRootMotion {
				rmLocomotion = append(rmLocomotion, c.ID)
			} else {
				inPlaceLocomotion = append(inPlaceLocomotion, c.ID)
			}
		}
	}

	if len(rmLocomotion) > 0 && len(inPlaceLocomotion) > 0 {
		slices.Sort(rmLocomotion)
		slices.Sort(inPlaceLocomotion)
		validation.Issues = append(validation.Issues, AnimGraphIssue{
			Severity: "warning",
			Code:     "root-motion-parity",
			Message:  fmt.Sprintf("mixed root-motion and in-place locomotion clips: root-motion=[%s], in-place=[%s]", strings.Join(rmLocomotion, ", "), strings.Join(inPlaceLocomotion, ", ")),
		})
	}

	// Deterministic issue ordering: errors first, then warnings, then code, clip, message.
	slices.SortStableFunc(validation.Issues, func(a, b AnimGraphIssue) int {
		if c := cmp.Compare(issueSeverityRank(a.Severity), issueSeverityRank(b.Severity)); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Code, b.Code); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Clip, b.Clip); c != 0 {
			return c
		}
		return cmp.Compare(a.Message, b.Message)
	})
	for _, iss := range validation.Issues {
		if iss.Severity == "error" {
			validation.ErrorCount++
		} else {
			validation.WarningCount++
		}
	}
	validation.Valid = validation.ErrorCount == 0

	// Build bone masks from the reference rig.
	boneMasks := buildAnimGraphBoneMasks(refDoc, refRig, refBones)

	// Build state machine, blend spaces, parameters and transitions.
	params := buildAnimGraphParameters(tmpl)
	blendSpaces, states, transitions, entry := buildAnimGraphMachine(clips, tmpl)
	params = declareStateParameters(params, transitions)

	return AnimGraphDocument{
		Version:     1,
		Template:    tmpl,
		Entry:       entry,
		Parameters:  params,
		BoneMasks:   boneMasks,
		BlendSpaces: blendSpaces,
		States:      states,
		Transitions: transitions,
		Clips:       clips,
		Validation:  validation,
	}, nil
}

func inspectSingleClip(
	doc *gltf.Document,
	rig *anim3d.Rig,
	rp *animclipedit.RigPose,
	chainJoints map[int]bool,
	hipsIdx int,
	ai int,
	id, clipName, sourceFile, role string,
	cyclic bool,
	loopTol float64,
) (AnimGraphClipAudit, error) {
	audit := AnimGraphClipAudit{
		ID:         id,
		ClipName:   clipName,
		SourceFile: sourceFile,
		Role:       role,
		Cyclic:     cyclic,
		BoneNames:  []string{},
	}

	if rig != nil && rig.JointCount() > 0 {
		audit.JointCount = rig.JointCount()
		seen := make(map[string]bool, rig.JointCount())
		for i := range rig.JointCount() {
			name := rig.BoneName(i)
			if name == "" {
				name = fmt.Sprintf("joint_%d", i)
			}
			if !seen[name] {
				seen[name] = true
				audit.BoneNames = append(audit.BoneNames, name)
			}
		}
	} else {
		seen := map[string]bool{}
		for _, ch := range doc.Animations[ai].Channels {
			if ch.TargetNode >= 0 && ch.TargetNode < len(doc.Nodes) {
				name := doc.Nodes[ch.TargetNode].Name
				if name == "" {
					name = fmt.Sprintf("node_%d", ch.TargetNode)
				}
				if !seen[name] {
					seen[name] = true
					audit.BoneNames = append(audit.BoneNames, name)
				}
			}
		}
		audit.JointCount = len(audit.BoneNames)
	}
	slices.Sort(audit.BoneNames)

	// Extract embedded gameplay events.
	if srcClip, err := anim3d.ClipFromGLTF(doc, ai); err == nil && len(srcClip.Events) > 0 {
		events := make([]animcore.GaitEvent, 0, len(srcClip.Events))
		for _, ev := range srcClip.Events {
			events = append(events, animcore.GaitEvent{
				Time:    animcore.R6(float64(ev.Time)),
				Name:    ev.Name,
				Payload: ev.Payload,
			})
		}
		slices.SortStableFunc(events, func(a, b animcore.GaitEvent) int {
			if c := cmp.Compare(a.Time, b.Time); c != 0 {
				return c
			}
			if c := cmp.Compare(a.Name, b.Name); c != 0 {
				return c
			}
			return cmp.Compare(a.Payload, b.Payload)
		})
		audit.Events = events
	}

	player, err := anim3d.NewPlayer(doc)
	if err == nil {
		err = player.Play(ai)
	}
	if err != nil {
		return audit, err
	}
	player.SetLoop(false)
	dur := player.Duration().Seconds()
	audit.Duration = animcore.R6(dur)

	if dur <= 0 {
		audit.SeamlessLoop = !cyclic
		return audit, nil
	}

	// Sample start (t=0) and end (t=dur) poses.
	player.Seek(0)
	first := slices.Clone(player.LocalTransforms())
	player.Seek(time.Duration(math.Round(dur * float64(time.Second))))
	last := slices.Clone(player.LocalTransforms())

	var maxRotDeg, maxPosErr, maxLoopErr float64
	if rp != nil && len(first) == len(last) && len(first) > 0 {
		// Compare rig joints (using node indices from rig if LocalTransforms is node-indexed,
		// or joint indices if LocalTransforms is bone-indexed).
		n := len(first)
		isRigSized := n == rig.JointCount()
		for j := range n {
			if isRigSized && chainJoints[j] {
				continue
			}
			rotDeg := animbvh.QuatAngle(first[j].Rot.Inverse().Mul(last[j].Rot))
			rotRad := rotDeg * math.Pi / 180
			d := last[j].Pos.Sub(first[j].Pos)
			if isRigSized && (rp.Parents[j] < 0 || j == hipsIdx) {
				d.X, d.Z = 0, 0
			} else if !isRigSized && j == hipsIdx {
				d.X, d.Z = 0, 0
			}
			posErr := float64(d.Len())
			jointErr := max(rotRad, posErr)
			if rotDeg > maxRotDeg {
				maxRotDeg = rotDeg
			}
			if posErr > maxPosErr {
				maxPosErr = posErr
			}
			if jointErr > maxLoopErr {
				maxLoopErr = jointErr
			}
		}

		// Measure root / hips displacement in model space when rig-sized.
		if hipsIdx >= 0 && hipsIdx < n {
			var disp math3d.Vec3
			if isRigSized {
				gFirst := rp.Globals(first)
				gLast := rp.Globals(last)
				disp = gLast[hipsIdx].Pos.Sub(gFirst[hipsIdx].Pos)
			} else {
				disp = last[hipsIdx].Pos.Sub(first[hipsIdx].Pos)
			}
			audit.RootDisplacement = [3]float64{animcore.R6(float64(disp.X)), animcore.R6(float64(disp.Y)), animcore.R6(float64(disp.Z))}
			horizDist := math.Hypot(float64(disp.X), float64(disp.Z))
			audit.RootSpeed = animcore.R6(horizDist / dur)
			audit.HasRootMotion = horizDist > 0.05 || audit.RootSpeed > 0.1
		}
	} else if len(first) == len(last) && len(first) > 0 {
		// Unskinned document: compare all animated node transforms.
		for j := range first {
			rotDeg := animbvh.QuatAngle(first[j].Rot.Inverse().Mul(last[j].Rot))
			rotRad := rotDeg * math.Pi / 180
			posErr := float64(last[j].Pos.Sub(first[j].Pos).Len())
			jointErr := max(rotRad, posErr)
			if rotDeg > maxRotDeg {
				maxRotDeg = rotDeg
			}
			if posErr > maxPosErr {
				maxPosErr = posErr
			}
			if jointErr > maxLoopErr {
				maxLoopErr = jointErr
			}
		}
	}

	audit.LoopError = animcore.R6(maxLoopErr)
	audit.LoopRotErrorDeg = animcore.R6(maxRotDeg)
	audit.LoopPosError = animcore.R6(maxPosErr)
	audit.SeamlessLoop = audit.LoopError <= loopTol
	return audit, nil
}

func buildAnimGraphBoneMasks(doc *gltf.Document, rig *anim3d.Rig, refBones []string) map[string][]string {
	masks := map[string][]string{
		"full_body": slices.Clone(refBones),
	}
	if doc != nil && rig != nil && rig.JointCount() > 0 {
		if _, names, err := animcore.ResolveBoneMask(doc, rig, nil, "upper_body", true); err == nil && len(names) > 0 {
			sorted := slices.Clone(names)
			slices.Sort(sorted)
			masks["upper_body"] = sorted
		}
	}
	return masks
}

func buildAnimGraphParameters(tmpl string) []AnimGraphParameter {
	switch tmpl {
	case AnimGraphTemplateLocomotion:
		return []AnimGraphParameter{
			{Name: "speed", Type: "float", Default: 0.0},
			{Name: "strafe", Type: "float", Default: 0.0},
			{Name: "grounded", Type: "bool", Default: true},
			{Name: "crouching", Type: "bool", Default: false},
		}
	case AnimGraphTemplateCombat:
		return []AnimGraphParameter{
			{Name: "speed", Type: "float", Default: 0.0},
			{Name: "blocking", Type: "bool", Default: false},
			{Name: "attack", Type: "trigger", Default: false},
			{Name: "dodge", Type: "trigger", Default: false},
			{Name: "hit", Type: "trigger", Default: false},
			{Name: "dead", Type: "bool", Default: false},
		}
	default: // full
		return []AnimGraphParameter{
			{Name: "speed", Type: "float", Default: 0.0},
			{Name: "strafe", Type: "float", Default: 0.0},
			{Name: "grounded", Type: "bool", Default: true},
			{Name: "crouching", Type: "bool", Default: false},
			{Name: "blocking", Type: "bool", Default: false},
			{Name: "attack", Type: "trigger", Default: false},
			{Name: "dodge", Type: "trigger", Default: false},
			{Name: "hit", Type: "trigger", Default: false},
			{Name: "dead", Type: "bool", Default: false},
		}
	}
}

// declareStateParameters adds the parameters only some clip sets need, climbing for a climb state and interact for an interact state, when a transition reads them and the template does not declare them.
func declareStateParameters(params []AnimGraphParameter, transitions []AnimGraphTransition) []AnimGraphParameter {
	extra := []AnimGraphParameter{{Name: "climbing", Type: "bool", Default: false}, {Name: "interact", Type: "trigger", Default: false}}
	for _, p := range extra {
		if slices.ContainsFunc(params, func(q AnimGraphParameter) bool { return q.Name == p.Name }) {
			continue
		}
		if slices.ContainsFunc(transitions, func(t AnimGraphTransition) bool { return strings.TrimPrefix(t.Condition, "!") == p.Name }) {
			params = append(params, p)
		}
	}
	return params
}

func roleAllowedInTemplate(role, tmpl string) bool {
	switch tmpl {
	case AnimGraphTemplateLocomotion:
		switch role {
		case "idle", "idle_alt", "walk", "run", "sprint", "strafe_l", "strafe_r", "crouch", "jump", "fall", "land", "climb":
			return true
		default:
			return false
		}
	case AnimGraphTemplateCombat:
		switch role {
		case "idle", "attack", "attack1", "attack2", "cast", "dodge", "block", "hit", "death":
			return true
		default:
			return false
		}
	default:
		return true
	}
}

type roleStateSpec struct {
	loop          bool
	blendSec      float64
	exitTime      float64
	interruptible bool
	boneMask      string
}

func specForRole(role string) roleStateSpec {
	switch role {
	case "idle", "idle_alt":
		return roleStateSpec{loop: true, blendSec: 0.18, interruptible: true, boneMask: "full_body"}
	case "crouch":
		return roleStateSpec{loop: true, blendSec: 0.20, interruptible: true, boneMask: "full_body"}
	case "climb":
		return roleStateSpec{loop: true, blendSec: 0.20, interruptible: true, boneMask: "full_body"}
	case "jump":
		return roleStateSpec{loop: false, blendSec: 0.10, exitTime: 0.90, interruptible: true, boneMask: "full_body"}
	case "fall":
		return roleStateSpec{loop: true, blendSec: 0.10, interruptible: true, boneMask: "full_body"}
	case "land":
		return roleStateSpec{loop: false, blendSec: 0.08, exitTime: 0.85, interruptible: true, boneMask: "full_body"}
	case "attack", "attack1", "attack2":
		return roleStateSpec{loop: false, blendSec: 0.08, exitTime: 0.85, interruptible: false, boneMask: "full_body"}
	case "cast":
		return roleStateSpec{loop: false, blendSec: 0.10, exitTime: 0.85, interruptible: true, boneMask: "upper_body"}
	case "dodge":
		return roleStateSpec{loop: false, blendSec: 0.08, exitTime: 0.85, interruptible: false, boneMask: "full_body"}
	case "block":
		return roleStateSpec{loop: true, blendSec: 0.10, interruptible: true, boneMask: "upper_body"}
	case "hit":
		return roleStateSpec{loop: false, blendSec: 0.06, exitTime: 0.85, interruptible: false, boneMask: "full_body"}
	case "interact":
		return roleStateSpec{loop: false, blendSec: 0.15, exitTime: 0.90, interruptible: true, boneMask: "upper_body"}
	case "death":
		return roleStateSpec{loop: false, blendSec: 0.12, exitTime: 1.0, interruptible: false, boneMask: "full_body"}
	default:
		return roleStateSpec{loop: false, blendSec: 0.15, exitTime: 0.90, interruptible: true, boneMask: "full_body"}
	}
}

func buildAnimGraphMachine(clips []AnimGraphClipAudit, tmpl string) ([]AnimGraphBlendSpace, []AnimGraphState, []AnimGraphTransition, string) {
	byRole := map[string]*AnimGraphClipAudit{}
	var customClips []AnimGraphClipAudit
	for i := range clips {
		c := clips[i]
		if !roleAllowedInTemplate(c.Role, tmpl) {
			continue
		}
		if c.Role == "custom" {
			customClips = append(customClips, c)
			continue
		}
		if _, exists := byRole[c.Role]; !exists {
			cc := c
			byRole[c.Role] = &cc
		}
	}

	var blendSpaces []AnimGraphBlendSpace
	var states []AnimGraphState
	hasState := map[string]bool{}
	entry := ""

	// Locomotion blend space (1D or 2D) when locomotion clips are present in full/locomotion templates.
	if tmpl != AnimGraphTemplateCombat {
		locoRoles := []string{"idle", "walk", "run", "sprint"}
		var fwdClips []*AnimGraphClipAudit
		for _, r := range locoRoles {
			if c, ok := byRole[r]; ok {
				fwdClips = append(fwdClips, c)
			}
		}
		strafeL := byRole["strafe_l"]
		strafeR := byRole["strafe_r"]
		hasStrafe := strafeL != nil || strafeR != nil

		if len(fwdClips) >= 2 || hasStrafe || (len(fwdClips) == 1 && fwdClips[0].Role != "idle") {
			bsName := "locomotion_blend"
			if hasStrafe {
				var samples []AnimGraphBlendSample
				for _, c := range fwdClips {
					y := speedForBlendSample(c)
					samples = append(samples, AnimGraphBlendSample{
						Clip: c.ID,
						Role: c.Role,
						X:    0,
						Y:    animcore.R6(y),
					})
				}
				if strafeL != nil {
					samples = append(samples, AnimGraphBlendSample{
						Clip: strafeL.ID,
						Role: strafeL.Role,
						X:    -1,
						Y:    animcore.R6(speedForBlendSample(strafeL)),
					})
				}
				if strafeR != nil {
					samples = append(samples, AnimGraphBlendSample{
						Clip: strafeR.ID,
						Role: strafeR.Role,
						X:    1,
						Y:    animcore.R6(speedForBlendSample(strafeR)),
					})
				}
				slices.SortStableFunc(samples, func(a, b AnimGraphBlendSample) int {
					if c := cmp.Compare(a.Y, b.Y); c != 0 {
						return c
					}
					if c := cmp.Compare(a.X, b.X); c != 0 {
						return c
					}
					return cmp.Compare(a.Clip, b.Clip)
				})
				blendSpaces = append(blendSpaces, AnimGraphBlendSpace{
					Name:    bsName,
					Type:    "2d",
					ParamX:  "strafe",
					ParamY:  "speed",
					Samples: samples,
				})
			} else {
				var samples []AnimGraphBlendSample
				for _, c := range fwdClips {
					th := speedForBlendSample(c)
					samples = append(samples, AnimGraphBlendSample{
						Clip:      c.ID,
						Role:      c.Role,
						Threshold: animcore.R6(th),
					})
				}
				slices.SortStableFunc(samples, func(a, b AnimGraphBlendSample) int {
					if c := cmp.Compare(a.Threshold, b.Threshold); c != 0 {
						return c
					}
					return cmp.Compare(a.Clip, b.Clip)
				})
				blendSpaces = append(blendSpaces, AnimGraphBlendSpace{
					Name:    bsName,
					Type:    "1d",
					Param:   "speed",
					Samples: samples,
				})
			}

			states = append(states, AnimGraphState{
				Name:          "locomotion",
				Kind:          "blendspace",
				BlendSpace:    bsName,
				Role:          "locomotion",
				Loop:          true,
				BlendSec:      0.15,
				Interruptible: true,
				BoneMask:      "full_body",
			})
			hasState["locomotion"] = true
			entry = "locomotion"
		} else if idle, ok := byRole["idle"]; ok {
			sp := specForRole("idle")
			states = append(states, AnimGraphState{
				Name:          "idle",
				Kind:          "clip",
				Clip:          idle.ID,
				Role:          "idle",
				Loop:          sp.loop,
				BlendSec:      sp.blendSec,
				Interruptible: sp.interruptible,
				BoneMask:      sp.boneMask,
				Duration:      idle.Duration,
				Events:        idle.Events,
			})
			hasState["idle"] = true
			entry = "idle"
		}
	} else if idle, ok := byRole["idle"]; ok {
		sp := specForRole("idle")
		states = append(states, AnimGraphState{
			Name:          "idle",
			Kind:          "clip",
			Clip:          idle.ID,
			Role:          "idle",
			Loop:          sp.loop,
			BlendSec:      sp.blendSec,
			Interruptible: sp.interruptible,
			BoneMask:      sp.boneMask,
			Duration:      idle.Duration,
			Events:        idle.Events,
		})
		hasState["idle"] = true
		entry = "idle"
	}

	// Add non-locomotion action / combat / movement states in canonical deterministic order.
	stateRoles := []string{
		"idle_alt", "crouch", "jump", "fall", "land", "climb",
		"attack", "attack1", "attack2", "cast", "dodge", "block", "hit", "interact", "death",
	}
	for _, r := range stateRoles {
		c, ok := byRole[r]
		if !ok {
			continue
		}
		sp := specForRole(r)
		states = append(states, AnimGraphState{
			Name:          r,
			Kind:          "clip",
			Clip:          c.ID,
			Role:          r,
			Loop:          sp.loop,
			BlendSec:      sp.blendSec,
			ExitTime:      sp.exitTime,
			Interruptible: sp.interruptible,
			BoneMask:      sp.boneMask,
			Duration:      c.Duration,
			Events:        c.Events,
		})
		hasState[r] = true
		if entry == "" && r != "death" {
			entry = r
		}
	}

	// Include any custom clips as standalone states in full template (or if no canonical clips existed).
	slices.SortStableFunc(customClips, func(a, b AnimGraphClipAudit) int {
		return cmp.Compare(a.ID, b.ID)
	})
	for _, c := range customClips {
		if hasState[c.ID] {
			continue
		}
		sp := specForRole("custom")
		states = append(states, AnimGraphState{
			Name:          c.ID,
			Kind:          "clip",
			Clip:          c.ID,
			Role:          "custom",
			Loop:          c.Cyclic,
			BlendSec:      sp.blendSec,
			ExitTime:      sp.exitTime,
			Interruptible: sp.interruptible,
			BoneMask:      sp.boneMask,
			Duration:      c.Duration,
			Events:        c.Events,
		})
		hasState[c.ID] = true
		if entry == "" {
			entry = c.ID
		}
	}

	if entry == "" && len(states) > 0 {
		entry = states[0].Name
	}

	// Wire transitions.
	var transitions []AnimGraphTransition
	base := entry
	if hasState["locomotion"] {
		base = "locomotion"
	} else if hasState["idle"] {
		base = "idle"
	}

	if base != "" {
		if hasState["idle_alt"] && base != "idle_alt" {
			transitions = append(transitions,
				AnimGraphTransition{From: base, To: "idle_alt", Condition: "speed == 0", BlendSec: 0.25, HasExitTime: true, ExitTime: 1.0, Priority: 5},
				AnimGraphTransition{From: "idle_alt", To: base, Condition: "speed > 0.05", BlendSec: 0.15, HasExitTime: false, Priority: 20},
			)
		}
		if hasState["crouch"] && base != "crouch" {
			transitions = append(transitions,
				AnimGraphTransition{From: base, To: "crouch", Condition: "crouching", BlendSec: 0.20, HasExitTime: false, Priority: 40},
				AnimGraphTransition{From: "crouch", To: base, Condition: "!crouching", BlendSec: 0.20, HasExitTime: false, Priority: 10},
			)
		}
		if hasState["jump"] && base != "jump" {
			transitions = append(transitions,
				AnimGraphTransition{From: base, To: "jump", Condition: "!grounded", BlendSec: 0.10, HasExitTime: false, Priority: 50},
			)
			if hasState["fall"] {
				transitions = append(transitions,
					AnimGraphTransition{From: "jump", To: "fall", Condition: "!grounded", BlendSec: 0.10, HasExitTime: true, ExitTime: 0.85, Priority: 30},
				)
				if hasState["land"] {
					transitions = append(transitions,
						AnimGraphTransition{From: "fall", To: "land", Condition: "grounded", BlendSec: 0.08, HasExitTime: false, Priority: 30},
						AnimGraphTransition{From: "land", To: base, Condition: "grounded", BlendSec: 0.12, HasExitTime: true, ExitTime: 0.85, Priority: 10},
					)
				} else {
					transitions = append(transitions,
						AnimGraphTransition{From: "fall", To: base, Condition: "grounded", BlendSec: 0.12, HasExitTime: false, Priority: 10},
					)
				}
			} else {
				transitions = append(transitions,
					AnimGraphTransition{From: "jump", To: base, Condition: "grounded", BlendSec: 0.12, HasExitTime: true, ExitTime: 0.90, Priority: 10},
				)
			}
		} else if hasState["fall"] && base != "fall" {
			transitions = append(transitions,
				AnimGraphTransition{From: base, To: "fall", Condition: "!grounded", BlendSec: 0.10, HasExitTime: false, Priority: 50},
				AnimGraphTransition{From: "fall", To: base, Condition: "grounded", BlendSec: 0.12, HasExitTime: false, Priority: 10},
			)
		}
		if hasState["climb"] && base != "climb" {
			transitions = append(transitions,
				AnimGraphTransition{From: base, To: "climb", Condition: "climbing", BlendSec: 0.20, HasExitTime: false, Priority: 40},
				AnimGraphTransition{From: "climb", To: base, Condition: "!climbing", BlendSec: 0.20, HasExitTime: false, Priority: 10},
			)
		}
		if hasState["interact"] && base != "interact" {
			transitions = append(transitions,
				AnimGraphTransition{From: base, To: "interact", Condition: "interact", BlendSec: 0.15, HasExitTime: false, Priority: 40},
				AnimGraphTransition{From: "interact", To: base, Condition: "", BlendSec: 0.15, HasExitTime: true, ExitTime: 0.90, Priority: 10},
			)
		}
		if hasState["block"] && base != "block" {
			transitions = append(transitions,
				AnimGraphTransition{From: base, To: "block", Condition: "blocking", BlendSec: 0.10, HasExitTime: false, Priority: 60},
				AnimGraphTransition{From: "block", To: base, Condition: "!blocking", BlendSec: 0.12, HasExitTime: false, Priority: 10},
			)
		}
		if hasState["attack"] && base != "attack" {
			transitions = append(transitions,
				AnimGraphTransition{From: base, To: "attack", Condition: "attack", BlendSec: 0.08, HasExitTime: false, Priority: 70},
				AnimGraphTransition{From: "attack", To: base, Condition: "", BlendSec: 0.12, HasExitTime: true, ExitTime: 0.85, Priority: 10},
			)
		}
		if hasState["attack1"] && base != "attack1" {
			transitions = append(transitions,
				AnimGraphTransition{From: base, To: "attack1", Condition: "attack", BlendSec: 0.08, HasExitTime: false, Priority: 70},
				AnimGraphTransition{From: "attack1", To: base, Condition: "", BlendSec: 0.12, HasExitTime: true, ExitTime: 0.85, Priority: 10},
			)
			if hasState["attack2"] {
				transitions = append(transitions,
					AnimGraphTransition{From: "attack1", To: "attack2", Condition: "attack", BlendSec: 0.08, HasExitTime: true, ExitTime: 0.65, Priority: 75},
					AnimGraphTransition{From: "attack2", To: base, Condition: "", BlendSec: 0.12, HasExitTime: true, ExitTime: 0.85, Priority: 10},
				)
			}
		} else if hasState["attack2"] && base != "attack2" {
			transitions = append(transitions,
				AnimGraphTransition{From: base, To: "attack2", Condition: "attack", BlendSec: 0.08, HasExitTime: false, Priority: 70},
				AnimGraphTransition{From: "attack2", To: base, Condition: "", BlendSec: 0.12, HasExitTime: true, ExitTime: 0.85, Priority: 10},
			)
		}
		if hasState["cast"] && base != "cast" {
			transitions = append(transitions,
				AnimGraphTransition{From: base, To: "cast", Condition: "attack", BlendSec: 0.10, HasExitTime: false, Priority: 65},
				AnimGraphTransition{From: "cast", To: base, Condition: "", BlendSec: 0.15, HasExitTime: true, ExitTime: 0.85, Priority: 10},
			)
		}
		if hasState["dodge"] && base != "dodge" {
			transitions = append(transitions,
				AnimGraphTransition{From: base, To: "dodge", Condition: "dodge", BlendSec: 0.08, HasExitTime: false, Priority: 80},
				AnimGraphTransition{From: "dodge", To: base, Condition: "", BlendSec: 0.12, HasExitTime: true, ExitTime: 0.85, Priority: 10},
			)
		}
		if hasState["hit"] && base != "hit" {
			transitions = append(transitions,
				AnimGraphTransition{From: "*", To: "hit", Condition: "hit", BlendSec: 0.06, HasExitTime: false, Priority: 90},
				AnimGraphTransition{From: "hit", To: base, Condition: "", BlendSec: 0.12, HasExitTime: true, ExitTime: 0.85, Priority: 10},
			)
		}
		if hasState["death"] && base != "death" {
			transitions = append(transitions,
				AnimGraphTransition{From: "*", To: "death", Condition: "dead", BlendSec: 0.12, HasExitTime: false, Priority: 100},
			)
		}
	}

	slices.SortStableFunc(transitions, func(a, b AnimGraphTransition) int {
		if c := cmp.Compare(b.Priority, a.Priority); c != 0 {
			return c
		}
		if c := cmp.Compare(a.From, b.From); c != 0 {
			return c
		}
		if c := cmp.Compare(a.To, b.To); c != 0 {
			return c
		}
		return cmp.Compare(a.Condition, b.Condition)
	})

	return blendSpaces, states, transitions, entry
}

func speedForBlendSample(c *AnimGraphClipAudit) float64 {
	if c.Role == "idle" {
		return 0
	}
	if c.RootSpeed > 0.05 {
		return c.RootSpeed
	}
	return defaultRoleSpeed(c.Role)
}

func issueSeverityRank(sev string) int {
	if sev == "error" {
		return 0
	}
	return 1
}

func summarizeNames(names []string, limit int) string {
	if len(names) <= limit {
		return strings.Join(names, ", ")
	}
	return fmt.Sprintf("%s (+%d more)", strings.Join(names[:limit], ", "), len(names)-limit)
}

// FormatAnimGraphMermaid renders doc as a deterministic Mermaid stateDiagram-v2 diagram.
func FormatAnimGraphMermaid(doc AnimGraphDocument) string {
	var b strings.Builder
	b.WriteString("stateDiagram-v2\n")
	if doc.Entry != "" {
		fmt.Fprintf(&b, "    [*] --> %s\n", mermaidID(doc.Entry))
	}

	bsMap := make(map[string]AnimGraphBlendSpace, len(doc.BlendSpaces))
	for _, bs := range doc.BlendSpaces {
		bsMap[bs.Name] = bs
	}

	hasAnyFrom := false
	for _, tr := range doc.Transitions {
		if tr.From == "*" {
			hasAnyFrom = true
			break
		}
	}
	if hasAnyFrom {
		b.WriteString("    state \"Any State\" as any_state\n")
	}

	hasDeath := false
	for _, st := range doc.States {
		id := mermaidID(st.Name)
		if st.Name == "death" {
			hasDeath = true
		}
		if st.Kind == "blendspace" {
			if bs, ok := bsMap[st.BlendSpace]; ok {
				var clipNames []string
				for _, s := range bs.Samples {
					clipNames = append(clipNames, s.Clip)
				}
				fmt.Fprintf(&b, "    state \"%s (blend%s: %s)\" as %s\n", st.Name, bs.Type, strings.Join(clipNames, ", "), id)
				continue
			}
		}
		if st.BoneMask != "" && st.BoneMask != "full_body" {
			fmt.Fprintf(&b, "    state \"%s [%s]\" as %s\n", st.Name, st.BoneMask, id)
		}
	}

	for _, tr := range doc.Transitions {
		from := mermaidID(tr.From)
		if tr.From == "*" {
			from = "any_state"
		}
		to := mermaidID(tr.To)
		var labelParts []string
		if tr.Condition != "" {
			labelParts = append(labelParts, tr.Condition)
		}
		if tr.HasExitTime {
			labelParts = append(labelParts, fmt.Sprintf("exit %.2f", tr.ExitTime))
		}
		labelParts = append(labelParts, fmt.Sprintf("%.2fs", tr.BlendSec))
		fmt.Fprintf(&b, "    %s --> %s : %s\n", from, to, strings.Join(labelParts, " | "))
	}

	if hasDeath {
		b.WriteString("    death --> [*]\n")
	}
	return b.String()
}

func mermaidID(name string) string {
	if name == "" {
		return "state"
	}
	var b strings.Builder
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}
