package physprop

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/physics3d"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const nsgoStep = time.Second / 60

// furnitureModel is a 0.9 m by 2 m wooden door with a metal handle near its +X edge, hung in a frame with 5 cm gaps around it so it swings clear; a wooden desk with a drawer in front of it, apart from it by 2 cm; and a shelf board on its own.
func furnitureModel(t *testing.T, path string) {
	t.Helper()
	door := []tprim{boxPrim([3]float32{0, 0, -0.025}, [3]float32{0.9, 2, 0.025}, 0), boxPrim([3]float32{0.75, 0.95, 0.025}, [3]float32{0.85, 1.0, 0.1}, 1)}
	frame := []tprim{
		boxPrim([3]float32{-0.15, 0, -0.05}, [3]float32{-0.05, 2.15, 0.05}, 0),
		boxPrim([3]float32{0.95, 0, -0.05}, [3]float32{1.05, 2.15, 0.05}, 0),
		boxPrim([3]float32{-0.05, 2.05, -0.05}, [3]float32{0.95, 2.15, 0.05}, 0),
	}
	desk := []tprim{boxPrim([3]float32{3, 0, -1}, [3]float32{4, 0.8, 0}, 0)}
	drawer := []tprim{boxPrim([3]float32{3.1, 0.5, 0.02}, [3]float32{3.9, 0.7, 0.42}, 0)}
	shelf := []tprim{boxPrim([3]float32{6, 1.5, -0.15}, [3]float32{6.6, 1.55, 0.15}, 0)}
	writeTestGLB(t, path, []tnode{
		{name: "Room", mesh: -1, children: []int{1, 2, 3, 4, 5}},
		{name: "Frame", mesh: 0}, {name: "Door", mesh: 1}, {name: "Desk", mesh: 2}, {name: "Drawer", mesh: 3}, {name: "Shelf", mesh: 4},
	}, [][]tprim{frame, door, desk, drawer, shelf}, []string{"wood", "metal"})
}

