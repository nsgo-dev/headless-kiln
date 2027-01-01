package glassvolume

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

type mesh struct {
	Positions []math3d.Vec3
	Indices   []uint32
}

// sphere is a ball whose vertices are split along one meridian, as a seam splits them.
func sphere(r float64, around, down int) mesh {
	var m mesh
	for j := range down + 1 {
		for i := range around + 1 {
			a, b := 2*math.Pi*float64(i%around)/float64(around), math.Pi*float64(j)/float64(down)
			ring := r * math.Sin(b)
			if j == 0 || j == down {
				ring = 0
			}
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(ring * math.Cos(a)), Y: float32(r * math.Cos(b)), Z: float32(ring * math.Sin(a))})
			if i < around && j < down {
				k, w := uint32(len(m.Positions)-1), uint32(around+1)
				m.Indices = append(m.Indices, k, k+1, k+w, k+1, k+w+1, k+w)
			}
		}
	}
	return m
}

func TestMeshThrough(t *testing.T) {
	const r = 0.5
	ball := sphere(r, 64, 48)
	if got := MeshThrough(ball.Positions, ball.Indices); math.Abs(got/(4*r/3)-1) > 0.01 {
		t.Errorf("a ball of radius %g: %g, want 4/3 of it", r, got)
	}
	// Half the ball, and two such halves apart from each other, are each closed on their own.
	var half []uint32
	for i := 0; i+2 < len(ball.Indices); i += 3 {
		y := float32(0)
		for c := range 3 {
			y += ball.Positions[ball.Indices[i+c]].Y
		}
		if y > 0 {
			half = append(half, ball.Indices[i:i+3]...)
		}
	}
	pos, idx := ball.Positions, half
	for _, name := range []string{"half a ball", "two halves"} {
		if got := MeshThrough(pos, idx); math.Abs(got/(4*r/3)-1) > 0.01 {
			t.Errorf("%s: %g, want %g", name, got, 4*r/3)
		}
		n := uint32(len(pos))
		for _, p := range ball.Positions {
			pos = append(pos[:len(pos):len(pos)], p.Add(math3d.Vec3{X: 3, Y: 1}))
		}
		for _, i := range half {
			idx = append(idx[:len(idx):len(idx)], i+n)
		}
	}
	if got := MeshThrough(nil, nil); got != 0 {
		t.Errorf("no mesh: %g", got)
	}
}

func TestFillAndFit(t *testing.T) {
	green := math3d.Vec4{X: 0.1, Y: 0.6, Z: 0.2, W: 1}
	near := func(a, b math3d.Vec3) bool {
		d := a.Sub(b)
		return math.Abs(float64(d.X))+math.Abs(float64(d.Y))+math.Abs(float64(d.Z)) < 1e-4
	}
	xyz := func(c math3d.Vec4) math3d.Vec3 { return math3d.Vec3{X: c.X, Y: c.Y, Z: c.Z} }
	m := scenemodel.Material{BaseColor: green}
	Fit(&m, 0.01)
	if m.Volume != (scenemodel.MaterialVolume{}) || Tint(&m) != green {
		t.Errorf("a material that is no glass got the volume %+v", m.Volume)
	}
	Fill(&m, 1, 0, 0)
	Fit(&m, 0.01)
	if m.BaseColor != (math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}) || m.Volume.ThicknessFactor != 0.015 || !near(xyz(Tint(&m)), xyz(green)) {
		t.Errorf("glass: base colour %v, volume %+v, tint %v", m.BaseColor, m.Volume, Tint(&m))
	}
	// A renderer that absorbs 1-c instead of -log(c) sees nearly the same glass.
	a, d := m.Volume.AttenuationColor, float64(m.Volume.AttenuationDistance)
	if got := math.Exp(-float64(1-a.X) * 0.015 / d); math.Abs(got-0.1) > 0.01 {
		t.Errorf("absorbing 1-c leaves %g of the red light, want 0.1", got)
	}
	m = scenemodel.Material{BaseColor: green}
	Fill(&m, 0.5, 2.4, 0.2)
	Fit(&m, 0.01)
	if m.BaseColor.X != 0.55 || m.IOR != 2.4 || !near(After(&m, 0.2), xyz(green)) {
		t.Errorf("half of the light: base colour %v, index %g, %v after colorDepth", m.BaseColor, m.IOR, After(&m, 0.2))
	}
	// Nearly all of the light: the rest is lost in the glass, not thrown back by a haze on it.
	m = scenemodel.Material{BaseColor: green}
	Fill(&m, 0.9, 0, 0)
	Fit(&m, 0.01)
	if m.Transmission != 1 || m.BaseColor != (math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}) || !near(xyz(Tint(&m)), xyz(green).Scale(0.9)) {
		t.Errorf("0.9 of the light: transmission %g, base colour %v, tint %v", m.Transmission, m.BaseColor, Tint(&m))
	}
	m = scenemodel.Material{BaseColor: math3d.Vec4{W: 1}}
	Fill(&m, 1, 0, 0.1)
	Fit(&m, 0.01)
	if After(&m, 0.1).X > 0.001 || math.IsNaN(float64(m.Volume.AttenuationDistance)) {
		t.Errorf("black glass: %+v", m.Volume)
	}
}

func TestNamed(t *testing.T) {
	for name, ior := range map[string]float64{
		"glass": 1.5, "green_glass": 1.5, "glass_dark-green": 1.5, "Glass 2": 1.5, "ruby": 1.77, "crystal_b": 1.55, "frosted glass": 1.5, "glass_frosted": 1.5,
		"glass_frame": 0, "hourglass": 0, "emerald_scales": 0, "glasses": 0, "steel": 0, "": 0,
	} {
		k, ok := Named(name)
		if ok != (ior > 0) || ok && k.IOR != ior {
			t.Errorf("%q: %+v, %v, want the index %g", name, k, ok, ior)
		}
		if frosted := name == "frosted glass" || name == "glass_frosted"; ok && (k.Roughness > 0.3) != frosted {
			t.Errorf("%q has the roughness %g", name, k.Roughness)
		}
	}
}
