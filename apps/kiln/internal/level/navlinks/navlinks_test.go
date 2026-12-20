package navlinks

import (
	"bytes"
	"encoding/json"
	"flag"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/pathfind"
	"github.com/nsgo-dev/nsgo-game/pkg/pathfind3d"
	"github.com/nsgo-dev/nsgo-game/pkg/pathfind3d/navbake3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

var update = flag.Bool("update", false, "rewrite the golden engine files in testdata")

// box is an axis-aligned box as a scene object (a scaled unit box primitive) and as its 12 world triangles.
type box struct {
	id       string
	min, max [3]float64
}

func (b box) yaml() string {
	c := func(i int) string { return strconv.FormatFloat((b.min[i]+b.max[i])/2, 'g', -1, 64) }
	s := func(i int) string { return strconv.FormatFloat(b.max[i]-b.min[i], 'g', -1, 64) }
	return "      - id: " + b.id + "\n        mesh: box\n        x: " + c(0) + "\n        \"y\": " + c(1) + "\n        posZ: " + c(2) + "\n        scaleX: " + s(0) + "\n        scaleY: " + s(1) + "\n        scaleZ: " + s(2) + "\n"
}

func (b box) tris() [][3][3]float64 {
	p := func(i int) [3]float64 {
		v := b.min
		if i&1 != 0 {
			v[0] = b.max[0]
		}
		if i&2 != 0 {
			v[1] = b.max[1]
		}
		if i&4 != 0 {
			v[2] = b.max[2]
		}
		return v
	}
	// Each face as a quad wound counter-clockwise seen from outside.
	quads := [][4]int{{0, 4, 6, 2}, {1, 3, 7, 5}, {0, 1, 5, 4}, {2, 6, 7, 3}, {0, 2, 3, 1}, {4, 5, 7, 6}}
	var out [][3][3]float64
	for _, q := range quads {
		out = append(out, [3][3]float64{p(q[0]), p(q[1]), p(q[2])}, [3][3]float64{p(q[0]), p(q[2]), p(q[3])})
	}
	return out
}

// gapLevel is two floors 2 m apart at the same height over nothing, so the only way across is a jump.
var gapLevel = []box{
	{"floor_a", [3]float64{0, -0.5, 0}, [3]float64{4, 0, 4}},
	{"floor_b", [3]float64{6, -0.5, 0}, [3]float64{10, 0, 4}},
}

func writeLevel(t *testing.T, dir string, boxes []box) ([][3][3]float64, string) {
	t.Helper()
	var b strings.Builder
	b.WriteString("version: 4\nname: gap\nlayers:\n  - name: world\n    objects:\n")
	var tris [][3][3]float64
	for _, bx := range boxes {
		b.WriteString(bx.yaml())
		tris = append(tris, bx.tris()...)
	}
	p := filepath.Join(dir, "gap.scene.yaml")
	if err := os.WriteFile(p, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return tris, p
}

func TestNSGoBakesLinks(t *testing.T) {
	dir := t.TempDir()
	tris, _ := writeLevel(t, dir, gapLevel)
	set, err := scenelighting.BuildNavLinksTriangles(tris, scenelighting.DefaultNavLinkOptions())
	if err != nil {
		t.Fatal(err)
	}
	if set.Stats.JumpGap == 0 {
		t.Fatalf("no jump-gap links across the gap: %+v", set.Stats)
	}
	files, err := EngineFiles(set, Options{Stem: "gap", SnapRadius: DefaultSnapRadius, Level: "gap.scene.yaml", LevelIsScene: true}, "nsgo")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Name != "gap.navlinks.scene.yaml" {
		t.Fatalf("files = %v", files)
	}

	// The scene validates with NSGo Game's nav_link component schema.
	reg := sceneformat.NewComponentRegistry()
	if err := sceneformat.RegisterNavLink(reg); err != nil {
		t.Fatal(err)
	}
	doc, err := sceneformat.ParseWith(files[0].Data, sceneformat.ParseOptions{File: files[0].Name, Components: reg})
	if err != nil {
		t.Fatalf("parse:\n%s\n%v", files[0].Data, err)
	}
	fsys := os.DirFS(dir)
	resolved, err := sceneformat.Resolve(doc, sceneformat.FSScenes{FS: fsys})
	if err != nil {
		t.Fatal(err)
	}
	if err := sceneformat.ValidateComponents(resolved, reg); err != nil {
		t.Fatal(err)
	}

	// game navmesh's bake: the instanced level's geometry and the links, through navbake3d.
	var g navbake3d.Geometry
	if _, err := g.AddSceneFile(resolved, fsys); err != nil {
		t.Fatal(err)
	}
	f, err := navbake3d.Bake(&g, navbake3d.Settings{}, []navbake3d.AgentType{{Name: "humanoid"}})
	if err != nil {
		t.Fatal(err)
	}
	m := f.Meshes[0]
	if len(m.Links) != len(set.Links) {
		t.Fatalf("baked %d links, kiln found %d", len(m.Links), len(set.Links))
	}
	for i, bl := range m.Links {
		kl := set.Links[i]
		for a := range 3 {
			if math.Abs(float64(bl.Start[a])-kl.Start[a]) > 1e-4 || math.Abs(float64(bl.End[a])-kl.End[a]) > 1e-4 {
				t.Fatalf("link %d: baked %v -> %v, kiln %v -> %v", i, bl.Start, bl.End, kl.Start, kl.End)
			}
		}
		k := KindOf(kl.Type)
		if bl.Bidirectional != kl.Bidirectional || bl.UserData != string(kl.Type) || bl.ID != kl.ID || bl.Area != k.NSGoArea || bl.Flags != uint32(k.NSGoFlags) {
			t.Fatalf("link %d: baked %+v, kiln %+v", i, bl, kl)
		}
		if math.Abs(float64(bl.Cost)-Cost(kl)) > 1e-4 {
			t.Fatalf("link %d: cost %v, want %v", i, bl.Cost, Cost(kl))
		}
	}

	// Every link attaches to the baked mesh within the snap radius, and a path across the gap takes one.
	nm := m.NavMesh()
	if got := len(nm.OffMeshLinks()); got != len(set.Links) {
		t.Fatalf("%d of %d links attach to the baked mesh", got, len(set.Links))
	}
	from, to := math3d.Vec3{X: 1, Y: 0, Z: 2}, math3d.Vec3{X: 9, Y: 0, Z: 2}
	res := nm.FindPathWithFilterAndOptions(from, to, pathfind3d.DefaultNavFilter(), pathfind.PathOptions{})
	if !res.Found || res.Partial || !res.HasLinks() {
		t.Fatalf("path across the gap: found %v partial %v links %v", res.Found, res.Partial, res.Links)
	}
	if ud, _ := res.Links[0].UserData.(string); ud != string(scenelighting.NavLinkJumpGap) {
		t.Fatalf("path took a %v link, want a jump-gap", res.Links[0].UserData)
	}
	// An agent that does not jump, filtered by the links' flags, cannot cross.
	noJump := pathfind3d.DefaultNavFilter()
	noJump.ExcludeFlags |= pathfind.NavFlagJump
	if res := nm.FindPathWithFilterAndOptions(from, to, noJump, pathfind.PathOptions{}); res.Found && !res.Partial {
		t.Fatalf("a non-jumping agent crossed the gap: %+v", res.Links)
	}
}

func TestApplyReplacesEarlierLinks(t *testing.T) {
	doc := &sceneformat.SceneDoc{Version: 4, Layers: []sceneformat.LayerDoc{{Name: "world", Objects: []sceneformat.ObjectDoc{{ID: "floor", Mesh: "box"}}}}}
	set := sampleSet()
	for range 2 {
		if err := Apply(doc, set, 1); err != nil {
			t.Fatal(err)
		}
	}
	objs := doc.Layers[0].Objects
	if len(objs) != 2 || objs[1].ID != RootID || len(objs[1].Children) != len(set.Links) {
		t.Fatalf("objects after two runs: %+v", objs)
	}
	if _, err := Encode(doc, len(set.Links)); err != nil {
		t.Fatal(err)
	}
	clash := &sceneformat.SceneDoc{Version: 4, Layers: []sceneformat.LayerDoc{{Name: "world", Objects: []sceneformat.ObjectDoc{{ID: RootID}}}}}
	if err := Apply(clash, set, 1); err == nil {
		t.Fatal("Apply over an untagged navlinks object succeeded")
	}
}

// sampleSet is one link of each kind, fixed so the golden files hold on every architecture.
func sampleSet() *scenelighting.NavLinkSet {
	return &scenelighting.NavLinkSet{Links: []scenelighting.NavLink{
		{ID: 0, Type: scenelighting.NavLinkJumpGap, Start: [3]float64{3.75, 0, 2}, End: [3]float64{6.25, 0, 2}, Bidirectional: true, CostMultiplier: 1.6},
		{ID: 1, Type: scenelighting.NavLinkDropDown, Start: [3]float64{0.25, 1.5, 2}, End: [3]float64{-0.75, 0, 2}, CostMultiplier: 1.09375},
		{ID: 2, Type: scenelighting.NavLinkVault, Start: [3]float64{2.5, 0, 1}, End: [3]float64{3.5, 0, 1}, Bidirectional: true, CostMultiplier: 1.6},
		{ID: 3, Type: scenelighting.NavLinkClimbUp, Start: [3]float64{1.75, 0, 3}, End: [3]float64{1.25, 1.5, 3}, CostMultiplier: 2.3},
	}}
}

func TestEngineGoldens(t *testing.T) {
	set := sampleSet()
	opt := Options{Stem: "yard", SnapRadius: 0.8, Level: "yard.glb"}
	got := map[string][]byte{}
	for _, e := range Engines {
		files, err := EngineFiles(set, opt, e)
		if err != nil {
			t.Fatal(err)
		}
		again, err := EngineFiles(set, opt, e)
		if err != nil {
			t.Fatal(err)
		}
		for i, f := range files {
			if !bytes.Equal(f.Data, again[i].Data) {
				t.Fatalf("%s differs between runs", f.Name)
			}
			got[f.Name] = f.Data
		}
	}
	if len(got) != 6 {
		t.Fatalf("files: %d", len(got))
	}
	for name, data := range got {
		p := filepath.Join("testdata", name+".golden")
		if *update {
			if err := os.MkdirAll("testdata", 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, data, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("%v (run with -update)", err)
		}
		if !bytes.Equal(data, want) {
			t.Errorf("%s differs from %s:\n%s", name, p, data)
		}
	}
}

// tscnSection is one section of a Godot text scene: its header and properties.
type tscnSection struct {
	header string
	props  map[string]string
}

func parseTscn(t *testing.T, data []byte) []tscnSection {
	t.Helper()
	var out []tscnSection
	for _, line := range strings.Split(string(data), "\n") {
		switch {
		case strings.HasPrefix(line, "["):
			if !strings.HasSuffix(line, "]") {
				t.Fatalf("unclosed header %q", line)
			}
			out = append(out, tscnSection{header: line, props: map[string]string{}})
		case strings.TrimSpace(line) == "":
		default:
			k, v, ok := strings.Cut(line, " = ")
			if !ok || len(out) == 0 {
				t.Fatalf("stray line %q", line)
			}
			if _, dup := out[len(out)-1].props[k]; dup {
				t.Fatalf("%s sets %s twice", out[len(out)-1].header, k)
			}
			out[len(out)-1].props[k] = v
		}
	}
	return out
}

func vec3Of(t *testing.T, s string) [3]float64 {
	t.Helper()
	m := regexp.MustCompile(`^Vector3\(([^,]+), ([^,]+), ([^,]+)\)$`).FindStringSubmatch(s)
	if m == nil {
		t.Fatalf("not a Vector3: %q", s)
	}
	var v [3]float64
	for i := range 3 {
		f, err := strconv.ParseFloat(m[i+1], 64)
		if err != nil {
			t.Fatal(err)
		}
		v[i] = f
	}
	return v
}

func TestGodotScene(t *testing.T) {
	set := sampleSet()
	files, err := EngineFiles(set, Options{Stem: "yard", SnapRadius: 1}, "godot")
	if err != nil {
		t.Fatal(err)
	}
	secs := parseTscn(t, files[0].Data)
	if secs[0].header != "[gd_scene format=3]" || !strings.Contains(secs[1].header, `type="Node3D"`) {
		t.Fatalf("headers: %q %q", secs[0].header, secs[1].header)
	}
	links := secs[2:]
	if len(links) != len(set.Links) {
		t.Fatalf("%d links, want %d", len(links), len(set.Links))
	}
	for i, s := range links {
		l := set.Links[i]
		k := KindOf(l.Type)
		if !strings.Contains(s.header, `type="NavigationLink3D" parent="."`) || !strings.Contains(s.header, `name="`+Name(l)+`"`) {
			t.Fatalf("header %q", s.header)
		}
		if vec3Of(t, s.props["start_position"]) != l.Start || vec3Of(t, s.props["end_position"]) != l.End {
			t.Fatalf("link %d positions %q %q", i, s.props["start_position"], s.props["end_position"])
		}
		if s.props["bidirectional"] != strconv.FormatBool(l.Bidirectional) || s.props["navigation_layers"] != strconv.Itoa(1<<(k.GodotLayer-1)) || s.props["travel_cost"] != fnum(l.CostMultiplier) {
			t.Fatalf("link %d props %v", i, s.props)
		}
	}
}

func TestScriptsReadTheirJSON(t *testing.T) {
	set := sampleSet()
	for _, tc := range []struct {
		engine string
		uses   *regexp.Regexp
		needs  []string
	}{
		// The C# classes JsonUtility fills must name every field the JSON has, and the script must set NavMeshLink's properties.
		{"unity", regexp.MustCompile(`public \w+(?:\[\])? (\w+);`), []string{`"startPoint"`, `"endPoint"`, `"width"`, `"bidirectional"`, `"costModifier"`, `"area"`, "Unity.AI.Navigation.NavMeshLink, Unity.AI.Navigation", "NavMeshAreas.asset"}},
		// Every key the Python reads must be in the JSON, and the script must fill FNavigationLink's fields.
		{"unreal", regexp.MustCompile(`(?:l|a|area|DATA)\["(\w+)"\]`), []string{"unreal.NavLinkProxy", "unreal.NavigationLink()", `"left"`, `"right"`, `"direction"`, `"snap_radius"`, `"area_class"`, `"point_links"`, "NavLinkDirection.BOTH_WAYS", "NavLinkDirection.LEFT_TO_RIGHT", `"default_cost"`}},
	} {
		files, err := EngineFiles(set, Options{Stem: "yard", SnapRadius: 1}, tc.engine)
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]any
		if err := json.Unmarshal(files[0].Data, &doc); err != nil {
			t.Fatal(err)
		}
		keys := map[string]bool{}
		var collect func(v any)
		collect = func(v any) {
			switch x := v.(type) {
			case map[string]any:
				for k, c := range x {
					keys[k] = true
					collect(c)
				}
			case []any:
				for _, c := range x {
					collect(c)
				}
			}
		}
		collect(doc)
		script := string(files[1].Data)
		used := map[string]bool{}
		for _, m := range tc.uses.FindAllStringSubmatch(script, -1) {
			used[m[1]] = true
			if !keys[m[1]] {
				t.Errorf("%s script reads %q, which the JSON lacks", tc.engine, m[1])
			}
		}
		if tc.engine == "unity" {
			for k := range keys {
				if k != "axes" && !used[k] {
					t.Errorf("unity script has no field for the JSON's %q", k)
				}
			}
		}
		for _, n := range tc.needs {
			if !strings.Contains(script, n) {
				t.Errorf("%s script lacks %s", tc.engine, n)
			}
		}
	}
}
