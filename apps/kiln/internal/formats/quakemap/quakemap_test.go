package quakemap

import (
	"bytes"
	"errors"
	"math"
	"strings"
	"testing"
)

// valveCube is the 128x128x32 brush TrenchBroom draws by default, as it writes it in the Valve 220 format.
const valveCube = `// Game: Quake
// Format: Valve
// entity 0
{
"classname" "worldspawn"
"mapversion" "220"
"wad" "gfx/base.wad"
// brush 0
{
( -64 -64 -16 ) ( -64 -63 -16 ) ( -64 -64 -15 ) __TB_empty [ 0 -1 0 -0 ] [ 0 0 -1 -0 ] -0 1 1
( -64 -64 -16 ) ( -64 -64 -15 ) ( -63 -64 -16 ) __TB_empty [ 1 0 0 -0 ] [ 0 0 -1 -0 ] -0 1 1
( -64 -64 -16 ) ( -63 -64 -16 ) ( -64 -63 -16 ) floor [ -1 0 0 -0 ] [ 0 -1 0 -0 ] -0 1 1
( 64 64 16 ) ( 64 65 16 ) ( 65 64 16 ) top [ 1 0 0 8 ] [ 0 -1 0 16 ] 0 0.5 0.25
( 64 64 16 ) ( 65 64 16 ) ( 64 64 17 ) __TB_empty [ -1 0 0 -0 ] [ 0 0 -1 -0 ] -0 1 1
( 64 64 16 ) ( 64 64 17 ) ( 64 65 16 ) __TB_empty [ 0 1 0 -0 ] [ 0 0 -1 -0 ] -0 1 1
}
}
// entity 1
{
"classname" "info_player_start"
"origin" "0 0 40"
"angle" "90"
}
`

// classicCube is the same brush in the classic Quake format, with Quake 2's surface flags on one face.
const classicCube = `{
"classname" "worldspawn"
{
( -64 -64 -16 ) ( -64 -63 -16 ) ( -64 -64 -15 ) wall 0 0 0 1 1
( -64 -64 -16 ) ( -64 -64 -15 ) ( -63 -64 -16 ) wall 0 0 0 1 1
( -64 -64 -16 ) ( -63 -64 -16 ) ( -64 -63 -16 ) wall 0 0 0 1 1
( 64 64 16 ) ( 64 65 16 ) ( 65 64 16 ) "sky top" 4 8 90 2 2 0 4 0
( 64 64 16 ) ( 65 64 16 ) ( 64 64 17 ) wall 0 0 0 1 1
( 64 64 16 ) ( 64 64 17 ) ( 64 65 16 ) wall 0 0 0 1 1
}
}
`

func TestParseBothFormats(t *testing.T) {
	for _, tc := range []struct {
		name, src, format string
	}{{"valve", valveCube, "valve220"}, {"classic", classicCube, "standard"}} {
		m, err := Parse([]byte(tc.src))
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got := m.Format(); got != tc.format {
			t.Fatalf("%s: format %q, want %q", tc.name, got, tc.format)
		}
		if len(m.Entities) == 0 || m.Entities[0].Classname() != "worldspawn" || len(m.Entities[0].Brushes) != 1 || len(m.Entities[0].Brushes[0].Faces) != 6 {
			t.Fatalf("%s: parsed %+v", tc.name, m.Entities)
		}
	}
	m, _ := Parse([]byte(classicCube))
	f := m.Entities[0].Brushes[0].Faces[3]
	if f.Texture != "sky top" || f.Rotation != 90 || f.Offset != [2]float64{4, 8} || f.Scale != [2]float64{2, 2} || strings.Join(f.Extra, " ") != "0 4 0" || f.Line != 7 {
		t.Fatalf("classic face %+v", f)
	}
	m, _ = Parse([]byte(valveCube))
	f = m.Entities[0].Brushes[0].Faces[3]
	if !f.Valve || f.UAxis != (Vec3{1, 0, 0}) || f.VAxis != (Vec3{0, -1, 0}) || f.Offset != [2]float64{8, 16} || f.Scale != [2]float64{0.5, 0.25} {
		t.Fatalf("valve face %+v", f)
	}
	if v, _ := m.Entities[1].Get("angle"); v != "90" {
		t.Fatalf("angle %q", v)
	}
}

