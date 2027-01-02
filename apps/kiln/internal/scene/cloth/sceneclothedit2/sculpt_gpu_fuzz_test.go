package sceneclothedit2

import (
	"fmt"
	"math"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
)

// sculptFuzzer writes random sculpts about at, size metres large, of every shape the GPU evaluates with every key of its detail layers.
type sculptFuzzer struct {
	*rand.Rand
	at     [3]float64
	size   float64
	mirror string
	// groups are the blend groups, true once one has the union that starts its solid.
	groups []bool
}

func (g *sculptFuzzer) in(lo, hi float64) float64 { return lo + g.Float64()*(hi-lo) }

// log is a random number between lo and hi whose logarithm is uniform.
func (g *sculptFuzzer) log(lo, hi float64) float64 { return lo * math.Pow(hi/lo, g.Float64()) }

func (g *sculptFuzzer) chance(p float64) bool { return g.Float64() < p }

func (g *sculptFuzzer) vec(r float64) string {
	return fmt.Sprintf("[%g, %g, %g]", g.in(-r, r), g.in(-r, r), g.in(-r, r))
}

// pos is a point within r sizes of the sculpt's centre, or of the origin in a primitive's own frame.
func (g *sculptFuzzer) pos(r float64, own bool) string {
	if own {
		return g.vec(r * g.size)
	}
	return fmt.Sprintf("[%g, %g, %g]", g.at[0]+g.size*g.in(-r, r), g.at[1]+g.size*g.in(-r, r), g.at[2]+g.size*g.in(-r, r))
}

// rigid is a sphere, ellipsoid, capsule or box, the shapes of a region.
func (g *sculptFuzzer) rigid(own bool) string {
	l := func() float64 { return g.size * g.in(0.05, 0.3) }
	switch g.IntN(4) {
	case 0:
		return fmt.Sprintf("shape: sphere, pos: %s, radius: %g", g.pos(0.3, own), l())
	case 1:
		return fmt.Sprintf("shape: ellipsoid, pos: %s, radii: [%g, %g, %g], rot: %s", g.pos(0.3, own), l(), l(), l(), g.vec(3))
	case 2:
		return fmt.Sprintf("shape: capsule, a: %s, b: %s, radius: %g, radiusB: %g, rot: %s", g.pos(0.4, own), g.pos(0.4, own), l()/2, l()/2, g.vec(2))
	}
	return fmt.Sprintf("shape: box, pos: %s, size: [%g, %g, %g], round: %g, rot: %s", g.pos(0.3, own), 2*l(), 2*l(), 2*l(), g.size*g.in(0, 0.03), g.vec(3))
}

func (g *sculptFuzzer) detail(own, tube bool) string {
	layers := make([]string, 1+g.IntN(4))
	for n := range layers {
		kind := []string{"fbm", "ridged", "stripes", "voronoi", "cracks"}[g.IntN(5)]
		scale := g.size * g.log(0.01, 0.6)
		s := fmt.Sprintf("type: %s, scale: %g, amplitude: %g, seed: %d", kind, scale, min(scale*g.in(0.05, 0.5), 0.03*g.size), int64(g.Uint64())>>g.IntN(64))
		add := func(p float64, format string, a ...any) {
			if g.chance(p) {
				s += fmt.Sprintf(", "+format, a...)
			}
		}
		flow := ""
		switch g.IntN(5) {
		case 0:
			flow = "axis: " + g.vec(1)
		case 1:
			flow = "toward: " + g.pos(0.3, own)
		case 2, 3:
			if tube {
				flow = "tube: true"
			}
		}
		if flow != "" {
			add(1, "flow: {%s}", flow)
		}
		if kind != "stripes" {
			add(0.7, "octaves: %d", 1+g.IntN(6))
			add(0.4, "lacunarity: %g", g.log(1.01, 5))
			add(0.4, "gain: %g", g.log(0.05, 1))
			if flow != "" {
				add(0.6, "stretch: %g", g.log(1, 16))
			}
		} else if flow == "" {
			add(1, "dir: %s", g.vec(1))
		}
		if kind != "ridged" && kind != "cracks" {
			add(0.3, "ridge: true")
		}
		add(0.3, "invert: true")
		add(0.2, "layer: normal")
		if g.chance(0.3) {
			add(1, "region: {%s}", g.rigid(own))
			add(0.5, "falloff: %g", g.size*g.log(1e-4, 0.3))
		}
		layers[n] = "{" + s + "}"
	}
	return "[" + strings.Join(layers, ", ") + "]"
}

