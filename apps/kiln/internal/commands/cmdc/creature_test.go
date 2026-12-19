package cmdc

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestCreatureCLIDeterminismAndJSON(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "wyvern_a.glb")
	outB := filepath.Join(dir, "wyvern_b.glb")

	run := func(outPath string) creatureResult {
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"creature",
			"-type", "wyvern",
			"-palette", "fire",
			"-scale", "1.2",
			"-spikiness", "0.7",
			"-seed", "11",
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("creature exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
		}
		var doc creatureResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, out.String())
		}
		return doc
	}

	resA := run(outA)
	resB := run(outB)
	if !resA.OK || resA.Command != "creature" || resA.Type != "wyvern" || resA.Palette != "fire" {
		t.Fatalf("unexpected envelope: %+v", resA)
	}
	if resA.Vertices <= 0 || resA.Triangles <= 0 || !resA.HasTangents || resA.Bounds == nil || len(resA.Materials) < 3 {
		t.Fatalf("expected valid geometry, tangents, bounds, and materials: %+v", resA)
	}
	if len(resA.Hitboxes) == 0 || len(resA.Sockets) == 0 {
		t.Fatalf("expected suggested hitboxes and sockets: %+v", resA)
	}
	if math.Abs(resA.Bounds.Min[1]) > 1e-4 {
		t.Fatalf("expected y=0 ground alignment, got minY=%.6f", resA.Bounds.Min[1])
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

func TestCreatureCLIAllTypesAndPalettes(t *testing.T) {
	dir := t.TempDir()
	palettes := sceneprop.CreaturePalettes()

	for i, ct := range sceneprop.CreatureTypes() {
		pal := palettes[i%len(palettes)]
		outPath := filepath.Join(dir, ct+".glb")
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"creature",
			"-type", ct,
			"-palette", pal,
			"-spikiness", "0.5",
			"-seed", "5",
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("creature %s exited %d: stderr=%s", ct, code, errBuf.String())
		}
		var doc creatureResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json (%s): %v", ct, err)
		}
		if !doc.OK || doc.Type != ct || doc.Palette != pal || doc.Triangles <= 0 || !doc.HasTangents || len(doc.Hitboxes) == 0 || len(doc.Sockets) == 0 {
			t.Errorf("unexpected result for %s: %+v", ct, doc)
		}
		info, err := os.Stat(outPath)
		if err != nil || info.Size() == 0 || int(info.Size()) != doc.Bytes {
			t.Errorf("GLB %s stat=%v err=%v jsonBytes=%d", outPath, info, err, doc.Bytes)
		}
	}
}

func TestCreatureCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := [][]string{
		{"creature"},
		{"creature", "-o", filepath.Join(dir, "bad.obj")},
		{"creature", "extra.yaml", "-o", filepath.Join(dir, "c.glb")},
		{"creature", "-type", "unknown", "-o", filepath.Join(dir, "c.glb")},
		{"creature", "-palette", "rainbow", "-o", filepath.Join(dir, "c.glb")},
		{"creature", "-scale", "-1", "-o", filepath.Join(dir, "c.glb")},
		{"creature", "-spikiness", "1.5", "-o", filepath.Join(dir, "c.glb")},
	}
	for _, args := range cases {
		var out, errBuf bytes.Buffer
		code := Run(args, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitUsage {
			t.Errorf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, errBuf.String())
		}
	}
}
