package sceneuvminimize

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// pinTestBox is a box whose six faces are separate UV islands laid side by side, so the packer has several charts to place.
func pinTestBox(sx, sy, sz float32) render3d.Mesh {
	m := makeTestBoxMesh(sx, sy, sz)
	for v := range m.UVs {
		m.UVs[v].X += float32(2 * (v / 4))
	}
	return m
}

// pinTestScene has a pinned trim box whose stacked faces fill [0,0.4]^2 of tile 1001 and two free boxes with material "free".
func pinTestScene(pinU, pinV float32) *scenemodel.Built {
	trim := makeTestBoxMesh(1, 1, 1)
	for v := range trim.UVs {
		trim.UVs[v] = math3d.Vec2{X: trim.UVs[v].X*0.4 + pinU, Y: trim.UVs[v].Y*0.4 + pinV}
	}
	nt, na, nb := scene3d.NewNode("trim"), scene3d.NewNode("a"), scene3d.NewNode("b")
	na.SetPosition(math3d.Vec3{X: 3})
	nb.SetPosition(math3d.Vec3{X: 6})
	return &scenemodel.Built{
		Objects: map[string]*scene3d.Node{"trim": nt, "a": na, "b": nb},
		Drawables: []*scenemodel.Drawable{
			{Object: "trim", Node: nt, Parts: []scenemodel.Part{{Mesh: trim, Material: scenemodel.Material{Name: "trim"}}}},
			{Object: "a", Node: na, Parts: []scenemodel.Part{{Mesh: pinTestBox(1, 1, 1), Material: scenemodel.Material{Name: "free"}}}},
			{Object: "b", Node: nb, Parts: []scenemodel.Part{{Mesh: pinTestBox(2, 1, 1), Material: scenemodel.Material{Name: "free"}}}},
		},
	}
}

func uvBits(m *render3d.Mesh) []uint32 {
	var out []uint32
	for _, uv := range m.UVs {
		out = append(out, math.Float32bits(uv.X), math.Float32bits(uv.Y))
	}
	return out
}

