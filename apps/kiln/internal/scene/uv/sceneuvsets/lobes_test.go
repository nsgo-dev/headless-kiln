package sceneuvsets

import (
	"fmt"
	"image/color"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// lobePart is a part with a base colour read at base and every map of the extensions but the clear coat normal, the even ones read at even and the others at odd.
func lobePart(t *testing.T, base, even, odd render3d.TextureUV) scenemodel.Part {
	t.Helper()
	m := scenemodel.Material{Name: "skin", BaseColorTexture: tex("base", color.White)}
	uvs := slots{core: render3d.MaterialSlotUVs{BaseColor: base}}
	for s := Clearcoat; s < numMaps; s++ {
		if s == ClearcoatNormal {
			continue
		}
		*s.textures(&m)[0] = tex(s.String(), color.White)
		if *s.slot(&uvs) = even; s%2 == 1 {
			*s.slot(&uvs) = odd
		}
	}
	m.SlotUVs, m.LobeUVs = uvs.core, &uvs.lobes
	return scenemodel.Part{Mesh: quad(t), MeshID: 3, Material: m, MaterialID: 5}
}

// sameReads reports the maps of now that are read elsewhere than was reads them.
func sameReads(t *testing.T, now, was *scenemodel.Part) {
	t.Helper()
	for s := range numMaps {
		if s.used(&was.Material) != s.used(&now.Material) {
			t.Errorf("the %s map: %v, not %v", s, s.used(&now.Material), s.used(&was.Material))
			continue
		}
		if !s.used(&now.Material) {
			continue
		}
		got, want := Of(&now.Mesh, &now.Material, s), Of(&was.Mesh, &was.Material, s)
		if !slices.EqualFunc(got, want, near2) {
			t.Errorf("the %s map is read at %v, not %v", s, got, want)
		}
	}
}

func TestExtensionMapsKeepTheirCoordinates(t *testing.T) {
	first, second := render3d.TextureUV{}, render3d.TextureUV{UVSet: 1}
	turned := at(1, [2]float32{0.2, 0}, [2]float32{2, 2}, 0.5)
	for _, c := range []struct {
		name            string
		base, even, odd render3d.TextureUV
		free            bool // every map is on one set
	}{
		{"base on the second, extensions on both", second, first, second, false},
		{"base turned on the second, extensions there and on the first", turned, first, second, false},
		{"base on the second, extensions there and turned", second, second, turned, true},
		{"base on the first, extensions on both", first, second, turned, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			part := lobePart(t, c.base, c.even, c.odd)
			lobes := *part.Material.LobeUVs
			b := built(part)
			if left := ToFirst(b, nil); len(left) > 0 {
				t.Errorf("left out %v", left)
			}
			sameReads(t, &b.Drawables[0].Parts[0], &part)
			if *part.Material.LobeUVs != lobes {
				t.Error("the coordinates other parts may share changed")
			}

			b = built(part)
			err := FreeSecond(b, nil)
			if (err == nil) != c.free {
				t.Errorf("giving up the second set: %v", err)
			}
			if err == nil {
				b.Drawables[0].Parts[0].Mesh.UV2s = nil
				sameReads(t, &b.Drawables[0].Parts[0], &part)
			}
			if *part.Material.LobeUVs != lobes {
				t.Error("the coordinates other parts may share changed")
			}

			// One set carries what is read where the base colour is, and names the rest.
			b = built(part)
			p, misfits := &OneSet(b, false).Drawables[0].Parts[0], Misfits(b)
			for s := Clearcoat; s < numMaps; s++ {
				if !s.used(&part.Material) {
					continue
				}
				fits := Resolve(&part.Material, s) == Resolve(&part.Material, BaseColor)
				if s.used(&p.Material) != fits || slices.Contains(misfits, Left{"object0", "skin", s}) == fits {
					t.Errorf("the %s map: kept %v, fits %v, left out %v", s, s.used(&p.Material), fits, misfits)
				}
			}
			if p.Material.LobeUVs != nil {
				t.Errorf("maps at the base colour's coordinates keep %+v", p.Material.LobeUVs)
			}
		})
	}
}