func (g *sculptFuzzer) panel() string {
	r := g.size * g.in(0.08, 0.4)
	corners := make([]string, 3+g.IntN(6))
	for i := range corners {
		a, d := 2*math.Pi*(float64(i)+g.in(-0.3, 0.3))/float64(len(corners)), r*g.in(0.5, 1)
		corners[i] = fmt.Sprintf("[%g, %g]", d*math.Cos(a), d*math.Sin(a))
	}
	s := fmt.Sprintf("shape: panel, pos: %s, rot: %s, thickness: %g, outline: [%s]", g.pos(0.3, false), g.vec(3), g.size*g.log(0.005, 0.1), strings.Join(corners, ", "))
	if g.chance(0.4) {
		s += fmt.Sprintf(", roll: %g", g.size*g.log(0.003, 0.03))
	}
	if g.chance(0.5) {
		wrap := make([]string, 2+g.IntN(5))
		y := r
		for i := range wrap {
			wrap[i] = fmt.Sprintf("[%g, %g]", g.size*g.in(0.05, 0.3)+r/3, y)
			y -= 2 * r / float64(len(wrap)) * g.in(0.5, 1.5)
		}
		s += fmt.Sprintf(", wrap: [%s], aspect: %g", strings.Join(wrap, ", "), g.log(0.3, 3))
	}
	return s
}

func (g *sculptFuzzer) tube() string {
	points := make([]string, 2+g.IntN(4))
	thick := g.log(0.002, 0.08)
	for i := range points {
		radius, width := g.size*thick*g.in(0.5, 1.5), g.size*g.in(0, 0.15)
		if g.chance(0.15) {
			width = 0
		}
		points[i] = fmt.Sprintf("{pos: %s, radius: %g, width: %g, twist: %g}", g.pos(0.5, false), radius, width, g.in(-2, 2))
	}
	s := fmt.Sprintf("shape: tube, points: [%s], closed: %v, rot: %s", strings.Join(points, ", "), len(points) > 2 && g.chance(0.3), g.vec(3))
	if section := []string{"stadium", "lens", "ellipse", "crescent"}[g.IntN(4)]; section != "stadium" {
		s += fmt.Sprintf(", section: %s, edge: %g", section, []float64{0, 1, g.Float64(), g.Float64()}[g.IntN(4)])
	}
	if g.chance(0.25) {
		s += fmt.Sprintf(", gather: {count: %d, depth: %g, flare: %g, falloff: %g}", 1+g.IntN(8), g.size*g.in(0.002, 0.02), g.size*g.in(0, 0.02), g.in(1, 4))
	}
	return s
}

