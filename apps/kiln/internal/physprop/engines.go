package physprop

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Engines lists the engines Write writes files for, in order: nsgo writes an NSGo Game prefab scene and its physics materials, the others a sidecar and a script or scene.
var Engines = []string{"unity", "unreal", "godot", "nsgo"}

// SidecarVersion is the schema version of the physprop sidecars.
const SidecarVersion = 1

// File is one engine file, named relative to the output directory.
type File struct {
	Name string
	Data []byte
}

// Sidecar is every body and joint in an engine's axes and units, in the model's space at rest: an engine script places them with the imported model's root transform. Masses are kg and forces SI; lengths are the engine's units and inertia its units squared times kg.
type Sidecar struct {
	Version int    `json:"version"`
	Model   string `json:"model"`
	Engine  string `json:"engine,omitempty"`
	Axes    string `json:"axes"`
	// Scale is the engine's length units per metre.
	Scale   float64        `json:"scale"`
	Bodies  []SidecarBody  `json:"bodies"`
	Joints  []SidecarJoint `json:"joints"`
	Statics []string       `json:"statics"`
	Manual  []string       `json:"manual,omitempty"`
}

// SidecarBody is a body: Colliders are the nodes whose meshes, as convex hulls, collide for it.
type SidecarBody struct {
	Node            string     `json:"node"`
	Mass            float64    `json:"mass"`
	CenterOfMass    [3]float64 `json:"centerOfMass"`
	InertiaDiagonal [3]float64 `json:"inertiaDiagonal"`
	// InertiaRotation turns the principal axes into the model's axes.
	InertiaRotation [4]float64 `json:"inertiaRotation"`
	Colliders       []string   `json:"colliders"`
	// Buoyancy is how the body floats, when physprop ran with -buoyancy.
	Buoyancy *SidecarBuoyancy `json:"buoyancy,omitempty"`
}

// SidecarBuoyancy is a body's floating in the engine's axes and units: Waterline is the water surface's height along the engine's up axis, and pontoons are at their positions with their radii and their shares of the buoyant force.
type SidecarBuoyancy struct {
	FluidDensity     float64          `json:"fluidDensity"`
	Floats           bool             `json:"floats"`
	Waterline        float64          `json:"waterline"`
	Draft            float64          `json:"draft"`
	CenterOfBuoyancy [3]float64       `json:"centerOfBuoyancy"`
	Stable           bool             `json:"stable"`
	Pontoons         []SidecarPontoon `json:"pontoons"`
}

// SidecarPontoon is one buoyancy sample point; Force is newtons.
type SidecarPontoon struct {
	Name       string     `json:"name"`
	Position   [3]float64 `json:"position"`
	Radius     float64    `json:"radius"`
	ForceShare float64    `json:"forceShare"`
	Force      float64    `json:"force"`
}

// SidecarJoint is a joint at Pivot about or along Axis. A hinge's angles are degrees and its motor's velocity degrees per second; a slider's limits and velocity are in engine units. Center and Half restate the limits as a middle and a half range, for engines whose limits are symmetric.
type SidecarJoint struct {
	Name   string      `json:"name"`
	Type   string      `json:"type"`
	Node   string      `json:"node"`
	To     string      `json:"to,omitempty"`
	Pivot  [3]float64  `json:"pivot"`
	Axis   [3]float64  `json:"axis"`
	Limits *[2]float64 `json:"limits,omitempty"`
	Center float64     `json:"center"`
	Half   float64     `json:"half"`
	Motor  *Motor      `json:"motor,omitempty"`
	Spring *Spring     `json:"spring,omitempty"`
	// BreakForce and BreakTorque, newtons and N·m, break the joint past them; zero holds whatever the load.
	BreakForce  float64 `json:"breakForce,omitempty"`
	BreakTorque float64 `json:"breakTorque,omitempty"`
}

// engineAxes maps glTF's right-handed Y-up metres into an engine's frame as its glTF importer does, as author's ragdoll export and interact do: mirror is the axis change, its own inverse, det its determinant and scale the units per metre.
type engineAxes struct {
	axes   string
	mirror func(cadcore.Vec3) cadcore.Vec3
	det    float64
	scale  float64
}

