package sceneuvsets

import (
	"image/color"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// decoded returns the maps of m that have an image.
func decoded(m *scenemodel.Material) []**scenemodel.Texture {
	var out []**scenemodel.Texture
	for _, t := range Textures(m) {
		if (*t.Field).Image != nil {
			out = append(out, t.Field)
		}
	}
	return out
}

// A file with both UV sets keeps every map where it is read. A part with all its maps at one place of the first set is written as for a format with that one alone.
func TestInFile(t *testing.T) {
	f := File{Writes: decoded}
	for _, c := range slotCases {
		t.Run(c.name, func(t *testing.T) {
			b := built(slotPart(t, c.base, c.norm))
			src := b.Drawables[0].Parts[0]
			out, _ := InFile(b, nil, f)
			p := &out.Drawables[0].Parts[0]
			if left := leftOut(&src.Material, &p.Material); len(left) > 0 {
				t.Errorf("left out %v", left)
			}
			for v := range p.Mesh.Positions {
				for _, s := range []Map{BaseColor, Normal} {
					if got, want := At(&p.Mesh, FileUV(&p.Material, s, false))[v], Of(&src.Mesh, &src.Material, s)[v]; !near2(got, want) {
						t.Errorf("vertex %d reads the %s map at %v, not %v", v, s, got, want)
					}
				}
			}
			if one := c.fits && c.base.UVSet == 0; one != (Plain(&p.Material, BaseColor) && Plain(&p.Material, Normal)) || !one && out != b {
				t.Errorf("the maps are read at %+v and %+v", Resolve(&p.Material, BaseColor), Resolve(&p.Material, Normal))
			}
		})
	}
}

// Only the maps a format writes make a part keep both sets, and a mesh without the second reads a map on it at the first.
func TestInFileWrites(t *testing.T) {
	turned := at(0, [2]float32{}, [2]float32{1, 1}, 0.5)
	part := slotPart(t, turned, render3d.TextureUV{})
	b := built(part)
	out, _ := InFile(b, nil, File{Writes: func(m *scenemodel.Material) []**scenemodel.Texture {
		return []**scenemodel.Texture{&m.BaseColorTexture}
	}})
	if p := out.Drawables[0].Parts[0]; !Plain(&p.Material, BaseColor) || p.Material.NormalTexture != nil {
		t.Errorf("the base colour is read at %+v for a map the file leaves out", Resolve(&p.Material, BaseColor))
	}

	part = slotPart(t, render3d.TextureUV{}, render3d.TextureUV{UVSet: 1})
	part.Mesh.UV2s = nil
	b = built(part)
	out, _ = InFile(b, nil, File{Writes: decoded})
	if p := &out.Drawables[0].Parts[0]; p.Material.NormalTexture == nil || !slices.Equal(p.Mesh.UV2s, part.Mesh.UVs) {
		t.Errorf("normal map %v at %v", p.Material.NormalTexture, p.Mesh.UV2s)
	}
	if b.Drawables[0].Parts[0].Mesh.UV2s != nil {
		t.Error("the scene changed")
	}
}

// A variant scene that reads a map elsewhere keeps the geometry both draw on as it is.
func TestInFileVariants(t *testing.T) {
	uv := at(0, [2]float32{}, [2]float32{1, 1}, 0.5)
	b := built(slotPart(t, uv, uv))
	v := built(slotPart(t, uv, render3d.TextureUV{UVSet: 1}))
	out, vs := InFile(b, []*scenemodel.Built{v}, File{Writes: decoded, Scale: true})
	if out != b || vs[0] != v {
		t.Errorf("the base colour is read at %+v", Resolve(&out.Drawables[0].Parts[0].Material, BaseColor))
	}
	out, vs = InFile(b, []*scenemodel.Built{built(slotPart(t, uv, uv))}, File{Writes: decoded, Scale: true})
	if p, q := &out.Drawables[0].Parts[0], &vs[0].Drawables[0].Parts[0]; !Plain(&p.Material, Normal) || !Plain(&q.Material, Normal) || !slices.Equal(p.Mesh.UVs, q.Mesh.UVs) {
		t.Errorf("read at %+v and %+v", Resolve(&p.Material, Normal), Resolve(&q.Material, Normal))
	}
}

func TestPlacement(t *testing.T) {
	for _, tr := range []render3d.UVTransform{
		render3d.IdentityUVTransform(),
		{Scale: [2]float32{2, 3}, Offset: [2]float32{0.25, -0.5}},
		{Scale: [2]float32{1, 1}, Rotation: math.Pi / 2, Offset: [2]float32{0, 1}},
		{Scale: [2]float32{2, -1.5}, Rotation: -0.7, Offset: [2]float32{0.1, 0.2}},
	} {
		p := PlacementOf(tr)
		if p.IsIdentity() != tr.IsIdentity() {
			t.Errorf("%+v is %+v", tr, p)
		}
		for _, uv := range quad(t).UVs {
			// Scale, turn counter-clockwise, move, with V up.
			s, c := math.Sincos(p.Rotation * math.Pi / 180)
			x, y := float64(uv.X)*p.Scale[0], (1-float64(uv.Y))*p.Scale[1]
			x, y = c*x-s*y+p.Offset[0], s*x+c*y+p.Offset[1]
			if want := tr.Apply(uv); math.Abs(x-float64(want.X)) > 1e-5 || math.Abs(1-y-float64(want.Y)) > 1e-5 {
				t.Errorf("%+v takes %v to %v, %v, not %v", tr, uv, x, 1-y, want)
			}
			if got, want := p.UVTransform().Apply(uv), tr.Apply(uv); !near2(got, want) {
				t.Errorf("%+v comes back as %+v", tr, p.UVTransform())
			}
		}
	}
}

// Two meshes that have a material's sets in different places need two materials.
func TestPlacer(t *testing.T) {
	one := Placement{Scale: [2]float64{1, 1}}
	p := Placer{
		Materials: []scenemodel.Material{{Name: "skin", BaseColorTexture: tex("base", color.White), NormalTexture: tex("normal", color.White)}},
		At:        [][]Placed{{{BaseColor, "a", one}, {Normal, "b", one}}},
	}
	use := func(keep, left []string, want int, lost ...Map) {
		t.Helper()
		if i, l := p.Use(0, SetNumber(keep, left)); i != want || !slices.Equal(l, lost) {
			t.Errorf("sets %v without %v: material %d without %v", keep, left, i, l)
		}
	}
	use([]string{"a", "b"}, nil, 0)
	use([]string{"b", "a"}, nil, 1)
	use([]string{"a", "b"}, nil, 0)
	use([]string{"a", "c"}, []string{"b"}, 2, Normal)
	use(nil, nil, 3)
	for i, want := range [][2]uint8{{0, 1}, {1, 0}, {0, 0}, {0, 0}} {
		m := &p.Materials[i]
		if got := [2]uint8{Resolve(m, BaseColor).UVSet, Resolve(m, Normal).UVSet}; got != want || (m.NormalTexture == nil) != (i == 2) {
			t.Errorf("material %d reads the sets %v, normal map %v", i, got, m.NormalTexture != nil)
		}
	}
	if i, _ := p.Use(-1, SetNumber(nil, nil)); i != -1 {
		t.Errorf("no material became %d", i)
	}
}
