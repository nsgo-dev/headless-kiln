package physprop

import (
	"fmt"
	"io/fs"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/collision"
)

// NSGoReport is what -engine nsgo wrote: the prefab scene, the physics materials it names, and every physprop value the prefab carries only approximately or not at all.
type NSGoReport struct {
	Scene     string     `json:"scene"`
	Materials []string   `json:"materials"`
	Notes     []NSGoNote `json:"notes"`
}

// NSGoNote is one physprop value with no NSGo Game field of its own: Handling is approximated when NSGo Game derives a near value itself, and dropped when nothing in the prefab carries it. Subject is the body, joint or physics material file it belongs to.
type NSGoNote struct {
	Subject  string `json:"subject"`
	Value    string `json:"value"`
	Handling string `json:"handling"`
	Detail   string `json:"detail"`
}

// Handling of a value the prefab cannot carry as it is.
const (
	Approximated = "approximated"
	Dropped      = "dropped"
)

// NSGoAnchorRadius is the radius in metres of the sphere collider of the static body a joint to the world or to a static node holds its body to, and NSGoAnchorDrop how far under the pivot the sphere sits. joint3d needs a body on both sides (sceneformat/physics_joint3d.go resolveJoint3DComponent, NSGo Game v0.7.0), and a static node is a triangle mesh with no body; the anchor body stays at the pivot, where the joint takes its anchor from, while its collider sits out of the way of everything else. https://github.com/nsgo-dev/nsgo-game/issues/4207
const (
	NSGoAnchorRadius = 0.001
	NSGoAnchorDrop   = 1000
)

// NSGoFluidDrag is the linear and angular fluid drag, per second, of the water volume -buoyancy adds, which settles a floating body instead of leaving it bobbing.
const NSGoFluidDrag = 2

