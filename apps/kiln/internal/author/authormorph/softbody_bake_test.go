package authormorph

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"reflect"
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
