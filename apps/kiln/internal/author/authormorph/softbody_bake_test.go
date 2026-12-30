package authormorph

import (
	"bytes"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// makeTestSoftCube builds a closed cube of edge size with n x n quads per face, resting on y = 0, with each face's vertices unshared as exporters write them; color gives COLOR_0 per vertex when non-nil.
func makeTestSoftCube(t *testing.T, n int, size float32, color func(p math3d.Vec3) math3d.Vec4) *scenemodel.Built {
	t.Helper()
	var positions, normals []math3d.Vec3
	var colors []math3d.Vec4
	var indices []uint32
	h := size / 2
	for axis := range 3 {
		for _, sign := range []float32{-1, 1} {
			u, v := (axis+1)%3, (axis+2)%3
			if sign < 0 {
				u, v = v, u
			}
			base := uint32(len(positions))
			for j := 0; j <= n; j++ {
				for i := 0; i <= n; i++ {
					var p [3]float32
					p[axis] = sign * h
					p[u] = -h + size*float32(i)/float32(n)
					p[v] = -h + size*float32(j)/float32(n)
					var nn [3]float32
					nn[axis] = sign
					pos := math3d.Vec3{X: p[0], Y: p[1] + h, Z: p[2]}
					positions = append(positions, pos)
					normals = append(normals, math3d.Vec3{X: nn[0], Y: nn[1], Z: nn[2]})
					if color != nil {
						colors = append(colors, color(pos))
					}
				}
			}
			row := uint32(n + 1)
			for j := range uint32(n) {
				for i := range uint32(n) {
					a := base + j*row + i
					indices = append(indices, a, a+1, a+row+1, a, a+row+1, a+row)
				}
			}
		}
	}
	root := scene3d.NewNode("main")
	node := scene3d.NewNode("jelly")
	if err := root.AddChild(node); err != nil {
		t.Fatalf("AddChild: %v", err)
	}
	mesh := render3d.Mesh{Positions: positions, Normals: normals, Indices: indices}
	if colors != nil {
		mesh.LinearColors = colors
	}
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"jelly": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "jelly",
			Parts: []scenemodel.Part{{
				Mesh:       mesh,
				MeshID:     1,
				MaterialID: 1,
				Material:   scenemodel.Material{BaseColor: math3d.Vec4{X: 0.2, Y: 0.8, Z: 0.3, W: 1}, Roughness: 0.4},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
}

// loadTestSlidingCube writes the cube with a clip that slides it 1 m up over one second and loads it back as kiln loads a .glb.
func loadTestSlidingCube(t *testing.T) *scenemodel.Built {
	t.Helper()
	built := makeTestSoftCube(t, 1, 0.5, nil)
	node := built.Objects["jelly"]
	glb, err := sceneexportglb.EncodeGLBFull(built, []scenemodel.GLBAnimation{{
		Name:  "lift",
		Times: []float32{0, 1},
		Channels: []scenemodel.GLBChannel{{
			Node:         node,
			Path:         scenemodel.GLBPathTranslation,
			Translations: []math3d.Vec3{{}, {Y: 1}},
		}},
	}})
	if err != nil {
		t.Fatalf("EncodeGLBFull: %v", err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "jelly.glb"), glb, 0o644); err != nil {
		t.Fatal(err)
	}
	sc, ds, err := sceneclothedit1.LoadBytes(filepath.Join(dir, "wrap.scene.yaml"), scenecore8.WrapModelYAML("jelly", "jelly", "jelly.glb"), scenecore2.LoadOptions{FS: os.DirFS(dir)})
	if err != nil {
		t.Fatalf("load: %v %v", err, ds)
	}
	return sc.Built
}

func TestBakeSoftBodyGoalOneIsRigid(t *testing.T) {
	opts := DefaultSoftBodyOptions()
	opts.Goal = 1
	opts.Frames = 6
	opts.Impulse = [3]float64{3, 0, 0}
	res, err := BakeSoftBody(makeTestSoftCube(t, 2, 1, nil), opts)
	if err != nil {
		t.Fatal(err)
	}
	s := res.Stats
	if s.PinnedParticles != s.Particles || s.MaxGoalDeviation != 0 || s.MaxSpeed != 0 {
		t.Fatalf("goal 1 should pin every point to the rest shape: %+v", s)
	}
	if s.BoundsMin != [3]float64{-0.5, 0, -0.5} || s.BoundsMax != [3]float64{0.5, 1, 0.5} {
		t.Fatalf("bounds moved: %v %v", s.BoundsMin, s.BoundsMax)
	}

	opts.Frames = 0
	opts.Impulse = [3]float64{}
	res, err = BakeSoftBody(loadTestSlidingCube(t), opts)
	if err != nil {
		t.Fatal(err)
	}
	s = res.Stats
	if s.Clip != "lift" || s.Frames != 25 || s.MaxGoalDeviation != 0 || s.PinnedParticles != s.Particles {
		t.Fatalf("goal 1 should follow the clip exactly: %+v", s)
	}
	if math.Abs(s.BoundsMax[1]-1.5) > 1e-6 || math.Abs(s.BoundsMin[1]) > 1e-6 {
		t.Fatalf("pinned bake should span the clip's travel, got %v %v", s.BoundsMin, s.BoundsMax)
	}

	opts.Goal = 0.5
	res, err = BakeSoftBody(loadTestSlidingCube(t), opts)
	if err != nil {
		t.Fatal(err)
	}
	if res.Stats.MaxGoalDeviation <= 1e-3 {
		t.Fatalf("a soft goal should lag the clip, got deviation %v", res.Stats.MaxGoalDeviation)
	}
}

func TestBakeSoftBodyDropSettlesAboveGround(t *testing.T) {
	opts := DefaultSoftBodyOptions()
	opts.Drop = 1
	opts.Frames = 72
	res, err := BakeSoftBody(makeTestSoftCube(t, 2, 1, nil), opts)
	if err != nil {
		t.Fatal(err)
	}
	s := res.Stats
	if s.GroundY == nil || *s.GroundY != 0 {
		t.Fatalf("auto ground should sit at the rest bottom, got %v", s.GroundY)
	}
	if s.BoundsMin[1] < -1e-9 {
		t.Fatalf("points went through the ground: min y %v", s.BoundsMin[1])
	}
	if s.BoundsMax[1] > 2+1e-6 {
		t.Fatalf("points rose above the drop height: max y %v", s.BoundsMax[1])
	}
	// Free fall from 1 m lands at about 4.4 m/s; a stable solver never adds energy beyond that.
	if s.MaxSpeed > 6 {
		t.Fatalf("energy grew: max speed %v m/s", s.MaxSpeed)
	}
	if s.MaxGoalDeviation < 0.02 || s.MaxGoalDeviation > 0.6 {
		t.Fatalf("landing should squash visibly without tearing, deviation %v", s.MaxGoalDeviation)
	}
	if s.FinalSpeed > 0.5 {
		t.Fatalf("cube should have nearly settled after 3 s, final speed %v", s.FinalSpeed)
	}
	if s.MorphTargets != 72 {
		t.Fatalf("morph targets = %d, want 72", s.MorphTargets)
	}
	doc := parseTestGLBJSON(t, res.GLB)
	if len(doc.Meshes) != 1 || len(doc.Meshes[0].Primitives[0].Targets) != 72 || len(doc.Animations) != 1 || doc.Animations[0].Name != "softbody_bake" {
		t.Fatalf("unexpected GLB layout: meshes=%d animations=%+v", len(doc.Meshes), doc.Animations)
	}
}

func TestBakeSoftBodyDeterministic(t *testing.T) {
	opts := DefaultSoftBodyOptions()
	opts.Drop = 0.5
	opts.Frames = 20
	opts.Impulse = [3]float64{0.5, 0, -0.3}
	a, err := BakeSoftBody(makeTestSoftCube(t, 2, 1, nil), opts)
	if err != nil {
		t.Fatal(err)
	}
	b, err := BakeSoftBody(makeTestSoftCube(t, 2, 1, nil), opts)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.GLB, b.GLB) || !reflect.DeepEqual(a.Stats, b.Stats) {
		t.Fatal("two identical bakes differ")
	}

	opts.Format = ClothBakeFormatVAT
	v, err := BakeSoftBody(makeTestSoftCube(t, 2, 1, nil), opts)
	if err != nil {
		t.Fatal(err)
	}
	if v.VATMetadata == nil || v.VATMetadata.Frames != 20 || v.VATMetadata.TexHeight != 20 || v.PositionImage == nil {
		t.Fatalf("unexpected VAT bake: %+v", v.VATMetadata)
	}
}

func TestBakeSoftBodyGoalSources(t *testing.T) {
	opts := DefaultSoftBodyOptions()
	opts.Frames = 4
	opts.GoalGradient = "-y"
	res, err := BakeSoftBody(makeTestSoftCube(t, 2, 1, nil), opts)
	if err != nil {
		t.Fatal(err)
	}
	// The bottom face of a 2x2-per-face cube holds 9 points, each weighted 1.
	if res.Stats.Goal != "gradient:-y" || res.Stats.PinnedParticles != 9 || res.Stats.MinGoalWeight != 0 {
		t.Fatalf("gradient weights: %+v", res.Stats)
	}

	opts.GoalGradient = ""
	opts.GoalVColor = "g"
	opts.GoalMax = 0.9
	cube := makeTestSoftCube(t, 2, 1, func(p math3d.Vec3) math3d.Vec4 { return math3d.Vec4{X: 1, Y: p.Y, W: 1} })
	res, err = BakeSoftBody(cube, opts)
	if err != nil {
		t.Fatal(err)
	}
	if res.Stats.Goal != "vcolor:g" || res.Stats.PinnedParticles != 0 || math.Abs(res.Stats.MaxGoalWeight-0.9) > 1e-6 {
		t.Fatalf("vertex-color weights: %+v", res.Stats)
	}

	if _, err := BakeSoftBody(makeTestSoftCube(t, 1, 1, nil), opts); err == nil {
		t.Fatal("vertex-color goal without COLOR_0 should fail")
	}
	opts.GoalVColor = "q"
	if _, err := BakeSoftBody(cube, opts); err == nil {
		t.Fatal("bad channel should fail")
	}
}

func TestBakeSoftBodyWindPushesDownwind(t *testing.T) {
	opts := DefaultSoftBodyOptions()
	opts.Frames = 24
	still, err := BakeSoftBody(makeTestSoftCube(t, 2, 1, nil), opts)
	if err != nil {
		t.Fatal(err)
	}
	opts.Fields = []scenesculpt.ForceField{}
	empty, err := BakeSoftBody(makeTestSoftCube(t, 2, 1, nil), opts)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(still.GLB, empty.GLB) || !reflect.DeepEqual(still.Stats, empty.Stats) {
		t.Fatal("an empty field list changed the bake")
	}
	wind, err := scenesculpt.ParseForceField("wind:direction=1,0,0,strength=20,noise=0.3,seed=4")
	if err != nil {
		t.Fatal(err)
	}
	opts.Fields = []scenesculpt.ForceField{wind}
	blown, err := BakeSoftBody(makeTestSoftCube(t, 2, 1, nil), opts)
	if err != nil {
		t.Fatal(err)
	}
	if d := blown.Stats.BoundsMax[0] - still.Stats.BoundsMax[0]; d < 0.02 {
		t.Fatalf("wind along +x should lean the jelly downwind, max x grew by %v", d)
	}
	if d := still.Stats.BoundsMin[0] - blown.Stats.BoundsMin[0]; d > 1e-6 {
		t.Fatalf("wind along +x pulled points upwind by %v", d)
	}
	again, err := BakeSoftBody(makeTestSoftCube(t, 2, 1, nil), opts)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(blown.GLB, again.GLB) {
		t.Fatal("two identical field bakes differ")
	}
	opts.Fields = []scenesculpt.ForceField{{Type: scenesculpt.ForceFieldVortex}}
	if _, err := BakeSoftBody(makeTestSoftCube(t, 2, 1, nil), opts); err == nil {
		t.Fatal("an invalid field was accepted")
	}
}

// TestBakeSoftBodyJellyKeepsVolume drops cubes of two resolutions with no goal to hold their shape: a free closed body keeps its volume, one with a goal is not touched by that, and an open one stays free of it (#3589).
func TestBakeSoftBodyJellyKeepsVolume(t *testing.T) {
	for _, n := range []int{4, 12} {
		opts := DefaultSoftBodyOptions()
		opts.Goal = 0
		opts.Drop = 0.8
		opts.Frames = 48
		res, err := BakeSoftBody(makeTestSoftCube(t, n, 1, nil), opts)
		if err != nil {
			t.Fatal(err)
		}
		s := res.Stats
		t.Logf("%d quads per edge: volume %.3f -> %.3f, final speed %.2f", n, s.RestVolume, s.FinalVolume, s.FinalSpeed)
		if math.Abs(s.RestVolume-1) > 1e-6 || s.FinalVolume < 0.9 || s.FinalVolume > 1.1 {
			t.Errorf("%d quads per edge: the volume goes from %v to %v, want 1 to within a tenth of it", n, s.RestVolume, s.FinalVolume)
		}
		if s.MaxSpeed > 6 {
			t.Errorf("%d quads per edge: a top speed of %v m/s", n, s.MaxSpeed)
		}
	}

	// A goal too weak to hold the body up leaves that to the body.
	weak := DefaultSoftBodyOptions()
	weak.Drop, weak.Goal, weak.Frames = 0.8, 0.02, 48
	// Some files wind their triangles both ways, in which a plain volume is neither held nor right.
	mixed := makeTestSoftCube(t, 4, 1, nil)
	for i := 0; i < len(mixed.Drawables[0].Parts[0].Mesh.Indices); i += 9 {
		in := mixed.Drawables[0].Parts[0].Mesh.Indices
		in[i], in[i+1] = in[i+1], in[i]
	}
	res, err := BakeSoftBody(mixed, weak)
	if err != nil {
		t.Fatal(err)
	}
	if s := res.Stats; math.Abs(s.RestVolume-1) > 1e-6 || s.FinalVolume < 0.9 {
		t.Errorf("a weak goal and mixed winding: the volume goes from %v to %v, want 1 to within a tenth of it", s.RestVolume, s.FinalVolume)
	}
	// Small and thin bodies would fall flat within a solver step.
	for _, size := range []float32{0.001, 0.01, 0.1} {
		weak.Drop = float64(size)
		if res, err = BakeSoftBody(makeTestSoftCube(t, 4, size, nil), weak); err != nil {
			t.Fatal(err)
		}
		s, cube := res.Stats, math.Pow(float64(size), 3)
		t.Logf("a cube %v m across: volume %.3f, %d substeps", size, s.FinalVolume/cube, s.Substeps)
		if math.Abs(s.RestVolume/cube-1) > 1e-3 || s.FinalVolume < 0.9*cube || s.FinalVolume > 1.1*cube {
			t.Errorf("a cube %v m across: the volume goes from %v to %v", size, s.RestVolume, s.FinalVolume)
		}
	}
	slab := makeTestSoftCube(t, 4, 0.1, nil)
	for i := range slab.Drawables[0].Parts[0].Mesh.Positions {
		slab.Drawables[0].Parts[0].Mesh.Positions[i].Y *= 0.05
	}
	weak.Drop = 0.05
	if res, err = BakeSoftBody(slab, weak); err != nil {
		t.Fatal(err)
	}
	if s := res.Stats; s.FinalVolume < 0.9*s.RestVolume {
		t.Errorf("a slab 5 mm thick: the volume goes from %v to %v", s.RestVolume, s.FinalVolume)
	}

	opts := DefaultSoftBodyOptions()
	opts.Drop = 0.8
	opts.Frames = 24
	if res, err = BakeSoftBody(makeTestSoftCube(t, 4, 1, nil), opts); err != nil {
		t.Fatal(err)
	}
	if s := res.Stats; s.FinalVolume < 0.9 {
		t.Errorf("the default goal ends with volume %v, want at least 0.9", s.FinalVolume)
	}

	sheet := makeTestSoftCube(t, 4, 1, nil)
	mesh := &sheet.Drawables[0].Parts[0].Mesh
	mesh.Indices = mesh.Indices[:len(mesh.Indices)-6]
	opts.Goal = 0
	if res, err = BakeSoftBody(sheet, opts); err != nil {
		t.Fatal(err)
	}
	if s := res.Stats; s.RestVolume != 0 {
		t.Errorf("an open box got volume %v", s.RestVolume)
	}
}

// TestSoftBodyShapeStaysSmooth drops a finely meshed ball with no goal: it squashes and comes back round, its skin nowhere crumpled (#3589).
func TestSoftBodyShapeStaysSmooth(t *testing.T) {
	ball := makeTestSoftCube(t, 24, 1, nil)
	mesh := &ball.Drawables[0].Parts[0].Mesh
	for i, p := range mesh.Positions {
		p.Y -= 0.5
		mesh.Positions[i] = p.Norm().Scale(0.5).Add(math3d.Vec3{Y: 0.5})
	}
	opts := DefaultSoftBodyOptions()
	opts.Goal = 0
	opts.Drop = 1
	opts.Frames = 72
	opts.Format = ClothBakeFormatVAT
	res, err := BakeSoftBody(ball, opts)
	if err != nil {
		t.Fatal(err)
	}
	meta := res.VATMetadata
	at := func(frame, i int) [3]float64 {
		c := color.NRGBA64Model.Convert(res.PositionImage.At(i%meta.TexWidth, frame*meta.RowsPerFrame+i/meta.TexWidth)).(color.NRGBA64)
		p := mesh.Positions[i]
		out := [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
		for k, v := range [3]uint16{c.R, c.G, c.B} {
			out[k] += meta.BoundsMin[k] + float64(v)/65535*(meta.BoundsMax[k]-meta.BoundsMin[k])
		}
		return out
	}
	normal := func(frame int, tri []uint32) [3]float64 {
		a, b, c := at(frame, int(tri[0])), at(frame, int(tri[1])), at(frame, int(tri[2]))
		var u, v [3]float64
		for k := range 3 {
			u[k], v[k] = b[k]-a[k], c[k]-a[k]
		}
		n := cross3(u, v)
		l := math.Sqrt(dot3(n, n))
		return [3]float64{n[0] / l, n[1] / l, n[2] / l}
	}
	low, high, worst := math.Inf(1), 0.0, 0.0
	for frame := range opts.Frames {
		top, bottom := math.Inf(-1), math.Inf(1)
		for i := range mesh.Positions {
			y := at(frame, i)[1]
			top, bottom = max(top, y), min(bottom, y)
		}
		low, high = min(low, top-bottom), max(high, top-bottom)
		// The two triangles of each quad lie almost in one plane on the ball and meet at a crease where its skin buckles.
		sum := 0.0
		for q := 0; q < len(mesh.Indices); q += 6 {
			angle := math.Acos(min(1, dot3(normal(frame, mesh.Indices[q:]), normal(frame, mesh.Indices[q+3:]))))
			sum += angle * angle
		}
		worst = max(worst, math.Sqrt(sum/float64(len(mesh.Indices)/6))*180/math.Pi)
	}
	t.Logf("the ball is %.2f to %.2f high, its creases up to %.1f degrees", low, high, worst)
	if worst > 10 {
		t.Errorf("the skin creases by %.1f degrees on average", worst)
	}
	if low > 0.9 || low < 0.5 || high > 1.3 {
		t.Errorf("a ball 1 m across gets %v to %v m high, want it to squash and bounce", low, high)
	}
}

// TestSoftBodyShapeFollowsTurns pulls crushed, stretched and turned points back toward their shape and checks that they end in shape with their centre in place. A box crushed along its axes also ends turned as it was; which way an uneven body ends depends on the way it takes there.
func TestSoftBodyShapeFollowsTurns(t *testing.T) {
	sin, cos := math.Sincos(2.5)
	turn := func(p [3]float64) [3]float64 {
		return [3]float64{cos*p[0] - sin*p[1] + 4, sin*p[0] + cos*p[1] - 1, p[2] + 7}
	}
	for _, body := range []struct {
		name string
		rest [][3]float64
		tris [][3]int
		even bool
	}{
		{"box", [][3]float64{{0, 0, 0}, {0, 0, 3}, {0, 1, 0}, {0, 1, 3}, {2, 0, 0}, {2, 0, 3}, {2, 1, 0}, {2, 1, 3}}, [][3]int{{0, 1, 3}, {0, 3, 2}, {4, 6, 7}, {4, 7, 5}, {0, 4, 5}, {0, 5, 1}, {2, 3, 7}, {2, 7, 6}, {0, 2, 6}, {0, 6, 4}, {1, 5, 7}, {1, 7, 3}}, true},
		{"uneven", [][3]float64{{0, 0, 0}, {2, 0, 0}, {0, 1, 0}, {0, 0, 3}, {2, 1, 3}}, [][3]int{{0, 1, 2}, {2, 3, 4}}, false},
	} {
		n := len(body.rest)
		parts, invMass, pos := make([]int, n), make([]float64, n), make([][3]float64, n)
		for i, p := range body.rest {
			parts[i], invMass[i], pos[i] = i, 1, turn([3]float64{p[0] * 1.4, p[1] * 0.2, p[2]})
		}
		s := newSoftBodyShape(body.rest, parts, body.tris)
		s.share = 0.5
		before := centreOf(pos, parts)
		for range 200 {
			s.project(pos, invMass)
		}
		if d := dist3(before, centreOf(pos, parts)); d > 1e-9 {
			t.Errorf("%s: the centre moved by %v", body.name, d)
		}
		c, d := centreOf(pos, parts), turn(centreOf(body.rest, parts))
		for i := range pos {
			for j := range i {
				if got, want := dist3(pos[i], pos[j]), dist3(body.rest[i], body.rest[j]); math.Abs(got-want) > 1e-6 {
					t.Errorf("%s: points %d and %d end %v apart, want %v", body.name, i, j, got, want)
				}
			}
			a, b := pos[i], turn(body.rest[i])
			for k := range 3 {
				if body.even && math.Abs(a[k]-c[k]-b[k]+d[k]) > 0.01 {
					t.Errorf("%s: point %d ends at %v from the centre, want it turned to %v", body.name, i, a[k]-c[k], b[k]-d[k])
				}
			}
		}
	}
}

// TestSoftBodyShapeKeepsSpin spins a slab freely and unevenly: holding its shape must not speed it up, slow it down or push it along.
func TestSoftBodyShapeKeepsSpin(t *testing.T) {
	cube := makeTestSoftCube(t, 4, 1, nil)
	mesh, err := extractClothBakeMesh(cube)
	if err != nil {
		t.Fatal(err)
	}
	rest := mesh.particleRest
	n := len(rest)
	parts, invMass, vel := make([]int, n), make([]float64, n), make([][3]float64, n)
	for i := range rest {
		rest[i][0] *= 2
		rest[i][2] *= 0.5
		parts[i], invMass[i] = i, 1
		vel[i] = [3]float64{-2 * (rest[i][1] - 0.5), 2 * rest[i][0], 0.5 * rest[i][0]}
	}
	pos := slices.Clone(rest)
	spin := func() [3]float64 {
		c := centreOf(pos, parts)
		var l [3]float64
		for i, p := range pos {
			m := cross3([3]float64{p[0] - c[0], p[1] - c[1], p[2] - c[2]}, vel[i])
			for a := range 3 {
				l[a] += m[a] / float64(n)
			}
		}
		return l
	}
	s := newSoftBodyShape(rest, parts, mesh.particleTris)
	s.share = 0.03
	const h = 1.0 / 192
	start, centre := spin(), centreOf(pos, parts)
	for range 400 {
		prev := slices.Clone(pos)
		for i := range pos {
			for a := range 3 {
				pos[i][a] += vel[i][a] * h
			}
		}
		s.project(pos, invMass)
		for i := range pos {
			for a := range 3 {
				vel[i][a] = (pos[i][a] - prev[i][a]) / h
			}
		}
	}
	end := spin()
	t.Logf("angular momentum %.3f -> %.3f", start, end)
	if d, l := dist3(start, end), math.Sqrt(dot3(start, start)); d > 0.1*l {
		t.Errorf("the angular momentum goes from %v to %v in 2 s", start, end)
	}
	if d := dist3(centre, centreOf(pos, parts)); d > 1e-9 {
		t.Errorf("the centre moved by %v", d)
	}
}

// TestBakeSoftBodyHeldBodyKeepsPins hangs a cube by points pinned to a goal of no stiffness, so that it holds its own shape: the pins stay where they are.
func TestBakeSoftBodyHeldBodyKeepsPins(t *testing.T) {
	opts := DefaultSoftBodyOptions()
	opts.GoalGradient, opts.GoalStiffness = "+y", 0
	opts.GroundMode = SoftBodyGroundNone
	res, err := BakeSoftBody(makeTestSoftCube(t, 4, 1, nil), opts)
	if err != nil {
		t.Fatal(err)
	}
	s := res.Stats
	t.Logf("%d pinned, bounds %v to %v, volume %.3f", s.PinnedParticles, s.BoundsMin, s.BoundsMax, s.FinalVolume)
	if s.PinnedParticles != 25 || s.FinalVolume < 0.9 || s.FinalVolume > 1.1 {
		t.Errorf("%d pinned, volume %v, want 25 and 1 to within a tenth", s.PinnedParticles, s.FinalVolume)
	}
	if s.BoundsMin[1] < -0.3 {
		t.Errorf("the cube hangs %v m below where it was", -s.BoundsMin[1])
	}
	glb, err := BakeSoftBody(makeTestSoftCube(t, 4, 1, nil), opts)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(glb.GLB, res.GLB) {
		t.Error("two runs differ")
	}
}
