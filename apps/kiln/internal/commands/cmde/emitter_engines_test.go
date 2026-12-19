package cmde

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/unitypackage"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevfx"
	"github.com/nsgo-dev/nsgo-game/pkg/particles"
)

func runEmitter(t *testing.T, args ...string) emitterCLIResult {
	t.Helper()
	var out, errBuf bytes.Buffer
	if code := Run(append([]string{"emitter"}, args...), bytes.NewReader(nil), &out, &errBuf); code != ExitOK {
		t.Fatalf("emitter %v exited %d: %s%s", args, code, errBuf.String(), out.String())
	}
	var doc emitterCLIResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("decode: %v\n%s", err, out.String())
	}
	return doc
}

func TestEmitterEngines(t *testing.T) {
	read := func(dir string) map[string][]byte {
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
	for _, preset := range scenevfx.EmitterPresets() {
		t.Run(preset, func(t *testing.T) {
			var runs []map[string][]byte
			var doc emitterCLIResult
			for _, run := range []string{"a", "b"} {
				dir := filepath.Join(t.TempDir(), run)
				doc = runEmitter(t, "-preset", preset, "-engine", "godot,unity,nsgo,godot", "-unitypackage", filepath.Join(dir, "fx.unitypackage"), "-o", filepath.Join(dir, "fx.json"), "-json")
				runs = append(runs, read(dir))
			}
			var names []string
			for n := range runs[0] {
				names = append(names, n)
				if !bytes.Equal(runs[0][n], runs[1][n]) {
					t.Errorf("%s differs between runs", n)
				}
			}
			slices.Sort(names)
			want := []string{"fx.json", "fx.particles.tscn", "fx.particles.unity.cs", "fx.particles.unity.json", "fx.particles3d.yaml", "fx.unitypackage"}
			if !slices.Equal(names, want) {
				t.Fatalf("files %v, want %v", names, want)
			}
			if len(doc.Engines) != 3 || doc.Engines[0].Engine != "godot" || doc.Engines[1].Engine != "unity" || doc.Engines[2].Engine != "nsgo" {
				t.Fatalf("engines %+v", doc.Engines)
			}
			for _, e := range doc.Engines {
				if len(e.Notes) == 0 {
					t.Errorf("%s reports no notes; every engine approximates Kiln's turbulence or shape", e.Engine)
				}
			}

			var def scenevfx.EmitterDefinition
			if err := json.Unmarshal(runs[0]["fx.json"], &def); err != nil {
				t.Fatal(err)
			}
			cfg, err := particles.UnmarshalConfig3DYAML(runs[0]["fx.particles3d.yaml"])
			if err != nil {
				t.Fatal(err)
			}
			if float64(cfg.Rate) != def.Emission.Rate || cfg.MaxParticles != def.Emission.MaxParticles || len(cfg.SizeCurve) != len(def.SizeOverLife) || len(cfg.ColorCurve) != len(def.ColorOverLife) {
				t.Errorf("particles3d %+v does not match %+v", cfg, def)
			}
			if (cfg.Billboard == particles.BillboardStretched) != (def.Alignment == scenevfx.EmitterAlignVelocity) {
				t.Errorf("billboard %s for alignment %s", cfg.Billboard, def.Alignment)
			}

			tscn := string(runs[0]["fx.particles.tscn"])
			for _, s := range []string{`[sub_resource type="ParticleProcessMaterial"`, `[node name="` + def.Name + `" type="GPUParticles3D"]`, "color_ramp = ", "scale_curve = "} {
				if !strings.Contains(tscn, s) {
					t.Errorf("scene lacks %q", s)
				}
			}
			if hasBurst := strings.Contains(tscn, `[node name="Burst"`); hasBurst != (def.Emission.Burst > 0 && def.Emission.Rate > 0) {
				t.Errorf("Burst node %t for burst %d", hasBurst, def.Emission.Burst)
			}

			assets, err := unitypackage.Decode(bytes.NewReader(runs[0]["fx.unitypackage"]))
			if err != nil {
				t.Fatal(err)
			}
			var packed []string
			for _, a := range assets {
				if a.Folder {
					continue
				}
				packed = append(packed, a.Path)
				if strings.HasSuffix(a.Path, ".cs") {
					if lines := unitypackage.UnguardedEditorLines(a.Data); len(lines) > 0 {
						t.Errorf("%s: UnityEditor outside #if UNITY_EDITOR on lines %v", a.Path, lines)
					}
				}
			}
			slices.Sort(packed)
			if want := []string{"Assets/Kiln/fx/fx.particles.unity.cs", "Assets/Kiln/fx/fx.particles.unity.json"}; !slices.Equal(packed, want) {
				t.Errorf("package holds %v, want %v", packed, want)
			}
		})
	}
}

func TestEmitterEngineUsage(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "em.json")
	for _, args := range [][]string{
		{"emitter", "-o", out, "-engine", "unreal"},
		{"emitter", "-o", out, "-unitypackage", filepath.Join(dir, "x.unitypackage")},
		{"emitter", "-o", out, "-engine", "godot", "-unitypackage", filepath.Join(dir, "x.unitypackage")},
		{"emitter", "-o", out, "-engine", "unity", "-unity-root", "Assets/X"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(args, bytes.NewReader(nil), &stdout, &stderr); code != ExitUsage {
			t.Errorf("%v: exit %d, want a usage error (%s)", args, code, stderr.String())
		}
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("a usage error wrote the emitter")
	}
}
