package cmdf

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestFurnitureCLIDeterminismAndJSON(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "bookshelf_a.glb")
	outB := filepath.Join(dir, "bookshelf_b.glb")

	run := func(outPath string) furnitureResult {
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"furniture",
			"-piece", "bookshelf",
			"-style", "medieval",
			"-scale", "1.0",
			"-seed", "17",
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("furniture exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
		}
		var doc furnitureResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, out.String())
		}
		return doc
	}

	resA := run(outA)
	resB := run(outB)
	if !resA.OK || resA.Command != "furniture" || resA.Piece != "bookshelf" || resA.Style != "medieval" {
		t.Fatalf("unexpected envelope: %+v", resA)
	}
	if resA.Vertices <= 0 || resA.Triangles <= 0 || !resA.HasTangents || resA.Bounds == nil || len(resA.Materials) == 0 {
		t.Fatalf("expected valid geometry and bounds: %+v", resA)
	}
	if math.Abs(resA.Bounds.Min[1]) > 1e-4 {
		t.Fatalf("expected floor-grounded MinY=0, got %.6f", resA.Bounds.Min[1])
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

func TestFurnitureCLIAllPiecesAndStyles(t *testing.T) {
	dir := t.TempDir()
	styles := sceneobject.FurnitureStyles()

	for i, piece := range sceneobject.FurniturePieces() {
		style := styles[i%len(styles)]
		outPath := filepath.Join(dir, piece+"_"+style+".glb")
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"furniture",
			"-piece", piece,
			"-style", style,
			"-seed", "5",
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("furniture %s/%s exited %d: stderr=%s", piece, style, code, errBuf.String())
		}
		var doc furnitureResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json (%s/%s): %v", piece, style, err)
		}
		if !doc.OK || doc.Piece != piece || doc.Style != style || doc.Triangles <= 0 || !doc.HasTangents {
			t.Errorf("unexpected result for %s/%s: %+v", piece, style, doc)
		}
		if doc.Bounds == nil || math.Abs(doc.Bounds.Min[1]) > 1e-4 {
			t.Errorf("expected floor-grounded bounds for %s/%s: %+v", piece, style, doc.Bounds)
		}
		info, err := os.Stat(outPath)
		if err != nil || info.Size() == 0 || int(info.Size()) != doc.Bytes {
			t.Errorf("GLB %s stat=%v err=%v jsonBytes=%d", outPath, info, err, doc.Bytes)
		}
	}
}

func TestFurnitureCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := [][]string{
		{"furniture"},
		{"furniture", "-o", filepath.Join(dir, "bad.obj")},
		{"furniture", "extra.yaml", "-o", filepath.Join(dir, "table.glb")},
		{"furniture", "-piece", "unknown", "-o", filepath.Join(dir, "x.glb")},
		{"furniture", "-piece", "table", "-style", "rococo", "-o", filepath.Join(dir, "x.glb")},
		{"furniture", "-piece", "chair", "-scale", "-1", "-o", filepath.Join(dir, "x.glb")},
	}
	for _, args := range cases {
		var out, errBuf bytes.Buffer
		code := Run(args, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitUsage {
			t.Errorf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, errBuf.String())
		}
	}
}
