package clitests4

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/alembic"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
)

// matchFrames compares a cache read back from a conversion with the original, whose points may come in another order: each point is matched to the original point nearest it in the first frame, and must then follow that point in every frame.
func matchFrames(t *testing.T, what string, got, want [][][3]float32, tol float64) {
	t.Helper()
	if len(got) != len(want) || len(got[0]) != len(want[0]) {
		t.Fatalf("%s: %d frames of %d points, want %d of %d", what, len(got), len(got[0]), len(want), len(want[0]))
	}
	dist := func(a, b [3]float32) float64 {
		return math.Max(math.Abs(float64(a[0]-b[0])), math.Max(math.Abs(float64(a[1]-b[1])), math.Abs(float64(a[2]-b[2]))))
	}
	for i, p := range got[0] {
		best, at := math.Inf(1), -1
		for v, q := range want[0] {
			if d := dist(p, q); d < best {
				best, at = d, v
			}
		}
		if best > tol {
			t.Fatalf("%s: point %d at %v is %g from the nearest original point", what, i, p, best)
		}
		for f := range want {
			if d := dist(got[f][i], want[f][at]); d > tol {
				t.Fatalf("%s frame %d: point %d at %v, its original at %v", what, f, i, got[f][i], want[f][at])
			}
		}
	}
}

// assertDecodesBack decodes the archive Kiln wrote at path and encodes it again into the same bytes, so the read-back holds everything the writer wrote.
func assertDecodesBack(t *testing.T, path string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	a, rep, err := alembic.Decode(data)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	if len(rep.Skipped) != 0 {
		t.Fatalf("%s: decoding skipped %+v", path, rep.Skipped)
	}
	again, err := alembic.Encode(a)
	if err != nil {
		t.Fatalf("%s: encode the decoded archive: %v", path, err)
	}
	if !bytes.Equal(again, data) {
		t.Fatalf("%s: re-encoding the decoded archive gives %d bytes for its %d, or other bytes", path, len(again), len(data))
	}
}

// TestConvertAlembicMatchesPC2 converts the walk's Alembic caches, one in world space and one in object space under animated Xforms, back to .glb, and exports each conversion as a PC2 cache that matches, frame by frame, the walk's own. Converting reads every sample back as morph targets and Xform keys, and the decoded archive is the one the export encoded.
func TestConvertAlembicMatchesPC2(t *testing.T) {
	dir := t.TempDir()
	walk := filepath.Join(dir, "walk.glb")
	clitest4.WritePlantedWalkGLB(t, walk)
	run := func(args ...string) string {
		t.Helper()
		code, stdout, stderr := clitest1.RunCapture(t, args...)
		if code != clicore.ExitOK {
			t.Fatalf("%v: exit %d\n%s\n%s", args, code, stdout, stderr)
		}
		return stdout
	}
	ref := filepath.Join(dir, "walk.pc2")
	run("meshcache", "export", walk, "-fps", "24", "-space", "world", "-o", ref)
	want := readPC2(t, ref).Frames
	for _, space := range []string{"world", "object"} {
		abc, glb, pc2 := filepath.Join(dir, space+".abc"), filepath.Join(dir, space+"-back.glb"), filepath.Join(dir, space+"-back.pc2")
		run("meshcache", "export", walk, "-fps", "24", "-space", space, "-o", abc)
		var res cliassemble3.ConvertResult
		clitest1.DecodeOne(t, run("convert", abc, "-o", glb, "-json"), &res)
		r := res.Alembic
		if r == nil || r.Format != "alembic" || r.Creator != "Kiln" || r.Frames != 25 || r.FPS != 24 || len(r.Clips) != 1 || r.MorphTargets == 0 || len(r.Dropped) != 0 {
			t.Fatalf("%s: convert report %+v", space, r)
		}
		run("meshcache", "export", glb, "-fps", "24", "-space", "world", "-o", pc2)
		matchFrames(t, space, readPC2(t, pc2).Frames, want, 2e-5)
		assertDecodesBack(t, abc)
	}

	text := run("convert", filepath.Join(dir, "world.abc"), "-o", filepath.Join(dir, "text.glb"))
	if !strings.Contains(text, "Alembic from Kiln, 25 samples at 24 fps, +y up, 1 m per unit") {
		t.Fatalf("convert text:\n%s", text)
	}
}

