package scenesurface

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// drum is a closed cylinder of the radius r that stands h high.
func drum(r, h float64, n int) render3d.Mesh {
	at := func(i int, y float64) math3d.Vec3 {
		a := 2 * math.Pi * float64(i%n) / float64(n)
		return math3d.Vec3{X: float32(r * math.Cos(a)), Y: float32(y), Z: float32(-r * math.Sin(a))}
	}
	var m render3d.Mesh
	for i := range n {
		a, b, c, d := at(i, 0), at(i+1, 0), at(i+1, h), at(i, h)
		m.Positions = append(m.Positions, a, b, c, a, c, d, math3d.Vec3{}, b, a, math3d.Vec3{Y: float32(h)}, d, c)
	}
	return m
}

// lain lays mesh, turned by turn, on a tile of s and returns its corners with it.
func lain(mesh render3d.Mesh, turn math3d.Quat, s Surface, g Grain, repeat float64) ([]vec, laid) {
	pos, tri, n := corners(mesh, math3d.TRS(math3d.Vec3{X: 3, Y: 0.4}, turn, math3d.Vec3{X: 1, Y: 1, Z: 1}))
	return pos, lay(pos, tri, layOut(pos, tri, n, 1), s, g, repeat, nil)
}

// checkGrain fails where coordinate k of a face's UVs does not grow with the way along axis alone, or a face shows its tile mirrored. Faces that look along the axis are not looked at.
func checkGrain(t *testing.T, name string, pos []vec, l laid, k int, axis vec, repeat float64) {
	t.Helper()
	sides := 0
	for c := 0; c < len(pos); c += 3 {
		e1, e2 := sub(pos[c+1], pos[c]), sub(pos[c+2], pos[c])
		du1, dv1 := l.uv[c+1][0]-l.uv[c][0], l.uv[c+1][1]-l.uv[c][1]
		du2, dv2 := l.uv[c+2][0]-l.uv[c][0], l.uv[c+2][1]-l.uv[c][1]
		if du1*dv2-du2*dv1 >= 0 {
			t.Fatalf("%s: triangle %d is mirrored", name, c/3)
		}
		if n := unit(cross(e1, e2)); math.Abs(dot(n, axis)) > 0.5 {
			continue
		}
		sides++
		for i, e := range []vec{e1, e2} {
			if got, want := math.Abs([2][2]float64{{du1, dv1}, {du2, dv2}}[i][k]), math.Abs(dot(e, axis))/repeat; math.Abs(got-want) > 1e-6 {
				t.Fatalf("%s: triangle %d: an edge that rises %.3f repeats along the grain measures %.3f", name, c/3, want, got)
			}
		}
	}
	if sides == 0 {
		t.Fatalf("%s: no sides", name)
	}
}

func turned(axis math3d.Vec3, by float32) math3d.Quat { return math3d.QuatFromAxisAngle(axis, by) }

func TestCoursesLieLevel(t *testing.T) {
	up := vec{0, 1, 0}
	for _, s := range []Surface{Brick, Masonry} {
		for _, c := range []struct {
			name string
			mesh render3d.Mesh
			turn math3d.Quat
		}{
			{"a long wall", box(4, 2, 0.3), turned(math3d.Vec3{Y: 1}, 0)},
			{"a wall across", box(4, 2, 0.3), turned(math3d.Vec3{Y: 1}, math.Pi/2)},
			{"a wall askew", box(4, 2, 0.3), turned(math3d.Vec3{Y: 1}, 0.6)},
			{"a chimney", box(0.8, 5, 0.8), turned(math3d.Vec3{Y: 1}, 0.2)},
			{"a wall modelled lying down", box(4, 0.3, 2), turned(math3d.Vec3{X: 1}, math.Pi/2)},
			{"a tower", drum(1, 3, 48), turned(math3d.Vec3{Y: 1}, 0)},
			{"a low well", drum(1, 0.7, 24), turned(math3d.Vec3{Y: 1}, 0)},
		} {
			pos, l := lain(c.mesh, c.turn, s, "", 0.9)
			checkGrain(t, string(s)+" on "+c.name, pos, l, 1, up, 0.9)
		}
	}
}

