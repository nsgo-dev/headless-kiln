package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestMaterialExportCLI(t *testing.T) {
	dir := t.TempDir()
	glb := texsettingsTestGLB(t, dir)
	out := filepath.Join(dir, "out")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"material", "-export", "unity-urp,godot", "-out-dir", out, "-json", glb}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc materialExportResult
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
	glb := texsettingsTestGLB(t, dir)
	for _, args := range [][]string{
		{"material", "-export", "unity-urp"},
		{"material", "-export", "blender", glb},
		{"material", "-export", ",", glb},
		{"material", "-out-dir", dir, glb},
		{"material", "-export", "godot", "-shape", "box", glb},
		{"material", "-export", "godot", filepath.Join(dir, "a.material.yaml")},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Errorf("%v: exit %d, want ExitUsage", args, code)
		}
	}
}
