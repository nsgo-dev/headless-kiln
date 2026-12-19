package cmdp

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPropCLISingleAndDeterminismJSON(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "lantern_a.glb")
	outB := filepath.Join(dir, "lantern_b.glb")

	run := func(outPath string) propResult {
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"prop",
			"-type", "lantern",
			"-scale", "1.2",
			"-seed", "7",
			"-metal-color", "#33373d",
			"-emissive-color", "#ffbb44",
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("prop exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
		}
		var doc propResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, out.String())
		}
		return doc
	}

	resA := run(outA)
	resB := run(outB)
	if !resA.OK || resA.Command != "prop" || resA.Type != "lantern" || resA.Seed != 7 {
		t.Fatalf("unexpected envelope: %+v", resA)
	}
	if resA.Vertices <= 0 || resA.Triangles <= 0 || !resA.HasTangents || resA.Bounds == nil {
		t.Fatalf("expected valid geometry and bounds: %+v", resA)
	}
	if len(resA.Materials) != 2 || resA.Materials[0] != "metal" || resA.Materials[1] != "emissive" {
		t.Fatalf("expected metal+emissive materials, got %v", resA.Materials)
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

func TestPropCLIKitBatchExport(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "prop-kit")
	var out, errBuf bytes.Buffer
	code := Run([]string{
		"prop",
		"-type", "kit",
		"-out-dir", dir,
		"-scale", "1",
		"-seed", "3",
		"-wood-color", "#8b5a2b",
		"-metal-color", "#4a4f55",
		"-stone-color", "#9a968c",
		"-emissive-color", "#ffaa33",
		"-json",
	}, bytes.NewReader(nil), &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("prop kit exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
	}

	var doc propResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("decode kit json: %v\n%s", err, out.String())
	}
	if !doc.OK || doc.Command != "prop" || doc.Type != "kit" || doc.OutDir != dir {
		t.Fatalf("unexpected kit envelope: %+v", doc)
	}

	wantTypes := sceneprop.PropKitTypes()
	if len(doc.Props) != len(wantTypes) {
		t.Fatalf("expected %d kit props, got %d", len(wantTypes), len(doc.Props))
	}
	for i, want := range wantTypes {
		got := doc.Props[i]
		if got.Type != want {
			t.Errorf("prop[%d] = %q, want %q", i, got.Type, want)
		}
		wantFile := filepath.Join(dir, strings.ReplaceAll(want, "-", "_")+".glb")
		if got.File != wantFile {
			t.Errorf("prop[%d].File = %q, want %q", i, got.File, wantFile)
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
			t.Errorf("prop %s missing tangents or geometry: %+v", want, got)
		}
	}
}

func TestPropCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := [][]string{
		{"prop"},
		{"prop", "-o", filepath.Join(dir, "bad.obj")},
		{"prop", "extra.yaml", "-o", filepath.Join(dir, "crate.glb")},
		{"prop", "-type", "kit"},
		{"prop", "-type", "kit", "-o", filepath.Join(dir, "kit.glb"), "-out-dir", dir},
		{"prop", "-type", "crate", "-out-dir", dir},
		{"prop", "-type", "unknown", "-o", filepath.Join(dir, "x.glb")},
		{"prop", "-type", "crate", "-scale", "-1", "-o", filepath.Join(dir, "x.glb")},
		{"prop", "-type", "crate", "-wood-color", "bad", "-o", filepath.Join(dir, "x.glb")},
	}
	for _, args := range cases {
		var out, errBuf bytes.Buffer
		code := Run(args, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitUsage {
			t.Errorf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, errBuf.String())
		}
	}
}