// TestCubePolygons checks that the cube's planes close six quads, each counterclockwise around its outward normal, spanning 128x128x32 units.
func TestCubePolygons(t *testing.T) {
	m, err := Parse([]byte(valveCube))
	if err != nil {
		t.Fatal(err)
	}
	polys, err := m.Entities[0].Brushes[0].Polygons()
	if err != nil {
		t.Fatal(err)
	}
	want := []Vec3{{-1, 0, 0}, {0, -1, 0}, {0, 0, -1}, {0, 0, 1}, {0, 1, 0}, {1, 0, 0}}
	if len(polys) != 6 {
		t.Fatalf("%d polygons, want 6", len(polys))
	}
	lo, hi := Vec3{math.Inf(1), math.Inf(1), math.Inf(1)}, Vec3{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for i, p := range polys {
		if len(p.Points) != 4 {
			t.Fatalf("face %d has %d corners", i, len(p.Points))
		}
		if p.Plane.Normal.Sub(want[i]).Len() > 1e-12 {
			t.Fatalf("face %d normal %v, want %v", i, p.Plane.Normal, want[i])
		}
		w := p.Points[1].Sub(p.Points[0]).Cross(p.Points[2].Sub(p.Points[0]))
		if w.Dot(p.Plane.Normal) <= 0 {
			t.Fatalf("face %d winds clockwise seen from outside", i)
		}
		for _, v := range p.Points {
			for k := range 3 {
				lo[k], hi[k] = math.Min(lo[k], v[k]), math.Max(hi[k], v[k])
			}
		}
	}
	if lo.Sub(Vec3{-64, -64, -16}).Len() > 1e-9 || hi.Sub(Vec3{64, 64, 16}).Len() > 1e-9 {
		t.Fatalf("bounds %v..%v", lo, hi)
	}
}

// TestTexelsMatchTrenchBroom checks a Valve 220 face and a rotated classic face against TrenchBroom's projection: s = p·U/scaleU + offsetU, and Quake's baseaxis table turned by the rotation.
func TestTexelsMatchTrenchBroom(t *testing.T) {
	m, _ := Parse([]byte(valveCube))
	f := m.Entities[0].Brushes[0].Faces[3]
	// (32 / 0.5 + 8, 16 / 0.25 + 16)
	if s, tt := f.Texel(Vec3{32, -16, 16}); s != 72 || tt != 80 {
		t.Fatalf("valve texel (%v, %v), want (72, 80)", s, tt)
	}
	m, _ = Parse([]byte(classicCube))
	f = m.Entities[0].Brushes[0].Faces[3]
	// A floor's axes are S = +X and T = -Y; turned 90 degrees they become S = +Y and T = +X, then halved and shifted by (4, 8).
	if s, tt := f.Texel(Vec3{10, 20, 16}); math.Abs(s-14) > 1e-12 || math.Abs(tt-13) > 1e-12 {
		t.Fatalf("classic texel (%v, %v), want (14, 13)", s, tt)
	}
	// A wall facing -X projects S along +Y and T down.
	f = m.Entities[0].Brushes[0].Faces[0]
	if s, tt := f.Texel(Vec3{-64, 5, 7}); s != 5 || tt != -7 {
		t.Fatalf("wall texel (%v, %v), want (5, -7)", s, tt)
	}
}

func TestMalformedErrorsNameTheLine(t *testing.T) {
	for _, tc := range []struct {
		src  string
		line int
		msg  string
	}{
		{"{\n\"classname\" \"worldspawn\"\n{\n( 0 0 0 ) ( 1 0 0 ) ( 2 0 0 ) tex 0 0 0 1 1\n}\n}\n", 4, "collinear"},
		{"{\n\"classname\" \"worldspawn\"\n{\n( 0 0 0 ) ( 1 0 x ) ( 0 1 0 ) tex 0 0 0 1 1\n}\n}\n", 4, "point coordinate"},
		{"{\n\"classname\" \"worldspawn\"\n{\n( 0 0 0 ) ( 0 1 0 ) ( 1 0 0 ) tex [ 1 0 0 0 ] 0 0 1 1\n}\n}\n", 4, "V texture axis"},
		{"{\n\"classname\" \"worldspawn\n}\n", 2, "unterminated"},
		{"{\n\"classname\" \"worldspawn\"\n{\n( 0 0 0 ) ( 0 1 0 ) ( 1 0 0 ) tex 0 0 0 1 1\n", 3, "brush is not closed"},
		{"\"classname\"\n", 1, "opening an entity"},
	} {
		_, err := Parse([]byte(tc.src))
		var se *SyntaxError
		if !errors.As(err, &se) || se.Line != tc.line || !strings.Contains(se.Msg, tc.msg) {
			t.Errorf("Parse(%q) = %v, want line %d mentioning %q", tc.src, err, tc.line, tc.msg)
		}
	}
}

func TestOpenBrush(t *testing.T) {
	// Five faces of the cube leave it open at the top.
	src := strings.Replace(valveCube, "( 64 64 16 ) ( 64 65 16 ) ( 65 64 16 ) top [ 1 0 0 8 ] [ 0 -1 0 16 ] 0 0.5 0.25\n", "", 1)
	m, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Entities[0].Brushes[0].Polygons(); !errors.Is(err, ErrOpenBrush) {
		t.Fatalf("open brush: %v", err)
	}
}

func TestSkipsPatches(t *testing.T) {
	src := "{\n\"classname\" \"worldspawn\"\n{\npatchDef2\n{\nshader\n( 3 3 0 0 0 )\n(\n( ( 0 0 0 0 0 ) )\n)\n}\n}\n}\n"
	m, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Skipped) != 1 || m.Skipped[0].Kind != "patchDef2" || m.Skipped[0].Line != 4 {
		t.Fatalf("skipped %+v", m.Skipped)
	}
}

