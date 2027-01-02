package scenesurface

import (
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestNamedMaterials checks that what people call the materials of a house, a ground and clothes gives the surface of that name and not a guess from the colour.
func TestNamedMaterials(t *testing.T) {
	for names, want := range map[string]Surface{
		"roof_tiles terracotta_roof roof_tile clay_roof_tiles pantiles red_roof roofing": Roof,
		"slates slate_roof roof_slates asphalt_shingles stone_roof":                      Slate,
		"shingle cedar_shingles wood_shakes wooden_roof shingle_roof":                    Shingle,
		"thatch thatched_roof straw_roof":                                                Thatch,
		"tile floor_tiles wall_tile tiles_glazed glazed_tiles":                           Tiles,
		"stucco render adobe plaster lime_render gypsum":                                 Plaster,
		"concrete mortar cement asphalt":                                                 Concrete,
		"terracotta clay flowerpot":                                                      Terracotta,
		"marble marble_top travertine":                                                   Marble,
		"stone slate granite rocks":                                                      Stone,
		"brick red_brick":                                                                Brick,
		"oak pine":                                                                       Wood,
		"linen silk satin burlap wool cotton canvas":                                     Cloth,
		"tweed denim blue_jeans":                                                         Twill,
		"wool_knit knitted_scarf sweater":                                                Knit,
		"rope":                                                                           Rope,
		"wicker rattan":                                                                  Wicker,
		"sand desert_sand":                                                               Sand,
		"grass lawn":                                                                     Grass,
		"straw hay":                                                                      Straw,
		"plastic tin_roof metal_roof":                                                    Paint,
	} {
		for name := range strings.FieldsSeq(names) {
			m := &scenemodel.Material{Name: name, Roughness: 0.8, BaseColor: math3d.Vec4{X: 0.45, Y: 0.1, Z: 0.05, W: 1}}
			if got := Classify(m); got != want {
				t.Errorf("%s is %s, want %s", name, got, want)
			}
		}
	}
	for _, c := range []struct {
		colour math3d.Vec4
		rough  float32
		want   Surface
	}{
		{math3d.Vec4{X: 0.45, Y: 0.1, Z: 0.05, W: 1}, 0.8, Roof},
		{math3d.Vec4{X: 0.1, Y: 0.1, Z: 0.12, W: 1}, 0.8, Slate},
		{math3d.Vec4{X: 0.45, Y: 0.1, Z: 0.05, W: 1}, 0.3, Paint},
	} {
		if got := Classify(&scenemodel.Material{Name: "roof", Roughness: c.rough, BaseColor: c.colour}); got != c.want {
			t.Errorf("a roof of the colour %v and the roughness %g is %s, want %s", c.colour, c.rough, got, c.want)
		}
	}
}

// ridge is a gabled roof l long and w wide whose ridge is h above its eaves.
func ridge(l, w, h float32) render3d.Mesh {
	a := [6]math3d.Vec3{{X: -l / 2, Z: w / 2}, {X: l / 2, Z: w / 2}, {X: l / 2, Y: h}, {X: -l / 2, Y: h}, {X: -l / 2, Z: -w / 2}, {X: l / 2, Z: -w / 2}}
	var m render3d.Mesh
	for _, i := range []int{0, 1, 2, 0, 2, 3, 5, 4, 3, 5, 3, 2, 4, 0, 3, 1, 5, 2, 0, 4, 5, 0, 5, 1} {
		m.Positions = append(m.Positions, a[i])
	}
	return m
}

// TestRoofCoversItsSlopes checks that the courses of a roof run level down its slopes at their true length, and that its gables, its underside and a flat slab show none.
func TestRoofCoversItsSlopes(t *testing.T) {
	const repeat = 2
	still := turned(math3d.Vec3{Y: 1}, 0)
	for _, s := range []Surface{Roof, Slate, Shingle, Thatch} {
		pos, l := lain(ridge(6, 4, 2), still, s, "", repeat)
		slopes := 0
		for c := 0; c < len(pos); c += 3 {
			n := unit(cross(sub(pos[c+1], pos[c]), sub(pos[c+2], pos[c])))
			for k := 1; k < 3; k++ {
				e := sub(pos[c+k], pos[c])
				du, dv := l.uv[c+k][0]-l.uv[c][0], l.uv[c+k][1]-l.uv[c][1]
				if n[1] < 0.1 {
					if math.Hypot(du, dv) > 0.01 {
						t.Errorf("%s: a face that looks along %.2f moves %.3f of a repeat on its tile, want none", s, n, math.Hypot(du, dv))
					}
					continue
				}
				slopes++
				if want := -e[1] / math.Sqrt(0.5) / repeat; math.Abs(dv-want) > 1e-5 || math.Abs(math.Abs(du)-math.Abs(e[0])/repeat) > 0.15*math.Abs(e[0])/repeat+1e-5 {
					t.Errorf("%s: an edge %.2f of a slope is (%.3f, %.3f) on the tile, want %.3f down it", s, e, du, dv, want)
				}
			}
		}
		if slopes == 0 {
			t.Errorf("%s: no slopes", s)
		}
		pos, l = lain(box(4, 0.2, 3), still, s, "", repeat)
		for c := range pos {
			if d := math.Hypot(l.uv[c][0]-l.uv[c-c%3][0], l.uv[c][1]-l.uv[c-c%3][1]); d > 0.01 {
				t.Fatalf("%s: a flat slab moves %.3f of a repeat on its tile, want none", s, d)
			}
		}
	}
}

// lathe turns the outline of radii and heights, from the foot up, into n faces round the Y axis.
func lathe(n int, outline ...[2]float64) render3d.Mesh {
	at := func(i int, o [2]float64) math3d.Vec3 {
		a := 2 * math.Pi * float64(i%n) / float64(n)
		return math3d.Vec3{X: float32(o[0] * math.Cos(a)), Y: float32(o[1]), Z: float32(-o[0] * math.Sin(a))}
	}
	var m render3d.Mesh
	for k := range len(outline) - 1 {
		lo, hi := outline[k], outline[k+1]
		for i := range n {
			if lo[0] > 0 {
				m.Positions = append(m.Positions, at(i, lo), at(i+1, lo), at(i+1, hi))
			}
			if hi[0] > 0 {
				m.Positions = append(m.Positions, at(i, lo), at(i+1, hi), at(i, hi))
			}
		}
	}
	return m
}

// TestRoundCourses checks that the courses of a turret's roof and of a dome meet from face to face, that their tiles do so too up to the tip and that none leans there.
func TestRoundCourses(t *testing.T) {
	const n, repeat = 48, 2.0
	var dome [][2]float64
	for i := range 17 {
		a := math.Pi / 2 * float64(i) / 16
		dome = append(dome, [2]float64{1.5 * math.Cos(a), 1.5 * math.Sin(a)})
	}
	dome[16][0] = 0
	type uv = [2]float64
	for name, outline := range map[string][][2]float64{"a cone": {{0, 0}, {1.5, 0}, {0, 2}}, "a dome": append([][2]float64{{0, 0}}, dome...)} {
		for _, s := range []Surface{Slate, Roof, Brick} {
			pos, l := lain(lathe(n, outline...), turned(math3d.Vec3{Y: 1}, 0), s, "", repeat)
			first := map[vec]uv{}
			tile := 1 / courses[s][0]
			sides := 0
			for c := 0; c < len(pos); c += 3 {
				if up := unit(cross(sub(pos[c+1], pos[c]), sub(pos[c+2], pos[c])))[1]; up < 0 || up > 0.98 {
					continue
				}
				sides++
				for k := c; k < c+3; k++ {
					f, ok := first[pos[k]]
					if !ok {
						first[pos[k]] = l.uv[k]
						continue
					}
					if d := math.Abs(f[1] - l.uv[k][1]); d > 1e-4 {
						t.Errorf("%s of %s: at %.2f a course steps by %.4f of a repeat", name, s, pos[k], d)
					}
					tip := math.Hypot(pos[k][0]-3, pos[k][2]) < 1e-4
					if d := (f[0] - l.uv[k][0]) / tile; !tip && math.Abs(d-math.Round(d)) > 1e-4 {
						t.Errorf("%s of %s: at %.2f a tile steps by %.3f of its width", name, s, pos[k], d)
					}
				}
				if name == "a cone" {
					if mid := (l.uv[c][0] + l.uv[c+1][0]) / 2; math.Abs(l.uv[c+2][0]-mid) > 0.75*tile {
						t.Errorf("%s: face %d leans by %.2f of a tile at the tip", s, c/3, (l.uv[c+2][0]-mid)/tile)
					}
				}
			}
			if sides == 0 {
				t.Errorf("%s of %s: no sides", name, s)
			}
		}
	}
}

// TestWallTopIsNoTower checks that the flat top of a wall, a plinth or a square pillar keeps the scale of its stones all over.
func TestWallTopIsNoTower(t *testing.T) {
	const repeat = 0.9
	for _, plan := range [][2]float32{{4, 0.6}, {1.5, 1.2}, {1, 1}} {
		pos, l := lain(box(plan[0], 0.8, plan[1]), turned(math3d.Vec3{Y: 1}, 0.3), Masonry, "", repeat)
		for c := 0; c < len(pos); c += 3 {
			if n := unit(cross(sub(pos[c+1], pos[c]), sub(pos[c+2], pos[c]))); math.Abs(n[1]) < 0.9 {
				continue
			}
			for k := 1; k < 3; k++ {
				e := length(sub(pos[c+k], pos[c])) / repeat
				if d := math.Hypot(l.uv[c+k][0]-l.uv[c][0], l.uv[c+k][1]-l.uv[c][1]); d < 0.7*e || d > 1.43*e {
					t.Errorf("a top %g by %g: an edge %.2f repeats long measures %.2f", plan[0], plan[1], e, d)
				}
			}
		}
	}
}

// TestLidsHaveFiniteUVs checks walls of bricks whose tops have no corner but on their rim: a house as large as it is round and a tower with a flat lid.
func TestLidsHaveFiniteUVs(t *testing.T) {
	tower := lathe(24, [2]float64{1, 0}, [2]float64{1, 3})
	rim := func(i int) math3d.Vec3 {
		a := 2 * math.Pi * float64(i%24) / 24
		return math3d.Vec3{X: float32(math.Cos(a)), Y: 3, Z: float32(-math.Sin(a))}
	}
	for i := 1; i < 23; i++ {
		tower.Positions = append(tower.Positions, rim(0), rim(i), rim(i+1))
	}
	for name, mesh := range map[string]render3d.Mesh{"house": box(6, 2.8, 4.4), "tower": tower} {
		b := model([]string{"brick"}, mesh)
		dress(t, b, Options{Strength: 1})
		for _, uv := range b.Drawables[0].Parts[0].Mesh.UVs {
			if x, y := float64(uv.X), float64(uv.Y); math.IsNaN(x+y) || math.IsInf(x+y, 0) {
				t.Errorf("%s: a corner lies at %v on its tile", name, uv)
				break
			}
		}
	}
}

// TestBorrowedTiles checks that the tiles drawn by the generators of gen tex are the same each time and bright enough to keep the colour they multiply.
func TestBorrowedTiles(t *testing.T) {
	for s, b := range lent {
		one, _, _, err := b.draw(64, 3)
		if err != nil {
			t.Errorf("%s: %v", s, err)
			continue
		}
		two, _, _, _ := b.draw(64, 3)
		if string(one.Pix) != string(two.Pix) {
			t.Errorf("%s: two drawings differ", s)
		}
		if m := meanColour(one.Pix); m[1] < 0.3 {
			t.Errorf("%s: the tile averages %.2f, want 0.3 or more", s, m)
		}
	}
}