// A tool that gives a material new maps on the first UV set leaves the maps of its extensions where they are read, those that followed the base colour too.
func TestUseFirstKeepsExtensionMaps(t *testing.T) {
	part := lobePart(t, render3d.TextureUV{UVSet: 1}, render3d.TextureUV{}, render3d.TextureUV{UVSet: 1})
	follow := part
	follow.Material.LobeUVs = nil
	for _, p := range []scenemodel.Part{part, follow} {
		now := p
		UseFirst(&now.Material, BaseColor)
		if !Plain(&now.Material, BaseColor) {
			t.Errorf("the new map is read at %+v", Resolve(&now.Material, BaseColor))
		}
		now.Material.SlotUVs.BaseColor = p.Material.SlotUVs.BaseColor
		sameReads(t, &now, &p)
	}
}

// coatBump is where the renderer turns the direction m's clear coat normal map holds at vertex v: as bump, but with the tangents of its own UV set when those of the mesh are for another.
func coatBump(t *testing.T, mesh *render3d.Mesh, m *scenemodel.Material, v int) math3d.Vec3 {
	t.Helper()
	own := *mesh
	coat := Resolve(m, ClearcoatNormal)
	if coat.UVSet != Resolve(m, tangentMap(m)).UVSet {
		uvs := mesh.UVs
		if coat.UVSet == 1 {
			uvs = mesh.UV2s
		}
		own.Tangents = withTangents(t, own, uvs)
	}
	as := scenemodel.Material{NormalTexture: m.ClearcoatNormalTexture}
	as.SlotUVs.Normal = coat
	return bump(t, &own, &as, v)
}

// A coat normal map on another UV set than the tangents takes its frame from the directions its coordinates grow in, which turn as much as the coordinates only where those are not stretched over the surface, as on this square.
func TestToFirstKeepsTheCoatNormal(t *testing.T) {
	places := []render3d.TextureUV{
		{}, {UVSet: 1},
		at(0, [2]float32{0.2, 0.7}, [2]float32{2, 2}, 0.7),
		at(1, [2]float32{1, 0}, [2]float32{-1, 1}, 0),
		at(1, [2]float32{}, [2]float32{2, -2}, -1.1),
	}
	flat := render3d.TextureUV{UVSet: 9} // no normal map
	for bi, base := range places {
		for ni, norm := range append(slices.Clone(places), flat) {
			for ci, coat := range places {
				t.Run(fmt.Sprint(bi, ni, ci), func(t *testing.T) {
					part := slotPart(t, base, norm)
					m := &part.Material
					m.ClearcoatNormalTexture, m.LobeUVs = tex("coat", color.NRGBA{90, 170, 210, 255}), &scenemodel.MaterialLobeUVs{ClearcoatNormal: coat}
					if norm == flat {
						m.NormalTexture, m.SlotUVs.Normal = nil, render3d.TextureUV{}
					}
					part.Mesh.Positions[1].X, part.Mesh.Positions[2].X = math.Sqrt2, math.Sqrt2
					set := part.Mesh.UVs
					if Resolve(m, tangentMap(m)).UVSet == 1 {
						set = part.Mesh.UV2s
					}
					part.Mesh.Tangents = withTangents(t, part.Mesh, set)
					b := built(part)
					left := ToFirst(b, nil)
					p := &b.Drawables[0].Parts[0]
					for _, s := range []Map{BaseColor, Normal, ClearcoatNormal} {
						if slices.Contains(left, Left{"object0", "skin", s}) {
							if s.used(&p.Material) {
								t.Errorf("the %s map is named as left out and kept", s)
							}
							continue
						}
						if !s.used(m) {
							continue
						}
						if got, want := Of(&p.Mesh, &p.Material, s), Of(&part.Mesh, m, s); !slices.EqualFunc(got, want, near2) {
							t.Errorf("the %s map is read at %v, not %v", s, got, want)
						}
						at := bump
						if s == ClearcoatNormal {
							at = coatBump
						} else if s == BaseColor {
							continue
						}
						if d := at(t, &p.Mesh, &p.Material, 0).Dot(at(t, &part.Mesh, m, 0)); d < 0.9998 {
							t.Errorf("the direction of the %s map moved by %.2f degrees", s, math.Acos(float64(d))*180/math.Pi)
						}
					}
				})
			}
		}
	}
}
