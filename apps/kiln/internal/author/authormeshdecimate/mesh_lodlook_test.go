package authormeshdecimate

import (
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// lookStud returns a ball of 80<<2*fine triangles with studs balls of 20<<2*fine around its waist, those of skip left out.
func lookStud(fine int, studs int, skip map[int]bool) render3d.Mesh {
	out := mlodMakeSubdividedSphere(fine + 1)
	small := mlodMakeSubdividedSphere(fine)
	for i := range studs {
		if skip[i] {
			continue
		}
		a := 2 * math.Pi * float64(i) / float64(studs)
		base := uint32(len(out.Positions))
		for _, p := range small.Positions {
			out.Positions = append(out.Positions, math3d.Vec3{X: 0.08*p.X + float32(math.Cos(a)), Y: 0.08 * p.Y, Z: 0.08*p.Z + float32(math.Sin(a))})
		}
		out.Normals = append(out.Normals, small.Normals...)
		out.UVs = append(out.UVs, small.UVs...)
		for _, t := range small.Indices {
			out.Indices = append(out.Indices, base+t)
		}
	}
	return out
}

// TestMeshLODCheckLook holds the check to passing a coarse level that still looks like its model, and to naming what is wrong with one that does not, which its surface error alone lets through.
func TestMeshLODCheckLook(t *testing.T) {
	const studs = 8
	dir := t.TempDir()
	lod0 := filepath.Join(dir, "lod0.glb")
	mlckWriteTestGLB(t, lod0, lookStud(2, studs, nil), false)
	good := func() render3d.Mesh { return lookStud(1, studs, nil) }
	for name, tc := range map[string]struct {
		mesh func() render3d.Mesh
		want string
	}{
		"good": {mesh: good},
		"lost": {want: "leaves out 2 small parts", mesh: func() render3d.Mesh { return lookStud(1, studs, map[int]bool{2: true, 5: true}) }},
		"spike": {want: "corners pulled out", mesh: func() render3d.Mesh {
			m := good()
			m.Positions[3] = m.Positions[3].Scale(1.2)
			return m
		}},
		"folded": {want: "folded faces", mesh: func() render3d.Mesh {
			m := good()
			for t := range 6 {
				m.Indices[3*t+1], m.Indices[3*t+2] = m.Indices[3*t+2], m.Indices[3*t+1]
			}
			return m
		}},
		"hole": {want: "holes or gaps", mesh: func() render3d.Mesh {
			// The top of the ball and what lies below it.
			m := good()
			var kept []uint32
			for i := 0; i < len(m.Indices); i += 3 {
				c := m.Positions[m.Indices[i]].Add(m.Positions[m.Indices[i+1]]).Add(m.Positions[m.Indices[i+2]]).Scale(1.0 / 3)
				if math.Hypot(float64(c.X), float64(c.Z)) > 0.35 {
					kept = append(kept, m.Indices[i:i+3]...)
				}
			}
			m.Indices = kept
			return m
		}},
	} {
		t.Run(name, func(t *testing.T) {
			lod1 := filepath.Join(t.TempDir(), "lod1.glb")
			mlckWriteTestGLB(t, lod1, tc.mesh(), false)
			rep, err := CheckMeshLODs([]string{lod0, lod1}, DefaultMeshLODCheckOptions())
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(rep.Violations, "\n"); rep.Pass != (tc.want == "") || !strings.Contains(got, tc.want) {
				t.Errorf("pass %v with %q, want %q: %+v", rep.Pass, got, tc.want, rep.Levels[1].Look)
			}
			opts := DefaultMeshLODCheckOptions()
			opts.Look = false
			if rep, err = CheckMeshLODs([]string{lod0, lod1}, opts); err != nil || !rep.Pass || rep.Levels[1].Look != nil {
				t.Errorf("without the look: %v, %v", rep.Violations, err)
			}
		})
	}
}

// lookWrite writes a level of one object with parts to path.
func lookWrite(t *testing.T, path string, parts ...scenemodel.Part) {
	t.Helper()
	root, node := scene3d.NewNode("root"), scene3d.NewNode("obj")
	_ = root.AddChild(node)
	for i := range parts {
		parts[i].MeshID, parts[i].MaterialID = uint32(i), uint32(i)
	}
	glb, _, err := sceneexportglb.ExportGLB(&scenemodel.Built{
		Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{"obj": node},
		Drawables: []*scenemodel.Drawable{{Node: node, Object: "obj", Parts: parts}}, Meshes: len(parts), Materials: len(parts),
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestMeshLODCheckLookOtherMaterials holds the check to judging what a level shows by its shape where it draws all materials from one atlas, to missing knobs that are painted over all the same, and to leaving a far level of cards, whose texture holds the picture, alone.
func TestMeshLODCheckLookOtherMaterials(t *testing.T) {
	paint := func(name string, r, g, b float32) scenemodel.Material {
		return scenemodel.Material{Name: name, BaseColor: math3d.Vec4{X: r, Y: g, Z: b, W: 1}, Roughness: 0.5}
	}
	body, knob, atlas := paint("body", 0.7, 0.7, 0.7), paint("knob", 0.8, 0.1, 0.1), paint("atlas", 1, 1, 1)
	ball := func(fine int) render3d.Mesh { return mlodMakeSubdividedSphere(fine + 1) }
	knobs := func(fine int) render3d.Mesh {
		small := mlodMakeSubdividedSphere(fine)
		var out render3d.Mesh
		for i := range 6 {
			a := math.Pi * float64(i) / 3
			base := uint32(len(out.Positions))
			for _, p := range small.Positions {
				out.Positions = append(out.Positions, math3d.Vec3{X: 0.15*p.X + float32(math.Cos(a)), Y: 0.15 * p.Y, Z: 0.15*p.Z + float32(math.Sin(a))})
			}
			out.Normals, out.UVs = append(out.Normals, small.Normals...), append(out.UVs, small.UVs...)
			for _, v := range small.Indices {
				out.Indices = append(out.Indices, base+v)
			}
		}
		return out
	}
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	img.Set(1, 1, color.NRGBA{R: 200, A: 255})
	card := paint("obj_billboard", 1, 1, 1)
	card.AlphaMode, card.AlphaCutoff, card.BaseColorTexture = render3d.AlphaMask, 0.5, &scenemodel.Texture{Name: "obj_albedo.png", Image: img}
	quad := render3d.Mesh{
		Positions: []math3d.Vec3{{X: -1.2, Y: -1.2}, {X: 1.2, Y: -1.2}, {X: 1.2, Y: 1.2}, {X: -1.2, Y: 1.2}},
		Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}},
		UVs:       []math3d.Vec2{{Y: 1}, {X: 1, Y: 1}, {X: 1}, {}},
		Indices:   []uint32{0, 1, 2, 0, 2, 3},
	}
	dir := t.TempDir()
	lod0 := filepath.Join(dir, "lod0.glb")
	lookWrite(t, lod0, scenemodel.Part{Mesh: ball(2), Material: body}, scenemodel.Part{Mesh: knobs(2), Material: knob})
	for name, tc := range map[string]struct {
		parts  []scenemodel.Part
		want   string
		looked bool
	}{
		"kept":    {looked: true, parts: []scenemodel.Part{{Mesh: ball(1), Material: body}, {Mesh: knobs(1), Material: knob}}},
		"atlas":   {looked: true, parts: []scenemodel.Part{{Mesh: ball(1), Material: atlas}, {Mesh: knobs(1), Material: atlas}}},
		"painted": {looked: true, want: "leaves out 6 small parts", parts: []scenemodel.Part{{Mesh: ball(1), Material: body}, {Mesh: knobs(1), Material: body}}},
		"card":    {parts: []scenemodel.Part{{Mesh: quad, Material: card}}},
	} {
		t.Run(name, func(t *testing.T) {
			lod1 := filepath.Join(t.TempDir(), "lod1.glb")
			lookWrite(t, lod1, tc.parts...)
			rep, err := CheckMeshLODs([]string{lod0, lod1}, DefaultMeshLODCheckOptions())
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(rep.Violations, "\n"); rep.Pass != (tc.want == "") || !strings.Contains(got, tc.want) || (rep.Levels[1].Look != nil) != tc.looked {
				t.Errorf("pass %v with %q, want %q: %+v", rep.Pass, got, tc.want, rep.Levels[1].Look)
			}
		})
	}
}
