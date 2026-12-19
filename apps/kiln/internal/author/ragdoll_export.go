package author

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/sceneformat"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/collision"
)

// RagdollExportEngines lists the engines ExportRagdoll writes physics assets for.
var RagdollExportEngines = []string{"unreal", "unity", "godot", "nsgo"}

// RagdollSidecarVersion is the schema version of the engine sidecars ExportRagdoll writes.
const RagdollSidecarVersion = 1

// RagdollBoneRest is a bone's rest transform in model space: its joint's position, its rotation as x, y, z, w and its uniform scale.
type RagdollBoneRest struct {
	Pos   cadcore.Vec3
	Rot   [4]float64
	Scale float64
}

// RagdollSidecar is the JSON an engine's script reads beside the imported model: every body and joint of a fitted ragdoll in the frame of its bone, in the engine's axes and units.
//
// Every joint is a twist range about TwistAxis and symmetric swings about SwingAxis and TwistAxis x SwingAxis; a hinge is its bend range about its hinge axis with no swing. SwingAxis is the twist axis crossed with the character's forward axis (+Z in Kiln's space), or with up when the twist runs nearly forward, so every engine reads swing1 about the same axis.
type RagdollSidecar struct {
	Version   int                   `json:"version"`
	Engine    string                `json:"engine"`
	Axes      string                `json:"axes"`
	TotalMass float64               `json:"totalMass"`
	Bodies    []RagdollSidecarBody  `json:"bodies"`
	Joints    []RagdollSidecarJoint `json:"joints"`
	// IgnorePairs are bodies no joint joins that touch at rest, which must never collide or they push the ragdoll apart.
	IgnorePairs [][2]string `json:"ignorePairs"`
	// Manual lists the steps the engine's script cannot take.
	Manual []string `json:"manual,omitempty"`
}

// RagdollSidecarBody is one bone's collider and mass. Center and Rotation place the shape in its bone's frame; a capsule runs along the engine's capsule axis of that frame (Y for Unity and Godot, Z for Unreal).
type RagdollSidecarBody struct {
	Bone     string     `json:"bone"`
	Shape    string     `json:"shape"`
	Center   [3]float64 `json:"center"`
	Rotation [4]float64 `json:"rotation"`
	Radius   float64    `json:"radius,omitempty"`
	// Height is a capsule's full height, its caps included; Length is its cylinder's, without them, as Unreal's KSphylElem measures it.
	Height float64 `json:"height,omitempty"`
	Length float64 `json:"length,omitempty"`
	// Size is a box's full extents along its own axes.
	Size *[3]float64 `json:"size,omitempty"`
	// Direction, for Unity, is the bone axis (0 X, 1 Y, 2 Z) a capsule lies along, so its CapsuleCollider can sit on the bone itself; -1 for a capsule along none of them, which needs a child object turned by Rotation, and for other shapes.
	Direction *int    `json:"direction,omitempty"`
	Mass      float64 `json:"mass"`
}

// RagdollSidecarJoint joins Child's body to Parent's at Anchor, in the child bone's frame, as are the axes.
type RagdollSidecarJoint struct {
	Parent      string     `json:"parent"`
	Child       string     `json:"child"`
	Type        string     `json:"type"`
	Anchor      [3]float64 `json:"anchor"`
	TwistAxis   [3]float64 `json:"twistAxis"`
	SwingAxis   [3]float64 `json:"swingAxis"`
	TwistMinDeg float64    `json:"twistMinDeg"`
	TwistMaxDeg float64    `json:"twistMaxDeg"`
	Swing1Deg   float64    `json:"swing1Deg"`
	Swing2Deg   float64    `json:"swing2Deg"`
	// Unreal is the joint as limits on the constraint frame Unreal generates at the child bone, which the Python API cannot turn.
	Unreal *RagdollUnrealLimits `json:"unreal,omitempty"`
}