// writeFurniture runs physprop -engine nsgo on the furniture: the door hinged to its frame opening 0 to 90 degrees, the drawer sliding 0 to 0.4 m out of the desk, and the shelf fixed to the wall until 400 N pulls on it.
func writeFurniture(t *testing.T, dir string) Report {
	t.Helper()
	in := filepath.Join(dir, "furniture.glb")
	furnitureModel(t, in)
	var specs []JointSpec
	for _, f := range []string{"hinge:Door,to=Frame,axis=auto,limits=0,90", "slider:Drawer,to=Desk,axis=0,0,1,pivot=3.5,0.6,0.22,limits=0,0.4", "fixed:Shelf,pivot=6.3,1.55,-0.15,break=400"} {
		s, err := ParseJointFlag(f)
		if err != nil {
			t.Fatal(err)
		}
		specs = append(specs, s)
	}
	rep, err := Write(in, filepath.Join(dir, "out", "furniture.glb"), Options{Engines: []string{"nsgo"}, Joints: specs})
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

// nsgoPhysics builds the prefab rep wrote with NSGo Game, edit changing it first, and its 3D physics at twenty solver iterations.
func nsgoPhysics(t *testing.T, rep Report, edit func(*sceneformat.SceneDoc)) *scenemodel.Physics {
	t.Helper()
	raw, err := os.ReadFile(rep.NSGo.Scene)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := sceneformat.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if edit != nil {
		edit(doc)
	}
	built, err := scenemodel.Build(doc, scene3d.NewScene().Root(), scenemodel.NewAssets(os.DirFS(filepath.Dir(rep.NSGo.Scene))))
	if err != nil {
		t.Fatal(err)
	}
	ph, err := scenemodel.BuildPhysics(built, &sceneformat.PhysicsSettings{SolverIterations3D: 20}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return ph
}

func findObject(t *testing.T, doc *sceneformat.SceneDoc, id string) *sceneformat.ObjectDoc {
	t.Helper()
	for i := range doc.Layers[0].Objects {
		if o := &doc.Layers[0].Objects[i]; o.ID == id {
			return o
		}
	}
	t.Fatalf("the prefab has no object %q", id)
	return nil
}

// num is a YAML number, which decodes to an int when whole.
func num(v any) float64 {
	switch n := v.(type) {
	case int:
		return float64(n)
	case float64:
		return n
	}
	return math.NaN()
}

func hasNote(rep *NSGoReport, subject, value, handling string) bool {
	for _, n := range rep.Notes {
		if n.Subject == subject && n.Value == value && n.Handling == handling {
			return true
		}
	}
	return false
}

func TestNSGoPrefab(t *testing.T) {
	dir := t.TempDir()
	rep := writeFurniture(t, dir)
	n := rep.NSGo
	if n == nil || n.Scene != filepath.Join(dir, "out", "furniture.physprop.scene.yaml") {
		t.Fatalf("nsgo report %+v", n)
	}
	raw, err := os.ReadFile(n.Scene)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := sceneformat.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := sceneformat.Validate(doc); err != nil {
		t.Fatal(err)
	}
	// The door, drawer and shelf are bodies, the frame and desk static meshes, and each joint an object of its own.
	for _, b := range rep.Bodies {
		o := findObject(t, doc, b.Node)
		body := o.Components[sceneformat.Body3DComponentName].(map[string]any)
		if o.Model != "furniture.glb" || o.ModelNode != b.Node || body["kind"] != "dynamic" || body["mass"] != b.Mass || body["physicsMaterial"] != "wood.physics.yaml" {
			t.Errorf("%s: model %q node %q body3d %v, want it drawing its node as a dynamic body of %g kg in wood", b.Node, o.Model, o.ModelNode, body, b.Mass)
		}
		shapes := o.Components[sceneformat.Collider3DComponentName].(map[string]any)["shapes"].([]any)
		if len(shapes) != 1 || shapes[0].(map[string]any)["node"] != b.Node {
			t.Errorf("%s collider shapes %v, want the hull of its own mesh", b.Node, shapes)
		}
		// body3d carries kiln's centre of mass and principal inertia, rather than NSGo Game deriving them from the collider at uniform density.
		if com, in := body["centerOfMass"], body["inertia"]; len(anyList(com)) != 3 || num(anyList(com)[1]) != b.CenterOfMass[1] || len(anyList(in)) != 3 || num(anyList(in)[0]) != b.InertiaDiagonal[0] || body["inertiaRotation"] == nil {
			t.Errorf("%s body3d %v, want centre of mass %v and inertia %v", b.Node, body, b.CenterOfMass, b.InertiaDiagonal)
		}
		if hasNote(n, b.Node, "centerOfMass", Approximated) || hasNote(n, b.Node, "inertia", Approximated) {
			t.Errorf("%s: centre of mass or inertia noted as approximated in %+v", b.Node, n.Notes)
		}
	}
	if !hasNote(n, "Door", "surfaces", Approximated) {
		t.Error("the door is wood and metal: want its single material noted")
	}
	for _, s := range []string{"Frame", "Desk"} {
		col := findObject(t, doc, s).Components[sceneformat.Collider3DComponentName].(map[string]any)
		if col["shape"] != "trimesh" {
			t.Errorf("%s collider %v, want a static triangle mesh", s, col)
		}
	}
	hinge := findObject(t, doc, "Door_hinge").Components[sceneformat.Joint3DComponentName].(map[string]any)
	// The door hangs on the static frame: joint3d anchors it to the frame's triangle mesh, about the reversed axis, with no anchor body of its own.
	hingeObject := findObject(t, doc, "Door_hinge")
	if hinge["kind"] != "hinge" || hinge["bodyA"] != "Door" || hinge["bodyB"] != "Frame" || num(hinge["axisY"]) != 1 || num(hinge["max"]) != math.Pi/2 || hingeObject.Components[sceneformat.Body3DComponentName] != nil {
		t.Errorf("door hinge %v on %v", hinge, hingeObject.Components)
	}
	if shelf := findObject(t, doc, "Shelf_fixed").Components[sceneformat.Joint3DComponentName].(map[string]any); num(shelf["breakForce"]) != 400 || shelf["breakTorque"] != nil {
		t.Errorf("shelf joint %v, want breakForce 400", shelf)
	}
	// The materials load as NSGo Game physics materials with the surfaces' friction and restitution.
	if len(n.Materials) != 1 || filepath.Base(n.Materials[0]) != "wood.physics.yaml" {
		t.Fatalf("materials %v, want wood's", n.Materials)
	}
	data, err := os.ReadFile(n.Materials[0])
	if err != nil {
		t.Fatal(err)
	}
	r, err := resource.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if pm, ok := r.(*resource.PhysicsMaterial); !ok || *pm.Friction != 0.45 || *pm.Restitution != 0.2 || pm.StaticFriction == nil || pm.FrictionCombine == "" {
		t.Errorf("wood material %+v", r)
	}
	if hasNote(n, "wood.physics.yaml", "staticFriction", Dropped) || hasNote(n, "wood.physics.yaml", "combine", Dropped) {
		t.Error("wood's static friction or combine modes noted as dropped")
	}
	if len(rep.Written) != 4 {
		t.Errorf("written %v, want the model, its sidecar, the prefab and one material", rep.Written)
	}
}

func TestNSGoHingeAndSlider(t *testing.T) {
	dir := t.TempDir()
	rep := writeFurniture(t, dir)
	run := func() (physics3d.Vec3, physics3d.Quat, physics3d.Vec3) {
		ph := nsgoPhysics(t, rep, nil)
		hinge, ok := ph.Joints["Door_hinge"].(*physics3d.HingeJoint)
		slider, ok2 := ph.Joints["Drawer_slider"].(*physics3d.SliderJoint)
		if !ok || !ok2 {
			t.Fatalf("joints %v", ph.Joints)
		}
		door, drawer := ph.Bodies["Door"], ph.Bodies["Drawer"]
		const deg = 180 / math.Pi
		maxAngle, minAngle, maxSlide, minSlide, worstGap := -math.MaxFloat64, math.MaxFloat64, -math.MaxFloat64, math.MaxFloat64, 0.0
		// Push the door's free edge and the drawer's front outward for three seconds, then back for four.
		for frame := range 420 {
			sign := float32(1)
			if frame >= 180 {
				sign = -1
			}
			edge := door.Pos.Add(door.Rot.RotateVec(physics3d.Vec3{X: 0.9, Y: 1}))
			door.ApplyImpulseAtPoint(physics3d.Vec3{Z: 40 * sign / 60}, edge)
			drawer.ApplyImpulse(drawer.Rot.RotateVec(physics3d.Vec3{Z: 60 * sign / 60}))
			ph.Step(nsgoStep)
			a, s := float64(hinge.Angle())*deg, float64(slider.Translation())
			maxAngle, minAngle, maxSlide, minSlide = max(maxAngle, a), min(minAngle, a), max(maxSlide, s), min(minSlide, s)
			worstGap = max(worstGap, jointGap(hinge.BodyA, hinge.BodyB, hinge.LocalAnchorA, hinge.LocalAnchorB))
			if frame == 179 && (a < 85 || s < 0.38) {
				t.Errorf("after pushing for 3 s the door is at %g deg and the drawer %g m out, want them at their 90 deg and 0.4 m stops", a, s)
			}
		}
		if maxAngle > 92 || minAngle < -2 || maxSlide > 0.41 || minSlide < -0.01 {
			t.Errorf("the door swung over [%g, %g] deg and the drawer slid over [%g, %g] m, want them within [0, 90] and [0, 0.4]", minAngle, maxAngle, minSlide, maxSlide)
		}
		if a, s := float64(hinge.Angle())*deg, float64(slider.Translation()); a > 5 || s > 0.02 {
			t.Errorf("pushed back the door ends at %g deg and the drawer %g m out, want both closed", a, s)
		}
		if worstGap > 0.01 {
			t.Errorf("the hinge came %g m apart", worstGap)
		}
		t.Logf("door [%.2f, %.2f] deg, drawer [%.4f, %.4f] m, hinge gap %.4f m", minAngle, maxAngle, minSlide, maxSlide, worstGap)
		return door.Pos, door.Rot, drawer.Pos
	}
	p1, r1, d1 := run()
	p2, r2, d2 := run()
	if p1 != p2 || r1 != r2 || d1 != d2 {
		t.Errorf("two runs end at %v %v %v and %v %v %v, want the same", p1, r1, d1, p2, r2, d2)
	}
}

func TestNSGoJointBreaks(t *testing.T) {
	dir := t.TempDir()
	rep := writeFurniture(t, dir)
	ph := nsgoPhysics(t, rep, nil)
	shelf := ph.Bodies["Shelf"]
	start := shelf.Pos
	// The shelf's own weight, about 63 N, stays far under its 400 N break force for a second.
	for range 60 {
		ph.Step(nsgoStep)
	}
	if _, ok := ph.Joints["Shelf_fixed"]; !ok || shelf.Pos.Sub(start).Len() > 0.01 {
		t.Fatalf("the shelf moved %v under its own weight, want it held", shelf.Pos.Sub(start))
	}
	// 1000 N downward is past it.
	for range 30 {
		shelf.ApplyImpulse(physics3d.Vec3{Y: -1000.0 / 60})
		ph.Step(nsgoStep)
	}
	if _, ok := ph.Joints["Shelf_fixed"]; ok {
		t.Fatal("the shelf joint holds 1000 N, want it broken past 400")
	}
	if fell := start.Y - shelf.Pos.Y; fell < 0.3 {
		t.Errorf("the shelf fell %g m once its joint broke, want it falling", fell)
	}
}

// cratesModel is a 0.5 m wooden crate and a 0.3 m iron one, half a metre above the floor at y = 0.
func cratesModel(t *testing.T, path string) {
	t.Helper()
	writeTestGLB(t, path, []tnode{{name: "WoodCrate", mesh: 0}, {name: "IronCrate", mesh: 1}}, [][]tprim{
		{boxPrim([3]float32{-0.25, 0.5, -0.25}, [3]float32{0.25, 1, 0.25}, 0)},
		{boxPrim([3]float32{1.85, 0.5, -0.15}, [3]float32{2.15, 0.8, 0.15}, 1)},
	}, []string{"wood", "metal"})
}

func TestNSGoDroppedCratesSettle(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "crates.glb")
	cratesModel(t, in)
	rep, err := Write(in, filepath.Join(dir, "crates-physprop.glb"), Options{Engines: []string{"nsgo"}})
	if err != nil {
		t.Fatal(err)
	}
	run := func() map[string]physics3d.Vec3 {
		ph := nsgoPhysics(t, rep, nil)
		ph.World.AddBody(physics3d.NewStaticBody(physics3d.BoxShape(physics3d.Box{HalfExtents: physics3d.Vec3{X: 20, Y: 1, Z: 20}}), physics3d.Vec3{Y: -1}))
		for range 180 {
			ph.Step(nsgoStep)
		}
		out := map[string]physics3d.Vec3{}
		for _, b := range rep.Bodies {
			body := ph.Bodies[b.Node]
			if body.Mass != float32(b.Mass) {
				t.Errorf("%s weighs %g kg in NSGo Game, want kiln's %g", b.Node, body.Mass, b.Mass)
			}
			// It fell half a metre and rests on the floor, its node half a metre lower.
			if math.Abs(float64(body.Pos.Y)+0.5) > 0.01 || body.Vel.Len() > 0.01 {
				t.Errorf("%s ends at y %g moving %g m/s, want it resting on the floor at -0.5", b.Node, body.Pos.Y, body.Vel.Len())
			}
			out[b.Node] = body.Pos
			// The same push moves each by its own mass.
			v0 := body.Vel.X
			body.ApplyImpulse(physics3d.Vec3{X: 50})
			if dv := float64(body.Vel.X - v0); math.Abs(dv-50/b.Mass) > 1e-4*dv {
				t.Errorf("%s took 50 N*s to %g m/s, want %g for its %g kg", b.Node, dv, 50/b.Mass, b.Mass)
			}
		}
		return out
	}
	a, b := run(), run()
	for k, v := range a {
		if b[k] != v {
			t.Errorf("%s ends at %v then %v, want the same", k, v, b[k])
		}
	}
}

func TestNSGoBuoyantCrateFloats(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "crate.glb")
	writeTestGLB(t, in, []tnode{{name: "Crate", mesh: 0}}, [][]tprim{{boxPrim([3]float32{-0.5, 0, -0.5}, [3]float32{0.5, 1, 0.5}, 0)}}, []string{"wood"})
	rep, err := Write(in, filepath.Join(dir, "crate-physprop.glb"), Options{Engines: []string{"nsgo"}, Buoyancy: &BuoyancyOptions{}})
	if err != nil {
		t.Fatal(err)
	}
	bu := rep.Bodies[0].Buoyancy
	// Wood at 700 kg/m³ floats with 0.7 m of its metre under water.
	if !bu.Floats || math.Abs(bu.Waterline-0.7) > 1e-6 {
		t.Fatalf("buoyancy %+v, want the crate floating at 0.7 m", bu)
	}
	if !hasNote(rep.NSGo, "Crate", "pontoons", Dropped) || !hasNote(rep.NSGo, "Crate", "stability", Dropped) || hasNote(rep.NSGo, "Crate", "waterline", Approximated) {
		t.Errorf("notes %+v: want the pontoons and stability dropped and a box's waterline kept", rep.NSGo.Notes)
	}
	run := func() float32 {
		// Dropped from 0.3 m above where it floats.
		ph := nsgoPhysics(t, rep, func(doc *sceneformat.SceneDoc) {
			o := findObject(t, doc, "Crate")
			o.Y += 0.3
			water := findObject(t, doc, "Crate_water").Components[sceneformat.Trigger3DComponentName].(map[string]any)
			if num(water["fluidDensity"]) != 1000 {
				t.Fatalf("water %v", water)
			}
		})
		crate := ph.Bodies["Crate"]
		for range 600 {
			ph.Step(nsgoStep)
		}
		if math.Abs(float64(crate.Pos.Y)) > 0.02 || crate.Vel.Len() > 0.02 {
			t.Errorf("the crate ends at y %g moving %g m/s, want it floating at its rest pose, kiln's 0.7 m waterline", crate.Pos.Y, crate.Vel.Len())
		}
		return crate.Pos.Y
	}
	if a, b := run(), run(); a != b {
		t.Errorf("two runs end at %g and %g, want the same", a, b)
	}
}

func TestNSGoModelOutsidePrefabDir(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "crate.glb")
	cratesModel(t, in)
	_, err := Write(in, filepath.Join(dir, "models", "crate.glb"), Options{Engines: []string{"nsgo"}, OutDir: filepath.Join(dir, "scenes")})
	if err == nil || !strings.Contains(err.Error(), "-out-dir") {
		t.Errorf("a prefab beside the model's directory: %v, want an error naming -out-dir", err)
	}
}

// jointGap returns how far apart a joint's two anchors are in world space. A nil body is the world, its anchor a world position.
func jointGap(a, b *physics3d.Body, la, lb physics3d.Vec3) float64 {
	anchor := func(b *physics3d.Body, l physics3d.Vec3) physics3d.Vec3 {
		if b == nil {
			return l
		}
		return b.Pos.Add(b.Rot.RotateVec(l))
	}
	return float64(anchor(a, la).Sub(anchor(b, lb)).Len())
}

// anyList is v as a YAML list, nil when it is not one.
func anyList(v any) []any {
	l, _ := v.([]any)
	return l
}
