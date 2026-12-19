package cli

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore2"
)

// levelSceneYAML repeats a crate model eleven times, two of them in a turned and scaled group, tints one, gives a twelfth another material, and adds spheres, an arrayed box, lights and colliders.
const levelSceneYAML = `version: 4
name: yard
layers:
  - name: main
    objects:
      - id: crate_a
        model: models/crate.glb
        x: 1
        posZ: 2
        components:
          body3d: {version: 1, kind: static}
          collider3d: {version: 1, shape: box, width: 1, height: 1.5, depth: 1, offsetY: 0.75}
      - id: crate_b
        model: models/crate.glb
        x: -2.5
        rotY: 0.7
        scaleX: 1.5
      - id: crate_c
        model: models/crate.glb
        x: 3
        posZ: -1
        rotX: 0.2
        rotZ: -0.4
      - id: crate_d
        model: models/crate.glb
        posZ: 4.25
      - id: crate_e
        model: models/crate.glb
        x: -4
        posZ: -3
        rotY: 3.1
      - id: crate_f
        model: models/crate.glb
        x: 5
        y: 0.5
      - id: crate_g
        model: models/crate.glb
        x: -1
        posZ: -5
        scaleY: 0.5
      - id: crate_h
        model: models/crate.glb
        x: 2
        posZ: 6
        rotY: -1.2
        tint: "#ff3030"
      - id: crate_red
        model: models/crate.glb
        material: materials/red.material.yaml
        x: 6
        posZ: 6
      - id: shelf
        x: -6
        y: 1
        rotY: 0.5
        scaleX: 2
        scaleY: 2
        scaleZ: 2
        children:
          - id: crate_i
            model: models/crate.glb
            x: 0.5
            rotZ: 0.3
            scaleZ: 0.75
          - id: crate_j
            model: models/crate.glb
            x: -0.5
            posZ: 0.25
          - id: ball_b
            mesh: sphere
            y: 1
            scaleX: 0.4
            scaleY: 0.4
            scaleZ: 0.4
      - id: crate_k
        model: models/crate.glb
        x: 7
        posZ: -7
      - id: ball_a
        mesh: sphere
        x: 0.5
        y: 2
        posZ: -2
        scaleX: 0.5
        scaleY: 0.5
        scaleZ: 0.5
        components:
          body3d: {version: 1, kind: dynamic, mass: 3}
          collider3d: {version: 1, shape: sphere, radius: 0.5}
      - id: fence
        mesh: box
        x: -3
        posZ: 8
        scaleX: 2
        scaleY: 0.2
        scaleZ: 0.2
        array:
          count: 3
          offset: [2.5, 0, 0]
      - id: sun
        rotX: -0.9
        rotY: 0.4
        light: {kind: directional, color: "#fff4e0", intensity: 2, shadows: true}
      - id: lamp
        x: 1
        y: 3
        light: {kind: point, color: "#ffcc88", intensity: 4, range: 9}
      - id: spot
        x: -2
        y: 4
        posZ: 1
        rotX: -1.2
        light: {kind: spot, intensity: 5, range: 12, innerCone: 15, outerCone: 30}
      - id: panel
        x: 0
        y: 5
        rotX: -1.5708
        light: {kind: area, intensity: 3, range: 6, size: [2, 1]}
`

