package cmdw

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestWeaponCLISingleAndDeterminismJSON(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "staff_a.glb")
	outB := filepath.Join(dir, "staff_b.glb")

	run := func(outPath string) weaponResult {
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"weapon",
			"-type", "staff",
			"-scale", "1.1",
			"-seed", "7",
			"-metal-color", "#c0c8d0",
			"-guard-color", "#d1a246",
			"-grip-color", "#442818",
			"-emissive-color", "#55ddff",
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("weapon exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
		}
		var doc weaponResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, out.String())
		}
		return doc
	}

	resA := run(outA)
	resB := run(outB)
	if !resA.OK || resA.Command != "weapon" || resA.Type != "staff" || resA.Seed != 7 {
		t.Fatalf("unexpected envelope: %+v", resA)
	}
	if resA.Vertices <= 0 || resA.Triangles <= 0 || !resA.HasTangents || resA.Bounds == nil {
		t.Fatalf("expected valid geometry and bounds: %+v", resA)
	}
	wantMats := []string{"metal", "guard", "grip", "wood", "emissive"}
	if !slices.Equal(resA.Materials, wantMats) {
		t.Fatalf("expected %v materials, got %v", wantMats, resA.Materials)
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

func TestWeaponCLIKitBatchExport(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "weapon-kit")
	var out, errBuf bytes.Buffer
	code := Run([]string{
		"weapon",
		"-type", "kit",
		"-out-dir", dir,
		"-scale", "1",
		"-seed", "3",
		"-metal-color", "#b8c0c8",
		"-guard-color", "#c49a45",
		"-grip-color", "#4a2e1b",
		"-emissive-color", "#44ccff",
		"-json",
	}, bytes.NewReader(nil), &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("weapon kit exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
	}

	var doc weaponResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("decode kit json: %v\n%s", err, out.String())
	}
	if !doc.OK || doc.Command != "weapon" || doc.Type != "kit" || doc.OutDir != dir {
		t.Fatalf("unexpected kit envelope: %+v", doc)
	}

	wantTypes := sceneprop.WeaponKitTypes()
	if len(doc.Weapons) != len(wantTypes) {
		t.Fatalf("expected %d kit weapons, got %d", len(wantTypes), len(doc.Weapons))
	}
	for i, want := range wantTypes {
		got := doc.Weapons[i]
		if got.Type != want {
			t.Errorf("weapon[%d] = %q, want %q", i, got.Type, want)
		}
		wantFile := filepath.Join(dir, strings.ReplaceAll(want, "-", "_")+".glb")
		if got.File != wantFile {
			t.Errorf("weapon[%d].File = %q, want %q", i, got.File, wantFile)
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
			t.Errorf("weapon %s missing tangents or geometry: %+v", want, got)
		}
	}
}

func TestWeaponCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := [][]string{
		{"weapon"},
		{"weapon", "-o", filepath.Join(dir, "bad.obj")},
		{"weapon", "extra.yaml", "-o", filepath.Join(dir, "sword.glb")},
		{"weapon", "-type", "kit"},
		{"weapon", "-type", "kit", "-o", filepath.Join(dir, "kit.glb"), "-out-dir", dir},
		{"weapon", "-type", "sword", "-out-dir", dir},
		{"weapon", "-type", "unknown", "-o", filepath.Join(dir, "x.glb")},
		{"weapon", "-type", "sword", "-scale", "-1", "-o", filepath.Join(dir, "x.glb")},
		{"weapon", "-type", "sword", "-metal-color", "bad", "-o", filepath.Join(dir, "x.glb")},
	}
	for _, args := range cases {
		var out, errBuf bytes.Buffer
		code := Run(args, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitUsage {
			t.Errorf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, errBuf.String())
		}
	}
}
