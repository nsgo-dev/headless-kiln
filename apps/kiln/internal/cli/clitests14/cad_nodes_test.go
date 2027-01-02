package clitests14

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/partnodes"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// nodesCAD is a box with a lid on a hinge, a pair of feet, and a wheel lying on its side with three pegs on it.
const nodesCAD = `version: 1
units: mm
materials:
  walnut_wood: {color: '#5a3a22', roughness: 0.6}
  steel: {color: '#b8bcc0', metallic: 1, roughness: 0.3}
parts:
  - {name: base, primitive: box, size: [100, 20, 60], move: [0, 14, 0], material: walnut_wood}
  - name: lid
    move: [0, 24, 0]
    pivot: [0, 0, -30]
    parts:
      - {name: plate, primitive: box, size: [100, 4, 60], move: [0, 2, 0], material: walnut_wood}
      - {name: knob, primitive: cylinder, radius: 4, height: 8, move: [0, 7, 24], material: steel}
      - {name: rim, primitive: box, size: [90, 3, 4], move: [0, 5, 0], material: walnut_wood}
  - {name: foot, primitive: box, size: [8, 4, 50], move: [40, 2, 0], material: steel, pattern: {kind: mirror, axis: x}}
  - name: wheel
    move: [60, 14, 0]
    rotDeg: [0, 0, -90]
    parts:
      - {name: disc, primitive: cylinder, radius: 12, height: 4, material: steel}
      - {name: peg, primitive: box, size: [2, 6, 2], move: [8, 4, 0], material: walnut_wood, pattern: {kind: radial, axis: y, count: 3}}
motion:
  seconds: 2
  tracks:
    - {part: lid, turn: -x, by: 80}
    - {part: wheel, spin: y}
    - {part: peg_*, bob: y, by: 2, times: 2, phase: each}
`

// glbFile is the JSON of a .glb with its binary chunk.
type glbFile struct {
	Nodes []struct {
		Name                  string
		Children              []int
		Mesh                  *int
		Translation, Rotation []float64
		Extras                map[string]json.RawMessage
	}
	Meshes     []struct{ Primitives []map[string]any }
	Animations []struct {
		Name     string
		Channels []struct {
			Sampler int
			Target  struct {
				Node int
				Path string
			}
		}
		Samplers []struct{ Input, Output int }
	}
	Accessors []struct {
		BufferView, ByteOffset, Count int
		Type                          string
	}
	BufferViews []struct{ ByteOffset int }
	bin         []byte
}

func readNodesGLB(t *testing.T, path string) *glbFile {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	n := binary.LittleEndian.Uint32(raw[12:])
	f := &glbFile{bin: raw[20+n+8:]}
	if err := json.Unmarshal(raw[20:20+n], f); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *glbFile) floats(i, width int) [][]float64 {
	a := f.Accessors[i]
	at := f.BufferViews[a.BufferView].ByteOffset + a.ByteOffset
	out := make([][]float64, a.Count)
	for k := range out {
		for range width {
			out[k] = append(out[k], float64(math.Float32frombits(binary.LittleEndian.Uint32(f.bin[at:]))))
			at += 4
		}
	}
	return out
}

func (f *glbFile) node(t *testing.T, name string) int {
	t.Helper()
	for i, n := range f.Nodes {
		if n.Name == name {
			return i
		}
	}
	t.Fatalf("there is no node %s", name)
	return -1
}

// worldTriangle is a triangle with its material, its corners and the normal at the first.
type worldTriangle struct {
	material string
	at       [4]math3d.Vec3
}

func worldTriangles(t *testing.T, path string) []worldTriangle {
	t.Helper()
	sc, ds, _, err := clibakemaps.LoadBakeInput(path)
	if err != nil || len(ds) > 0 {
		t.Fatal(err, ds)
	}
	var out []worldTriangle
	for _, d := range sc.Built.Drawables {
		var jm []math3d.Mat4
		for i := range d.Parts {
			p := &d.Parts[i]
			pos := scenecore6.PartWorldPositions(d, i, &jm)
			for k := 0; k+2 < len(p.Mesh.Indices); k += 3 {
				a, b, c := p.Mesh.Indices[k], p.Mesh.Indices[k+1], p.Mesh.Indices[k+2]
				out = append(out, worldTriangle{p.SourceMaterialName(), [4]math3d.Vec3{pos[a], pos[b], pos[c], p.Mesh.Normals[a]}})
			}
		}
	}
	return out
}

