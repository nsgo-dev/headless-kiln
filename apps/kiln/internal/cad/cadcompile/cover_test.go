package cadcompile

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
)

// covers are surfaces of every kind with what is laid on them, the cover last and the number of pieces it should come near to.
var covers = []struct {
	name, parts string
	pieces      int
}{
	{"a house of four walls", "{name: w, primitive: box, size: [4, 3, 3]}, {name: c, cover: {on: w, size: [.6, .25]}}", 288},
	{"a wall with an arched opening", "{name: w, primitive: box, size: [4, 3, .3], ops: [{op: subtract, part: {primitive: cylinder, axis: z, radius: .7, height: 1}}]}, {name: c, cover: {on: w, face: front, size: [.5, .2]}}", 110},
	{"a gable", "{name: w, primitive: extrude2d, profile: [[-2, 0], [2, 0], [2, 1], [0, 3], [-2, 1]], height: .3, dir: [0, 0, 1]}, {name: c, cover: {on: w, face: front, form: stone, size: .6}}", 50},
	{"an L-shaped plan", "{name: w, primitive: extrude2d, profile: [[0, 0], [4, 0], [4, 2], [2, 2], [2, 4], [0, 4]], height: 2}, {name: c, cover: {on: w, size: [.5, .2]}}", 330},
	{"a round tower", "{name: w, primitive: cylinder, radius: 1, height: 3, segments: 48}, {name: c, cover: {on: w, form: stone, size: [.5, .3]}}", 120},
	{"a cone", "{name: w, primitive: cone, radius: 1.5, radiusTop: .6, height: 2, segments: 48}, {name: c, cover: {on: w, form: shingle, size: [.3, .25]}}", 200},
	{"a tower with a door", "{name: w, primitive: cylinder, radius: 1, height: 3, segments: 48, ops: [{op: subtract, part: {primitive: box, size: [.7, 1.4, 2], move: [0, -.3, 1]}}]}, {name: c, cover: {on: w, size: [.4, .2]}}", 235},
	{"a roof with a chimney", "{name: w, primitive: box, size: [3, .1, 2], rotDeg: [0, 0, -40]}, {name: s, primitive: box, size: [.5, 3, .5]}, {name: c, cover: {on: w, form: shingle, size: .25, except: [s]}}", 112},
	{"a roof with flared eaves", "{name: w, primitive: loft, sections: [[[0, 1, 0], [1, .3, 0], [2, 0, 0], [2, .1, 0], [1, .4, 0], [0, 1.1, 0]], [[0, 1, -2], [1, .3, -2], [2, 0, -2], [2, .1, -2], [1, .4, -2], [0, 1.1, -2]]]}, {name: c, cover: {on: w, form: scale, size: .25}}", 95},
	{"a lying boiler", "{name: w, primitive: cylinder, axis: x, radius: 1, height: 4, segments: 48}, {name: c, cover: {on: w, form: plate, size: [1.6, 1]}}", 16},
	{"the staves of a barrel", "{name: w, primitive: revolve, profile: [[0, 0], [.8, 0], [.95, .6], [1, 1], [.95, 1.4], [.8, 2], [0, 2]], segments: 48}, {name: c, cover: {on: w, form: plank, size: [5, .4], along: x}}", 16},
	{"a floor of boards", "{name: w, primitive: box, size: [4, .1, 3]}, {name: c, cover: {on: w, form: plank, size: [1.5, .2], along: x}}", 45},
}

func compileCover(t *testing.T, parts string) []CompiledPart {
	t.Helper()
	asm := mustCompile(t, "version: 1\nmaterials: {a: {color: '#111111'}, b: {color: '#222222'}, c: {color: '#333333'}}\nparts: ["+parts+"]\n")
	if !asm.Watertight {
		t.Error("not watertight")
	}
	return slices.DeleteFunc(asm.Parts, func(p CompiledPart) bool { return !strings.HasPrefix(p.Name, "c_") })
}

