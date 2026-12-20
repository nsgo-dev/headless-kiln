package collision

import (
	"errors"
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"math"
	"strings"
)

const (
	// RagdollVersion is the schema version written to *.ragdoll.yaml and JSON reports.
	RagdollVersion = 1
	// DefaultRagdollMass is the default total character mass in kilograms.
	DefaultRagdollMass = 70.0
)

// Joint constraint types inferred for ragdoll joints.
const (
	JointConeTwist = "cone-twist"
	JointHinge     = "hinge"
)

// BoneRole classifies a skeleton bone into an anatomical role for collider shape selection, segment mass distribution and joint angular limits.
type BoneRole string

const (
	RoleHips     BoneRole = "hips"
	RoleSpine    BoneRole = "spine"
	RoleChest    BoneRole = "chest"
	RoleNeck     BoneRole = "neck"
	RoleHead     BoneRole = "head"
	RoleShoulder BoneRole = "shoulder"
	RoleUpperArm BoneRole = "upper_arm"
	RoleLowerArm BoneRole = "lower_arm"
	RoleHand     BoneRole = "hand"
	RoleUpperLeg BoneRole = "upper_leg"
	RoleLowerLeg BoneRole = "lower_leg"
	RoleFoot     BoneRole = "foot"
	RoleToe      BoneRole = "toe"
	RoleTail     BoneRole = "tail"
	RoleGeneric  BoneRole = "generic"
)

// RagdollBone is one bone of a rigged skeleton passed to BuildRagdoll: its name, parent bone name (empty for root), rest-pose joint world position and the rest-pose world positions of the vertices weighted primarily to it.
type RagdollBone struct {
	Name     string
	Parent   string
	JointPos cadcore.Vec3
	Points   []cadcore.Vec3
}

// RagdollOptions configures BuildRagdoll.
type RagdollOptions struct {
	// TotalMass is the character's total mass in kilograms; zero uses DefaultRagdollMass.
	TotalMass float64
}

// RagdollBody is one rigid body collider fitted to a skeleton bone.
type RagdollBody struct {
	Bone        string      `json:"bone" yaml:"bone"`
	Role        BoneRole    `json:"role" yaml:"role"`
	Shape       Kind        `json:"shape" yaml:"shape"`
	Center      [3]float64  `json:"center" yaml:"center"`
	Rotation    [4]float64  `json:"rotation" yaml:"rotation"`
	Radius      float64     `json:"radius,omitempty" yaml:"radius,omitempty"`
	Height      float64     `json:"height,omitempty" yaml:"height,omitempty"`
	HalfExtents *[3]float64 `json:"halfExtents,omitempty" yaml:"halfExtents,omitempty"`
	Axis        [3]float64  `json:"axis" yaml:"axis"`
	Mass        float64     `json:"mass" yaml:"mass"`

	shape Shape
}

// FittedShape returns the underlying world-space collider Shape fitted to this bone.
func (b RagdollBody) FittedShape() Shape { return b.shape }

// RagdollJoint is an anatomical physics constraint connecting a parent and child ragdoll body.
type RagdollJoint struct {
	Parent       string     `json:"parent" yaml:"parent"`
	Child        string     `json:"child" yaml:"child"`
	Role         BoneRole   `json:"role" yaml:"role"`
	Type         string     `json:"type" yaml:"type"`
	Anchor       [3]float64 `json:"anchor" yaml:"anchor"`
	ParentAnchor [3]float64 `json:"parentAnchor" yaml:"parentAnchor"`
	ChildAnchor  [3]float64 `json:"childAnchor" yaml:"childAnchor"`
	Axis         [3]float64 `json:"axis" yaml:"axis"`
	Swing1Deg    float64    `json:"swing1Deg" yaml:"swing1Deg"`
	Swing2Deg    float64    `json:"swing2Deg" yaml:"swing2Deg"`
	TwistMinDeg  float64    `json:"twistMinDeg" yaml:"twistMinDeg"`
	TwistMaxDeg  float64    `json:"twistMaxDeg" yaml:"twistMaxDeg"`
	// Bend is a hinge's signed range about Axis, counted from the rest pose, with positive angles flexing the joint (a knee's shin swinging back, an elbow's forearm forward). Rigs written before it leave it out, and their hinges turn by Swing1Deg either way.
	Bend *HingeRange `json:"bend,omitempty" yaml:"bend,omitempty"`
}

