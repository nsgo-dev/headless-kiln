package clitests3

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/physics3d"
	"github.com/nsgo-dev/nsgo-game/pkg/physics3d/physics3dgltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// openCupCAD is an open cup, 0.8 m across and 0.6 m tall with 4 cm walls and a 6 cm base; lBracketCAD an L-shaped bracket with 0.2 m arms 0.8 m long, 0.3 m deep.
const (
	openCupCAD = `version: 1
name: cup
parts:
  - name: body
    primitive: revolve
    segments: 32
    profile: [[0, 0], [0.4, 0], [0.4, 0.6], [0.36, 0.6], [0.36, 0.06], [0, 0.06]]
`
	lBracketCAD = `version: 1
name: bracket
parts:
  - name: body
    primitive: extrude2d
    height: 0.3
    profile: [[0, 0], [0.8, 0], [0.8, 0.2], [0.2, 0.2], [0.2, 0.8], [0, 0.8]]
`
)

// writeCAD writes src as dir/name.cad.yaml and builds it with kiln cad and args into dir/name.glb.
func writeCAD(t *testing.T, dir, name, src string, args ...string) (string, clicore.CadResult) {
	t.Helper()
	in := filepath.Join(dir, name+".cad.yaml")
	if err := os.WriteFile(in, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, name+".glb")
	code, stdout, stderr := clitest1.RunCapture(t, append([]string{"cad", in, "-o", out, "-json"}, args...)...)
	if code != clicore.ExitOK {
		t.Fatalf("kiln cad %s: exit %d\n%s\n%s", name, code, stdout, stderr)
	}
	var doc clicore.CadResult
	clitest1.DecodeOne(t, stdout, &doc)
	return out, doc
}

// nodeMesh returns the positions and indices of the mesh a glTF node draws.
func nodeMesh(doc *gltf.Document, nc gltf.NodeCollider) ([]math3d.Vec3, []uint32) {
	var pos []math3d.Vec3
	var idx []uint32
	for _, p := range doc.Meshes[nc.MeshIndex].Primitives {
		base := uint32(len(pos))
		pos = append(pos, p.Positions...)
		for _, i := range p.Indices {
			idx = append(idx, base+i)
		}
	}
	return pos, idx
}

