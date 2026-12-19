package clitests8

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
)

func TestCLIProxy_VHACDAndManifestAndGLB(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "wall_corner.glb")
	outGLB := filepath.Join(dir, "colliders.glb")
	outManifest := filepath.Join(dir, "colliders.json")

	// L-shaped concave mesh.
	clitest2.WriteHitboxTestBoxesGLB(t, inPath, [][6]float32{
		{0, 0, 0, 2.0, 1.0, 0.5},
		{0, 0, 0.5, 0.5, 1.0, 2.0},
	})

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"proxy", inPath,
		"-mode", "vhacd",
		"-max-hulls", "8",
		"-max-hull-verts", "64",
		"-concavity", "0.05",
		"-resolution", "24",
		"-prefix", "UCX",
		"-o", outGLB,
		"-manifest", outManifest,
		"-json",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln proxy failed (code %d): stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var rep clitintmask.ProxyCommandResult
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
		t.Fatalf("parse json stdout: %v\n%s", err, stdout.String())
	}
	if !rep.OK || rep.Command != "proxy" {
		t.Fatalf("unexpected report envelope: %+v", rep)
	}
	if rep.Manifest == nil {
		t.Fatalf("expected manifest in JSON output")
	}
	if rep.HullCount < 2 {
		t.Fatalf("expected >=2 hulls for L-shape, got %d", rep.HullCount)
	}
	if !(rep.Manifest.TotalColliderVolume < rep.Manifest.SingleHullVolume) {
		t.Fatalf("expected volume reduction: collider=%v single=%v", rep.Manifest.TotalColliderVolume, rep.Manifest.SingleHullVolume)
	}
	for _, h := range rep.Manifest.Hulls {
		if !strings.HasPrefix(h.Name, "UCX_wall_corner_") {
			t.Errorf("expected UCX_wall_corner_ prefix, got %q", h.Name)
		}
		if h.VertexCount > 64 {
			t.Errorf("hull %q exceeded 64 verts: %d", h.Name, h.VertexCount)
		}
	}

	// Verify written manifest file matches.
	mBytes, err := os.ReadFile(outManifest)
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var diskManifest authormeshchest.PhysicsProxyManifest
	if err := json.Unmarshal(mBytes, &diskManifest); err != nil {
		t.Fatalf("decode disk manifest: %v", err)
	}
	if diskManifest.HullCount != rep.HullCount {
		t.Fatalf("disk manifest hull count %d != stdout %d", diskManifest.HullCount, rep.HullCount)
	}

	// Verify written GLB loads cleanly and contains the UCX_ nodes.
	glbStat, err := os.Stat(outGLB)
	if err != nil || glbStat.Size() == 0 {
		t.Fatalf("expected non-empty GLB at %s (err=%v)", outGLB, err)
	}
	sc, ds, err := climesh.LoadMeshInput(outGLB)
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("reload collider GLB: err=%v diags=%v", err, ds)
	}
	if len(sc.Built.Drawables) != rep.HullCount {
		t.Fatalf("reloaded GLB drawable count %d != %d", len(sc.Built.Drawables), rep.HullCount)
	}
}

func TestCLIProxy_BoxesAndCapsulesModes(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "arch.glb")
	clitest2.WriteHitboxTestBoxesGLB(t, inPath, [][6]float32{
		{0, 0, 0, 2.0, 0.8, 0.5},
		{0, 0, 0.5, 0.5, 0.8, 2.0},
	})

	for _, mode := range []string{"boxes", "capsules"} {
		outGLB := filepath.Join(dir, mode+".glb")
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run([]string{"proxy", inPath, "-mode", mode, "-max-hulls", "6", "-resolution", "20", "-o", outGLB}, nil, &stdout, &stderr)
		if code != clicore.ExitOK {
			t.Fatalf("kiln proxy -mode %s failed (code %d): %s", mode, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "proxy "+mode+":") {
			t.Errorf("mode %s: unexpected stdout %q", mode, stdout.String())
		}
		if _, err := os.Stat(outGLB); err != nil {
			t.Errorf("mode %s: missing output GLB: %v", mode, err)
		}
	}
}

func TestCLIProxy_UsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	clitest2.WriteHitboxTestBoxesGLB(t, inPath, [][6]float32{{0, 0, 0, 1, 1, 1}})

	cases := [][]string{
		{"proxy"},
		{"proxy", inPath, "-mode", "invalid"},
		{"proxy", inPath, "-max-hulls", "0"},
		{"proxy", inPath, "-max-hull-verts", "2"},
		{"proxy", inPath, "-concavity", "1.5"},
		{"proxy", inPath, "-resolution", "2"},
		{"proxy", inPath, "-o", filepath.Join(dir, "out.obj")},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run(args, nil, &stdout, &stderr)
		if code != clicore.ExitUsage {
			t.Errorf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, clicore.ExitUsage, code, stderr.String())
		}
	}
}