var engineFrames = map[string]engineAxes{
	"": {axes: "glTF, right-handed Y up, metres", mirror: func(v cadcore.Vec3) cadcore.Vec3 { return v }, det: 1, scale: 1},
	// glTFast and UnityGLTF mirror X into Unity's left-handed space.
	"unity": {axes: "Unity, left-handed Y up, metres: glTF X mirrored (glTFast, UnityGLTF)", mirror: func(v cadcore.Vec3) cadcore.Vec3 { return cadcore.Vec3{X: -v.X, Y: v.Y, Z: v.Z} }, det: -1, scale: 1},
	// Unreal's glTF importer swaps Y and Z into its left-handed Z-up space and imports metres as centimetres.
	"unreal": {axes: "Unreal, left-handed Z up, centimetres: glTF Y and Z swapped (Unreal's glTF importer)", mirror: func(v cadcore.Vec3) cadcore.Vec3 { return cadcore.Vec3{X: v.X, Y: v.Z, Z: v.Y} }, det: -1, scale: 100},
	"godot":  {axes: "Godot, right-handed Y up, metres, as glTF", mirror: func(v cadcore.Vec3) cadcore.Vec3 { return v }, det: 1, scale: 1},
}

func vec(a [3]float64) cadcore.Vec3 { return cadcore.Vec3{X: a[0], Y: a[1], Z: a[2]} }

func (e engineAxes) point(a [3]float64) [3]float64 { return r6v(e.mirror(vec(a)).Scale(e.scale)) }

// axis maps a rotation axis, which a mirror turns over (a pseudovector), so angles about it keep their sign.
func (e engineAxes) axis(a [3]float64) [3]float64 { return r6v(e.mirror(vec(a)).Scale(e.det)) }

func (e engineAxes) quat(q [4]float64) [4]float64 {
	v := e.mirror(cadcore.Vec3{X: q[0], Y: q[1], Z: q[2]}).Scale(e.det)
	return [4]float64{r9(v.X), r9(v.Y), r9(v.Z), r9(q[3])}
}

func sidecar(an *Analysis, model, engine string) Sidecar {
	e := engineFrames[engine]
	sc := Sidecar{Version: SidecarVersion, Model: model, Engine: engine, Axes: e.axes, Scale: e.scale, Bodies: []SidecarBody{}, Joints: []SidecarJoint{}, Statics: []string{}, Manual: manuals[engine]}
	names := func(ids []int) []string {
		out := make([]string, len(ids))
		for i, id := range ids {
			out[i] = an.doc.Nodes[id].Name
		}
		return out
	}
	for _, b := range an.Bodies {
		cols := b.colliders
		if len(cols) == 0 {
			cols = b.draws
		}
		d := b.InertiaDiagonal
		k := e.scale * e.scale
		sc.Bodies = append(sc.Bodies, SidecarBody{
			Node:            b.Node,
			Mass:            b.Mass,
			CenterOfMass:    e.point(b.WorldCenterOfMass),
			InertiaDiagonal: [3]float64{r9(d[0] * k), r9(d[1] * k), r9(d[2] * k)},
			InertiaRotation: e.quat(b.WorldInertiaOrientation),
			Colliders:       names(cols),
		})
		if bu := b.Buoyancy; bu != nil {
			sb := &SidecarBuoyancy{FluidDensity: bu.FluidDensity, Floats: bu.Floats, Waterline: r6(bu.Waterline * e.scale), Draft: r6(bu.Draft * e.scale), CenterOfBuoyancy: e.point(bu.CenterOfBuoyancy), Stable: bu.Stable, Pontoons: []SidecarPontoon{}}
			for _, p := range bu.Pontoons {
				sb.Pontoons = append(sb.Pontoons, SidecarPontoon{Name: p.Name, Position: e.point(p.Position), Radius: r6(p.Radius * e.scale), ForceShare: p.ForceShare, Force: p.Force})
			}
			sc.Bodies[len(sc.Bodies)-1].Buoyancy = sb
		}
	}
	for _, j := range an.Joints {
		if j.Break != nil && breakManuals[engine] != "" {
			sc.Manual = append(slices.Clone(sc.Manual), breakManuals[engine])
			break
		}
	}
	for _, b := range an.Bodies {
		if b.Buoyancy != nil && buoyancyManuals[engine] != "" {
			sc.Manual = append(slices.Clone(sc.Manual), buoyancyManuals[engine])
			break
		}
	}
	for _, j := range an.Joints {
		sj := SidecarJoint{Name: j.Name, Type: j.Type, Node: j.Node, To: j.To, Pivot: e.point(j.Pivot), Motor: j.Motor, Spring: j.Spring}
		if b := j.Break; b != nil {
			sj.BreakForce, sj.BreakTorque = b.Force, b.Torque
		}
		switch j.Type {
		case Slider:
			// A slide direction is a true vector: it mirrors without turning over.
			sj.Axis = r6v(e.mirror(vec(j.Axis)))
			if j.Limits != nil {
				sj.Limits = &[2]float64{r6(j.Limits[0] * e.scale), r6(j.Limits[1] * e.scale)}
			}
			if m := j.Motor; m != nil {
				sj.Motor = &Motor{Velocity: r6(m.Velocity * e.scale), MaxForce: m.MaxForce, Damping: m.Damping}
			}
			if s := j.Spring; s != nil {
				sj.Spring = &Spring{Stiffness: s.Stiffness, Damping: s.Damping, Target: r6(s.Target * e.scale)}
			}
		default:
			sj.Axis = e.axis(j.Axis)
			sj.Limits = j.Limits
		}
		if sj.Limits != nil {
			sj.Center, sj.Half = r6((sj.Limits[0]+sj.Limits[1])/2), r6((sj.Limits[1]-sj.Limits[0])/2)
		}
		sc.Joints = append(sc.Joints, sj)
	}
	for _, s := range an.Statics {
		sc.Statics = append(sc.Statics, s.Node)
	}
	return sc
}

func encodeJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// UnityScriptName is the file name of the Unity editor script written beside the Unity sidecar.
const UnityScriptName = "KilnPhysPropImporter.cs"

// engineFiles returns the files for engine, named after stem; modelRel is the model's path from the files' directory, with forward slashes.
func engineFiles(an *Analysis, model, modelRel, stem, engine string) ([]File, error) {
	data, err := encodeJSON(sidecar(an, model, engine))
	if err != nil {
		return nil, err
	}
	name := stem + ".physprop." + engine + ".json"
	files := []File{{Name: name, Data: data}}
	switch engine {
	case "unity":
		files = append(files, File{Name: UnityScriptName, Data: []byte(unityScript)})
	case "unreal":
		files = append(files, File{Name: stem + "_physprop_unreal.py", Data: []byte(strings.ReplaceAll(unrealScript, "__SIDECAR__", name))})
	case "godot":
		files = append(files, File{Name: stem + ".physprop.tscn", Data: godotScene(an, modelRel, stem)})
	}
	return files, nil
}

func fnum(v float64) string { return strconv.FormatFloat(r6(v), 'g', -1, 64) }

func safeName(s string) string {
	b := []byte(s)
	for i, c := range b {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-') {
			b[i] = '_'
		}
	}
	if len(b) == 0 {
		return "node"
	}
	return string(b)
}

// godotNodeName is a glTF node's name as Godot's importer keeps it: the characters a node name may not hold become underscores.
func godotNodeName(s string) string {
	return strings.NewReplacer(".", "_", ":", "_", "@", "_", "/", "_", "\"", "_", "%", "_").Replace(s)
}

// godotTransform writes rotation r and origin t as a Transform3D: the basis rows, then the origin.
func godotTransform(r [3][3]float64, t cadcore.Vec3) string {
	v := []float64{r[0][0], r[0][1], r[0][2], r[1][0], r[1][1], r[1][2], r[2][0], r[2][1], r[2][2], t.X, t.Y, t.Z}
	s := make([]string, len(v))
	for i, x := range v {
		s[i] = fnum(x)
	}
	return "Transform3D(" + strings.Join(s, ", ") + ")"
}