// TestCollisionDecomposeLoadsInNSGoGame decomposes a cup and an L-bracket with kiln cad -collision and reads the files back through NSGo Game's glTF loader and physics builder: every piece is a collision-only convex node whose mesh physics3d hulls within its vertex limit, and the pieces cover the mesh while leaving the cup's hollow open.
func TestCollisionDecomposeLoadsInNSGoGame(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct {
		name, src             string
		minPieces, maxPieces  int
		maxExcess             float64 // as a fraction of the mesh's volume
		singleHullExcessAbove float64
	}{
		{"bracket", lBracketCAD, 2, 2, 0.01, 0.4},
		{"cup", openCupCAD, 8, 32, 0.15, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path, res := writeCAD(t, dir, tc.name, tc.src, "-collision", "decompose")
			r := res.Collision
			if r == nil || r.Mode != "decompose:32" {
				t.Fatalf("collision report %+v", r)
			}
			n := len(r.Colliders)
			t.Logf("%s: %d pieces cover %.4f of %.4g m^3 with %.4g m^3 (%.1f%%) outside, overshoot %.4g m", tc.name, n, r.Coverage, r.MeshVolume, r.ExcessVolume, 100*r.ExcessVolume/r.MeshVolume, r.Overshoot)
			if n < tc.minPieces || n > tc.maxPieces {
				t.Errorf("%d pieces, want %d to %d", n, tc.minPieces, tc.maxPieces)
			}
			if r.Coverage < 0.99 || r.ExcessVolume > tc.maxExcess*r.MeshVolume {
				t.Errorf("pieces cover %g with %g m^3 outside a %g m^3 mesh", r.Coverage, r.ExcessVolume, r.MeshVolume)
			}

			doc := clitest1.LoadGLTF(t, path)
			ncs, err := doc.ColliderNodes()
			if err != nil {
				t.Fatal(err)
			}
			if len(ncs) != n {
				t.Fatalf("NSGo Game reads %d collider nodes, want %d", len(ncs), n)
			}
			for _, nc := range ncs {
				if nc.Kind != gltf.ColliderConvex || nc.Draw || nc.Tag != tc.name {
					t.Errorf("node %q: kind %q, draw %v, tag %q; want a collision-only convex node tagged %q", nc.NodeName, nc.Kind, nc.Draw, nc.Tag, tc.name)
				}
				pos, idx := nodeMesh(doc, nc)
				h, err := physics3d.ConvexHullFromMesh(pos, idx, physics3d.MaxHullVertices)
				if err != nil {
					t.Fatalf("node %q: physics3d hull: %v", nc.NodeName, err)
				}
				if len(pos) > physics3d.MaxHullVertices || h.NumVertices() > physics3d.MaxHullVertices {
					t.Errorf("node %q has %d corners (hull %d), more than %d", nc.NodeName, len(pos), h.NumVertices(), physics3d.MaxHullVertices)
				}
			}
			// The drawn mesh is untouched: only the model's own node remains drawable.
			if dn := doc.DrawableNodes(); len(dn) != 1 {
				t.Errorf("%d drawable nodes, want the model's one", len(dn))
			}
			built, err := physics3dgltf.BuildColliders(doc, physics3dgltf.ColliderOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if len(built.Bodies) != n || len(built.TriMeshes) != 0 {
				t.Errorf("BuildColliders made %d bodies and %d static meshes, want %d hull bodies", len(built.Bodies), len(built.TriMeshes), n)
			}
			for _, b := range built.Bodies {
				if b.Shape.Kind != physics3d.ShapeConvexHull {
					t.Errorf("body %q shape kind %v, want ShapeConvexHull", b.Tag, b.Shape.Kind)
				}
			}

			// A single hull fills the cup's hollow and the bracket's corner.
			_, one := writeCAD(t, dir, tc.name+"-hull", tc.src, "-collision", "hull")
			if h := one.Collision; h == nil || h.ExcessVolume < tc.singleHullExcessAbove*h.MeshVolume {
				t.Errorf("single hull %+v: want more than %g of the mesh outside", h, tc.singleHullExcessAbove)
			}
		})
	}
}

