package meshma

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

func TestMeshMailboxCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outSuburban := filepath.Join(dir, "suburban.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "mailbox",
		"-style", "suburban",
		"-height", "1.35",
		"-flag-up",
		"-open-angle", "45",
		"-body-color", "#2c3440",
		"-post-color", "#825a3c",
		"-flag-color", "#e02424",
		"-seed", "7",
		"-json",
		"-o", outSuburban,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh mailbox exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mmlbResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outSuburban ||
		doc.Style != "suburban" || !doc.FlagUp || doc.OpenAngle != 45 ||
		doc.BodyColor != "#2c3440" || doc.PostColor != "#825a3c" || doc.FlagColor != "#e02424" ||
		doc.Seed != 7 || doc.Submeshes != 3 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.BoundsMin[1] != 0 || math.Abs(doc.BoundsMax[1]-1.35) > 1e-3 {
		t.Fatalf("unexpected vertical bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	raw, err := os.ReadFile(outSuburban)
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

	// Plain text run for all remaining styles.
	for _, style := range []string{"pillar", "street", "japanese", "wall"} {
		outPath := filepath.Join(dir, style+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "mailbox",
			"-style", style,
			"-o", outPath,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh mailbox %s plain exit %d, stderr=%s", style, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), outPath) ||
			!strings.Contains(stdout.String(), "style="+style) ||
			!strings.Contains(stdout.String(), "submeshes=3") {
			t.Fatalf("unexpected plain stdout for %s: %q", style, stdout.String())
		}
	}
}

func TestMeshMailboxCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "mailbox"},
		{"gen", "mesh", "mailbox", "extra.glb", "-o", outPath},
		{"gen", "mesh", "mailbox", "-style", "owl", "-o", outPath},
		{"gen", "mesh", "mailbox", "-height", "0", "-o", outPath},
		{"gen", "mesh", "mailbox", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "mailbox", "-open-angle", "-5", "-o", outPath},
		{"gen", "mesh", "mailbox", "-open-angle", "120", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex colors fail in author layer (ExitFailed).
	for _, badFlag := range [][]string{
		{"gen", "mesh", "mailbox", "-body-color", "invalid", "-o", outPath},
		{"gen", "mesh", "mailbox", "-post-color", "#12345", "-o", outPath},
		{"gen", "mesh", "mailbox", "-flag-color", "#gggggg", "-o", outPath},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(badFlag, nil, &stdout, &stderr); code != ExitFailed {
			t.Fatalf("args %v: got exit %d, want ExitFailed (%d); stderr=%s", badFlag, code, ExitFailed, stderr.String())
		}
	}
}