// HingeRange is a hinge's signed angular range in degrees.
type HingeRange struct {
	MinDeg float64 `json:"minDeg" yaml:"minDeg"`
	MaxDeg float64 `json:"maxDeg" yaml:"maxDeg"`
}

// HingeLimitsDeg returns the signed range a hinge turns about Axis from the rest pose: Bend when the rig records it, else Swing1Deg either way.
func (j RagdollJoint) HingeLimitsDeg() (minDeg, maxDeg float64) {
	if j.Bend != nil {
		return j.Bend.MinDeg, j.Bend.MaxDeg
	}
	return -j.Swing1Deg, j.Swing1Deg
}

// Ragdoll is a complete per-bone ragdoll physics rig: fitted colliders, mass distribution, anatomical joint constraints and adjacent self-collision ignore pairs.
type Ragdoll struct {
	Version      int            `json:"version" yaml:"version"`
	TotalMass    float64        `json:"totalMass" yaml:"totalMass"`
	Bodies       []RagdollBody  `json:"bodies" yaml:"bodies"`
	Joints       []RagdollJoint `json:"joints" yaml:"joints"`
	IgnorePairs  [][2]string    `json:"ignorePairs" yaml:"ignorePairs"`
	SkippedBones []string       `json:"skippedBones,omitempty" yaml:"skippedBones,omitempty"`
}

// ClassifyBoneRole maps a humanoid or quadruped bone name to its anatomical BoneRole.
func ClassifyBoneRole(name string) BoneRole {
	s := strings.ToLower(strings.TrimSpace(name))
	for _, prefix := range []string{"mixamorig:", "mixamorig_", "bip01_", "bip01 ", "def-", "def_", "org-", "org_", "mch-", "mch_", "j_bip_", "bone_"} {
		s = strings.TrimPrefix(s, prefix)
	}
	compact := strings.NewReplacer("_", "", "-", "", ".", "", " ", "", ":", "").Replace(s)

	switch {
	case hasAny(compact, "shoulder", "clavicle", "collar", "scapula"):
		return RoleShoulder
	case hasAny(compact, "upperarm", "bicep", "humerus"):
		return RoleUpperArm
	case hasAny(compact, "lowerarm", "forearm", "elbow", "ulna", "radius"):
		return RoleLowerArm
	case hasAny(compact, "hand", "wrist", "palm"):
		return RoleHand
	case hasAny(compact, "upperleg", "thigh", "femur"):
		return RoleUpperLeg
	case hasAny(compact, "lowerleg", "shin", "calf", "knee", "tibia", "fibula", "hock"):
		return RoleLowerLeg
	case hasAny(compact, "toe", "toes"):
		return RoleToe
	case hasAny(compact, "foot", "ankle", "paw", "hoof"):
		return RoleFoot
	case hasAny(compact, "hips", "pelvis"):
		return RoleHips
	case hasAny(compact, "chest", "thorax", "spine2", "spine02", "spine3", "spine03"):
		return RoleChest
	case hasAny(compact, "spine", "abdomen", "waist", "torso"):
		return RoleSpine
	case hasAny(compact, "neck"):
		return RoleNeck
	case hasAny(compact, "head", "skull", "cranium"):
		return RoleHead
	case hasAny(compact, "tail"):
		return RoleTail
	case hasAny(compact, "arm"):
		return RoleUpperArm
	case hasAny(compact, "leg"):
		return RoleUpperLeg
	default:
		return RoleGeneric
	}
}

func hasAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// ragdollShapeKind chooses the collider primitive for an anatomical role:
// sphere for head, box for hips/chest/feet/toes, and capsule for limbs/spine/neck/tail.
func ragdollShapeKind(role BoneRole) Kind {
	switch role {
	case RoleHead:
		return Sphere
	case RoleHips, RoleChest, RoleFoot, RoleToe:
		return Box
	default:
		return Capsule
	}
}

