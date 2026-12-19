package clitests12

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
)

func TestUVStitchWeldAlignSnapCLI(t *testing.T) {
	spinScene := filepath.Join("testdata", "spin.scene.yaml")
	dir := t.TempDir()

	smart := filepath.Join(dir, "crate-smart.glb")
	if code, _, stderr := clitest1.RunCapture(t, "uv", spinScene, "-object", "crate", "-project", "smart", "-o", smart, "-json"); code != clicore.ExitOK {
		t.Fatalf("smart project: exit %d, stderr=%s", code, stderr)
	}

	stitchOut := func(name string) (cliuv.UvResult, []byte) {
		out := filepath.Join(dir, name)
		code, stdout, stderr := clitest1.RunCapture(t, "uv", smart, "-stitch", "-o", out, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("kiln uv -stitch: exit %d, stderr=%s", code, stderr)
		}
		var doc cliuv.UvResult
		clitest1.DecodeOne(t, stdout, &doc)
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		return doc, data
	}
	doc, first := stitchOut("a.glb")
	if doc.Stitch == nil || doc.Stitch.IslandsAfter >= doc.Stitch.IslandsBefore || doc.Stitch.StitchedEdges == 0 {
		t.Fatalf("stitch did not join islands: %+v", doc.Stitch)
	}
	for id, st := range doc.Objects {
		if st.Triangles == 0 {
			t.Errorf("object %s lost its triangles", id)
		}
	}
	if _, second := stitchOut("b.glb"); !bytes.Equal(first, second) {
		t.Error("kiln uv -stitch output is not deterministic")
	}

	code, stdout, stderr := clitest1.RunCapture(t, "uv", smart, "-weld-uv", "0", "-align-uv", "auto", "-uv-select", "0,0,0.2,0.2",
		"-snap-pixels", "32", "-pixel-round", "corner", "-o", filepath.Join(dir, "edit.glb"), "-json")
	if code != clicore.ExitOK {
		t.Fatalf("weld/align/snap: exit %d, stderr=%s", code, stderr)
	}
	var edit cliuv.UvResult
	clitest1.DecodeOne(t, stdout, &edit)
	if edit.Weld == nil || edit.Weld.Moved != 0 || edit.AlignUV == nil || edit.AlignUV.Axis == "" || edit.SnapPixels == nil {
		t.Errorf("unexpected weld/align/snap doc: weld=%+v align=%+v snap=%+v", edit.Weld, edit.AlignUV, edit.SnapPixels)
	}

	for _, args := range [][]string{
		{"uv", smart, "-weld-uv", "-1"},
		{"uv", smart, "-align-uv", "z"},
		{"uv", smart, "-snap-pixels", "0"},
		{"uv", smart, "-snap-pixels", "16,16,16"},
		{"uv", smart, "-pixel-round", "corner"},
		{"uv", smart, "-snap-pixels", "16", "-pixel-round", "edge"},
		{"uv", smart, "-uv-select", "0,0,1"},
		{"uv", smart, "-uv-select", "1,0,0,1", "-stitch"},
		{"uv", smart, "-uv-select", "0,0,1,1"},
	} {
		if code, _, _ := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("expected ExitUsage for %v, got %d", args, code)
		}
	}
}
