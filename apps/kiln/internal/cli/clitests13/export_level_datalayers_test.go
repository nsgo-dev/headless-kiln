package clitests13

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// dataLayerTown is a town with street lamps for the night, a ruined quarter for after the siege, a debug gizmo, and a festival banner in a data layer the scene declares itself.
const dataLayerTown = `version: 4
name: town
dataLayers:
  - name: festival
    state: unloaded
layers:
  - name: main
    objects:
      - id: house
        mesh: box
      - id: banner
        mesh: box
        y: 4
        dataLayers: [festival]
      - id: lamp_a
        mesh: sphere
        x: 2
        groups: [night]
      - id: lamp_b
        mesh: sphere
        x: 3
        groups: [night]
      - id: square
        x: -3
        children:
          - id: lamp_c
            mesh: sphere
            groups: [night]
  - name: ruins
    objects:
      - id: ruin_wall
        mesh: box
        x: 5
        children:
          - id: ruin_rubble
            mesh: box
            y: 1
      - id: ruin_tower
        mesh: box
        x: 7
        groups: [night]
  - name: debug
    objects:
      - id: gizmo
        mesh: sphere
        y: 3
`

func writeDataLayerTown(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "town.scene.yaml")
	if err := os.WriteFile(path, []byte(dataLayerTown), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestExportLevelDataLayers(t *testing.T) {
	scenePath := writeDataLayerTown(t)
	out := filepath.Join(t.TempDir(), "lvl")
	rules := "night=group:night:loaded,destroyed=layer:ruins:unloaded,destroyed=id:ruin_*,debug=layer:debug:editor,quest=group:quest_giver"
	code, stdout, stderr := clitest1.RunApp(t, nil, "export", "-level", "nsgo", "-data-layers", rules, "-out-dir", out, "-json", scenePath)
	if code != clicore.ExitOK {
		t.Fatalf("export exit %d\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	var rep clibakemaps.ExportLevelResult
	if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
		t.Fatalf("decode: %v\n%s", err, stdout)
	}

	t.Run("report", func(t *testing.T) {
		got := map[string]string{}
		for _, d := range rep.DataLayers {
			got[d.Name] = d.State + " " + strings.Join(d.Objects, ",")
		}
		want := map[string]string{
			"night":     "loaded lamp_a,lamp_b,lamp_c,ruin_tower",
			"destroyed": "unloaded ruin_wall,ruin_tower",
			"debug":     "active gizmo",
			"quest":     "active ",
		}
		for name, w := range want {
			if got[name] != w {
				t.Errorf("data layer %s = %q, want %q", name, got[name], w)
			}
		}
		if len(got) != len(want) {
			t.Errorf("data layers %v, want %v", got, want)
		}
	})

	t.Run("diagnostics", func(t *testing.T) {
		codes := clitest2.CodesOf(rep.Diagnostics)
		if codes[diag.CodeLevelDataLayerEmpty] != 1 || codes[diag.CodeLevelDataLayerOverlap] != 1 {
			t.Fatalf("codes %v, want one %s and one %s: %+v", codes, diag.CodeLevelDataLayerEmpty, diag.CodeLevelDataLayerOverlap, rep.Diagnostics)
		}
		for _, d := range rep.Diagnostics {
			switch d.Code {
			case diag.CodeLevelDataLayerEmpty:
				if !strings.Contains(d.Message, "quest=group:quest_giver") || d.File != scenePath {
					t.Errorf("empty rule diagnostic %+v", d)
				}
			case diag.CodeLevelDataLayerOverlap:
				// Only ruin_tower joins two layers; ruin_rubble inherits destroyed alone from ruin_wall.
				if d.Object != "ruin_tower" || !strings.Contains(d.Message, "night, destroyed") {
					t.Errorf("overlap diagnostic %+v", d)
				}
			}
		}
	})

	data, err := os.ReadFile(filepath.Join(out, "town.scene.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := sceneformat.Parse(data)
	if err != nil {
		t.Fatalf("parse: %v\n%s", err, data)
	}
	if err := sceneformat.Validate(doc); err != nil {
		t.Fatalf("validate: %v\n%s", err, data)
	}

	t.Run("scene", func(t *testing.T) {
		decls := map[string]sceneformat.DataLayerDoc{}
		for _, d := range doc.DataLayers {
			decls[d.Name] = d
		}
		if decls["festival"].State != sceneformat.DataLayerUnloaded || doc.DataLayers[0].Name != "festival" {
			t.Errorf("the scene's own festival layer is not kept first: %+v", doc.DataLayers)
		}
		if decls["night"].State != sceneformat.DataLayerLoaded || decls["destroyed"].State != sceneformat.DataLayerUnloaded || !decls["debug"].EditorOnly || decls["debug"].State != "" {
			t.Errorf("declarations %+v", doc.DataLayers)
		}
		members := map[string][]string{}
		var walk func(objs []sceneformat.ObjectDoc)
		walk = func(objs []sceneformat.ObjectDoc) {
			for _, o := range objs {
				members[o.ID] = o.DataLayers
				walk(o.Children)
			}
		}
		for _, l := range doc.Layers {
			walk(l.Objects)
		}
		want := map[string][]string{"house": nil, "banner": {"festival"}, "lamp_a": {"night"}, "square": nil, "lamp_c": {"night"}, "ruin_wall": {"destroyed"}, "ruin_rubble": nil, "ruin_tower": {"night", "destroyed"}, "gizmo": {"debug"}}
		for id, w := range want {
			if !slices.Equal(members[id], w) {
				t.Errorf("%s dataLayers = %v, want %v", id, members[id], w)
			}
		}
	})

	t.Run("runtime", func(t *testing.T) {
		built, err := sceneformat.Build(doc, nil)
		if err != nil {
			t.Fatalf("build: %v", err)
		}
		// state is what the running scene holds of an object: gone, loaded (instanced but paused) or active.
		state := func(id string) string {
			bo := built.Object(id)
			switch {
			case bo == nil:
				return "gone"
			case bo.Active():
				return "active"
			}
			return "loaded"
		}
		check := func(when string, want map[string]string) {
			t.Helper()
			for id, w := range want {
				if got := state(id); got != w {
					t.Errorf("%s: %s is %s, want %s", when, id, got, w)
				}
			}
		}
		check("at start", map[string]string{"banner": "gone", "house": "active", "lamp_a": "loaded", "lamp_c": "loaded", "ruin_wall": "gone", "ruin_rubble": "gone", "ruin_tower": "gone", "gizmo": "active"})
		if err := built.SetDataLayer("destroyed", sceneformat.DataLayerActive); err != nil {
			t.Fatal(err)
		}
		check("after the siege", map[string]string{"ruin_wall": "active", "ruin_rubble": "active", "ruin_tower": "loaded", "house": "active"})
		if err := built.SetDataLayer("night", sceneformat.DataLayerActive); err != nil {
			t.Fatal(err)
		}
		check("at night", map[string]string{"lamp_a": "active", "lamp_b": "active", "lamp_c": "active", "ruin_tower": "active"})
		if err := built.SetDataLayer("night", sceneformat.DataLayerUnloaded); err != nil {
			t.Fatal(err)
		}
		check("by day", map[string]string{"lamp_a": "gone", "lamp_c": "gone", "ruin_tower": "gone", "ruin_wall": "active", "square": "active"})
	})
}

func TestExportLevelDataLayersUsage(t *testing.T) {
	scenePath := writeDataLayerTown(t)
	out := filepath.Join(t.TempDir(), "lvl")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"-level", "godot", "-data-layers", "night=group:night"}, "needs -level nsgo"},
		{[]string{"-data-layers", "night=group:night", "-o", filepath.Join(out, "x.glb")}, "need -level"},
		{[]string{"-level", "nsgo", "-data-layers", "night=tag:night"}, "matcher must be one of group, id, layer"},
		{[]string{"-level", "nsgo", "-data-layers", "night=group:night:dusk"}, `state "dusk"`},
		{[]string{"-level", "nsgo", "-data-layers", "night=group"}, "matcher must be one of"},
		{[]string{"-level", "nsgo", "-data-layers", "=group:night"}, "want layer=matcher:value"},
		{[]string{"-level", "nsgo", "-data-layers", "x=id:[a"}, "bad glob"},
		{[]string{"-level", "nsgo", "-data-layers", "night=group:night:loaded,night=id:lamp_*:unloaded"}, `data layer "night" is already loaded`},
	} {
		args := append([]string{"export"}, tc.args...)
		args = append(args, "-out-dir", out, scenePath)
		code, _, stderr := clitest1.RunApp(t, nil, args...)
		if code != clicore.ExitUsage || !strings.Contains(stderr, tc.want) {
			t.Errorf("%v: exit %d, stderr %q, want usage error with %q", tc.args, code, stderr, tc.want)
		}
	}
	code, _, stderr := clitest1.RunApp(t, nil, "export", "-level", "nsgo", "-data-layers", "festival=group:night", "-out-dir", out, scenePath)
	if code == clicore.ExitOK || !strings.Contains(stderr, `the scene already declares data layer "festival"`) {
		t.Errorf("a rule naming the scene's own layer: exit %d, stderr %q", code, stderr)
	}
}