// ragdollMassWeight returns the anthropometric relative mass weight for a bone role
// (based on Dempster/Winter body-segment proportions, normalized across present bodies).
func ragdollMassWeight(role BoneRole) float64 {
	switch role {
	case RoleHips:
		return 0.140
	case RoleSpine:
		return 0.130
	case RoleChest:
		return 0.180
	case RoleNeck:
		return 0.020
	case RoleHead:
		return 0.060
	case RoleShoulder:
		return 0.015
	case RoleUpperArm:
		return 0.028
	case RoleLowerArm:
		return 0.016
	case RoleHand:
		return 0.006
	case RoleUpperLeg:
		return 0.100
	case RoleLowerLeg:
		return 0.046
	case RoleFoot:
		return 0.014
	case RoleToe:
		return 0.003
	case RoleTail:
		return 0.010
	default:
		return 0.010
	}
}

// jointLimitSpec is a joint's anatomical limits. A hinge flexes by up to swing1Deg from straight and straightens by up to extendDeg past it.
type jointLimitSpec struct {
	jointType   string
	swing1Deg   float64
	swing2Deg   float64
	twistMinDeg float64
	twistMaxDeg float64
	extendDeg   float64
}

// ragdollJointLimits returns anatomical joint limits for a child bone role.
func ragdollJointLimits(role BoneRole) jointLimitSpec {
	switch role {
	case RoleSpine:
		return jointLimitSpec{JointConeTwist, 30, 25, -25, 25, 0}
	case RoleChest:
		return jointLimitSpec{JointConeTwist, 35, 30, -30, 30, 0}
	case RoleNeck:
		return jointLimitSpec{JointConeTwist, 45, 35, -45, 45, 0}
	case RoleHead:
		return jointLimitSpec{JointConeTwist, 40, 30, -45, 45, 0}
	case RoleShoulder:
		return jointLimitSpec{JointConeTwist, 25, 20, -15, 15, 0}
	case RoleUpperArm:
		return jointLimitSpec{JointConeTwist, 85, 60, -60, 75, 0}
	case RoleLowerArm:
		return jointLimitSpec{JointHinge, 145, 0, 0, 0, 5}
	case RoleHand:
		return jointLimitSpec{JointConeTwist, 65, 35, -30, 30, 0}
	case RoleUpperLeg:
		return jointLimitSpec{JointConeTwist, 90, 50, -35, 35, 0}
	case RoleLowerLeg:
		return jointLimitSpec{JointHinge, 135, 0, 0, 0, 5}
	case RoleFoot:
		return jointLimitSpec{JointConeTwist, 45, 25, -15, 15, 0}
	case RoleToe:
		return jointLimitSpec{JointHinge, 45, 0, 0, 0, 45}
	case RoleTail:
		return jointLimitSpec{JointConeTwist, 35, 35, -15, 15, 0}
	default:
		return jointLimitSpec{JointConeTwist, 30, 30, -15, 15, 0}
	}
}