// TestCoursesCloseRoundTower checks that a course meets itself after its way round: the faces that share an edge differ there by whole stones.
func TestCoursesCloseRoundTower(t *testing.T) {
	for name, mesh := range map[string]render3d.Mesh{"tower": drum(1, 3, 48), "pillar": box(0.95, 3, 0.95)} {
		pos, l := lain(mesh, turned(math3d.Vec3{Y: 1}, 0), Brick, "", 0.9)
		at := map[vec][]float64{}
		for c := 0; c < len(pos); c += 3 {
			if n := unit(cross(sub(pos[c+1], pos[c]), sub(pos[c+2], pos[c]))); math.Abs(n[1]) > 0.5 {
				continue
			}
			for k := range 3 {
				at[pos[c+k]] = append(at[pos[c+k]], l.uv[c+k][0]*courses[Brick][0])
			}
		}
		for p, us := range at {
			for _, u := range us {
				if d := u - us[0]; math.Abs(d-math.Round(d)) > 0.02 && name == "tower" || math.Abs(d) > 1e-6 && math.Abs(d-math.Round(d)) > 0.3 {
					t.Errorf("%s: at %v the courses are %.3f stones apart", name, p, d)
				}
			}
		}
	}
}

func TestBarkFollowsTrunk(t *testing.T) {
	still, lying := turned(math3d.Vec3{Y: 1}, 0), turned(math3d.Vec3{Z: 1}, math.Pi/2)
	for _, c := range []struct {
		name string
		mesh render3d.Mesh
		turn math3d.Quat
		axis vec
	}{
		{"a stump", drum(0.4, 0.5, 24), still, vec{0, 1, 0}},
		{"a trunk", drum(0.3, 4, 24), still, vec{0, 1, 0}},
		{"a log", drum(0.2, 1.5, 24), lying, vec{1, 0, 0}},
		{"a slice of a log", drum(0.4, 0.5, 24), lying, vec{1, 0, 0}},
	} {
		pos, l := lain(c.mesh, c.turn, Bark, "", 0.5)
		checkGrain(t, c.name, pos, l, 1, c.axis, 0.5)
	}
}

// TestBarkOnCrookedTrunk checks that bark is as long as the trunk it runs up, though no two corners of a ring lie at one height or equally far out.
func TestBarkOnCrookedTrunk(t *testing.T) {
	const n, rings = 24, 5
	at := func(i, k int) math3d.Vec3 {
		a := 2 * math.Pi * float64(i%n) / n
		r := 0.28 + 0.02*math.Cos(3*a)
		y := 0.5 * float64(k) / (rings - 1)
		if k == rings {
			// A bevel round the top.
			r, y = r-0.012, 0.512
		}
		return math3d.Vec3{X: float32(r*math.Cos(a) + 0.02*y), Y: float32(y + 0.03*y*math.Cos(a+1)), Z: float32(-r * math.Sin(a))}
	}
	var m render3d.Mesh
	for i := range n {
		for k := range rings {
			a, b, c, d := at(i, k), at(i+1, k), at(i+1, k+1), at(i, k+1)
			m.Positions = append(m.Positions, a, b, c, a, c, d)
		}
		m.Positions = append(m.Positions, math3d.Vec3{}, at(i+1, 0), at(i, 0), math3d.Vec3{Y: 0.512}, at(i, rings), at(i+1, rings))
	}
	pos, l := lain(m, turned(math3d.Vec3{Y: 1}, 0), Bark, "", 0.5)
	up := vec{0, 1, 0}
	looked := 0
	for c := 0; c < len(pos); c += 3 {
		if n := unit(cross(sub(pos[c+1], pos[c]), sub(pos[c+2], pos[c]))); math.Abs(dot(n, up)) > 0.2 {
			continue
		}
		for k := range 3 {
			a, b := c+k, c+(k+1)%3
			rise := math.Abs(pos[a][1]-pos[b][1]) / 0.5
			if rise < 0.1 {
				continue
			}
			looked++
			if got := math.Abs(l.uv[a][1] - l.uv[b][1]); math.Abs(got-rise) > 0.2*rise {
				t.Fatalf("an edge that rises %.3f repeats measures %.3f", rise, got)
			}
		}
	}
	if looked == 0 {
		t.Fatal("no sides")
	}
}

