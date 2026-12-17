package cli

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
)

const rigidDropScene = `version: 4
name: Drop
layers:
  - name: main
    objects:
      - id: floor
        "y": -0.1
        scaleX: 4
        scaleY: 0.2
        scaleZ: 4
        mesh: box
      - id: crate
        "y": 2
        rotX: 0.3
        rotZ: 0.2
        mesh: box
`

func runRigidbody(t *testing.T, args ...string) rigidbodyResult {
	t.Helper()
	code, stdout, stderr := runCapture(t, append([]string{"rigidbody", "-json"}, args...)...)
	if code != ExitOK {
		t.Fatalf("rigidbody exited %d: %s %s", code, stderr, stdout)
	}
	var doc rigidbodyResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("decode: %v\n%s", err, stdout)
	}
	return doc
}

func rigidClip(t *testing.T, path, name string) (*gltf.Document, *gltf.Animation) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := range doc.Animations {
		if doc.Animations[i].Name == name {
			return doc, &doc.Animations[i]
		}
	}
	t.Fatalf("%s has no clip %q", path, name)
	return nil, nil
}

func TestRigidbodyDropRestsOnPassiveGround(t *testing.T) {
	dir := t.TempDir()
	scenePath := filepath.Join(dir, "drop.scene.yaml")
	writeFile(t, scenePath, rigidDropScene)
	bodies := filepath.Join(dir, "bodies.yaml")
	writeFile(t, bodies, "bodies:\n  - match: floor\n    type: passive\n    shape: box\n")
	out := filepath.Join(dir, "drop.glb")

	doc := runRigidbody(t, scenePath, "-bodies", bodies, "-frames", "72", "-o", out)
	if doc.Active != 1 || doc.Passive != 1 || doc.Keys != 73 {
		t.Fatalf("want 1 active, 1 passive and 73 keys, got %+v", doc)
	}
	var crate, floor = doc.Bodies[1], doc.Bodies[0]
	if crate.Name != "crate" || floor.Name != "floor" || floor.Keyed || !crate.Keyed {
		t.Fatalf("unexpected bodies %+v", doc.Bodies)
	}
	if !crate.Sleeping || doc.SettledAt <= 0 {
		t.Fatalf("crate should be asleep on the floor: %+v settled %d", crate, doc.SettledAt)
	}
	// A unit cube resting on the floor's top face at y=0 has its centre at 0.5, upright to within the tolerance.
	if math.Abs(crate.End[1]-0.5) > 0.01 {
		t.Fatalf("crate rests at y=%v, want 0.5 (no penetration, no hover)", crate.End[1])
	}

	gdoc, clip := rigidClip(t, out, "rigidbody")
	if len(clip.Channels) != 2 {
		t.Fatalf("want translation and rotation of the crate only, got %d channels", len(clip.Channels))
	}
	for _, ch := range clip.Channels {
		if name := gdoc.Nodes[ch.TargetNode].Name; name != "crate" {
			t.Fatalf("passive or other node %q is keyed", name)
		}
		if len(ch.Times) != 73 {
			t.Fatalf("want 73 keys, got %d", len(ch.Times))
		}
	}
	if d := clip.Duration; math.Abs(float64(d)-3) > 1e-4 {
		t.Fatalf("72 frames at 24 fps last 3 s, got %v", d)
	}
}

func TestRigidbodyDeterministicAndDecimated(t *testing.T) {
	dir := t.TempDir()
	scenePath := filepath.Join(dir, "drop.scene.yaml")
	writeFile(t, scenePath, rigidDropScene)
	bodies := filepath.Join(dir, "bodies.json")
	writeFile(t, bodies, `{"bodies": [{"match": "floor", "type": "passive"}, {"match": "cr*", "shape": "box", "angularVelocity": [0, 3, 0]}]}`)
	a, b := filepath.Join(dir, "a.glb"), filepath.Join(dir, "b.glb")
	runRigidbody(t, scenePath, "-bodies", bodies, "-frames", "48", "-o", a)
	runRigidbody(t, scenePath, "-bodies", bodies, "-frames", "48", "-o", b)
	ra, _ := os.ReadFile(a)
	rb, _ := os.ReadFile(b)
	if !bytes.Equal(ra, rb) {
		t.Fatal("two runs wrote different bytes")
	}

	d := filepath.Join(dir, "d.glb")
	doc := runRigidbody(t, scenePath, "-bodies", bodies, "-frames", "48", "-decimate", "0.001", "-o", d)
	if doc.Decimated == nil || doc.Decimated.OutputKeyframes >= doc.Decimated.OriginalKeyframes {
		t.Fatalf("decimation kept every key: %+v", doc.Decimated)
	}
	if _, err := os.Stat(d); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".rigidbody-") {
			t.Fatalf("temporary file %s left behind", e.Name())
		}
	}
}

