package clitests6

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
)

// socketPartsInspect is what the tests here read from kiln inspect -json.
type socketPartsInspect struct {
	Diagnostics []diag.Diagnostic
	Scene       struct {
		WorldBounds struct{ Min, Max [3]float64 }
		Asset       struct{ Triangles int }
	}
}

func socketPartsRun(t *testing.T, args ...string) string {
	t.Helper()
	code, stdout, stderr := clitest1.RunCapture(t, args...)
	if code != clicore.ExitOK {
		t.Fatalf("%v: exit %d: %s%s", args, code, stdout, stderr)
	}
	return stdout
}

func inspectSocketParts(t *testing.T, file string) socketPartsInspect {
	t.Helper()
	var doc socketPartsInspect
	if err := json.Unmarshal([]byte(socketPartsRun(t, "inspect", file, "-json")), &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

// editSocketNode rewrites the node named name of the .glb file with edit.
func editSocketNode(t *testing.T, file, name string, edit func(node map[string]any)) {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	doc, bin, err := scenecore3.UnpackGLB(b)
	if err != nil {
		t.Fatal(err)
	}
	var nodes []map[string]any
	if err := json.Unmarshal(doc["nodes"], &nodes); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, n := range nodes {
		if n["name"] == name {
			edit(n)
			found = true
		}
	}
	if !found {
		t.Fatalf("%s has no node %q", file, name)
	}
	if doc["nodes"], err = json.Marshal(nodes); err != nil {
		t.Fatal(err)
	}
	js, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, scenecore1.PackGLB(js, bin), 0o600); err != nil {
		t.Fatal(err)
	}
}

// socketPartsFixture writes body.glb, a metre cube of 4 triangles standing on y=0 with a socket at (3, 2, 0) turned a quarter turn about +Z, and part.glb, 4 triangles from the origin to (0.1, 0.4, 0.1).
func socketPartsFixture(t *testing.T, dir string) (body, part string) {
	t.Helper()
	raw := clitest3.WriteSocketTestGLB(t, dir, "raw.glb", [3]float32{-0.5, 0, -0.5}, [3]float32{0.5, 1, 0.5}, false)
	part = clitest3.WriteSocketTestGLB(t, dir, "part.glb", [3]float32{0, 0, 0}, [3]float32{0.1, 0.4, 0.1}, false)
	body = filepath.Join(dir, "body.glb")
	socketPartsRun(t, "socket", "-add", "socket_hand_r:MeshNode:3,2,0:0,0,90", "-o", body, raw)
	return body, part
}

func writeSocketPartsFile(t *testing.T, dir, name, text string) string {
	t.Helper()
	file := filepath.Join(dir, name)
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

// TestSocketPartsDrawn attaches a part to a socket with each command that hangs geometry from a chosen node and reads the result back: NSGo Game draws nothing at or below a socket node, so the part must hang beside it, where the socket is.
func TestSocketPartsDrawn(t *testing.T) {
	dir := t.TempDir()
	body, _ := socketPartsFixture(t, dir)
	kitbash := writeSocketPartsFile(t, dir, "weapon.kitbash.yaml", `slots:
  - name: body
    options: [{file: body.glb}]
  - name: weapon
    attachTo: body
    attachFace: socket:socket_hand_r
    offset: [0, 0.5, 0]
    options: [{file: part.glb}]
`)
	assembly := writeSocketPartsFile(t, dir, "weapon.assembly.yaml", `version: 1
name: weapon
parts:
  - {id: body, model: body.glb}
  - {id: weapon, model: part.glb, attachTo: socket_hand_r, pos: [0, 0.5, 0]}
`)
	for _, c := range []struct {
		name   string
		extras any
		// max is the largest corner of the part, whose +Y is world -X on the socket.
		max [3]float64
	}{
		{"plain", nil, [3]float64{2.5, 2.1, 0.1}},
		{"offset", map[string]any{"socket": map[string]any{"offset": []float64{0, 1, 2}}}, [3]float64{1.5, 2.1, 2.1}},
		{"scale", map[string]any{"socket": map[string]any{"scale": []float64{1, 2, 1}}}, [3]float64{2, 2.1, 0.1}},
		// The written file does not carry extras, so a node that only they keep from being a socket is one by name there.
		{"not a socket", map[string]any{"socket": false}, [3]float64{2.5, 2.1, 0.1}},
	} {
		editSocketNode(t, body, "socket_hand_r", func(n map[string]any) {
			delete(n, "extras")
			if c.extras != nil {
				n["extras"] = c.extras
			}
		})
		for _, args := range [][]string{{"kitbash", kitbash}, {"assemble", assembly}} {
			t.Run(c.name+"/"+args[0], func(t *testing.T) {
				out := filepath.Join(dir, "out.glb")
				socketPartsRun(t, args[0], "-o", out, args[1])
				got := inspectSocketParts(t, out)
				if got.Scene.Asset.Triangles != 8 {
					t.Fatalf("%d triangles are drawn, want the body's 4 and the part's 4", got.Scene.Asset.Triangles)
				}
				if len(got.Diagnostics) != 0 {
					t.Errorf("diagnostics on the output: %+v", got.Diagnostics)
				}
				b := got.Scene.WorldBounds
				lo, hi := [3]float64{-0.5, 0, -0.5}, [3]float64{c.max[0], c.max[1], max(0.5, c.max[2])}
				for k := range 3 {
					if math.Abs(b.Min[k]-lo[k]) > 1e-3 || math.Abs(b.Max[k]-hi[k]) > 1e-3 {
						t.Fatalf("bounds %v, want %v to %v", b, lo, hi)
					}
				}
			})
		}
	}
}

// TestSocketNamedPartsDrawn names the parts themselves as sockets are named: the node a command writes round a part must not make a socket of it.
func TestSocketNamedPartsDrawn(t *testing.T) {
	dir := t.TempDir()
	_, part := socketPartsFixture(t, dir)
	wrench := clitest3.WriteSocketTestGLB(t, dir, "socket_wrench.glb", [3]float32{0, 0, 0}, [3]float32{0.1, 0.4, 0.1}, false)
	kitbash := writeSocketPartsFile(t, dir, "lamp.kitbash.yaml", `slots:
  - name: socket_base
    options: [{file: body.glb}]
  - name: lamp-socket
    attachTo: socket_base
    options: [{file: part.glb}]
`)
	assembly := writeSocketPartsFile(t, dir, "lamp.assembly.yaml", `version: 1
name: lamp
parts:
  - {id: socket_base, model: body.glb}
  - {id: lamp-socket, model: part.glb, attachTo: socket_base}
`)
	for _, args := range [][]string{{"kitbash", kitbash}, {"assemble", assembly}, {"merge", "-keep-parts", wrench, part}} {
		out := filepath.Join(dir, "out.glb")
		socketPartsRun(t, append([]string{args[0], "-o", out}, args[1:]...)...)
		if got := inspectSocketParts(t, out); got.Scene.Asset.Triangles != 8 {
			t.Errorf("%s: %d triangles are drawn, want 8", args[0], got.Scene.Asset.Triangles)
		}
	}
}

// TestSocketMeshesReported reads a model in which another tool put a mesh on a socket.
func TestSocketMeshesReported(t *testing.T) {
	dir := t.TempDir()
	body, _ := socketPartsFixture(t, dir)
	if got := inspectSocketParts(t, body); len(got.Diagnostics) != 0 {
		t.Fatalf("diagnostics on a model whose socket is empty: %+v", got.Diagnostics)
	}
	editSocketNode(t, body, "MeshNode", func(n map[string]any) { n["name"] = "SOCKET_Blade" })
	code, stdout, stderr := clitest1.RunCapture(t, "inspect", body)
	if out := stdout + stderr; code != clicore.ExitOK || !strings.Contains(out, "warning model-dropped-content") || !strings.Contains(out, "SOCKET_Blade") {
		t.Errorf("exit %d, want a warning naming the socket:\n%s", code, out)
	}
}

// TestConvertSocketNames converts geometry named like a socket: an .obj or .stl, which has no sockets, is written with names that draw, and a format whose empties may be sockets keeps the name and warns.
func TestConvertSocketNames(t *testing.T) {
	dir := t.TempDir()
	convert := func(in string) (string, string) {
		out := filepath.Join(dir, "out.glb")
		code, stdout, stderr := clitest1.RunCapture(t, "convert", in, "-o", out)
		if code != clicore.ExitOK {
			t.Fatalf("convert %s: exit %d: %s%s", in, code, stdout, stderr)
		}
		return out, stdout + stderr
	}

	obj := writeSocketPartsFile(t, dir, "plates.obj", `v 0 0 0
v 1 0 0
v 0 1 0
v 0 0 1
o socket_plate
f 1 2 3
o socket-plate
f 1 2 4
g lamp-socket
f 1 3 4
o other
f 2 3 4
`)
	unnamed := writeSocketPartsFile(t, dir, "socket_corner.obj", "v 0 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3\n")
	stl := writeSocketPartsFile(t, dir, "SOCKET_Blade.stl", `solid blade
facet normal 0 0 1
outer loop
vertex 0 0 0
vertex 1 0 0
vertex 0 1 0
endloop
endfacet
endsolid blade
`)
	for _, c := range []struct {
		in    string
		tris  int
		names []string
	}{
		{obj, 4, []string{"socket-plate_2", "socket-plate", "lamp_socket", "other"}},
		{unnamed, 1, []string{"socket-corner"}},
		{stl, 1, []string{"SOCKET-Blade"}},
	} {
		out, log := convert(c.in)
		if got := inspectSocketParts(t, out); got.Scene.Asset.Triangles != c.tris || strings.Contains(log, "model-dropped-content") {
			t.Errorf("%s: %d triangles are drawn, want %d:\n%s", filepath.Base(c.in), got.Scene.Asset.Triangles, c.tris, log)
		}
		for _, name := range c.names {
			editSocketNode(t, out, name, func(map[string]any) {})
		}
	}

	// kiln exports no undrawn mesh, so the name, of the same length, is changed in the files it wrote.
	blade := clitest3.WriteSocketTestGLB(t, dir, "blade.glb", [3]float32{0, 0, 0}, [3]float32{0.1, 0.4, 0.1}, false)
	editSocketNode(t, blade, "MeshNode", func(n map[string]any) { n["name"] = "PARTXX_Blade" })
	for _, ext := range []string{".fbx", ".dae", ".usda", ".glb"} {
		in := filepath.Join(dir, "in"+ext)
		socketPartsRun(t, "export", blade, "-o", in)
		data, err := os.ReadFile(in)
		if err != nil {
			t.Fatal(err)
		}
		if _, log := convert(in); strings.Contains(log, "model-dropped-content") {
			t.Errorf("%s: a warning without a socket:\n%s", ext, log)
		}
		if err := os.WriteFile(in, bytes.ReplaceAll(data, []byte("PARTXX_"), []byte("SOCKET_")), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, log := convert(in); strings.Count(log, "warning model-dropped-content") != 1 || !strings.Contains(log, "SOCKET_Blade") {
			t.Errorf("%s: want one warning naming the socket:\n%s", ext, log)
		}
	}
}