func writeLevelScene(t *testing.T) (string, *sceneclothedit1.Scene) {
	t.Helper()
	dir := t.TempDir()
	writeTestInstancerPropGLB(t, filepath.Join(dir, "models", "crate.glb"))
	if err := os.MkdirAll(filepath.Join(dir, "materials"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "materials", "red.material.yaml"), []byte("type: material\nversion: 1\nname: Red\nbaseColor: '#ff3030'\nroughness: 0.6\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "yard.scene.yaml")
	if err := os.WriteFile(path, []byte(levelSceneYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	sc, ds, err := sceneclothedit1.Load(path, scenecore2.LoadOptions{})
	if err != nil {
		t.Fatalf("load: %v %v", err, ds)
	}
	return path, sc
}

func m16TRS(t [3]float64, q [4]float64, s [3]float64) [16]float64 {
	x, y, z, w := q[0], q[1], q[2], q[3]
	n := math.Sqrt(x*x + y*y + z*z + w*w)
	x, y, z, w = x/n, y/n, z/n, w/n
	return [16]float64{
		(1 - 2*(y*y+z*z)) * s[0], 2 * (x*y + w*z) * s[0], 2 * (x*z - w*y) * s[0], 0,
		2 * (x*y - w*z) * s[1], (1 - 2*(x*x+z*z)) * s[1], 2 * (y*z + w*x) * s[1], 0,
		2 * (x*z + w*y) * s[2], 2 * (y*z - w*x) * s[2], (1 - 2*(x*x+y*y)) * s[2], 0,
		t[0], t[1], t[2], 1,
	}
}

func m16Mul(a, b [16]float64) [16]float64 {
	var out [16]float64
	for c := range 4 {
		for r := range 4 {
			for k := range 4 {
				out[c*4+r] += a[k*4+r] * b[c*4+k]
			}
		}
	}
	return out
}

func m16Identity() [16]float64 { return [16]float64{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1} }

// sceneWorld is n's world transform composed in float64 from the local transforms of it and its ancestors.
func sceneWorld(n *scene3d.Node) [16]float64 {
	f := func(v float32) float64 {
		d, _ := strconv.ParseFloat(strconv.FormatFloat(float64(v), 'g', -1, 32), 64)
		return d
	}
	m := m16Identity()
	for cur := n; cur != nil; cur = cur.Parent() {
		l := cur.Local
		m = m16Mul(m16TRS([3]float64{f(l.Pos.X), f(l.Pos.Y), f(l.Pos.Z)}, [4]float64{f(l.Rot.X), f(l.Rot.Y), f(l.Rot.Z), f(l.Rot.W)}, [3]float64{f(l.Scale.X), f(l.Scale.Y), f(l.Scale.Z)}), m)
	}
	return m
}

// axisChange is the column-major matrix taking Kiln's axes to an engine's: c[i] is the engine axis Kiln's axis i maps to, signed.
func axisChange(cols [3][3]float64) [16]float64 {
	return [16]float64{cols[0][0], cols[0][1], cols[0][2], 0, cols[1][0], cols[1][1], cols[1][2], 0, cols[2][0], cols[2][1], cols[2][2], 0, 0, 0, 0, 1}
}

// fromEngine takes a world matrix in an engine's axes and units back to Kiln's: c is the axis change (its own inverse) and unit the engine units per metre.
func fromEngine(m, c [16]float64, unit float64) [16]float64 {
	k := m16Mul(c, m16Mul(m, c))
	for i := 12; i < 15; i++ {
		k[i] /= unit
	}
	return k
}

func assertWorld(t *testing.T, what string, got, want [16]float64, tol float64) {
	t.Helper()
	for i := range 16 {
		if math.Abs(got[i]-want[i]) > tol {
			t.Errorf("%s: world[%d] = %.9f, want %.9f (diff %.3g)", what, i, got[i], want[i], got[i]-want[i])
			return
		}
	}
}

func levelPlacements(sc *sceneclothedit1.Scene) map[string]*scene3d.Node {
	out := map[string]*scene3d.Node{}
	for id, n := range sc.Built.Objects {
		out[id] = n
	}
	fence := sc.Built.Objects["fence"]
	for _, c := range fence.Children() {
		if strings.HasPrefix(c.Name, "fence_array_") {
			out[c.Name] = c
		}
	}
	return out
}

func TestExportLevel(t *testing.T) {
	scenePath, sc := writeLevelScene(t)
	want := levelPlacements(sc)
	out := filepath.Join(t.TempDir(), "lvl")
	code, stdout, stderr := runApp(t, nil, "export", "-level", "unity,unreal,godot,nsgo", "-out-dir", out, "-json", scenePath)
	if code != 0 {
		t.Fatalf("export -level exit %d\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	var rep exportLevelResult
	if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
		t.Fatalf("decode: %v\n%s", err, stdout)
	}

	t.Run("prototypes", func(t *testing.T) {
		got := map[string]int{}
		for _, p := range rep.Prototypes {
			got[p.File] = p.Instances
		}
		wantProtos := map[string]int{"crate.glb": 11, "crate_red.glb": 1, "sphere.glb": 2, "box.glb": 3}
		if len(got) != len(wantProtos) {
			t.Fatalf("prototypes = %v, want %v", got, wantProtos)
		}
		for f, n := range wantProtos {
			if got[f] != n {
				t.Errorf("%s instances = %d, want %d (all %v)", f, got[f], n, got)
			}
		}
		glbs, _ := filepath.Glob(filepath.Join(out, "*.glb"))
		if len(glbs) != len(wantProtos) {
			t.Errorf("%d .glb files, want one per prototype (%d): %v", len(glbs), len(wantProtos), glbs)
		}
		if !slicesContainsPrefix(rep.Notes, "crate_h: its tint") {
			t.Errorf("notes %v lack crate_h's tint", rep.Notes)
		}
		if rep.Instances != 17 {
			t.Errorf("instances = %d, want 17", rep.Instances)
		}
		// Each prototype's .glb is its first placement at its origin: the crate's own triangles, unmoved.
		crate, err := os.ReadFile(filepath.Join(out, "crate.glb"))
		if err != nil {
			t.Fatal(err)
		}
		psc, err := loadGLBBytes(crate, "crate")
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range psc.Built.Drawables {
			if w := d.Node.WorldMatrix(); w != math3d.Mat4Identity() {
				t.Errorf("crate.glb node %s world = %v, want identity", d.Node.Name, w)
			}
		}
	})

	t.Run("godot", func(t *testing.T) {
		data, err := os.ReadFile(filepath.Join(out, "yard.tscn"))
		if err != nil {
			t.Fatal(err)
		}
		if n := strings.Count(string(data), "[ext_resource type=\"PackedScene\""); n != 4 {
			t.Errorf("%d PackedScene ext_resources, want 4", n)
		}
		world := godotWorlds(t, string(data))
		for id, n := range want {
			got, ok := world[id]
			if !ok {
				t.Errorf("godot: no node %s", id)
				continue
			}
			assertWorld(t, "godot "+id, got, sceneWorld(n), 1e-6)
		}
		for _, s := range []string{`type="OmniLight3D"`, `type="SpotLight3D"`, `type="DirectionalLight3D"`, `type="StaticBody3D"`, `type="RigidBody3D"`, `[sub_resource type="BoxShape3D"`, `size = Vector3(1, 1.5, 1)`, `spot_angle = 30`, `omni_range = 9`} {
			if !strings.Contains(string(data), s) {
				t.Errorf("godot scene lacks %s", s)
			}
		}
		if !hasNote(rep, "godot", "panel: Godot has no area light") {
			t.Errorf("godot notes %v lack the area light", engineNotes(rep, "godot"))
		}
	})

	t.Run("unity", func(t *testing.T) {
		var doc struct {
			Prototypes []struct{ File string }
			Nodes      []struct {
				Name      string
				Parent    int
				Prototype int
				Position  [3]float64
				Rotation  [4]float64
				Scale     [3]float64
				Light     *struct{ Type string }
				Collider  *struct{ Shape, Body string }
			}
		}
		readJSON(t, filepath.Join(out, "yard.unity.json"), &doc)
		mirror := axisChange([3][3]float64{{-1, 0, 0}, {0, 1, 0}, {0, 0, 1}})
		worlds := make([][16]float64, len(doc.Nodes))
		seen := 0
		for i, n := range doc.Nodes {
			local := m16TRS(n.Position, n.Rotation, n.Scale)
			worlds[i] = local
			if n.Parent >= 0 {
				worlds[i] = m16Mul(worlds[n.Parent], local)
			}
			if sn, ok := want[n.Name]; ok {
				seen++
				assertWorld(t, "unity "+n.Name, fromEngine(worlds[i], mirror, 1), sceneWorld(sn), 1e-6)
			}
			if n.Name == "ball_a" && (n.Collider == nil || n.Collider.Shape != "sphere" || n.Collider.Body != "dynamic") {
				t.Errorf("unity ball_a collider = %+v, want a dynamic sphere", n.Collider)
			}
		}
		if seen != len(want) {
			t.Errorf("unity: %d nodes matched the scene, want %d", seen, len(want))
		}
		script, err := os.ReadFile(filepath.Join(out, "yard.unity.cs"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(script), `[MenuItem("Tools/Kiln/Build Level/yard")]`) || !strings.Contains(string(script), `"yard.unity.json"`) {
			t.Errorf("unity script does not build yard from yard.unity.json")
		}
	})

	t.Run("unreal", func(t *testing.T) {
		type xform struct {
			Name     string
			Location [3]float64
			Rotation [4]float64
			Scale    [3]float64
		}
		var doc struct {
			InstanceThreshold int
			Prototypes        []struct {
				File       string
				Instances  int
				Instanced  bool
				Transforms []xform
			}
			Actors []struct {
				xform
				Prototype int
				Folder    string
				Light     *struct{ Type string }
			}
		}
		readJSON(t, filepath.Join(out, "yard.unreal.json"), &doc)
		swap := axisChange([3][3]float64{{1, 0, 0}, {0, 0, 1}, {0, 1, 0}})
		check := func(x xform) {
			sn, ok := want[x.Name]
			if !ok {
				return
			}
			assertWorld(t, "unreal "+x.Name, fromEngine(m16TRS(x.Location, x.Rotation, x.Scale), swap, 100), sceneWorld(sn), 1e-6)
		}
		placed := 0
		for _, p := range doc.Prototypes {
			if want := p.Instances > doc.InstanceThreshold; p.Instanced != want {
				t.Errorf("%s (%d placements) instanced = %v, want %v", p.File, p.Instances, p.Instanced, want)
			}
			if p.Instanced {
				if len(p.Transforms) != p.Instances {
					t.Errorf("%s: %d HISM transforms, want %d", p.File, len(p.Transforms), p.Instances)
				}
				for _, x := range p.Transforms {
					check(x)
					placed++
				}
			}
		}
		if doc.Prototypes[0].File != "crate.glb" || !doc.Prototypes[0].Instanced {
			t.Errorf("crate.glb, placed 11 times past threshold %d, is not instanced", doc.InstanceThreshold)
		}
		var spot *struct{ Rotation [4]float64 }
		for _, a := range doc.Actors {
			if a.Light != nil {
				if a.Name == "spot" {
					spot = &struct{ Rotation [4]float64 }{a.Rotation}
				}
				continue
			}
			check(a.xform)
			placed++
			if a.Name == "crate_j" {
				t.Errorf("crate_j is an actor, though its prototype is instanced")
			}
			if a.Name == "ball_b" && a.Folder != "Kiln/yard/shelf" {
				t.Errorf("ball_b folder = %q, want Kiln/yard/shelf", a.Folder)
			}
		}
		if placed != 17 {
			t.Errorf("unreal placed %d prototypes, want 17", placed)
		}
		// The spot light shines down its actor's +X, which is where the scene light's -Z points.
		if spot == nil {
			t.Fatal("no spot light actor")
		}
		ue := m16TRS([3]float64{}, spot.Rotation, [3]float64{1, 1, 1})
		w := sceneWorld(want["spot"])
		dir := [3]float64{-w[8], -w[9], -w[10]}
		n := math.Sqrt(dir[0]*dir[0] + dir[1]*dir[1] + dir[2]*dir[2])
		got := [3]float64{ue[0], ue[2], ue[1]} // Unreal +X back in Kiln's axes
		for i := range 3 {
			if math.Abs(got[i]-dir[i]/n) > 1e-6 {
				t.Fatalf("spot light shines down %v, want %v", got, [3]float64{dir[0] / n, dir[1] / n, dir[2] / n})
			}
		}
		script, err := os.ReadFile(filepath.Join(out, "yard.unreal.py"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(script), "HierarchicalInstancedStaticMeshComponent") || !strings.Contains(string(script), `"yard.unreal.json"`) {
			t.Errorf("unreal script lacks the HISM placement or its placement file")
		}
	})

	t.Run("nsgo", func(t *testing.T) {
		lvl, ds, err := sceneclothedit1.Load(filepath.Join(out, "yard.scene.yaml"), scenecore2.LoadOptions{})
		if err != nil {
			t.Fatalf("load level: %v %v", err, ds)
		}
		got := levelPlacements(lvl)
		for id, n := range want {
			g, ok := got[id]
			if !ok {
				t.Errorf("nsgo: no object %s", id)
				continue
			}
			assertWorld(t, "nsgo "+id, sceneWorld(g), sceneWorld(n), 1e-6)
		}
		if len(lvl.Built.Lights) != 4 {
			t.Errorf("nsgo level has %d lights, want 4", len(lvl.Built.Lights))
		}
	})

	t.Run("deterministic", func(t *testing.T) {
		again := filepath.Join(t.TempDir(), "lvl")
		if code, stdout, stderr := runApp(t, nil, "export", "-level", "unity,unreal,godot,nsgo", "-out-dir", again, scenePath); code != 0 {
			t.Fatalf("second export -level exit %d\n%s\n%s", code, stdout, stderr)
		}
		a, b := dirFiles(t, out), dirFiles(t, again)
		if len(a) != len(b) {
			t.Fatalf("runs wrote %d and %d files", len(a), len(b))
		}
		for name, data := range a {
			if !bytes.Equal(data, b[name]) {
				t.Errorf("%s differs between runs", name)
			}
		}
	})
}

func TestExportLevelFlags(t *testing.T) {
	scenePath, _ := writeLevelScene(t)
	for _, args := range [][]string{
		{"export", "-level", "unity", "-o", "x.glb", scenePath},
		{"export", "-level", "blender", scenePath},
		{"export", "-out-dir", "lvl", scenePath},
		{"export", "-level", "godot", "-instance-threshold", "-1", scenePath},
	} {
		if code, _, _ := runApp(t, nil, args...); code != 2 {
			t.Errorf("%v exit %d, want 2", args, code)
		}
	}
}

func slicesContainsPrefix(list []string, prefix string) bool {
	for _, s := range list {
		if strings.HasPrefix(s, prefix) {
			return true
		}
	}
	return false
}

func hasNote(rep exportLevelResult, engine, prefix string) bool {
	for _, n := range engineNotes(rep, engine) {
		if strings.HasPrefix(n, prefix) {
			return true
		}
	}
	return false
}

func engineNotes(rep exportLevelResult, engine string) []string {
	for _, e := range rep.Engines {
		if e.Engine == engine {
			return e.Notes
		}
	}
	return nil
}

func readJSON(t *testing.T, path string, v any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

func dirFiles(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		out[e.Name()] = data
	}
	return out
}

var (
	tscnNode      = regexp.MustCompile(`^\[node name="([^"]+)"(?: type="[^"]+")?(?: parent="([^"]+)")?`)
	tscnTransform = regexp.MustCompile(`^transform = Transform3D\(([^)]*)\)$`)
)

// godotWorlds reads a .tscn back into each node's world transform, by node name, composing Transform3D basis rows and origins down the parent paths.
func godotWorlds(t *testing.T, src string) map[string][16]float64 {
	t.Helper()
	byPath := map[string][16]float64{}
	byName := map[string][16]float64{}
	cur := ""
	for _, line := range strings.Split(src, "\n") {
		if m := tscnNode.FindStringSubmatch(line); m != nil {
			parent := m[2]
			path := m[1]
			pw := m16Identity()
			if parent == "" {
				path = "."
			} else if parent != "." {
				path = parent + "/" + m[1]
				pw = byPath[parent]
			}
			byPath[path] = pw
			byName[m[1]] = pw
			cur = path
			continue
		}
		if m := tscnTransform.FindStringSubmatch(line); m != nil {
			var v [12]float64
			for i, f := range strings.Split(m[1], ", ") {
				x, err := strconv.ParseFloat(f, 64)
				if err != nil {
					t.Fatalf("transform %q: %v", line, err)
				}
				v[i] = x
			}
			local := [16]float64{v[0], v[3], v[6], 0, v[1], v[4], v[7], 0, v[2], v[5], v[8], 0, v[9], v[10], v[11], 1}
			w := m16Mul(byPath[cur], local)
			byPath[cur] = w
			byName[cur[strings.LastIndex(cur, "/")+1:]] = w
		}
	}
	return byName
}
