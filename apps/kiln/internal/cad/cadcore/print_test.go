package cadcore

import (
	"math"
	"testing"
)

func mustBoxAt(t *testing.T, w, h, d float64, at Vec3) *PolyMesh {
	t.Helper()
	m, err := Box(w, h, d)
	if err != nil {
		t.Fatal(err)
	}
	m.Translate(at)
	return m
}

func mustUnion(t *testing.T, a, b *PolyMesh) *PolyMesh {
	t.Helper()
	m, err := Boolean(a, b, BoolUnion)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func fdm(t *testing.T) PrintProcess {
	t.Helper()
	p, ok := LookupPrintProcess("FDM")
	if !ok {
		t.Fatal("no fdm preset")
	}
	return p
}

func analyze(t *testing.T, m *PolyMesh, proc PrintProcess, up string) PrintReport {
	t.Helper()
	var u *PrintUp
	if up != "" {
		pu, ok := ParsePrintUp(up)
		if !ok {
			t.Fatalf("unknown orientation %q", up)
		}
		u = &pu
	}
	rep, err := AnalyzePrint([]PrintPart{{Name: "part", Mesh: m}}, proc, u)
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

func near(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

// tShape is a 10 mm square stem 30 mm tall under a 40 mm bar 10 mm thick, standing on y = 0.
func tShape(t *testing.T) *PolyMesh {
	return mustUnion(t, mustBoxAt(t, 0.01, 0.03, 0.01, Vec3{0, 0.015, 0}), mustBoxAt(t, 0.04, 0.01, 0.01, Vec3{0, 0.035, 0}))
}

func TestPrintTShapeOverhang(t *testing.T) {
	m := tShape(t)
	rep := analyze(t, m, fdm(t), "+y")
	p := rep.Parts[0]
	if !p.Topology.Watertight {
		t.Fatalf("T is not watertight: %+v", p.Topology)
	}
	// The two arms hang 15 mm off the stem, 10 mm deep: 2 x 1.5 cm2 of cantilevered underside.
	if !near(p.SupportArea, 3e-4, 1e-9) || len(p.Supports) != 2 {
		t.Fatalf("support area %g in %d regions, want 3e-4 in 2", p.SupportArea, len(p.Supports))
	}
	if len(p.LongBridges) != 0 {
		t.Fatalf("cantilevers reported as bridges: %+v", p.LongBridges)
	}
	if c := p.Supports[0].Center; !near(c.Y, 0.03, 1e-9) || !near(math.Abs(c.X), 0.0125, 1e-9) {
		t.Fatalf("support centre %+v, want under an arm at y 0.03", c)
	}
	// Upside down the bar lies on the plate; on its face the T is flat and lowest.
	if best := rep.Orientations[0]; best.Up.Label != "+z" || best.SupportArea != 0 || !near(best.Size.Y, 0.01, 1e-12) {
		t.Fatalf("best orientation %+v, want +z with no support", best)
	}
	for _, o := range rep.Orientations {
		if o.Up.Label == "-y" && o.SupportArea > 1e-12 {
			t.Fatalf("upside-down T needs %g m2 of support", o.SupportArea)
		}
	}
	again := analyze(t, m, fdm(t), "")
	if again.Orientation.Up.Label != "+z" || again.Parts[0].SupportArea != 0 {
		t.Fatalf("automatic orientation %+v with support %g", again.Orientation.Up, again.Parts[0].SupportArea)
	}
	if !near(again.Orientation.Degrees, 90, 1e-9) {
		t.Fatalf("rotation %g degrees about %+v, want 90", again.Orientation.Degrees, again.Orientation.Axis)
	}
}

func TestPrintBridge(t *testing.T) {
	arch := func(gap float64) *PolyMesh {
		w := 0.005
		m := mustUnion(t, mustBoxAt(t, w, 0.02, 0.01, Vec3{-(gap + w) / 2, 0.01, 0}), mustBoxAt(t, w, 0.02, 0.01, Vec3{(gap + w) / 2, 0.01, 0}))
		return mustUnion(t, m, mustBoxAt(t, gap+2*w, 0.004, 0.01, Vec3{0, 0.022, 0}))
	}
	short := analyze(t, arch(0.008), fdm(t), "+y").Parts[0]
	if short.SupportArea != 0 || len(short.LongBridges) != 0 {
		t.Fatalf("an 8 mm bridge needs support: area %g, bridges %+v", short.SupportArea, short.LongBridges)
	}
	long := analyze(t, arch(0.03), fdm(t), "+y").Parts[0]
	if len(long.LongBridges) != 1 || !near(long.LongBridges[0].Span, 0.03, 1e-9) || !near(long.SupportArea, 3e-4, 1e-9) {
		t.Fatalf("30 mm bridge: %+v, support %g", long.LongBridges, long.SupportArea)
	}
	sla, _ := LookupPrintProcess("sla")
	if a := analyze(t, arch(0.008), sla, "+y").Parts[0].SupportArea; !near(a, 8e-5, 1e-9) {
		t.Fatalf("SLA supports the 8 mm bridge with %g m2, want 8e-5", a)
	}
	sls, _ := LookupPrintProcess("sls")
	if a := analyze(t, arch(0.03), sls, "+y").Parts[0].SupportArea; a != 0 {
		t.Fatalf("SLS needs %g m2 of support", a)
	}
}

func TestPrintThinTube(t *testing.T) {
	m, err := Pipe(0.005, 0.0047, 0.02, 32)
	if err != nil {
		t.Fatal(err)
	}
	p := analyze(t, m, fdm(t), "+y").Parts[0]
	thin := 0
	for _, f := range p.Flags {
		if f&PrintThin != 0 {
			thin++
		}
	}
	if thin < 64 {
		t.Fatalf("%d thin faces on a 0.3 mm tube wall, want every side face", thin)
	}
	if p.Pin != nil || p.Hole != nil {
		t.Fatalf("tube read as pin %+v or hole %+v", p.Pin, p.Hole)
	}
}

func TestPrintSmallHoleAndPin(t *testing.T) {
	drill, err := Cylinder(0.0005, 0.03, 16)
	if err != nil {
		t.Fatal(err)
	}
	drill.Translate(Vec3{0, 0.01, 0})
	block, err := Boolean(mustBoxAt(t, 0.02, 0.02, 0.02, Vec3{0, 0.01, 0}), drill, BoolSubtract)
	if err != nil {
		t.Fatal(err)
	}
	p := analyze(t, block, fdm(t), "+y").Parts[0]
	if p.Hole == nil || !near(p.Hole.Size, 0.001, 5e-5) || p.Hole.Samples < 16 {
		t.Fatalf("1 mm hole: %+v", p.Hole)
	}
	if p.Pin != nil {
		t.Fatalf("block read as pin %+v", p.Pin)
	}
	sla, _ := LookupPrintProcess("sla")
	if h := analyze(t, block, sla, "+y").Parts[0].Hole; h != nil {
		t.Fatalf("SLA keeps a 1 mm hole open, got %+v", h)
	}

	pin, err := Cylinder(0.0005, 0.01, 16)
	if err != nil {
		t.Fatal(err)
	}
	pin.Translate(Vec3{0, 0.024, 0})
	p = analyze(t, mustUnion(t, mustBoxAt(t, 0.02, 0.02, 0.02, Vec3{0, 0.01, 0}), pin), fdm(t), "+y").Parts[0]
	if p.Pin == nil || !near(p.Pin.Size, 0.001, 5e-5) || p.Pin.Samples < 16 {
		t.Fatalf("1 mm pin: %+v", p.Pin)
	}
	if p.Hole != nil {
		t.Fatalf("pin block read as hole %+v", p.Hole)
	}
}

// TestPrintPinOfFewSides measures pins of three and five sides, no two of which lie across from each other as the sides of a wall do: they are pins all the same.
func TestPrintPinOfFewSides(t *testing.T) {
	for _, sides := range []int{3, 5} {
		m, err := Cylinder(0.0002, 0.01, sides)
		if err != nil {
			t.Fatal(err)
		}
		p := analyze(t, m, fdm(t), "+y").Parts[0]
		if p.Pin == nil || p.Pin.Size > 0.0004 {
			t.Errorf("%d sides: pin %+v, want one at most 0.4 mm thick", sides, p.Pin)
		}
	}
}

func TestPrintBuildVolume(t *testing.T) {
	proc := fdm(t)
	fits := analyze(t, mustBoxAt(t, 0.2, 0.1, 0.24, Vec3{0, 0.05, 0}), proc, "+y")
	if fits.Scale != 1 || !fits.Orientation.Fits {
		t.Fatalf("a 200 x 240 mm plate fits turned a quarter: scale %g", fits.Scale)
	}
	big := analyze(t, mustBoxAt(t, 0.5, 0.1, 0.1, Vec3{0, 0.05, 0}), proc, "+y")
	if big.Orientation.Fits || !near(big.Scale, 0.5, 1e-12) {
		t.Fatalf("500 mm part: fits %v, scale %g, want 0.5", big.Orientation.Fits, big.Scale)
	}
	for _, o := range big.Orientations {
		if o.Fits {
			t.Fatalf("500 mm part fits standing %s", o.Up.Label)
		}
	}
	tall := analyze(t, mustBoxAt(t, 0.02, 0.24, 0.02, Vec3{0, 0.12, 0}), proc, "")
	if tall.Orientation.Up.Label == "+y" || tall.Orientation.Up.Label == "-y" || !tall.Orientation.Fits {
		t.Fatalf("a 240 mm post too tall to stand should lie down, got %s", tall.Orientation.Up.Label)
	}
}

func TestPrintDeterministic(t *testing.T) {
	a := analyze(t, tShape(t), fdm(t), "")
	b := analyze(t, tShape(t), fdm(t), "")
	for i := range a.Orientations {
		if a.Orientations[i] != b.Orientations[i] {
			t.Fatalf("orientation %d differs: %+v vs %+v", i, a.Orientations[i], b.Orientations[i])
		}
	}
	if a, ok := ParsePrintUp("+X-Y"); !ok || a.Label != "-y+x" {
		t.Fatalf("+X-Y parsed as %+v", a)
	}
	if len(PrintUps) != 18 {
		t.Fatalf("%d candidate orientations", len(PrintUps))
	}
}
