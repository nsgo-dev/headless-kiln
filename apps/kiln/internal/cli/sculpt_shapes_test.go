package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/game/pkg/gametest"
	"github.com/nsgo-dev/game/pkg/gltf"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore2"
)

// shapesSculpt is a mirrored head with lids and a jaw on a frame, and four shapes: a blink that grows the lids down over the eyes, a jaw that opens by turning its frame, one that changes the k of the first primitive, which blends into nothing, and a squint that turns the lids into the eyes.
const shapesSculpt = `version: 1
name: face
resolution: 48
smoothness: 0.02
color: '#d9b89c'
mirror: x
frames:
  - {name: jaw, pos: [0, 0.03, 0.02]}
primitives:
  - {name: head, shape: ellipsoid, pos: [0, 0.1, 0], radii: [0.1, 0.12, 0.11]}
  - {name: eye, shape: sphere, pos: [0.04, 0.13, 0.09], radius: 0.022, color: '#f4f4f0', k: 0.004}
  - {name: lid, shape: ellipsoid, pos: [0.04, 0.145, 0.088], rot: [-0.5, 0, 0], radii: [0.028, 0.012, 0.026], k: 0.004}
  - {name: chin, shape: ellipsoid, frame: jaw, pos: [0, -0.01, 0.06], radii: [0.06, 0.03, 0.045]}
shapes:
  - name: blink
    primitives:
      lid: {radii: [0.028, 0.03, 0.026], move: [0, -0.01, 0.003]}
  - name: jawOpen
    frames:
      jaw: {rot: [0.25, 0, 0]}
  - name: flat
    primitives:
      head: {k: 0.05}
  - name: squint
    primitives:
      lid: {rot: [0.4, 0, 0]}
`

// TestSculptShapes checks that kiln sculpt writes one morph target per shape, named, at weight 0 and aligned with every primitive's vertices, the same bytes twice; that it reports the shape that does nothing and the one that folds the mesh through itself; and that a scene drives the targets by name, from morphWeights and from a cutscene's morph.<name> keys, so the blink closes the rendered eyes.
func TestSculptShapes(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "face.sculpt.yaml")
	writeFile(t, in, shapesSculpt)
	names := []string{"blink", "jawOpen", "flat", "squint"}
	var outs [][]byte
	var sr sculptResult
	for run := range 2 {
		out := filepath.Join(dir, []string{"face.glb", "again.glb"}[run])
		code, stdout, stderr := runCapture(t, "sculpt", in, "-o", out, "-json")
		if code != ExitOK {
			t.Fatalf("kiln sculpt: exit %d, stdout=%s stderr=%s", code, stdout, stderr)
		}
		decodeOne(t, stdout, &sr)
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		outs = append(outs, data)
	}
	if !bytes.Equal(outs[0], outs[1]) {
		t.Error("two runs wrote different files")
	}
	var got []string
	for _, s := range sr.Shapes {
		got = append(got, s.Name)
	}
	if !slices.Equal(got, names) {
		t.Fatalf("shapes %v, want %v", got, names)
	}
	for i, s := range sr.Shapes {
		if moves := s.Vertices > 0; moves != (s.Name != "flat") {
			t.Errorf("shape %s moves %d vertices", s.Name, s.Vertices)
		}
		if s.Field != "shapes["+string(rune('0'+i))+"]" || s.Line == 0 {
			t.Errorf("shape %s is at %q line %d", s.Name, s.Field, s.Line)
		}
		if s.Unmatched != 0 {
			t.Errorf("shape %s leaves %d vertices off its surface", s.Name, s.Unmatched)
		}
	}
	codes := map[string]string{}
	for _, d := range sr.Diagnostics {
		if d.Severity != diag.Info {
			codes[d.Field] += d.Code
		}
	}
	if want := map[string]string{"shapes[2]": diag.CodeSculptShapeNoEffect, "shapes[3]": diag.CodeSculptShapeSelfIntersect}; !mapsEqual(codes, want) {
		t.Errorf("findings by field %v, want %v", codes, want)
	}

	doc, err := gltf.Load(outs[0], nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Meshes) != 1 {
		t.Fatalf("%d meshes, want 1", len(doc.Meshes))
	}
	mesh := &doc.Meshes[0]
	if tn := mesh.TargetNames(); !slices.Equal(tn, names) {
		t.Errorf("target names %v, want %v", tn, names)
	}
	if !slices.Equal(mesh.Weights, make([]float32, len(names))) {
		t.Errorf("default weights %v, want zeros", mesh.Weights)
	}
	moved := make([]int, len(names))
	for pi, p := range mesh.Primitives {
		if len(p.Targets) != len(names) {
			t.Fatalf("primitive %d has %d targets, want %d", pi, len(p.Targets), len(names))
		}
		for ti, tg := range p.Targets {
			if len(tg.Positions) != len(p.Positions) || len(tg.Normals) != len(p.Normals) {
				t.Fatalf("primitive %d target %s has %d position and %d normal deltas for %d vertices", pi, names[ti], len(tg.Positions), len(tg.Normals), len(p.Positions))
			}
			for _, d := range tg.Positions {
				if d.Len() > 0 {
					moved[ti]++
				}
			}
		}
	}
	if moved[0] == 0 || moved[1] == 0 || moved[2] != 0 {
		t.Errorf("vertices with a delta per target %v, want the blink and the jaw to move some and flat none", moved)
	}

	writeFile(t, filepath.Join(dir, "blink.animation.yaml"), "type: animation\nversion: 1\nlength: 1\ntracks:\n  - property: morph.blink\n    keys: [{time: 0, value: 0}, {time: 0.5, value: 1}, {time: 1, value: 0}]\n")
	writeFile(t, filepath.Join(dir, "blink.cutscene.yaml"), "version: 2\nkind: timeline\nscene: face.scene.yaml\nlength: 1s\ntracks:\n  - id: blink\n    kind: animation\n    target: face\n    clips:\n      - {start: 0s, duration: 1s, animation: blink.animation.yaml}\n")
	sceneYAML := func(weights string) string {
		return "version: 4\nname: Face\nlayers:\n  - name: main\n    objects:\n      - id: cam\n        \"y\": 0.13\n        posZ: 0.42\n        camera: {fov: 30, current: true}\n      - id: key\n        \"y\": 2\n        posZ: 2\n        rotX: -0.7\n        light: {kind: directional}\n      - id: face\n        model: face.glb\n" + weights
	}
	writeFile(t, filepath.Join(dir, "face.scene.yaml"), sceneYAML(""))
	sc, ds, err := sceneclothedit1.Load(filepath.Join(dir, "face.scene.yaml"), scenecore2.LoadOptions{})
	if err != nil || diag.HasErrors(ds) {
		t.Fatalf("load scene: %v %v", err, ds)
	}
	clip, ds, err := animimport.Load(filepath.Join(dir, "blink.cutscene.yaml"), sc, animimport.Options{FPS: 4})
	if err != nil || diag.HasErrors(ds) {
		t.Fatalf("load cutscene: %v %v", err, ds)
	}
	var weights []float32
	for _, d := range sc.Built.Drawables {
		if d.Object == "face" && slices.Equal(d.MorphTargetNames(), names) {
			for _, at := range []time.Duration{0, 500 * time.Millisecond} {
				clip.Pose(at)
				weights = append(weights, d.MorphWeights()[0])
			}
		}
	}
	if len(weights) != 2 || weights[0] != 0 || weights[1] < 0.99 {
		t.Errorf("blink weight at 0 s and 0.5 s %v, want 0 and 1", weights)
	}

	// A blink at full weight covers the eyes, which a render of the scene shows.
	render := func(name, weights string) string {
		writeFile(t, filepath.Join(dir, name+".scene.yaml"), sceneYAML(weights))
		out := filepath.Join(dir, name+".png")
		if code, stdout, stderr := runCapture(t, "render", filepath.Join(dir, name+".scene.yaml"), "-size", "64x36", "-device", "cpu", "-o", out); code != ExitOK {
			t.Fatalf("kiln render %s: exit %d\n%s\n%s", name, code, stdout, stderr)
		}
		return out
	}
	open := readPNG(t, render("open", ""))
	closed := readPNG(t, render("closed", "        morphWeights: {blink: 1}\n"))
	if bytes.Equal(open.Pix, closed.Pix) {
		t.Error("morphWeights {blink: 1} renders the same image as no weights")
	}
	golden := filepath.Join("testdata", "golden", "sculpt-shape-blink.png")
	if *update {
		if err := gametest.WritePNG(golden, closed); err != nil {
			t.Fatal(err)
		}
	}
	gametest.AssertGoldenTolerant(t, golden, closed, pixelTolerance)
}

func mapsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// TestSculptShapeErrors checks that a mistake in a shape is an error on the shape's own key.
func TestSculptShapeErrors(t *testing.T) {
	head := "version: 1\nresolution: 16\nframes:\n  - {name: jaw}\nprimitives:\n  - {name: head, shape: sphere, radius: 0.1}\n  - {name: dot, shape: sphere, op: paint, color: '#000000', radius: 0.02}\nshapes:\n"
	for _, c := range []struct {
		shapes, field, msg string
	}{
		{"  - {primitives: {head: {radius: 0.2}}}\n", "shapes[0]", "needs a name"},
		{"  - {name: a, primitives: {nose: {radius: 0.2}}}\n", "shapes[0].primitives.nose", "unknown primitive"},
		{"  - {name: a, primitives: {head: {radii: [1, 1, 1]}}}\n", "shapes[0].primitives.head.radii", "sphere's surface"},
		{"  - {name: a, primitives: {dot: {radius: 0.03}}}\n", "shapes[0].primitives.dot", "paint"},
		{"  - {name: a, primitives: {head: {}}}\n", "shapes[0].primitives.head", "changes nothing"},
		{"  - {name: a, frames: {neck: {rot: [1, 0, 0]}}}\n", "shapes[0].frames.neck", "unknown frame"},
		{"  - {name: a, frames: {jaw: {rot: [1, 0, 0], x: [1, 0, 0]}}}\n", "shapes[0].frames.jaw.rot", "both set"},
		{"  - {name: a, primitives: {head: {radius: 0.2}}}\n  - {name: a, primitives: {head: {radius: 0.3}}}\n", "shapes[1].name", "already named"},
		{"  - {name: a, primitives: {head: {radius: -1}}}\n", "shapes[0].primitives.head.radius", `with shape "a"`},
		{"  - {name: a}\n", "shapes[0]", "changes nothing"},
	} {
		dir := t.TempDir()
		in := filepath.Join(dir, "bad.sculpt.yaml")
		writeFile(t, in, head+c.shapes)
		_, stdout, _ := runCapture(t, "sculpt", in, "-o", filepath.Join(dir, "bad.glb"), "-json")
		var sr sculptResult
		decodeOne(t, stdout, &sr)
		if len(sr.Diagnostics) != 1 {
			t.Errorf("%q: diagnostics %v, want one error", c.shapes, sr.Diagnostics)
			continue
		}
		d := sr.Diagnostics[0]
		if d.Severity != diag.Error || d.Field != c.field || d.Line == 0 || !strings.Contains(d.Message, c.msg) {
			t.Errorf("%q: got %s (field %q, line %d), want an error on %s saying %q", c.shapes, d.Message, d.Field, d.Line, c.field, c.msg)
		}
	}
}