// TestImportAlembic imports an Alembic cache into a scene drawing <model>.abc.glb with its clip, placed by -unit since the file carries none, and bakes the cache into a VAT bundle of its samples.
func TestImportAlembic(t *testing.T) {
	dir := t.TempDir()
	walk := filepath.Join(dir, "walk.glb")
	clitest4.WritePlantedWalkGLB(t, walk)
	abc := filepath.Join(dir, "walk.abc")
	if code, stdout, stderr := clitest1.RunCapture(t, "meshcache", "export", walk, "-fps", "24", "-o", abc); code != clicore.ExitOK {
		t.Fatalf("meshcache export: exit %d\n%s\n%s", code, stdout, stderr)
	}
	imp := func(args ...string) clibakemaps.ImportResult {
		t.Helper()
		code, stdout, stderr := clitest1.RunCapture(t, append([]string{"import", abc, "-center=false", "-ground=false", "-floor=false", "-json"}, args...)...)
		if code != clicore.ExitOK {
			t.Fatalf("import %v: exit %d\n%s\n%s", args, code, stdout, stderr)
		}
		var res clibakemaps.ImportResult
		clitest1.DecodeOne(t, stdout, &res)
		return res
	}
	m := imp()
	if m.Alembic == nil || m.Alembic.Frames != 25 || m.Converted != abc+".glb" || len(m.Animations) != 1 || m.Bounds == nil {
		t.Fatalf("import result %+v, report %+v", m, m.Alembic)
	}
	if _, err := os.Stat(filepath.Join(dir, "walk.scene.yaml")); err != nil {
		t.Fatal(err)
	}
	cm := imp("-unit", "cm", "-o", filepath.Join(dir, "walk-cm.scene.yaml"))
	if h, hcm := m.Bounds.Max[1]-m.Bounds.Min[1], cm.Bounds.Max[1]-cm.Bounds.Min[1]; math.Abs(hcm-h/100) > 1e-6*h {
		t.Fatalf("-unit cm: %g m high, want %g", hcm, h/100)
	}

	out := filepath.Join(dir, "vat")
	if code, stdout, stderr := clitest1.RunCapture(t, "vat", abc, "-fps", "24", "-out-dir", out); code != clicore.ExitOK {
		t.Fatalf("vat: exit %d\n%s\n%s", code, stdout, stderr)
	}
	data, err := os.ReadFile(filepath.Join(out, "vat.json"))
	if err != nil {
		t.Fatal(err)
	}
	var meta sceneclothproxy.VATMetadata
	if err := json.Unmarshal(data, &meta); err != nil {
		t.Fatal(err)
	}
	// The 25 samples span one second, which vat bakes as 24 frames at 24 fps.
	if meta.FrameCount != 24 || meta.Duration != 1 || meta.Clip != "animation" || meta.VertexCount == 0 {
		t.Fatalf("vat metadata %+v", meta)
	}
}

// TestConvertAlembicRefuses fails cleanly, with the reason, on a file that is not an Ogawa archive and on a truncated one.
func TestConvertAlembicRefuses(t *testing.T) {
	dir := t.TempDir()
	walk := filepath.Join(dir, "walk.glb")
	clitest4.WritePlantedWalkGLB(t, walk)
	abc := filepath.Join(dir, "walk.abc")
	if code, stdout, stderr := clitest1.RunCapture(t, "meshcache", "export", walk, "-fps", "24", "-o", abc); code != clicore.ExitOK {
		t.Fatalf("meshcache export: exit %d\n%s\n%s", code, stdout, stderr)
	}
	data, err := os.ReadFile(abc)
	if err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"hdf5.abc":      "\x89HDF\r\n\x1a\nsuperblock",
		"truncated.abc": string(data[:len(data)/2]),
	} {
		in := clitest1.WriteTestFile(t, filepath.Join(dir, name), body)
		code, stdout, _ := clitest1.RunCapture(t, "convert", in, "-json")
		var res cliassemble3.ConvertResult
		clitest1.DecodeOne(t, stdout, &res)
		if code == clicore.ExitOK || res.Alembic == nil || !strings.Contains(res.Error, "alembic:") {
			t.Errorf("%s: exit %d, error %q", name, code, res.Error)
		}
	}
}