// sameTriangles reports whether a and b have the same triangles in any order, to a micrometre.
func sameTriangles(a, b []worldTriangle) bool {
	b = slices.Clone(b)
	for _, t := range a {
		k := slices.IndexFunc(b, func(u worldTriangle) bool {
			for i := range t.at {
				if t.at[i].Sub(u.at[i]).Len() > 1e-6 {
					return false
				}
			}
			return t.material == u.material
		})
		if k < 0 {
			return false
		}
		b[k] = b[len(b)-1]
		b = b[:len(b)-1]
	}
	return len(b) == 0
}

func TestCADNodes(t *testing.T) {
	dir := t.TempDir()
	src, grouped, single := filepath.Join(dir, "box.cad.yaml"), filepath.Join(dir, "box.glb"), filepath.Join(dir, "parts.glb")
	if err := os.WriteFile(src, []byte(nodesCAD), 0o644); err != nil {
		t.Fatal(err)
	}
	c, out, errOut := clitest3.RunCLIForTest(t, "cad", src, "-o", grouped)
	if c != 0 || !strings.Contains(out, "10 parts, 8 nodes, 8 draw calls") {
		t.Fatalf("kiln cad: %d %s %s, want 10 parts in 8 nodes with 8 draw calls", c, out, errOut)
	}
	if c, out, errOut := clitest3.RunCLIForTest(t, "cad", src, "-parts", "-o", single); c != 0 {
		t.Fatal(out, errOut)
	}
	if a, b := worldTriangles(t, grouped), worldTriangles(t, single); !sameTriangles(a, b) {
		t.Errorf("the grouped file has other triangles than the one of single parts: %d and %d", len(a), len(b))
	}

	f := readNodesGLB(t, grouped)
	for _, want := range []struct {
		name       string
		at         [3]float64
		primitives int
		parts      string
	}{
		{"base", [3]float64{0, 0.014, 0}, 1, ""},
		{"lid", [3]float64{0, 0.024, -0.03}, 2, "lid.plate lid.knob lid.rim"},
		{"foot", [3]float64{0, 0.002, 0}, 1, "foot_0 foot_1"},
		{"wheel", [3]float64{0.06, 0.014, 0}, 1, "wheel.disc"},
	} {
		n := f.Nodes[f.node(t, want.name)]
		at := n.Translation
		if at == nil {
			at = []float64{0, 0, 0}
		}
		for a := range at {
			if math.Abs(at[a]-want.at[a]) > 1e-6 {
				t.Errorf("%s stands at %v, want %v", want.name, at, want.at)
				break
			}
		}
		if n.Mesh == nil || len(f.Meshes[*n.Mesh].Primitives) != want.primitives {
			t.Errorf("%s has not %d primitives", want.name, want.primitives)
		}
		var inside []partnodes.Part
		if raw := n.Extras[partnodes.PartsKey]; raw != nil {
			if err := json.Unmarshal(raw, &inside); err != nil {
				t.Fatal(err)
			}
		}
		var names []string
		for _, p := range inside {
			names = append(names, p.Name)
		}
		if got := strings.Join(names, " "); got != want.parts {
			t.Errorf("%s names the parts %q in it, want %q", want.name, got, want.parts)
		}
	}

	// The clip, in the file as it is handed over and in the one of single parts.
	for _, path := range []string{grouped, single} {
		f := readNodesGLB(t, path)
		if len(f.Animations) != 1 || f.Animations[0].Name != "play" || len(f.Animations[0].Channels) != 5 {
			t.Fatalf("%s: animations %+v, want one called play with 5 channels", path, f.Animations)
		}
		a := f.Animations[0]
		tracks := map[string][][]float64{}
		for _, ch := range a.Channels {
			width := 4
			if ch.Target.Path == "translation" {
				width = 3
			}
			tracks[f.Nodes[ch.Target.Node].Name+" "+ch.Target.Path] = f.floats(a.Samplers[ch.Sampler].Output, width)
		}
		lid := tracks["lid rotation"]
		if lid == nil {
			t.Fatalf("%s: tracks %v, none of them turns the lid", path, tracks)
		}
		far := 0.0
		for _, q := range lid {
			far = min(far, 2*math.Atan2(q[0], q[3])*180/math.Pi)
		}
		if math.Abs(far+80) > 1e-3 || lid[len(lid)-1][3] < 1-1e-6 {
			t.Errorf("%s: the lid turns to %.3f degrees about x and ends at %v, want -80 and back", path, far, lid[len(lid)-1])
		}
		// The wheel lies with its own y along x.
		if q := tracks["wheel rotation"][1]; q[0] < 0.1 || math.Abs(q[1]) > 1e-6 || math.Abs(q[2]) > 1e-6 {
			t.Errorf("%s: the wheel turns by %v, want about its axis, which lies along x", path, q)
		}
		rest := f.Nodes[f.node(t, "peg_1")].Translation
		for k, p := range tracks["peg_1 translation"] {
			if math.Abs(p[1]-rest[1]) > 1e-7 || math.Abs(p[2]-rest[2]) > 1e-7 || math.Abs(p[0]-rest[0]) > 0.002+1e-7 {
				t.Errorf("%s: peg_1 is at %v at key %d, want 2 mm at most along x from %v", path, p, k, rest)
				break
			}
		}
	}

	// Who works on the delivered file still finds the parts.
	c, out, errOut = clitest3.RunCLIForTest(t, "parts", "list", grouped)
	if c != 0 || !strings.Contains(out, "in it: lid.knob") {
		t.Errorf("kiln parts list does not name lid.knob: %s%s", out, errOut)
	}
	c, out, errOut = clitest3.RunCLIForTest(t, "parts", "filter", grouped, "-keep", "lid.knob,base", "-o", filepath.Join(dir, "f.glb"))
	if c != 0 || !strings.Contains(out+errOut, "kiln cad -parts") {
		t.Errorf("kiln parts filter does not say how to keep lid.knob apart: %s%s", out, errOut)
	}
	c, out, errOut = clitest3.RunCLIForTest(t, "review", grouped, "-size", "48", "-at", "lid.knob", "-at", "nothing", "-o", filepath.Join(dir, "r.png"))
	if c != 0 || strings.Contains(out+errOut, "-at lid.knob") || !strings.Contains(out+errOut, "-at nothing") {
		t.Errorf("kiln review -at lid.knob of the delivered file: %d %s%s", c, out, errOut)
	}
	delivered := filepath.Join(dir, "d.glb")
	c, out, errOut = clitest3.RunCLIForTest(t, "review", src, "-size", "48", "-glb", delivered, "-o", filepath.Join(dir, "r.png"))
	if c != 0 || !strings.Contains(out, "10 parts in 8 nodes, 8 draw calls") {
		t.Errorf("kiln review -glb: %d %s%s", c, out, errOut)
	}
	if f := readNodesGLB(t, delivered); len(f.Nodes) != 8 || len(f.Animations) != 1 {
		t.Errorf("kiln review -glb wrote %d nodes and %d clips, want 8 and 1", len(f.Nodes), len(f.Animations))
	}
}

