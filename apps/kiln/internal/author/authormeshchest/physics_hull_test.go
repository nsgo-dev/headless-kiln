package authormeshchest

import (
	"bytes"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func phullTestMakeBuilt(meshes []render3d.Mesh) *scenemodel.Built {
	root := scene3d.NewNode("main")
	objects := make(map[string]*scene3d.Node, len(meshes))
	drawables := make([]*scenemodel.Drawable, 0, len(meshes))
	for i, m := range meshes {
		name := "part_" + string(rune('a'+i))
		n := scene3d.NewNode(name)
		_ = root.AddChild(n)
		objects[name] = n
		drawables = append(drawables, &scenemodel.Drawable{
			Node:   n,
			Object: name,
			Parts: []scenemodel.Part{{
				Mesh:       m,
				MeshID:     uint32(i + 1),
				MaterialID: 1,
				Material: scenemodel.Material{
					Name:      "mat",
					BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
					Roughness: 0.5,
				},
			}},
		})
	}
	return &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   objects,
		Drawables: drawables,
		Meshes:    len(meshes),
		Materials: 1,
	}
}

func phullTestBoxMesh(x0, y0, z0, x1, y1, z1 float64) render3d.Mesh {
	bb := phullBBox{min: phullVec3{x0, y0, z0}, max: phullVec3{x1, y1, z1}, valid: true}
	v, t := phullMakeBoxMesh(bb)
	return phullBuildMesh(v, t)
}

func phullTestSubdividedBoxMesh(x0, y0, z0, x1, y1, z1 float64, divs int) render3d.Mesh {
	var verts []phullVec3
	var tris [][3]int
	addGrid := func(origin, du, dv phullVec3) {
		base := len(verts)
		for i := 0; i <= divs; i++ {
			fu := float64(i) / float64(divs)
			for j := 0; j <= divs; j++ {
				fv := float64(j) / float64(divs)
				verts = append(verts, origin.Add(du.Scale(fu)).Add(dv.Scale(fv)))
			}
		}
		stride := divs + 1
		for i := 0; i < divs; i++ {
			for j := 0; j < divs; j++ {
				a := base + i*stride + j
				b := base + (i+1)*stride + j
				c := base + (i+1)*stride + (j + 1)
				d := base + i*stride + (j + 1)
				tris = append(tris, [3]int{a, b, c}, [3]int{a, c, d})
			}
		}
	}
	dx, dy, dz := phullVec3{x1 - x0, 0, 0}, phullVec3{0, y1 - y0, 0}, phullVec3{0, 0, z1 - z0}
	addGrid(phullVec3{x0, y0, z1}, dx, dy)
	addGrid(phullVec3{x1, y0, z0}, dx.Scale(-1), dy)
	addGrid(phullVec3{x0, y1, z1}, dx, dz.Scale(-1))
	addGrid(phullVec3{x0, y0, z0}, dx, dz)
	addGrid(phullVec3{x1, y0, z1}, dz.Scale(-1), dy)
	addGrid(phullVec3{x0, y0, z0}, dz, dy)
	verts, tris = phullEnsureOutwardWinding(verts, tris)
	return phullBuildMesh(verts, tris)
}

func phullTestSubdividedSphereMesh(center phullVec3, radius float64, subdiv int) render3d.Mesh {
	v, t := phullMakeIcosphere(center, radius, subdiv)
	return phullBuildMesh(v, t)
}

func phullTestAssertWatertightAndEncloses(t *testing.T, label string, hull PhysicsHullEntry, inputVerts []phullVec3) {
	t.Helper()
	if len(hull.verts) < 4 || len(hull.tris) < 4 {
		t.Fatalf("%s: degenerate hull (%d verts, %d tris)", label, len(hull.verts), len(hull.tris))
	}
	sv := phullSignedVolume(hull.verts, hull.tris)
	if sv <= 0 {
		t.Fatalf("%s: expected positive signed volume, got %v", label, sv)
	}

	// Watertight manifold check: every directed edge (a,b) must appear exactly once and have a matching twin (b,a).
	type de [2]int
	edges := make(map[de]int, len(hull.tris)*3)
	for _, tri := range hull.tris {
		for k := range 3 {
			e := de{tri[k], tri[(k+1)%3]}
			edges[e]++
		}
	}
	for e, cnt := range edges {
		if cnt != 1 {
			t.Fatalf("%s: non-manifold directed edge %v appears %d times", label, e, cnt)
		}
		if edges[de{e[1], e[0]}] != 1 {
			t.Fatalf("%s: open boundary edge %v (missing twin)", label, e)
		}
	}

	// Enclosure check: signedDist <= 1e-4 for every input vertex against every hull plane.
	for _, tri := range hull.tris {
		a, b, c := hull.verts[tri[0]], hull.verts[tri[1]], hull.verts[tri[2]]
		n := b.Sub(a).Cross(c.Sub(a)).Normalize()
		for vi, p := range inputVerts {
			sd := p.Sub(a).Dot(n)
			if sd > 1e-4 {
				t.Fatalf("%s: input vertex %d (%v) outside hull plane by %g (> 1e-4)", label, vi, p, sd)
			}
		}
	}
}

