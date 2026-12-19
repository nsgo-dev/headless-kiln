package texw

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexWorleyCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "edge.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texworley",
		"-out", outPath,
		"-width", "96",
		"-height", "64",
		"-mode", "edge",
		"-metric", "euclidean",
		"-cells", "6",
		"-jitter", "0.85",
		"-octaves", "2",
		"-seed", "11",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texworley exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc twrlResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texworley" || doc.Mode != "edge" || doc.Metric != "euclidean" ||
		doc.Width != 96 || doc.Height != 64 || doc.Cells != 6 || doc.Octaves != 2 || doc.Seed != 11 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.MaxLuma <= doc.MinLuma {
		t.Fatalf("expected non-trivial luma range, got %+v", doc)
	}
	if doc.SeamError > 0.12 {
		t.Fatalf("expected low seamError, got %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 96 || got.Bounds().Dy() != 64 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Plain text mode with cell-color and manhattan metric.
	colorOut := filepath.Join(dir, "cells.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texworley",
		"-out", colorOut,
		"-width", "64",
		"-height", "64",
		"-mode", "cell-color",
		"-metric", "manhattan",
		"-cells", "4",
		"-invert",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texworley text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), colorOut) || !strings.Contains(stdout.String(), "mode=cell-color") || !strings.Contains(stdout.String(), "metric=manhattan") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotColor := clikittest.ReadNRGBA(t, colorOut)
	if gotColor.Bounds().Dx() != 64 || gotColor.Bounds().Dy() != 64 {
		t.Fatalf("unexpected cell-color size: %v", gotColor.Bounds())
	}
}

func TestTexWorleyCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	usageCases := [][]string{
		{"texworley"},
		{"texworley", "extra-arg", "-out", outPath},
		{"texworley", "-mode", "unknown", "-out", outPath},
		{"texworley", "-metric", "minkowski", "-out", outPath},
		{"texworley", "-width", "8", "-out", outPath},
		{"texworley", "-width", "5000", "-out", outPath},
		{"texworley", "-height", "4", "-out", outPath},
		{"texworley", "-cells", "0", "-out", outPath},
		{"texworley", "-cells", "200", "-out", outPath},
		{"texworley", "-octaves", "0", "-out", outPath},
		{"texworley", "-octaves", "8", "-out", outPath},
		{"texworley", "-jitter", "-0.1", "-out", outPath},
		{"texworley", "-jitter", "1.5", "-out", outPath},
		{"texworley", "-smoothness", "-0.1", "-out", outPath},
		{"texworley", "-smoothness", "1.2", "-out", outPath},
	}

	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Verify -json emits a valid failure envelope on usage error.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texworley", "-mode", "bad", "-out", outPath, "-json"}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("expected ExitUsage, got %d; stderr=%s", code, stderr.String())
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "texworley" || failDoc.Error == "" {
		t.Fatalf("unexpected failure json: %+v", failDoc)
	}
}