func TestRigidbodyGLBInputKeepsClipsAndDrivesAnimatedPassive(t *testing.T) {
	dir := t.TempDir()
	scenePath := filepath.Join(dir, "drop.scene.yaml")
	writeFile(t, scenePath, rigidDropScene)
	first := filepath.Join(dir, "first.glb")
	runRigidbody(t, scenePath, "-bodies", writeRigidBodies(t, dir, "bodies:\n  - match: floor\n    type: passive\n"), "-frames", "24", "-o", first)

	// The crate's baked fall now drives it as an animated passive body; the floor drops onto the -ground plane.
	second := filepath.Join(dir, "second.glb")
	doc := runRigidbody(t, first, "-bodies", writeRigidBodies(t, dir, "bodies:\n  - match: crate\n    type: passive\n    animated: true\n"),
		"-source-clip", "rigidbody", "-clip", "again", "-ground", "-ground-y", "-1", "-frames", "24", "-o", second)
	if doc.Active != 1 || doc.Passive != 1 {
		t.Fatalf("want floor active and crate passive, got %+v", doc.Bodies)
	}
	gdoc, clip := rigidClip(t, second, "again")
	for _, ch := range clip.Channels {
		if gdoc.Nodes[ch.TargetNode].Name != "floor" {
			t.Fatalf("animated passive crate must not be keyed in the baked clip")
		}
	}
	rigidClip(t, second, "rigidbody")

	code, _, stderr := runCapture(t, "rigidbody", first, "-clip", "rigidbody", "-frames", "2", "-o", filepath.Join(dir, "dup.glb"))
	if code == ExitOK || !strings.Contains(stderr, "already has a clip") {
		t.Fatalf("want a clip name clash to fail, got %d %s", code, stderr)
	}
}

func writeRigidBodies(t *testing.T, dir, content string) string {
	t.Helper()
	f, err := os.CreateTemp(dir, "bodies-*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(content); err != nil {
		t.Fatal(err)
	}
	f.Close()
	return f.Name()
}

func TestRigidbodyUsageErrors(t *testing.T) {
	dir := t.TempDir()
	scenePath := filepath.Join(dir, "drop.scene.yaml")
	writeFile(t, scenePath, rigidDropScene)
	bad := writeRigidBodies(t, dir, "bodies:\n  - match: crate\n    type: floppy\n")
	for _, args := range [][]string{
		{"rigidbody"},
		{"rigidbody", scenePath, scenePath},
		{"rigidbody", scenePath, "-type", "ghost"},
		{"rigidbody", scenePath, "-shape", "cone"},
		{"rigidbody", scenePath, "-shape", "mesh"},
		{"rigidbody", scenePath, "-mass", "0"},
		{"rigidbody", scenePath, "-bounciness", "1.5"},
		{"rigidbody", scenePath, "-linear-damping", "-0.1"},
		{"rigidbody", scenePath, "-frames", "0"},
		{"rigidbody", scenePath, "-substeps", "0"},
		{"rigidbody", scenePath, "-solver-iterations", "0"},
		{"rigidbody", scenePath, "-fps", "0"},
		{"rigidbody", scenePath, "-gravity", "0,-9.81"},
		{"rigidbody", scenePath, "-explode", "0,0,0"},
		{"rigidbody", scenePath, "-force", "3"},
		{"rigidbody", scenePath, "-decimate", "-1"},
		{"rigidbody", scenePath, "-o", filepath.Join(dir, "x.obj")},
		{"rigidbody", scenePath, "-bodies", bad},
		{"rigidbody", scenePath, "-collections", "0"},
		{"rigidbody", scenePath, "-collections", "1,x"},
	} {
		if code, _, _ := runCapture(t, args...); code != ExitUsage {
			t.Errorf("%v: want exit %d, got %d", args, ExitUsage, code)
		}
	}
}

func TestRigidbodyCollectionsAndCompoundFlags(t *testing.T) {
	dir := t.TempDir()
	scenePath := filepath.Join(dir, "drop.scene.yaml")
	writeFile(t, scenePath, rigidDropScene)
	bodies := writeRigidBodies(t, dir, "bodies:\n  - match: floor\n    type: passive\n    collections: [3]\n")
	doc := runRigidbody(t, scenePath, "-bodies", bodies, "-collections", "2", "-shape", "compound", "-ground", "-ground-y", "-2", "-frames", "60", "-o", filepath.Join(dir, "out.glb"))
	for _, b := range doc.Bodies {
		if b.Name != "crate" {
			continue
		}
		// In collection 2 the crate misses the floor in collection 3 and lands on the ground below it.
		if b.Shape != "compound" || b.Pieces != 1 || len(b.Collections) != 1 || b.Collections[0] != 2 || math.Abs(b.End[1]+1.5) > 0.05 {
			t.Fatalf("want a one-piece compound crate in collection 2 resting on the ground at y -1.5, got %+v", b)
		}
		return
	}
	t.Fatalf("no crate in %+v", doc.Bodies)
}
