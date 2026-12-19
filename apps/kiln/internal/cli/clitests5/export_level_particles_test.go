package clitests5

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/particles"
)

// levelParticlesScene has a ground to place and two emitters of one file, one without autostart.
const levelParticlesScene = `version: 4
name: Yard
layers:
  - name: main
    objects:
      - id: ground
        scaleX: 4
        scaleZ: 4
        mesh: plane
      - id: fountain
        x: -0.6
        particles3d:
          file: fountain.particles3d.yaml
          autostart: true
      - id: idle
        x: 1
        particles3d:
          file: fountain.particles3d.yaml
`

// TestExportLevelParticles checks that a scene's particles3d emitters reach each engine's level: a particle scene instanced under the object in Godot, a prefab the Unity level places, the emitter file on the object in NSGo Game, and a note for Unreal.
func TestExportLevelParticles(t *testing.T) {
	src := t.TempDir()
	fountain, err := os.ReadFile("testdata/fountain.particles3d.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "fountain.particles3d.yaml"), fountain, 0o644); err != nil {
		t.Fatal(err)
	}
	scenePath := filepath.Join(src, "yard.scene.yaml")
	if err := os.WriteFile(scenePath, []byte(levelParticlesScene), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "lvl")
	pkg := filepath.Join(t.TempDir(), "lvl.unitypackage")
	code, stdout, stderr := clitest1.RunApp(t, nil, "export", "-level", "godot,unity,nsgo,unreal", "-out-dir", out, "-unitypackage", pkg, "-json", scenePath)
	if code != 0 {
		t.Fatalf("export -level exit %d\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	var rep clibakemaps.ExportLevelResult
	if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
		t.Fatalf("decode: %v\n%s", err, stdout)
	}
	files := map[string][]string{}
	notes := map[string][]string{}
	for _, e := range rep.Engines {
		files[e.Engine], notes[e.Engine] = e.Files, e.Notes
	}
	read := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(out, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}

	t.Run("godot", func(t *testing.T) {
		for _, f := range []string{"yard.tscn", "fountain.particles.tscn", "idle.particles.tscn"} {
			if !slices.Contains(files["godot"], f) {
				t.Errorf("godot files %v lack %s", files["godot"], f)
			}
		}
		level := read("yard.tscn")
		for _, s := range []string{
			`[ext_resource type="PackedScene" path="fountain.particles.tscn" id="p1_fountain"]`,
			`[node name="Particles" parent="fountain" instance=ExtResource("p1_fountain")]`,
			`[node name="Particles" parent="idle" instance=ExtResource("p2_idle")]`,
		} {
			if !strings.Contains(level, s) {
				t.Errorf("level lacks %q:\n%s", s, level)
			}
		}
		fx := read("fountain.particles.tscn")
		for _, s := range []string{`[node name="fountain" type="GPUParticles3D"]`, "amount = 60", "emission_ring_radius = 0.1", "gravity = Vector3(0, -2, 0)"} {
			if !strings.Contains(fx, s) {
				t.Errorf("fountain lacks %q:\n%s", s, fx)
			}
		}
		if !strings.Contains(read("idle.particles.tscn"), "emitting = false") {
			t.Error("the emitter without autostart emits")
		}
	})

	t.Run("unity", func(t *testing.T) {
		var doc struct {
			Nodes []struct {
				Name      string `json:"name"`
				Particles string `json:"particles"`
			} `json:"nodes"`
		}
		if err := json.Unmarshal([]byte(read("yard.unity.json")), &doc); err != nil {
			t.Fatal(err)
		}
		got := map[string]string{}
		for _, n := range doc.Nodes {
			got[n.Name] = n.Particles
		}
		if got["fountain"] != "fountain.prefab" || got["idle"] != "idle.prefab" || got["ground"] != "" {
			t.Errorf("node particles %v", got)
		}
		if s := read("yard.unity.cs"); !strings.Contains(s, "AddParticles(go, dir, n.particles)") || !strings.Contains(s, "Tools > Kiln > Build Particles > yard") {
			t.Error("the level script does not place the particle prefabs")
		}
		if !strings.Contains(read("yard.particles.unity.json"), `"playOnAwake": false`) {
			t.Error("the emitter without autostart plays on awake")
		}
		assets := clitest4.ReadUnityPackage(t, pkg, "Assets/Kiln/yard")
		for _, f := range []string{"yard.particles.unity.json", "yard.particles.unity.cs"} {
			if _, ok := assets["Assets/Kiln/yard/"+f]; !ok {
				t.Errorf("package lacks %s", f)
			}
		}
	})

	t.Run("nsgo", func(t *testing.T) {
		cfg, err := particles.LoadConfig3DFile(filepath.Join(out, "fountain.particles3d.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Rate != 60 || cfg.Seed != 7 {
			t.Errorf("fountain config %+v", cfg)
		}
		sc, ds, err := sceneclothedit1.Load(filepath.Join(out, "yard.scene.yaml"), scenecore2.LoadOptions{})
		if err != nil {
			t.Fatalf("load the level: %v %v", err, ds)
		}
		if len(sc.Built.Emitters3D) != 2 {
			t.Fatalf("level has %d emitters, want 2", len(sc.Built.Emitters3D))
		}
		if fountain := sc.Built.Emitter3D("fountain"); fountain == nil || !fountain.Autostart {
			t.Error("the fountain does not autostart")
		}
		if idle := sc.Built.Emitter3D("idle"); idle == nil || idle.Autostart {
			t.Error("the idle emitter autostarts")
		}
	})

	t.Run("unreal", func(t *testing.T) {
		if !slicesContainsPrefix(notes["unreal"], "particles3d emitters are not carried to Unreal: fountain, idle") {
			t.Errorf("unreal notes %q", notes["unreal"])
		}
	})
}
