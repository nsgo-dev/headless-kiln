package meshcl

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshClockCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outStreet := filepath.Join(dir, "street_clock.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshclock",
		"-style", "street",
		"-hour", "4",
		"-minute", "20",
		"-height", "3.4",
		"-case-color", "#1d2228",
		"-dial-color", "#fff8e8",
		"-hand-color", "#d4a84f",
		"-json",
		"-o", outStreet,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshclock exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mclkResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshclock" || doc.Output != outStreet ||
		doc.Style != "street" || doc.Hour != 4 || doc.Minute != 20 || !doc.Lit ||
		doc.Submeshes != 3 || doc.CaseColor != "#1d2228" || doc.DialColor != "#fff8e8" ||
		doc.HandColor != "#d4a84f" || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.BoundsMin[1] != 0 || math.Abs(doc.BoundsMax[1]-3.4) > 1e-3 {
		t.Fatalf("unexpected vertical bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	raw, err := os.ReadFile(outStreet)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 3 {
		t.Fatalf("expected 3 glTF materials, got %d", len(g.Materials))
	}

	// Explicit -lit=false on street overrides default true.
	outStreetUnlit := filepath.Join(dir, "street_unlit.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshclock",
		"-style", "street",
		"-lit=false",
		"-json",
		"-o", outStreetUnlit,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshclock street -lit=false exit %d, stderr=%s", code, stderr.String())
	}
	var docUnlit mclkResult
	if err := json.Unmarshal(stdout.Bytes(), &docUnlit); err != nil {
		t.Fatalf("unmarshal json: %v", err)
	}
	if docUnlit.Lit {
		t.Fatalf("expected explicit -lit=false to override street default")
	}

	// Plain text run with default grandfather style.
	outGF := filepath.Join(dir, "grandfather.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshclock",
		"-o", outGF,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshclock plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outGF) ||
		!strings.Contains(stdout.String(), "style=grandfather") ||
		!strings.Contains(stdout.String(), "submeshes=3") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshClockCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"meshclock"},
		{"meshclock", "extra.glb", "-o", outPath},
		{"meshclock", "-style", "sundial", "-o", outPath},
		{"meshclock", "-hour", "-1", "-o", outPath},
		{"meshclock", "-hour", "13", "-o", outPath},
		{"meshclock", "-minute", "-5", "-o", outPath},
		{"meshclock", "-minute", "65", "-o", outPath},
		{"meshclock", "-height", "-1", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex colors fail in author layer (ExitFailed).
	for _, badFlag := range [][]string{
		{"meshclock", "-case-color", "invalid", "-o", outPath},
		{"meshclock", "-dial-color", "#12345", "-o", outPath},
		{"meshclock", "-hand-color", "#gggggg", "-o", outPath},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(badFlag, nil, &stdout, &stderr); code != ExitFailed {
			t.Fatalf("args %v: got exit %d, want ExitFailed (%d); stderr=%s", badFlag, code, ExitFailed, stderr.String())
		}
	}
}
