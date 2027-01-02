package scenetemple

import (
	"context"
	"image"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepagoda"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sculptkeep"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// hollowSrc is a floor with a tile lying on it, each a surface of its own, in red with a green coat.
const hollowSrc = `version: 1
resolution: 48
aoRadius: 0.08
color: '#ff0000'
coats: [{color: '#00ff00', where: cavity, amount: 0.5}]
groups:
  - {name: tile, surface: separate}
primitives:
  - {shape: box, pos: [0, -0.1, 0], size: [1, 0.2, 1], round: 0.01}
  - {shape: box, pos: [0, 0.055, 0], size: [0.4, 0.1, 0.4], round: 0.01, group: tile}
`

// greenOnTop is the share of green in the colour map on the floor's top between the given distances from the tile, and the occlusion there.
func greenOnTop(t *testing.T, src string, from, to float64) (green, open float64) {
	t.Helper()
	f := compilePBRSculpt(t, src)
	sc, xf := prepSculptForBake(t, f, 256)
	if _, err := BakeSculptPBRCtx(context.Background(), sc, f, xf, scenesculpt.SculptPBRBakeOptions{Size: 256, BakeAO: true, BakeORM: true, ModulateBaseColor: true}); err != nil {
		t.Fatal(err)
	}
	// Fine enough to meet a strip of 2 cm on the largest triangle.
	const grid = 151
	n := 0.0
	for i := range sc.Built.Drawables[0].Parts {
		p := &sc.Built.Drawables[0].Parts[i]
		colour, orm := p.Material.BaseColorTexture.Image, p.Material.OcclusionTexture.Image
		at := func(img image.Image, u, v float64) (r, g float64) {
			b := img.Bounds()
			c, d, _, _ := img.At(min(b.Dx()-1, int(u*float64(b.Dx()))), min(b.Dy()-1, int(v*float64(b.Dy())))).RGBA()
			return float64(c) / 65535, float64(d) / 65535
		}
		m := &p.Mesh
		for k := 0; k+2 < len(m.Indices); k += 3 {
			a, b, c := m.Indices[k], m.Indices[k+1], m.Indices[k+2]
			for i := 1; i < grid; i++ {
				for j := 1; i+j < grid; j++ {
					w := [3]float32{float32(i) / grid, float32(j) / grid, float32(grid-i-j) / grid}
					x := w[0]*m.Positions[a].X + w[1]*m.Positions[b].X + w[2]*m.Positions[c].X
					y := w[0]*m.Positions[a].Y + w[1]*m.Positions[b].Y + w[2]*m.Positions[c].Y
					z := w[0]*m.Positions[a].Z + w[1]*m.Positions[b].Z + w[2]*m.Positions[c].Z
					d := float64(max(x, -x, z, -z)) - 0.2
					if y > 0.02 || y < -0.02 || d < from || d > to {
						continue
					}
					u := w[0]*m.UVs[a].X + w[1]*m.UVs[b].X + w[2]*m.UVs[c].X
					v := w[0]*m.UVs[a].Y + w[1]*m.UVs[b].Y + w[2]*m.UVs[c].Y
					r, g := at(colour, float64(u), float64(v))
					o, _ := at(orm, float64(u), float64(v))
					green, open, n = green+g/max(r+g, 1e-6), open+o, n+1
				}
			}
		}
	}
	if n == 0 {
		t.Fatal("no samples on the floor")
	}
	return green / n, open / n
}

// TestCoatSeesOtherSurfaces checks that a cavity coat settles where a shell lies on the main solid, that the occlusion is dark there too, and that reach says how wide the strip is.
func TestCoatSeesOtherSurfaces(t *testing.T) {
	foot, footOpen := greenOnTop(t, hollowSrc, 0.016, 0.03)
	away, awayOpen := greenOnTop(t, hollowSrc, 0.13, 0.25)
	if foot < 0.6 || away > 0.2 {
		t.Errorf("the coat covers %.2f of the floor at the foot of the tile and %.2f away from it", foot, away)
	}
	if footOpen > awayOpen-0.2 {
		t.Errorf("the floor is open by %.2f at the foot of the tile and by %.2f away from it", footOpen, awayOpen)
	}
	mid, _ := greenOnTop(t, hollowSrc, 0.04, 0.06)
	narrow, _ := greenOnTop(t, strings.Replace(hollowSrc, "amount: 0.5", "amount: 0.5, reach: 0.03", 1), 0.04, 0.06)
	wide, _ := greenOnTop(t, strings.Replace(hollowSrc, "amount: 0.5", "amount: 0.5, reach: 0.3", 1), 0.04, 0.06)
	if !(narrow < mid-0.1 && mid < wide-0.2) {
		t.Errorf("5 cm from the tile a coat with a reach of 3 cm covers %.2f, the usual 8 cm %.2f and 30 cm %.2f", narrow, mid, wide)
	}
}

// TestPatinaOnSculpt checks that a coat that grows by water starts where a shell lies on the main solid, and that one with from stains the floor with the run-off of the tile's material alone.
func TestPatinaOnSculpt(t *testing.T) {
	bronze := strings.NewReplacer("'#ff0000'", "'#8a5a2a'\nmetallic: 1", "{color: '#00ff00', where: cavity, amount: 0.5}", "{where: patina, amount: 0.4}").Replace(hollowSrc)
	foot, _ := greenOnTop(t, bronze, 0.005, 0.02)
	away, _ := greenOnTop(t, bronze, 0.13, 0.25)
	if foot < 0.5 || away > foot-0.08 {
		t.Errorf("the share of green is %.3f at the foot of the tile and %.3f away from it", foot, away)
	}
	stone := strings.NewReplacer("color: '#ff0000'\n", "", "coats: [{color: '#00ff00', where: cavity, amount: 0.5}]", `materials:
  - {name: stone, color: '#b0a090', coats: [{where: patina, from: old-bronze}]}
  - {name: old-bronze, color: '#8a5a2a', metallic: 1, coats: [{where: patina}]}`, "round: 0.01}", "round: 0.01, material: stone}", "group: tile}", "group: tile, material: old-bronze}").Replace(hollowSrc)
	foot, _ = greenOnTop(t, stone, 0.003, 0.012)
	away, _ = greenOnTop(t, stone, 0.2, 0.29)
	if foot < away+0.03 {
		t.Errorf("the stone's share of green is %.3f at the foot of the bronze and %.3f away from it", foot, away)
	}
}

// TestShaderSees checks that only the materials that hold a share of a texel say how far to look round from it, and a paint that names only a colour none.
func TestShaderSees(t *testing.T) {
	f := compilePBRSculpt(t, `version: 1
resolution: 32
materials:
  - {name: straw, color: '#c0a050', coats: [{color: '#604020', where: cavity, amount: 0.5, reach: 0.01}, {color: '#806040', where: edge, amount: 0.2, reach: 0.05}]}
  - {name: stone, color: '#808080', coats: [{color: '#304020', where: cavity, amount: 0.5, reach: 0.05}]}
  - {name: fur, color: '#604020'}
primitives:
  - {shape: sphere, pos: [-0.3, 0, 0], radius: 0.2, material: straw}
  - {shape: sphere, pos: [0, 0, 0], radius: 0.2, material: stone}
  - {shape: sphere, pos: [0.3, 0, 0], radius: 0.2, material: fur}
  - {shape: sphere, op: paint, pos: [0, 0, 0.2], radius: 0.05, color: '#ff0000'}
`)
	mesh := render3d.Mesh{Positions: []math3d.Vec3{{}, {X: 1}, {Y: 1}}, UVs: []math3d.Vec2{{}, {X: 1}, {Y: 1}}, Indices: []uint32{0, 1, 2}}
	sh := f.NewSurfaceShader([]render3d.Mesh{mesh}, math3d.Mat4Identity(), 64)
	if got := sh.Reaches(); !slices.Equal(got, []float64{0.01, 0.05}) {
		t.Fatalf("the coats look %v far", got)
	}
	for _, c := range []struct {
		ground []float64
		want   []bool
	}{
		{[]float64{0.5, 0, 0.5, 0}, []bool{true, true}},
		{[]float64{0, 0.1, 0.9, 0}, []bool{false, true}},
		{[]float64{0, 0, 1, 0}, []bool{false, false}},
		{[]float64{0, 0, 0, 1}, []bool{false, false}},
	} {
		need := []bool{true, true}
		if sh.Sees(c.ground, need); !slices.Equal(need, c.want) {
			t.Errorf("shares %v need the reaches %v, want %v", c.ground, need, c.want)
		}
	}
}

// shelf is a store in memory that keeps the last thing it was given, as the one of a build does, and counts what was found in it and what it was given.
type shelf struct {
	name         string
	data         []byte
	found, given int
}

func (s *shelf) Kept(name string) ([]byte, bool) {
	if s.data == nil || s.name != name {
		return nil, false
	}
	s.found++
	return s.data, true
}

func (s *shelf) Keep(name string, data []byte) {
	s.name, s.data = name, data
	s.given++
}

// reachSrc is hollowSrc with a coat that looks a distance of its own.
var reachSrc = strings.Replace(hollowSrc, "amount: 0.5}", "amount: 0.5}, {color: '#0000ff', where: cavity, amount: 0.4, reach: 0.05}", 1)

// TestKeptLooks checks that coats that take up the looks of an earlier bake settle where they do afresh, that an edit of colours and amounts looks nowhere again, and that one of another surface does.
func TestKeptLooks(t *testing.T) {
	bake := func(src string, texels, looks scenesculpt.SculptKept) []image.Image {
		f := compilePBRSculpt(t, src)
		doc, _ := sceneparams.ParseSculpt("test.sculpt.yaml", []byte(src))
		name, ok := sculptkeep.Shape(doc, f)
		if !ok {
			t.Fatal("the sculpt has no name to be kept under")
		}
		sc, xf := prepSculptForBake(t, f, 256)
		if _, err := BakeSculptPBRCtx(context.Background(), sc, f, xf, scenesculpt.SculptPBRBakeOptions{Size: 256, BakeAO: true, BakeORM: true, ModulateBaseColor: true, Kept: texels, Surfaces: name, Looks: looks}); err != nil {
			t.Fatal(err)
		}
		m := &sc.Built.Drawables[0].Parts[0].Material
		return []image.Image{m.BaseColorTexture.Image, m.OcclusionTexture.Image}
	}
	var texels, looks shelf
	for _, c := range []struct {
		name, from, to string
		// measured and looked say what is done again.
		measured, looked bool
	}{
		{"first", "", "", true, true},
		{"colour", "#00ff00", "#4060a0", false, false},
		{"amount", "amount: 0.5", "amount: 0.45", false, false},
		{"reach", "reach: 0.05", "reach: 0.04", false, true},
		{"the other surface", "pos: [0, 0.055, 0]", "pos: [0.05, 0.055, 0]", true, true},
		{"resolution", "resolution: 48", "resolution: 40", true, true},
	} {
		src := strings.Replace(reachSrc, c.from, c.to, 1)
		texels.found, texels.given, looks.found, looks.given = 0, 0, 0, 0
		got := bake(src, &texels, &looks)
		if (texels.found == 0) != c.measured || (texels.given > 0) != c.measured {
			t.Errorf("%s: texels taken up %d times and written %d times", c.name, texels.found, texels.given)
		}
		if (looks.found == 0) != c.looked || (looks.given > 0) != c.looked {
			t.Errorf("%s: looks taken up %d times and written %d times", c.name, looks.found, looks.given)
		}
		if !reflect.DeepEqual(got, bake(src, nil, nil)) {
			t.Errorf("%s: the maps differ from those baked afresh", c.name)
		}
	}
	bake(reachSrc, &texels, &looks)
	looks.data = looks.data[:len(looks.data)-5]
	if !reflect.DeepEqual(bake(reachSrc, &texels, &looks), bake(reachSrc, nil, nil)) {
		t.Error("damaged looks change the maps")
	}
	// The looks at the seams are kept with the others.
	old := strings.Replace(reachSrc, "{color: '#0000ff', where: cavity, amount: 0.4, reach: 0.05}", "patina", 1)
	bake(old, &texels, &looks)
	looks.found, looks.given = 0, 0
	if again := bake(old, &texels, &looks); looks.found != 1 || looks.given != 0 {
		t.Errorf("patina: looks taken up %d times and written %d times", looks.found, looks.given)
	} else if !reflect.DeepEqual(again, bake(old, nil, nil)) {
		t.Error("patina: the maps differ from those baked afresh")
	}
}

// TestLooksStartFromKeptTexels checks that a coat looks round from the surface an earlier bake measured, which a GPU may have put a little beside where the processor finds it.
func TestLooksStartFromKeptTexels(t *testing.T) {
	const size = 128
	f := compilePBRSculpt(t, reachSrc)
	sc, xf := prepSculptForBake(t, f, size)
	inv, _ := xf.Inverse()
	var meshes []render3d.Mesh
	for i := range sc.Built.Drawables[0].Parts {
		meshes = append(meshes, sc.Built.Drawables[0].Parts[i].Mesh)
	}
	at, err := scenepagoda.NewAtlasBake(context.Background(), f, meshes, sc.SculptShellTags, xf, inv, size)
	if err != nil {
		t.Fatal(err)
	}
	s := scenepagoda.Samplers().Get().(*scenepagoda.Sampler)
	settled := func(x, y int) (b scenepagoda.BakeTexel, n [3]float64, ok bool) {
		if b, ok = at.Place(x, y); ok {
			at.Settle(s, &b)
			n = at.ShadingAt(s, &b)
			b.Hit = scenecore1.Add3(b.Hit, scenesculpt.Scale3(n, 0.02))
		}
		return b, n, ok
	}
	counts := make([]int, size)
	for o, own := range at.Owner {
		if own != scenesculpt.AtlasUncovered {
			counts[o/size]++
		}
	}
	kept := sculptkeep.NewTexels(counts)
	for y := range size {
		row := kept.Row(y)
		for x := range size {
			if b, n, ok := settled(x, y); ok {
				row.Put(x, sculptkeep.Place(b.Tag, b.Point, b.Normal), &sculptkeep.Texel{Hit: b.Hit, Normal: n, Found: true, GPU: true})
			}
		}
		row.End()
	}
	shader := f.NewSurfaceShader(meshes, inv, size)
	var looks [2]hollowView
	for i, k := range []*sculptkeep.Texels{nil, kept} {
		h, err := newHollows(context.Background(), f, at, nil, k, shader, f.AORadius())
		if err != nil {
			t.Fatal(err)
		}
		looks[i] = h.view()
	}
	h, n, moved := looks[1].h, 0, 0
	for gy := range h.side {
		for gx := range h.side {
			b, normal, ok := settled(gx*h.step, gy*h.step)
			if !ok {
				continue
			}
			i := slices.Index(h.reaches, 0.05)
			got := looks[1].grid(i, gx, gy, nil, [3]float64{})
			if want := looks[1].look(i, &b, normal); got != want {
				t.Fatalf("the look from texel (%d, %d) is %v, from its kept surface %v", gx*h.step, gy*h.step, got, want)
			}
			if n++; got != looks[0].grid(i, gx, gy, nil, [3]float64{}) {
				moved++
			}
		}
	}
	if moved < n/4 {
		t.Errorf("only %d of %d looks tell the kept surface from the one the processor finds", moved, n)
	}
}

// TestCavityReachFollowsTheParts holds the reach of a coat in the cavities to the thickness of the parts that wear it: a plinth under a figure changes nothing, an aoRadius or a reach in the file says it instead, and a sculpt of thick parts looks as far as its occlusion.
func TestCavityReachFollowsTheParts(t *testing.T) {
	reaches := func(head, coat, more string) []float64 {
		f := compilePBRSculpt(t, `version: 1
resolution: 256
`+head+`materials: [{name: bronze, color: '#7a5230', coats: [`+coat+`]}]
primitives:
  - {shape: capsule, a: [0, 0.02, 0], b: [0, 1, 0], radius: 0.03, material: bronze}
  - {shape: capsule, a: [0, 0.02, 0], b: [0.1, 0.02, 0.1], radius: 0.012, material: bronze}
  - {shape: capsule, a: [0, 0.02, 0], b: [-0.1, 0.02, 0.1], radius: 0.012, material: bronze}
  - {shape: capsule, a: [0, 0.02, 0], b: [0, 0.02, -0.1], radius: 0.012, material: bronze}
`+more)
		return coatReaches(f)
	}
	const plain, edge = "{color: '#56937f', where: cavity}", "{color: '#d0a050', where: edge}"
	for _, c := range []struct {
		name, head, coat, more string
		want                   []float64
	}{
		{"toes", "", plain, "", []float64{0.012}},
		{"plinth", "", plain, "  - {shape: box, pos: [0, -0.5, 0], size: [0.6, 1, 0.6], material: bronze}\n", []float64{0.012}},
		{"dirt beside wear", "", "dirt, " + edge, "", []float64{0.012, 0}},
		{"reach", "", "{color: '#56937f', where: cavity, reach: 0.05}", "", []float64{0.05}},
		{"aoRadius", "aoRadius: 0.07\n", plain, "", []float64{0}},
	} {
		if got := reaches(c.head, c.coat, c.more); !slices.EqualFunc(got, c.want, func(a, b float64) bool { return math.Abs(a-b) < 1e-9 }) {
			t.Errorf("%s: the coats look %v far, want %v", c.name, got, c.want)
		}
	}
	thick := compilePBRSculpt(t, `version: 1
resolution: 32
materials: [{name: clay, color: '#7a5230', coats: [dirt]}]
primitives: [{shape: sphere, radius: 0.5, material: clay}]
`)
	if got := coatReaches(thick); !slices.Equal(got, []float64{0}) {
		t.Errorf("a ball's dirt looks %v far, want as far as its occlusion", got)
	}
}

// coatReaches are those of the coats of every material of f, in order.
func coatReaches(f *sceneclothedit2.SculptField) []float64 {
	var out []float64
	for _, m := range f.UsedMaterials() {
		if l := f.Materials[m].Look; l != nil {
			for _, c := range l.Coats {
				out = append(out, c.Reach)
			}
		}
	}
	return out
}

// TestCoatsBesideChartBorders checks that what a coat sees beside the border of a chart, where part of the grid it looks from lies on other charts, is near what it would see from the texel itself.
func TestCoatsBesideChartBorders(t *testing.T) {
	const size = 256
	f := compilePBRSculpt(t, strings.Replace(hollowSrc, "aoRadius: 0.08", "aoRadius: 0.2", 1))
	sc, xf := prepSculptForBake(t, f, size)
	inv, _ := xf.Inverse()
	var meshes []render3d.Mesh
	for i := range sc.Built.Drawables[0].Parts {
		meshes = append(meshes, sc.Built.Drawables[0].Parts[i].Mesh)
	}
	at, err := scenepagoda.NewAtlasBake(context.Background(), f, meshes, sc.SculptShellTags, xf, inv, size)
	if err != nil {
		t.Fatal(err)
	}
	h, err := newHollows(context.Background(), f, at, nil, nil, f.NewSurfaceShader(meshes, inv, size), f.AORadius())
	if err != nil {
		t.Fatal(err)
	}
	if h.finer() == nil {
		t.Fatalf("a bake that looks round at every %dth texel has no closer looks", h.step)
	}
	v, direct := h.view(), h.view()
	s := scenepagoda.Samplers().Get().(*scenepagoda.Sampler)
	ground := make([]float64, 16)
	n, far := 0, 0
	for y := range size {
		for x := range size {
			b, ok := at.Place(x, y)
			if !ok {
				continue
			}
			at.Settle(s, &b)
			normal := at.ShadingAt(s, &b)
			got := v.at(x, y, &b, normal, 1, ground)
			if len(got) != 1 {
				t.Fatalf("the coat looks %d ways", len(got))
			}
			if n++; math.Abs(got[0].Open-float64(direct.look(0, &b, normal).others)) > 0.15 {
				far++
			}
		}
	}
	// Away from the borders the coat goes between its looks, which a small bake like this one takes a few times over its reach.
	if n == 0 || far > n/100 {
		t.Errorf("at %d of %d texels the coat sees something else than from the texel itself", far, n)
	}
	// Across a rim a triangle of the mesh has a normal of its own, by which the coat does not go.
	var b scenepagoda.BakeTexel
	for o := range size * size {
		if q, ok := at.Place(o%size, o/size); ok && h.near()[0] != nil && !h.near()[0].Alone(q.Point, q.Tag) {
			b = q
			break
		}
	}
	at.Settle(s, &b)
	normal := at.ShadingAt(s, &b)
	was := direct.look(0, &b, normal)
	b.Normal = [3]float64{-b.Normal[1], b.Normal[2], b.Normal[0]}
	if now := direct.look(0, &b, normal); now != was {
		t.Errorf("with another triangle the coat sees %v instead of %v", now, was)
	}
}