// nsgoFiles returns the NSGo Game prefab of an, which draws the model at modelRel (its path from the prefab's directory), and the physics materials it names, with the report and any warnings. Each body is an object drawing its node with a dynamic body3d of its mass and its surface's physics material, colliding as the convex hulls of its meshes or as its kiln collision nodes; each static node an object with a static triangle mesh; each joint a joint3d at its pivot with the node as bodyB, so its limits keep their sign; and with -buoyancy each body a trigger3d water volume with its fluid density, its surface at the body's waterline.
func nsgoFiles(an *Analysis, modelRel, stem string) ([]File, *NSGoReport, []string, error) {
	if !fs.ValidPath(modelRel) {
		return nil, nil, nil, fmt.Errorf("physprop: -engine nsgo names the model by its path from the prefab's directory, as NSGo Game reads paths from the project root, and %q leaves it; give -out-dir the model's directory or one above it", modelRel)
	}
	doc := an.doc
	surfaces := map[string]authorglb.SurfaceType{}
	for _, s := range authorglb.BuiltinSurfaceTypes() {
		surfaces[s.Name] = s
	}
	rep := &NSGoReport{Scene: stem + ".physprop.scene.yaml", Materials: []string{}, Notes: []NSGoNote{}}
	var warnings []string
	note := func(subject, value, handling, format string, args ...any) {
		rep.Notes = append(rep.Notes, NSGoNote{Subject: subject, Value: value, Handling: handling, Detail: fmt.Sprintf(format, args...)})
	}
	used := map[string]bool{}
	material := func(surface string) string {
		if _, ok := surfaces[surface]; !ok {
			surface = authorglb.SurfaceDefault
		}
		used[surface] = true
		return surface + ".physics.yaml"
	}
	byName := map[string]int{}
	for _, n := range doc.Nodes {
		byName[n.Name]++
	}
	isBody := make([]bool, len(doc.Nodes))
	ids := map[string]bool{}
	for _, b := range an.Bodies {
		isBody[b.Index], ids[b.Node] = true, true
	}
	for _, s := range an.Statics {
		ids[s.Node] = true
	}
	id := func(base string) string {
		s := base
		for n := 2; ids[s]; n++ {
			s = fmt.Sprintf("%s_%d", base, n)
		}
		ids[s] = true
		return s
	}
	component := func(fields map[string]any) map[string]any {
		fields["version"] = sceneformat.PhysicsComponentVersion
		return fields
	}

	var objs []sceneformat.ObjectDoc
	for _, b := range an.Bodies {
		o := nsgoNodeObject(doc, b.Index, modelRel)
		o.Components = map[string]any{sceneformat.Body3DComponentName: component(map[string]any{"kind": "dynamic", "mass": b.Mass, "physicsMaterial": material(b.surface)})}
		if len(b.colliders) == 0 {
			// One convex hull per drawing node, which leaves out the meshes of bodies under this one that the object also draws.
			shapes := make([]any, 0, len(b.draws))
			for _, d := range b.draws {
				if byName[doc.Nodes[d].Name] != 1 {
					shapes = nil
					break
				}
				shapes = append(shapes, map[string]any{"shape": "convex", "node": doc.Nodes[d].Name})
			}
			col := map[string]any{"shapes": shapes}
			if shapes == nil {
				col = map[string]any{"shape": "convex"}
				note(b.Node, "collider", Approximated, "a node it draws shares its name with another, which a convex shape cannot name, so it collides as one hull of everything its object draws")
			}
			o.Components[sceneformat.Collider3DComponentName] = component(col)
		}
		objs = append(objs, o)
		com, d := b.CenterOfMass, b.InertiaDiagonal
		note(b.Node, "centerOfMass", Approximated, "body3d has no centre of mass: NSGo Game puts it at its collider's centroid at uniform density; kiln's is (%s, %s, %s) m in the node's space", fnum(com[0]), fnum(com[1]), fnum(com[2]))
		note(b.Node, "inertia", Approximated, "body3d has no inertia: NSGo Game computes it from its collider and mass; kiln's principal moments are (%s, %s, %s) kg*m^2", fnum(d[0]), fnum(d[1]), fnum(d[2]))
		if len(b.Surfaces) > 1 {
			note(b.Node, "surfaces", Approximated, "it is %s, and a body takes one physics material: the dominant %s's", strings.Join(b.Surfaces, ", "), b.surface)
		}
	}
	for _, s := range an.Statics {
		o := nsgoNodeObject(doc, s.Index, modelRel)
		o.Components = map[string]any{
			sceneformat.Body3DComponentName:     component(map[string]any{"kind": "static", "physicsMaterial": material(nsgoStaticSurface(doc, s.Index, isBody))}),
			sceneformat.Collider3DComponentName: component(map[string]any{"shape": "trimesh"}),
		}
		objs = append(objs, o)
	}

	for _, b := range an.Bodies {
		bu := b.Buoyancy
		if bu == nil {
			continue
		}
		lo, hi := solidBounds(b.solid)
		m := max(0.5, 0.5*max(hi.X-lo.X, hi.Z-lo.Z))
		bottom := lo.Y - (hi.Y - lo.Y) - 1
		o := sceneformat.ObjectDoc{ID: id(b.Node + "_water"), X: float32(r6((lo.X + hi.X) / 2)), Y: float32(r6((bu.Waterline + bottom) / 2)), PosZ: float32(r6((lo.Z + hi.Z) / 2))}
		o.Components = map[string]any{sceneformat.Trigger3DComponentName: component(map[string]any{
			"shape":            "box",
			"width":            r6(hi.X - lo.X + 2*m),
			"height":           r6(bu.Waterline - bottom),
			"depth":            r6(hi.Z - lo.Z + 2*m),
			"fluidDensity":     bu.FluidDensity,
			"fluidLinearDrag":  NSGoFluidDrag,
			"fluidAngularDrag": NSGoFluidDrag,
		})}
		objs = append(objs, o)
		if len(bu.Pontoons) > 0 {
			note(b.Node, "pontoons", Dropped, "NSGo Game's fluid area lifts a body at its centre of mass by the share of its bounds under water, so the %d pontoons are not used", len(bu.Pontoons))
		}
		note(b.Node, "stability", Dropped, "the fluid area applies no righting moment, so the metacentric heights (roll %s m, pitch %s m) do not carry over", fnum(bu.GMRoll), fnum(bu.GMPitch))
		// NSGo Game buoys the share of the body's bounds under water times its collider's volume, so it floats where that share holds its mass.
		cols := b.colliders
		if len(cols) == 0 {
			cols = b.draws
		}
		if vol, clo, chi := nsgoHullVolume(doc, cols); vol > 0 && chi.Y > clo.Y {
			frac := b.Mass / (bu.FluidDensity * vol)
			if frac >= 1 {
				if bu.Floats {
					note(b.Node, "waterline", Approximated, "its collider holds %s m^3, too little for its %s kg to float in NSGo Game, which sinks it", fnum(vol), fnum(b.Mass))
				}
			} else if off := bu.Waterline - frac*(chi.Y-clo.Y) - clo.Y; math.Abs(off) > 1e-3 {
				note(b.Node, "waterline", Approximated, "NSGo Game buoys the share of its collider's bounds under water times its %s m^3: in water at kiln's waterline %s m it settles %s m from the rest pose", fnum(vol), fnum(bu.Waterline), fnum(off))
			}
		}
	}

	dynamic := map[string]bool{}
	for _, b := range an.Bodies {
		dynamic[b.Node] = true
	}
	for _, j := range an.Joints {
		o := sceneformat.ObjectDoc{ID: id(j.Name), X: float32(j.Pivot[0]), Y: float32(j.Pivot[1]), PosZ: float32(j.Pivot[2]), Components: map[string]any{}}
		joint := map[string]any{"kind": j.Type, "bodyB": j.Node}
		if dynamic[j.To] {
			joint["bodyA"] = j.To
		} else {
			// The world, or a static node, which is a triangle mesh with no body: a static anchor at the pivot holds the joint, as both stand still.
			o.Components[sceneformat.Body3DComponentName] = component(map[string]any{"kind": "static"})
			o.Components[sceneformat.Collider3DComponentName] = component(map[string]any{"shape": "sphere", "radius": NSGoAnchorRadius, "offsetY": -NSGoAnchorDrop})
		}
		unit := 1.0
		if j.Type == Hinge {
			unit = math.Pi / 180
		}
		if j.Type != Fixed {
			joint["axisX"], joint["axisY"], joint["axisZ"] = j.Axis[0], j.Axis[1], j.Axis[2]
		}
		if l := j.Limits; l != nil {
			joint["limits"], joint["min"], joint["max"] = true, l[0]*unit, l[1]*unit
		}
		if mo := j.Motor; mo != nil {
			joint["motorTargetVel"], joint["motorMax"] = mo.Velocity*unit, mo.MaxForce
			note(j.Name, "motor.damping", Approximated, "joint3d's motor holds its speed with up to motorMax and has no gain, where kiln's drive pulls with a gain of %s per unit of speed error", fnum(motorGain(mo)))
		}
		if sp := j.Spring; sp != nil {
			joint["driveTarget"], joint["driveStiffness"], joint["driveDamping"] = sp.Target*unit, sp.Stiffness, sp.Damping
		}
		if br := j.Break; br != nil {
			if br.Force > 0 {
				joint["breakForce"] = br.Force
			}
			if br.Torque > 0 {
				joint["breakTorque"] = br.Torque
			}
		}
		o.Components[sceneformat.Joint3DComponentName] = component(joint)
		objs = append(objs, o)
	}

	warnings = append(warnings, nsgoCoverage(doc, an)...)
	scene := &sceneformat.SceneDoc{Version: sceneformat.CurrentVersion, Name: stem + " physics", Layers: []sceneformat.LayerDoc{{Name: "main", Objects: objs}}}
	if err := sceneformat.Validate(scene); err != nil {
		return nil, nil, nil, fmt.Errorf("physprop: validate %s: %w", rep.Scene, err)
	}
	data, err := sceneformat.Encode(scene)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("physprop: encode %s: %w", rep.Scene, err)
	}
	files := []File{{Name: rep.Scene, Data: data}}
	for _, name := range slices.Sorted(maps.Keys(used)) {
		s := surfaces[name]
		data, err := authorglb.NSGoPhysicsMaterial(s)
		if err != nil {
			return nil, nil, nil, err
		}
		file := name + ".physics.yaml"
		files = append(files, File{Name: file, Data: data})
		rep.Materials = append(rep.Materials, file)
		note(file, "staticFriction", Dropped, "a physics material has one friction: %s's dynamic %s goes in, its static %s does not", name, fnum(s.Friction), fnum(s.StaticFriction))
		note(file, "combine", Dropped, "a physics material has no combine modes: %s's %s friction and %s restitution combine do not carry over", name, s.FrictionCombine, s.BounceCombine)
	}
	return files, rep, warnings, nil
}