// TestCollisionDecomposeIsCompoundBodyInScene decomposes a cup with kiln mesh -collision decompose and drops it, on a dynamic body3d with no collider3d, into a scene run by NSGo Game's scenemodel.Build and BuildPhysics: the body's shape is a compound of one hull per piece, the hull nodes do not draw, the cup stands on the floor and a ball dropped into it rests on its base inside the walls rather than on a single hull's rim.
func TestCollisionDecomposeIsCompoundBodyInScene(t *testing.T) {
	dir := t.TempDir()
	plain, _ := writeCAD(t, dir, "cup", openCupCAD)
	out := filepath.Join(dir, "cup-col.glb")
	code, stdout, stderr := clitest1.RunCapture(t, "mesh", plain, "-collision", "decompose", "-o", out, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln mesh -collision decompose: exit %d\n%s\n%s", code, stdout, stderr)
	}
	pieces := 0
	ncs, err := clitest1.LoadGLTF(t, out).ColliderNodes()
	if err != nil {
		t.Fatal(err)
	}
	for _, nc := range ncs {
		if nc.Kind == gltf.ColliderConvex && !nc.Draw {
			pieces++
		}
	}
	if pieces < 2 {
		t.Fatalf("%d convex pieces, want a decomposition", pieces)
	}

	doc, err := sceneformat.Parse([]byte(`version: 4
layers:
  - name: level
    objects:
      - id: floor
        "y": -0.5
        components:
          collider3d: {version: 1, shape: box, width: 10, height: 1, depth: 10}
      - id: cup
        "y": 0.5
        model: cup-col.glb
        components:
          body3d: {version: 1, kind: dynamic, mass: 1}
      - id: ball
        "y": 1.5
        components:
          body3d: {version: 1, kind: dynamic, mass: 0.05}
          collider3d: {version: 1, shape: sphere, radius: 0.1}
`))
	if err != nil {
		t.Fatal(err)
	}
	built, err := scenemodel.Build(doc, scene3d.NewScene().Root(), scenemodel.NewAssets(os.DirFS(dir)))
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range built.Drawables {
		if strings.Contains(strings.ToLower(d.Node.Name), "colonly") {
			t.Errorf("collision-only node %q draws", d.Node.Name)
		}
	}
	ph, err := scenemodel.BuildPhysics(built, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	cup := ph.Bodies["cup"]
	if cup == nil || cup.Shape.Kind != physics3d.ShapeCompound || len(cup.Shape.Children) != pieces {
		t.Fatalf("cup body %+v, want a compound of %d hulls", cup, pieces)
	}
	for i, c := range cup.Shape.Children {
		if c.Shape.Kind != physics3d.ShapeConvexHull {
			t.Fatalf("cup child %d shape kind %v, want ShapeConvexHull", i, c.Shape.Kind)
		}
	}
	if cup.Static || cup.InvMass == 0 {
		t.Fatalf("cup body is not dynamic: %+v", cup)
	}
	for range 240 {
		ph.Step(time.Second / 60)
	}
	if y := ph.Bodies["cup"].Pos.Y; math.Abs(float64(y)) > 0.02 {
		t.Errorf("cup rests at y = %.4f, want 0 on the floor", y)
	}
	// The cup's base is 0.06 m thick and its rim 0.6 m high.
	if y := ph.Bodies["ball"].Pos.Y; math.Abs(float64(y)-0.16) > 0.03 {
		t.Errorf("ball rests at y = %.4f, want 0.16 on the cup's base", y)
	}
}

// writeTurnedBoxOBJ writes a 0.6 x 0.2 x 0.2 m box, its long side turned 30 degrees about Y and lifted 1 m, as an OBJ.
func writeTurnedBoxOBJ(t *testing.T, path string) math3d.Vec3 {
	t.Helper()
	c, s := math.Cos(math.Pi/6), math.Sin(math.Pi/6)
	var b strings.Builder
	for i := range 8 {
		x, y, z := 0.3*axisSign(i&1), 0.1*axisSign(i&2), 0.1*axisSign(i&4)
		fmt.Fprintf(&b, "v %g %g %g\n", c*x+s*z, y+1, -s*x+c*z)
	}
	for _, f := range [][4]int{{1, 5, 7, 3}, {2, 4, 8, 6}, {1, 2, 6, 5}, {3, 7, 8, 4}, {1, 3, 4, 2}, {5, 6, 8, 7}} {
		fmt.Fprintf(&b, "f %d %d %d %d\n", f[0], f[1], f[2], f[3])
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return math3d.Vec3{X: float32(c), Z: float32(-s)}
}

func axisSign(bit int) float64 {
	if bit != 0 {
		return 1
	}
	return -1
}

// TestCollisionBoxAndCapsuleInNSGoGame fits a box and a capsule to a turned box with kiln mesh -collision and checks the bodies physics3dgltf.BuildColliders builds from them: an oriented box of the same size and a capsule along its long side.
func TestCollisionBoxAndCapsuleInNSGoGame(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "turned.obj")
	long := writeTurnedBoxOBJ(t, in)
	for _, shape := range []string{"box", "capsule"} {
		out := filepath.Join(dir, shape+".glb")
		code, stdout, stderr := clitest1.RunCapture(t, "mesh", in, "-collision", shape, "-o", out, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("%s: exit %d\n%s\n%s", shape, code, stdout, stderr)
		}
		doc := clitest1.LoadGLTF(t, out)
		built, err := physics3dgltf.BuildColliders(doc, physics3dgltf.ColliderOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if len(built.Bodies) != 1 || len(built.TriMeshes) != 0 {
			t.Fatalf("%s: %d bodies and %d meshes, want one body", shape, len(built.Bodies), len(built.TriMeshes))
		}
		b := built.Bodies[0]
		if d := b.Pos.Sub(physics3d.Vec3{Y: 1}).Len(); d > 1e-5 {
			t.Errorf("%s: body at %v, want (0, 1, 0)", shape, b.Pos)
		}
		parallel := func(v physics3d.Vec3) bool {
			v = b.Rot.RotateVec(v).Norm()
			return math.Abs(float64(v.X*long.X+v.Y*long.Y+v.Z*long.Z)) > 0.9999
		}
		switch shape {
		case "box":
			if b.Shape.Kind != physics3d.ShapeBox {
				t.Fatalf("box: shape kind %v", b.Shape.Kind)
			}
			he := b.Shape.Box.HalfExtents
			axes := [3]physics3d.Vec3{{X: 1}, {Y: 1}, {Z: 1}}
			hs := [3]float32{he.X, he.Y, he.Z}
			found := false
			for a := range 3 {
				if math.Abs(float64(hs[a])-0.3) < 1e-5 && parallel(axes[a]) {
					found = true
				} else if math.Abs(float64(hs[a])-0.1) > 1e-5 {
					t.Errorf("box half extent %d = %g, want 0.1 or 0.3", a, hs[a])
				}
			}
			if !found {
				t.Errorf("box %v turned %v has no 0.3 m half extent along the box's long side", he, b.Rot)
			}
		case "capsule":
			if b.Shape.Kind != physics3d.ShapeCapsule {
				t.Fatalf("capsule: shape kind %v", b.Shape.Kind)
			}
			cp := b.Shape.Capsule
			// The circle round the 0.2 m square section, and a segment that keeps the end corners inside the caps.
			if math.Abs(float64(cp.Radius)-math.Sqrt(0.02)) > 1e-5 {
				t.Errorf("capsule radius %g, want %g", cp.Radius, math.Sqrt(0.02))
			}
			seg := cp.B.Sub(cp.A)
			if math.Abs(float64(seg.Len())-0.6) > 1e-4 || !parallel(seg.Norm()) {
				t.Errorf("capsule segment %v to %v, want 0.6 m along the box's long side", cp.A, cp.B)
			}
		}
	}
	if code, _, stderr := clitest1.RunCapture(t, "mesh", in, "-collision", "box", "-o", filepath.Join(dir, "box.obj")); code != clicore.ExitUsage || !strings.Contains(stderr, "-collision needs a .glb") {
		t.Errorf("-collision to .obj: exit %d, stderr %q", code, stderr)
	}
	if code, _, stderr := clitest1.RunCapture(t, "mesh", in, "-collision", "decompose:0", "-o", filepath.Join(dir, "x.glb")); code != clicore.ExitUsage || !strings.Contains(stderr, "decompose:N") {
		t.Errorf("-collision decompose:0: exit %d, stderr %q", code, stderr)
	}
}

// TestCollisionRenderOverlay renders the decomposed bracket with -colliders against a golden, and checks that the collision-only nodes do not draw: without the overlay the file renders as the plain model does.
func TestCollisionRenderOverlay(t *testing.T) {
	dir := t.TempDir()
	plain, _ := writeCAD(t, dir, "plain", lBracketCAD)
	withCol, _ := writeCAD(t, dir, "bracket", lBracketCAD, "-collision", "decompose")
	hash := func(path string, args ...string) (string, *image.RGBA) {
		t.Helper()
		out := filepath.Join(dir, strings.TrimSuffix(filepath.Base(path), ".glb")+strings.Join(args, "")+".png")
		code, stdout, stderr := clitest1.RunCapture(t, append([]string{"render", path, "-view", "iso", "-size", "64x36", "-device", "cpu", "-o", out, "-json"}, args...)...)
		if code != clicore.ExitOK {
			t.Fatalf("render %s: exit %d\n%s\n%s", path, code, stdout, stderr)
		}
		var doc climesh.RenderResult
		clitest1.DecodeOne(t, stdout, &doc)
		return doc.PixelSHA256, clitest1.ReadPNG(t, out)
	}
	a, _ := hash(plain)
	b, _ := hash(withCol)
	if a != b {
		t.Errorf("collision-only nodes changed the render: %s vs %s", a, b)
	}
	c, img := hash(withCol, "-colliders")
	if c == b {
		t.Errorf("-colliders drew nothing")
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "golden", "colliders.png"), img, clitest1.PixelTolerance)
}

// TestCheckColliders adds colliders to a plain bracket and holds kiln check's findings and report to them: a decomposition passes, a box far from the mesh misses it, an oversized box overshoots it and a box round one arm leaves the other uncovered.
func TestCheckColliders(t *testing.T) {
	dir := t.TempDir()
	good, _ := writeCAD(t, dir, "good", lBracketCAD, "-collision", "decompose")
	plain, _ := writeCAD(t, dir, "plain", lBracketCAD)
	code, stdout, _ := clitest1.RunCapture(t, "check", good, "-json")
	var doc cliassemble3.CheckResult
	clitest1.DecodeOne(t, stdout, &doc)
	if code != clicore.ExitOK || doc.Collision == nil || doc.Collision.Coverage < 0.999 || doc.Collision.ExcessVolume != 0 || len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Code != diag.CodeEdgesSharp {
		t.Fatalf("decomposed bracket: exit %d, collision %+v, diagnostics %v", code, doc.Collision, doc.Diagnostics)
	}
	if code, stdout, _ := clitest1.RunCapture(t, "check", plain); code != clicore.ExitOK || strings.Contains(stdout, "collision") {
		t.Errorf("a model without colliders: exit %d, output %q", code, stdout)
	}

	glb, err := os.ReadFile(plain)
	if err != nil {
		t.Fatal(err)
	}
	// box returns a collision-only box node with half extents h about c.
	box := func(name string, c, h [3]float64) scenecore2.GLBColliderNode {
		n := scenecore2.GLBColliderNode{Name: name + "-boxcolonly", Translation: c, Rotation: [4]float64{0, 0, 0, 1}}
		for i := range 8 {
			n.Positions = append(n.Positions, [3]float32{float32(h[0] * axisSign(i&1)), float32(h[1] * axisSign(i&2)), float32(h[2] * axisSign(i&4))})
		}
		n.Indices = []uint32{0, 4, 6, 0, 6, 2, 1, 3, 7, 1, 7, 5, 0, 1, 5, 0, 5, 4, 2, 6, 7, 2, 7, 3, 0, 2, 3, 0, 3, 1, 4, 5, 7, 4, 7, 6}
		return n
	}
	// The bracket spans y = -0.15 to 0.15 with its arms along +x and -z from the origin.
	for _, tc := range []struct {
		name  string
		nodes []scenecore2.GLBColliderNode
		code  int
		want  []string
	}{
		{"missing", []scenecore2.GLBColliderNode{box("arm_x", [3]float64{0.5, 0, -0.1}, [3]float64{0.3, 0.15, 0.1}), box("arm_z", [3]float64{0.1, 0, -0.4}, [3]float64{0.1, 0.15, 0.4}), box("stray", [3]float64{3, 0, 3}, [3]float64{0.1, 0.1, 0.1})}, clicore.ExitFailed, []string{diag.CodeColliderMissesMesh}},
		{"oversized", []scenecore2.GLBColliderNode{box("whole", [3]float64{0.4, 0, -0.4}, [3]float64{0.6, 0.35, 0.6})}, clicore.ExitOK, []string{diag.CodeColliderOvershoots}},
		{"partial", []scenecore2.GLBColliderNode{box("arm_x", [3]float64{0.4, 0, -0.1}, [3]float64{0.4, 0.15, 0.1})}, clicore.ExitOK, []string{diag.CodeColliderCoverageLow}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, err := scenecore4.AppendGLBColliders(glb, tc.nodes)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, tc.name+".glb")
			if err := os.WriteFile(path, b, 0o644); err != nil {
				t.Fatal(err)
			}
			code, stdout, _ := clitest1.RunCapture(t, "check", path, "-json")
			var doc cliassemble3.CheckResult
			clitest1.DecodeOne(t, stdout, &doc)
			var codes []string
			for _, d := range doc.Diagnostics {
				// The bracket's bare edges get a hint of their own.
				if d.Code != diag.CodeEdgesSharp {
					codes = append(codes, d.Code)
				}
			}
			if code != tc.code || strings.Join(codes, ",") != strings.Join(tc.want, ",") {
				t.Errorf("exit %d, codes %v; want exit %d, codes %v\n%s", code, codes, tc.code, tc.want, stdout)
			}
			if doc.Collision == nil || len(doc.Collision.Colliders) != len(tc.nodes) {
				t.Fatalf("collision report %+v", doc.Collision)
			}
		})
	}
}
