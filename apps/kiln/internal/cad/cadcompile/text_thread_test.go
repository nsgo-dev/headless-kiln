package cadcompile

import (
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// isoThreadVolume is the volume of an ISO 68-1 basic external thread of length l, faceted into n columns per turn: l·pi·<r^2>, the profile's mean squared radius over a pitch, scaled by the n-gon's area ratio.
func isoThreadVolume(d, p, l float64, n int) float64 {
	rMaj := d / 2
	rMin := rMaj - 5*math.Sqrt(3)/2*p/8
	ramp := (rMin*rMin + rMin*rMaj + rMaj*rMaj) / 3
	meanR2 := rMin*rMin/4 + rMaj*rMaj/8 + 2*(5.0/16)*ramp
	a := 2 * math.Pi / float64(n)
	return l * math.Pi * meanR2 * math.Sin(a) / a
}

func TestISOThreadMatchesTheBasicProfile(t *testing.T) {
	plain, err := cadcore.ISOThread(cadcore.ISOThreadOptions{Diameter: 8, Pitch: 1.25, Length: 20, Segs: 48})
	if err != nil {
		t.Fatal(err)
	}
	rep := assertOpWatertight(t, "M8", plain)
	if want := isoThreadVolume(8, 1.25, 20, 48); math.Abs(rep.Volume-want) > 0.002*want {
		t.Errorf("M8x1.25x20 volume %g, want %g within 0.2%%", rep.Volume, want)
	}
	if rep.Shells != 1 || rep.Genus != 0 {
		t.Errorf("M8: %d shells, genus %d; want one solid with no holes", rep.Shells, rep.Genus)
	}
	b := plain.Bounds()
	if math.Abs(b.Min.Y+10) > 1e-9 || math.Abs(b.Max.Y-10) > 1e-9 || b.Max.X > 4+1e-9 {
		t.Errorf("M8 bounds %+v, want Y -10..10 within the major radius 4", b)
	}

	chamfered, err := cadcore.ISOThread(cadcore.ISOThreadOptions{Diameter: 8, Pitch: 1.25, Length: 20, Chamfer: true, Segs: 48})
	if err != nil {
		t.Fatal(err)
	}
	if v := assertOpWatertight(t, "M8 chamfered", chamfered).Volume; v >= rep.Volume || v < 0.97*rep.Volume {
		t.Errorf("chamfered volume %g, want a little under %g", v, rep.Volume)
	}

	left, err := cadcore.ISOThread(cadcore.ISOThreadOptions{Diameter: 8, Pitch: 1.25, Length: 20, LeftHand: true, Segs: 48})
	if err != nil {
		t.Fatal(err)
	}
	if v := assertOpWatertight(t, "M8 left", left).Volume; math.Abs(v-rep.Volume) > 1e-9*rep.Volume {
		t.Errorf("left-hand volume %g, want the right-hand %g", v, rep.Volume)
	}
	// A left-hand thread is the mirror image, so it shares the volume but not the vertices.
	if sameVerts(left, plain) {
		t.Error("left-hand thread has the right-hand vertices")
	}
}

// sameVerts reports whether a and b have equal vertex sets, compared rounded.
func sameVerts(a, b *cadcore.PolyMesh) bool {
	seen := map[cadcore.Vec3]bool{}
	r := func(v cadcore.Vec3) cadcore.Vec3 {
		q := func(x float64) float64 { return math.Round(x*1e6)/1e6 + 0 }
		return cadcore.Vec3{X: q(v.X), Y: q(v.Y), Z: q(v.Z)}
	}
	for _, v := range a.Verts {
		seen[r(v)] = true
	}
	for _, v := range b.Verts {
		if !seen[r(v)] {
			return false
		}
	}
	return len(a.Verts) == len(b.Verts)
}

func TestISOThreadTapsANut(t *testing.T) {
	asm := mustCompile(t, `version: 1
units: mm
parts:
  - name: nut
    primitive: cylinder
    radius: 7.5
    height: 6.5
    segments: 6
    ops:
      - op: subtract
        part: {primitive: thread, size: 8, length: 6.5, internal: true}
`)
	nut := asm.Parts[0].Mesh
	nut.Transform(cadcore.Mat4Scale(cadcore.Vec3{X: 1000, Y: 1000, Z: 1000}))
	rep := assertOpWatertight(t, "nut", nut)
	hex := 6.5 * 6 * 7.5 * 7.5 * math.Sqrt(3) / 4
	rMaj, rMin := 4.0, 4-5*math.Sqrt(3)/2*1.25/8
	if lo, hi := hex-math.Pi*rMaj*rMaj*6.5, hex-math.Pi*rMin*rMin*6.5; rep.Volume <= lo || rep.Volume >= hi {
		t.Errorf("tapped nut volume %g, want between %g (bored to the major diameter) and %g (to the minor)", rep.Volume, lo, hi)
	}
	if rep.Genus != 1 {
		t.Errorf("tapped nut genus %d, want 1: one hole through", rep.Genus)
	}
}

func TestISOThreadDefaultsAndUnits(t *testing.T) {
	mm := mustCompile(t, "version: 1\nunits: mm\nparts:\n  - {primitive: thread, size: 8}\n").Parts[0].Mesh
	explicit := mustCompile(t, "version: 1\nunits: mm\nparts:\n  - {primitive: thread, size: 8, pitch: 1.25, length: 16, chamfer: true, segments: 48}\n").Parts[0].Mesh
	if !sameVerts(mm, explicit) {
		t.Error("M8 defaults are not pitch 1.25, length 16, chamfer, 48 segments")
	}
	// The coarse pitch is looked up by the size in millimetres, so an M8 written in metres builds the same thread; compiled meshes are in metres either way.
	m := mustCompile(t, "version: 1\nparts:\n  - {primitive: thread, size: 0.008}\n").Parts[0].Mesh
	got, want := assertOpWatertight(t, "M8 in metres", m).Volume, assertOpWatertight(t, "M8 in mm", mm).Volume
	if math.Abs(got-want) > 1e-6*want {
		t.Errorf("M8 in metres volume %g, want %g", got, want)
	}
	ax := mustCompile(t, "version: 1\nunits: mm\nparts:\n  - {primitive: thread, size: 8, axis: x}\n").Parts[0].Mesh.Bounds()
	if ax.Max.X-ax.Min.X < 0.0159 {
		t.Errorf("axis: x thread bounds %+v, want 16 long along X", ax)
	}
}

func TestThreadSchemaErrors(t *testing.T) {
	for _, c := range []struct{ part, want string }{
		{"{primitive: thread, size: 8, radius: 4}", "not radius"},
		{"{primitive: thread, length: 10}", "needs size"},
		{"{primitive: thread, size: 7.3}", "no ISO coarse pitch"},
		{"{primitive: thread, size: 8, pitch: 7}", "too coarse"},
		{"{primitive: text}", "text needs text"},
	} {
		_, ds := compileSrc(t, "version: 1\nunits: mm\nparts:\n  - "+c.part+"\n")
		if !diag.HasErrors(ds) || !strings.Contains(diagText(ds), c.want) {
			t.Errorf("%s: got %v, want an error containing %q", c.part, ds, c.want)
		}
	}
	for _, c := range []struct{ part, want string }{
		{"{primitive: thread, size: 8, hand: up}", "hand"},
		{"{primitive: text, text: a, font: comic}", "font"},
		{"{primitive: text, text: a, textAlign: middle}", "textAlign"},
	} {
		_, ds := cadcore.Parse("t.cad.yaml", []byte("version: 1\nparts:\n  - "+c.part+"\n"))
		if !diag.HasErrors(ds) || !strings.Contains(diagText(ds), c.want) {
			t.Errorf("%s: got %v, want a parse error naming %q", c.part, ds, c.want)
		}
	}
}

func diagText(ds []diag.Diagnostic) string {
	var b strings.Builder
	for _, d := range ds {
		b.WriteString(d.Field + ": " + d.Message + " " + d.Fix + "\n")
	}
	return b.String()
}

func TestTextIsWatertightAndEngraves(t *testing.T) {
	m, err := cadcore.Text(cadcore.TextOptions{Text: "Kiln M8 @&%", Size: 10, Depth: 2, Segs: 4})
	if err != nil {
		t.Fatal(err)
	}
	rep := assertOpWatertight(t, "text", m)
	// K i(2) l n M 8 @ & % (3): an i is a stem and a dot, a % two counters and a slash.
	if rep.Shells != 12 {
		t.Errorf("text has %d shells, want 12", rep.Shells)
	}
	o, err := cadcore.Text(cadcore.TextOptions{Text: "O", Size: 10, Depth: 1, Segs: 4})
	if err != nil {
		t.Fatal(err)
	}
	if r := assertOpWatertight(t, "O", o); r.Genus != 1 || r.Shells != 1 {
		t.Errorf("O: %d shells, genus %d; want one ring", r.Shells, r.Genus)
	}
	for _, c := range []struct {
		align  string
		lo, hi float64
	}{{"left", 0, math.Inf(1)}, {"right", math.Inf(-1), 0}} {
		tm, err := cadcore.Text(cadcore.TextOptions{Text: "Hi", Size: 1, Depth: 0.2, Align: c.align, Segs: 4})
		if err != nil {
			t.Fatal(err)
		}
		if b := tm.Bounds(); b.Min.X < c.lo-1e-9 || b.Max.X > c.hi+1e-9 {
			t.Errorf("textAlign %s: bounds %+v", c.align, b)
		}
	}

	asm := mustCompile(t, `version: 1
units: mm
parts:
  - name: plate
    primitive: box
    size: [60, 4, 20]
    ops:
      - op: subtract
        part: {primitive: text, text: KILN, size: 12, depth: 2, font: bold, move: [0, 2, 0]}
`)
	pm := asm.Parts[0].Mesh
	pm.Transform(cadcore.Mat4Scale(cadcore.Vec3{X: 1000, Y: 1000, Z: 1000}))
	plate := assertOpWatertight(t, "engraved plate", pm)
	if full := 60.0 * 4 * 20; plate.Volume >= full || plate.Volume < full-60*20 {
		t.Errorf("engraved plate volume %g, want under %g by less than the 1 mm deep text area", plate.Volume, full)
	}
	if _, ds := compileSrc(t, "version: 1\nparts:\n  - {primitive: text, text: \"a\\nb\"}\n"); !strings.Contains(diagText(ds), "one line") {
		t.Errorf("two-line text: got %v", ds)
	}
}

func TestRemeshMakesAnEvenWatertightSurface(t *testing.T) {
	asm := mustCompile(t, `version: 1
materials: {steel: {color: '#888888'}}
parts:
  - primitive: box
    size: [2, 1, 1]
    material: steel
    ops:
      - op: subtract
        part: {primitive: cylinder, radius: 0.3, height: 2}
      - {op: remesh, resolution: 48}
`)
	m := asm.Parts[0].Mesh
	rep := assertOpWatertight(t, "remeshed", m)
	want := 2 - math.Pi*0.09*1 // box less the bore, faceted 32 ways (within the voxel rounding below)
	if math.Abs(rep.Volume-want) > 0.04*want {
		t.Errorf("remeshed volume %g, want %g within 4%%", rep.Volume, want)
	}
	if rep.Genus != 1 {
		t.Errorf("remeshed genus %d, want the bore kept", rep.Genus)
	}
	for _, f := range m.Faces {
		if f.Tag != "remeshed" || !f.Smooth || f.Material != "steel" || len(f.Verts) != 3 {
			t.Fatalf("remeshed face %+v, want a smooth steel triangle tagged remeshed", f)
		}
	}
	if _, ds := compileSrc(t, "version: 1\nparts:\n  - {primitive: box, ops: [{op: remesh, resolution: 4}]}\n"); !strings.Contains(diagText(ds), "resolution must be") {
		t.Errorf("resolution 4: got %v", ds)
	}
}