// motorGain is the gain kiln's drive pulls a motor's speed with: its damping, or its maxForce when that is zero.
func motorGain(m *Motor) float64 {
	if m.Damping > 0 {
		return m.Damping
	}
	return m.MaxForce
}

// nsgoNodeObject is an object drawing node i of the model at modelRel and its descendants, placed at the node's world transform, which replaces the node's own.
func nsgoNodeObject(doc *gltf.Document, i int, modelRel string) sceneformat.ObjectDoc {
	n := doc.Nodes[i]
	w := nodeWorld(n)
	r, s := w.rotation()
	t := w.translation()
	rx, ry, rz := eulerXYZ(matQuat(r))
	o := sceneformat.ObjectDoc{ID: n.Name, Model: modelRel, ModelNode: n.Name, X: float32(r6(t.X)), Y: float32(r6(t.Y)), PosZ: float32(r6(t.Z)), RotX: float32(r6(rx)), RotY: float32(r6(ry)), RotZ: float32(r6(rz))}
	scale := func(v float64) *float32 {
		if math.Abs(v-1) < 1e-9 {
			return nil
		}
		f := float32(r6(v))
		return &f
	}
	o.ScaleX, o.ScaleY, o.ScaleZ = scale(s[0]), scale(s[1]), scale(s[2])
	return o
}

