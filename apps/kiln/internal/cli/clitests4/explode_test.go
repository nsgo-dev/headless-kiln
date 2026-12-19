package clitests4

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climatops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestExplodeCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "assembly.glb")
	outPath := filepath.Join(dir, "assembly-exploded.glb")
	clitest1.MexpWriteTestAssemblyGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{
		"explode", inPath,
		"-factor", "0.5",
		"-axis", "radial",
		"-by", "islands",
		"-weld-tol", "1e-5",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("explode exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc climatops.MexpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "explode" || doc.Output != outPath ||
		doc.PartCount != 2 || doc.TotalTriangles != 24 || doc.MaxDisplacement <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}

	// Plain text run with -by primitives -axis x -uniform.
	outPrim := filepath.Join(dir, "assembly-prim.glb")
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{
		"explode", inPath,
		"-axis", "x",
		"-by", "primitives",
		"-uniform",
		"-o", outPrim,
	}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("explode primitives exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPrim) || !strings.Contains(stdout.String(), "2 parts") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestExplodeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "assembly.glb")
	outPath := filepath.Join(dir, "out.glb")
	clitest1.MexpWriteTestAssemblyGLB(t, inPath)

	cases := [][]string{
		{"explode"},
		{"explode", inPath},
		{"explode", inPath, "-factor", "-0.5", "-o", outPath},
		{"explode", inPath, "-axis", "diag", "-o", outPath},
		{"explode", inPath, "-by", "faces", "-o", outPath},
		{"explode", inPath, "-weld-tol", "0", "-o", outPath},
		{"explode", inPath, "-weld-tol", "-1e-5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, clicore.ExitUsage, stderr.String())
		}
	}
}
