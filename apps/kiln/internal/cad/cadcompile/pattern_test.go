package cadcompile

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

const threeMaterials = "version: 1\nmaterials: {a: {color: '#111111'}, b: {color: '#222222'}, c: {color: '#333333'}}\nparts:\n  - "

func centres(asm *CompiledAssembly) []cadcore.Vec3 {
	out := make([]cadcore.Vec3, len(asm.Parts))
	for i := range asm.Parts {
		out[i] = asm.Parts[i].Mesh.Bounds().Center()
	}
	return out
}

func near(a, b cadcore.Vec3) bool { return a.Sub(b).Len() < 1e-9 }

// TestPatternJitter holds each copy's stray within its bounds, the same from build to build and whatever the count, and another with another seed.
func TestPatternJitter(t *testing.T) {
	src := func(count, seed int) string {
		return fmt.Sprintf("version: 1\nparts:\n  - {name: stone, primitive: box, size: [1, 1, 1], pattern: {kind: linear, count: %d, step: [3, 0, 0], jitter: {offset: [.2, .1, 0], rotDeg: [0, 10, 0], scale: .2, seed: %d}}}\n", count, seed)
	}
	a, b := mustCompile(t, src(8, 1)), mustCompile(t, src(5, 1))
	moved := 0.0
	for i, p := range centres(a) {
		d := p.Sub(cadcore.Vec3{X: 3 * float64(i)})
		if math.Abs(d.X) > .2+1e-9 || math.Abs(d.Y) > .1+1e-9 || math.Abs(d.Z) > 1e-9 {
			t.Errorf("copy %d strays by %v", i, d)
		}
		moved = max(moved, d.Len())
		if i < 5 && !near(p, centres(b)[i]) {
			t.Errorf("copy %d moves with the count", i)
		}
	}
	if moved < .05 {
		t.Errorf("no copy strays further than %g", moved)
	}
	if slices.Equal(sortedVerts(a), sortedVerts(mustCompile(t, src(8, 2)))) {
		t.Error("another seed gives the same copies")
	}
	if !slices.Equal(sortedVerts(a), sortedVerts(mustCompile(t, src(8, 1)))) {
		t.Error("the same file gives other copies")
	}
}

func TestPatternMaterials(t *testing.T) {
	asm := mustCompile(t, threeMaterials+"{primitive: box, material: a, pattern: {kind: linear, count: 30, step: [2, 0, 0], materials: [a, b, c]}}\n")
	seen := map[string]int{}
	for i, p := range asm.Parts {
		seen[p.Material]++
		if i > 0 && p.Material == asm.Parts[i-1].Material {
			t.Errorf("copies %d and %d are both %s", i-1, i, p.Material)
		}
	}
	if len(seen) != 3 {
		t.Errorf("drew %v", seen)
	}
	// One material for each copy is taken in order, and a part with a material of its own keeps it.
	asm = mustCompile(t, threeMaterials+"{parts: [{primitive: box}, {primitive: sphere, material: a}], pattern: {points: [[0, 0, 0], [5, 0, 0]], materials: [c, b]}}\n")
	var got []string
	for _, p := range asm.Parts {
		got = append(got, p.Material)
	}
	if !slices.Equal(got, []string{"c", "a", "b", "a"}) {
		t.Errorf("got %v", got)
	}
}

// TestPatternAlong carries copies over an arch: they stand on it at equal steps, their up side outwards.
func TestPatternAlong(t *testing.T) {
	const part = "{primitive: box, size: [.2, .4, .2], move: [0, .2, 0], pattern: {along: {arc: 2, startDeg: 180, angleDeg: -180, segments: 180}, count: 7%s}}\n"
	asm := mustCompile(t, "version: 1\nparts:\n  - "+fmt.Sprintf(part, ""))
	for i, p := range centres(asm) {
		th := math.Pi * (1 - float64(i)/6)
		if want := (cadcore.Vec3{X: 2.2 * math.Cos(th), Y: 2.2 * math.Sin(th)}); p.Sub(want).Len() > 2e-3 {
			t.Errorf("copy %d is at %v, want %v", i, p, want)
		}
	}
	asm = mustCompile(t, "version: 1\nparts:\n  - "+fmt.Sprintf(part, ", rotate: false, scale: .5"))
	first, last := asm.Parts[0].Mesh.Bounds(), asm.Parts[6].Mesh.Bounds()
	if s := last.Size(); math.Abs(s.Y-.2) > 1e-9 || math.Abs(last.Min.Y) > 1e-9 || math.Abs(first.Size().Y-.4) > 1e-9 {
		t.Errorf("without rotate and at half size the last copy is %v, from %v", s, last.Min)
	}
	// Round a closed curve no copy lies on the first.
	asm = mustCompile(t, "version: 1\nparts:\n  - {primitive: box, size: [.1, .1, .1], pattern: {along: {arc: 1, plane: xz}, count: 4}}\n")
	c := centres(asm)
	if !near(c[0].Add(c[2]), cadcore.Vec3{}) || c[1].Y != 0 {
		t.Errorf("round a circle: %v", c)
	}
}

