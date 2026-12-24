package clitests12

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// vbakeScene writes a scene with no sky and no ambient light, so only the objects' own lights reach them, and returns its path.
func vbakeScene(t *testing.T, objects string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "vb.scene.yaml")
	src := "version: 4\nname: VB\nenvironment:\n  ambientIntensity: 0\nlayers:\n  - name: main\n    objects:\n" + objects
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

const vbakeGround = `      - id: ground
        scaleX: 6
        scaleZ: 6
        mesh: plane
`

// vbakeSun is a directional light tilted theta radians from straight down toward -Z.
func vbakeSun(theta float64) string {
	return fmt.Sprintf("      - id: sun\n        \"y\": 5\n        rotX: %g\n        light:\n          kind: directional\n          intensity: 1\n", -(math.Pi/2 - theta))
}

func runVbake(t *testing.T, args ...string) clitexpack.VbakeResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run(append([]string{"vbake"}, append(args, "-json")...), nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("vbake %v exit=%d stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
	}
	var res clitexpack.VbakeResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
	}
	return res
}

type vbakeVertex struct {
	pos [3]float64
	c   [4]float64
}

// vbakeColored loads a baked GLB and returns the world position and COLOR_0 of every vertex of the parts that have colors.
func vbakeColored(t *testing.T, path string) []vbakeVertex {
	t.Helper()
	sc, ds, err := climesh.LoadMeshInput(path)
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("load %s: %v %v", path, err, ds)
	}
	var out []vbakeVertex
	for _, d := range sc.Built.Drawables {
		for pi, p := range d.Parts {
			if len(p.VertexColors) == 0 {
				continue
			}
			m, world := d.PosedMesh(pi)
			for i, pos := range m.Positions {
				w := world.TransformPoint(pos)
				c := p.VertexColors[i]
				out = append(out, vbakeVertex{[3]float64{float64(w.X), float64(w.Y), float64(w.Z)}, [4]float64{float64(c.X), float64(c.Y), float64(c.Z), float64(c.W)}})
			}
		}
	}
	if len(out) == 0 {
		t.Fatalf("%s has no vertex colors", path)
	}
	return out
}

// vbakeMean averages the red channel over the vertices keep accepts.
func vbakeMean(t *testing.T, vs []vbakeVertex, keep func(p [3]float64) bool) float64 {
	t.Helper()
	sum, n := 0.0, 0
	for _, v := range vs {
		if keep(v.pos) {
			sum += v.c[0]
			n++
		}
	}
	if n == 0 {
		t.Fatal("no vertex in region")
	}
	return sum / float64(n)
}

func TestVbakeDirectFollowsCosine(t *testing.T) {
	for _, deg := range []float64{0, 60} {
		theta := deg * math.Pi / 180
		in := vbakeScene(t, vbakeGround+vbakeSun(theta))
		out := filepath.Join(t.TempDir(), "o.glb")
		rep := runVbake(t, in, "-type", "diffuse", "-o", out)
		if rep.Lights != 1 || rep.Objects != 1 {
			t.Fatalf("lights %d objects %d, want 1 and 1", rep.Lights, rep.Objects)
		}
		want := math.Cos(theta) / math.Pi
		for _, v := range vbakeColored(t, out) {
			for ch := range 3 {
				if math.Abs(v.c[ch]-want) > 0.005 {
					t.Fatalf("theta %g: vertex %v channel %d = %.4f, want cos/pi = %.4f", deg, v.pos, ch, v.c[ch], want)
				}
			}
		}
	}
}

