package clitests12

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clirestored"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/toonshader"
)

func runToonCLI(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run(args, bytes.NewReader(nil), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// TestShaderPackEngines checks that kiln shader -type pack -engine writes each engine's toon shaders beside the pack, that shader_pack.json lists every parameter the shaders declare, and that its values are the shaders' defaults.
func TestShaderPackEngines(t *testing.T) {
	out := filepath.Join(t.TempDir(), "pack")
	code, stdout, stderr := runToonCLI(t, "shader", "-type", "pack", "-out-dir", out, "-size", "16", "-bands", "4", "-softness", "0.2", "-engine", "godot,unity-urp,unreal", "-outline-color", "#112233", "-outline-width", "3", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit %d\nstderr: %s\nstdout: %s", code, stderr, stdout)
	}
	var doc clirestored.ShaderResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	if strings.Join(doc.Engines, ",") != "godot,unity-urp,unreal" {
		t.Fatalf("engines = %v", doc.Engines)
	}
	for _, f := range []string{"godot/kiln_toon.gdshader", "godot/kiln_toon_outline.gdshader", "godot/kiln_toon.tres", "unity-urp/KilnToon.shader", "unity-urp/KilnToon.shader.meta", "unreal/kiln_toon.py", "unreal/KilnToon.hlsl", "unreal/KilnToonMask.hlsl", "unreal/KilnToonOutline.hlsl"} {
		p := filepath.Join(out, filepath.FromSlash(f))
		if _, err := os.Stat(p); err != nil {
			t.Error(err)
		}
		found := false
		for _, g := range doc.Files {
			found = found || g == p
		}
		if !found {
			t.Errorf("files lacks %s", p)
		}
	}

	data, err := os.ReadFile(filepath.Join(out, "shader_pack.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Parameters map[string]any `json:"parameters"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	names := toonshader.Names()
	if len(manifest.Parameters) != len(names) {
		t.Errorf("shader_pack.json has %d parameters, the shaders %d", len(manifest.Parameters), len(names))
	}
	godot, _ := os.ReadFile(filepath.Join(out, "godot", "kiln_toon.gdshader"))
	outline, _ := os.ReadFile(filepath.Join(out, "godot", "kiln_toon_outline.gdshader"))
	unity, _ := os.ReadFile(filepath.Join(out, "unity-urp", "KilnToon.shader"))
	script, _ := os.ReadFile(filepath.Join(out, "unreal", "kiln_toon.py"))
	gd := append(append([]byte{}, godot...), outline...)
	for _, p := range names {
		if _, ok := manifest.Parameters[p.Name]; !ok {
			t.Errorf("shader_pack.json lacks %s", p.Name)
		}
		if !regexp.MustCompile(`(?m)^uniform \w+ ` + p.Name + ` :`).Match(gd) {
			t.Errorf("godot does not declare %s", p.Name)
		}
		if !regexp.MustCompile(`(?m)^\t\t(\[\w+\] )?` + p.Name + ` \(`).Match(unity) {
			t.Errorf("unity does not declare %s", p.Name)
		}
		if !strings.Contains(string(script), `"`+p.Name+`"`) {
			t.Errorf("unreal does not name %s", p.Name)
		}
	}
	if manifest.Parameters["kiln_bands"] != 4.0 || manifest.Parameters["kiln_softness"] != 0.2 || manifest.Parameters["kiln_outline_color"] != "#112233" || manifest.Parameters["kiln_outline_width"] != 3.0 || manifest.Parameters["kiln_toon_ramp"] != "toon_ramp.png" {
		t.Errorf("parameters = %v", manifest.Parameters)
	}
	for _, want := range []string{"uniform float kiln_bands : hint_range(2.0, 8.0, 1.0) = 4.0;", "uniform float kiln_softness : hint_range(0.0, 1.0) = 0.2;"} {
		if !strings.Contains(string(godot), want) {
			t.Errorf("godot shader lacks %s", want)
		}
	}
	if !strings.Contains(string(outline), "= vec4(0.066667, 0.133333, 0.2, 1.0);") {
		t.Error("godot outline does not default to -outline-color")
	}
	tres, _ := os.ReadFile(filepath.Join(out, "godot", "kiln_toon.tres"))
	if !strings.Contains(string(tres), `path="../toon_ramp.png"`) || !strings.Contains(string(tres), `path="../rim_lut.png"`) {
		t.Errorf("kiln_toon.tres does not read the pack:\n%s", tres)
	}
}

func TestShaderEngineUsageErrors(t *testing.T) {
	dir := t.TempDir()
	for _, args := range [][]string{
		{"shader", "-type", "toon-ramp", "-o", filepath.Join(dir, "r.png"), "-engine", "godot"},
		{"shader", "-type", "rim-lut", "-o", filepath.Join(dir, "r.png"), "-outline-width", "2"},
		{"shader", "-type", "pack", "-out-dir", dir, "-engine", "unity-hdrp"},
		{"shader", "-type", "pack", "-out-dir", dir, "-engine", ","},
		{"shader", "-type", "pack", "-out-dir", dir, "-outline-width", "100"},
		{"shader", "-type", "pack", "-out-dir", dir, "-outline-color", "black"},
	} {
		if code, _, stderr := runToonCLI(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want usage; stderr=%s", args, code, stderr)
		}
	}
}

// TestMaterialExportToon checks kiln material -export -toon end to end: toon materials for every toon engine, from the default pack or one kiln shader wrote.
func TestMaterialExportToon(t *testing.T) {
	dir := t.TempDir()
	glb := clitest4.TexsettingsTestGLB(t, dir)
	pack := filepath.Join(dir, "pack")
	if code, stdout, stderr := runToonCLI(t, "shader", "-type", "pack", "-out-dir", pack, "-size", "16", "-bands", "2", "-outline-width", "5"); code != clicore.ExitOK {
		t.Fatalf("pack: exit %d\n%s%s", code, stdout, stderr)
	}
	out := filepath.Join(dir, "out")
	code, stdout, stderr := runToonCLI(t, "material", "-export", "godot,unity-urp,unreal", "-toon-pack", pack, "-out-dir", out, "-json", glb)
	if code != clicore.ExitOK {
		t.Fatalf("exit %d\nstderr: %s\nstdout: %s", code, stderr, stdout)
	}
	var doc climesh.MaterialExportResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Toon == nil || doc.Toon.Parameters.Bands != 2 || doc.Toon.Parameters.OutlineWidth != 5 {
		t.Fatalf("toon = %+v", doc.Toon)
	}
	for _, m := range doc.Materials {
		if len(m.Assets) != 3 {
			t.Fatalf("%s: %d assets", m.Name, len(m.Assets))
		}
		for _, a := range m.Assets {
			if !strings.Contains(a.Shader, "KilnToon") && !strings.Contains(a.Shader, "kiln_toon") && a.Shader != toonshader.UnityShaderName {
				t.Errorf("%s %s: shader %s", m.Name, a.Target, a.Shader)
			}
			if _, err := os.Stat(filepath.Join(out, filepath.FromSlash(strings.Split(a.File, "#")[0]))); err != nil {
				t.Error(err)
			}
		}
	}
	if code, _, stderr := runToonCLI(t, "material", "-export", "godot", "-toon", "-out-dir", filepath.Join(dir, "default"), glb); code != clicore.ExitOK {
		t.Fatalf("default pack: exit %d: %s", code, stderr)
	}
	for _, args := range [][]string{
		{"material", "-toon", glb},
		{"material", "-export", "unity-hdrp", "-toon", glb},
		{"material", "-export", "godot,mtlx", "-toon", glb},
	} {
		if code, _, stderr := runToonCLI(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want usage; stderr=%s", args, code, stderr)
		}
	}
}
