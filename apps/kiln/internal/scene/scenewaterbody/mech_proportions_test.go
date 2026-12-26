package scenewaterbody

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
)

// TestMechProportions holds each part scale to the parts it names, on every type, with the mech still as tall as it was and on the ground.
func TestMechProportions(t *testing.T) {
	for _, mType := range MechTypes() {
		plainScene, plain, err := BuildMech(MechSpec{Type: mType, Seed: 1})
		if err != nil {
			t.Fatal(err)
		}
		for name, spec := range map[string]MechSpec{
			"torso width":  {TorsoWidth: 1.5},
			"leg length":   {LegLength: 1.6},
			"arm length":   {ArmLength: 1.4},
			"weapon scale": {WeaponScale: 1.8},
			"torso yaw":    {TorsoYaw: 40},
		} {
			spec.Type, spec.Seed = mType, 1
			scene, got, err := BuildMech(spec)
			if err != nil {
				t.Fatalf("%s %s: %v", mType, name, err)
			}
			if h := got.Bounds.Max[1] - got.Bounds.Min[1]; math.Abs(h-plain.Height) > 1e-3 || math.Abs(got.Bounds.Min[1]) > 1e-3 {
				t.Errorf("%s with %s: %.4f m tall from %.4f, want %.4f from 0", mType, name, h, got.Bounds.Min[1], plain.Height)
			}
			if got.Triangles != plain.Triangles {
				t.Errorf("%s with %s: %d triangles, want %d", mType, name, got.Triangles, plain.Triangles)
			}
			if moved := mechMoved(plainScene, scene); moved < 0.01 {
				t.Errorf("%s with %s moves no vertex farther than %v m", mType, name, moved)
			}
		}
	}
}

// TestMechSegmentsAndColors holds the segments to the round parts and the colors to the materials they name.
func TestMechSegmentsAndColors(t *testing.T) {
	_, plain, err := BuildMech(MechSpec{Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	sc, fine, err := BuildMech(MechSpec{Seed: 1, Segments: 32, ArmorColor: "#ff0000", FrameColor: "#00ff00", VisorColor: "#0000ff", AccentColor: "#ffffff"})
	if err != nil {
		t.Fatal(err)
	}
	if fine.Triangles <= plain.Triangles {
		t.Errorf("%d triangles with 32 segments, %d without", fine.Triangles, plain.Triangles)
	}
	want := map[string][3]float32{"armor": {1, 0, 0}, "frame": {0, 1, 0}, "emissive": {0, 0, 1}, "trim": {1, 1, 1}}
	for name, c := range mechColors(sc) {
		if w, ok := want[name]; ok && c != w {
			t.Errorf("%s is %v, want %v", name, c, w)
		}
	}
	for _, bad := range []MechSpec{{TorsoWidth: 3}, {LegLength: -1}, {WeaponScale: 0.1}, {WeaponScale: 2, Weapons: MechWeaponsUnarmed}, {Segments: 4}, {TorsoYaw: math.NaN()}, {ArmorColor: "red"}, {Type: "loader"}} {
		if _, _, err := BuildMech(bad); err == nil {
			t.Errorf("%+v is accepted", bad)
		}
	}
}

// mechMoved returns the farthest that a vertex of a is from the same vertex of b. The bounds alone do not tell: those of a spider are those of its legs.
func mechMoved(a, b *sceneclothedit1.Scene) (far float64) {
	for i, d := range a.Built.Drawables {
		e := b.Built.Drawables[i]
		for j, p := range d.Parts {
			for k, v := range p.Mesh.Positions {
				far = max(far, float64(e.Node.LocalToWorld(e.Parts[j].Mesh.Positions[k]).Sub(d.Node.LocalToWorld(v)).Len()))
			}
		}
	}
	return far
}

func mechColors(sc *sceneclothedit1.Scene) map[string][3]float32 {
	colors := map[string][3]float32{}
	for _, d := range sc.Built.Drawables {
		for _, p := range d.Parts {
			c := p.Material.BaseColor
			colors[p.Material.Name] = [3]float32{c.X, c.Y, c.Z}
		}
	}
	return colors
}