// RagdollUnrealLimits are a joint's symmetric limits about the axes of the child bone's frame, Unreal's twist (X), swing1 (Z) and swing2 (Y): each takes the Kiln range whose axis lies closest to it. CenterDeg is the middle of each range, which only an Angular Rotation Offset can move the limit to, and Alignment the smallest cosine between a Kiln axis and the bone axis it went to.
type RagdollUnrealLimits struct {
	TwistDeg  float64    `json:"twistDeg"`
	Swing1Deg float64    `json:"swing1Deg"`
	Swing2Deg float64    `json:"swing2Deg"`
	CenterDeg [3]float64 `json:"centerDeg"`
	Alignment float64    `json:"alignment"`
}

// ragdollEngine maps Kiln's right-handed Y-up metres into an engine's axes: mirror is the axis change as its own inverse, det its determinant and scale the engine units per metre.
type ragdollEngine struct {
	axes   string
	mirror func(cadcore.Vec3) cadcore.Vec3
	det    float64
	scale  float64
}

var ragdollEngines = map[string]ragdollEngine{
	// Unity's glTF importers (glTFast, UnityGLTF) mirror X into Unity's left-handed space.
	"unity": {axes: "Unity, left-handed Y up, metres: glTF X mirrored (glTFast, UnityGLTF)", mirror: func(v cadcore.Vec3) cadcore.Vec3 { return cadcore.Vec3{X: -v.X, Y: v.Y, Z: v.Z} }, det: -1, scale: 1},
	// Unreal's glTF importer swaps Y and Z into its left-handed Z-up space and imports metres as centimetres.
	"unreal": {axes: "Unreal, left-handed Z up, centimetres: glTF Y and Z swapped (Unreal's glTF importer)", mirror: func(v cadcore.Vec3) cadcore.Vec3 { return cadcore.Vec3{X: v.X, Y: v.Z, Z: v.Y} }, det: -1, scale: 100},
	"godot":  {axes: "Godot, right-handed Y up, metres, as glTF", mirror: func(v cadcore.Vec3) cadcore.Vec3 { return v }, det: 1, scale: 1},
}

// point maps a position in a bone's glTF frame.
func (e ragdollEngine) point(v cadcore.Vec3) [3]float64 { return r6v(e.mirror(v).Scale(e.scale)) }

// axis maps a rotation axis, which a mirror turns over (a pseudovector), so angles about it keep their sign.
func (e ragdollEngine) axis(v cadcore.Vec3) [3]float64 { return r6v(e.mirror(v).Scale(e.det)) }

// quat maps a rotation in a bone's glTF frame.
func (e ragdollEngine) quat(q [4]float64) [4]float64 {
	v := e.mirror(cadcore.Vec3{X: q[0], Y: q[1], Z: q[2]}).Scale(e.det)
	return [4]float64{r6(v.X), r6(v.Y), r6(v.Z), r6(q[3])}
}

// RagdollSwingAxis returns the swing1 axis every export uses for a joint twisting about the unit axis t: t crossed with forward (+Z), or with up (+Y) when t runs within about 25 degrees of forward.
func RagdollSwingAxis(t cadcore.Vec3) cadcore.Vec3 {
	ref := cadcore.Vec3{Z: 1}
	if math.Abs(t.Z) > 0.9 {
		ref = cadcore.Vec3{Y: 1}
	}
	return t.Cross(ref).Norm()
}

// ragdollJointFrame returns a joint's world twist axis, swing1 axis, twist range and swings: a hinge's bend range about its axis with no swing.
func ragdollJointFrame(j collision.RagdollJoint) (t, s1 cadcore.Vec3, twistMin, twistMax, swing1, swing2 float64) {
	t = cadcore.Vec3{X: j.Axis[0], Y: j.Axis[1], Z: j.Axis[2]}.Norm()
	s1 = RagdollSwingAxis(t)
	if j.Type == collision.JointHinge {
		twistMin, twistMax = j.HingeLimitsDeg()
		return t, s1, twistMin, twistMax, 0, 0
	}
	return t, s1, j.TwistMinDeg, j.TwistMaxDeg, j.Swing1Deg, j.Swing2Deg
}

