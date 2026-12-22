package sceneclothproxy

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// makeClothTestSphereScene builds a closed, outward-wound UV ellipsoid with radii (r, r*sy, r) at height cy, with COLOR_0 red 1 on its upper half and 0 below.
func makeClothTestSphereScene(t *testing.T, r, sy, cy float64, rings, segs int) *sceneclothedit1.Scene {
	t.Helper()
	var verts []math3d.Vec3
	var cols []math3d.Vec4
	add := func(x, y, z float64) {
		verts = append(verts, math3d.Vec3{X: float32(x), Y: float32(y*sy + cy), Z: float32(z)})
		red := float32(0)
		if y > 1e-9 {
			red = 1
		}
		cols = append(cols, math3d.Vec4{X: red, Y: 1, Z: 1, W: 1})
	}
	add(0, r, 0) // north pole 0
	for i := 1; i < rings; i++ {
		th := math.Pi * float64(i) / float64(rings)
		for j := range segs {
			ph := 2 * math.Pi * float64(j) / float64(segs)
			add(r*math.Sin(th)*math.Cos(ph), r*math.Cos(th), r*math.Sin(th)*math.Sin(ph))
		}
	}
	south := uint32(len(verts))
	add(0, -r, 0)
	ring := func(i, j int) uint32 { return uint32(1 + (i-1)*segs + (j % segs)) }
	var idx []uint32
	for j := range segs {
		idx = append(idx, 0, ring(1, j+1), ring(1, j))
		idx = append(idx, south, ring(rings-1, j), ring(rings-1, j+1))
	}
	for i := 1; i < rings-1; i++ {
		for j := range segs {
			a, b, c, d := ring(i, j), ring(i, j+1), ring(i+1, j), ring(i+1, j+1)
			idx = append(idx, a, b, d, a, d, c)
		}
	}
	root := scene3d.NewNode("main")
	node := scene3d.NewNode("ball")
	if err := root.AddChild(node); err != nil {
		t.Fatalf("add child: %v", err)
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"ball": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "ball",
			Parts: []scenemodel.Part{{
				Mesh:       render3d.Mesh{Positions: verts, Indices: idx, LinearColors: cols},
				MeshID:     1,
				MaterialID: 1,
				Material:   scenemodel.Material{BaseColor: math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1}, Roughness: 0.8},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	return &sceneclothedit1.Scene{Path: "ball.glb", Built: built}
}

func clothSphereOpts(t *testing.T) ClothSimOptions {
	return ClothSimOptions{
		InputScene: makeClothTestSphereScene(t, 0.3, 1, 0, 8, 12),
		Pin:        ClothPinNone,
		Gravity:    clothSimF64(0),
		Turbulence: clothSimF64(0),
		Stiffness:  clothSimF64(0.3),
		Frames:     20,
	}
}

func TestClothPressureInflatesClosedSphere(t *testing.T) {
	opts := clothSphereOpts(t)
	opts.Pressure = &scenevertex.ClothPressure{Uniform: 5}
	res, err := SimulateCloth(opts)
	if err != nil {
		t.Fatalf("SimulateCloth: %v", err)
	}
	p := res.Stats.Pressure
	if p == nil || !p.Closed {
		t.Fatalf("want closed-mesh pressure stats, got %+v", p)
	}
	if p.RestVolume < 0.08 || p.RestVolume > 0.12 {
		t.Fatalf("rest volume %v, want about 4/3*pi*0.3^3 = 0.113 for the faceted sphere", p.RestVolume)
	}
	if p.FinalVolume < p.RestVolume*1.05 {
		t.Fatalf("positive pressure should inflate: rest %v final %v", p.RestVolume, p.FinalVolume)
	}

	again, err := SimulateCloth(opts)
	if err != nil {
		t.Fatalf("SimulateCloth again: %v", err)
	}
	if !bytes.Equal(res.GLB, again.GLB) {
		t.Fatal("pressure simulation is not deterministic")
	}
}

func TestClothPressureTargetVolumeConverges(t *testing.T) {
	for _, ratio := range []float64{1.25, 0.8} {
		opts := clothSphereOpts(t)
		opts.Frames = 60
		opts.Pressure = &scenevertex.ClothPressure{Scale: clothSimF64(5)}
		probe, err := SimulateCloth(ClothSimOptions{InputScene: opts.InputScene, Pin: ClothPinNone, Frames: 1, Pressure: &scenevertex.ClothPressure{}})
		if err != nil {
			t.Fatalf("probe: %v", err)
		}
		target := probe.Stats.Pressure.RestVolume * ratio
		opts.Pressure.TargetVolume = target
		res, err := SimulateCloth(opts)
		if err != nil {
			t.Fatalf("SimulateCloth: %v", err)
		}
		got := res.Stats.Pressure.FinalVolume
		if math.Abs(got-target)/target > 0.08 {
			t.Fatalf("ratio %v: final volume %v, want within 8%% of target %v (rest %v)", ratio, got, target, probe.Stats.Pressure.RestVolume)
		}
	}
}

func TestClothPressureOffMatchesPlainCloth(t *testing.T) {
	base := ClothSimOptions{Preset: ClothPresetFlag, ResX: 6, ResY: 4, Frames: 6, Wind: [3]float64{3, 0, 0.5}, Seed: 3}
	plain, err := SimulateCloth(base)
	if err != nil {
		t.Fatalf("plain: %v", err)
	}
	// A zero pressure scale zeroes Blender's whole pressure difference, so no force is applied.
	zero := base
	zero.Pressure = &scenevertex.ClothPressure{Uniform: 3, Scale: clothSimF64(0)}
	got, err := SimulateCloth(zero)
	if err != nil {
		t.Fatalf("zero pressure: %v", err)
	}
	if !bytes.Equal(plain.GLB, got.GLB) {
		t.Fatal("zero pressure changed the simulated cloth")
	}
	if plain.Stats.Pressure != nil || plain.Stats.InternalSprings != 0 || plain.Stats.ShrinkMin != 0 {
		t.Fatalf("plain cloth reports pressure stats: %+v", plain.Stats)
	}
}

// dropCushion drops a flattened ball onto the floor under gravity and returns its final volume and height.
func dropCushion(t *testing.T, edit func(*ClothSimOptions)) (*ClothSimResult, float64) {
	t.Helper()
	opts := ClothSimOptions{
		InputScene: makeClothTestSphereScene(t, 0.3, 0.6, 0.4, 8, 12),
		Pin:        ClothPinNone,
		Turbulence: clothSimF64(0),
		Stiffness:  clothSimF64(0.3),
		HasFloorY:  true,
		Frames:     40,
	}
	edit(&opts)
	res, err := SimulateCloth(opts)
	if err != nil {
		t.Fatalf("SimulateCloth: %v", err)
	}
	return res, res.Stats.BoundsMax[1] - res.Stats.BoundsMin[1]
}

func TestClothPressureCushionKeepsVolume(t *testing.T) {
	without, _ := dropCushion(t, func(o *ClothSimOptions) { o.Pressure = &scenevertex.ClothPressure{Scale: clothSimF64(0)} })
	with, _ := dropCushion(t, func(o *ClothSimOptions) { o.Pressure = &scenevertex.ClothPressure{Uniform: 1, Scale: clothSimF64(20)} })
	rest := with.Stats.Pressure.RestVolume
	lost, kept := without.Stats.Pressure.FinalVolume/rest, with.Stats.Pressure.FinalVolume/rest
	if kept < lost+0.1 {
		t.Fatalf("pressure should hold the cushion's volume: without %.3f of rest, with %.3f", lost, kept)
	}
}

func TestClothInternalSpringsResistCollapse(t *testing.T) {
	_, plainH := dropCushion(t, func(*ClothSimOptions) {})
	res, springH := dropCushion(t, func(o *ClothSimOptions) { o.InternalSprings = &scenevertex.ClothInternalSprings{} })
	if res.Stats.InternalSprings == 0 {
		t.Fatal("no internal springs were built")
	}
	if springH < plainH+0.03 {
		t.Fatalf("internal springs should resist collapse: height without %.3f, with %.3f", plainH, springH)
	}
	// A max length shorter than the ball spans connects nothing.
	short, _ := dropCushion(t, func(o *ClothSimOptions) {
		o.InternalSprings = &scenevertex.ClothInternalSprings{MaxLength: 0.01}
		o.Frames = 1
	})
	if short.Stats.InternalSprings != 0 {
		t.Fatalf("max length 0.01 still built %d springs", short.Stats.InternalSprings)
	}
}

func TestClothShrinkMinShrinksSphere(t *testing.T) {
	opts := clothSphereOpts(t)
	opts.ShrinkMin = 0.2
	opts.Pressure = &scenevertex.ClothPressure{Scale: clothSimF64(0)}
	res, err := SimulateCloth(opts)
	if err != nil {
		t.Fatalf("SimulateCloth: %v", err)
	}
	if p := res.Stats.Pressure; p.FinalVolume > p.RestVolume*0.85 {
		t.Fatalf("shrink-min 0.2 should shrink the sphere: rest %v final %v", p.RestVolume, p.FinalVolume)
	}
}

func TestClothPressureVGroupLimitsRegion(t *testing.T) {
	opts := clothSphereOpts(t)
	opts.Pressure = &scenevertex.ClothPressure{Uniform: 1, VGroup: "color:r"}
	res, err := SimulateCloth(opts)
	if err != nil {
		t.Fatalf("SimulateCloth: %v", err)
	}
	rest := opts.InputScene.Built.Drawables[0].Parts[0].Mesh.Positions
	got := res.Scene.Built.Drawables[0].Parts[0].Mesh.Positions
	// The pressure on a closed mesh moves no centre of mass, so the region shows as a bulge around the centroid.
	var c math3d.Vec3
	for _, p := range got {
		c = c.Add(p)
	}
	c = c.Scale(1 / float32(len(got)))
	var up, down float64
	var nUp, nDown int
	for i, p := range rest {
		r := float64(got[i].Sub(c).Len())
		if p.Y > 0.05 {
			up += r
			nUp++
		} else if p.Y < -0.05 {
			down += r
			nDown++
		}
	}
	up /= float64(nUp)
	down /= float64(nDown)
	if up-0.3 < 0.03 || up < down+0.015 {
		t.Fatalf("color:r pressure should bulge only the upper half: mean radius upper %.4f lower %.4f", up, down)
	}
}

func TestClothPressureFluidDensitySags(t *testing.T) {
	_, plain := dropCushion(t, func(o *ClothSimOptions) { o.Pressure = &scenevertex.ClothPressure{} })
	// 1 kg/l is water, as the Blender manual's Fluid Density suggests; a density as low as air's barely weighs at all, in Blender too (see clitests3's TestClothSimPressureFollowsBlender).
	_, water := dropCushion(t, func(o *ClothSimOptions) { o.Pressure = &scenevertex.ClothPressure{FluidDensity: 1} })
	if water > plain-0.05 {
		t.Fatalf("fluid inside should weigh the cushion down: height without %.3f, with %.3f", plain, water)
	}
}

func TestClothPressureValidation(t *testing.T) {
	sphere := makeClothTestSphereScene(t, 0.3, 1, 0, 6, 8)
	cases := map[string]ClothSimOptions{
		"negative target":    {InputScene: sphere, Pressure: &scenevertex.ClothPressure{TargetVolume: -1}},
		"negative scale":     {InputScene: sphere, Pressure: &scenevertex.ClothPressure{Scale: clothSimF64(-1)}},
		"nan pressure":       {InputScene: sphere, Pressure: &scenevertex.ClothPressure{Uniform: math.NaN()}},
		"vgroup on preset":   {Pressure: &scenevertex.ClothPressure{VGroup: "color:r"}},
		"bad vgroup":         {InputScene: sphere, Pressure: &scenevertex.ClothPressure{VGroup: "color:x"}},
		"procedural vgroup":  {InputScene: sphere, Pressure: &scenevertex.ClothPressure{VGroup: "group:top"}},
		"missing joint":      {InputScene: sphere, Pressure: &scenevertex.ClothPressure{VGroup: "joint:spine"}},
		"shrink 1":           {InputScene: sphere, ShrinkMin: 1},
		"shrink below -1":    {InputScene: sphere, ShrinkMin: -1.5},
		"negative length":    {InputScene: sphere, InternalSprings: &scenevertex.ClothInternalSprings{MaxLength: -1}},
		"diversion 90":       {InputScene: sphere, InternalSprings: &scenevertex.ClothInternalSprings{MaxDiversion: clothSimF64(90)}},
		"negative diversion": {InputScene: sphere, InternalSprings: &scenevertex.ClothInternalSprings{MaxDiversion: clothSimF64(-1)}},
	}
	for name, opts := range cases {
		opts.Frames = 1
		if _, err := SimulateCloth(opts); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}