// eulerXYZ returns the angles about fixed X, Y then Z (the rotation Rz * Ry * Rx) of a unit quaternion x, y, z, w, as NSGo Game's scene objects store rotation.
func eulerXYZ(q [4]float64) (rx, ry, rz float64) {
	x, y, z, w := q[0], q[1], q[2], q[3]
	rx = math.Atan2(2*(w*x+y*z), 1-2*(x*x+y*y))
	ry = math.Asin(max(-1, min(1, 2*(w*y-z*x))))
	rz = math.Atan2(2*(w*z+x*y), 1-2*(y*y+z*z))
	return rx, ry, rz
}

// nsgoStaticSurface is the surface tag covering most of the area of the triangles node i and its descendants draw, bodies left out, or the default surface.
func nsgoStaticSurface(doc *gltf.Document, i int, isBody []bool) string {
	area := map[string]float64{}
	var walk func(i int)
	walk = func(i int) {
		n := doc.Nodes[i]
		if n.Mesh >= 0 && n.Mesh < len(doc.Meshes) {
			w := nodeWorld(n)
			for _, pr := range doc.Meshes[n.Mesh].Primitives {
				s := authorglb.SurfaceDefault
				if pr.Material >= 0 && pr.Material < len(doc.Materials) {
					if tag := surfaceTag(doc.Materials[pr.Material].Extras); tag != "" {
						s = tag
					}
				}
				eachTriangle(pr, func(a, b, c math3d.Vec3) {
					pa, pb, pc := w.point(v64(a)), w.point(v64(b)), w.point(v64(c))
					area[s] += pb.Sub(pa).Cross(pc.Sub(pa)).Len() / 2
				})
			}
		}
		for _, ch := range n.Children {
			if !isBody[ch] {
				walk(ch)
			}
		}
	}
	walk(i)
	best := authorglb.SurfaceDefault
	for _, s := range slices.Sorted(maps.Keys(area)) {
		if area[s] > area[best] {
			best = s
		}
	}
	return best
}

func v64(p math3d.Vec3) cadcore.Vec3 {
	return cadcore.Vec3{X: float64(p.X), Y: float64(p.Y), Z: float64(p.Z)}
}

// eachTriangle calls f with the corners of each triangle of a triangle primitive.
func eachTriangle(pr gltf.Primitive, f func(a, b, c math3d.Vec3)) {
	if pr.Mode != gltf.ModeTriangles {
		return
	}
	n := len(pr.Positions)
	if pr.Indices == nil {
		for k := 0; k+2 < n; k += 3 {
			f(pr.Positions[k], pr.Positions[k+1], pr.Positions[k+2])
		}
		return
	}
	for k := 0; k+2 < len(pr.Indices); k += 3 {
		a, b, c := int(pr.Indices[k]), int(pr.Indices[k+1]), int(pr.Indices[k+2])
		if a < n && b < n && c < n {
			f(pr.Positions[a], pr.Positions[b], pr.Positions[c])
		}
	}
}