// BuildRagdoll fits tight per-bone colliders to a rigged character's bones, distributes total mass across segments by anatomical role, infers parent-child joint angular limits and anchors, and records adjacent ignore pairs.
func BuildRagdoll(bones []RagdollBone, opts RagdollOptions) (*Ragdoll, error) {
	if len(bones) == 0 {
		return nil, errors.New("ragdoll: no bones provided")
	}
	totalMass := opts.TotalMass
	if totalMass == 0 {
		totalMass = DefaultRagdollMass
	}
	if totalMass < 0 || math.IsNaN(totalMass) || math.IsInf(totalMass, 0) {
		return nil, fmt.Errorf("ragdoll: total mass must be finite and positive, got %v", opts.TotalMass)
	}

	parentOf := make(map[string]string, len(bones))
	jointPosOf := make(map[string]cadcore.Vec3, len(bones))
	for i, b := range bones {
		name := b.Name
		if name == "" {
			name = fmt.Sprintf("bone%d", i)
		}
		parentOf[name] = b.Parent
		jointPosOf[name] = b.JointPos
	}

	var (
		bodies      []RagdollBody
		skipped     []string
		bodyByName  = make(map[string]int, len(bones))
		massWeights []float64
		weightSum   float64
	)

	for i, b := range bones {
		name := b.Name
		if name == "" {
			name = fmt.Sprintf("bone%d", i)
		}
		role := ClassifyBoneRole(name)
		kind := ragdollShapeKind(role)
		s, err := FitPoints(b.Points, kind)
		if errors.Is(err, ErrNoVolume) {
			skipped = append(skipped, name)
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("ragdoll: bone %q: %w", name, err)
		}
		rot := s.Rotation()
		body := RagdollBody{
			Bone:     name,
			Role:     role,
			Shape:    s.Kind,
			Center:   cleanVec3(s.Center),
			Rotation: cleanQuat(rot),
			Axis:     cleanVec3(s.Axes[1]),
			shape:    s,
		}
		switch s.Kind {
		case Sphere:
			body.Radius = cleanFloat(s.Radius)
		case Capsule:
			body.Radius = cleanFloat(s.Radius)
			body.Height = cleanFloat(2*s.HalfHeight + 2*s.Radius)
		case Box:
			he := cleanVec3(s.Half)
			body.HalfExtents = &he
		}
		w := ragdollMassWeight(role)
		bodyByName[name] = len(bodies)
		bodies = append(bodies, body)
		massWeights = append(massWeights, w)
		weightSum += w
	}

	if len(bodies) == 0 {
		return nil, ErrNoVolume
	}

	// Normalize segment masses so they sum to totalMass.
	for i := range bodies {
		bodies[i].Mass = cleanFloat(totalMass * massWeights[i] / weightSum)
	}

	frame, humanoid := humanoidFrame(bodies, jointPosOf)

	// Build parent-child joint constraints and adjacent ignore pairs.
	var (
		joints      []RagdollJoint
		ignorePairs [][2]string
	)
	for _, child := range bodies {
		// Walk up the hierarchy so skipped intermediate bones never break the ragdoll tree.
		pName := parentOf[child.Bone]
		pIdx := -1
		for steps := 0; pName != "" && steps < len(bones); steps++ {
			if idx, ok := bodyByName[pName]; ok {
				pIdx = idx
				break
			}
			pName = parentOf[pName]
		}
		if pIdx < 0 {
			continue
		}
		parent := bodies[pIdx]
		anchor := jointPosOf[child.Bone]
		spec := ragdollJointLimits(child.Role)
		axis := inferJointAxis(parent, child, anchor, spec.jointType)
		if humanoid && spec.jointType == JointHinge {
			if a, ok := humanHingeAxis(parent, child, anchor, frame); ok {
				axis = a
			}
		}
		var bend *HingeRange
		if spec.jointType == JointHinge {
			bend = hingeBendRange(parent, child, anchor, axis, spec)
		}

		joints = append(joints, RagdollJoint{
			Parent:       parent.Bone,
			Child:        child.Bone,
			Role:         child.Role,
			Type:         spec.jointType,
			Anchor:       cleanVec3(anchor),
			ParentAnchor: cleanVec3(worldToLocal(parent.shape, anchor)),
			ChildAnchor:  cleanVec3(worldToLocal(child.shape, anchor)),
			Axis:         cleanVec3(axis),
			Swing1Deg:    spec.swing1Deg,
			Swing2Deg:    spec.swing2Deg,
			TwistMinDeg:  spec.twistMinDeg,
			TwistMaxDeg:  spec.twistMaxDeg,
			Bend:         bend,
		})
		ignorePairs = append(ignorePairs, [2]string{parent.Bone, child.Bone})
	}

	return &Ragdoll{
		Version:      RagdollVersion,
		TotalMass:    cleanFloat(totalMass),
		Bodies:       bodies,
		Joints:       joints,
		IgnorePairs:  ignorePairs,
		SkippedBones: skipped,
	}, nil
}

// worldToLocal expresses world point p in s's orthonormal local frame.
func worldToLocal(s Shape, p cadcore.Vec3) cadcore.Vec3 {
	d := p.Sub(s.Center)
	return cadcore.Vec3{
		X: d.Dot(s.Axes[0]),
		Y: d.Dot(s.Axes[1]),
		Z: d.Dot(s.Axes[2]),
	}
}