func TestPhysicsHull_ConvexEnclosesAllVertsAndWatertight(t *testing.T) {
	cases := []struct {
		name string
		mesh render3d.Mesh
	}{
		{"subdivided_sphere", phullTestSubdividedSphereMesh(phullVec3{1.2, -0.5, 0.8}, 1.5, 2)},
		{"subdivided_box", phullTestSubdividedBoxMesh(-1, 0, -2, 3, 2, 1, 3)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			built := phullTestMakeBuilt([]render3d.Mesh{tc.mesh})
			res, err := GeneratePhysicsHullBuilt(built, PhysicsHullOptions{
				Mode: PhysicsHullModeConvex,
				Name: "prop",
			})
			if err != nil {
				t.Fatalf("GeneratePhysicsHullBuilt: %v", err)
			}
			if res.Report.HullsCount != 1 {
				t.Fatalf("expected 1 hull, got %d", res.Report.HullsCount)
			}
			h := res.Report.Hulls[0]
			if h.Name != "UCX_prop_00" {
				t.Errorf("expected name UCX_prop_00, got %q", h.Name)
			}
			if h.Type != "convex" {
				t.Errorf("expected type convex, got %q", h.Type)
			}
			inputVerts := make([]phullVec3, len(tc.mesh.Positions))
			for i, p := range tc.mesh.Positions {
				inputVerts[i] = phullVec3{float64(p.X), float64(p.Y), float64(p.Z)}
			}
			phullTestAssertWatertightAndEncloses(t, tc.name, h, inputVerts)

			glb, err := EncodePhysicsHullGLB(res)
			if err != nil {
				t.Fatalf("EncodePhysicsHullGLB: %v", err)
			}
			if _, err := gltf.Load(glb, nil); err != nil {
				t.Fatalf("gltf.Load: %v", err)
			}
		})
	}
}

func TestPhysicsHull_BoxesConcaveLShape(t *testing.T) {
	// L-shaped concave wall: [0..2]x[0..1]x[0..0.5] + [0..0.5]x[0..1]x[0.5..2].
	// True volume = 1.0 + 0.75 = 1.75; single AABB volume = 2 * 1 * 2 = 4.0.
	m1 := phullTestBoxMesh(0, 0, 0, 2.0, 1.0, 0.5)
	m2 := phullTestBoxMesh(0, 0, 0.5, 0.5, 1.0, 2.0)
	built := phullTestMakeBuilt([]render3d.Mesh{m1, m2})

	boxRes, err := GeneratePhysicsHullBuilt(built, PhysicsHullOptions{
		Mode: PhysicsHullModeBox,
		Name: "wall",
	})
	if err != nil {
		t.Fatalf("box mode: %v", err)
	}
	boxesRes, err := GeneratePhysicsHullBuilt(built, PhysicsHullOptions{
		Mode:       PhysicsHullModeBoxes,
		Resolution: 12,
		MaxBoxes:   16,
		Name:       "wall",
	})
	if err != nil {
		t.Fatalf("boxes mode: %v", err)
	}
	if boxesRes.Report.HullsCount < 2 {
		t.Fatalf("expected >= 2 boxes for L-shape, got %d", boxesRes.Report.HullsCount)
	}
	if !(boxesRes.Report.ColliderVolume < boxRes.Report.ColliderVolume) {
		t.Fatalf("expected boxes volume (%g) < single box volume (%g)", boxesRes.Report.ColliderVolume, boxRes.Report.ColliderVolume)
	}
	for _, h := range boxesRes.Report.Hulls {
		if !strings.HasPrefix(h.Name, "UBX_wall_") {
			t.Errorf("expected UBX_wall_ prefix, got %q", h.Name)
		}
	}

	// Verify every input vertex is inside at least one box.
	for _, m := range []render3d.Mesh{m1, m2} {
		for _, p := range m.Positions {
			inside := false
			for _, h := range boxesRes.Report.Hulls {
				if float64(p.X) >= h.Bounds.Min[0]-1e-4 && float64(p.X) <= h.Bounds.Max[0]+1e-4 &&
					float64(p.Y) >= h.Bounds.Min[1]-1e-4 && float64(p.Y) <= h.Bounds.Max[1]+1e-4 &&
					float64(p.Z) >= h.Bounds.Min[2]-1e-4 && float64(p.Z) <= h.Bounds.Max[2]+1e-4 {
					inside = true
					break
				}
			}
			if !inside {
				t.Fatalf("input vertex %v not enclosed by any decomposed box", p)
			}
		}
	}

	glb, err := EncodePhysicsHullGLB(boxesRes)
	if err != nil {
		t.Fatalf("EncodePhysicsHullGLB: %v", err)
	}
	if _, err := gltf.Load(glb, nil); err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
}