// nsgoHullVolume returns the summed volume of the convex hulls of the meshes of nodes, each in world space, and the bounds of those hulls.
func nsgoHullVolume(doc *gltf.Document, nodes []int) (vol float64, lo, hi cadcore.Vec3) {
	first := true
	for _, i := range nodes {
		n := doc.Nodes[i]
		if n.Mesh < 0 || n.Mesh >= len(doc.Meshes) {
			continue
		}
		w := nodeWorld(n)
		var pts []cadcore.Vec3
		for _, pr := range doc.Meshes[n.Mesh].Primitives {
			for _, p := range pr.Positions {
				pts = append(pts, w.point(v64(p)))
			}
		}
		h, err := collision.HullShape(pts)
		if err != nil {
			continue
		}
		tris := make([][3]cadcore.Vec3, len(h.Tris))
		for k, t := range h.Tris {
			tris[k] = [3]cadcore.Vec3{h.Verts[t[0]], h.Verts[t[1]], h.Verts[t[2]]}
		}
		hlo, hhi := solidBounds(tris)
		_, v := solidMoments(tris, 1, hlo.Add(hhi).Scale(0.5))
		vol += math.Abs(v)
		if first {
			lo, hi, first = hlo, hhi, false
		}
		lo = cadcore.Vec3{X: min(lo.X, hlo.X), Y: min(lo.Y, hlo.Y), Z: min(lo.Z, hlo.Z)}
		hi = cadcore.Vec3{X: max(hi.X, hhi.X), Y: max(hi.Y, hhi.Y), Z: max(hi.Z, hhi.Z)}
	}
	return vol, lo, hi
}

// solidBounds is the bounding box of tris.
func solidBounds(tris [][3]cadcore.Vec3) (lo, hi cadcore.Vec3) {
	if len(tris) == 0 {
		return lo, hi
	}
	lo, hi = tris[0][0], tris[0][0]
	for _, t := range tris {
		for _, p := range t {
			lo = cadcore.Vec3{X: min(lo.X, p.X), Y: min(lo.Y, p.Y), Z: min(lo.Z, p.Z)}
			hi = cadcore.Vec3{X: max(hi.X, p.X), Y: max(hi.Y, p.Y), Z: max(hi.Z, p.Z)}
		}
	}
	return lo, hi
}

// nsgoCoverage warns of the nodes the prefab draws twice, a body or static node under another one whose object draws it too, and of the drawing nodes it leaves out, under no body or static node.
func nsgoCoverage(doc *gltf.Document, an *Analysis) []string {
	owner := make([]string, len(doc.Nodes))
	var warnings []string
	var mark func(i int, by string)
	mark = func(i int, by string) {
		owner[i] = by
		for _, ch := range doc.Nodes[i].Children {
			mark(ch, by)
		}
	}
	var roots []int
	for _, b := range an.Bodies {
		roots = append(roots, b.Index)
	}
	for _, s := range an.Statics {
		roots = append(roots, s.Index)
	}
	slices.Sort(roots)
	for _, i := range roots {
		for p := doc.Nodes[i].Parent; p >= 0; p = doc.Nodes[p].Parent {
			if slices.Contains(roots, p) {
				warnings = append(warnings, fmt.Sprintf("nsgo: %s is under %s, whose object draws it too, so the prefab draws it twice", doc.Nodes[i].Name, doc.Nodes[p].Name))
				break
			}
		}
	}
	for _, i := range roots {
		if owner[i] == "" {
			mark(i, doc.Nodes[i].Name)
		}
	}
	var left []string
	for i, n := range doc.Nodes {
		if owner[i] != "" || n.Mesh < 0 {
			continue
		}
		if info, ok, err := gltf.ParseNodeCollider(n); err == nil && ok && !info.Draw {
			continue
		}
		top := true
		for p := n.Parent; p >= 0; p = doc.Nodes[p].Parent {
			if doc.Nodes[p].Mesh >= 0 && owner[p] == "" {
				top = false
				break
			}
		}
		if top {
			left = append(left, n.Name)
		}
	}
	if len(left) > 0 {
		warnings = append(warnings, fmt.Sprintf("nsgo: %s draw but are neither bodies nor joints' static nodes, so the prefab leaves them out", strings.Join(left, ", ")))
	}
	return warnings
}
