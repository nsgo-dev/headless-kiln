package meshcr

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMeshCryoPodRackHibernationRackMatchesCryoTubeRack(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "rack.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "cryopodrack", "-style", "hibernation-rack", "-bays", "3", "-open", "1", "-seed", "5", "-json", "-o", out}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh cryopodrack hibernation-rack exit %d, stderr=%s", code, stderr.String())
	}
	var doc mcrtbResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Style != "rack" || doc.Tiers != 3 || !doc.Open || !doc.Glow || doc.Seed != 5 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	want := filepath.Join(dir, "want.glb")
	opts := mcrtbDefaultOptions()
	opts.Style = "rack"
	opts.Tiers = 3
	opts.Open = true
	opts.Seed = 5
	if _, err := mcrtbWriteGLB(want, opts); err != nil {
		t.Fatalf("write want: %v", err)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	wantBytes, err := os.ReadFile(want)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, wantBytes) {
		t.Fatalf("hibernation-rack bytes differ from the cryotube rack builder (%d vs %d)", len(got), len(wantBytes))
	}
}

func TestMeshCryoPodRackHibernationRackUsageErrors(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out.glb")
	cases := [][]string{
		{"gen", "mesh", "cryopodrack", "-style", "hibernation-rack", "-bays", "0", "-o", out},
		{"gen", "mesh", "cryopodrack", "-style", "hibernation-rack", "-bays", "4", "-o", out},
		{"gen", "mesh", "cryopodrack", "-style", "hibernation-rack", "-open", "0.5", "-o", out},
		{"gen", "mesh", "cryopodrack", "-style", "hibernation-rack", "-material", "colony", "-o", out},
		{"gen", "mesh", "cryopodrack", "-style", "hibernation-rack", "-width", "-1", "-o", out},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: expected ExitUsage, got %d (stderr=%s)", args, code, stderr.String())
		}
	}

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "cryotube", "-style", "rack", "-o", out}, nil, &stdout, &stderr); code != ExitUsage || !strings.Contains(stderr.String(), "cryopodrack") || !strings.Contains(stderr.String(), "-style hibernation-rack") {
		t.Fatalf("gen mesh cryotube -style rack: exit %d, stderr=%s", code, stderr.String())
	}
}