func TestVbakeShadowUnderBox(t *testing.T) {
	in := vbakeScene(t, vbakeGround+vbakeSun(0)+"      - id: crate\n        \"y\": 1.5\n        mesh: box\n")
	out := filepath.Join(t.TempDir(), "o.glb")
	rep := runVbake(t, in, "-type", "shadow", "-objects", "ground", "-subdivide-max-edge", "0.25", "-o", out)
	if rep.SubdividedParts != 1 || rep.AddedVertices == 0 {
		t.Fatalf("subdivided %d parts adding %d vertices, want the ground split", rep.SubdividedParts, rep.AddedVertices)
	}
	vs := vbakeColored(t, out)
	under := vbakeMean(t, vs, func(p [3]float64) bool { return math.Abs(p[0]) < 0.4 && math.Abs(p[2]) < 0.4 })
	open := vbakeMean(t, vs, func(p [3]float64) bool { return math.Abs(p[0]) > 1 || math.Abs(p[2]) > 1 })
	if under != 0 || open != 1 {
		t.Fatalf("shadow under the box %.3f and in the open %.3f, want 0 and 1", under, open)
	}
}

// vbakeWall is a wall standing on the ground along Z at x = -1.
const vbakeWall = `      - id: wall
        x: -1.1
        "y": 1
        scaleX: 0.2
        scaleY: 2
        scaleZ: 6
        mesh: box
`

func TestVbakeAOCornerDarkerThanOpenFloor(t *testing.T) {
	in := vbakeScene(t, vbakeGround+vbakeWall)
	out := filepath.Join(t.TempDir(), "o.glb")
	runVbake(t, in, "-type", "ao", "-distance", "1", "-samples", "128", "-objects", "ground", "-subdivide-max-edge", "0.5", "-o", out)
	vs := vbakeColored(t, out)
	corner := vbakeMean(t, vs, func(p [3]float64) bool { return p[0] < -0.9 && p[0] > -1.0 && math.Abs(p[2]) < 2 })
	open := vbakeMean(t, vs, func(p [3]float64) bool { return p[0] > 1.5 && math.Abs(p[2]) < 2 })
	if open < 0.99 || corner > open-0.15 {
		t.Fatalf("AO at the corner %.3f, on the open floor %.3f; want the corner clearly darker and the open floor unoccluded", corner, open)
	}
}

func TestVbakeIndirectBouncesOffWall(t *testing.T) {
	// A sun low from +X lights the wall's face, which bounces light onto the floor beside it.
	in := vbakeScene(t, vbakeGround+vbakeWall+"      - id: sun\n        \"y\": 5\n        rotX: -0.6\n        rotY: 1.5708\n        light:\n          kind: directional\n          intensity: 2\n")
	dir := t.TempDir()
	near := func(p [3]float64) bool { return p[0] < -0.9 && p[0] > -1.0 && math.Abs(p[2]) < 2 }
	far := func(p [3]float64) bool { return p[0] > 2.5 && math.Abs(p[2]) < 2 }
	b0 := filepath.Join(dir, "b0.glb")
	runVbake(t, in, "-type", "indirect", "-bounces", "0", "-objects", "ground", "-subdivide-max-edge", "0.5", "-o", b0)
	if m := vbakeMean(t, vbakeColored(t, b0), near); m != 0 {
		t.Fatalf("indirect with -bounces 0 = %.4f, want 0", m)
	}
	b1 := filepath.Join(dir, "b1.glb")
	runVbake(t, in, "-type", "indirect", "-bounces", "2", "-samples", "128", "-objects", "ground", "-subdivide-max-edge", "0.5", "-o", b1)
	vs := vbakeColored(t, b1)
	if n, f := vbakeMean(t, vs, near), vbakeMean(t, vs, far); n < 0.02 || n < 2*f {
		t.Fatalf("indirect beside the lit wall %.4f, far from it %.4f; want the wall to bounce light onto the floor", n, f)
	}
}

