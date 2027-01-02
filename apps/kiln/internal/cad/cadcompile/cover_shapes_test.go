package cadcompile

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// TestCoverLeaningRoof shingles a lofted roof whose ridge climbs to one end, so a line straight up a slope runs into its gables: every shingle is a solid of its own, and the rows reach both gables.
func TestCoverLeaningRoof(t *testing.T) {
	asm, ds := compileFinished(t, `version: 1
parts:
  - name: roof
    primitive: loft
    sections:
      - [[-0.7, 0.735, 0.78], [-0.37, 1.105, 0.78], [0, 1.795, 0.78], [0.37, 1.105, 0.78], [0.7, 0.735, 0.78], [0.68, 0.665, 0.78], [0.35, 1.025, 0.78], [0, 1.685, 0.78], [-0.35, 1.025, 0.78], [-0.68, 0.665, 0.78]]
      - [[-0.7, 0.7, 0.3], [-0.37, 1.07, 0.3], [0, 1.66, 0.3], [0.37, 1.07, 0.3], [0.7, 0.7, 0.3], [0.68, 0.63, 0.3], [0.35, 0.99, 0.3], [0, 1.55, 0.3], [-0.35, 0.99, 0.3], [-0.68, 0.63, 0.3]]
  - {name: shingles, cover: {on: roof, form: scale, size: [.17, .14], thickness: .022}}
`)
	if diag.HasErrors(ds) {
		t.Fatal(ds)
	}
	// The rows at the ridge and at the eaves come as near to either gable.
	for _, band := range [][2]float64{{.6, .95}, {1.5, 1.9}} {
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, p := range asm.Parts[1:] {
			if y := p.Bounds.Center().Y; y > band[0] && y < band[1] {
				lo, hi = min(lo, p.Bounds.Min.Z), max(hi, p.Bounds.Max.Z)
			}
		}
		if lo > .33 || hi < .75 || lo < .25 || hi > .83 {
			t.Errorf("the shingles between %v up reach from %.3f to %.3f, want 0.3 to 0.78", band, lo, hi)
		}
	}
}

// TestCoverWaitsForParts covers a board round a pipe the file declares after it and keeps the file's order.
func TestCoverWaitsForParts(t *testing.T) {
	src := `version: 1
parts:
  - {name: board, primitive: box, size: [1, .05, 1]}
  - {name: tiles, cover: {on: board, form: shingle, face: top, size: [.2, .2], except: [pipe]}}
  - {name: pipe, primitive: cylinder, radius: .1, height: .5}
`
	late, ds := compileFinished(t, src)
	if diag.HasErrors(ds) {
		t.Fatal(ds)
	}
	if last := late.Parts[len(late.Parts)-1].Name; late.Parts[0].Name != "board" || last != "pipe" {
		t.Errorf("the parts run from %q to %q", late.Parts[0].Name, last)
	}
	lines := strings.Split(strings.TrimSpace(src), "\n")
	lines[3], lines[4] = lines[4], lines[3]
	early, _ := compileFinished(t, strings.Join(lines, "\n"))
	if math.Abs(late.Volume-early.Volume) > 1e-12 || len(late.Parts) != len(early.Parts) {
		t.Errorf("declared after the cover the pipe leaves %d parts of %g, before it %d of %g", len(late.Parts), late.Volume, len(early.Parts), early.Volume)
	}
	doc, _ := cadcore.Parse("t.cad.yaml", []byte(strings.Replace(src, "[pipe]", "[duct]", 1)))
	if _, ds := Compile(doc); !slices.ContainsFunc(ds, func(d diag.Diagnostic) bool {
		return d.Code == diag.CodeCADRef && strings.Contains(d.Message, `"duct"`)
	}) {
		t.Errorf("a cover round a part that is not there: %v", ds)
	}
}