// TestHandmadeStump checks that bark is no shorter on a stump whose rings are a little out of true than on one turned on a lathe.
func TestHandmadeStump(t *testing.T) {
	const n, repeat = 24, 0.5
	rings := [][2]float64{{0.33, 0}, {0.28, 0.1}, {0.27, 0.3}, {0.26, 0.5}}
	at := func(i, j int) math3d.Vec3 {
		a := 2 * math.Pi * float64(i%n) / n
		r, y := rings[j][0]+0.004*math.Sin(float64(i%n*7+j*3)), rings[j][1]+0.004*math.Sin(float64(i%n*5+j*11))
		return math3d.Vec3{X: float32(r * math.Cos(a)), Y: float32(y), Z: float32(-r * math.Sin(a))}
	}
	var m render3d.Mesh
	for j := range len(rings) - 1 {
		for i := range n {
			a, b, c, d := at(i, j), at(i+1, j), at(i+1, j+1), at(i, j+1)
			m.Positions = append(m.Positions, a, b, c, a, c, d)
		}
	}
	_, l := lain(m, math3d.QuatIdentity(), Bark, "", repeat)
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, uv := range l.uv {
		lo, hi = min(lo, uv[1]), max(hi, uv[1])
	}
	if got := (hi - lo) * repeat; got < 0.5 || got > 0.58 {
		t.Errorf("the bark of a stump half a metre high is %.2f m long", got)
	}
}

func TestTurnedGrain(t *testing.T) {
	still := turned(math3d.Vec3{Y: 1}, 0)
	board := box(2, 0.4, 0.05)
	for _, c := range []struct {
		name string
		s    Surface
		g    Grain
		k    int
		axis vec
	}{
		{"boards along", planks, Along, 1, vec{1, 0, 0}},
		{"boards across", planks, Across, 0, vec{1, 0, 0}},
		{"boards up", planks, Upright, 1, vec{0, 1, 0}},
		{"boards level", planks, Level, 0, vec{0, 1, 0}},
		{"courses up", Brick, Upright, 0, vec{0, 1, 0}},
		{"courses along", Brick, Along, 0, vec{1, 0, 0}},
	} {
		pos, l := lain(board, still, c.s, c.g, 0.5)
		checkGrain(t, c.name, pos, l, c.k, c.axis, 0.5)
	}
}

// TestBricksAndWalls checks that a wall gets courses and that each brick of a pile stays one brick, though both are of one material.
func TestBricksAndWalls(t *testing.T) {
	for _, wear := range []float64{0, 0.3} {
		b := model([]string{"brick"}, join(box(3, 2, 0.3), moved(box(0.22, 0.07, 0.1), 3)))
		res := dress(t, b, Options{Strength: 1, Wear: wear})
		var got []Surface
		for _, s := range res.Slots {
			got = append(got, s.Surface)
		}
		slices.Sort(got)
		if !slices.Equal(got, []Surface{Brick, Stone}) {
			t.Errorf("wear %g: surfaces %v, want brick and stone", wear, got)
		}
		if wear > 0 {
			continue
		}
		parts := b.Drawables[0].Parts
		if len(parts) != 2 || parts[1].Material.Name != "brick_courses" || parts[0].MaterialID == parts[1].MaterialID {
			t.Errorf("the wall is not a part of its own: %d parts", len(parts))
		}
	}
	b := model([]string{"brick"}, box(3, 2, 0.3))
	if _, err := Dress(t.Context(), b, Options{Strength: 1, Turns: []Turn{{"brick", "sideways"}}}, nameOf); err == nil {
		t.Error("an unknown direction is accepted")
	}
}

func nameOf(p *scenemodel.Part) string { return p.Material.Name }

func join(a, b render3d.Mesh) render3d.Mesh {
	return render3d.Mesh{Positions: slices.Concat(a.Positions, b.Positions)}
}

func moved(m render3d.Mesh, x float32) render3d.Mesh {
	for i := range m.Positions {
		m.Positions[i].X += x
	}
	return m
}

// TestTilesDraw checks that every surface's texture file can be drawn, and that brick keeps its colour and grey mortar whatever that is.
func TestTilesDraw(t *testing.T) {
	files, err := surfaceFS.ReadDir("surfaces")
	if err != nil {
		t.Fatal(err)
	}
	red := &math3d.Vec4{X: 0.25, Y: 0.07, Z: 0.04, W: 1}
	for _, f := range files {
		s := Surface(strings.TrimSuffix(f.Name(), ".texture.yaml"))
		d, err := drawTile(t.Context(), keyOf(s, red), Options{Size: 64, Strength: 1})
		if err != nil {
			t.Errorf("%s: %v", s, err)
			continue
		}
		if s == Brick && (d.mean[0] < 0.18 || d.mean[0] > 0.32 || d.mean[0] < 1.8*d.mean[1]) {
			t.Errorf("red brick averages %.3f", d.mean)
		}
	}
}