func TestVbakeMultiplyAndAttr(t *testing.T) {
	in := vbakeScene(t, vbakeGround+vbakeWall+vbakeSun(0.5))
	dir := t.TempDir()
	lit := filepath.Join(dir, "lit.glb")
	runVbake(t, in, "-type", "direct", "-objects", "ground", "-subdivide-max-edge", "0.5", "-o", lit)
	ao := filepath.Join(dir, "ao.glb")
	runVbake(t, lit, "-type", "ao", "-distance", "1", "-o", ao)
	mul := filepath.Join(dir, "mul.glb")
	runVbake(t, lit, "-type", "ao", "-distance", "1", "-mode", "multiply", "-o", mul)
	a, b, c := vbakeColored(t, lit), vbakeColored(t, ao), vbakeColored(t, mul)
	// The re-baked files color the wall too, after the ground's vertices.
	if len(b) < len(a) || len(c) != len(b) {
		t.Fatalf("vertex counts %d %d %d", len(a), len(b), len(c))
	}
	darker := 0
	for i := range a {
		want := a[i].c[0] * b[i].c[0]
		if math.Abs(c[i].c[0]-want) > 1e-5 || c[i].c[3] != a[i].c[3] {
			t.Fatalf("vertex %v: multiply %.5f (alpha %g), want %.5f x %.5f = %.5f (alpha %g)", a[i].pos, c[i].c[0], c[i].c[3], a[i].c[0], b[i].c[0], want, a[i].c[3])
		}
		if c[i].c[0] < a[i].c[0]-0.01 {
			darker++
		}
	}
	if darker == 0 {
		t.Fatal("multiplying by AO darkened no vertex")
	}

	attr := filepath.Join(dir, "attr.glb")
	rep := runVbake(t, lit, "-type", "ao", "-distance", "1", "-attr", "_LIGHT", "-o", attr)
	if rep.Primitives == 0 || rep.Attr != "_LIGHT" {
		t.Fatalf("attr: %d primitives, attr %q", rep.Primitives, rep.Attr)
	}
	raw, err := os.ReadFile(attr)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(raw, []byte(`"_LIGHT"`)) {
		t.Fatal("output has no _LIGHT attribute")
	}
	kept := vbakeColored(t, attr)
	if len(kept) != len(a) {
		t.Fatalf("-attr colored %d vertices, want the %d it was given", len(kept), len(a))
	}
	for i := range kept {
		if kept[i].c != a[i].c {
			t.Fatalf("-attr changed COLOR_0 at %v: %v, want %v", a[i].pos, kept[i].c, a[i].c)
		}
	}
	// NSGo Game loads the attribute back on every baked vertex, holding the AO the same bake writes into COLOR_0.
	sc, ds, err := climesh.LoadMeshInput(attr)
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("load %s: %v %v", attr, err, ds)
	}
	var light [][4]float64
	for _, d := range sc.Built.Drawables {
		for _, p := range d.Parts {
			at, ok := p.Mesh.Custom["_LIGHT"]
			if !ok || at.Components != 4 || len(at.Data) != 4*len(p.Mesh.Positions) {
				t.Fatalf("part of %s: _LIGHT %+v, want a VEC4 per vertex", d.Object, at)
			}
			for v := range p.Mesh.Positions {
				light = append(light, [4]float64{float64(at.Data[4*v]), float64(at.Data[4*v+1]), float64(at.Data[4*v+2]), float64(at.Data[4*v+3])})
			}
		}
	}
	if len(light) != len(b) {
		t.Fatalf("_LIGHT on %d vertices, the AO bake colors %d", len(light), len(b))
	}
	for i := range b {
		if math.Abs(light[i][0]-b[i].c[0]) > 1e-3 || math.Abs(light[i][1]-b[i].c[1]) > 1e-3 || math.Abs(light[i][2]-b[i].c[2]) > 1e-3 || light[i][3] != 1 {
			t.Fatalf("vertex %v: _LIGHT %v, COLOR_0 bake %v", b[i].pos, light[i], b[i].c)
		}
	}

	// A further color set fills the sets below it with white, as glTF numbers them without gaps.
	set2 := filepath.Join(dir, "set2.glb")
	runVbake(t, lit, "-type", "ao", "-distance", "1", "-attr", "COLOR_2", "-o", set2)
	data, err := os.ReadFile(set2)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	for mi, m := range doc.Meshes {
		for pi, p := range m.Primitives {
			if len(p.Colors) != 3 {
				t.Fatalf("mesh %d primitive %d has %d color sets, want COLOR_0 to COLOR_2", mi, pi, len(p.Colors))
			}
			for _, c := range p.Colors[1] {
				if c != (math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}) {
					t.Fatalf("mesh %d primitive %d COLOR_1 %v, want white", mi, pi, c)
				}
			}
		}
	}
}