// TestSweepEasesHook sweeps a rod along a smooth path whose end hooks round more tightly than the rod is thick: it comes out as one solid along that path, and a rod three times as thick comes with a warning that names the bend.
func TestSweepEasesHook(t *testing.T) {
	src := `version: 1
parts:
  - {name: bar, primitive: sweep, radius: .009, segments: 12, path: {smooth: [[0, 0, 0], [0, .5, 0], [.01, .86, 0], [.025, .95, 0], [.05, .93, 0], [.045, .88, 0]]}}
`
	asm, ds := compileFinished(t, src)
	if diag.HasErrors(ds) {
		t.Fatal(ds)
	}
	b := asm.Parts[0].Bounds
	if b.Max.X < .05 || b.Max.Y < .945 || b.Max.Y > .965 {
		t.Errorf("the hook is gone: bounds %+v", b)
	}
	doc, _ := cadcore.Parse("t.cad.yaml", []byte(strings.Replace(src, ".009", ".03", 1)))
	_, ds = Compile(doc)
	if i := slices.IndexFunc(ds, func(d diag.Diagnostic) bool { return d.Code == diag.CodeCADGeometry }); i < 0 || ds[i].Severity != diag.Warning || !strings.Contains(ds[i].Fix, "turns within a radius") {
		t.Errorf("a rod too thick for its hook: %v", ds)
	}
}

// TestCoverRoundAnOpeningAtTheRim lays bricks on a dome whose door reaches its foot: the courses run level round the axis, clear of the door, and as high beside it as behind.
func TestCoverRoundAnOpeningAtTheRim(t *testing.T) {
	asm, ds := compileFinished(t, `version: 1
parts:
  - name: shell
    primitive: revolve
    profile: [[0, 0], [.62, 0], [.6, .2], [.5, .4], [.32, .54], [0, .6]]
    ops:
      - {op: subtract, part: {primitive: extrude2d, profile: [[-.25, -.18], [.25, -.18], [.25, .05], [.2, .13], [.12, .17], [0, .18], [-.12, .17], [-.2, .13], [-.25, .05]], height: 1, dir: [0, 0, 1], move: [0, .179, .3]}}
  - {name: bricks, cover: {on: shell, size: [.16, .075], jitter: 0}}
`)
	if diag.HasErrors(ds) {
		t.Fatal(ds)
	}
	lowest := 0
	for _, p := range asm.Parts[1:] {
		for _, v := range p.Mesh.Verts {
			if v.Z > .3 && math.Abs(v.X) < .245 && v.Y < .22 {
				t.Fatalf("%s reaches into the door at %v", p.Name, v)
			}
		}
		if b := p.Bounds; b.Min.Y < .01 {
			lowest++
			if b.Max.Y > .1 {
				t.Errorf("%s in the lowest course reaches from %.3f to %.3f", p.Name, b.Min.Y, b.Max.Y)
			}
		}
	}
	// 3.9 m round less the door, in bricks of 0.16.
	if lowest < 18 || lowest > 25 {
		t.Errorf("%d bricks in the lowest course", lowest)
	}
}

// TestCoverBelliedBody lays scales on a body that bellies out: they go round its side from below to above, not only over the small end, and a ball is refused with a word of what can cover one.
func TestCoverBelliedBody(t *testing.T) {
	asm, ds := compileFinished(t, `version: 1
parts:
  - {name: egg, primitive: revolve, segments: 64, profile: {smooth: [[.03, 0], [.075, .05], [.09, .11], [.07, .18], [.02, .22]]}}
  - {name: scales, cover: {on: egg, form: scale, size: [.05, .04], thickness: .003}}
`)
	if diag.HasErrors(ds) {
		t.Fatal(ds)
	}
	box := cadcore.EmptyBBox()
	for _, p := range asm.Parts[1:] {
		box.ExpandBox(p.Bounds)
	}
	if box.Min.Y > .02 || box.Max.Y < .2 || len(asm.Parts) < 40 {
		t.Errorf("%d scales from %g to %g up a body of 0.22", len(asm.Parts)-1, box.Min.Y, box.Max.Y)
	}
	doc, _ := cadcore.Parse("t.cad.yaml", []byte("version: 1\nparts:\n  - {name: ball, primitive: sphere, radius: .2}\n  - {name: plates, cover: {on: ball, form: plate}}\n"))
	if _, ds := Compile(doc); len(ds) != 1 || !strings.Contains(ds[0].Message, ".sculpt.yaml") {
		t.Errorf("a cover on a ball: %v", ds)
	}
}