// inferJointAxis returns the unit world-space primary axis of a joint.
// A hinge's is its flexion axis, turned so a positive angle flexes the joint: across a limb bent at rest, the axis that bends it further; across a straight limb, the one that swings the child toward the side its role flexes to (see hingeFlexDir).
// A cone-twist's is the twist axis pointing from the joint anchor into the child body.
// It is what non-humanoid rigs, and humanoid hinges other than elbows and knees, get; BuildRagdoll lays a humanoid's elbows and knees from its up and forward instead (see humanHingeAxis), since a rest bend can lie out of the flexion plane.
func inferJointAxis(parent, child RagdollBody, anchor cadcore.Vec3, jointType string) cadcore.Vec3 {
	vChild := child.shape.Center.Sub(anchor)
	if jointType == JointHinge {
		vParent := anchor.Sub(parent.shape.Center)
		if vParent.Len() > 1e-6 && vChild.Len() > 1e-6 {
			cross := vParent.Norm().Cross(vChild.Norm())
			if cross.Len() > 0.15 {
				return cross.Norm()
			}
		}
		// Rotating the child about v x d by a positive angle swings it toward d.
		if vChild.Len() > 1e-6 {
			for _, d := range hingeFlexDir(child.Role) {
				if a := vChild.Norm().Cross(d); a.Len() > 0.15 {
					return a.Norm()
				}
			}
		}
		if child.Role == RoleLowerArm {
			return cadcore.Vec3{Y: 1}
		}
		return cadcore.Vec3{X: 1}
	}
	if vChild.Len() > 1e-6 {
		return vChild.Norm()
	}
	return child.shape.Axes[1]
}

// hingeFlexDir returns the directions, in order of preference, a straight limb's child swings toward as its hinge flexes, for a character facing +Z with Y up: a forearm forward (or up, when it already points forward), a shin back (or up, when it already points back) and a toe down.
func hingeFlexDir(role BoneRole) []cadcore.Vec3 {
	switch role {
	case RoleLowerArm:
		return []cadcore.Vec3{{Z: 1}, {Y: 1}}
	case RoleLowerLeg:
		return []cadcore.Vec3{{Z: -1}, {Y: 1}}
	default:
		return []cadcore.Vec3{{Y: -1}}
	}
}

// humanFrame is a humanoid's unit up and forward directions in world space, forward perpendicular to up.
type humanFrame struct {
	up      cadcore.Vec3
	forward cadcore.Vec3
}

// humanoidFrame finds the up and forward of a rig with hips and arms from its bones at rest: up from the hips' joint to the highest torso bone's (head, neck, chest or spine), forward the way its feet point from the ankles, or +Z level with the ground when it has no feet that point anywhere. A rig without them, such as a quadruped, has none.
func humanoidFrame(bodies []RagdollBody, jointPos map[string]cadcore.Vec3) (humanFrame, bool) {
	boneOf := map[BoneRole]string{}
	hasArm := false
	for _, b := range bodies {
		if _, ok := boneOf[b.Role]; !ok {
			boneOf[b.Role] = b.Bone
		}
		hasArm = hasArm || b.Role == RoleUpperArm || b.Role == RoleLowerArm
	}
	hips, ok := boneOf[RoleHips]
	if !ok || !hasArm {
		return humanFrame{}, false
	}
	var up cadcore.Vec3
	for _, r := range []BoneRole{RoleHead, RoleNeck, RoleChest, RoleSpine} {
		if top, ok := boneOf[r]; ok {
			if v := jointPos[top].Sub(jointPos[hips]); v.Len() > 1e-6 {
				up = v.Norm()
				break
			}
		}
	}
	if up.Len() == 0 {
		return humanFrame{}, false
	}
	var fwd cadcore.Vec3
	reach := 0.0
	for _, b := range bodies {
		if b.Role == RoleFoot {
			v := b.shape.Center.Sub(jointPos[b.Bone])
			fwd = fwd.Add(v.Sub(up.Scale(v.Dot(up))))
			reach += v.Len()
		}
	}
	if reach == 0 || fwd.Len() < 0.2*reach {
		z := cadcore.Vec3{Z: 1}
		fwd = z.Sub(up.Scale(up.Dot(z)))
		if fwd.Len() < 0.15 {
			return humanFrame{}, false
		}
	}
	return humanFrame{up: up, forward: fwd.Norm()}, true
}

