package clitests5

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

// axisChange is the column-major matrix taking Kiln's axes to an engine's: c[i] is the engine axis Kiln's axis i maps to, signed.
func axisChange(cols [3][3]float64) [16]float64 {
	return [16]float64{cols[0][0], cols[0][1], cols[0][2], 0, cols[1][0], cols[1][1], cols[1][2], 0, cols[2][0], cols[2][1], cols[2][2], 0, 0, 0, 0, 1}
}

// fromEngine takes a world matrix in an engine's axes and units back to Kiln's: c is the axis change (its own inverse) and unit the engine units per metre.
func fromEngine(m, c [16]float64, unit float64) [16]float64 {
	k := clitest1.M16Mul(c, clitest1.M16Mul(m, c))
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
	scenePath, sc := clitest3.WriteLevelScene(t)
	want := levelPlacements(sc)
	out := filepath.Join(t.TempDir(), "lvl")
	code, stdout, stderr := clitest1.RunApp(t, nil, "export", "-level", "unity,unreal,godot,nsgo", "-out-dir", out, "-json", scenePath)
	if code != 0 {
		t.Fatalf("export -level exit %d\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	var rep clibakemaps.ExportLevelResult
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
		psc, err := clibakemaps.LoadGLBBytes(crate, "crate")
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
			assertWorld(t, "godot "+id, got, clitest3.SceneWorld(n), 1e-6)
		}
		for _, s := range []string{`type="OmniLight3D"`, `type="SpotLight3D"`, `type="DirectionalLight3D"`, `type="StaticBody3D"`, `type="RigidBody3D"`, `[sub_resource type="BoxShape3D"`, `size = Vector3(1, 1.5, 1)`, `spot_angle = 30`, `omni_range = 9`} {
			if !strings.Contains(string(data), s) {
				t.Errorf("godot scene lacks %s", s)
			}
		}
		if !clitest3.HasNote(rep, "godot", "panel: Godot has no area light") {
			t.Errorf("godot notes %v lack the area light", clitest1.EngineNotes(rep, "godot"))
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
		clitest1.ReadJSON(t, filepath.Join(out, "yard.unity.json"), &doc)
		mirror := axisChange([3][3]float64{{-1, 0, 0}, {0, 1, 0}, {0, 0, 1}})
		worlds := make([][16]float64, len(doc.Nodes))
		seen := 0
		for i, n := range doc.Nodes {
			local := clitest1.M16TRS(n.Position, n.Rotation, n.Scale)
			worlds[i] = local
			if n.Parent >= 0 {
				worlds[i] = clitest1.M16Mul(worlds[n.Parent], local)
			}
			if sn, ok := want[n.Name]; ok {
				seen++
				assertWorld(t, "unity "+n.Name, fromEngine(worlds[i], mirror, 1), clitest3.SceneWorld(sn), 1e-6)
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
		clitest1.ReadJSON(t, filepath.Join(out, "yard.unreal.json"), &doc)
		swap := axisChange([3][3]float64{{1, 0, 0}, {0, 0, 1}, {0, 1, 0}})
		check := func(x xform) {
			sn, ok := want[x.Name]
			if !ok {
				return
			}
			assertWorld(t, "unreal "+x.Name, fromEngine(clitest1.M16TRS(x.Location, x.Rotation, x.Scale), swap, 100), clitest3.SceneWorld(sn), 1e-6)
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
		ue := clitest1.M16TRS([3]float64{}, spot.Rotation, [3]float64{1, 1, 1})
		w := clitest3.SceneWorld(want["spot"])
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
			assertWorld(t, "nsgo "+id, clitest3.SceneWorld(g), clitest3.SceneWorld(n), 1e-6)
		}
		if len(lvl.Built.Lights) != 4 {
			t.Errorf("nsgo level has %d lights, want 4", len(lvl.Built.Lights))
		}
	})

	t.Run("no import settings", func(t *testing.T) {
		// Every prototype of the yard is a static prop, so none gets engine import settings and no placement file names them.
		for _, p := range rep.Prototypes {
			if len(p.ImportSettings) > 0 {
				t.Errorf("%s import settings = %v, want none for a static prop", p.File, p.ImportSettings)
			}
		}
		for _, e := range rep.Engines {
			for _, f := range e.Files {
				if strings.Contains(f, ".import") {
					t.Errorf("%s lists import settings %s", e.Engine, f)
				}
			}
		}
		files := clitest1.DirFiles(t, out)
		for name := range files {
			if strings.Contains(name, ".import") {
				t.Errorf("wrote import settings %s for a static level", name)
			}
		}
		for _, placement := range []string{"yard.tscn", "yard.unity.json", "yard.unity.cs", "yard.unreal.json", "yard.unreal.py", "yard.scene.yaml"} {
			data, ok := files[placement]
			if !ok {
				t.Errorf("no %s", placement)
				continue
			}
			for _, p := range rep.Prototypes {
				stem := strings.TrimSuffix(p.File, ".glb")
				for _, sidecar := range levelSidecarMarks(stem) {
					if bytes.Contains(data, []byte(sidecar)) {
						t.Errorf("%s names %s", placement, sidecar)
					}
				}
			}
		}
	})

	t.Run("deterministic", func(t *testing.T) {
		again := filepath.Join(t.TempDir(), "lvl")
		if code, stdout, stderr := clitest1.RunApp(t, nil, "export", "-level", "unity,unreal,godot,nsgo", "-out-dir", again, scenePath); code != 0 {
			t.Fatalf("second export -level exit %d\n%s\n%s", code, stdout, stderr)
		}
		a, b := clitest1.DirFiles(t, out), clitest1.DirFiles(t, again)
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

// levelSidecarMarks are the names of a prototype's import settings in every engine, by its .glb's stem: <stem>.import.unity.yaml, <stem>.import.unreal.json and .py, <stem>.import.gd, <stem>.glb.import and the NSGo Game <stem>.glb.import.yaml.
func levelSidecarMarks(stem string) []string {
	return []string{stem + ".import.", stem + ".glb.import"}
}

// TestExportLevelRiggedImportSettings exports a level placing a skinned model beside a static crate: the skinned prototype gets the import settings clip import-settings writes for its .glb, byte for byte, and the crate none.
func TestExportLevelRiggedImportSettings(t *testing.T) {
	dir := t.TempDir()
	clitest2.WriteTestInstancerPropGLB(t, filepath.Join(dir, "models", "crate.glb"))
	clitest1.WriteCorrectiveTubeGLB(t, filepath.Join(dir, "models", "tube.glb"), true)
	scenePath := filepath.Join(dir, "rigged.scene.yaml")
	yaml := "version: 4\nname: rigged\nlayers:\n  - name: main\n    objects:\n      - id: crate_a\n        model: models/crate.glb\n      - id: crate_b\n        model: models/crate.glb\n        x: 2\n      - id: tube\n        model: models/tube.glb\n        x: -2\n"
	if err := os.WriteFile(scenePath, []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	export := func(out string) clibakemaps.ExportLevelResult {
		t.Helper()
		code, stdout, stderr := clitest1.RunApp(t, nil, "export", "-level", "unity,unreal,godot,nsgo,usd", "-out-dir", out, "-json", scenePath)
		if code != 0 {
			t.Fatalf("export -level exit %d\nstdout: %s\nstderr: %s", code, stdout, stderr)
		}
		var rep clibakemaps.ExportLevelResult
		if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
			t.Fatalf("decode: %v\n%s", err, stdout)
		}
		return rep
	}
	out := filepath.Join(dir, "lvl")
	rep := export(out)
	var tube, crate string
	for _, p := range rep.Prototypes {
		stem := strings.TrimSuffix(p.File, ".glb")
		switch {
		case strings.Contains(p.Source, "tube.glb"):
			tube = stem
			want := []string{stem + ".import.unity.yaml", stem + ".import.unreal.json", stem + ".import.unreal.py", stem + ".glb.import", stem + ".glb.import.yaml"}
			if !slices.Equal(p.ImportSettings, want) {
				t.Errorf("%s import settings = %v, want %v", p.File, p.ImportSettings, want)
			}
		case strings.Contains(p.Source, "crate.glb"):
			crate = stem
			if len(p.ImportSettings) > 0 {
				t.Errorf("%s import settings = %v, want none for a static prop", p.File, p.ImportSettings)
			}
		}
	}
	if tube == "" || crate == "" {
		t.Fatalf("prototypes %+v lack the tube or the crate", rep.Prototypes)
	}
	for _, e := range rep.Engines {
		for _, f := range e.Files {
			if strings.HasPrefix(f, crate+".") && strings.Contains(f, ".import") {
				t.Errorf("%s lists the crate's import settings %s", e.Engine, f)
			}
		}
		if e.Engine == "usd" && slices.ContainsFunc(e.Files, func(f string) bool { return strings.Contains(f, ".import") }) {
			t.Errorf("usd lists import settings: %v", e.Files)
		}
	}
	files := clitest1.DirFiles(t, out)
	for name := range files {
		for _, m := range levelSidecarMarks(crate) {
			if strings.HasPrefix(name, m) {
				t.Errorf("wrote %s for the static crate", name)
			}
		}
	}

	// The tube's import settings are what clip import-settings writes for the same .glb.
	ref := filepath.Join(t.TempDir(), tube+".glb")
	if err := os.WriteFile(ref, files[tube+".glb"], 0o644); err != nil {
		t.Fatal(err)
	}
	written, _, err := clibakemaps.WriteImportSettings([]string{"unity", "unreal", "godot", "nsgo"}, files[tube+".glb"], ref, 0, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(written) != 5 {
		t.Errorf("import-settings wrote %v, want 5 files", written)
	}
	for _, w := range written {
		want, err := os.ReadFile(w)
		if err != nil {
			t.Fatal(err)
		}
		got, ok := files[filepath.Base(w)]
		if !ok {
			t.Errorf("level lacks %s", filepath.Base(w))
			continue
		}
		if !bytes.Equal(got, want) {
			t.Errorf("level %s differs from clip import-settings'\n got: %s\nwant: %s", filepath.Base(w), got, want)
		}
	}

	again := clitest1.DirFiles(t, func() string { o := filepath.Join(t.TempDir(), "lvl"); export(o); return o }())
	if len(again) != len(files) {
		t.Fatalf("runs wrote %d and %d files", len(files), len(again))
	}
	for name, data := range files {
		if !bytes.Equal(data, again[name]) {
			t.Errorf("%s differs between runs", name)
		}
	}
}

func TestExportLevelFlags(t *testing.T) {
	scenePath, _ := clitest3.WriteLevelScene(t)
	for _, args := range [][]string{
		{"export", "-level", "unity", "-o", "x.glb", scenePath},
		{"export", "-level", "blender", scenePath},
		{"export", "-out-dir", "lvl", scenePath},
		{"export", "-level", "godot", "-instance-threshold", "-1", scenePath},
	} {
		if code, _, _ := clitest1.RunApp(t, nil, args...); code != 2 {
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
			pw := clitest1.M16Identity()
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
			w := clitest1.M16Mul(byPath[cur], local)
			byPath[cur] = w
			byName[cur[strings.LastIndex(cur, "/")+1:]] = w
		}
	}
	return byName
}
