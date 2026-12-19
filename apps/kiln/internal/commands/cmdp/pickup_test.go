package cmdp

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestPickupCLIDeterminismAndJSON(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "orb_a.glb")
	outB := filepath.Join(dir, "orb_b.glb")

	run := func(outPath string) pickupResult {
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"pickup",
			"-type", "orb-relic",
			"-rarity", "legendary",
			"-pivot", "center",
			"-emissive", "3.0",
			"-scale", "1.2",
			"-seed", "7",
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("pickup exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
		}
		var doc pickupResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, out.String())
		}
		return doc
	}

	resA := run(outA)
	resB := run(outB)
	if !resA.OK || resA.Command != "pickup" || resA.Type != "orb-relic" || resA.Rarity != "legendary" || resA.Pivot != "center" {
		t.Fatalf("unexpected envelope: %+v", resA)
	}
	if resA.Vertices <= 0 || resA.Triangles <= 0 || !resA.HasTangents || resA.Bounds == nil || len(resA.Materials) == 0 {
		t.Fatalf("expected valid geometry and bounds: %+v", resA)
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

func TestPickupCLIAllTypesAndRarities(t *testing.T) {
	dir := t.TempDir()
	rarities := sceneprop.PickupRarities()

	for i, pt := range sceneprop.PickupTypes() {
		rarity := rarities[i%len(rarities)]
		outPath := filepath.Join(dir, pt+".glb")
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"pickup",
			"-type", pt,
			"-rarity", rarity,
			"-seed", "3",
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("pickup %s exited %d: stderr=%s", pt, code, errBuf.String())
		}
		var doc pickupResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json (%s): %v", pt, err)
		}
		if !doc.OK || doc.Type != pt || doc.Rarity != rarity || doc.Pivot != "bottom" || doc.Triangles <= 0 || !doc.HasTangents {
			t.Errorf("unexpected result for %s: %+v", pt, doc)
		}
		info, err := os.Stat(outPath)
		if err != nil || info.Size() == 0 || int(info.Size()) != doc.Bytes {
			t.Errorf("GLB %s stat=%v err=%v jsonBytes=%d", outPath, info, err, doc.Bytes)
		}
	}
}

func TestPickupCLITreasureChestOpenAndPivot(t *testing.T) {
	dir := t.TempDir()
	runChest := func(name, pivot, open string) pickupResult {
		var out, errBuf bytes.Buffer
		outPath := filepath.Join(dir, name+".glb")
		code := Run([]string{
			"pickup",
			"-type", "treasure-chest",
			"-rarity", "epic",
			"-pivot", pivot,
			"-open", open,
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("chest %s exited %d: stderr=%s", name, code, errBuf.String())
		}
		var doc pickupResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json (%s): %v", name, err)
		}
		return doc
	}

	closed := runChest("closed", "bottom", "0")
	opened := runChest("opened", "bottom", "0.85")
	centered := runChest("centered", "center", "0")

	if opened.Bounds.Max[1] <= closed.Bounds.Max[1]+0.05 {
		t.Errorf("expected open chest MaxY (%.4f) > closed MaxY (%.4f)", opened.Bounds.Max[1], closed.Bounds.Max[1])
	}
	if math.Abs(closed.Bounds.Min[1]) > 1e-4 {
		t.Errorf("expected bottom pivot MinY=0, got %.5f", closed.Bounds.Min[1])
	}
	midY := 0.5 * (centered.Bounds.Min[1] + centered.Bounds.Max[1])
	if math.Abs(midY) > 1e-4 {
		t.Errorf("expected center pivot midY=0, got %.5f", midY)
	}
}

func TestPickupCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := [][]string{
		{"pickup"},
		{"pickup", "-o", filepath.Join(dir, "bad.obj")},
		{"pickup", "extra.yaml", "-o", filepath.Join(dir, "x.glb")},
		{"pickup", "-type", "unknown", "-o", filepath.Join(dir, "x.glb")},
		{"pickup", "-type", "medkit", "-rarity", "mythic", "-o", filepath.Join(dir, "x.glb")},
		{"pickup", "-type", "medkit", "-pivot", "top", "-o", filepath.Join(dir, "x.glb")},
		{"pickup", "-type", "treasure-chest", "-open", "1.5", "-o", filepath.Join(dir, "x.glb")},
		{"pickup", "-type", "gem-crystal", "-emissive", "-0.5", "-o", filepath.Join(dir, "x.glb")},
		{"pickup", "-type", "keycard", "-scale", "-1", "-o", filepath.Join(dir, "x.glb")},
	}
	for _, args := range cases {
		var out, errBuf bytes.Buffer
		code := Run(args, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitUsage {
			t.Errorf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, errBuf.String())
		}
	}
}