func TestVbakeDeterministicAndConverges(t *testing.T) {
	in := vbakeScene(t, vbakeGround+vbakeWall)
	dir := t.TempDir()
	bake := func(name string, samples int, seed int) []vbakeVertex {
		out := filepath.Join(dir, name)
		runVbake(t, in, "-type", "ao", "-distance", "1.5", "-objects", "ground", "-subdivide-max-edge", "0.5", "-samples", fmt.Sprint(samples), "-seed", fmt.Sprint(seed), "-o", out)
		return vbakeColored(t, out)
	}
	a1 := bake("a1.glb", 8, 1)
	again := filepath.Join(dir, "again.glb")
	runVbake(t, in, "-type", "ao", "-distance", "1.5", "-objects", "ground", "-subdivide-max-edge", "0.5", "-samples", "8", "-seed", "1", "-o", again)
	x, _ := os.ReadFile(filepath.Join(dir, "a1.glb"))
	y, _ := os.ReadFile(again)
	if !bytes.Equal(x, y) {
		t.Fatal("same seed baked different files")
	}
	spread := func(p, q []vbakeVertex) float64 {
		s := 0.0
		for i := range p {
			s += (p[i].c[0] - q[i].c[0]) * (p[i].c[0] - q[i].c[0])
		}
		return s / float64(len(p))
	}
	low := spread(a1, bake("a2.glb", 8, 2))
	high := spread(bake("b1.glb", 256, 1), bake("b2.glb", 256, 2))
	if low == 0 {
		t.Fatal("different seeds baked the same values")
	}
	if high > low/8 {
		t.Fatalf("seed-to-seed variance %.5f at 256 samples, %.5f at 8; want it to fall with the sample count", high, low)
	}
}

func TestVbakeUsageErrors(t *testing.T) {
	in := vbakeScene(t, vbakeGround+vbakeSun(0))
	out := filepath.Join(t.TempDir(), "o.glb")
	cases := []struct {
		args []string
		want string
	}{
		{[]string{in}, "needs -o"},
		{[]string{in, "-o", "o.png"}, "must end with .glb"},
		{[]string{"-o", out}, "one scene or model file"},
		{[]string{in, "-o", out, "-type", "glossy"}, "unknown type"},
		{[]string{in, "-o", out, "-mode", "screen"}, "unknown mode"},
		{[]string{in, "-o", out, "-samples", "0"}, "-samples must be between"},
		{[]string{in, "-o", out, "-bounces", "17"}, "-bounces must be between"},
		{[]string{in, "-o", out, "-type", "ao", "-distance", "-1"}, "-distance must be"},
		{[]string{in, "-o", out, "-distance", "1"}, "-type ao only"},
		{[]string{in, "-o", out, "-subdivide-max-edge", "-0.5"}, "-subdivide-max-edge must be"},
		{[]string{in, "-o", out, "-albedo"}, "-albedo applies"},
		{[]string{in, "-o", out, "-attr", "LIGHT"}, "underscore"},
		{[]string{in, "-o", out, "-attr", "COLOR_0"}, "COLOR_0 is the default"},
		{[]string{in, "-o", out, "-attr", "_L", "-mode", "multiply"}, "drop -attr"},
		{[]string{in, "-o", out, "-objects", "[x"}, "bad object pattern"},
	}
	for _, c := range cases {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run(append([]string{"vbake"}, c.args...), nil, &stdout, &stderr)
		if code != clicore.ExitUsage || !strings.Contains(stderr.String(), c.want) {
			t.Errorf("vbake %v: exit %d, stderr %q; want usage error containing %q", c.args, code, stderr.String(), c.want)
		}
	}
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"vbake", in, "-o", out, "-objects", "nosuch"}, nil, &stdout, &stderr); code == clicore.ExitOK || !strings.Contains(stderr.String(), "no visible object matches") {
		t.Errorf("unknown -objects: exit %d, stderr %q", code, stderr.String())
	}
}