// godotScene is a scene that instances the model and gives each body a RigidBody3D at its node, with its mass, centre of mass, inertia and convex hull, and a RemoteTransform3D that moves the imported node with it, and each joint a HingeJoint3D (turning about its Z axis), SliderJoint3D (along its X axis) or a Generic6DOFJoint3D, whose axes are all locked by default, for a fixed joint.
func godotScene(an *Analysis, modelRel, stem string) []byte {
	var b strings.Builder
	b.WriteString("[gd_scene format=3]\n\n")
	fmt.Fprintf(&b, "[ext_resource type=\"PackedScene\" path=%q id=\"1_model\"]\n", modelRel)
	nodePath := func(i int) string {
		var parts []string
		for ; i >= 0; i = an.doc.Nodes[i].Parent {
			parts = append([]string{godotNodeName(an.doc.Nodes[i].Name)}, parts...)
		}
		return "Model/" + strings.Join(parts, "/")
	}
	bodyName := map[string]string{}
	for _, bd := range an.Bodies {
		bodyName[bd.Node] = safeName(bd.Node) + "_body"
		if len(bd.hull) == 0 {
			continue
		}
		rot := quatMat(bd.Rotation)
		pos := vec(bd.Position)
		pts := make([]string, 0, 3*len(bd.hull))
		for _, p := range bd.hull {
			l := mulVec(transpose(rot), p.Sub(pos))
			pts = append(pts, fnum(l.X), fnum(l.Y), fnum(l.Z))
		}
		fmt.Fprintf(&b, "\n[sub_resource type=\"ConvexPolygonShape3D\" id=\"Shape_%s\"]\n", safeName(bd.Node))
		fmt.Fprintf(&b, "points = PackedVector3Array(%s)\n", strings.Join(pts, ", "))
	}
	fmt.Fprintf(&b, "\n[node name=%q type=\"Node3D\"]\n", safeName(stem)+"_physics")
	b.WriteString("\n[node name=\"Model\" parent=\".\" instance=ExtResource(\"1_model\")]\n")
	for _, bd := range an.Bodies {
		rot := quatMat(bd.Rotation)
		pos := vec(bd.Position)
		name := bodyName[bd.Node]
		fmt.Fprintf(&b, "\n[node name=%q type=\"RigidBody3D\" parent=\".\"]\n", name)
		fmt.Fprintf(&b, "transform = %s\n", godotTransform(rot, pos))
		fmt.Fprintf(&b, "mass = %s\n", fnum(bd.Mass))
		b.WriteString("center_of_mass_mode = 1\n")
		com := mulVec(transpose(rot), vec(bd.WorldCenterOfMass).Sub(pos))
		fmt.Fprintf(&b, "center_of_mass = Vector3(%s, %s, %s)\n", fnum(com.X), fnum(com.Y), fnum(com.Z))
		// Godot takes the inertia along the body's own axes only: the diagonal of the tensor in them.
		p := quatMat(bd.InertiaOrientation)
		var diag [3]float64
		for i := range 3 {
			for k := range 3 {
				diag[i] += p[i][k] * p[i][k] * bd.InertiaDiagonal[k]
			}
		}
		fmt.Fprintf(&b, "inertia = Vector3(%s, %s, %s)\n", fnum(diag[0]), fnum(diag[1]), fnum(diag[2]))
		fmt.Fprintf(&b, "metadata/kiln_node = %q\n", bd.Node)
		if len(bd.hull) > 0 {
			fmt.Fprintf(&b, "\n[node name=\"CollisionShape3D\" type=\"CollisionShape3D\" parent=%q]\n", name)
			fmt.Fprintf(&b, "shape = SubResource(\"Shape_%s\")\n", safeName(bd.Node))
		}
		fmt.Fprintf(&b, "\n[node name=\"Follow\" type=\"RemoteTransform3D\" parent=%q]\n", name)
		fmt.Fprintf(&b, "remote_path = NodePath(%q)\n", "../../"+nodePath(bd.Index))
		b.WriteString("update_scale = false\n")
	}
	for _, j := range an.Joints {
		f := jointFrame(vec(j.Axis))
		kind := "Generic6DOFJoint3D"
		switch j.Type {
		case Hinge:
			kind = "HingeJoint3D"
			// The hinge turns about Z: the frame's Y, Z and X become the joint's X, Y and Z.
			f = [3][3]float64{{f[0][1], f[0][2], f[0][0]}, {f[1][1], f[1][2], f[1][0]}, {f[2][1], f[2][2], f[2][0]}}
		case Slider:
			kind = "SliderJoint3D"
		}
		fmt.Fprintf(&b, "\n[node name=%q type=%q parent=\".\"]\n", safeName(j.Name), kind)
		fmt.Fprintf(&b, "transform = %s\n", godotTransform(f, vec(j.Pivot)))
		fmt.Fprintf(&b, "node_a = NodePath(%q)\n", "../"+bodyName[j.Node])
		if n, ok := bodyName[j.To]; ok && j.To != "" {
			fmt.Fprintf(&b, "node_b = NodePath(%q)\n", "../"+n)
		}
		switch j.Type {
		case Hinge:
			if l := j.Limits; l != nil {
				b.WriteString("angular_limit/enable = true\n")
				fmt.Fprintf(&b, "angular_limit/upper = %s\n", fnum(l[1]*math.Pi/180))
				fmt.Fprintf(&b, "angular_limit/lower = %s\n", fnum(l[0]*math.Pi/180))
			}
			if m := j.Motor; m != nil {
				b.WriteString("motor/enable = true\n")
				fmt.Fprintf(&b, "motor/target_velocity = %s\n", fnum(m.Velocity*math.Pi/180))
				fmt.Fprintf(&b, "motor/max_impulse = %s\n", fnum(m.MaxForce))
			}
		case Slider:
			if l := j.Limits; l != nil {
				fmt.Fprintf(&b, "linear_limit/upper_distance = %s\n", fnum(l[1]))
				fmt.Fprintf(&b, "linear_limit/lower_distance = %s\n", fnum(l[0]))
			} else {
				// Lower above upper frees the slide.
				b.WriteString("linear_limit/upper_distance = 0\nlinear_limit/lower_distance = 1\n")
			}
		}
		fmt.Fprintf(&b, "metadata/kiln_joint = %q\n", j.Type)
	}
	return []byte(b.String())
}

// relPath is target relative to dir with forward slashes, or target's base name when it has none.
func relPath(dir, target string) string {
	rel, err := filepath.Rel(dir, target)
	if err != nil {
		return filepath.Base(target)
	}
	return filepath.ToSlash(rel)
}