func TestPhysicsHull_BoxCapsuleSphereEncloseAndGLB(t *testing.T) {
	// Tall pillar mesh for capsule, box, sphere testing.
	mesh := phullTestSubdividedBoxMesh(-0.5, 0.0, -0.4, 0.5, 3.0, 0.4, 2)
	built := phullTestMakeBuilt([]render3d.Mesh{mesh})

	modes := []struct {
		mode   PhysicsHullMode
		prefix string
	}{
		{PhysicsHullModeBox, "UBX_pillar_00"},
		{PhysicsHullModeCapsule, "UCP_pillar_00"},
		{PhysicsHullModeSphere, "USP_pillar_00"},
	}

	for _, tc := range modes {
		t.Run(string(tc.mode), func(t *testing.T) {
			res, err := GeneratePhysicsHullBuilt(built, PhysicsHullOptions{
				Mode:   tc.mode,
				Margin: 0.02,
				Name:   "pillar",
			})
			if err != nil {
				t.Fatalf("GeneratePhysicsHullBuilt(%s): %v", tc.mode, err)
			}
			if res.Report.HullsCount != 1 {
				t.Fatalf("expected 1 collider, got %d", res.Report.HullsCount)
			}
			h := res.Report.Hulls[0]
			if h.Name != tc.prefix {
				t.Errorf("expected name %q, got %q", tc.prefix, h.Name)
			}
			if h.Volume <= 0 {
				t.Errorf("expected positive volume, got %g", h.Volume)
			}

			// Verify primitive encloses every input vertex (including margin).
			for i, pos := range mesh.Positions {
				p := phullVec3{float64(pos.X), float64(pos.Y), float64(pos.Z)}
				switch tc.mode {
				case PhysicsHullModeBox:
					if p.x < h.Bounds.Min[0]-1e-4 || p.x > h.Bounds.Max[0]+1e-4 ||
						p.y < h.Bounds.Min[1]-1e-4 || p.y > h.Bounds.Max[1]+1e-4 ||
						p.z < h.Bounds.Min[2]-1e-4 || p.z > h.Bounds.Max[2]+1e-4 {
						t.Fatalf("box does not enclose vertex %d (%v)", i, p)
					}
				case PhysicsHullModeSphere:
					c := phullVec3{h.Center[0], h.Center[1], h.Center[2]}
					if d := p.dist(c); d > h.Radius+1e-4 {
						t.Fatalf("sphere (r=%g) does not enclose vertex %d (d=%g)", h.Radius, i, d)
					}
				case PhysicsHullModeCapsule:
					c := phullVec3{h.Center[0], h.Center[1], h.Center[2]}
					ax := phullVec3{h.Axis[0], h.Axis[1], h.Axis[2]}.Normalize()
					proj := p.Sub(c).Dot(ax)
					clamped := max(-h.HalfHeight, min(h.HalfHeight, proj))
					closest := c.Add(ax.Scale(clamped))
					if d := p.dist(closest); d > h.Radius+1e-4 {
						t.Fatalf("capsule (r=%g, hh=%g) does not enclose vertex %d (d=%g)", h.Radius, h.HalfHeight, i, d)
					}
				}
			}

			glb, err := EncodePhysicsHullGLB(res)
			if err != nil {
				t.Fatalf("EncodePhysicsHullGLB: %v", err)
			}
			if _, err := gltf.Load(glb, nil); err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.mode, err)
			}
		})
	}
}

