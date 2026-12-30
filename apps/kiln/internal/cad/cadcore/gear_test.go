package cadcore

import (
	"fmt"
	"math"
	"testing"
)

// TestGear holds gears of many shapes to their diameters, a closed surface that does not cross itself, and the tooth thickness at the pitch circle that lets two of them mesh.
func TestGear(t *testing.T) {
	const deg = math.Pi / 180
	for _, o := range []GearOptions{
		{Teeth: 20, Module: 40.0 / 22, Thickness: 8, BoreRadius: 5, RootFillet: -1, Chamfer: -1},
		{Teeth: 12, Module: 0.02, Thickness: 0.05, RootFillet: -1, Chamfer: -1},
		{Teeth: 6, Module: 3, Thickness: 4, BoreRadius: 3, RootFillet: -1, Chamfer: -1},
		{Teeth: 9, Module: 1, Thickness: 1, PressureAngle: 25 * deg, RootFillet: -1, Chamfer: -1},
		{Teeth: 33, Module: 2, Thickness: 20, PressureAngle: 14.5 * deg, BoreRadius: 20, RootFillet: -1, Chamfer: -1},
		{Teeth: 80, Module: 1, Thickness: 6, BoreRadius: 34, BoreSegs: 96, RootFillet: -1, Chamfer: -1},
		{Teeth: 200, Module: 0.5, Thickness: 5, BoreRadius: 3, RootFillet: -1, Chamfer: -1},
		{Teeth: 20, Module: 2, Thickness: 8, BoreRadius: 5, RootFillet: 0, Chamfer: 0},
		{Teeth: 20, Module: 2, Thickness: 8, BoreRadius: 5, RootFillet: 0, Chamfer: 0.4},
		{Teeth: 60, Module: 2, Thickness: 8, BoreRadius: 5, RootFillet: 0, Chamfer: 0.4},
		{Teeth: 20, Module: 2, Thickness: 8, RootFillet: 5, Chamfer: 0, FlankSegs: 1},
		{Teeth: 20, Module: 2, Thickness: 1, RootFillet: 5, Chamfer: 5, FlankSegs: 20},
		{Teeth: 50, Module: 2, Thickness: 30, RootFillet: 5, Chamfer: 5, BoreRadius: 40},
	} {
		t.Run(fmt.Sprintf("%dx%g_%g_%g", o.Teeth, o.Module, o.RootFillet, o.Chamfer), func(t *testing.T) {
			m, err := Gear(o)
			if err != nil {
				t.Fatal(err)
			}
			rep := m.CheckTopology()
			genus := 0
			if o.BoreRadius > 0 {
				genus = 1
			}
			if !rep.Watertight || rep.OrientationErrors > 0 || rep.Volume <= 0 || rep.Genus != genus || rep.Shells != 1 {
				t.Fatalf("topology %+v", rep)
			}
			if n, at := m.SelfIntersections(); n > 0 {
				t.Fatalf("%d crossing triangle pairs near %v", n, at)
			}
			rp, tol := 0.5*o.Module*float64(o.Teeth), 1e-9*o.Module*float64(o.Teeth)
			outer, inner := 0.0, math.Inf(1)
			for _, v := range m.Verts {
				r := math.Hypot(v.X, v.Z)
				outer, inner = max(outer, r), min(inner, r)
				if math.Abs(v.Y) > 0.5*o.Thickness+tol {
					t.Fatalf("vertex %v is off the faces", v)
				}
			}
			if math.Abs(outer-rp-o.Module) > tol {
				t.Errorf("outside radius %g, want %g", outer, rp+o.Module)
			}
			if o.BoreRadius > 0 && math.Abs(inner-o.BoreRadius) > tol {
				t.Errorf("bore radius %g, want %g", inner, o.BoreRadius)
			}
			if b := m.Bounds(); math.Abs(b.Max.X-rp-o.Module) > tol {
				t.Errorf("the tooth on +x reaches %g, want %g", b.Max.X, rp+o.Module)
			}
			// The tooth on +x crosses the pitch circle a quarter of the pitch either side of its middle.
			if o.FlankSegs != 1 {
				want := math.Pi / 2 / float64(o.Teeth)
				got := math.Inf(1)
				for _, f := range m.Faces {
					if f.Tag != "sides" {
						continue
					}
					a, b := m.Verts[f.Verts[0]], m.Verts[f.Verts[1]]
					ra, rb := math.Hypot(a.X, a.Z)-rp, math.Hypot(b.X, b.Z)-rp
					if ra*rb < 0 {
						q := a.Lerp(b, ra/(ra-rb))
						got = min(got, math.Abs(math.Atan2(-q.Z, q.X)))
					}
				}
				if math.Abs(got-want) > 0.01*want {
					t.Errorf("half the tooth at the pitch circle spans %g rad, want %g", got, want)
				}
			}
		})
	}
	if _, err := Gear(GearOptions{Teeth: 5, Module: 1, Thickness: 1, PressureAngle: 40 * deg}); err == nil {
		t.Error("a gear whose teeth end in a point was built")
	}
}