// crossing lists the pairs of parts that reach into each other.
func crossing(parts []CompiledPart) (out []string) {
	bvh := make([]*cadcore.TriBVH, len(parts))
	for i := range parts {
		bvh[i] = cadcore.BuildMeshBVH(parts[i].Mesh)
	}
	for i := range parts {
		for k := i + 1; k < len(parts); k++ {
			a, b := parts[i].Bounds, parts[k].Bounds
			if a.Min.X > b.Max.X || b.Min.X > a.Max.X || a.Min.Y > b.Max.Y || b.Min.Y > a.Max.Y || a.Min.Z > b.Max.Z || b.Min.Z > a.Max.Z {
				continue
			}
			if s, d := cadcore.ClassifyPairBVH(parts[i].Mesh, parts[k].Mesh, bvh[i], bvh[k], 1e-6, 1e-5); s == cadcore.ContactIntersecting {
				out = append(out, fmt.Sprintf("%s and %s by %.3g", parts[i].Name, parts[k].Name, d))
			}
		}
	}
	return out
}

// TestCoverPiecesAreSolidAndApart lays every kind of cover: each piece is a closed solid, none reaches into another and there are about as many as the size asks for.
func TestCoverPiecesAreSolidAndApart(t *testing.T) {
	for _, c := range covers {
		t.Run(c.name, func(t *testing.T) {
			ps := compileCover(t, c.parts)
			if n := float64(len(ps)); n < .85*float64(c.pieces) || n > 1.15*float64(c.pieces) {
				t.Errorf("%d pieces, want about %d", len(ps), c.pieces)
			}
			if x := crossing(ps); len(x) > 0 {
				t.Errorf("%d pairs cross: %v", len(x), x[:min(len(x), 6)])
			}
		})
	}
}

// TestCoverLeavesOpeningsFree holds the pieces round an opening to its outline, and out of what except names.
func TestCoverLeavesOpeningsFree(t *testing.T) {
	for _, p := range compileCover(t, covers[1].parts) {
		for _, v := range p.Mesh.Verts {
			if math.Hypot(v.X, v.Y) < .7*math.Cos(math.Pi/32)-1e-6 {
				t.Fatalf("%s reaches into the opening at %v", p.Name, v)
			}
		}
	}
	for _, p := range compileCover(t, covers[7].parts) {
		for _, v := range p.Mesh.Verts {
			if max(math.Abs(v.X), math.Abs(v.Z)) < .25-1e-6 {
				t.Fatalf("%s reaches into the chimney at %v", p.Name, v)
			}
		}
	}
}

// TestCoverLeavesRevealsBare lays nothing on the walls of a window or inside a pipe unless asked for all sides.
func TestCoverLeavesRevealsBare(t *testing.T) {
	const wall = "{name: w, primitive: box, size: [4, 3, 1], ops: [{op: subtract, part: {primitive: box, size: [1, 1, 3]}}]}, {name: c, cover: {on: w%s}}"
	within := func(parts string, x, y float64) (n int) {
		for _, p := range compileCover(t, parts) {
			if c := p.Bounds.Center(); math.Abs(c.X) < x && math.Abs(c.Y) < y && math.Abs(c.Z) < .4 {
				n++
			}
		}
		return n
	}
	if n := within(fmt.Sprintf(wall, ""), .6, .6); n > 0 {
		t.Errorf("%d bricks inside the window", n)
	}
	if n := within(fmt.Sprintf(wall, ", face: all, size: .3"), .6, .6); n == 0 {
		t.Error("no bricks inside the window with face all")
	}
	for _, p := range compileCover(t, "{name: w, primitive: pipe, outerRadius: 1, innerRadius: .8, height: 2}, {name: c, cover: {on: w}}") {
		for _, v := range p.Mesh.Verts {
			if math.Hypot(v.X, v.Z) < .85 {
				t.Fatalf("%s lies inside the pipe", p.Name)
			}
		}
	}
}

