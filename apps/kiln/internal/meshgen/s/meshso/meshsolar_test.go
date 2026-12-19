package meshso

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshSolarCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outTracker := filepath.Join(dir, "tracker_solar.glb")

	// JSON tracker run with custom panels, tilt, yaw, and colors.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshsolar",
		"-style", "tracker",
		"-panels", "4",
		"-tilt", "42.5",
		"-yaw", "-35",
		"-cell-color", "#142f66",
		"-frame-color", "#b8c0c8",
		"-base-color", "#777c82",
		"-json",
		"-o", outTracker,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshsolar tracker exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mslrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshsolar" || doc.Output != outTracker ||
		doc.Style != "tracker" || doc.Panels != 4 || doc.Tilt != 42.5 || doc.Yaw != -35 ||
		doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outTracker)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 5 {
		t.Fatalf("expected multi-material tracker GLB, got %d materials", len(g.Materials))
	}

	// Plain text array run (defaults).
	outArray := filepath.Join(dir, "array_solar.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshsolar",
		"-o", outArray,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshsolar array exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outArray) ||
		!strings.Contains(stdout.String(), "style=array") ||
		!strings.Contains(stdout.String(), "panels=3") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// Smoke-test remaining styles via CLI JSON output.
	for _, st := range []string{"rooftop", "portable", "wing"} {
		out := filepath.Join(dir, st+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"meshsolar",
			"-style", st,
			"-panels", "2",
			"-tilt", "25",
			"-json",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("meshsolar %s exit %d, stderr=%s", st, code, stderr.String())
		}
		var stDoc mslrResult
		if err := json.Unmarshal(stdout.Bytes(), &stDoc); err != nil {
			t.Fatalf("unmarshal %s json: %v", st, err)
		}
		if !stDoc.OK || stDoc.Style != st || stDoc.Panels != 2 || stDoc.Triangles <= 0 {
			t.Fatalf("unexpected %s doc: %+v", st, stDoc)
		}
	}
}

func TestMeshSolarCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"meshsolar"}},
		{"extra positional arg", []string{"meshsolar", "-o", out, "extra"}},
		{"bad style", []string{"meshsolar", "-style", "nuclear", "-o", out}},
		{"panels too low", []string{"meshsolar", "-panels", "0", "-o", out}},
		{"panels too high", []string{"meshsolar", "-panels", "9", "-o", out}},
		{"tilt negative", []string{"meshsolar", "-tilt", "-1", "-o", out}},
		{"tilt too high", []string{"meshsolar", "-tilt", "90", "-o", out}},
		{"yaw out of range", []string{"meshsolar", "-yaw", "220", "-o", out}},
		{"bad cell color", []string{"meshsolar", "-cell-color", "nothex", "-o", out}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code == ExitOK {
				t.Fatalf("expected non-zero exit for %s, got ExitOK (stdout=%s)", tc.name, stdout.String())
			}
		})
	}
}
