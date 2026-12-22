package texd

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexDamageCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "slime_splatter.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "damage",
		"-out", outPath,
		"-size", "128",
		"-style", "splatter",
		"-intensity", "1.1",
		"-radius", "0.78",
		"-color", "#33cc44",
		"-seed", "19",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texdamage exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tdmgResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
		doc.Size != 128 || doc.Style != "splatter" || doc.Seed != 19 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Coverage <= 0.01 || doc.PeakAlpha <= 180 {
		t.Fatalf("expected non-empty decal report, got %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 128 || got.Bounds().Dy() != 128 {
		t.Fatalf("unexpected output bounds: %v", got.Bounds())
	}
	if got.NRGBAAt(0, 0).A != 0 || got.NRGBAAt(127, 0).A != 0 ||
		got.NRGBAAt(0, 127).A != 0 || got.NRGBAAt(127, 127).A != 0 {
		t.Fatalf("expected zero alpha at all four outer corners")
	}

	// Plain text mode with default bullet style.
	bulletOut := filepath.Join(dir, "bullet.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "damage",
		"-out", bulletOut,
		"-size", "64",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texdamage text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), bulletOut) || !strings.Contains(stdout.String(), "style=bullet") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotBullet := clikittest.ReadNRGBA(t, bulletOut)
	if gotBullet.Bounds().Dx() != 64 || gotBullet.Bounds().Dy() != 64 {
		t.Fatalf("unexpected bullet bounds: %v", gotBullet.Bounds())
	}
}

func TestTexDamageCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "damage"},
		{"gen", "tex", "damage", "extra-arg", "-out", outPath},
		{"gen", "tex", "damage", "-out", outPath, "-size", "16"},
		{"gen", "tex", "damage", "-out", outPath, "-size", "4096"},
		{"gen", "tex", "damage", "-out", outPath, "-style", "unknown"},
		{"gen", "tex", "damage", "-out", outPath, "-intensity", "0"},
		{"gen", "tex", "damage", "-out", outPath, "-intensity", "2.5"},
		{"gen", "tex", "damage", "-out", outPath, "-radius", "0.05"},
		{"gen", "tex", "damage", "-out", outPath, "-radius", "0.99"},
		{"gen", "tex", "damage", "-out", outPath, "-color", "notacolor"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "damage", "-out", outPath, "-style", "bad", "-json"}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("json usage error exit %d, want ExitUsage (%d); stderr=%s", code, ExitUsage, stderr.String())
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "gen" || failDoc.Error == "" {
		t.Fatalf("unexpected failure json: %+v", failDoc)
	}
}