func TestPhysicsHull_PerPartSeparatedCubes(t *testing.T) {
	c1 := phullTestBoxMesh(0, 0, 0, 1, 1, 1)
	c2 := phullTestBoxMesh(5, 0, 0, 6, 1, 1)
	built := phullTestMakeBuilt([]render3d.Mesh{c1, c2})

	res, err := GeneratePhysicsHullBuilt(built, PhysicsHullOptions{
		Mode:    PhysicsHullModeConvex,
		PerPart: true,
		Name:    "crates",
	})
	if err != nil {
		t.Fatalf("GeneratePhysicsHullBuilt: %v", err)
	}
	if res.Report.HullsCount != 2 {
		t.Fatalf("expected 2 separate convex hulls, got %d", res.Report.HullsCount)
	}
	if res.Report.Hulls[0].Name != "UCX_crates_00" || res.Report.Hulls[1].Name != "UCX_crates_01" {
		t.Errorf("unexpected hull names: %q, %q", res.Report.Hulls[0].Name, res.Report.Hulls[1].Name)
	}
	if math.Abs(res.Report.ColliderVolume-2.0) > 1e-3 {
		t.Errorf("expected combined volume ~2.0, got %g", res.Report.ColliderVolume)
	}
}

func TestPhysicsHull_Determinism(t *testing.T) {
	m1 := phullTestBoxMesh(0, 0, 0, 2.0, 1.0, 0.5)
	m2 := phullTestBoxMesh(0, 0, 0.5, 0.5, 1.0, 2.0)
	built := phullTestMakeBuilt([]render3d.Mesh{m1, m2})

	for _, mode := range []PhysicsHullMode{
		PhysicsHullModeConvex,
		PhysicsHullModeBoxes,
		PhysicsHullModeBox,
		PhysicsHullModeCapsule,
		PhysicsHullModeSphere,
	} {
		opts := PhysicsHullOptions{
			Mode:       mode,
			Resolution: 12,
			MaxBoxes:   16,
			Margin:     0.01,
			Name:       "det",
		}
		r1, err := GeneratePhysicsHullBuilt(built, opts)
		if err != nil {
			t.Fatalf("%s run 1: %v", mode, err)
		}
		r2, err := GeneratePhysicsHullBuilt(built, opts)
		if err != nil {
			t.Fatalf("%s run 2: %v", mode, err)
		}
		g1, err := EncodePhysicsHullGLB(r1)
		if err != nil {
			t.Fatalf("%s encode 1: %v", mode, err)
		}
		g2, err := EncodePhysicsHullGLB(r2)
		if err != nil {
			t.Fatalf("%s encode 2: %v", mode, err)
		}
		if !bytes.Equal(g1, g2) {
			t.Fatalf("%s: GLB output is not byte-deterministic (%d vs %d bytes)", mode, len(g1), len(g2))
		}
	}
}

// TestPhysicsHullFollowsSkin scales a rig's armature and moves its mesh node, which a skin ignores: the colliders fit the body where its joints put it.
func TestPhysicsHullFollowsSkin(t *testing.T) {
	sc := makeRiggedHumanoidScene()
	d := sc.Built.Drawables[0]
	d.Node.SetPosition(math3d.Vec3{X: 5})
	d.Skin.Joints[0].Parent().SetScale(math3d.Vec3{X: 2, Y: 2, Z: 2})
	want := PhysicsHullBounds{Min: [3]float64{-0.6, 0.08, -0.22}, Max: [3]float64{0.6, 3.52, 0.22}}
	near := func(got PhysicsHullBounds, tol float64) bool {
		for k := range 3 {
			if math.Abs(got.Min[k]-want.Min[k]) > tol || math.Abs(got.Max[k]-want.Max[k]) > tol {
				return false
			}
		}
		return true
	}
	for _, tc := range []struct {
		mode PhysicsHullMode
		tol  float64
	}{
		{PhysicsHullModeConvex, 1e-5},
		{PhysicsHullModeBox, 1e-5},
		// A decomposed hull may stand out by about a voxel, 3.44 m / 32.
		{PhysicsHullModeDecompose, 0.15},
	} {
		res, err := GeneratePhysicsHull(sc, PhysicsHullOptions{Mode: tc.mode})
		if err != nil {
			t.Fatalf("%s: %v", tc.mode, err)
		}
		if !near(res.Report.InputBounds, 1e-5) || !near(res.Report.ColliderBounds, tc.tol) {
			t.Errorf("%s: input bounds %v and collider bounds %v, want %v", tc.mode, res.Report.InputBounds, res.Report.ColliderBounds, want)
		}
	}
}