func TestPatternMirrorSkipAndNesting(t *testing.T) {
	asm := mustCompile(t, "version: 1\nparts:\n  - {primitive: cone, move: [2, 0, 0], pattern: [{kind: linear, count: 3, step: [0, 2, 0], skip: [1]}, {kind: mirror, axis: x}]}\n")
	if want := []cadcore.Vec3{{X: 2}, {X: 2, Y: 4}, {X: -2}, {X: -2, Y: 4}}; !slices.EqualFunc(centres(asm), want, near) {
		t.Errorf("got %v", centres(asm))
	}
	if !asm.Watertight || asm.Parts[3].Topology.Volume <= 0 {
		t.Error("a mirrored copy is inside out")
	}
	asm = mustCompile(t, "version: 1\nup: z\nparts:\n  - {primitive: box, size: [.5, .5, .5], pattern: {kind: grid, count: [3, 1, 3], step: [1, 0, 1], skip: [[1, 0, 1]]}}\n")
	if len(asm.Parts) != 8 || slices.ContainsFunc(centres(asm), func(p cadcore.Vec3) bool { return near(p, cadcore.Vec3{X: 1, Y: 1}) }) {
		t.Errorf("the middle of a grid stays: %v", centres(asm))
	}
}

// TestPatternWith builds copies that differ: by a list, by their number, at random, and through a template.
func TestPatternWith(t *testing.T) {
	heights := func(part string) []float64 {
		t.Helper()
		asm := mustCompile(t, "version: 1\ntemplates: {post: {params: {h: 9}, parts: [{primitive: box, size: [1, h, 1]}]}}\nparts:\n  - "+part+"\n")
		var out []float64
		for _, p := range asm.Parts {
			out = append(out, math.Round(p.Mesh.Bounds().Size().Y*1e9)/1e9)
		}
		return out
	}
	if got := heights("{primitive: box, size: [1, h, 1], pattern: {kind: linear, count: 4, step: [2, 0, 0], with: {h: [3, 5, 4]}}}"); !slices.Equal(got, []float64{3, 5, 4, 3}) {
		t.Errorf("a list: %v", got)
	}
	if got := heights("{use: post, pattern: {kind: linear, count: 3, step: [2, 0, 0], with: {k: 1 + i, h: k + n * t}}}"); !slices.Equal(got, []float64{1, 3.5, 6}) {
		t.Errorf("expressions: %v", got)
	}
	got := heights("{primitive: box, size: [1, h, 1], pattern: {kind: linear, count: 9, step: [2, 0, 0], skip: [0], with: {h: 'rand(2, 3)'}}}")
	if len(got) != 8 || slices.Min(got) < 2 || slices.Max(got) >= 3 || slices.Min(got) == slices.Max(got) {
		t.Errorf("at random: %v", got)
	}
}