// TestWriteRoundTrip writes both formats as Valve 220 and checks the planes and the texels every face gives its corners survive, byte for byte the same each time.
func TestWriteRoundTrip(t *testing.T) {
	for _, src := range []string{valveCube, classicCube} {
		m, err := Parse([]byte(src))
		if err != nil {
			t.Fatal(err)
		}
		out := Write(m)
		if !bytes.Equal(out, Write(m)) {
			t.Fatal("Write is not deterministic")
		}
		back, err := Parse(out)
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		if back.Format() != "valve220" {
			t.Fatalf("written format %q", back.Format())
		}
		if v, _ := back.Entities[0].Get("mapversion"); v != "220" {
			t.Fatalf("mapversion %q", v)
		}
		a, b := m.Entities[0].Brushes[0], back.Entities[0].Brushes[0]
		pa, _ := a.Polygons()
		for i, p := range pa {
			fa, fb := a.Faces[p.Face], b.Faces[p.Face]
			qa, _ := fa.Plane()
			qb, _ := fb.Plane()
			if qa.Normal.Sub(qb.Normal).Len() > 1e-9 || math.Abs(qa.Dist-qb.Dist) > 1e-6 {
				t.Fatalf("face %d plane %v became %v", i, qa, qb)
			}
			if fa.Texture != fb.Texture {
				t.Fatalf("face %d texture %q became %q", i, fa.Texture, fb.Texture)
			}
			for _, v := range p.Points {
				s1, t1 := fa.Texel(v)
				s2, t2 := fb.Texel(v)
				if math.Abs(s1-s2) > 1e-4 || math.Abs(t1-t2) > 1e-4 {
					t.Fatalf("face %d texel at %v (%v, %v) became (%v, %v)", i, v, s1, t1, s2, t2)
				}
			}
		}
	}
}