// ExportRagdoll writes rag's physics assets for engines, named after name: for Unreal, Unity and Godot a sidecar with every body and joint in its bone's frame and a script that builds the engine's ragdoll from it, and for NSGo Game a scene of rigid bodies and swing-twist and hinge joints. rest holds the rest transform of every bone with a body, and touching the pairs of bones whose bodies touch at rest (anim.RagdollTouchingPairs).
func ExportRagdoll(name string, rag *collision.Ragdoll, rest map[string]RagdollBoneRest, touching [][2]string, engines []string) ([]DestructExportFile, error) {
	for _, b := range rag.Bodies {
		if _, ok := rest[b.Bone]; !ok {
			return nil, fmt.Errorf("ragdoll export: no rest transform for bone %q", b.Bone)
		}
	}
	joined := make(map[[2]string]bool, len(rag.Joints))
	for _, j := range rag.Joints {
		joined[[2]string{j.Parent, j.Child}], joined[[2]string{j.Child, j.Parent}] = true, true
	}
	ignore := [][2]string{}
	for _, p := range touching {
		if !joined[p] {
			ignore = append(ignore, p)
		}
	}
	var out []DestructExportFile
	for _, engine := range RagdollExportEngines {
		if !slices.Contains(engines, engine) {
			continue
		}
		switch engine {
		case "nsgo":
			data, err := ragdollNSGoScene(name, rag, ignore)
			if err != nil {
				return nil, err
			}
			out = append(out, DestructExportFile{Name: name + ".ragdoll.scene.yaml", Data: data})
		default:
			sc := ragdollSidecar(engine, rag, rest)
			sc.IgnorePairs = ignore
			js, err := json.MarshalIndent(sc, "", "  ")
			if err != nil {
				return nil, fmt.Errorf("ragdoll export: marshal %s sidecar: %w", engine, err)
			}
			sidecar := name + ".ragdoll." + engine + ".json"
			out = append(out, DestructExportFile{Name: sidecar, Data: append(js, '\n')})
			r := strings.NewReplacer("__SIDECAR__", sidecar, "__NAME__", name)
			switch engine {
			case "unreal":
				out = append(out, DestructExportFile{Name: name + "_ragdoll_unreal.py", Data: []byte(r.Replace(ragdollUnrealScript))})
			case "unity":
				out = append(out, DestructExportFile{Name: "KilnRagdollImporter.cs", Data: []byte(ragdollUnityScript)})
			case "godot":
				out = append(out, DestructExportFile{Name: name + "_ragdoll_godot.gd", Data: []byte(r.Replace(ragdollGodotScript))})
			}
		}
	}
	return out, nil
}