// humanHingeAxis returns a humanoid elbow's or knee's flexion axis, turned so a positive angle swings the forearm toward the front or the shin toward the back, whatever bend the limb has at rest: perpendicular to the limb's mean direction and that flexion direction (or up, when the limb points along it). A rest bend of more than about 15 degrees whose plane holds the flexion direction to within 15 degrees is a real flexion or overextension, and its own axis, turned the same way, is kept; a slighter bend, or one out of that plane such as an A-pose arm's sideways one, is ignored. Other roles have none.
func humanHingeAxis(parent, child RagdollBody, anchor cadcore.Vec3, f humanFrame) (cadcore.Vec3, bool) {
	var flex cadcore.Vec3
	switch child.Role {
	case RoleLowerArm:
		flex = f.forward
	case RoleLowerLeg:
		flex = f.forward.Scale(-1)
	default:
		return cadcore.Vec3{}, false
	}
	vParent, vChild := anchor.Sub(parent.shape.Center), child.shape.Center.Sub(anchor)
	if vParent.Len() < 1e-6 || vChild.Len() < 1e-6 {
		return cadcore.Vec3{}, false
	}
	upper, lower := vParent.Norm(), vChild.Norm()
	limb := upper.Add(lower)
	if limb.Len() < 1e-6 {
		limb = upper
	}
	limb = limb.Norm()
	var axis cadcore.Vec3
	// Rotating the limb about limb x d by a positive angle swings it toward d.
	for _, d := range []cadcore.Vec3{flex, f.up} {
		if a := limb.Cross(d); a.Len() > 0.15 {
			axis = a.Norm()
			break
		}
	}
	if axis.Len() == 0 {
		return cadcore.Vec3{}, false
	}
	if b := upper.Cross(lower); b.Len() > 0.25 {
		b = b.Norm()
		if d := b.Dot(axis); math.Abs(d) > 0.966 {
			if d < 0 {
				b = b.Scale(-1)
			}
			return b, true
		}
	}
	return axis, true
}

// hingeBendRange returns a hinge's signed range about axis from the rest pose: from extendDeg past straight to swing1Deg of flexion, less the bend the limb already has at rest.
func hingeBendRange(parent, child RagdollBody, anchor, axis cadcore.Vec3, spec jointLimitSpec) *HingeRange {
	rest := signedAngleAbout(anchor.Sub(parent.shape.Center), child.shape.Center.Sub(anchor), axis) * 180 / math.Pi
	return &HingeRange{
		MinDeg: roundDeg(min(0, -spec.extendDeg-rest)),
		MaxDeg: roundDeg(max(0, spec.swing1Deg-rest)),
	}
}

// signedAngleAbout returns the angle in radians that turns a onto b about the unit axis, both projected onto the plane normal to it.
func signedAngleAbout(a, b, axis cadcore.Vec3) float64 {
	a = a.Sub(axis.Scale(a.Dot(axis)))
	b = b.Sub(axis.Scale(b.Dot(axis)))
	if a.Len() < 1e-9 || b.Len() < 1e-9 {
		return 0
	}
	return math.Atan2(a.Cross(b).Dot(axis), a.Dot(b))
}

// roundDeg rounds an angle to a tenth of a degree.
func roundDeg(v float64) float64 { return cleanFloat(math.Round(v*10) / 10) }

func cleanFloat(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func cleanVec3(v cadcore.Vec3) [3]float64 {
	return [3]float64{cleanFloat(v.X), cleanFloat(v.Y), cleanFloat(v.Z)}
}

func cleanQuat(q [4]float64) [4]float64 {
	return [4]float64{cleanFloat(q[0]), cleanFloat(q[1]), cleanFloat(q[2]), cleanFloat(q[3])}
}