func TestMotionMistakes(t *testing.T) {
	for _, tc := range []struct{ motion, want string }{
		{"{tracks: [{part: lod, spin: y}]}", "no part is called lod; there are base, lid"},
		{"{tracks: [{part: lid, spin: y, by: 3}]}", "a spin takes turns"},
		{"{tracks: [{part: lid, swing: y}]}", "a swing needs by: how far, in degrees"},
		{"{tracks: [{part: lid, by: 3}]}", "a track needs how the part moves"},
		{"{tracks: [{part: lid, spin: up}]}", "spin takes an axis of the part"},
		{"{tracks: [{part: lid, spin: y, turns: 1.5}]}", "does not end where it began"},
		{"{seconds: 3, tracks: [{part: lid, turn: x, by: 90, at: [0, 2]}]}", "needs as long to come back"},
		{"{tracks: [{part: lid, spin: y}, {part: lid, turn: x, by: 9}]}", "lid is turned by two tracks"},
		{"{track: [{part: lid, spin: y}]}", "unknown motion key"},
	} {
		src := filepath.Join(t.TempDir(), "m.cad.yaml")
		body, _, _ := strings.Cut(nodesCAD, "motion:")
		if err := os.WriteFile(src, []byte(body+"motion: "+tc.motion+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, out, errOut := clitest3.RunCLIForTest(t, "check", src); !strings.Contains(out+errOut, tc.want) {
			t.Errorf("motion: %s says %s%s, want %q", tc.motion, out, errOut, tc.want)
		}
	}
}

func TestAssemblyMotion(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) string {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	write("box.cad.yaml", nodesCAD)
	head := "version: 1\nparams: {rounds: 3}\nparts:\n  - {id: stand, cad: box.cad.yaml}\n  - {id: top, cad: box.cad.yaml, pos: [0, 0.1, 0], rot: [0, 0, 1.5707963267948966]}\n"
	src, glb := write("a.assembly.yaml", head+"motion: {name: go, seconds: 2, tracks: [{part: top, spin: y, turns: rounds}, {part: top, bob: x, by: 0.01}]}\n"), filepath.Join(dir, "a.glb")
	c, out, errOut := clitest3.RunCLIForTest(t, "assemble", src, "-o", glb)
	if c != 0 || !strings.Contains(out+errOut, "the motion in this file is left out") {
		t.Fatalf("kiln assemble: %d %s%s", c, out, errOut)
	}
	f := readNodesGLB(t, glb)
	if len(f.Animations) != 1 || f.Animations[0].Name != "go" || len(f.Animations[0].Channels) != 2 {
		t.Fatalf("animations %+v, want go with two channels", f.Animations)
	}
	top := f.node(t, "top")
	a := f.Animations[0]
	for _, ch := range a.Channels {
		if ch.Target.Node != top {
			t.Errorf("a track moves %s, want top", f.Nodes[ch.Target.Node].Name)
		}
		if ch.Target.Path != "translation" {
			if n := len(f.floats(a.Samplers[ch.Sampler].Output, 4)); n != 37 {
				t.Errorf("three turns have %d keys, want 37", n)
			}
			continue
		}
		// Its own x points up.
		for _, p := range f.floats(a.Samplers[ch.Sampler].Output, 3) {
			if math.Abs(p[0]) > 1e-6 || math.Abs(p[1]-0.1) > 0.01+1e-6 {
				t.Errorf("top is at %v, want 1 cm at most up and down from 0.1", p)
				break
			}
		}
	}
	for motion, want := range map[string]string{
		"[{tracks: [{part: tap, spin: y}]}]":            `no part is called "tap"; there are stand, top`,
		"{tracks: [{part: top, slide: y}]}":             "a slide needs by",
		"{tracks: [{part: top, spin: y, angle: 3}]}":    "angle",
		"[{tracks: [{part: top, spin: y}]}, {name: b}]": "motion[1] needs tracks",
	} {
		if c, out, errOut := clitest3.RunCLIForTest(t, "assemble", write("b.assembly.yaml", head+"motion: "+motion+"\n"), "-o", filepath.Join(dir, "b.glb")); c == 0 || !strings.Contains(out+errOut, want) {
			t.Errorf("motion: %s says %d %s%s, want %q", motion, c, out, errOut, want)
		}
	}
}

// A finding on the delivered file names the parts that a node was made of.
func TestFindingInsideNode(t *testing.T) {
	dir := t.TempDir()
	src, glb := filepath.Join(dir, "lid.cad.yaml"), filepath.Join(dir, "lid.glb")
	if err := os.WriteFile(src, []byte(`version: 1
units: mm
materials: [{name: red, color: "#a03020"}, {name: blue, color: "#2040a0"}]
parts:
  - name: lid
    parts:
      - {name: plate, primitive: box, size: [60, 4, 40], material: red}
      - {name: badge, primitive: box, size: [20, 4, 10], material: blue}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if c, out, errOut := clitest3.RunCLIForTest(t, "cad", src, "-o", glb); c != 0 {
		t.Fatal(out, errOut)
	}
	_, out, errOut := clitest3.RunCLIForTest(t, "check", glb)
	if !strings.Contains(out+errOut, "the parts there are lid.badge, lid.plate") {
		t.Errorf("kiln check: %s %s, want it to name badge and plate", out, errOut)
	}
}