// ragdollSidecar expresses rag in engine's axes, every body and joint in the frame of its bone at rest.
func ragdollSidecar(engine string, rag *collision.Ragdoll, rest map[string]RagdollBoneRest) RagdollSidecar {
	e := ragdollEngines[engine]
	sc := RagdollSidecar{
		Version:   RagdollSidecarVersion,
		Engine:    engine,
		Axes:      e.axes,
		TotalMass: rag.TotalMass,
		Bodies:    make([]RagdollSidecarBody, 0, len(rag.Bodies)),
		Joints:    make([]RagdollSidecarJoint, 0, len(rag.Joints)),
	}
	switch engine {
	case "unreal":
		sc.Manual = ragdollUnrealManual
	case "unity":
		sc.Manual = ragdollUnityManual
	case "godot":
		sc.Manual = ragdollGodotManual
	}
	for _, b := range rag.Bodies {
		br := rest[b.Bone]
		inv := rqConj(br.Rot)
		s := br.Scale
		c := rqRotate(inv, cadcore.Vec3{X: b.Center[0], Y: b.Center[1], Z: b.Center[2]}.Sub(br.Pos)).Scale(1 / s)
		rot := e.quat(rqMul(inv, b.Rotation))
		sb := RagdollSidecarBody{
			Bone:     b.Bone,
			Shape:    string(b.Shape),
			Center:   e.point(c),
			Rotation: rot,
			Mass:     b.Mass,
		}
		k := e.scale / s
		switch b.Shape {
		case collision.Sphere:
			sb.Radius = r6(b.Radius * k)
		case collision.Capsule:
			sb.Radius = r6(b.Radius * k)
			sb.Height = r6(b.Height * k)
			sb.Length = r6(max(b.Height-2*b.Radius, 0) * k)
		case collision.Box:
			// A mirror that swaps axes swaps the box's extents with them.
			h := e.mirror(cadcore.Vec3{X: b.HalfExtents[0], Y: b.HalfExtents[1], Z: b.HalfExtents[2]})
			sb.Size = &[3]float64{r6(2 * math.Abs(h.X) * k), r6(2 * math.Abs(h.Y) * k), r6(2 * math.Abs(h.Z) * k)}
		}
		if engine == "unity" {
			d := -1
			if b.Shape == collision.Capsule {
				d = ragdollAlignedAxis(rqRotate(rot, cadcore.Vec3{Y: 1}))
			}
			sb.Direction = &d
		}
		sc.Bodies = append(sc.Bodies, sb)
	}
	for _, j := range rag.Joints {
		cr := rest[j.Child]
		inv := rqConj(cr.Rot)
		t, s1, tmin, tmax, sw1, sw2 := ragdollJointFrame(j)
		anchor := rqRotate(inv, cadcore.Vec3{X: j.Anchor[0], Y: j.Anchor[1], Z: j.Anchor[2]}.Sub(cr.Pos)).Scale(1 / cr.Scale)
		tl, s1l := rqRotate(inv, t), rqRotate(inv, s1)
		sj := RagdollSidecarJoint{
			Parent:      j.Parent,
			Child:       j.Child,
			Type:        j.Type,
			Anchor:      e.point(anchor),
			TwistAxis:   e.axis(tl),
			SwingAxis:   e.axis(s1l),
			TwistMinDeg: tmin,
			TwistMaxDeg: tmax,
			Swing1Deg:   sw1,
			Swing2Deg:   sw2,
		}
		if engine == "unreal" {
			sj.Unreal = ragdollUnrealLimits(e, tl, s1l, tmin, tmax, sw1, sw2)
		}
		sc.Joints = append(sc.Joints, sj)
	}
	return sc
}

// ragdollAlignedAxis returns the frame axis within half a degree of the unit direction d, or -1.
func ragdollAlignedAxis(d cadcore.Vec3) int {
	for i := range 3 {
		if math.Abs(d.Axis(i)) >= math.Cos(0.5*math.Pi/180) {
			return i
		}
	}
	return -1
}

// ragdollUnrealLimits assigns a joint's ranges, with t and s1 in the child bone's glTF frame, to the bone axes Unreal limits: twist about X, swing1 about Z and swing2 about Y in Unreal's axes, which are glTF's X, Y and Z of the bone. It picks the assignment that keeps the axes closest.
func ragdollUnrealLimits(e ragdollEngine, t, s1 cadcore.Vec3, tmin, tmax, sw1, sw2 float64) *RagdollUnrealLimits {
	kiln := [3]cadcore.Vec3{t, s1, t.Cross(s1)}
	half := [3]float64{max(math.Abs(tmin), math.Abs(tmax)), sw1, sw2}
	center := [3]float64{(tmin + tmax) / 2, 0, 0}
	// The Unreal twist, swing1 and swing2 axes in the bone's frame, mapped back into glTF's axes.
	unreal := [3]cadcore.Vec3{e.mirror(cadcore.Vec3{X: 1}), e.mirror(cadcore.Vec3{Z: 1}), e.mirror(cadcore.Vec3{Y: 1})}
	best, bestScore := [3]int{}, -1.0
	for _, p := range [][3]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}} {
		score := 0.0
		for i := range 3 {
			score += math.Abs(unreal[i].Dot(kiln[p[i]]))
		}
		if score > bestScore+1e-9 {
			best, bestScore = p, score
		}
	}
	l := &RagdollUnrealLimits{Alignment: 1}
	lim := [3]*float64{&l.TwistDeg, &l.Swing1Deg, &l.Swing2Deg}
	for i, k := range best {
		*lim[i] = half[k]
		cos := unreal[i].Dot(kiln[k])
		// An angle about the Unreal axis is one about det times its mirror in glTF's axes, the way a rotation axis maps.
		l.CenterDeg[i] = r6(center[k] * math.Copysign(1, cos) * e.det)
		l.Alignment = min(l.Alignment, math.Abs(cos))
	}
	l.Alignment = r6(l.Alignment)
	return l
}

