package clitests6

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
)

func TestMaterialExportCLI(t *testing.T) {
	dir := t.TempDir()
	glb := clitest4.TexsettingsTestGLB(t, dir)
	out := filepath.Join(dir, "out")
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"material", "-export", "unity-urp,godot", "-out-dir", out, "-json", glb}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc climesh.MaterialExportResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("%v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "material" || len(doc.Materials) != 2 || len(doc.Targets) != 2 {
		t.Fatalf("doc = %s", stdout.String())
	}
	for _, m := range doc.Materials {
		if len(m.Assets) != 2 {
			t.Fatalf("%s: %d assets", m.Name, len(m.Assets))
		}
		for _, a := range m.Assets {
			if _, err := os.Stat(filepath.Join(out, filepath.FromSlash(a.File))); err != nil {
				t.Error(err)
			}
		}
	}
	if _, err := os.Stat(filepath.Join(out, "materials.json")); err != nil {
		t.Error(err)
	}
}

func TestMaterialExportUsageErrors(t *testing.T) {
	dir := t.TempDir()
	glb := clitest4.TexsettingsTestGLB(t, dir)
	for _, args := range [][]string{
		{"material", "-export", "unity-urp"},
		{"material", "-export", "blender", glb},
		{"material", "-export", ",", glb},
		{"material", "-out-dir", dir, glb},
		{"material", "-export", "godot", "-shape", "box", glb},
		{"material", "-export", "godot", filepath.Join(dir, "a.material.yaml")},
		{"material", "-mtlx-shader", "openpbr", glb},
		{"material", "-export", "godot", "-mtlx-shader", "openpbr", glb},
		{"material", "-export", "mtlx", "-mtlx-shader", "gltf_pbr", glb},
		{"material", "-shading-map", "*=skin", glb},
		{"material", "-export", "godot", "-shading-map", "*=metal", glb},
		{"material", "-export", "godot", "-shading-map", "skin", glb},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want ExitUsage", args, code)
		}
	}
}

func TestMaterialExportMtlxCLI(t *testing.T) {
	dir := t.TempDir()
	glb := clitest4.TexsettingsTestGLB(t, dir)
	out := filepath.Join(dir, "out")
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"material", "-export", "godot,mtlx", "-mtlx-shader", "standard_surface", "-out-dir", out, "-json", glb}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc climesh.MaterialExportResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("%v\n%s", err, stdout.String())
	}
	mtlx := 0
	for _, m := range doc.Materials {
		for _, a := range m.Assets {
			if a.Target != "mtlx" {
				continue
			}
			mtlx++
			if a.File != "mtlx/"+m.Name+".mtlx" || a.Shader != "ND_standard_surface_surfaceshader" {
				t.Errorf("%s: mtlx asset %+v", m.Name, a)
			}
			data, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(a.File)))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Contains(data, []byte("<standard_surface ")) {
				t.Errorf("%s does not hold a standard_surface:\n%s", a.File, data)
			}
		}
	}
	if mtlx != len(doc.Materials) || mtlx == 0 {
		t.Fatalf("%d mtlx assets for %d materials", mtlx, len(doc.Materials))
	}
}

// TestMaterialExportShadingCLI exports matlib's skin swatch, whose tag material -export reads, and maps roles with -shading-map.
func TestMaterialExportShadingCLI(t *testing.T) {
	dir := t.TempDir()
	skin := filepath.Join(dir, "skin.glb")
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"matlib", "-swatch", "skin", "-o", skin}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("matlib exit %d, stderr=%s", code, stderr.String())
	}
	export := func(model string, extra ...string) climesh.MaterialExportResult {
		t.Helper()
		stdout.Reset()
		stderr.Reset()
		args := append([]string{"material", "-export", "unity-hdrp,godot", "-out-dir", filepath.Join(dir, "out"), "-json"}, extra...)
		if code := cliassetgraph.Run(append(args, model), nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
		}
		var doc climesh.MaterialExportResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("%v\n%s", err, stdout.String())
		}
		return doc
	}
	if ms := export(skin).Materials; len(ms) != 1 || ms[0].Shading != "skin" || ms[0].ShadingFrom != "extras" || ms[0].Assets[0].Shader != "HDRP/Lit" {
		t.Errorf("matlib -swatch skin exports as %+v", ms)
	}
	for _, m := range export(skin, "-shading-map", "*=hair").Materials {
		if m.Shading != "hair" || m.ShadingFrom != "map" || m.Assets[0].Shader != "HDRP/Hair" {
			t.Errorf("%s: shading %q from %q, HDRP shader %s", m.Name, m.Shading, m.ShadingFrom, m.Assets[0].Shader)
		}
	}
	for _, m := range export(skin, "-shading-map", "*=none").Materials {
		if m.Shading != "" {
			t.Errorf("%s: shading %q with every role off", m.Name, m.Shading)
		}
	}
}
