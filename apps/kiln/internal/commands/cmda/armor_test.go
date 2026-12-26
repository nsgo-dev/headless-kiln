package cmda

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"os"
	"path/filepath"
	"testing"
)

func TestArmorCLIDeterminismAndJSON(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "pauldron_a.glb")
	outB := filepath.Join(dir, "pauldron_b.glb")

	run := func(outPath string) armorResult {
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"armor",
			"-piece", "pauldron",
			"-material", "obsidian",
			"-side", "pair",
			"-scale", "1.1",
			"-ornate", "0.75",
			"-seed", "9",
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("armor exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
		}
		var doc armorResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, out.String())
		}
		return doc
	}

	resA := run(outA)
	resB := run(outB)
	if !resA.OK || resA.Command != "armor" || resA.Piece != "pauldron" || resA.Material != "obsidian" || resA.Side != "pair" || resA.Socket != "socket_shoulders" {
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

func TestArmorCLIAllPiecesAndMaterials(t *testing.T) {
	dir := t.TempDir()
	mats := sceneprop.ArmorMaterials()

	for i, piece := range sceneprop.ArmorPieces() {
		mat := mats[i%len(mats)]
		outPath := filepath.Join(dir, piece+".glb")
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"armor",
			"-piece", piece,
			"-material", mat,
			"-ornate", "0.5",
			"-seed", "3",
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("armor %s exited %d: stderr=%s", piece, code, errBuf.String())
		}
		var doc armorResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json (%s): %v", piece, err)
		}
		if !doc.OK || doc.Piece != piece || doc.Material != mat || doc.Socket == "" || doc.Triangles <= 0 || !doc.HasTangents {
			t.Errorf("unexpected result for %s: %+v", piece, doc)
		}
		if piece == sceneprop.ArmorPieceCape && (doc.HasVertexColors || doc.Socket != "socket_back") {
			t.Errorf("cape expected socket_back and no vertex colors by default: %+v", doc)
		}
		info, err := os.Stat(outPath)
		if err != nil || info.Size() == 0 || int(info.Size()) != doc.Bytes {
			t.Errorf("GLB %s stat=%v err=%v jsonBytes=%d", outPath, info, err, doc.Bytes)
		}
	}
}

func TestArmorCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := [][]string{
		{"armor"},
		{"armor", "-o", filepath.Join(dir, "bad.obj")},
		{"armor", "extra.yaml", "-o", filepath.Join(dir, "helm.glb")},
		{"armor", "-piece", "unknown", "-o", filepath.Join(dir, "x.glb")},
		{"armor", "-piece", "helmet", "-wind-colors", "-o", filepath.Join(dir, "x.glb")},
		{"armor", "-piece", "helmet", "-material", "wood", "-o", filepath.Join(dir, "x.glb")},
		{"armor", "-piece", "helmet", "-side", "left", "-o", filepath.Join(dir, "x.glb")},
		{"armor", "-piece", "shield", "-side", "pair", "-o", filepath.Join(dir, "x.glb")},
		{"armor", "-piece", "helmet", "-scale", "-1", "-o", filepath.Join(dir, "x.glb")},
		{"armor", "-piece", "helmet", "-ornate", "1.5", "-o", filepath.Join(dir, "x.glb")},
	}
	for _, args := range cases {
		var out, errBuf bytes.Buffer
		code := Run(args, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitUsage {
			t.Errorf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, errBuf.String())
		}
	}
}