// ragdollNSGoScene writes rag as an NSGo Game scene in Kiln's model space: a dynamic body per bone, turned and placed as its fitted collider, and a joint per bone at its anchor, a hinge within its bend range or a swing-twist within its twist range and swing ellipse. Joined bodies never collide, and nor do the ignore pairs, each joined by a sixDof joint with every axis free, since a scene has no other way to keep two bodies from colliding without project collision layers (https://github.com/nsgo-dev/nsgo-game/issues/4090).
func ragdollNSGoScene(name string, rag *collision.Ragdoll, ignore [][2]string) ([]byte, error) {
	bodyRot := make(map[string][4]float64, len(rag.Bodies))
	objs := make([]sceneformat.ObjectDoc, 0, len(rag.Bodies)+len(rag.Joints))
	for _, b := range rag.Bodies {
		bodyRot[b.Bone] = b.Rotation
		rx, ry, rz := rqEulerXYZ(b.Rotation)
		col := map[string]any{"version": sceneformat.PhysicsComponentVersion, "shape": string(b.Shape)}
		switch b.Shape {
		case collision.Sphere:
			col["radius"] = b.Radius
		case collision.Capsule:
			col["radius"] = b.Radius
			col["height"] = b.Height
		case collision.Box:
			col["width"] = 2 * b.HalfExtents[0]
			col["height"] = 2 * b.HalfExtents[1]
			col["depth"] = 2 * b.HalfExtents[2]
		}
		objs = append(objs, sceneformat.ObjectDoc{
			ID:   b.Bone,
			X:    float32(b.Center[0]),
			Y:    float32(b.Center[1]),
			PosZ: float32(b.Center[2]),
			RotX: float32(rx),
			RotY: float32(ry),
			RotZ: float32(rz),
			Components: map[string]any{
				sceneformat.Body3DComponentName: map[string]any{
					"version": sceneformat.PhysicsComponentVersion,
					"kind":    "dynamic",
					"mass":    b.Mass,
				},
				sceneformat.Collider3DComponentName: col,
			},
		})
	}
	rad := math.Pi / 180
	for _, j := range rag.Joints {
		t, s1, tmin, tmax, sw1, sw2 := ragdollJointFrame(j)
		joint := map[string]any{
			"version": sceneformat.PhysicsComponentVersion,
			"bodyA":   j.Parent,
			"bodyB":   j.Child,
			"axisX":   r6(t.X),
			"axisY":   r6(t.Y),
			"axisZ":   r6(t.Z),
			"limits":  true,
		}
		if j.Type == collision.JointHinge {
			joint["kind"] = "hinge"
			joint["min"] = tmin * rad
			joint["max"] = tmax * rad
		} else {
			joint["kind"] = "swingTwist"
			// joint3d cannot name the swing1 axis: the joint takes its plane axis from the twist axis in the parent body's frame, so each swing goes to the plane axis nearer the one it limits (https://github.com/nsgo-dev/nsgo-game/issues/4089).
			a1, a2 := sw1, sw2
			if p1 := ragdollNSGoPlaneAxis(bodyRot[j.Parent], t); math.Abs(p1.Dot(s1)) < math.Abs(p1.Dot(t.Cross(s1))) {
				a1, a2 = sw2, sw1
			}
			joint["swingMin1"], joint["swingMax1"] = -a1*rad, a1*rad
			joint["swingMin2"], joint["swingMax2"] = -a2*rad, a2*rad
			joint["minTwist"], joint["maxTwist"] = tmin*rad, tmax*rad
		}
		objs = append(objs, sceneformat.ObjectDoc{
			ID:         "joint_" + j.Child,
			X:          float32(j.Anchor[0]),
			Y:          float32(j.Anchor[1]),
			PosZ:       float32(j.Anchor[2]),
			Components: map[string]any{sceneformat.Joint3DComponentName: joint},
		})
	}
	for _, p := range ignore {
		objs = append(objs, sceneformat.ObjectDoc{
			ID: "nocollide_" + p[0] + "_" + p[1],
			Components: map[string]any{sceneformat.Joint3DComponentName: map[string]any{
				"version": sceneformat.PhysicsComponentVersion,
				"kind":    "sixDof",
				"bodyA":   p[0],
				"bodyB":   p[1],
			}},
		})
	}
	doc := &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    name + " ragdoll",
		Layers:  []sceneformat.LayerDoc{{Name: "main", Objects: objs}},
	}
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("ragdoll export: validate %s.ragdoll.scene.yaml: %w", name, err)
	}
	data, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("ragdoll export: encode %s.ragdoll.scene.yaml: %w", name, err)
	}
	return data, nil
}