func (g *sculptFuzzer) primitive(first bool) string {
	var s string
	kind := g.IntN(8)
	switch kind {
	case 0, 1, 2:
		s = g.rigid(false)
	case 3:
		s = fmt.Sprintf("shape: torus, pos: %s, radius: %g, tubeRadius: %g, rot: %s", g.pos(0.4, false), g.size*g.in(0.05, 0.3), g.size*g.in(0.01, 0.08), g.vec(3))
	case 4:
		s = g.panel()
	default:
		s = g.tube()
	}
	round := kind < 3 && (strings.HasPrefix(s, "shape: sphere") || strings.HasPrefix(s, "shape: ellipsoid")) || kind > 4 && !strings.Contains(s, "gather") && !strings.Contains(s, "crescent")
	if round && g.chance(0.25) {
		s += fmt.Sprintf(", lobes: {count: %d, sharp: %g, phase: %g}", 2+g.IntN(23), g.Float64(), g.in(-1, 1))
	}
	if !first {
		op := []string{"union", "union", "union", "union", "subtract", "subtract", "intersect"}[g.IntN(7)]
		if len(g.groups) > 0 && g.chance(0.5) {
			n := g.IntN(len(g.groups))
			if !g.groups[n] {
				op, g.groups[n] = "union", true
			}
			s += fmt.Sprintf(", group: g%d", n)
		}
		s += ", op: " + op
	}
	if g.chance(0.75) {
		s += fmt.Sprintf(", k: %g", g.size*[]float64{0, g.log(0.002, 0.1), g.log(0.002, 0.1)}[g.IntN(3)])
	}
	if g.chance(0.75) {
		s += ", detail: " + g.detail(true, kind > 4)
	}
	if g.mirror != "" && g.chance(0.25) {
		s += ", mirror: false"
	}
	if g.chance(0.2) {
		s += fmt.Sprintf(", repeat: {count: %d, offset: %s, rot: %s, scale: %g}", 2+g.IntN(3), g.vec(0.3*g.size), g.vec(2), g.log(0.3, 2))
	}
	return s
}

func (g *sculptFuzzer) sculpt() string {
	var b strings.Builder
	g.size = g.log(0.01, 100)
	g.mirror = []string{"", "x", "y", "z"}[g.IntN(4)]
	for c := range 3 {
		g.at[c] = g.size * g.in(-1, 1)
	}
	fmt.Fprintf(&b, "version: 1\nresolution: %d\nmirror: %q\n", 48<<g.IntN(3), g.mirror)
	if g.chance(0.3) {
		fmt.Fprintf(&b, "detail: %s\n", g.detail(false, false))
	}
	if g.groups = make([]bool, g.IntN(4)); len(g.groups) > 0 {
		b.WriteString("groups:\n")
	}
	for i := range g.groups {
		fmt.Fprintf(&b, "  - {name: g%d, k: %g, %s", i, g.size*g.log(0.002, 0.1), []string{"op: union", "op: subtract", "surface: separate, blend: true", "surface: separate"}[g.IntN(4)])
		if g.chance(0.6) {
			fmt.Fprintf(&b, ", detail: %s", g.detail(false, false))
		}
		b.WriteString("}\n")
	}
	b.WriteString("primitives:\n")
	for i := range 1 + g.IntN(6) {
		fmt.Fprintf(&b, "  - {%s}\n", g.primitive(i == 0))
	}
	return b.String()
}

// TestSculptGPUFuzz holds the GPU's field within a hundredth of a voxel of the CPU's on random sculpts, as TestSculptGPUPoints holds it closer on chosen ones: some GPUs round ten times as coarsely as others.
func TestSculptGPUFuzz(t *testing.T) {
	s := openSculptGPU(t)
	compiled, compared := 0, 0
	const sculpts = 80
	for seed := range uint64(sculpts) {
		g := sculptFuzzer{Rand: rand.New(rand.NewPCG(seed, 1))}
		src := g.sculpt()
		doc, ds := sceneparams.ParseSculpt("t.sculpt.yaml", []byte(src))
		if len(ds) > 0 {
			t.Fatalf("sculpt %d: %v\n%s", seed, ds, src)
		}
		// Some have a group without members, or nothing outside separate groups to blend with.
		f, err := CompileSculpt(doc, 0)
		if err != nil {
			continue
		}
		compiled++
		fields := []*SculptField{f}
		for k := range f.Shells {
			fields = append(fields, f.Shells[k].Field)
		}
		for n, f := range fields {
			f.NormalLayers = seed%2 == 0
			worst, near := sculptGPUPointError(t, s, f, seed, 64)
			compared += near
			if !(worst <= 10*sculptGPUPointTolerance) {
				t.Errorf("sculpt %d field %d: a point differs by %.3g voxel between the GPU and the CPU\n%s", seed, n, worst, src)
			}
		}
	}
	if compiled < sculpts*3/4 || compared < 1000*compiled {
		t.Errorf("%d of %d sculpts compiled, with %d points near their surfaces", compiled, sculpts, compared)
	}
}