// faceBoxes is the UV bounding box of each face (island) of a pinTestBox mesh.
func faceBoxes(m *render3d.Mesh) [][4]float64 {
	var out [][4]float64
	for f := 0; f < len(m.UVs); f += 4 {
		b := [4]float64{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
		for _, uv := range m.UVs[f : f+4] {
			b[0], b[1] = min(b[0], float64(uv.X)), min(b[1], float64(uv.Y))
			b[2], b[3] = max(b[2], float64(uv.X)), max(b[3], float64(uv.Y))
		}
		out = append(out, b)
	}
	return out
}

func boxesOverlap(a, b [4]float64, gap float64) bool {
	return a[0] < b[2]+gap && b[0] < a[2]+gap && a[1] < b[3]+gap && b[1] < a[3]+gap
}

func TestPackBuiltUVsPinned(t *testing.T) {
	const size, margin = 512, 4
	for _, tc := range []struct {
		name string
		opts sceneuvpack.UVPackOptions
	}{
		{"object", sceneuvpack.UVPackOptions{Size: size, Margin: margin, PinObjects: []string{"trim"}}},
		{"material", sceneuvpack.UVPackOptions{Size: size, Margin: margin, PinMaterials: []string{"trim"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := pinTestScene(0, 0)
			before := uvBits(&b.Drawables[0].Parts[0].Mesh)
			rep, err := sceneuvpack.PackBuiltUVs(b, "", tc.opts)
			if err != nil {
				t.Fatalf("PackBuiltUVs: %v", err)
			}
			if rep.PinnedIslands != 6 || rep.Charts != 12 {
				t.Errorf("report %+v, want the 6 stacked faces of trim pinned and 12 packed charts", rep)
			}
			trim := &b.Drawables[0].Parts[0].Mesh
			if !slices.Equal(uvBits(trim), before) {
				t.Errorf("pinned UVs changed")
			}
			if trim.Tangents != nil {
				t.Errorf("pinned part got tangents regenerated")
			}
			pinBox := [4]float64{0, 0, 0.4, 0.4}
			var packed [][4]float64
			for _, d := range b.Drawables[1:] {
				packed = append(packed, faceBoxes(&d.Parts[0].Mesh)...)
			}
			gap := float64(margin) / size * 0.99
			for i, p := range packed {
				if p[0] < 0 || p[1] < 0 || p[2] > 1 || p[3] > 1 {
					t.Errorf("island %d %v leaves [0,1]^2", i, p)
				}
				if boxesOverlap(p, pinBox, gap) {
					t.Errorf("island %d %v is within the margin of the pinned island", i, p)
				}
				for j := range i {
					if boxesOverlap(p, packed[j], gap) {
						t.Errorf("islands %d %v and %d %v overlap", i, p, j, packed[j])
					}
				}
			}
		})
	}
}

func TestPackBuiltUVsPinnedDeterministic(t *testing.T) {
	opts := sceneuvpack.UVPackOptions{Size: 1024, Margin: 4, PinObjects: []string{"trim"}, Tile: 1012}
	b1, b2 := pinTestScene(1, 1), pinTestScene(1, 1)
	if _, err := sceneuvpack.PackBuiltUVs(b1, "", opts); err != nil {
		t.Fatal(err)
	}
	if _, err := sceneuvpack.PackBuiltUVs(b2, "", opts); err != nil {
		t.Fatal(err)
	}
	for i := range b1.Drawables {
		if !slices.Equal(uvBits(&b1.Drawables[i].Parts[0].Mesh), uvBits(&b2.Drawables[i].Parts[0].Mesh)) {
			t.Errorf("drawable %d UVs differ between runs", i)
		}
	}
}

func TestPackBuiltUVsTile(t *testing.T) {
	opts := sceneuvpack.UVPackOptions{Size: 512, Margin: 4}
	ref := pinTestScene(0, 0)
	if _, err := sceneuvpack.PackBuiltUVs(ref, "", opts); err != nil {
		t.Fatal(err)
	}
	same := pinTestScene(0, 0)
	opts.Tile = 1001
	if _, err := sceneuvpack.PackBuiltUVs(same, "", opts); err != nil {
		t.Fatal(err)
	}
	tiled := pinTestScene(0, 0)
	opts.Tile = 1013 // u 2, v 1
	if _, err := sceneuvpack.PackBuiltUVs(tiled, "", opts); err != nil {
		t.Fatal(err)
	}
	for i := range ref.Drawables {
		r, s, m := &ref.Drawables[i].Parts[0].Mesh, &same.Drawables[i].Parts[0].Mesh, &tiled.Drawables[i].Parts[0].Mesh
		if !slices.Equal(uvBits(r), uvBits(s)) {
			t.Errorf("drawable %d: tile 1001 differs from the default", i)
		}
		for v, uv := range m.UVs {
			if uv.X < 2 || uv.X > 3 || uv.Y < 1 || uv.Y > 2 {
				t.Fatalf("drawable %d vertex %d UV %v is outside tile 1013", i, v, uv)
			}
			if math.Abs(float64(uv.X-2-r.UVs[v].X)) > 1e-6 || math.Abs(float64(uv.Y-1-r.UVs[v].Y)) > 1e-6 {
				t.Fatalf("drawable %d vertex %d UV %v is not the default layout %v shifted into tile 1013", i, v, uv, r.UVs[v])
			}
		}
	}
	if _, err := sceneuvpack.PackBuiltUVs(pinTestScene(0, 0), "", sceneuvpack.UVPackOptions{Tile: 1000}); err == nil {
		t.Error("tile 1000 accepted")
	}
}

// A pinned island outside the target tile leaves the tile to the others, packed as if it were not there.
func TestPackBuiltUVsPinnedOtherTile(t *testing.T) {
	pinned := pinTestScene(1, 0) // tile 1002
	if _, err := sceneuvpack.PackBuiltUVs(pinned, "", sceneuvpack.UVPackOptions{Size: 512, Margin: 4, PinObjects: []string{"trim"}}); err != nil {
		t.Fatal(err)
	}
	alone := pinTestScene(1, 0)
	alone.Drawables = alone.Drawables[1:]
	if _, err := sceneuvpack.PackBuiltUVs(alone, "", sceneuvpack.UVPackOptions{Size: 512, Margin: 4}); err != nil {
		t.Fatal(err)
	}
	for i := range alone.Drawables {
		if !slices.Equal(uvBits(&pinned.Drawables[i+1].Parts[0].Mesh), uvBits(&alone.Drawables[i].Parts[0].Mesh)) {
			t.Errorf("drawable %d packed differently beside a pinned island in another tile", i+1)
		}
	}
}

func TestPackBuiltUVsPinErrors(t *testing.T) {
	for _, tc := range []struct {
		opts sceneuvpack.UVPackOptions
		want string
	}{
		{sceneuvpack.UVPackOptions{PinObjects: []string{"nope"}}, "unknown pinned object"},
		{sceneuvpack.UVPackOptions{PinMaterials: []string{"nope"}}, "pinned material nope"},
		{sceneuvpack.UVPackOptions{PinMaterials: []string{"trim", "free"}}, "every UV island is pinned"},
		{sceneuvpack.UVPackOptions{PinMaterials: []string{"material_0"}}, "every UV island is pinned"},
	} {
		_, err := sceneuvpack.PackBuiltUVs(pinTestScene(0, 0), "", tc.opts)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%+v: error %v, want %q", tc.opts, err, tc.want)
		}
	}
}