// TestCoverCorners looks for the bricks that run through to the outside of a corner: each course has one there, of one wall and then of the other.
func TestCoverCorners(t *testing.T) {
	front := map[int]bool{}
	for _, p := range compileCover(t, "{name: w, primitive: box, size: [4, 2, 3]}, {name: c, cover: {on: w, size: [.5, .25], thickness: .1, jitter: 0}}") {
		if b := p.Bounds; b.Max.X > 2.05 && b.Max.Z > 1.55 {
			front[int(math.Round((b.Center().Y+1)*4-.5))] = b.Size().X > b.Size().Z
		}
	}
	if len(front) != 8 {
		t.Fatalf("%d of 8 courses fill the corner", len(front))
	}
	for r := range 7 {
		if front[r] == front[r+1] {
			t.Errorf("courses %d and %d run through in the same wall", r, r+1)
		}
	}
}

func TestCoverSeedMaterialsAndRivets(t *testing.T) {
	const wall = "{name: w, primitive: box, size: [4, 2, .5]}, {name: c, cover: {on: w, face: front, form: stone, materials: [a, b, c]%s}}"
	same := func(a, b []CompiledPart) bool {
		return slices.EqualFunc(a, b, func(p, q CompiledPart) bool {
			return p.Name == q.Name && p.Material == q.Material && slices.Equal(p.Mesh.Verts, q.Mesh.Verts)
		})
	}
	a := compileCover(t, fmt.Sprintf(wall, ""))
	if !same(a, compileCover(t, "{primitive: sphere}, "+fmt.Sprintf(wall, ""))) {
		t.Error("another part changes the pieces")
	}
	if same(a, compileCover(t, fmt.Sprintf(wall, ", seed: 4"))) {
		t.Error("another seed lays the same pieces")
	}
	seen := map[string]bool{}
	for _, p := range a {
		seen[p.Material] = true
	}
	if len(seen) != 3 {
		t.Errorf("drew %v", seen)
	}
	// Rivets follow the outline of every plate, one in each corner and the others evenly between.
	ps := compileCover(t, "{name: w, primitive: box, size: [4, 2, .5]}, {name: p, cover: {on: w, face: front, form: plate, size: [2, 2], gap: .02}}, {name: c, cover: {on: p, form: rivet, size: .1, gap: .2}}")
	if len(ps) < 40 || len(ps) > 52 || len(crossing(ps)) > 0 {
		t.Errorf("%d rivets on two plates of 2 by 2, %v cross", len(ps), crossing(ps))
	}
	for _, p := range ps {
		if p.Bounds.Max.Z < .27 || math.Abs(p.Bounds.Center().X) > 2 || math.Abs(p.Bounds.Center().Y) > 1 {
			t.Errorf("%s stands at %v", p.Name, p.Bounds)
		}
	}
}

func TestCoverErrors(t *testing.T) {
	for _, c := range []struct{ parts, says string }{
		{"{name: c, cover: {on: w}}", "not found"},
		{"{name: w, primitive: box}, {name: c, cover: {on: w, form: tile}}", "form must be one of"},
		{"{name: w, primitive: box}, {name: c, cover: {form: brick}}", "needs on"},
		{"{name: w, primitive: box}, {name: c, cover: {on: w, size: .001}}", "larger size"},
		{"{name: w, primitive: box}, {name: c, cover: {on: w, gap: 2}}", "leaves nothing"},
		{"{name: w, primitive: box}, {name: c, cover: {on: w, from: .5, to: .2}}", "of the way up"},
		{"{name: w, primitive: box}, {name: c, cover: {on: w, except: [door]}}", "not found"},
		{"{name: w, primitive: box}, {name: c, primitive: box, cover: {on: w}}", "only specify one"},
	} {
		doc, ds := cadcore.Parse("t.cad.yaml", []byte("version: 1\nparts: ["+c.parts+"]\n"))
		if len(ds) == 0 {
			_, ds = Compile(doc)
		}
		if !strings.Contains(diagText(ds), c.says) {
			t.Errorf("%s: want %q, got %s", c.parts, c.says, diagText(ds))
		}
	}
}
