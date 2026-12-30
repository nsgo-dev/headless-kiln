package scenesurface

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestClassify(t *testing.T) {
	flat := func(name string, r, g, b, metallic, roughness float32) *scenemodel.Material {
		m := &scenemodel.Material{Name: name}
		m.BaseColor = math3d.Vec4{X: r, Y: g, Z: b, W: 1}
		m.Metallic, m.Roughness = metallic, roughness
		return m
	}
	for _, c := range []struct {
		m    *scenemodel.Material
		want Surface
	}{
		{flat("oak", 0.3, 0.15, 0.05, 0, 0.7), Wood},
		{flat("cast_iron", 0.1, 0.1, 0.1, 1, 0.5), Metal},
		{flat("ironBand", 0.1, 0.1, 0.1, 1, 0.5), Metal},
		{flat("wood_stain_red", 0.4, 0.05, 0.05, 0, 0.7), Wood},
		{flat("window_glass", 0.4, 0.5, 0.6, 0, 0.05), Plain},
		{flat("seat leather", 0.2, 0.1, 0.05, 0, 0.6), Leather},
		{flat("mat_3", 0.4, 0.4, 0.4, 1, 0.4), Metal},
		{flat("mat_4", 0.25, 0.11, 0.04, 0, 0.8), Wood},
		{flat("mat_5", 0.3, 0.3, 0.3, 0, 0.9), Stone},
		{flat("mat_7", 0.05, 0.15, 0.03, 0, 0.85), Foliage},
		{flat("mat_6", 0.02, 0.1, 0.6, 0, 0.4), Paint},
	} {
		if got := Classify(c.m); got != c.want {
			t.Errorf("%s: %s, want %s", c.m.Name, got, c.want)
		}
	}
	glow := flat("iron", 0.1, 0.1, 0.1, 1, 0.5)
	glow.Emissive = math3d.Vec3{X: 1}
	if got := Classify(glow); got != Plain {
		t.Errorf("an emissive material is %s, want plain", got)
	}
}

// TestProjectBoard checks that a board turned any way carries V along its length at the tile's scale, and that no face shows the tile mirrored.
func TestProjectBoard(t *testing.T) {
	const repeat = 0.5
	mesh := box(0.1, 1.2, 0.03)
	for _, turn := range []math3d.Quat{{W: 1}, math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, 1.1), math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, math.Pi/2)} {
		world := math3d.TRS(math3d.Vec3{X: 3}, turn, math3d.Vec3{X: 1, Y: 1, Z: 1})
		pos, tri, n := corners(mesh, world)
		if n != 1 {
			t.Fatalf("a box is %d shells, want 1", n)
		}
		uv := project(pos, tri, layOut(pos, tri, n, 1), repeat).UV2
		along := world.TransformPoint(math3d.Vec3{Y: 1})
		origin := world.TransformPoint(math3d.Vec3{})
		length := vec{float64(along.X - origin.X), float64(along.Y - origin.Y), float64(along.Z - origin.Z)}
		for c := 0; c < len(pos); c += 3 {
			e1, e2 := sub(pos[c+1], pos[c]), sub(pos[c+2], pos[c])
			normal := unit(cross(e1, e2))
			du1, dv1 := float64(uv[c+1].X-uv[c].X), float64(uv[c+1].Y-uv[c].Y)
			du2, dv2 := float64(uv[c+2].X-uv[c].X), float64(uv[c+2].Y-uv[c].Y)
			// V runs down the image, so an unmirrored face turns the other way in UV space than it does seen from outside.
			if area := du1*dv2 - du2*dv1; area >= 0 {
				t.Errorf("corner %d: the face's UV area is %g, mirrored", c, area)
			}
			if math.Abs(dot(normal, length)) > 0.5 {
				continue // the board's ends
			}
			for _, e := range []struct {
				e  vec
				dv float64
			}{{e1, dv1}, {e2, dv2}} {
				if want := math.Abs(dot(e.e, length)) / repeat; math.Abs(math.Abs(e.dv)-want) > 1e-4 {
					t.Errorf("corner %d: V moves %g along an edge that runs %g repeats along the board", c, e.dv, want)
				}
			}
		}
	}
}

func box(w, h, d float32) render3d.Mesh {
	x, y, z := w/2, h/2, d/2
	quad := func(a, b, c, e math3d.Vec3) []math3d.Vec3 { return []math3d.Vec3{a, b, c, a, c, e} }
	v := func(sx, sy, sz float32) math3d.Vec3 { return math3d.Vec3{X: sx * x, Y: sy * y, Z: sz * z} }
	var m render3d.Mesh
	for _, q := range [][]math3d.Vec3{
		quad(v(-1, -1, 1), v(1, -1, 1), v(1, 1, 1), v(-1, 1, 1)),
		quad(v(1, -1, -1), v(-1, -1, -1), v(-1, 1, -1), v(1, 1, -1)),
		quad(v(1, -1, 1), v(1, -1, -1), v(1, 1, -1), v(1, 1, 1)),
		quad(v(-1, -1, -1), v(-1, -1, 1), v(-1, 1, 1), v(-1, 1, -1)),
		quad(v(-1, 1, 1), v(1, 1, 1), v(1, 1, -1), v(-1, 1, -1)),
		quad(v(-1, -1, -1), v(1, -1, -1), v(1, -1, 1), v(-1, -1, 1)),
	} {
		m.Positions = append(m.Positions, q...)
	}
	return m
}
