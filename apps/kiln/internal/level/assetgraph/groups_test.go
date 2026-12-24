package assetgraph

import (
	"bytes"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/assets"
	"github.com/nsgo-dev/nsgo-game/pkg/project"
	toolingassets "github.com/nsgo-dev/nsgo-game/pkg/tooling/assets"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// groupsProject is testProject with a third scene that instances a.scene.yaml and adds a model of its own, so c.scene.yaml reaches another root.
func groupsProject(t *testing.T) string {
	dir, files := testProject(t)
	writeFiles(t, dir, map[string][]byte{
		"c.scene.yaml": []byte(`version: 4
layers:
  - name: main
    objects:
      - id: level
        scene: a.scene.yaml
      - id: tower
        model: models/tower.glb
`),
		"models/tower.glb": files["models/crate.glb"],
	})
	return dir
}

func buildGroups(t *testing.T, dir string, opts GroupOptions) (*Report, *assets.GroupsFile, *GroupReport) {
	t.Helper()
	r, err := Build(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	f, rep, err := Groups(r, opts)
	if err != nil {
		t.Fatal(err)
	}
	return r, f, rep
}

func findGroup(t *testing.T, rep *GroupReport, name string) AssetGroup {
	t.Helper()
	for _, g := range rep.Groups {
		if g.Name == name {
			return g
		}
	}
	t.Fatalf("no group %s in %+v", name, rep.Groups)
	return AssetGroup{}
}

func TestGroupsPlansRootAndSharedGroups(t *testing.T) {
	dir := groupsProject(t)
	r, f, rep := buildGroups(t, dir, GroupOptions{Labels: []GroupLabel{{Label: "textures", Pattern: "textures/"}, {Label: "levels", Pattern: "*.scene.yaml"}}})

	var names []string
	for _, g := range f.Groups {
		names = append(names, g.Name)
	}
	if len(names) != 4 || !slices.Equal(names[:3], []string{"a.scene.yaml", "b.scene.yaml", "c.scene.yaml"}) || !strings.HasPrefix(names[3], SharedGroupPrefix) {
		t.Fatalf("groups = %v, want a, b and c's then one shared", names)
	}
	a := findGroup(t, rep, "a.scene.yaml")
	if want := []string{"a.scene.yaml", "materials/floor.material.yaml", "models/crate.glb", "models/hero.glb"}; !slices.Equal(a.Files, want) {
		t.Errorf("a's files = %v, want %v (hero.sculpt.yaml only builds hero.glb)", a.Files, want)
	}
	// c.scene.yaml instances a.scene.yaml, so loading c loads a's group too, and a's files stay a's.
	if want := []string{"a.scene.yaml", "c.scene.yaml", "levels"}; !slices.Equal(a.Labels, want) {
		t.Errorf("a's labels = %v, want %v", a.Labels, want)
	}
	if c := findGroup(t, rep, "c.scene.yaml"); !slices.Equal(c.Files, []string{"c.scene.yaml", "models/tower.glb"}) || !slices.Equal(c.Labels, []string{"c.scene.yaml", "levels"}) {
		t.Errorf("c's group = %+v", c)
	}
	shared := findGroup(t, rep, names[3])
	if !slices.Equal(shared.Files, []string{"textures/orm.png"}) || !slices.Equal(shared.Labels, []string{"a.scene.yaml", "b.scene.yaml", "c.scene.yaml", "textures"}) || !slices.Equal(shared.Roots, []string{"a.scene.yaml", "b.scene.yaml", "c.scene.yaml"}) {
		t.Errorf("shared group = %+v", shared)
	}
	if f.Groups[3].Include[0] != "textures/orm.png" {
		t.Errorf("shared include = %v", f.Groups[3].Include)
	}
	var orm int64
	for _, file := range r.Files {
		if file.Path == "textures/orm.png" {
			orm = file.Bytes
		}
	}
	if shared.Bytes != orm {
		t.Errorf("shared bytes = %d, want %d", shared.Bytes, orm)
	}

	// The only ungrouped file is the orphan no root reaches, a warning.
	if !slices.Equal(rep.Ungrouped, []string{"textures/orphan.png"}) || len(rep.Overlaps) != 0 {
		t.Errorf("ungrouped %v, overlaps %v", rep.Ungrouped, rep.Overlaps)
	}
	if len(rep.Diagnostics) != 1 || rep.Diagnostics[0].Code != diag.CodeAssetUngrouped || rep.Diagnostics[0].Severity != diag.Warning || rep.Diagnostics[0].File != "textures/orphan.png" {
		t.Errorf("diagnostics = %+v", rep.Diagnostics)
	}
}

func TestGroupsManifestRoundTripsAndResolves(t *testing.T) {
	dir := groupsProject(t)
	r, f, _ := buildGroups(t, dir, GroupOptions{})
	data, err := assets.EncodeGroups(f)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := assets.ParseGroups(data)
	if err != nil {
		t.Fatalf("ParseGroups: %v\n%s", err, data)
	}
	again, err := assets.EncodeGroups(parsed)
	if err != nil || !bytes.Equal(again, data) {
		t.Fatalf("encoding the parsed manifest changed it (%v):\n%s\nwant\n%s", err, again, data)
	}

	// Every include names one file of the directory, and every file a root loads is in exactly one group.
	fsys := os.DirFS(dir)
	count := map[string]int{}
	for _, g := range parsed.Groups {
		for _, glob := range g.Include {
			var matched []string
			for _, p := range r.g.paths {
				if ok, _ := path.Match(glob, p); ok {
					matched = append(matched, p)
				}
			}
			if len(matched) != 1 {
				t.Errorf("group %s include %q matches %v, want one file", g.Name, glob, matched)
				continue
			}
			if _, err := fs.Stat(fsys, matched[0]); err != nil {
				t.Errorf("group %s include %q: %v", g.Name, glob, err)
			}
			count[matched[0]]++
		}
	}
	adj := r.g.runtimeAdj()
	for _, root := range r.Roots {
		for p := range loads(adj, r.g, root) {
			if count[p] != 1 {
				t.Errorf("%s, which %s loads, is in %d groups", p, root, count[p])
			}
		}
	}

	// A file with glob characters in its name is matched literally.
	if g := literalGlob("ui/[x]*?.png"); g != `ui/\[x]\*\?.png` {
		t.Errorf("literalGlob = %q", g)
	} else if ok, _ := path.Match(g, "ui/[x]*?.png"); !ok {
		t.Errorf("%q does not match its own path", g)
	} else if ok, _ := path.Match(g, "ui/xab.png"); ok {
		t.Errorf("%q matches another path", g)
	}
}

// TestGroupsLoadEverythingARootReaches loads each root's labelled groups through NSGo Game's assets.Manager, headless, and expects exactly the files the root reaches.
func TestGroupsLoadEverythingARootReaches(t *testing.T) {
	dir := groupsProject(t)
	r, f, _ := buildGroups(t, dir, GroupOptions{})
	managers := map[string]*assets.Manager{}
	var pending, failed atomic.Int32
	nsgotest.Start(t, func(cx *core.Scope) core.Node {
		for _, root := range r.Roots {
			m := assets.NewManager(cx, assets.WithFS(os.DirFS(dir)))
			managers[root] = m
			for _, spec := range f.Groups {
				if !slices.Contains(spec.Labels, root) {
					continue
				}
				g := m.Group(spec.Name)
				for _, glob := range spec.Include {
					for _, p := range r.g.paths {
						if ok, _ := path.Match(glob, p); ok {
							g.AddBytes(p, "asset:"+p)
						}
					}
				}
				pending.Add(1)
				m.LoadGroup(spec.Name, func(err error) {
					if err != nil {
						failed.Add(1)
						t.Errorf("loading %s for %s: %v", spec.Name, root, err)
					}
					pending.Add(-1)
				})
			}
		}
		return core.View{}
	}).WaitUntil(10*time.Second, func() bool { return pending.Load() == 0 })
	if failed.Load() > 0 {
		t.FailNow()
	}
	adj := r.g.runtimeAdj()
	for _, root := range r.Roots {
		m := managers[root]
		want := loads(adj, r.g, root)
		var got []string
		for _, name := range m.GroupNames() {
			for _, p := range r.g.paths {
				if data, ok := m.Group(name).Bytes(p); ok {
					disk, err := os.ReadFile(r.g.osPath(p))
					if err != nil || !bytes.Equal(data, disk) {
						t.Errorf("%s loaded %s with other bytes than on disk", root, p)
					}
					got = append(got, p)
				}
			}
		}
		slices.Sort(got)
		if wantList := sortedKeys(want); !slices.Equal(got, wantList) {
			t.Errorf("%s loads %v, want %v", root, got, wantList)
		}
	}
	if !slices.Contains(sortedKeys(loads(adj, r.g, "c.scene.yaml")), "models/hero.glb") {
		t.Error("c.scene.yaml does not load hero.glb through a.scene.yaml")
	}
}

func TestGroupsIsDeterministic(t *testing.T) {
	dir := groupsProject(t)
	var first []byte
	for i := 0; i < 3; i++ {
		_, f, _ := buildGroups(t, dir, GroupOptions{Labels: []GroupLabel{{Label: "models", Pattern: "kind:glb"}}})
		data, err := assets.EncodeGroups(f)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first = data
		} else if !bytes.Equal(data, first) {
			t.Fatalf("run %d differs:\n%s\n%s", i, first, data)
		}
	}
}

func TestCheckGroupsReportsUngroupedOverlapsAndSize(t *testing.T) {
	dir := groupsProject(t)
	r, err := Build(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	f, err := assets.ParseGroups([]byte(`version: 1
groups:
  - name: levels
    include: ["*.scene.yaml", materials/*]
  - name: models
    include: [models/*.glb, models/tex/*]
  - name: everything
    include: [models/hero.glb]
`))
	if err != nil {
		t.Fatal(err)
	}
	rep := CheckGroups(r, f, GroupOptions{MaxBytes: 100})
	codes := map[string][]diag.Diagnostic{}
	for _, d := range rep.Diagnostics {
		codes[d.Code] = append(codes[d.Code], d)
	}
	// textures/orm.png is loaded by every scene but in no group: an error; the orphan only a warning.
	if !slices.Equal(rep.Ungrouped, []string{"textures/orm.png", "textures/orphan.png"}) {
		t.Errorf("ungrouped = %v", rep.Ungrouped)
	}
	if u := codes[diag.CodeAssetUngrouped]; len(u) != 2 || u[0].Severity != diag.Error || !strings.Contains(u[0].Message, "a.scene.yaml, b.scene.yaml, c.scene.yaml") || u[1].Severity != diag.Warning {
		t.Errorf("asset-ungrouped = %+v", u)
	}
	if len(rep.Overlaps) != 1 || rep.Overlaps[0].Path != "models/hero.glb" || !slices.Equal(rep.Overlaps[0].Groups, []string{"models", "everything"}) {
		t.Errorf("overlaps = %+v", rep.Overlaps)
	}
	if o := codes[diag.CodeAssetInTwoGroups]; len(o) != 1 || o[0].Severity != diag.Error || o[0].File != "models/hero.glb" {
		t.Errorf("asset-in-two-groups = %+v", o)
	}
	// Every group is past 100 bytes.
	if s := codes[diag.CodeGroupTooLarge]; len(s) != 3 || s[1].Field != "groups[1]" || s[1].Severity != diag.Error {
		t.Errorf("group-too-large = %+v", s)
	}
	if lv := rep.Groups[0]; !slices.Equal(lv.Files, []string{"a.scene.yaml", "b.scene.yaml", "c.scene.yaml", "materials/floor.material.yaml", "materials/wall.material.yaml"}) {
		t.Errorf("levels resolves to %v", lv.Files)
	}
}

func TestParseGroupLabelAndByteSize(t *testing.T) {
	for s, want := range map[string]GroupLabel{"ui=ui/": {"ui", "ui/"}, "audio=kind:sound": {"audio", "kind:sound"}, "pngs=*.png": {"pngs", "*.png"}} {
		if got, err := ParseGroupLabel(s); err != nil || got != want {
			t.Errorf("ParseGroupLabel(%q) = %+v, %v", s, got, err)
		}
	}
	for _, s := range []string{"ui", "=ui/", "ui=", " ui=ui/", "x=kind:", "x=[a"} {
		if _, err := ParseGroupLabel(s); err == nil {
			t.Errorf("ParseGroupLabel(%q) took it", s)
		}
	}
	for s, want := range map[string]int64{"2MiB": 2 << 20, "512KiB": 512 << 10, "4MB": 4_000_000, "1000": 1000} {
		if got, err := project.ParseByteSize(s); err != nil || got != want {
			t.Errorf("ParseByteSize(%q) = %d, %v", s, got, err)
		}
	}
	if _, err := project.ParseByteSize("4 parsecs"); err == nil {
		t.Error("ParseByteSize took 4 parsecs")
	}
}

func TestPlanSubpackagesMatchesTheLayoutAndLimits(t *testing.T) {
	dir := t.TempDir()
	big := bytes.Repeat([]byte{1}, 3<<20)
	writeFiles(t, dir, map[string][]byte{
		"game.yaml": []byte(`version: 2
name: groups
id: dev.example.groups
appVersion: '1'
window: {width: 1, height: 1}
export:
  presets:
    - name: wechat
      platform: minigame
      targets: [minigame_wechat]
      exclude: ["resources/boot/*.psd"]
      delivery:
        main: [boot]
        subpackages:
          chapter1: [level1, level2]
        remote: [music]
        caps: { main: 4MiB, total: 6MiB }
`),
		"resources/boot/logo.png":   big[:1<<20],
		"resources/boot/source.psd": big,
		"resources/level1/map.bin":  big,
		"resources/level2/map.bin":  big,
		"resources/music/theme.ogg": big,
		"resources/config.json":     []byte("{}"),
	})
	wechat, _ := MiniGamePlatformNamed("wechat")
	plan, ds, err := PlanSubpackages(dir, wechat)
	if err != nil {
		t.Fatal(err)
	}
	// NSGo Game's own planner, on the same measured and filtered resources.
	groups, loose, err := toolingassets.MeasureDir(filepath.Join(dir, "resources"))
	if err != nil {
		t.Fatal(err)
	}
	var kept []toolingassets.Group
	for _, g := range groups {
		if g.Name == "boot" {
			g.Files = g.Files[:1]
		}
		kept = append(kept, g)
	}
	want, _ := toolingassets.LayoutWithOptions(toolingassets.LayoutOptions{Platform: "minigame_wechat", Groups: kept, MainExtras: loose, Delivery: deliveryOf(t, dir)})
	if plan.Preset != "wechat" || plan.Target != "minigame_wechat" || len(plan.Packages) != 2 {
		t.Fatalf("plan = %+v", plan)
	}
	if plan.Packages[0] != (Size{Path: "main", Files: len(want.Main.Files), Bytes: want.Main.Bytes}) || plan.Packages[1] != (Size{Path: "chapter1", Files: 2, Bytes: want.Subpackages[0].Bytes}) {
		t.Errorf("packages = %+v, want main %d and chapter1 %d bytes", plan.Packages, want.Main.Bytes, want.Subpackages[0].Bytes)
	}
	if plan.TotalBytes != want.TotalBytes || plan.RemoteBytes != want.RemoteBytes || plan.RemoteBytes != 3<<20 {
		t.Errorf("total %d remote %d, want %d and %d", plan.TotalBytes, plan.RemoteBytes, want.TotalBytes, want.RemoteBytes)
	}
	// main holds 1 MiB and 2 bytes, chapter1 6 MiB: the 6 MiB total cap is passed, WeChat's 30 MiB is not.
	if len(ds) != 1 || ds[0].Code != diag.CodeSubpackageTooLarge || ds[0].File != "game.yaml" || !strings.Contains(ds[0].Message, "total is") {
		t.Errorf("diagnostics = %+v", ds)
	}

	// Douyin holds a subpackage to 20 MiB, so a 21 MiB chapter fails there and not on WeChat once the caps allow it.
	huge := bytes.Repeat([]byte{2}, 21<<20)
	writeFiles(t, dir, map[string][]byte{"resources/level2/map.bin": huge})
	writeFiles(t, dir, map[string][]byte{"game.yaml": []byte(`version: 2
name: groups
id: dev.example.groups
appVersion: '1'
window: {width: 1, height: 1}
export:
  presets:
    - platform: minigame
      delivery:
        subpackages:
          chapter1: [level1, level2]
          nsgo-app: [music]
`)})
	douyin, _ := MiniGamePlatformNamed("douyin")
	_, ds, err = PlanSubpackages(dir, douyin)
	if err != nil {
		t.Fatal(err)
	}
	var msgs []string
	for _, d := range ds {
		msgs = append(msgs, d.Code+": "+d.Message)
	}
	joined := strings.Join(msgs, "\n")
	for _, s := range []string{"subpackage-invalid: ", "subpackage-too-large: subpackage chapter1 is 24.0 MiB, past the 20.0 MiB a Douyin mini game holds", "subpackage-too-large: the whole game is"} {
		if !strings.Contains(joined, s) {
			t.Errorf("douyin diagnostics lack %q:\n%s", s, joined)
		}
	}
	_, ds, err = PlanSubpackages(dir, wechat)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range ds {
		if d.Code == diag.CodeSubpackageTooLarge && strings.Contains(d.Message, "subpackage chapter1") {
			t.Errorf("WeChat limits a subpackage: %+v", d)
		}
	}
}

func deliveryOf(t *testing.T, dir string) *project.AssetDelivery {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "game.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	f, err := project.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	return f.Export.Presets[0].Delivery
}
