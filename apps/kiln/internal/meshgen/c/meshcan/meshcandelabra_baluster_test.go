package meshcan

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestMeshCandelabraBalusterPreset(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "baluster.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "candelabra", "-style", "baluster", "-arms", "5", "-lit=false", "-o", out}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh candelabra -style baluster exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "preset=baluster") || !strings.Contains(stdout.String(), "arms=5") || !strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain output: %q", stdout.String())
	}

	stdout.Reset()
	if code := Run([]string{"gen", "mesh", "candelabra", "-style", "baluster", "-json", "-o", out}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh candelabra -style baluster -json exit %d, stderr=%s", code, stderr.String())
	}
	var doc mcndBalusterResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v", err)
	}
	if doc.Style != "candelabra" || doc.Lights != 8 || !doc.Lit || doc.Triangles <= 0 {
		t.Fatalf("unexpected report: %+v", doc)
	}

	for _, args := range [][]string{
		{"-style", "baluster", "-arms", "3"},
		{"-style", "baluster", "-finish", "silver"},
		{"-style", "baluster", "-radius", "0"},
		{"-style", "table", "-radius", "0.5"},
		{"-style", "table", "-glow-color", "#ffffff"},
	} {
		stderr.Reset()
		if code := Run(append([]string{"gen", "mesh", "candelabra", "-o", out}, args...), nil, &stdout, &stderr); code != ExitUsage {
			t.Errorf("%v: exit %d, want %d (stderr=%s)", args, code, ExitUsage, stderr.String())
		}
	}
}
