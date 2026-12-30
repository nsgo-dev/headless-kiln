package sceneclothproxy

import (
	"bytes"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

// clothSelfIntersections counts pairs of triangles that share no vertex and intersect in the final cloth mesh, with the cad BVH tri-tri test.
func clothSelfIntersections(t *testing.T, res *ClothSimResult) int {
	t.Helper()
	mesh := res.Scene.Built.Drawables[0].Parts[0].Mesh
	tris := make([][3]cadcore.Vec3, 0, len(mesh.Indices)/3)
	ids := make([][3]uint32, 0, len(mesh.Indices)/3)
	lo := make([]cadcore.Vec3, 0, len(mesh.Indices)/3)
	hi := make([]cadcore.Vec3, 0, len(mesh.Indices)/3)
	for i := 0; i+2 < len(mesh.Indices); i += 3 {
		var tri [3]cadcore.Vec3
		var id [3]uint32
		for k := range 3 {
			id[k] = mesh.Indices[i+k]
			p := mesh.Positions[id[k]]
			tri[k] = cadcore.Vec3{X: float64(p.X), Y: float64(p.Y), Z: float64(p.Z)}
		}
		tris = append(tris, tri)
		ids = append(ids, id)
		l, h := tri[0], tri[0]
		for _, p := range tri[1:] {
			l = cadcore.Vec3{X: min(l.X, p.X), Y: min(l.Y, p.Y), Z: min(l.Z, p.Z)}
			h = cadcore.Vec3{X: max(h.X, p.X), Y: max(h.Y, p.Y), Z: max(h.Z, p.Z)}
		}
		lo, hi = append(lo, l), append(hi, h)
	}
	shares := func(a, b [3]uint32) bool {
		for _, x := range a {
			for _, y := range b {
				if mesh.Positions[x] == mesh.Positions[y] {
					return true
				}
			}
		}
		return false
	}
	n := 0
	for i := range tris {
		for j := i + 1; j < len(tris); j++ {
			if lo[i].X > hi[j].X || lo[j].X > hi[i].X || lo[i].Y > hi[j].Y || lo[j].Y > hi[i].Y || lo[i].Z > hi[j].Z || lo[j].Z > hi[i].Z {
				continue
			}
			if shares(ids[i], ids[j]) {
				continue
			}
			if _, ok := cadcore.TrisIntersect(tris[i], tris[j]); ok {
				n++
			}
		}
	}
	return n
}

// clothFoldOpts drops an unpinned curtain onto the floor, where it crumples into folds lying on each other.
func clothFoldOpts(self *scenevertex.ClothSelfCollision) ClothSimOptions {
	return ClothSimOptions{
		Preset:        ClothPresetCurtain,
		SizeW:         1.0,
		SizeH:         1.4,
		ResX:          16,
		ResY:          22,
		Pin:           ClothPinNone,
		Turbulence:    clothSimF64(0),
		HasFloorY:     true,
		FloorY:        0,
		Frames:        48,
		SelfCollision: self,
	}
}

func TestClothSelfCollisionFoldDoesNotInterpenetrate(t *testing.T) {
	off, err := SimulateCloth(clothFoldOpts(nil))
	if err != nil {
		t.Fatal(err)
	}
	on, err := SimulateCloth(clothFoldOpts(&scenevertex.ClothSelfCollision{}))
	if err != nil {
		t.Fatal(err)
	}
	nOff, nOn := clothSelfIntersections(t, off), clothSelfIntersections(t, on)
	t.Logf("intersecting triangle pairs: off %d, on %d; contacts %+v", nOff, nOn, on.Stats.SelfCollision)
	if nOff == 0 {
		t.Fatalf("scenario does not fold through itself without self collision")
	}
	if nOn != 0 {
		t.Fatalf("self collision left %d intersecting triangle pairs", nOn)
	}
	st := on.Stats.SelfCollision
	if st == nil || st.Distance != scenevertex.DefaultClothSelfDistance || st.Friction != scenevertex.DefaultClothSelfFriction || st.VertexFaceContacts+st.EdgeEdgeContacts == 0 {
		t.Fatalf("self collision stats = %+v", st)
	}
	if off.Stats.SelfCollision != nil {
		t.Fatalf("self collision stats reported while off")
	}
}

func TestClothSelfCollisionDeterministic(t *testing.T) {
	opts := clothFoldOpts(&scenevertex.ClothSelfCollision{Distance: 0.02, Friction: clothSimF64(20), ImpulseClamp: 3})
	opts.Frames = 24
	a, err := SimulateCloth(opts)
	if err != nil {
		t.Fatal(err)
	}
	b, err := SimulateCloth(opts)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.GLB, b.GLB) {
		t.Fatal("self-collision runs differ")
	}
}

func TestClothSelfCollisionVGroupMask(t *testing.T) {
	opts := clothSphereOpts(t)
	opts.Frames = 4
	opts.SelfCollision = &scenevertex.ClothSelfCollision{VGroup: "color:r"}
	res, err := SimulateCloth(opts)
	if err != nil {
		t.Fatal(err)
	}
	st := res.Stats.SelfCollision
	if st == nil || st.MaskedParticles == 0 || st.MaskedParticles >= res.Stats.Particles {
		t.Fatalf("masked particles = %+v of %d", st, res.Stats.Particles)
	}
	opts.SelfCollision = &scenevertex.ClothSelfCollision{VGroup: "joint:missing"}
	if _, err := SimulateCloth(opts); err == nil || !strings.Contains(err.Error(), "self-collision vgroup") {
		t.Fatalf("missing joint err = %v", err)
	}
}

func TestClothSelfCollisionValidation(t *testing.T) {
	for _, tc := range []struct {
		name string
		opts ClothSimOptions
		want string
	}{
		{"distance", ClothSimOptions{SelfCollision: &scenevertex.ClothSelfCollision{Distance: -1}}, "distance"},
		{"friction", ClothSimOptions{SelfCollision: &scenevertex.ClothSelfCollision{Friction: clothSimF64(81)}}, "friction"},
		{"clamp", ClothSimOptions{SelfCollision: &scenevertex.ClothSelfCollision{ImpulseClamp: -1}}, "impulse clamp"},
		{"vgroup without input", ClothSimOptions{SelfCollision: &scenevertex.ClothSelfCollision{VGroup: "color:r"}}, "needs an input mesh"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := SimulateCloth(tc.opts); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

// TestClothSelfCollisionFineClothKeepsLength crumples cloth of many short substeps on the floor: its layers must stay apart without the contacts and the springs driving each other, which flings such cloth apart.
func TestClothSelfCollisionFineClothKeepsLength(t *testing.T) {
	opts := clothFoldOpts(&scenevertex.ClothSelfCollision{})
	opts.ResX, opts.ResY = 40, 56
	res, err := SimulateCloth(opts)
	if err != nil {
		t.Fatal(err)
	}
	s := res.Stats
	n := clothSelfIntersections(t, res)
	t.Logf("%d substeps, stretch %.2f%% mean and %.1f%% most, %d intersecting pairs, contacts %+v", s.Substeps, 100*s.MeanStretch, 100*s.MaxStretch, n, s.SelfCollision)
	if s.Iterations != 1 || math.Abs(s.MeanStretch) > 0.03 {
		t.Errorf("the cloth ends %.1f%% longer than at rest", 100*s.MeanStretch)
	}
	if n > 0 {
		t.Errorf("%d pairs of triangles intersect", n)
	}
}