// TestFitBrush fits a brush back to the cube's triangles, with their texels, and to a non-convex L.
func TestFitBrush(t *testing.T) {
	m, _ := Parse([]byte(valveCube))
	src := m.Entities[0].Brushes[0]
	polys, _ := src.Polygons()
	var tris []Tri
	for _, p := range polys {
		f := src.Faces[p.Face]
		for k := 1; k+1 < len(p.Points); k++ {
			tr := Tri{P: [3]Vec3{p.Points[0], p.Points[k], p.Points[k+1]}, HasUV: true, Texture: f.Texture}
			for c, v := range tr.P {
				s, tt := f.Texel(v)
				tr.Texel[c] = [2]float64{s, tt}
			}
			tris = append(tris, tr)
		}
	}
	b, err := FitBrush(tris)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Faces) != 6 {
		t.Fatalf("%d faces", len(b.Faces))
	}
	for _, f := range b.Faces {
		q, _ := f.Plane()
		var orig *Face
		for i := range src.Faces {
			if p, _ := src.Faces[i].Plane(); p.Normal.Sub(q.Normal).Len() < 1e-9 && math.Abs(p.Dist-q.Dist) < 1e-9 {
				orig = &src.Faces[i]
			}
		}
		if orig == nil {
			t.Fatalf("fitted plane %v is not the cube's", q)
		}
		for _, p := range f.Points {
			if p != (Vec3{math.Round(p[0]), math.Round(p[1]), math.Round(p[2])}) {
				t.Fatalf("plane point %v not snapped", p)
			}
		}
		for _, v := range []Vec3{f.Points[0], f.Points[1], f.Points[2]} {
			s1, t1 := orig.Texel(v)
			s2, t2 := f.Texel(v)
			if math.Abs(s1-s2) > 1e-3 || math.Abs(t1-t2) > 1e-3 || orig.Texture != f.Texture {
				t.Fatalf("texel at %v (%v, %v) %s, fitted (%v, %v) %s", v, s1, t1, orig.Texture, s2, t2, f.Texture)
			}
		}
	}
	// An L of two boxes sharing a face is not convex.
	l := append(boxTris(Vec3{0, 0, 0}, Vec3{2, 1, 1}), boxTris(Vec3{0, 1, 0}, Vec3{1, 2, 1})...)
	if _, err := FitBrush(l); !errors.Is(err, ErrNotConvex) {
		t.Fatalf("L: %v", err)
	}
	if got := Components(l, 1e-3); len(got) != 1 {
		t.Fatalf("the L's boxes share corners, got %d components", len(got))
	}
	apart := append(boxTris(Vec3{0, 0, 0}, Vec3{1, 1, 1}), boxTris(Vec3{3, 0, 0}, Vec3{4, 1, 1})...)
	if got := Components(apart, 1e-3); len(got) != 2 || len(got[0]) != 12 {
		t.Fatalf("two boxes apart: %d components", len(got))
	}
}

// boxTris is the box lo..hi as 12 triangles wound counterclockwise seen from outside.
func boxTris(lo, hi Vec3) []Tri {
	c := func(x, y, z int) Vec3 {
		return Vec3{[]float64{lo[0], hi[0]}[x], []float64{lo[1], hi[1]}[y], []float64{lo[2], hi[2]}[z]}
	}
	quads := [][4]Vec3{
		{c(0, 0, 0), c(0, 0, 1), c(0, 1, 1), c(0, 1, 0)},
		{c(1, 0, 0), c(1, 1, 0), c(1, 1, 1), c(1, 0, 1)},
		{c(0, 0, 0), c(1, 0, 0), c(1, 0, 1), c(0, 0, 1)},
		{c(0, 1, 0), c(0, 1, 1), c(1, 1, 1), c(1, 1, 0)},
		{c(0, 0, 0), c(0, 1, 0), c(1, 1, 0), c(1, 0, 0)},
		{c(0, 0, 1), c(1, 0, 1), c(1, 1, 1), c(0, 1, 1)},
	}
	var out []Tri
	for _, q := range quads {
		out = append(out, Tri{P: [3]Vec3{q[0], q[1], q[2]}, Texture: "box"}, Tri{P: [3]Vec3{q[0], q[2], q[3]}, Texture: "box"})
	}
	return out
}

func TestPointKinds(t *testing.T) {
	for cls, want := range map[string]string{
		"info_player_start": KindSpawn, "info_player_deathmatch": KindRespawn, "item_flag_team1": KindObjective,
		"weapon_rocketlauncher": KindPickup, "item_health": KindPickup, "light": KindLight, "light_fluoro": KindLight,
		"info_null": KindMarker, "monster_ogre": KindMarker,
	} {
		if got := PointKind(cls); got != want {
			t.Errorf("PointKind(%q) = %q, want %q", cls, got, want)
		}
	}
	e := Entity{Props: []KeyValue{{"classname", "light"}, {"origin", "0 0 0"}, {"light", "600"}, {"_color", "255 128 0"}}}
	l := e.LightOf(nil)
	if l.Kind != "point" || l.Intensity != 2 || l.Range != 600 || l.Color[0] != 1 || l.Color[2] != 0 || math.Abs(l.Color[1]-0.21586) > 1e-4 {
		t.Fatalf("light %+v", l)
	}
	e = Entity{Props: []KeyValue{{"classname", "light"}, {"origin", "0 0 64"}, {"target", "t1"}, {"angle", "40"}}}
	l = e.LightOf(func(n string) (Vec3, bool) { return Vec3{0, 0, 0}, n == "t1" })
	if l.Kind != "spot" || l.Direction != (Vec3{0, 0, -1}) || l.OuterCone != 20 {
		t.Fatalf("spot %+v", l)
	}
}
