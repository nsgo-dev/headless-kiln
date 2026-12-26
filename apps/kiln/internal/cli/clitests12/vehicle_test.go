package clitests12

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
)

func TestVehicleCLISingleAndDeterminismJSON(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "spaceship_a.glb")
	outB := filepath.Join(dir, "spaceship_b.glb")

	run := func(outPath string) clitexpack.VehicleResult {
		var out, errBuf bytes.Buffer
		code := cliassetgraph.Run([]string{
			"gen", "mesh", "vehicle",
			"-type", "spaceship",
			"-scale", "1.2",
			"-seed", "7",
			"-primary-color", "#304a6e",
			"-accent-color", "#e06d24",
			"-emissive-color", "#44eeff",
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != clicore.ExitOK {
			t.Fatalf("vehicle exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
		}
		var doc clitexpack.VehicleResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, out.String())
		}
		return doc
	}

	resA := run(outA)
	resB := run(outB)
	if !resA.OK || resA.Command != "gen" || resA.Generator != "mesh/vehicle" || resA.Type != "spaceship" || resA.Seed != 7 {
		t.Fatalf("unexpected envelope: %+v", resA)
	}
	if resA.Vertices <= 0 || resA.Triangles <= 0 || !resA.HasTangents || resA.Bounds == nil {
		t.Fatalf("expected valid geometry and bounds: %+v", resA)
	}
	wantMats := []string{"hull", "accent", "metal", "glass", "emissive"}
	if !slices.Equal(resA.Materials, wantMats) {
		t.Fatalf("expected materials %v, got %v", wantMats, resA.Materials)
	}
	if resA.Vertices != resB.Vertices || resA.Triangles != resB.Triangles || *resA.Bounds != *resB.Bounds {
		t.Fatalf("non-deterministic stats: %+v vs %+v", resA, resB)
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read outA: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read outB: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("GLB outputs are not byte-identical")
	}
}

func TestVehicleCLIKitBatchExport(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "vehicle-kit")
	var out, errBuf bytes.Buffer
	code := cliassetgraph.Run([]string{
		"gen", "mesh", "vehicle",
		"-type", "kit",
		"-out-dir", dir,
		"-scale", "1",
		"-seed", "3",
		"-primary-color", "#4a6480",
		"-accent-color", "#d96b27",
		"-emissive-color", "#33ddff",
		"-json",
	}, bytes.NewReader(nil), &out, &errBuf)
	if code != clicore.ExitOK {
		t.Fatalf("vehicle kit exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
	}

	var doc clitexpack.VehicleResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("decode kit json: %v\n%s", err, out.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Generator != "mesh/vehicle" || doc.Type != "kit" || doc.OutDir != dir {
		t.Fatalf("unexpected kit envelope: %+v", doc)
	}

	wantTypes := sceneprop.VehicleKitTypes()
	if len(doc.Vehicles) != len(wantTypes) {
		t.Fatalf("expected %d kit vehicles, got %d", len(wantTypes), len(doc.Vehicles))
	}
	for i, want := range wantTypes {
		got := doc.Vehicles[i]
		if got.Type != want {
			t.Errorf("vehicle[%d] = %q, want %q", i, got.Type, want)
		}
		wantFile := filepath.Join(dir, strings.ReplaceAll(want, "-", "_")+".glb")
		if got.File != wantFile {
			t.Errorf("vehicle[%d].File = %q, want %q", i, got.File, wantFile)
		}
		info, err := os.Stat(wantFile)
		if err != nil {
			t.Errorf("missing exported GLB %s: %v", wantFile, err)
			continue
		}
		if info.Size() == 0 || int(info.Size()) != got.Bytes {
			t.Errorf("GLB %s size=%d, json bytes=%d", wantFile, info.Size(), got.Bytes)
		}
		if !got.HasTangents || got.Triangles <= 0 || got.Vertices <= 0 {
			t.Errorf("vehicle %s missing tangents or geometry: %+v", want, got)
		}
	}
}

func TestVehicleCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := [][]string{
		{"gen", "mesh", "vehicle"},
		{"gen", "mesh", "vehicle", "-o", filepath.Join(dir, "bad.obj")},
		{"gen", "mesh", "vehicle", "extra.yaml", "-o", filepath.Join(dir, "ship.glb")},
		{"gen", "mesh", "vehicle", "-type", "kit"},
		{"gen", "mesh", "vehicle", "-type", "kit", "-o", filepath.Join(dir, "kit.glb"), "-out-dir", dir},
		{"gen", "mesh", "vehicle", "-type", "rover", "-out-dir", dir},
		{"gen", "mesh", "vehicle", "-type", "unknown", "-o", filepath.Join(dir, "x.glb")},
		{"gen", "mesh", "vehicle", "-type", "rover", "-scale", "-1", "-o", filepath.Join(dir, "x.glb")},
		{"gen", "mesh", "vehicle", "-type", "rover", "-primary-color", "bad", "-o", filepath.Join(dir, "x.glb")},
	}
	for _, args := range cases {
		var out, errBuf bytes.Buffer
		code := cliassetgraph.Run(args, bytes.NewReader(nil), &out, &errBuf)
		if code != clicore.ExitUsage {
			t.Errorf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, clicore.ExitUsage, code, errBuf.String())
		}
	}
}
