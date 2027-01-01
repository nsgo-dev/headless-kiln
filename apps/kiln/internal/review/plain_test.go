package review

import (
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// block is a box of the given size about at, its faces shaded flat.
func block(at, size math3d.Vec3) render3d.Mesh {
	var m render3d.Mesh
	for axis := range 3 {
		for _, sign := range []float32{-1, 1} {
			corner := func(u, v float32) math3d.Vec3 {
				var c [3]float32
				c[axis], c[(axis+1)%3], c[(axis+2)%3] = sign, u*sign, v
				return math3d.Vec3{X: at.X + c[0]*size.X/2, Y: at.Y + c[1]*size.Y/2, Z: at.Z + c[2]*size.Z/2}
			}
			var n [3]float32
			n[axis] = sign
			i := uint32(len(m.Positions))
			m.Positions = append(m.Positions, corner(-1, -1), corner(1, -1), corner(1, 1), corner(-1, 1))
			for range 4 {
				m.Normals = append(m.Normals, math3d.Vec3{X: n[0], Y: n[1], Z: n[2]})
			}
			m.Indices = append(m.Indices, i, i+1, i+2, i, i+2, i+3)
		}
	}
	return m
}

// bricks is a wall of n by n bricks in front of the plane z = z, in tones of m when vary is set.
func bricks(n int, z float32, m scenemodel.Material, vary bool) []scenemodel.Part {
	var out []scenemodel.Part
	size := 2 / float32(n)
	for i := range n * n {
		b := m
		if vary {
			b.BaseColor = b.BaseColor.Scale(0.7 + 0.3*float32(i*7%5)/4)
			b.BaseColor.W = 1
		}
		at := math3d.Vec3{X: (float32(i%n)+0.5)*size - 1, Y: (float32(i/n) + 0.5) * size, Z: z}
		out = append(out, scenemodel.Part{Mesh: block(at, math3d.Vec3{X: size * 0.9, Y: size * 0.9, Z: 0.1}), Material: b})
	}
	return out
}

func TestPlainest(t *testing.T) {
	v := func(x, y, z float32) math3d.Vec3 { return math3d.Vec3{X: x, Y: y, Z: z} }
	wall := scenemodel.Part{Mesh: block(v(0, 1, 0), v(2, 2, 1)), Material: wood}
	glow := wood
	glow.Name, glow.Emissive = "fire", v(1, 0.3, 0)
	lamp := scenemodel.Part{Mesh: block(v(0, 1, 0.7), v(0.5, 0.5, 0.1)), Material: glow}
	hot := lamp
	hot.Material.EmissiveTexture = checkered()
	hot.Mesh.UVs = nil
	for range hot.Mesh.Positions {
		hot.Mesh.UVs = append(hot.Mesh.UVs, math3d.Vec2{})
	}
	for i := 0; i < len(hot.Mesh.UVs); i += 4 {
		hot.Mesh.UVs[i+1].X, hot.Mesh.UVs[i+2], hot.Mesh.UVs[i+3].Y = 1, math3d.Vec2{X: 1, Y: 1}, 1
	}
	around := append(append([]scenemodel.Part{}, bricks(10, 0.55, wood, true)...), bricks(10, -0.55, wood, true)...)
	ends := []scenemodel.Part{}
	for _, p := range around {
		q := p
		q.Mesh.Positions = nil
		for _, c := range p.Mesh.Positions {
			q.Mesh.Positions = append(q.Mesh.Positions, v(c.Z*1.9, c.Y, c.X*0.5))
		}
		q.Mesh.Normals = nil
		for _, c := range p.Mesh.Normals {
			q.Mesh.Normals = append(q.Mesh.Normals, v(c.Z, c.Y, c.X))
		}
		for i := 0; i < len(p.Mesh.Indices); i += 3 {
			if i == 0 {
				q.Mesh.Indices = nil
			}
			q.Mesh.Indices = append(q.Mesh.Indices, p.Mesh.Indices[i], p.Mesh.Indices[i+2], p.Mesh.Indices[i+1])
		}
		ends = append(ends, q)
	}
	finished := append(append([]scenemodel.Part{wall}, around...), ends...)
	half := func(x float32) scenemodel.Part {
		return scenemodel.Part{Mesh: block(v(x, 1, 0), v(1, 2, 1)), Material: wood}
	}
	for _, tc := range []struct {
		name  string
		parts []scenemodel.Part
		want  string
		not   string
	}{
		{"wall with bricks in front only", append([]scenemodel.Part{wall}, bricks(10, 0.55, wood, true)...), PlainSide, PlainPieces},
		{"wall with bricks all round", finished, "", PlainSide},
		{"bricks of one colour", append([]scenemodel.Part{wall}, bricks(10, 0.55, wood, false)...), PlainPieces, ""},
		{"lamp of one colour", []scenemodel.Part{wall, lamp}, PlainGlow, PlainSeam},
		{"lamp with a picture", []scenemodel.Part{wall, hot}, "", PlainGlow},
		{"walls with a slit", []scenemodel.Part{half(-0.505), half(0.505)}, PlainSeam, PlainGlow},
		{"walls that touch", []scenemodel.Part{half(-0.5), half(0.5)}, "", PlainSeam},
	} {
		rep, err := Look(model(t, tc.parts...), Options{Path: "m.glb"})
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		got := []string{}
		for _, f := range rep.Plain {
			got = append(got, f.Code)
			if f.Message == "" || f.Fix == "" {
				t.Errorf("%s: %+v has no message or fix", tc.name, f)
			}
		}
		if tc.want != "" && !slices.Contains(got, tc.want) || tc.not != "" && slices.Contains(got, tc.not) || len(got) > plainMost {
			t.Errorf("%s: %+v, want %q and not %q", tc.name, rep.Plain, tc.want, tc.not)
		}
		if tc.want == PlainSide && slices.Contains(got, PlainSide) && !strings.Contains(rep.Plain[slices.Index(got, PlainSide)].Message, "of the front") {
			t.Errorf("%s: %+v, want it set against the front", tc.name, rep.Plain)
		}
	}
}

func TestPlainMirror(t *testing.T) {
	v := func(x, y, z float32) math3d.Vec3 { return math3d.Vec3{X: x, Y: y, Z: z} }
	body := scenemodel.Part{Mesh: block(v(0, 1, 0), v(1, 2, 1)), Material: wood}
	arm := func(x, y float32) scenemodel.Part {
		return scenemodel.Part{Mesh: block(v(x, y, 0), v(0.3, 0.8, 0.3)), Material: wood}
	}
	for _, tc := range []struct {
		name, from string
		parts      []scenemodel.Part
		want       bool
	}{
		{"both arms down", "a.sculpt.yaml", []scenemodel.Part{body, arm(-0.7, 1), arm(0.7, 1)}, true},
		{"one arm up", "a.sculpt.yaml", []scenemodel.Part{body, arm(-0.7, 1), arm(0.7, 1.9)}, false},
		{"a cabinet", "a.cad.yaml", []scenemodel.Part{body, arm(-0.7, 1), arm(0.7, 1)}, false},
	} {
		rep, err := Look(model(t, tc.parts...), Options{Path: "a.glb", Authored: tc.from})
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got := slices.ContainsFunc(rep.Plain, func(f Finding) bool { return f.Code == PlainMirror }); got != tc.want {
			t.Errorf("%s: %+v, mirror image %v, want %v", tc.name, rep.Plain, got, tc.want)
		}
	}
}