// TestStandBetween reads the ends of parts that run from one point to another.
func TestStandBetween(t *testing.T) {
	build := func(part string) *cadcore.PolyMesh {
		t.Helper()
		asm := mustCompile(t, "version: 1\nparts:\n  - "+part+"\n")
		return asm.Parts[0].Mesh
	}
	for _, to := range []cadcore.Vec3{{X: 3}, {X: -1, Y: 2, Z: 4}, {Y: -2}, {X: .1, Y: 3}, {Z: 5}} {
		to = to.Add(cadcore.Vec3{X: 1, Y: 1, Z: 1})
		m := build(fmt.Sprintf("{primitive: cone, radius: .5, radiusTop: .25, segments: 16, from: [1, 1, 1], to: [%g, %g, %g]}", to.X, to.Y, to.Z))
		var low, high cadcore.Vec3
		nl, nh := 0.0, 0.0
		for _, v := range m.Verts {
			a := cadcore.Vec3{X: 1, Y: 1, Z: 1}
			if s := v.Sub(a).Dot(to.Sub(a).Norm()); s < 1e-6 {
				low, nl = low.Add(v), nl+1
			} else {
				high, nh = high.Add(v), nh+1
			}
		}
		if low.Scale(1/nl).Sub(cadcore.Vec3{X: 1, Y: 1, Z: 1}).Len() > 1e-9 || high.Scale(1/nh).Sub(to).Len() > 1e-9 {
			t.Errorf("to %v: ends at %v and %v", to, low.Scale(1/nl), high.Scale(1/nh))
		}
	}
	// A beam's width lies level whichever way it runs.
	if s := build("{primitive: box, from: [0, 0, 0], to: [3, 4, 0], width: 2, depth: .001}").Bounds().Size(); math.Abs(s.Z-2) > 1e-9 {
		t.Errorf("a brace %v is not 2 wide across", s)
	}
	if s := build("{primitive: box, from: [0, 0, 0], to: [0, 4, 0], width: 2}").Bounds().Size(); !near(s, cadcore.Vec3{X: 2, Y: 4, Z: 2}) {
		t.Errorf("a post with a width alone is %v", s)
	}
	// A height or a size beside two points only says again how long the part is.
	if s := build("{primitive: box, size: [1, 9, 3], from: [0, 0, 0], to: [0, 4, 0]}").Bounds().Size(); !near(s, cadcore.Vec3{X: 1, Y: 4, Z: 3}) {
		t.Errorf("a post with a size is %v", s)
	}
	if s := build("{primitive: cylinder, radius: 1, height: 9, from: [0, 0, 0], to: [0, 4, 0]}").Bounds().Size(); !near(s, cadcore.Vec3{X: 2, Y: 4, Z: 2}) {
		t.Errorf("a post with a height is %v", s)
	}
	// The low end stands on from, and an outline that faces front reads upright.
	if b := build("{primitive: cylinder, radius: 1, height: 2, from: [0, 0, 5], dir: [0, 0, 1]}").Bounds(); math.Abs(b.Min.Z-5) > 1e-9 || math.Abs(b.Max.Z-7) > 1e-9 {
		t.Errorf("from and dir: %v", b)
	}
	m := build("{primitive: extrude2d, profile: [[0, 0], [2, 0], [0, 1]], height: .1, dir: [0, 0, 1]}")
	wide := 0.0
	for _, v := range m.Verts {
		if v.Y < m.Bounds().Min.Y+1e-9 {
			wide = max(wide, v.X)
		}
	}
	if s := m.Bounds().Size(); !near(s, cadcore.Vec3{X: 2, Y: 1, Z: .1}) || wide != m.Bounds().Max.X {
		t.Errorf("an outline facing front is %v, its foot reaching x = %g", s, wide)
	}
	if b := build("{parts: [{primitive: box, size: [1, 1, 1], move: [0, 2, 0]}], from: [9, 0, 0], dir: [1, 0, 0]}").Bounds(); math.Abs(b.Center().X-11) > 1e-9 {
		t.Errorf("a group with dir is at %v", b.Center())
	}
}

// TestFamilyErrors holds what is refused to the field it is reported on.
func TestFamilyErrors(t *testing.T) {
	for _, c := range []struct{ part, field, says string }{
		{"{primitive: cylinder, to: [0, 1, 0]}", "to", "needs from"},
		{"{primitive: cylinder, from: [0, 1, 0]}", "from", "needs to"},
		{"{primitive: cylinder, from: [0, 1, 0], to: [0, 1, 0]}", "to", "same point"},
		{"{primitive: cylinder, height: 2, from: [0, 0, 0], to: [0, 1, 0]}", "height", "changes nothing"},
		{"{primitive: sphere, from: [0, 0, 0], to: [0, 1, 0]}", "to", "stretches"},
		{"{primitive: cylinder, axis: x, dir: [0, 1, 0]}", "axis", "no axis"},
		{"{primitive: box, pattern: {kind: linear, count: 3, skip: [3]}}", "pattern.skip[0]", "no copy"},
		{"{primitive: box, pattern: {kind: linear, count: 1, skip: [0]}}", "pattern.skip", "every copy"},
		{"{primitive: box, pattern: {kind: linear, count: 3, materials: [oak]}}", "pattern.materials", "unknown material"},
		{"{primitive: box, pattern: {kind: linear, count: 3, jitter: {scale: 1}}}", "pattern.jitter.scale", "below 1"},
		{"{primitive: box, pattern: [{kind: mirror}, {kind: linear, count: 3, with: {h: 1}}]}", "pattern.with", "first"},
		{"{primitive: box, pattern: {kind: linear, count: 3, with: {h: q}}}", "pattern.with.h", "q"},
		{"{primitive: box, pattern: {along: [[0, 0, 0], [0, 0, 0]], count: 3}}", "pattern.along", "two different"},
		{"{primitive: box, pattern: {kind: along, count: 3}}", "parts[0].pattern.along", "goes with"},
		{"{primitive: box, pattern: {kind: mirror, count: 3}}", "parts[0].pattern.count", "not count"},
	} {
		src := "version: 1\nparts:\n  - " + c.part + "\n"
		doc, ds := cadcore.Parse("t.cad.yaml", []byte(src))
		if !diag.HasErrors(ds) {
			_, ds = Compile(doc)
		}
		if !slices.ContainsFunc(ds, func(d diag.Diagnostic) bool { return d.Field == c.field && strings.Contains(d.Message, c.says) }) {
			t.Errorf("%s: want %q on %s, got %+v", c.part, c.says, c.field, ds)
		}
	}
}
