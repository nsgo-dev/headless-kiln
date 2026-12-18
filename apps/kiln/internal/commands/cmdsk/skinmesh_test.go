package cmdsk

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSkinMeshYAMLWithRigAndJSON(t *testing.T) {
	dir := t.TempDir()
	specPath := filepath.Join(dir, "tree.skin.yaml")
	const yml = `
nodes:
  - {id: root, pos: [0, 0, 0], radius: 0.18}
  - {id: trunk, pos: [0, 1.0, 0], radius: 0.12}
  - {id: branch_l, pos: [-0.6, 1.7, 0.1], radius: 0.05}
  - {id: branch_r, pos: [0.5, 1.8, -0.1], radius: 0.04}
edges:
  - [root, trunk]
  - [trunk, branch_l]
  - [trunk, branch_r]
`
	if err := os.WriteFile(specPath, []byte(yml), 0o644); err != nil {
		t.Fatalf("write spec: %v", err)
	}
	outPath := filepath.Join(dir, "tree.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{"skinmesh", specPath, "-resolution", "24", "-smooth", "1", "-rig", "-color", "#6e5239", "-o", outPath, "-json"}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln skinmesh exited %d: stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc skinmeshResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\nstdout=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "skinmesh" {
		t.Fatalf("unexpected result header: %+v", doc.Result)
	}
	if doc.Bytes <= 0 || doc.Meshes != 1 {
		t.Fatalf("unexpected export counts: bytes=%d meshes=%d", doc.Bytes, doc.Meshes)
	}
	if !doc.Stats.Watertight {
		t.Fatalf("expected watertight mesh")
	}
	if !doc.Stats.Rigged || doc.Stats.Joints != 4 || doc.Stats.Root != "root" {
		t.Fatalf("expected 4-joint rig rooted at 'root', got %+v", doc.Stats)
	}
	if info, err := os.Stat(outPath); err != nil || info.Size() != int64(doc.Bytes) {
		t.Fatalf("output GLB mismatch: err=%v info=%v want=%d", err, info, doc.Bytes)
	}
}

func TestSkinMeshInlineEdgesFlag(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "antler.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"skinmesh",
		"-edges", "0,0,0:0.15 -> 0,0.8,0:0.10; 0,0.8,0 -> -0.4,1.3,0:0.05; 0,0.8,0 -> 0.4,1.3,0:0.05",
		"-resolution", "20",
		"-o", outPath,
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln skinmesh -edges exited %d: stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "watertight=true") {
		t.Fatalf("expected watertight=true in output, got: %s", stdout.String())
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("expected output file at %s: %v", outPath, err)
	}
}

func TestSkinMeshUsageErrors(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"skinmesh", "-o", "out.glb"}, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
		t.Errorf("missing input: got exit %d, want %d", code, ExitUsage)
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"skinmesh", "-edges", "0,0,0 -> 0,1,0"}, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
		t.Errorf("missing -o: got exit %d, want %d", code, ExitUsage)
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"skinmesh", "-edges", "0,0,0 -> 0,1,0", "-o", "out.obj"}, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
		t.Errorf("non-glb -o: got exit %d, want %d", code, ExitUsage)
	}
}