// ragdollNSGoPlaneAxis returns, in world space, the plane axis physics3d.NewSwingTwistJoint completes for twist axis t on a parent body turned by rot: t in the body's frame crossed with +X, or with +Y when t runs within about 25 degrees of X.
func ragdollNSGoPlaneAxis(rot [4]float64, t cadcore.Vec3) cadcore.Vec3 {
	tl := rqRotate(rqConj(rot), t)
	ref := cadcore.Vec3{X: 1}
	if math.Abs(tl.X) >= 0.9 {
		ref = cadcore.Vec3{Y: 1}
	}
	return rqRotate(rot, tl.Cross(ref).Norm())
}

func r6v(v cadcore.Vec3) [3]float64 { return [3]float64{r6(v.X), r6(v.Y), r6(v.Z)} }

// rqMul returns the product a*b of quaternions x, y, z, w: b turned by a.
func rqMul(a, b [4]float64) [4]float64 {
	return [4]float64{
		a[3]*b[0] + a[0]*b[3] + a[1]*b[2] - a[2]*b[1],
		a[3]*b[1] - a[0]*b[2] + a[1]*b[3] + a[2]*b[0],
		a[3]*b[2] + a[0]*b[1] - a[1]*b[0] + a[2]*b[3],
		a[3]*b[3] - a[0]*b[0] - a[1]*b[1] - a[2]*b[2],
	}
}

func rqConj(q [4]float64) [4]float64 { return [4]float64{-q[0], -q[1], -q[2], q[3]} }

// rqRotate turns v by the unit quaternion q.
func rqRotate(q [4]float64, v cadcore.Vec3) cadcore.Vec3 {
	u := cadcore.Vec3{X: q[0], Y: q[1], Z: q[2]}
	t := u.Cross(v).Scale(2)
	return v.Add(t.Scale(q[3])).Add(u.Cross(t))
}

// rqEulerXYZ returns the angles about fixed X, Y then Z (the rotation Rz * Ry * Rx) of a unit quaternion, as NSGo Game's scene objects store rotation.
func rqEulerXYZ(q [4]float64) (rx, ry, rz float64) {
	x, y, z, w := q[0], q[1], q[2], q[3]
	rx = math.Atan2(2*(w*x+y*z), 1-2*(x*x+y*y))
	ry = math.Asin(max(-1, min(1, 2*(w*y-z*x))))
	rz = math.Atan2(2*(w*z+x*y), 1-2*(y*y+z*z))
	return rx, ry, rz
}
